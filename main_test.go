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

	for _, text := range []string{"数字人口播工作台", "口播测试项目", "产物预览", "主播形象与声音", "商品图片与卖点", "参考样稿（可选）", "避免带大片文字的电商列表截图", "新建项目", "项目操作", "新增口播", "视频操作", "还需要：", "上传主播正面照"} {
		if !tt.HasText(text) {
			t.Errorf("step1 missing %q", text)
		}
	}
	if tt.HasText("素材库") || tt.HasText("小熊") || tt.HasText("一键用内置") {
		t.Fatal("removed builtin assets/library tab still visible in step1")
	}
	saveShot(t, tt, "step1")
	for _, menu := range []struct{ label, item string }{{"项目操作", "删除项目"}, {"视频操作", "删除当前视频"}} {
		if err := tt.Click(menu.label); err != nil {
			t.Fatal(err)
		}
		if !tt.HasText(menu.item) && !strings.Contains(strings.Join(tt.Menu(), " "), menu.item) {
			t.Fatalf("missing %s in %s", menu.item, menu.label)
		}
		tt.Key(0, ui.KeyEscape)
	}

	if e = tt.Click("写文案与选场景"); e != nil {
		t.Fatal(e)
	}
	if tt.HasText("生成候选文案") {
		t.Fatal("manual writing should start without AI controls")
	}
	if err := tt.Click("AI 帮我写"); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"生成候选文案", "口播台词", "画面描述", "自动轮换（推荐）", "建议 60–72 字"} {
		if !tt.HasText(text) {
			t.Errorf("step2 missing %q", text)
		}
	}
	if tt.HasText("快捷选用内置场景") {
		t.Fatal("removed builtin scenes still rendered in step2")
	}
	saveShot(t, tt, "step2")

	scrollToClick(t, tt, "收起候选")
	if e = tt.Click("台词内容"); e != nil {
		t.Fatal(e)
	}
	const script = "一瓶清淡的木质香，放进随身包里刚刚好。"
	tt.Type(script)
	tt.Key(ui.Cmd, ui.KeyS)
	saved, err := s.Load(ref.ID)
	if err != nil || a.dirty || saved.Script[0]["t"] != script {
		t.Fatalf("keyboard save should store only the typed script: %v, %s", err, a.message)
	}
	const continuation = "再试试这支。"
	tt.Type(continuation)
	if !a.dirty || a.shot["t"] != script+continuation {
		t.Fatal("saving should keep the cursor in the script for continued typing")
	}
	if e = tt.Click("视频标题"); e != nil {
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
	if a.previewStage != "audio" {
		t.Fatal("production step should open the voice preview")
	}
	for _, text := range []string{"本人配音", "准备音色", "完善画面", "数字人视频", "更换模型"} {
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
	if a.previewStage != "export" {
		t.Fatal("export step should open the finished video preview")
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
	for _, text := range []string{"服务商 API Key", "阿里百炼", "MiniMax", "字节火山引擎", "阿里百炼 + MiniMax", "高级设置"} {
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

	if e = tt.Click("仅阿里百炼"); e != nil {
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

func TestAppearancePreservesDraftAndPersistsAcrossLaunches(t *testing.T) {
	s, err := studio.New(t.TempDir(), testVault{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := s.Create("外观切换")
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	tt := ui.NewTesterWith(a.view, 1120, 720, ui.TesterOptions{Preferences: ui.Preferences{TextScale: 2, HighContrast: true, ReduceMotion: true}})
	tt.UseScreenReader()
	assertChoice := func(label string) {
		t.Helper()
		for _, mode := range []string{"浅色模式", "深色模式"} {
			item, ok := tt.AccessByRole(ui.RoleRadio, mode)
			if !ok || item.Checked != (mode == label) || item.Bounds.W < 32 || item.Bounds.H < 32 {
				t.Fatalf("expected %s selected, got %+v", label, item)
			}
		}
	}
	assertChoice("深色模式")
	for _, label := range []string{"写文案与选场景", "台词内容"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	const draft = "这是一段还没保存的台词。"
	tt.Type(draft)
	if err := tt.Click("浅色模式"); err != nil {
		t.Fatal(err)
	}
	assertChoice("浅色模式")
	if !a.dirty || a.shot["t"] != draft || !tt.HasText("口播台词") {
		t.Fatal("appearance change lost the current draft or editor step")
	}
	saveShot(t, tt, "light-draft")
	reopened := newApp(s, t.TempDir())
	defer reopened.cancel()
	if reopened.projectID != ref.ID || reopened.shot["t"] == draft || reopened.appearance != "light" {
		t.Fatal("only the appearance preference should persist across relaunch")
	}
	tt.Key(0, ui.KeyRight)
	assertChoice("深色模式")
	if !a.dirty || a.shot["t"] != draft {
		t.Fatal("keyboard appearance change lost draft")
	}
}

func TestLargeTextAndHighContrastStillUsable(t *testing.T) {
	s, e := studio.New(t.TempDir(), testVault{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Create("对比度测试"); e != nil {
		t.Fatal(e)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	tt := ui.NewTesterWith(a.view, 1120, 720, ui.TesterOptions{Preferences: ui.Preferences{HighContrast: true, TextScale: 1.4}})
	for _, text := range []string{"数字人口播工作台", "准备素材", "写文案与选场景", "还需要：", "上传主播正面照"} {
		if !tt.HasText(text) {
			t.Errorf("scaled window missing %q", text)
		}
	}
	saveShot(t, tt, "step1-1120-contrast")
	tt.SetPreferences(ui.Preferences{HighContrast: true, TextScale: 2, ReduceMotion: true})
	tt.UseScreenReader()
	if err := tt.Click("配音与做视频"); err != nil {
		t.Fatal(err)
	}
	step, ok := tt.AccessByRole(ui.RoleButton, "配音与做视频")
	if !ok || step.Current != ui.CurrentStep || step.Offscreen || !step.Focusable {
		t.Fatalf("inaccessible step at double size: %+v", step)
	}
	action, found := tt.AccessByRole(ui.RoleButton, "填写台词")
	if !found || action.Disabled || action.Offscreen || !action.Focusable || !strings.Contains(action.Description, "配音") {
		t.Fatalf("missing script should explain the prerequisite and offer an accessible action: %+v", action)
	}
	if !tt.HasText("预览并确认全部画面") || tt.HasText("生成本人配音") {
		t.Fatal("production should explain missing images and withhold generation for an empty draft")
	}
	a.message = "画面已确认"
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Announcements(), " "), a.message) {
		t.Fatal("status change was not announced")
	}
	saveShot(t, tt, "step3-double-size")
	for range len(tt.AccessAll()) {
		if tt.Focused("填写台词") {
			break
		}
		tt.Key(0, ui.KeyTab)
	}
	tt.Key(0, ui.KeyEnter)
	if a.step != 1 || !tt.Focused("台词内容") {
		t.Fatal("keyboard shortcut did not move focus to the missing script")
	}
}

func TestDefaultSettingsAndWelcomeWithoutProject(t *testing.T) {
	s, e := studio.New(t.TempDir(), testVault{})
	if e != nil {
		t.Fatal(e)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	tt := ui.NewTester(a.view, 1120, 720)
	if !tt.HasText("创建商品视频") || !tt.HasText("真人口播带货") || !tt.HasText("不出镜旁白带货") {
		t.Fatal("welcome screen missing")
	}
	if tt.HasText("昨天的小熊") || tt.HasText("素材库") {
		t.Fatal("welcome screen still shows removed builtin assets")
	}
	saveShot(t, tt, "welcome-1120")
	if err := tt.Click("不出镜旁白带货"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("创建旁白带货项目") || a.newModal {
		t.Fatal("welcome must offer creation without a second mode selection")
	}

	if e = tt.Click("账号设置"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("账号设置") || !tt.HasText("阿里百炼") {
		t.Fatal("settings unavailable before first project")
	}
	scrollToClick(t, tt, "仅 MiniMax")
	if err := tt.Click("保存默认配置"); err != nil {
		t.Fatal(err)
	}
	if a.dirty {
		t.Fatal("saved settings are still marked unsaved")
	}
	reopened, err := studio.New(s.Dir, testVault{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := reopened.Create("首次创作")
	if err != nil {
		t.Fatal(err)
	}
	p, err := reopened.Load(ref.ID)
	if err != nil || p.Config["voice_provider"] != "minimax" {
		t.Fatalf("first project did not inherit saved defaults: %v", err)
	}
}

func TestTaskHistoryReturnsToOriginalShotAndStage(t *testing.T) {
	s, err := studio.New(t.TempDir(), testVault{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := s.CreateWithMode("旅行茶杯", providers.ModeVoiceoverBroll)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveScene(ref.ID, studio.DefaultBrollShot("s02", "户外展示")); err != nil {
		t.Fatal(err)
	}
	s.Jobs = []studio.Job{{ID: "job", Project: ref.ID, Stage: "image_3", IDs: []string{"s02"}, Status: "interrupted"}}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	*a.taskIDPtr("image_3") = "unrelated-id"
	tt := ui.NewTester(a.view, 1120, 720)
	for _, label := range []string{"任务记录", "回到对应项目"} {
		if err = tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if a.shotID != "s02" || a.step != 1 || a.storyboardSlot != 2 || a.previewStage != "image_3" || *a.taskIDPtr("image_3") != "" {
		t.Fatalf("wrong recovery target: %s, step %d, slot %d, preview %s", a.shotID, a.step, a.storyboardSlot, a.previewStage)
	}
	if action, ok := tt.AccessByRole(ui.RoleButton, "上传商品图以生成画面"); !ok || action.Offscreen {
		t.Fatal("the selected storyboard action is outside the viewport")
	}
	saveShot(t, tt, "task-target")
	a.selectShot("s01")
	if err = s.DeleteScene(ref.ID, "s02"); err != nil {
		t.Fatal(err)
	}
	a.tab = "任务记录"
	a.openJob(s.Jobs[0])
	if a.tab != "任务记录" || a.shotID != "s01" || !strings.Contains(a.message, "已移除") {
		t.Fatal("a missing shot should keep users in history with a recovery message")
	}
}

func TestProjectCreationAndStoryboardRecovery(t *testing.T) {
	s, err := studio.New(t.TempDir(), testVault{})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	defer a.stopPreview()
	tt := ui.NewTester(a.view, 1120, 720)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	click("项目名称")
	tt.Type("春日香气")
	click("创建真人口播项目")
	if a.project == nil || len(a.project.Script) != 1 || a.isBroll() {
		t.Fatalf("creation failed: %s", a.message)
	}
	first := a.projectID
	click("我的项目")
	click("新建项目")
	tt.Type("旅行茶杯")
	click("不出镜旁白带货")
	click("创建旁白带货项目")
	if a.newModal || !a.isBroll() || a.project.Ref.Name != "旅行茶杯" {
		t.Fatalf("new project: %s", a.message)
	}
	other := a.projectID
	a.project.Put(a.shotID, "image_3", studio.M{"status": "pending", "task_id": "existing"})
	if err := a.project.Save(); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportScene(first, "s01", "resources/icon.png"); err != nil {
		t.Fatal(err)
	}
	s.Jobs = []studio.Job{
		{ID: "resolved", Project: first, Stage: "image", IDs: []string{"s01"}, Status: "interrupted"},
		{ID: "unfinished", Project: other, Stage: "storyboard_images", IDs: []string{"s01"}, Status: "interrupted"},
	}
	a.refresh()
	click("切换项目")
	click("搜索项目")
	tt.Type("春日")
	if tt.HasText("旅行茶杯") {
		t.Fatal("nonmatching project still visible")
	}
	click("春日香气")
	click("任务记录")
	if tt.HasText("继续未完成任务") || !tt.HasText("已处理") {
		t.Fatal("history offered resubmission for a recovered or pending result")
	}
	click("需处理")
	if tt.HasText("春日香气") {
		t.Fatal("recovered result still needs attention")
	}
	click("前往恢复")
	if a.projectID != other || a.previewStage != "image_3" || !tt.HasText("恢复查询／下载") {
		t.Fatal("an empty frame took precedence over the pending one")
	}
	a.rememberWorkspace()
	restored := newApp(s, t.TempDir())
	defer restored.cancel()
	defer restored.stopPreview()
	if restored.projectID != other || restored.shotID != a.shotID || restored.step != 1 || restored.storyboardSlot != 2 || restored.previewStage != "image_3" {
		t.Fatal("lost the recovery position on restart")
	}
}

func TestReviewAndExportAvailability(t *testing.T) {
	s, err := studio.New(t.TempDir(), testVault{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := s.Create("审核与导出")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ImportScene(ref.ID, "s01", "resources/icon.png"); err != nil {
		t.Fatal(err)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	tt := ui.NewTester(a.view, 1440, 960)
	if err = tt.Click("放大查看"); err != nil || !tt.HasText("关闭大图") {
		t.Fatalf("open image: %v", err)
	}
	tt.Key(0, ui.KeyEscape)
	if a.zoomPreview || a.imageStepReady() || a.bitmap == nil {
		t.Fatal("closing the full image should return to the unapproved preview")
	}
	if err = tt.Click("满意，确认通过"); err != nil || !a.imageStepReady() {
		t.Fatalf("could not approve a local image without a provider key: %v", err)
	}
	if err = tt.Click("导出成品"); err != nil {
		t.Fatal(err)
	}
	checkExport := func(mp4, raw bool) {
		t.Helper()
		tt.Frame()
		for label, enabled := range map[string]bool{"导出当前视频 (MP4)": mp4, "直接保存模型原片": raw} {
			button, found := tt.AccessByRole(ui.RoleButton, label)
			if !found || button.Disabled == enabled {
				t.Fatalf("%s enabled = %t, want %t", label, found && !button.Disabled, enabled)
			}
		}
	}
	checkExport(false, false)
	p := a.project
	for _, stage := range []string{"audio", "video"} {
		path := filepath.Join(t.TempDir(), stage)
		if err = os.WriteFile(path, []byte(stage), 0600); err != nil {
			t.Fatal(err)
		}
		p.Put("s01", stage, studio.M{"path": path, "sha256": studio.Hash(path), "seconds": 12, "status": "ready", "fingerprint": p.Fingerprint(p.Script[0], stage), "review": studio.M{"accepted": true}})
	}
	if err = p.Save(); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	checkExport(false, true)
	a.ffStatus.Available = true
	checkExport(true, true)
	if err = s.Review(ref.ID, "s01", "video", false); err != nil {
		t.Fatal(err)
	}
	a.refresh()
	checkExport(false, false)
	if err = tt.Click("新增口播"); err != nil {
		t.Fatal(err)
	}
	saveShot(t, tt, "add-video")
	tt.Key(0, ui.KeyEscape)
	if a.newVideo || len(a.project.Script) != 1 || a.step != 3 || a.previewStage != "export" {
		t.Fatal("cancel should leave the original video in export")
	}
	if err := tt.Click("新增口播"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二支产品")
	if err := tt.Click("台词（可选）"); err != nil {
		t.Fatal(err)
	}
	tt.Type("这是另一款产品。")
	if err := tt.Click("创建并编辑"); err != nil {
		t.Fatal(err)
	}
	if len(a.project.Script) != 2 || a.shot["title"] != "第二支产品" || a.shot["t"] != "这是另一款产品。" {
		t.Fatal("new video did not retain its name and script")
	}
	if a.shotID == "s01" || !tt.HasText("口播台词") || a.previewStage != "image" || a.previewPath != "" {
		t.Fatal("adding a video from export should open the new script and its empty scene preview")
	}
	if !tt.Focused("台词内容") {
		t.Fatal("draft editor should receive focus")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	if err := tt.Click("准备素材"); err != nil || a.step != 0 || a.dirty || a.scriptReady() {
		t.Fatalf("empty script should save as an unfinished draft: %v / %s", err, a.message)
	}
	if err := a.prepareGenerate("audio", false); err == nil {
		t.Fatal("empty draft became eligible for generation")
	}
}

func TestRecoverWhileEditingWithKeyboard(t *testing.T) {
	s, err := studio.New(t.TempDir(), testVault{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := s.Create("恢复任务")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.Put("s01", "video", studio.M{"status": "uncertain", "provider": "minimax"})
	if err = p.Save(); err != nil {
		t.Fatal(err)
	}
	a := newApp(s, t.TempDir())
	defer a.cancel()
	a.shot["title"] = "保留这段修改"
	a.dirty = true
	tt := ui.NewTesterWith(a.view, 1120, 720, ui.TesterOptions{Preferences: ui.Preferences{TextScale: 1.4, ReduceMotion: true}})
	moveTo := func(label string) {
		t.Helper()
		for range len(tt.AccessAll()) {
			tt.Key(0, ui.KeyTab)
			if tt.Focused(label) {
				return
			}
		}
		t.Fatalf("could not tab to %q", label)
	}
	moveTo("配音与做视频")
	tt.Key(0, ui.KeyEnter)
	moveTo("原任务 ID")
	tt.Type("existing-video-id")
	moveTo("关联原任务")
	tt.Key(0, ui.KeyEnter)
	if !a.dirty || a.shot["title"] != "保留这段修改" || len(s.JobList()) != 0 {
		t.Fatal("resolving a task should preserve edits without submitting a job")
	}
	if a.project.Record("s01", "video")["task_id"] != "existing-video-id" {
		t.Fatal("existing task ID was not persisted")
	}
	moveTo("恢复查询／下载")
	saveShot(t, tt, "recovery-keyboard")
}

func TestStep2TextFeedbackAndJobMessageSync(t *testing.T) {
	s, e := studio.New(t.TempDir(), testVault{})
	if e != nil {
		t.Fatal(e)
	}
	if err := s.SaveKey(providers.KeyName("aliyun"), "local-test"); err != nil {
		t.Fatal(err)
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
		"status":  "failed",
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

	// A failed text draft can be edited and saved, then generated again.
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
	if !tt.HasText("2 条候选文案") {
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

	for _, want := range []string{"不出镜旁白", "商品图片与卖点", "旁白音色", "模特参考照（可选）", "下一步：写旁白与配分镜"} {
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
	for _, want := range []string{"旁白台词", "为 3–4 个镜头准备不同画面", "生成缺少的分镜图", "镜 1（0-3s）", "镜 4（12-15s）", "删除此镜", "用商品原图"} {
		if !tt.HasText(want) {
			t.Errorf("broll step2 missing %q", want)
		}
	}
	if e = tt.Click("镜 2（3-8s）"); e != nil {
		t.Fatal(e)
	}
	if !tt.HasText("转场方式") {
		t.Fatal("broll step2 missing 转场方式 on shot 2")
	}
	if e = tt.Click("镜 1（0-3s）"); e != nil {
		t.Fatal(e)
	}

	// Editing a storyboard field must stay focused/mutable and persist via save().
	scrollToClick(t, tt, "环境声与音效")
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

	// Remove 4th slot -> 3 slots remain and "添加第 4 镜" appears; add it back -> 4 slots again.
	scrollToClick(t, tt, "删除此镜")
	if tt.HasText("镜 4（") || !tt.HasText("添加第 4 镜") {
		t.Fatal("removing 4th slot did not update storyboard slot list")
	}
	scrollToClick(t, tt, "添加第 4 镜")
	if !tt.HasText("镜 4（12-15s）") || !a.save() {
		t.Fatalf("re-adding 4th slot failed: %s", a.message)
	}
	tt.Frame()
	saveShot(t, tt, "broll-step2")

	// Step 3: voiceover + multi-scene video + S2V incompatibility warning.
	if e = tt.Click("配音与做视频"); e != nil {
		t.Fatal(e)
	}
	for _, want := range []string{"画外音旁白", "填写台词", "旁白带货视频", "分镜图已通过 0 / 4 张", "声音合成方式", "独立旁白与环境声"} {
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
	scrollToClick(t, tt, "自动匹配")
	if !tt.HasText("配音混合原片声音") {
		t.Fatal("broll step4 export audio strategy popup missing mix option")
	}
	if e = tt.Click("配音混合原片声音"); e != nil {
		t.Fatal(e)
	}
	if studio.Str(studio.Obj(a.config["output"])["audio_track"]) != "mix" {
		t.Fatalf("expected output audio_track mix after select, got %v", studio.Obj(a.config["output"])["audio_track"])
	}
}
