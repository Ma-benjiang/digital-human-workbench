package studio

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"koubo.workbench/internal/media"
	"koubo.workbench/internal/providers"
)

func performanceFixture(t *testing.T, voice bool) (*Store, *Engine, string) {
	t.Helper()
	s, e, ref := fixture(t)
	p := loadProject(t, s, ref.ID)
	shot := p.Script[0]
	shot["t"], shot["motion"] = "看这里，瓶口有一道细纹。", "轻轻抬眼"
	if voice {
		shot["voice_provider"], shot["voice_id"] = "aliyun", "existing-voice"
		shot["voice_model"] = p.VoiceConfig()["model"]
	}
	if err := s.SaveScene(ref.ID, shot); err != nil {
		t.Fatal(err)
	}
	p.Config["brief"] = "瓶口有一道细纹。"
	if err := s.SaveConfig(ref.ID, p.Config); err != nil {
		t.Fatal(err)
	}
	for kind, name := range map[string]string{"avatar": "talking-head.jpg", "product_image": "voiceover.jpg"} {
		if err := s.ImportAsset(ref.ID, kind, "../../resources/"+name); err != nil {
			t.Fatal(err)
		}
	}
	return s, e, ref.ID
}

func TestPerformanceSelectionAndExport(t *testing.T) {
	s, e, id := performanceFixture(t, false)
	ff := media.New(t.TempDir()).Detect()
	if !ff.Available {
		t.Skip("local FFmpeg unavailable")
	}
	clip := func(source string) []byte {
		t.Helper()
		path := filepath.Join(t.TempDir(), "样片.mp4")
		if out, err := exec.Command(ff.Path, "-f", "lavfi", "-i", source, "-f", "lavfi", "-i", "sine=frequency=440:d=3", "-c:v", "libx264", "-c:a", "aac", path).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	moving, frozen := clip("testsrc2=s=180x320:d=3"), clip("color=c=blue:s=180x320:d=3")
	q, err := e.PlanPerformance(id, "s01", 3, ff.Path, ShootOptions{})
	if err != nil || !strings.Contains(q.Notice, "视频 3 次") || len(s.JobList()) != 0 {
		t.Fatalf("invalid quote: %+v %v", q, err)
	}
	videos := 0
	e.Factory = func(_ string, _ M, _ string) providers.Adapter {
		return fakeAdapter{submit: func(in providers.Input) (providers.Result, error) {
			if in.Stage != "video" || !in.NativeSpeech || in.Audio != "" || len(in.Images) != 2 || in.Shot["motion"] != "轻轻抬眼" || in.Shot["t"] != "看这里，瓶口有一道细纹。" {
				return providers.Result{}, errors.New("unexpected video inputs")
			}
			videos++
			data := frozen
			if videos == 2 {
				data = moving
			}
			return providers.Result{Status: "succeeded", Extension: ".mp4", Data: data}, nil
		}}
	}
	if err := e.StartPerformance(q); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	lastStatus(t, s, "completed")
	p := loadProject(t, s, id)
	takes := p.Takes("s01")
	if len(takes) != 3 || videos != 3 || len(p.Record("s01", "audio")) != 0 {
		t.Fatalf("unexpected number of submissions: %d, takes %d", videos, len(takes))
	}
	for i, take := range takes {
		meta := Obj(take["take"])
		if meta["style"] != performanceStyles[i] || Bool(meta["recommended"]) != (i == 1) || !Bool(meta["native"]) {
			t.Fatalf("incorrect ranking or style: %v", meta)
		}
	}
	if p.Record("s01", "video")["path"] != takes[1]["path"] {
		t.Fatal("did not select the moving take")
	}
	ctx := context.Background()
	dst := filepath.Join(t.TempDir(), "成片.mp4")
	if s.ExportFile(ctx, id, "s01", dst, false, nil) == nil {
		t.Fatal("exported unreviewed take")
	}
	if err := s.Review(id, "s01", "video", true); err != nil {
		t.Fatal(err)
	}
	if err := s.ExportFile(ctx, id, "s01", dst, false, nil); err != nil {
		t.Fatal(err)
	}
	if Hash(dst) != Hash(Str(takes[1]["path"])) {
		t.Fatal("export changed video or soundtrack")
	}
	if err := s.SelectTake(id, "s01", Str(takes[0]["path"])); err != nil {
		t.Fatal(err)
	}
	p = loadProject(t, s, id)
	if Bool(Obj(p.Record("s01", "video")["review"])["accepted"]) || p.DisplayStatus(p.Script[0], "export") == "ready" || s.ExportFile(ctx, id, "s01", dst, true, nil) == nil {
		t.Fatal("selection kept an approval or exported a stale master")
	}
	if err := s.ImportAsset(id, "avatar", "../../resources/voiceover.jpg"); err != nil {
		t.Fatal(err)
	}
	if s.SelectTake(id, "s01", Str(takes[1]["path"])) == nil {
		t.Fatal("allowed a take with a different presenter")
	}
}

func TestModelVoiceIgnoresSavedVoiceAndAudio(t *testing.T) {
	s, e, id := performanceFixture(t, true)
	p := loadProject(t, s, id)
	shot := p.Script[0]
	shot["t"] = "看这里，瓶口有一道细纹。"
	if err := s.SaveScene(id, shot); err != nil {
		t.Fatal(err)
	}
	// The selected video model must work without the speech provider's key.
	if err := s.DeleteKey(providers.KeyName("aliyun")); err != nil {
		t.Fatal(err)
	}
	q, err := e.PlanPerformance(id, "s01", 1, "", ShootOptions{})
	if err != nil || strings.Contains(q.Notice, "配音 1 次") || !strings.Contains(q.Notice, "模型直接发声") {
		t.Fatalf("saved voice affected default: %v %s", err, q.Notice)
	}
	p = loadProject(t, s, id)
	path := filepath.Join(t.TempDir(), "original.wav")
	if err := WriteFile(path, []byte("private recording")); err != nil {
		t.Fatal(err)
	}
	p.Put("s01", "audio", M{"provider": "local", "status": "ready", "path": path, "sha256": Hash(path), "seconds": 4,
		"fingerprint": recordingFingerprint(shot, Hash(path)), "review": M{"accepted": false}})
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	shot["use_reference"] = true
	if err := s.SaveScene(id, shot); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PlanPerformance(id, "s01", 1, "", ShootOptions{}); err == nil {
		t.Fatal("unreviewed recording accepted")
	}
	delete(shot, "use_reference")
	if err := s.SaveScene(id, shot); err != nil {
		t.Fatal(err)
	}
	calls := 0
	e.Factory = func(_ string, _ M, _ string) providers.Adapter {
		return fakeAdapter{submit: func(in providers.Input) (providers.Result, error) {
			calls++
			if in.Stage != "video" || !in.NativeSpeech || in.Audio != "" || in.VoiceID != "" || in.Reference != "" || in.Shot["t"] != shot["t"] {
				return providers.Result{}, errors.New("unexpected voice submission")
			}
			return providers.Result{Status: "succeeded", Data: []byte("video"), Extension: ".mp4"}, nil
		}}
	}
	if err := e.StartPerformance(q); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	lastStatus(t, s, "completed")
	p = loadProject(t, s, id)
	if calls != 1 || p.Record("s01", "audio")["path"] != path || Bool(Obj(p.Record("s01", "audio")["review"])["accepted"]) {
		t.Fatal("recording overwritten, approved or synthesized unexpectedly")
	}
	shot = p.Script[0] // The take now owns the chosen portrait as its scene.
	if _, err := p.Require(shot, "video", false); err != nil {
		t.Fatal(err)
	}
	fp := p.Fingerprint(shot, "export")
	p.Record("s01", "audio")["sha256"] = "unrelated"
	shot["voice_id"] = "changed"
	if !p.videoMatches(shot, p.Record("s01", "video")) || fp != p.Fingerprint(shot, "export") {
		t.Fatal("unused voice inputs invalidated native take")
	}
	shot["t"] = "改成另一句。"
	if p.videoMatches(shot, p.Record("s01", "video")) {
		t.Fatal("script edit did not invalidate native take")
	}
}

func TestPerformanceWan3LimitFollowsVoiceChoice(t *testing.T) {
	s, e, id := performanceFixture(t, true)
	p := loadProject(t, s, id)
	p.Config["video_provider"], p.Config["resolution"] = "aliyun", "720P"
	cfg := Obj(Obj(p.Config["videos"])["aliyun"])
	cfg["model"], cfg["base_url"] = "wan3.0-video", providers.QwenAPI
	if err := s.SaveModels(p.Config); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveConfig(id, p.Config); err != nil {
		t.Fatal(err)
	}
	shot := p.Script[0]
	shot["t"] = strings.Repeat("看这里，瓶口有一道细纹。", 8) // About 20 seconds.
	if err := s.SaveScene(id, shot); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PlanPerformance(id, "s01", 1, "", ShootOptions{}); err != nil {
		t.Fatal(err)
	}
	shot["use_reference"] = true
	if err := s.SaveScene(id, shot); err != nil {
		t.Fatal(err)
	}
	p = loadProject(t, s, id)
	shot = p.Script[0]
	path := filepath.Join(t.TempDir(), "guide.wav")
	if err := WriteFile(path, []byte("short guide")); err != nil {
		t.Fatal(err)
	}
	p.Put("s01", "audio", M{"provider": "local", "status": "ready", "path": path, "sha256": Hash(path), "seconds": 8,
		"fingerprint": recordingFingerprint(shot, Hash(path)), "review": M{"accepted": true}})
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PlanPerformance(id, "s01", 1, "", ShootOptions{Seconds: 20}); err != nil {
		t.Fatalf("short guide should allow a longer Wan 3 take: %v", err)
	}
}

func TestPerformanceQuoteAndRecovery(t *testing.T) {
	s, e, id := performanceFixture(t, true)
	p := loadProject(t, s, id)
	shot := p.Script[0]
	shot["t"] = "看看瓶口的这一圈细纹。"
	if err := s.SaveScene(id, shot); err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{0, 4} {
		if _, err := e.PlanPerformance(id, "s01", count, "", ShootOptions{}); err == nil {
			t.Fatalf("accepted %d", count)
		}
	}
	shot["use_reference"] = true
	if err := s.SaveScene(id, shot); err != nil {
		t.Fatal(err)
	}
	if _, err := e.PlanPerformance(id, "s01", 1, "", ShootOptions{}); err == nil {
		t.Fatal("missing guide accepted")
	}
	submissions, polls := 0, 0
	e.Factory = func(_ string, _ M, _ string) providers.Adapter {
		return fakeAdapter{submit: func(in providers.Input) (providers.Result, error) {
			submissions++
			if in.Stage == "audio" {
				return providers.Result{Status: "succeeded", Data: []byte("audio"), Extension: ".wav"}, nil
			}
			if in.Stage != "video" || in.NativeSpeech || in.Audio == "" || in.Shot["t"] != shot["t"] || in.Shot["motion"] != shot["motion"] {
				return providers.Result{}, errors.New("wrong inputs")
			}
			return providers.Result{Status: "pending", TaskID: "paid"}, nil
		}, poll: func(stage, task string) (providers.Result, error) {
			polls++
			if task != "paid" || stage != "video" {
				t.Error("incorrect task receipt")
			}
			if polls == 1 {
				return providers.Result{}, errors.New("connection lost")
			}
			return providers.Result{Status: "succeeded", Extension: ".mp4", URL: "offline"}, nil
		}}
	}
	if err := e.Start(id, "audio", []string{"s01"}, 0, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	lastStatus(t, s, "completed")
	if _, err := e.PlanPerformance(id, "s01", 1, "", ShootOptions{}); err == nil {
		t.Fatal("unreviewed guide accepted")
	}
	if err := s.Review(id, "s01", "audio", true); err != nil {
		t.Fatal(err)
	}
	q, err := e.PlanPerformance(id, "s01", 1, "", ShootOptions{})
	if err != nil || !strings.Contains(q.Notice, "已确认的参考音频") {
		t.Fatalf("invalid plan: %v %s", err, q.Notice)
	}
	shot["motion"] = "说完轻轻抬眼"
	if err := s.SaveScene(id, shot); err != nil {
		t.Fatal(err)
	}
	if e.StartPerformance(q) == nil || len(s.JobList()) != 1 {
		t.Fatal("submitted a changed plan")
	}
	q, err = e.PlanPerformance(id, "s01", 1, "", ShootOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.StartPerformance(q); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	lastStatus(t, s, "interrupted")
	if _, err := e.PlanPerformance(id, "s01", 1, "", ShootOptions{}); err == nil {
		t.Fatal("accepted a new order while pending")
	}
	e.Recover()
	waitJob(t, e)
	p = loadProject(t, s, id)
	if polls != 2 || submissions != 2 || len(p.Takes("s01")) != 1 || p.Unresolved() || !Bool(Obj(p.Record("s01", "audio")["review"])["accepted"]) {
		t.Fatalf("recovery did not reuse paid task: polls=%d submissions=%d jobs=%v", polls, submissions, s.JobList())
	}
	if _, err = e.PlanPerformance(id, "s01", 1, "", ShootOptions{}); err != nil {
		t.Fatal(err)
	}
}
