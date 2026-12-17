package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

type noopVault struct{}

func (noopVault) Get(string) (string, error) { return "", keyring.ErrNotFound }
func (noopVault) Set(string, string) error   { return nil }
func (noopVault) Delete(string) error        { return nil }

func listPreBackups(t *testing.T, backupsDir string) []string {
	t.Helper()
	entries, err := os.ReadDir(backupsDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "pre-") {
			names = append(names, e.Name())
		}
	}
	return names
}

func TestPrepareUpgradeBackupAndRetention(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir, noopVault{})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Empty store records storage-meta without creating an empty backup.
	if err := s.PrepareUpgradeBackup("0.1.0"); err != nil {
		t.Fatal(err)
	}
	var meta StorageMeta
	if err := Read(filepath.Join(dir, "storage-meta.json"), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.StorageID != StorageID || meta.AppVersion != "0.1.0" || meta.SchemaVersion != CurrentSchemaVersion {
		t.Fatalf("unexpected storage-meta: %+v", meta)
	}
	if backups := listPreBackups(t, filepath.Join(dir, "backups")); len(backups) != 0 {
		t.Fatalf("expected 0 backups for empty store, got %v", backups)
	}

	// 2. Populated legacy store without storage-meta creates one backup on upgrade.
	ref, err := s.Create("测试工程")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.Put("s01", "image", M{"status": "ready"})
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(dir, "storage-meta.json"))

	if err := s.PrepareUpgradeBackup("0.1.0"); err != nil {
		t.Fatal(err)
	}
	backups := listPreBackups(t, filepath.Join(dir, "backups"))
	if len(backups) != 1 || !strings.HasPrefix(backups[0], "pre-legacy-to-0.1.0-") {
		t.Fatalf("unexpected backups after legacy upgrade: %v", backups)
	}
	bDir := filepath.Join(dir, "backups", backups[0])
	for _, rel := range []string{
		"registry.json",
		filepath.Join("projects", ref.ID, "project.json"),
		filepath.Join("projects", ref.ID, "script.json"),
		filepath.Join("projects", ref.ID, "production", "manifest.json"),
	} {
		if !Exists(filepath.Join(bDir, rel)) {
			t.Fatalf("backup missing %s", rel)
		}
	}

	// 3. Same version relaunch does not duplicate backups.
	if err := s.PrepareUpgradeBackup("0.1.0"); err != nil {
		t.Fatal(err)
	}
	if backups = listPreBackups(t, filepath.Join(dir, "backups")); len(backups) != 1 {
		t.Fatalf("same-version relaunch changed backup count: %v", backups)
	}

	// 4. Upgrading to 0.2.0 creates a second backup and updates metadata.
	if err := s.PrepareUpgradeBackup("0.2.0"); err != nil {
		t.Fatal(err)
	}
	if backups = listPreBackups(t, filepath.Join(dir, "backups")); len(backups) != 2 {
		t.Fatalf("expected 2 backups after 0.2.0 upgrade, got %v", backups)
	}
	if err := Read(filepath.Join(dir, "storage-meta.json"), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.AppVersion != "0.2.0" {
		t.Fatalf("metadata app_version = %q want 0.2.0", meta.AppVersion)
	}

	// 5. Retention keeps at most maxUpgradeBackups (10) backups across 12 more upgrades.
	for i := 3; i <= 14; i++ {
		if err := s.PrepareUpgradeBackup(fmt.Sprintf("0.%d.0", i)); err != nil {
			t.Fatal(err)
		}
	}
	backups = listPreBackups(t, filepath.Join(dir, "backups"))
	if len(backups) != maxUpgradeBackups {
		t.Fatalf("expected %d retained backups, got %d (%v)", maxUpgradeBackups, len(backups), backups)
	}
}

func TestMergeLegacyProjectsNonDestructive(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	sA, err := New(dirA, noopVault{})
	if err != nil {
		t.Fatal(err)
	}
	p1, err := sA.Create("主工程")
	if err != nil {
		t.Fatal(err)
	}

	sB, err := New(dirB, noopVault{})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := sB.Create("老工程")
	if err != nil {
		t.Fatal(err)
	}
	// Simulate duplicate p1 ref plus defaults.json inside legacy dirB.
	if _, err := sB.Import(p1.Root); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg["resolution"] = "1080P"
	if err := sB.SaveDefaults(cfg); err != nil {
		t.Fatal(err)
	}

	added, err := sA.MergeLegacyProjects([]string{dirA, dirB})
	if err != nil {
		t.Fatal(err)
	}
	if added != 1 {
		t.Fatalf("added = %d want 1", added)
	}
	refs := sA.References()
	if len(refs) != 2 {
		t.Fatalf("expected 2 merged refs without duplicates, got %+v", refs)
	}
	loadedP2, err := sA.Load(p2.ID)
	if err != nil {
		t.Fatalf("load merged project p2: %v", err)
	}
	if Str(loadedP2.Config["name"]) != "老工程" {
		t.Fatalf("unexpected merged project name: %v", loadedP2.Config["name"])
	}
	if !Exists(filepath.Join(dirA, "defaults.json")) {
		t.Fatal("defaults.json was not copied from legacy dir")
	}

	// Verify dirB original files remain intact.
	for _, f := range []string{
		filepath.Join(dirB, "registry.json"),
		filepath.Join(dirB, "defaults.json"),
		filepath.Join(p2.Root, "project.json"),
	} {
		if !Exists(f) {
			t.Fatalf("legacy file unexpectedly removed: %s", f)
		}
	}
}
