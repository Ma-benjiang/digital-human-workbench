package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/zalando/go-keyring"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

type setupVault map[string]string

func (v setupVault) Get(k string) (string, error) {
	if s, ok := v[k]; ok {
		return s, nil
	}
	return "", keyring.ErrNotFound
}
func (v setupVault) Set(k, s string) error { v[k] = s; return nil }
func (v setupVault) Delete(k string) error { delete(v, k); return nil }

func setupTestApp(t *testing.T, mode string) *app {
	t.Helper()
	s, err := studio.New(t.TempDir(), setupVault{})
	if err != nil {
		t.Fatal(err)
	}
	if mode != "" {
		if _, err := s.CreateProject("测试制作方式", mode); err != nil {
			t.Fatal(err)
		}
	}
	a := newApp(s, t.TempDir())
	t.Cleanup(a.cancel)
	a.switchTab("账号设置")
	return a
}

func TestModelSettingsStartEmptyAndApplyAcrossProjects(t *testing.T) {
	a := setupTestApp(t, providers.ModeTalkingHead)
	first := a.projectID
	second, err := a.store.CreateProject("旁白", providers.ModeVoiceoverBroll)
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1440, 960)
	for _, label := range []string{"千问", "MiniMax", "文案模型", "生图模型", "配音模型", "视频模型"} {
		if !tt.HasText(label) {
			t.Errorf("missing %s", label)
		}
	}
	for _, label := range []string{"工作空间", "地区", "接口地址", "本机剪辑", "制作方式", "音色 ID", "画面比例", "高级设置", "自然演绎"} {
		if tt.HasText(label) {
			t.Errorf("unexpected control %s", label)
		}
	}
	for _, stage := range setupStages {
		if v, _ := setupStage(a.config, stage.id); v != "" {
			t.Fatalf("preset vendor %s", v)
		}
		for _, v := range providers.SupportedVendors {
			if studio.Str(studio.Obj(studio.Obj(a.config[stage.id+"s"])[v])["model"]) != "" {
				t.Fatalf("preset model for %s", stage.id)
			}
		}
	}
	if err := tt.Click("文案供应商"); err != nil {
		t.Fatal(err)
	}
	saveShot(t, tt, "settings-select")
	if err := tt.Click("千问"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	v, params := setupStage(a.setupDraft, "text")
	if v != "aliyun" || params["model"] != "" {
		t.Fatalf("vendor selection %q %v", v, params)
	}
	if err := tt.Click("文案模型"); err != nil {
		t.Fatal(err)
	}
	tt.Type("qwen-plus")
	tt.Key(0, ui.KeyEscape)
	if params["model"] != "qwen-plus" || a.config["text_provider"] != "" {
		t.Fatalf("model draft %v", params)
	}
	chooseVideoModel(t, a, tt, "MiniMax", "MiniMax-H3-Lite")
	if err := tt.Click("任务记录"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("账号设置"); err != nil {
		t.Fatal(err)
	}
	if !a.modelsChanged() || !tt.HasText("MiniMax-H3-Lite") || a.config["video_provider"] != "" {
		t.Fatal("switching pages lost or applied the model draft")
	}
	scrollToClick(t, tt, "保存模型配置")
	for _, id := range []string{first, second.ID} {
		p, err := a.store.Load(id)
		if err != nil {
			t.Fatal(err)
		}
		if p.TextConfig()["model"] != "qwen-plus" || p.VideoConfig()["model"] != "MiniMax-H3-Lite" || p.Config["voice_provider"] != "" {
			t.Fatalf("settings failed: %s %v", a.message, studio.ModelSettings(p.Config))
		}
		data, err := os.ReadFile(filepath.Join(p.Ref.Root, "project.json"))
		if err != nil || strings.Contains(string(data), "provider") || strings.Contains(string(data), "base_url") {
			t.Fatal("project includes account details")
		}
	}
	if label, key := a.missingService("video"); label != "设置MiniMax密钥" || key != "MINIMAX_API_KEY" {
		t.Fatalf("video: %q %q", label, key)
	}
	if label, key := a.missingService("audio"); label != "选择配音模型" || key != "voice-model" {
		t.Fatalf("voice: %q %q", label, key)
	}
}

func TestPerVideoVoiceSelection(t *testing.T) {
	for _, mode := range []string{providers.ModeTalkingHead, providers.ModeVoiceoverBroll} {
		t.Run(mode, func(t *testing.T) {
			a := setupTestApp(t, mode)
			a.switchTab("开始创作")
			tt := ui.NewTester(a.view, 1440, 960)
			if err := tt.Click("台词与声音"); err != nil {
				t.Fatal(err)
			}
			if tt.HasText("上传参考音频") || studio.UsesReference(a.shot) {
				t.Fatal("native speech should be first")
			}
			scrollToClick(t, tt, "参考音频")
			if !studio.UsesReference(a.shot) || !tt.HasText("上传参考音频") || !tt.HasText("选择配音模型") || a.previewStage != "audio" {
				t.Fatalf("cannot use an upload without voice service: %v %s", a.shot, a.previewStage)
			}
			if !a.save() {
				t.Fatal(a.message)
			}
			p, err := a.store.Load(a.projectID)
			if err != nil || !studio.UsesReference(p.Script[0]) {
				t.Fatal("lost reference mode")
			}
			scrollToClick(t, tt, "原生生成")
			if studio.UsesReference(a.shot) || tt.HasText("上传参考音频") || a.previewStage == "audio" {
				t.Fatal("stale reference in native mode")
			}
		})
	}
}

func chooseVideoModel(t *testing.T, a *app, tt *ui.Tester, vendor, model string) {
	t.Helper()
	scrollToClick(t, tt, "视频供应商")
	if err := tt.Click(vendor); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	v, m := setupVideo(a.setupDraft)
	if providers.VendorLabel(v) != vendor || m != "" {
		t.Fatalf("selected provider %q with model %q", v, m)
	}
	scrollToClick(t, tt, "视频模型")
	if !tt.HasText(model) {
		t.Fatalf("%s catalog has no selectable %s", vendor, model)
	}
	if err := tt.Click(model); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, m := setupVideo(a.setupDraft); m != model {
		t.Fatalf("selected %q, want %q", m, model)
	}
}

func TestVideoModelPickerWithoutVideoCatalog(t *testing.T) {
	for _, tc := range []struct{ vendor, model string }{{"千问", "wan3.0-video"}, {"MiniMax", "MiniMax-H3"}} {
		t.Run(tc.vendor, func(t *testing.T) {
			a := setupTestApp(t, providers.ModeVoiceoverBroll)
			a.modelCache["minimax"] = studio.VendorModels{Models: []providers.ModelInfo{{ID: "MiniMax-M2.7", Category: "text"}}}
			a.modelCache["aliyun"] = studio.VendorModels{Models: []providers.ModelInfo{{ID: "qwen-plus", Category: "text"}}}
			tt := ui.NewTester(a.view, 1120, 720)
			chooseVideoModel(t, a, tt, tc.vendor, tc.model)
			scrollToClick(t, tt, "保存模型配置")
			reopened := newApp(a.store, t.TempDir())
			defer reopened.cancel()
			if v, m := setupVideo(reopened.config); providers.VendorLabel(v) != tc.vendor || m != tc.model {
				t.Fatalf("model not saved: %q %q", v, m)
			}
			if err := tt.Click("开始创作"); err != nil {
				t.Fatal(err)
			}
			if tt.HasText("画面比例") {
				t.Fatal("unexpected ratio selector")
			}
			if err := tt.Click("分镜与视频"); err != nil || !tt.HasText(tc.model) {
				t.Fatalf("missing selected model: %v", err)
			}
		})
	}
}

func TestVoicePickerIgnoresChatCatalogAndSavesOnlySupportedModels(t *testing.T) {
	for _, tc := range []struct {
		vendor  string
		models  []string
		retired string
	}{
		{"aliyun", []string{"qwen-audio-3.1-tts-plus", "qwen-audio-3.1-tts-flash", "qwen-audio-3.0-tts-plus", "qwen-audio-3.0-tts-flash"}, "qwen3-tts-flash"},
		{"minimax", []string{"speech-2.8-hd", "speech-2.8-turbo"}, "speech-2.6-hd"},
	} {
		t.Run(tc.vendor, func(t *testing.T) {
			a := setupTestApp(t, providers.ModeTalkingHead)
			a.modelCache[tc.vendor] = studio.VendorModels{Models: []providers.ModelInfo{{ID: tc.retired, Category: "voice"}}}
			if got := a.store.ModelOptions(a.modelCache, tc.vendor, "voice"); !slices.Equal(got, tc.models) {
				t.Fatalf("wrong voice options %v", got)
			}
			a.configureService("voice-model")
			tt := ui.NewTester(a.view, 1120, 720)
			scrollToClick(t, tt, "配音供应商")
			saveShot(t, tt, "voice-"+tc.vendor)
			if err := tt.Click(providers.VendorLabel(tc.vendor)); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			v, params := setupStage(a.setupDraft, "voice")
			if v != tc.vendor || params["model"] != "" {
				t.Fatalf("unexpected default: %v", params)
			}
			scrollToClick(t, tt, "配音模型")
			saveShot(t, tt, "list-"+tc.vendor)
			if tt.HasText(tc.retired) {
				t.Fatal("retired model visible")
			}
			for _, id := range tc.models {
				if !tt.HasText(id) {
					t.Fatalf("missing option %s", id)
				}
			}
			last := tc.models[len(tc.models)-1]
			if err := tt.Click(last); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if params["model"] != last {
				t.Fatalf("selection failed: %v", params)
			}
			scrollToClick(t, tt, "保存模型配置")
			p, err := a.store.Load(a.projectID)
			if err != nil || p.VoiceConfig()["model"] != last {
				t.Fatalf("save failed: %v %s", err, a.message)
			}
			p.VoiceConfig()["model"] = tc.retired
			if a.store.SaveModels(p.Config) == nil {
				t.Fatal("saved a retired model")
			}
			if err := studio.Write(filepath.Join(a.store.Dir, "models.json"), studio.ModelSettings(p.Config)); err != nil {
				t.Fatal(err)
			}
			p, err = a.store.Load(a.projectID)
			if err != nil || p.Config["voice_provider"] != "" {
				t.Fatalf("retired setting prevented fresh selection: %v", err)
			}
		})
	}
}

func TestApplyingCandidateKeepsVoiceDraft(t *testing.T) {
	a := setupTestApp(t, providers.ModeTalkingHead)
	a.switchTab("开始创作")
	if err := a.project.SaveDraftCandidates("[{\"spoken_text\":\"这款茶杯很轻。\"}]", 1); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	a.step = 1
	a.shot["use_reference"], a.shot["voice_id"], a.shot["voice_provider"] = true, "samplevoice", "aliyun"
	a.shot["voice_model"] = "qwen-audio-3.1-tts-plus"
	a.dirty = true
	a.applyCandidate(studio.Str(a.candidates[0]["id"]))
	if a.previewStage != "audio" || !studio.UsesReference(a.shot) || a.shot["voice_id"] != "samplevoice" || a.shot["t"] != "这款茶杯很轻。" {
		t.Fatalf("lost voice draft: %v %s", a.shot, a.message)
	}
}
