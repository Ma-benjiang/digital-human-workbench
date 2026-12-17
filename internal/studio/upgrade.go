package studio

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	StorageID            = "com.koubo.workbench"
	CurrentSchemaVersion = 1
	maxUpgradeBackups    = 10
)

type StorageMeta struct {
	StorageID     string    `json:"storage_id"`
	SchemaVersion int       `json:"schema_version"`
	AppVersion    string    `json:"app_version"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// MergeLegacyProjects discovers projects stored in earlier display-name folders
// and registers missing entries into this store without moving or altering old files.
func (s *Store) MergeLegacyProjects(candidateDirs []string) (int, error) {
	s.action.Lock()
	defer s.action.Unlock()

	selfDir := filepath.Clean(s.Dir)
	seenCandidates := map[string]bool{selfDir: true}

	seenID := map[string]bool{}
	seenRoot := map[string]bool{}
	for _, dead := range s.loadDeletedTombstones() {
		if dead.ID != "" {
			seenID[dead.ID] = true
		}
		if strings.TrimSpace(dead.Root) != "" {
			seenRoot[filepath.Clean(dead.Root)] = true
		}
	}
	s.mu.Lock()
	for _, r := range s.Refs {
		seenID[r.ID] = true
		seenRoot[filepath.Clean(r.Root)] = true
	}
	s.mu.Unlock()

	var toAdd []ProjectRef
	for _, rawDir := range candidateDirs {
		if strings.TrimSpace(rawDir) == "" {
			continue
		}
		other := filepath.Clean(rawDir)
		if seenCandidates[other] {
			continue
		}
		seenCandidates[other] = true

		info, err := os.Stat(other)
		if err != nil || !info.IsDir() {
			continue
		}

		regFile := filepath.Join(other, "registry.json")
		if Exists(regFile) {
			var refs []ProjectRef
			if err := Read(regFile, &refs); err != nil {
				s.addWarning(fmt.Sprintf("跳过损坏的历史工程列表 %s：%v", other, err))
			} else {
				for _, ref := range refs {
					cleanRoot := filepath.Clean(ref.Root)
					if ref.ID == "" || ref.Root == "" || seenID[ref.ID] || seenRoot[cleanRoot] {
						continue
					}
					if !Exists(filepath.Join(ref.Root, "project.json")) || !Exists(filepath.Join(ref.Root, "script.json")) {
						continue
					}
					seenID[ref.ID] = true
					seenRoot[cleanRoot] = true
					toAdd = append(toAdd, ref)
				}
			}
		}

		for _, name := range []string{"defaults.json", "ffmpeg.json"} {
			src := filepath.Join(other, name)
			dst := filepath.Join(s.Dir, name)
			if !Exists(dst) && Exists(src) {
				if err := Copy(src, dst); err != nil {
					s.addWarning(fmt.Sprintf("复制历史配置 %s 失败：%v", name, err))
				}
			}
		}
	}

	if len(toAdd) == 0 {
		return 0, nil
	}

	s.mu.Lock()
	prevLen := len(s.Refs)
	s.Refs = append(s.Refs, toAdd...)
	snapshot := append([]ProjectRef{}, s.Refs...)
	s.mu.Unlock()

	if err := Write(filepath.Join(s.Dir, "registry.json"), snapshot); err != nil {
		s.mu.Lock()
		s.Refs = s.Refs[:prevLen]
		s.mu.Unlock()
		return 0, err
	}
	return len(toAdd), nil
}

// PrepareUpgradeBackup snapshots project JSON metadata before recording a new app
// or schema version in storage-meta.json, retaining at most maxUpgradeBackups copies.
func (s *Store) PrepareUpgradeBackup(appVersion string) error {
	s.action.Lock()
	defer s.action.Unlock()

	appVersion = strings.TrimSpace(appVersion)
	if appVersion == "" {
		appVersion = "unknown"
	}

	metaPath := filepath.Join(s.Dir, "storage-meta.json")
	var prevMeta StorageMeta
	hasMeta := false
	if Exists(metaPath) {
		if err := Read(metaPath, &prevMeta); err != nil {
			s.addWarning(fmt.Sprintf("版本记录损坏，将先备份配置：%v", err))
		} else {
			hasMeta = true
		}
	}

	if hasUpgradeData(s.Dir) && (!hasMeta || prevMeta.AppVersion != appVersion || prevMeta.SchemaVersion < CurrentSchemaVersion) {
		if err := s.createUpgradeBackup(prevMeta, hasMeta, appVersion); err != nil {
			return err
		}
	}

	if !hasMeta || prevMeta.AppVersion != appVersion || prevMeta.SchemaVersion != CurrentSchemaVersion || prevMeta.StorageID != StorageID {
		nextMeta := StorageMeta{
			StorageID:     StorageID,
			SchemaVersion: CurrentSchemaVersion,
			AppVersion:    appVersion,
			UpdatedAt:     time.Now().UTC(),
		}
		if err := Write(metaPath, nextMeta); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) createUpgradeBackup(prevMeta StorageMeta, hasMeta bool, appVersion string) error {
	prevVer := "legacy"
	if hasMeta && strings.TrimSpace(prevMeta.AppVersion) != "" {
		prevVer = sanitizeVersionToken(prevMeta.AppVersion)
	}
	newVer := sanitizeVersionToken(appVersion)

	backupRoot := filepath.Join(s.Dir, "backups")
	name := fmt.Sprintf("pre-%s-to-%s-%s", prevVer, newVer, time.Now().Format("20060102-150405"))
	backupDir := filepath.Join(backupRoot, name)
	if _, err := os.Stat(backupDir); err == nil {
		backupDir = filepath.Join(backupRoot, fmt.Sprintf("%s-%d", name, time.Now().UnixNano()))
	}
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return err
	}

	for _, name := range []string{"registry.json", "jobs.json", "defaults.json", "ffmpeg.json", "storage-meta.json"} {
		src := filepath.Join(s.Dir, name)
		if Exists(src) {
			if err := Copy(src, filepath.Join(backupDir, name)); err != nil {
				return err
			}
		}
	}

	for _, ref := range s.References() {
		if ref.ID == "" || !validID.MatchString(ref.ID) || ref.Root == "" {
			continue
		}
		projDst := filepath.Join(backupDir, "projects", ref.ID)
		for _, name := range []string{"project.json", "script.json"} {
			src := filepath.Join(ref.Root, name)
			if Exists(src) {
				if err := Copy(src, filepath.Join(projDst, name)); err != nil {
					return err
				}
			}
		}
		prodManifest := filepath.Join(ref.Root, "production", "manifest.json")
		if Exists(prodManifest) {
			if err := Copy(prodManifest, filepath.Join(projDst, "production", "manifest.json")); err != nil {
				return err
			}
		}
		rootManifest := filepath.Join(ref.Root, "manifest.json")
		if Exists(rootManifest) {
			if err := Copy(rootManifest, filepath.Join(projDst, "manifest.json")); err != nil {
				return err
			}
		}
	}

	return pruneUpgradeBackups(backupRoot, maxUpgradeBackups)
}

func pruneUpgradeBackups(backupRoot string, keep int) error {
	entries, err := os.ReadDir(backupRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	type item struct {
		name    string
		modTime time.Time
	}
	var items []item
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "pre-") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		items = append(items, item{name: entry.Name(), modTime: info.ModTime()})
	}
	if len(items) <= keep {
		return nil
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].modTime.Equal(items[j].modTime) {
			return items[i].modTime.After(items[j].modTime)
		}
		return items[i].name > items[j].name
	})
	for _, old := range items[keep:] {
		_ = os.RemoveAll(filepath.Join(backupRoot, old.name))
	}
	return nil
}

func hasUpgradeData(dir string) bool {
	for _, name := range []string{"registry.json", "jobs.json", "defaults.json", "ffmpeg.json"} {
		if Exists(filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}

func sanitizeVersionToken(v string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(v) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), ".-")
	if out == "" {
		return "unknown"
	}
	return out
}

func (s *Store) addWarning(msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Warnings = append(s.Warnings, msg)
}
