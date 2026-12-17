package main

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/zalando/go-keyring"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

type testVault struct{}

func (testVault) Get(string) (string, error) { return "", keyring.ErrNotFound }
func (testVault) Set(string, string) error   { return nil }
func (testVault) Delete(string) error        { return nil }

func saveShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	p := os.Getenv("KOUBO_TEST_SCREENSHOT")
	if p == "" {
		return
	}
	target := filepath.Join(p, name+".png")
	if strings.HasSuffix(p, ".png") {
		if name != "step2" {
			return
		}
		target = p
	}
	if e := os.MkdirAll(filepath.Dir(target), 0700); e != nil {
		t.Fatal(e)
	}
	f, e := os.Create(target)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = png.Encode(f, tt.Image()); e != nil {
		t.Fatal(e)
	}
}

func TestNativeWorkbenchNavigationAndEditing(t *testing.T) {
	s, e := studio.New(t.TempDir(), testVault{})
	if e != nil {
		t.Fatal(e)
	}
	ref, e := s.Create("口播测试项目")
	if e != nil {
		t.Fatal(e)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	tt := ui.NewTester(a.view, 1440, 960)

	for _, text := range []string{"数字人口播工作台", "口播测试项目", "产物预览", "主播形象与声音", "商品图片与卖点", "主播参考样稿", "避免带大片文字的电商列表截图", "新建项目", "删除项目", "新增口播", "删除当前"} {
		if !tt.HasText(text) {
			t.Errorf("step1 missing %q", text)
		}
	}
	if tt.HasText("素材库") || tt.HasText("小熊") || tt.HasText("一键用内置") {
		t.Fatal("removed builtin assets/library tab still visible in step1")
	}
	saveShot(t, tt, "step1")

	if e = tt.Click("写文案与选场景"); e != nil {
		t.Fatal(e)
	}
	for _, text := range []string{"生成候选文案", "口播台词", "画面描述", "自动轮换（推荐）"} {
		if !tt.HasText(text) {
			t.Errorf("step2 missing %q", text)
		}
	}
	if tt.HasText("快捷选用内置场景") {
		t.Fatal("removed builtin scenes still rendered in step2")
	}
	saveShot(t, tt, "step2")

	if e = tt.Click("本条标题"); e != nil {
		t.Fatal(e)
	}
	tt.Type("新标题")
	if !a.dirty {
		t.Fatal("editing was not tracked")
	}
	if !a.save() {
		t.Fatal(a.message)
	}
	p, _ := s.Load(ref.ID)
	if studio.Str(p.Script[0]["title"]) == "第一条口播" {
		t.Fatal("editing not saved")
	}

	// Verify candidate pool UI appears cleanly with per-item selection actions
	if err := p.SaveDraftCandidates(`[{"hook_type":"细节观察","title":"候选测试","t":"你看这个细节，摆在桌上很有意思。","scene":"桌面场景","visual_action":"自然点头"}]`, 1); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	if e = tt.Click("写文案与选场景"); e != nil {
		t.Fatal(e)
	}
	for _, text := range []string{"AI 候选文案", "用到当前这条", "加入视频列表"} {
		if !tt.HasText(text) {
			t.Errorf("candidate pool missing %q", text)
		}
	}
	saveShot(t, tt, "step2-candidates")
	_ = s.ClearCandidates(ref.ID)
	a.refresh()

	if e = tt.Click("配音与做视频"); e != nil {
		t.Fatal(e)
	}
	for _, text := range []string{"生成本人配音", "生成 15 秒数字人视频", "当前视频引擎"} {
		if !tt.HasText(text) {
			t.Errorf("step3 missing %q", text)
		}
	}
	if tt.HasText("批量制作") {
		t.Fatal("batch card should be moved out of single-shot step3")
	}
	saveShot(t, tt, "step3")

	if e = tt.Click("导出成品"); e != nil {
		t.Fatal(e)
	}
	for _, text := range []string{"导出成品 MP4", "视频合成组件（FFmpeg）", "导出音轨策略"} {
		if !tt.HasText(text) {
			t.Errorf("step4 missing %q", text)
		}
	}
	if tt.HasText("批量导出") || tt.HasText("批量保存原片") {
		t.Fatal("batch export buttons should be removed")
	}
	saveShot(t, tt, "step4")

	if e = tt.Click("账号设置"); e != nil {
		t.Fatal(e)
	}
	for _, text := range []string{"第 1 步 · 填写服务商 API Key", "阿里百炼", "MiniMax", "字节火山引擎", "高性价比套餐（推荐）", "刷新可用模型", "显示全部模型"} {
		if !tt.HasText(text) {
			t.Errorf("settings missing %q", text)
		}
	}
	if tt.HasText("小米 MiMo") || tt.HasText("OpenAI") {
		t.Fatal("removed vendors still rendered in settings")
	}
	saveShot(t, tt, "settings")

	if e = tt.Click("文案模型"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("qwen-max") {
		t.Fatal("model combobox popup did not open")
	}
	saveShot(t, tt, "settings-popup")

	if e = tt.Click("qwen-max"); e != nil {
		t.Fatal(e)
	}
	if studio.Str(studio.Obj(studio.Obj(a.config["texts"])["aliyun"])["model"]) != "qwen-max" {
		t.Fatalf("model combobox choice did not apply: %v", a.config["texts"])
	}

	if e = tt.Click("只用阿里一个 Key"); e != nil {
		t.Fatal(e)
	}
	if studio.Str(a.config["video_provider"]) != "aliyun" ||
		studio.Str(studio.Obj(studio.Obj(a.config["videos"])["aliyun"])["model"]) != "wan2.2-s2v" ||
		studio.Str(a.config["resolution"]) != "720P" {
		t.Fatalf("aliyun bundle preset did not apply: %v", a.config)
	}

	if e = tt.Click("任务记录"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("任务记录") || !tt.HasText("还没有任务记录") {
		t.Fatal("tasks view did not render expected sections")
	}
	if tt.HasText("批量制作队列") || tt.HasText("批量生成") {
		t.Fatal("batch queue should be removed from tasks view")
	}
	saveShot(t, tt, "tasks")
}

func TestDefaultSettingsAndWelcomeWithoutProject(t *testing.T) {
	s, e := studio.New(t.TempDir(), testVault{})
	if e != nil {
		t.Fatal(e)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	tt := ui.NewTester(a.view, 1120, 720)
	if !tt.HasText("欢迎使用数字人口播工作台") || !tt.HasText("新建真人口播项目") || !tt.HasText("新建不出镜旁白带货") {
		t.Fatal("welcome screen missing")
	}
	if tt.HasText("昨天的小熊") || tt.HasText("素材库") {
		t.Fatal("welcome screen still shows removed builtin assets")
	}
	saveShot(t, tt, "welcome-1120")

	if e = tt.Click("账号设置"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("账号设置") || !tt.HasText("阿里百炼") {
		t.Fatal("settings unavailable before first project")
	}
}

func TestResolveDataDirPreservesLegacyData(t *testing.T) {
	t.Run("fresh install uses stable bundle id regardless of display name", func(t *testing.T) {
		base := t.TempDir()
		futureDir := filepath.Join(base, "未来新名字")
		want := filepath.Join(base, stableStorageID)
		if got := resolveDataDir(futureDir); got != want {
			t.Fatalf("fresh install got %q want %q", got, want)
		}
	})

	t.Run("legacy display dir beats window-state-only current dir", func(t *testing.T) {
		base := t.TempDir()
		newDir := filepath.Join(base, "数字人口播工作台")
		legacyDir := filepath.Join(base, "口播工作台")
		_ = os.MkdirAll(newDir, 0700)
		_ = os.MkdirAll(legacyDir, 0700)
		if err := os.WriteFile(filepath.Join(newDir, "window-state.json"), []byte(`{"width":1440}`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(legacyDir, "registry.json"), []byte("[]"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := resolveDataDir(newDir); got != legacyDir {
			t.Fatalf("legacy fallback got %q want %q", got, legacyDir)
		}
	})

	t.Run("stable bundle dir stays primary after future renames", func(t *testing.T) {
		base := t.TempDir()
		stableDir := filepath.Join(base, stableStorageID)
		futureDir := filepath.Join(base, "未来新名字")
		_ = os.MkdirAll(stableDir, 0700)
		if err := os.WriteFile(filepath.Join(stableDir, "registry.json"), []byte("[]"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := resolveDataDir(futureDir); got != stableDir {
			t.Fatalf("stable dir got %q want %q", got, stableDir)
		}
	})

	t.Run("current display dir preserved when renamed in future", func(t *testing.T) {
		base := t.TempDir()
		currentDir := filepath.Join(base, "数字人口播工作台")
		futureDir := filepath.Join(base, "未来新名字")
		_ = os.MkdirAll(currentDir, 0700)
		if err := os.WriteFile(filepath.Join(currentDir, "registry.json"), []byte("[]"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := resolveDataDir(futureDir); got != currentDir {
			t.Fatalf("current display dir fallback got %q want %q", got, currentDir)
		}
	})
}

func TestResolveCacheDirStableAndLegacy(t *testing.T) {
	t.Run("fresh install uses stable bundle id", func(t *testing.T) {
		base := t.TempDir()
		futureCache := filepath.Join(base, "未来新名字")
		want := filepath.Join(base, stableStorageID)
		if got := resolveCacheDir(futureCache); got != want {
			t.Fatalf("fresh cache got %q want %q", got, want)
		}
	})

	t.Run("reuses cached ffmpeg in legacy dir", func(t *testing.T) {
		base := t.TempDir()
		currentCache := filepath.Join(base, "数字人口播工作台")
		legacyCache := filepath.Join(base, "口播工作台")
		_ = os.MkdirAll(filepath.Join(legacyCache, "ffmpeg"), 0700)
		if err := os.WriteFile(filepath.Join(legacyCache, "ffmpeg", "ffmpeg"), []byte("bin"), 0700); err != nil {
			t.Fatal(err)
		}
		if got := resolveCacheDir(currentCache); got != legacyCache {
			t.Fatalf("legacy cache got %q want %q", got, legacyCache)
		}

		// Stable dir takes priority once populated.
		stableCache := filepath.Join(base, stableStorageID)
		_ = os.MkdirAll(filepath.Join(stableCache, "ffmpeg"), 0700)
		if err := os.WriteFile(filepath.Join(stableCache, "ffmpeg", "ffmpeg"), []byte("bin"), 0700); err != nil {
			t.Fatal(err)
		}
		if got := resolveCacheDir(filepath.Join(base, "未来新名字")); got != stableCache {
			t.Fatalf("stable cache got %q want %q", got, stableCache)
		}
	})
}

func TestStep2TextFeedbackAndJobMessageSync(t *testing.T) {
	s, e := studio.New(t.TempDir(), testVault{})
	if e != nil {
		t.Fatal(e)
	}
	ref, e := s.Create("候选状态测试")
	if e != nil {
		t.Fatal(e)
	}
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.State["text"] = studio.M{
		"status":  "uncertain",
		"message": "网络请求未完成（连接被拒绝）",
	}
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}

	a := newApp(s, t.TempDir())
	defer a.cancel()
	tt := ui.NewTester(a.view, 1440, 960)

	if e = tt.Click("写文案与选场景"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("生成候选文案未完成：网络请求未完成（连接被拒绝）") {
		t.Fatal("Step 2 missing inline text error banner")
	}
	if !tt.HasText("可直接点击上方「生成候选文案」重试") {
		t.Fatal("Step 2 missing retry hint")
	}
	saveShot(t, tt, "step2-error")

	// Changing hook_type and saving is not blocked by legacy uncertain text status.
	a.config["hook_type"] = "日常场景"
	a.dirty = true
	if !a.save() {
		t.Fatalf("a.save() blocked by historical uncertain text status: %s", a.message)
	}

	// Job transition updates footer message accurately instead of staying stuck on "操作完成".
	s.Jobs = append(s.Jobs, studio.Job{
		ID:      "job-text-fail",
		Project: ref.ID,
		Stage:   "text",
		Status:  "failed",
		Message: "连接或响应超时",
	})
	a.refresh()
	if a.message != "文案失败：连接或响应超时" {
		t.Fatalf("a.message=%q want 文案失败：连接或响应超时", a.message)
	}

	// Completing a text job populates candidates message and clears inline error on Step 2.
	p, _ = s.Load(ref.ID)
	if err := p.SaveDraftCandidates(`[
		{"hook_type":"日常场景","title":"A","t":"睡前卸妆最怕糊眼睛，试试这款水感洁颜油。"},
		{"hook_type":"细节观察","title":"B","t":"你看这个浅绿色细长瓶身，用起来干净清爽。"}
	]`, 2); err != nil {
		t.Fatal(err)
	}
	p.State["text"] = studio.M{"status": "ready", "message": ""}
	_ = p.Save()
	s.Jobs = append(s.Jobs, studio.Job{
		ID:      "job-text-ok",
		Project: ref.ID,
		Stage:   "text",
		Status:  "completed",
		Message: "已完成",
	})
	a.textError = "stale error"
	a.refresh()
	if a.message != "已生成 2 条候选文案，请在下方「AI 候选文案」中挑选采纳" {
		t.Fatalf("unexpected completion message: %q", a.message)
	}
	if a.textError != "" {
		t.Fatalf("expected textError cleared on completion, got %q", a.textError)
	}
	if e = tt.Click("写文案与选场景"); e != nil {
		t.Fatal(e)
	}
	if tt.HasText("生成候选文案未完成") {
		t.Fatal("error banner should clear once text succeeds")
	}
	if !tt.HasText("AI 候选文案（共 2 条，请挑选采纳）") {
		t.Fatal("candidate pool not rendered after completion")
	}
}

func TestCloseGuardNeverTrapsUser(t *testing.T) {
	s, e := studio.New(t.TempDir(), testVault{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Create("退出保护测试"); e != nil {
		t.Fatal(e)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()

	promptCount := 0
	lastReason := ""
	a.promptQuitFn = func(reason string) {
		promptCount++
		lastReason = reason
	}

	// 1. Clean state allows closing immediately.
	a.dirty = false
	if !a.canClose(false) {
		t.Fatal("expected clean app to allow closing")
	}

	// 2. Dirty state with valid edits auto-saves and allows closing.
	a.dirty = true
	a.config["hook_type"] = "日常场景"
	if !a.canClose(false) {
		t.Fatalf("expected valid dirty app to auto-save and close: %s", a.message)
	}
	if a.dirty {
		t.Fatal("expected dirty flag cleared after auto-save")
	}

	// 3. Dirty state whose save fails opens discard-and-quit prompt once, and forceQuit exits cleanly.
	a.dirty = true
	a.working = true
	if a.canClose(false) {
		t.Fatal("expected initial close with failing save to wait for confirmation")
	}
	if promptCount != 1 || lastReason == "" {
		t.Fatalf("expected 1 prompt with reason, got count=%d reason=%q", promptCount, lastReason)
	}
	if a.canClose(false) {
		t.Fatal("expected duplicate close while prompting to wait without re-prompting")
	}
	if promptCount != 1 {
		t.Fatalf("expected no duplicate prompt while closePrompting=true, got %d", promptCount)
	}

	// 4. Confirming discard sets forceQuit so subsequent Quit/Close succeeds.
	a.forceQuit = true
	a.closePrompting = false
	if !a.canClose(false) {
		t.Fatal("expected forceQuit=true to bypass save and close")
	}

	// 5. OS sessionEnding never blocks or prompts even when save fails.
	a.forceQuit = false
	a.closePrompting = false
	a.dirty = true
	a.working = true
	if !a.canClose(true) {
		t.Fatal("expected sessionEnding=true to never block quit")
	}
	if promptCount != 1 {
		t.Fatalf("expected sessionEnding=true to not open dialog, got promptCount=%d", promptCount)
	}
}

func scrollToClick(t *testing.T, tt *ui.Tester, target string) {
	t.Helper()
	for i := 0; i < 10; i++ {
		if err := tt.Click(target); err == nil {
			return
		}
		tt.Scroll(520, 520, 0, -400)
	}
	for i := 0; i < 10; i++ {
		tt.Scroll(520, 520, 0, 400)
		if err := tt.Click(target); err == nil {
			return
		}
	}
	if err := tt.Click(target); err != nil {
		t.Fatal(err)
	}
}

func TestVoiceoverBrollWorkbenchUI(t *testing.T) {
	s, e := studio.New(t.TempDir(), testVault{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Create("口播对比项目"); e != nil {
		t.Fatal(e)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	tt := ui.NewTester(a.view, 1440, 960)

	// 1. Open 新建项目 modal, select 不出镜旁白带货 mode card, save new-modal screenshot.
	if e = tt.Click("新建项目"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("真人口播带货") || !tt.HasText("不出镜旁白带货") {
		t.Fatal("newProjectModal missing creation mode cards")
	}
	if e = tt.Click("不出镜旁白带货"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("创建旁白带货项目") {
		t.Fatal("voiceover_broll CTA missing after mode card click")
	}
	saveShot(t, tt, "new-modal")
	if e = tt.Click("取消"); e != nil {
		t.Fatal(e)
	}

	// 2. Create voiceover_broll project and walk steps 1..4.
	ref, e := s.CreateWithMode("珍珠耳环旁白带货", providers.ModeVoiceoverBroll)
	if e != nil {
		t.Fatal(e)
	}
	a.selectProject(ref.ID)
	if e = tt.Click("开始创作"); e != nil {
		t.Fatal(e)
	}

	for _, want := range []string{"15秒旁白带货", "商品图片与卖点（必填）", "画外音声音准备（必填）", "佩戴 / 手部展示模特参考照（可选 · 不开口说话）", "下一步：写旁白与配分镜 →"} {
		if !tt.HasText(want) {
			t.Errorf("broll step1 missing %q", want)
		}
	}
	if tt.HasText("素材库") || tt.HasText("一键用内置") || tt.HasText("小熊") {
		t.Fatal("removed builtin presets visible in broll step1")
	}
	saveShot(t, tt, "broll-step1")

	if e = tt.Click("写旁白与配分镜"); e != nil {
		t.Fatal(e)
	}
	for _, want := range []string{"画外音旁白台词", "分镜与多场景参考图（严格 3–4 张不同场景图，不支持单张）", "一键生成全部分镜图", "镜 1（0-3s）", "镜 4（12-15s）", "删除此镜", "转场方式", "用商品原图"} {
		if !tt.HasText(want) {
			t.Errorf("broll step2 missing %q", want)
		}
	}

	// Editing a storyboard field must stay focused/mutable and persist via save().
	scrollToClick(t, tt, "本镜环境声 / 物理音效")
	tt.Type("清晨微风与丝绸轻拂")
	if !a.dirty {
		t.Fatal("editing storyboard slot did not mark app dirty")
	}
	if !a.save() {
		t.Fatalf("save failed after storyboard edit: %s", a.message)
	}
	p, _ := s.Load(ref.ID)
	if !strings.Contains(studio.Str(p.ShotStoryboard(p.Script[0])[0]["sfx"]), "清晨微风") {
		t.Fatalf("storyboard slot edit not persisted: %+v", p.ShotStoryboard(p.Script[0])[0])
	}

	// Remove 4th slot -> 3 slots remain and "+ 添加第 4 镜" appears; add it back -> 4 slots again.
	scrollToClick(t, tt, "删除此镜")
	if tt.HasText("镜 4（") || !tt.HasText("+ 添加第 4 镜") {
		t.Fatal("removing 4th slot did not update storyboard slot list")
	}
	scrollToClick(t, tt, "+ 添加第 4 镜")
	if !tt.HasText("镜 4（12-15s）") || !a.save() {
		t.Fatalf("re-adding 4th slot failed: %s", a.message)
	}
	tt.Frame()
	saveShot(t, tt, "broll-step2")

	// Step 3: voiceover + multi-scene video + S2V incompatibility warning.
	if e = tt.Click("配音与做视频"); e != nil {
		t.Fatal(e)
	}
	for _, want := range []string{"生成画外音旁白", "生成 15 秒旁白带货视频", "分镜图已通过 0 / 4 张", "声音合成方式", "轻混环境声 + 独立清晰旁白（推荐）"} {
		if !tt.HasText(want) {
			t.Errorf("broll step3 missing %q", want)
		}
	}
	saveShot(t, tt, "broll-step3")

	a.config["video_provider"] = "aliyun"
	studio.Obj(studio.Obj(a.config["videos"])["aliyun"])["model"] = "wan2.2-s2v"
	tt.Frame()
	if !tt.HasText("不支持不出镜多图旁白带货") {
		t.Fatal("expected wan2.2-s2v incompatibility warning in broll step3")
	}
	scrollToClick(t, tt, "切换 MiniMax H3-Lite")
	if studio.Str(a.config["video_provider"]) != "minimax" {
		t.Fatalf("expected quick switch to minimax, got %v", a.config["video_provider"])
	}

	// Step 4: Export audio track strategy includes mix preset.
	if e = tt.Click("导出成品"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("导出成品 MP4") || !tt.HasText("导出音轨策略") {
		t.Fatal("broll step4 missing export headings")
	}
	if tt.HasText("批量导出") || tt.HasText("批量保存原片") {
		t.Fatal("broll step4 should not show batch export buttons")
	}
	saveShot(t, tt, "broll-step4")
	scrollToClick(t, tt, "自动防偏移（对口型用原配音 / 生成视频保原轨）")
	if !tt.HasText("旁白 + 轻混原片环境声/配乐（旁白带货推荐）") {
		t.Fatal("broll step4 export audio strategy popup missing mix option")
	}
	if e = tt.Click("旁白 + 轻混原片环境声/配乐（旁白带货推荐）"); e != nil {
		t.Fatal(e)
	}
	if studio.Str(studio.Obj(a.config["output"])["audio_track"]) != "mix" {
		t.Fatalf("expected output audio_track mix after select, got %v", studio.Obj(a.config["output"])["audio_track"])
	}
}
