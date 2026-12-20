package studio

import (
	"os/exec"
	"path/filepath"
	"testing"

	"koubo.workbench/internal/providers"
)

func TestHappyWanSingleProductProject(t *testing.T) {
	ff, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("requires ffmpeg")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	s, err := New(root, &memoryVault{values: map[string]string{}})
	must(err)
	ref, err := s.CreateProject("单图", providers.ModeVoiceoverBroll)
	must(err)
	load := func() *Project { return loadProject(t, s, ref.ID) }
	p := load()
	p.Config["video_provider"], p.Config["resolution"] = "aliyun", "1080P"
	cfg := Obj(Obj(p.Config["videos"])["aliyun"])
	cfg["model"] = "happywan"
	must(s.SaveModels(p.Config))
	if load().VideoConfig()["base_url"] != providers.QwenAPI {
		t.Fatal("expected the built-in Qwen endpoint")
	}
	shot := p.Script[0]
	shot["t"], shot["single_product"], shot["use_reference"] = "这款耳环是珍珠色。", true, true
	must(s.SaveScene(ref.ID, shot))
	must(s.SaveConfig(ref.ID, p.Config))
	must(s.ImportAsset(ref.ID, "product_image", "../../resources/voiceover.jpg"))
	voice := filepath.Join(root, "audio.wav")
	must(exec.Command(ff, "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:d=18", voice).Run())
	const id = "s01"
	must(s.ImportRecording(ref.ID, id, voice))
	must(s.Review(ref.ID, id, "audio", true))
	if _, err := load().Input(id, "video", 0); err == nil {
		t.Fatal("accepted unconfirmed image")
	}
	must(s.UseProductAsScene(ref.ID, id, 0))
	p = load()
	in, err := p.Input(id, "video", 0)
	must(err)
	if !p.SingleProduct(p.Script[0]) || len(in.Images) != 1 || in.Images[0] != in.Image || in.Shot["storyboard"] != nil || in.Seconds != 18 {
		t.Fatal("wrong single-product request")
	}
	must(providers.New(in.Provider, in.Config, "fixture").Validate(in))
	shot = p.Script[0]
	fp := p.Fingerprint(shot, "video")
	shot["motion"] = "ignored storyboard motion"
	if fp != p.Fingerprint(shot, "video") {
		t.Fatal("unused motion invalidated video")
	}
	shot["product_motion"] = "侧面柔光"
	if fp == p.Fingerprint(shot, "video") {
		t.Fatal("camera change reused previous video")
	}
	shot["single_product"] = false
	if _, err := p.Input(id, "video", 0); err == nil {
		t.Fatal("missing shots accepted in storyboard mode")
	}
}
