package studio

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProjectAcceptsPrime4K(t *testing.T) {
	s, _, id := performanceFixture(t, false)
	p := loadProject(t, s, id)
	p.Config["video_provider"], p.Config["resolution"] = "aliyun", "4K"
	cfg := Obj(Obj(p.Config["videos"])["aliyun"])
	cfg["model"] = "happywan-prime"
	if err := s.SaveModels(p.Config); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveConfig(id, p.Config); err != nil {
		t.Fatal(err)
	}
	p = loadProject(t, s, id)
	if p.Config["resolution"] != "4K" || p.MaxSpeechSeconds() != 45 {
		t.Fatalf("4K project was not kept: %v %.0f", p.Config["resolution"], p.MaxSpeechSeconds())
	}
}

func TestShootFramesAndRegenerationQuotes(t *testing.T) {
	s, e, id := performanceFixture(t, false)
	p := loadProject(t, s, id)
	shot := p.Script[0]
	shot["t"] = "看这里，瓶口有一道细纹。"
	if err := s.SaveScene(id, shot); err != nil {
		t.Fatal(err)
	}
	p.Config["video_provider"] = "aliyun"
	Obj(Obj(p.Config["videos"])["aliyun"])["model"] = "wan3.0-video"
	if err := s.SaveModels(p.Config); err != nil {
		t.Fatal(err)
	}
	q, err := e.PlanPerformance(id, "s01", 1, "", ShootOptions{Mode: "frames"})
	if err != nil || !strings.Contains(q.Notice, "开场画面") || strings.Contains(q.Notice, "水印") {
		t.Fatalf("frames quote: %v %s", err, q.Notice)
	}

	p = loadProject(t, s, id)
	p.Config["video_provider"], p.Config["resolution"] = "minimax", "768P"
	Obj(Obj(p.Config["videos"])["minimax"])["model"] = "MiniMax-H3"
	if err := s.SaveModels(p.Config); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveConfig(id, p.Config); err != nil {
		t.Fatal(err)
	}
	p = loadProject(t, s, id)
	shot = p.Script[0]
	path := filepath.Join(t.TempDir(), "take.mp4")
	if err := WriteFile(path, []byte("source take")); err != nil {
		t.Fatal(err)
	}
	p.Put("s01", "video", M{
		"status": "ready", "provider": "minimax", "task_id": "src-768",
		"started": time.Now().UTC().Format(time.RFC3339Nano),
		"config":  M{"model": "MiniMax-H3", "resolution": "768P", "base_url": "https://api.minimax.cn"},
		"take":    M{"batch": "batch-1", "native": true},
		"path":    path, "sha256": Hash(path), "fingerprint": p.videoFingerprint(shot),
	})
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	q, err = e.PlanPerformance(id, "s01", 1, "", ShootOptions{Mode: "regenerate"})
	if err != nil || !strings.Contains(q.Notice, "2K") || strings.Contains(q.Notice, "水印") || strings.Contains(q.Notice, "src-768") {
		t.Fatalf("regeneration quote: %v %s", err, q.Notice)
	}
}
