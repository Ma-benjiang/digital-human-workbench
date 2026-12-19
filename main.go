package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/media"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
	_ "koubo.workbench/locales"
)

//go:embed resources/icon.png
var appIconPNG []byte

//go:embed resources/talking-head.jpg
var talkingHeadExample []byte

//go:embed resources/voiceover.jpg
var voiceoverExample []byte

type app struct {
	historyRows                            map[string]historyItem
	projectQuery, taskQuery, taskFilter    string
	newVideo                               bool
	videoName, videoScript, creationError  string
	projectList                            []projectSummary
	showDrafts                             bool
	appearance                             mygo.ThemeSource
	win                                    *mygo.Window
	store                                  *studio.Store
	engine                                 *studio.Engine
	ff                                     *media.Manager
	ffStatus                               media.Status
	ffCancel                               context.CancelFunc
	project                                *studio.Project
	refs                                   []studio.ProjectRef
	jobs                                   []studio.Job
	config, shot                           studio.M
	candidates                             []studio.M
	statuses                               map[string]map[string]string
	projectID, shotID, tab, previewStage   string
	step, previewTab, storyboardSlot       int
	showAdvanced, newModal, showReference  bool
	showAllModels, zoomPreview, showFFmpeg bool
	modalName, message                     string
	keys                                   map[string]string
	modelCache                             map[string]studio.VendorModels
	modelLoading                           map[string]bool
	dirty, working                         bool
	count, reuseID                         string
	enrolledVoice                          string
	taskIDs                                map[string]*string
	lastJobState, textError                string
	revealStage                            string
	jobStateReady                          bool
	forceQuit, closePrompting              bool
	modalMode                              string
	ffPath                                 atomic.Value
	promptQuitFn                           func(reason string)
	player                                 *ui.VideoPlayer
	sound                                  *audio.Player
	bitmap, logo                           *ui.Bitmap
	modeExamples                           [2]*ui.Bitmap
	thumbs                                 map[string]*ui.Bitmap
	previewPath, previewError, previewHash string
	projectLoad                            uint64
	ctx                                    context.Context
	cancel                                 context.CancelFunc
}

func newApp(s *studio.Store, cache string) *app {
	ctx, cancel := context.WithCancel(context.Background())
	a := &app{
		store:        s,
		engine:       studio.NewEngine(s),
		ff:           media.New(cache),
		keys:         map[string]string{},
		modelCache:   s.LoadModelCache(),
		modelLoading: map[string]bool{},
		thumbs:       map[string]*ui.Bitmap{},
		tab:          "开始创作",
		previewStage: "image",
		modalMode:    providers.ModeTalkingHead,
		count:        "3",
		ctx:          ctx,
		cancel:       cancel,
	}
	a.ffPath.Store("")
	a.engine.FFmpeg = func() string {
		v, _ := a.ffPath.Load().(string)
		return v
	}
	a.config, _ = s.Defaults()
	a.message = strings.Join(s.Warnings, "；")
	if err := studio.Read(filepath.Join(s.Dir, "appearance.json"), &a.appearance); err != nil || a.appearance != mygo.ThemeLight {
		a.appearance = mygo.ThemeDark
	}
	var settings struct{ Path string }
	if studio.Read(filepath.Join(s.Dir, "ffmpeg.json"), &settings) == nil {
		a.ff.Configured = settings.Path
	}
	a.restoreWorkspace()
	a.refresh()
	if a.project != nil {
		a.previewForStep()
	}
	return a
}

func (a *app) refresh() {
	a.refs = a.store.References()
	a.jobs = a.store.JobList()
	if a.project == nil && a.projectID != "" {
		known := false
		for _, ref := range a.refs {
			if ref.ID == a.projectID {
				known = true
				break
			}
		}
		if !known {
			a.projectID, a.shotID, a.step = "", "", 0
			a.selectScenePreview(0)
		}
	}
	if a.projectID == "" && len(a.refs) > 0 {
		a.projectID = a.refs[0].ID
	}
	if a.projectID != "" {
		p, e := a.store.Load(a.projectID)
		if e != nil {
			a.message = e.Error()
			return
		}
		a.showProject(p)
	} else {
		a.project = nil
		a.candidates = nil
		a.shot = nil
		a.shotID = ""
		a.statuses = nil
		if a.config == nil {
			a.config, _ = a.store.Defaults()
		}
	}
	a.syncLastJobMessage()
	if a.tab == "任务记录" {
		a.loadHistoryProjects()
	}
}

func (a *app) showProject(p *studio.Project) {
	a.project = p
	clear(a.thumbs)
	// Resolve the file-based voice fingerprint once per project refresh, outside drawing.
	a.enrolledVoice = ""
	if voices := studio.Obj(p.State["voices"]); len(voices) > 0 {
		a.enrolledVoice = studio.Str(studio.Obj(voices[p.VoiceKey()])["voice_id"])
	}
	previousCount := len(a.candidates)
	a.candidates = p.Candidates()
	textStatus := studio.Str(p.StageRecord("project", "text")["status"])
	if len(a.candidates) > 0 && previousCount == 0 || textStatus == "failed" || stageLocked(textStatus) {
		a.showDrafts = true
	}
	if a.shotID != "" {
		if _, err := p.Find(a.shotID); err != nil {
			a.shotID = ""
			a.step = 0
			a.selectScenePreview(0)
		}
	}
	if a.shotID == "" && len(p.Script) > 0 {
		a.shotID = studio.Str(p.Script[0]["id"])
	}
	if a.config == nil || !a.dirty {
		a.config = studio.Clone(p.Config)
		if shot, e := p.Find(a.shotID); e == nil {
			a.shot = studio.Clone(shot)
		} else {
			a.shot = nil
		}
	}
	if a.storyboardSlot > 0 && (!a.isBroll() || a.shot == nil || a.storyboardSlot >= len(p.ShotStoryboard(a.shot))) {
		a.selectScenePreview(0)
	}
	a.statuses = map[string]map[string]string{}
	checkStages := append(append([]string{}, studio.AllShotCheckStages...), "export", "raw_export")
	for _, shot := range p.Script {
		id := studio.Str(shot["id"])
		a.statuses[id] = map[string]string{}
		for _, stage := range checkStages {
			a.statuses[id][stage] = p.DisplayStatus(shot, stage)
		}
	}
	a.syncPreview()
}

func (a *app) syncLastJobMessage() {
	key := ""
	var last studio.Job
	if len(a.jobs) > 0 {
		last = a.jobs[len(a.jobs)-1]
		key = last.ID + ":" + last.Status
	}
	if !a.jobStateReady {
		a.lastJobState = key
		a.jobStateReady = true
		return
	}
	if key == "" || key == a.lastJobState {
		return
	}
	a.lastJobState = key
	name := stageNames[last.Stage]
	if name == "" {
		name = last.Stage
	}
	switch last.Status {
	case "queued", "running":
		a.message = "正在生成" + name + "…"
	case "completed":
		if last.Stage == "text" && last.Project == a.projectID {
			a.textError = ""
			a.message = fmt.Sprintf("已生成 %d 条候选文案，请在下方「AI 候选文案」中挑选采纳", len(a.candidates))
		} else {
			a.message = name + "已完成"
		}
	case "interrupted":
		a.message = name + "已中断：" + last.Message
	case "failed":
		msg := strings.TrimSpace(last.Message)
		if msg == "" {
			msg = statusName(last.Status)
		}
		a.message = name + "失败：" + msg
	}
}

func (a *app) syncPreview() {
	if a.project == nil || a.shotID == "" {
		a.stopPreview()
		return
	}
	if a.sound != nil && a.previewPath == a.project.Local(a.config["voice_reference"]) {
		return
	}
	stage := a.previewStage
	r := a.project.Record(a.shotID, stage)
	path := studio.Str(r["path"])
	if a.previewPath != "" {
		if a.isPreviewingRecord(stage, r) && a.previewHash == studio.Str(r["sha256"]) && studio.Exists(a.previewPath) && studio.Exists(path) {
			return
		}
		a.stopPreview()
	}
	if path != "" && (!studio.Exists(path) || a.statuses[a.shotID][stage] == "ready") {
		a.openPreview(stage)
	}
}

func (a *app) previewForStep() {
	stage := studio.ImageStageKey(a.storyboardSlot)
	switch a.step {
	case 2:
		stage = "audio"
		if status := a.statuses[a.shotID]["video"]; stageLocked(status) || a.audioStepReady() && status == "ready" {
			stage = "video"
		}
	case 3:
		stage = "export"
		if a.statuses[a.shotID]["export"] != "ready" && a.statuses[a.shotID]["raw_export"] == "ready" {
			stage = "raw_export"
		}
		if !a.step3Done() && a.statuses[a.shotID]["video"] == "ready" {
			stage = "video"
		}
	}
	if stage != a.previewStage || a.previewError != "" || a.sound != nil && !a.isPreviewingRecord("audio", a.project.Record(a.shotID, "audio")) {
		a.openPreview(stage)
	}
}

func (a *app) loadImagePreview(path string) {
	b, e := os.ReadFile(path)
	if e != nil {
		a.previewError = e.Error()
		return
	}
	bm, e := ui.DecodeBitmapScaled(b, 1000)
	if e != nil {
		a.previewError = e.Error()
		return
	}
	a.bitmap = bm
	a.previewPath = path
	a.previewError = ""
}

func (a *app) modeExample(i int) *ui.Bitmap {
	if a.modeExamples[i] == nil {
		data := talkingHeadExample
		if i == 1 {
			data = voiceoverExample
		}
		a.modeExamples[i], _ = ui.DecodeBitmapScaled(data, 900)
	}
	return a.modeExamples[i]
}

func (a *app) appLogo() *ui.Bitmap {
	if a.logo != nil {
		return a.logo
	}
	bm, err := ui.DecodeBitmapScaled(appIconPNG, 128)
	if err != nil {
		return nil
	}
	a.logo = bm
	return bm
}

func (a *app) fileThumb(path string) *ui.Bitmap {
	if path == "" {
		return nil
	}
	if bm, ok := a.thumbs[path]; ok {
		return bm
	}
	bm := decodeThumb(path, 480)
	a.thumbs[path] = bm
	return bm
}

func decodeThumb(path string, size int) *ui.Bitmap {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	bm, _ := ui.DecodeBitmapScaled(b, size)
	return bm
}

func (a *app) busy() bool { return a.working || a.store.Busy() }

func (a *app) setFFStatus(st media.Status) {
	a.ffStatus = st
	if st.Available {
		a.ffPath.Store(st.Path)
	} else {
		a.ffPath.Store("")
	}
}

func (a *app) isBroll() bool {
	return a.project != nil && a.project.IsVoiceoverBroll()
}

func (a *app) shotApprovedImageCount(id string) (approved, total int) {
	if a.project == nil || id == "" {
		return 0, 0
	}
	shot, err := a.project.Find(id)
	if err != nil {
		return 0, 0
	}
	st := a.statuses[id]
	if st == nil {
		return 0, 0
	}
	if !a.isBroll() {
		total = 1
		if st["image"] == "ready" && studio.Bool(studio.Obj(a.project.Record(id, "image")["review"])["accepted"]) {
			approved = 1
		}
		return approved, total
	}
	sb := a.project.ShotStoryboard(shot)
	if a.dirty && id == a.shotID && a.shot != nil {
		sb = a.ensureShotStoryboard()
	}
	total = len(sb)
	for i := range sb {
		key := studio.ImageStageKey(i)
		if st[key] == "ready" && studio.Bool(studio.Obj(a.project.Record(id, key)["review"])["accepted"]) {
			approved++
		}
	}
	return approved, total
}

func (a *app) shotAllImagesApproved(id string) bool {
	approved, total := a.shotApprovedImageCount(id)
	return total > 0 && approved == total
}

func (a *app) ensureShotStoryboard() []studio.M {
	if a.project == nil || a.shot == nil {
		return nil
	}
	if sb, ok := a.shot["storyboard"].([]studio.M); ok && len(sb) >= studio.MinStoryboardShots && len(sb) <= studio.MaxStoryboardShots {
		return sb
	}
	sb := a.project.ShotStoryboard(a.shot)
	a.shot["storyboard"] = sb
	return sb
}

func (a *app) anyKeyConfigured() bool {
	for _, k := range studio.KeyNames {
		if a.store.HasKey(k) {
			return true
		}
	}
	return false
}

func (a *app) modelBaseURL(vendor string) string {
	cfg := a.config
	if cfg == nil {
		cfg = studio.DefaultConfig()
	}
	return studio.Str(studio.Obj(studio.Obj(cfg["texts"])[vendor])["base_url"])
}

func (a *app) refreshVendorModels(vendor string) {
	v := providers.NormalizeVendor(vendor)
	if v == "" {
		return
	}
	if !a.store.HasKey(providers.KeyName(v)) {
		a.message = "请先保存 " + providers.VendorLabel(v) + " 的 API Key"
		return
	}
	if a.modelLoading[v] {
		return
	}
	a.modelLoading[v] = true
	base := a.modelBaseURL(v)
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
		defer cancel()
		vm, err := a.store.RefreshModels(ctx, v, base)
		a.update(func() {
			a.modelLoading[v] = false
			a.modelCache[v] = vm
			if err != nil {
				a.message = providers.VendorLabel(v) + " 查询模型失败：" + a.store.Redact(err)
			} else {
				a.message = fmt.Sprintf("%s 已查到 %d 个可用模型", providers.VendorLabel(v), len(vm.Models))
			}
		})
	}()
}

func (a *app) stopPreview() {
	a.zoomPreview = false
	if a.player != nil {
		a.player.Close()
		a.player = nil
	}
	if a.sound != nil {
		a.sound.Close()
		a.sound = nil
	}
	a.bitmap = nil
	a.previewPath = ""
	a.previewHash = ""
	a.previewError = ""
}

func (a *app) save() bool {
	if !a.dirty {
		return true
	}
	if a.busy() {
		a.message = "请等待当前操作结束后保存"
		return false
	}
	if a.project == nil {
		return a.saveDefaults()
	}
	if e := a.store.SaveConfig(a.projectID, studio.Clone(a.config)); e != nil {
		a.message = e.Error()
		return false
	}
	if a.shot != nil {
		draft := studio.Clone(a.shot)
		// Empty drafts use the same on-disk representation as a new video.
		if strings.TrimSpace(studio.Str(draft["t"])) == "" {
			draft["t"] = studio.DraftScript(a.isBroll())
		}
		if e := a.store.SaveScene(a.projectID, draft); e != nil {
			a.message = e.Error()
			return false
		}
	}
	a.dirty = false
	a.refresh()
	a.message = "已保存"
	return true
}

func (a *app) saveDefaults() bool {
	if err := a.store.SaveDefaults(a.config); err != nil {
		a.message = err.Error()
		return false
	}
	if a.project == nil {
		a.dirty = false
	}
	a.message = "已保存新项目的默认配置"
	return true
}

func (a *app) canClose(sessionEnding bool) bool {
	if a.forceQuit || !a.dirty {
		return true
	}
	if a.save() {
		return true
	}
	if sessionEnding {
		return true
	}
	if !a.closePrompting {
		a.closePrompting = true
		reason := strings.TrimSpace(a.message)
		if a.promptQuitFn != nil {
			a.promptQuitFn(reason)
		} else {
			go a.confirmDiscardAndQuit(reason)
		}
	}
	return false
}

func (a *app) confirmDiscardAndQuit(reason string) {
	detail := "当前有未保存的修改，无法自动保存。\n已生成到本地的素材、配音和视频文件均已安全保存在磁盘上，不会丢失。"
	if reason != "" {
		detail += "\n（原因：" + reason + "）"
	}
	r, e := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:       a.win,
		Type:         mygo.MessageWarning,
		Message:      "有未保存修改，确定退出工作台？",
		Detail:       detail,
		Buttons:      []string{"留在这里", "放弃未保存修改并退出"},
		CancelButton: 0,
	})
	a.update(func() {
		a.closePrompting = false
		if e == nil && r.Button == 1 {
			a.forceQuit = true
			a.dirty = false
			a.cancel()
			a.engine.Pause()
			a.stopPreview()
			if a.win != nil {
				a.win.Destroy()
			}
			mygo.App.Quit()
		}
	})
}

func (a *app) selectProject(id string) {
	if a.openProject(id, "") {
		a.switchTab("开始创作")
		a.step = a.resumeStep()
		a.previewForStep()
	}
}

func (a *app) openProject(id, shotID string) bool {
	if !a.save() {
		return false
	}
	p, err := a.store.Load(id)
	if err != nil {
		a.message = "无法打开项目：" + err.Error()
		return false
	}
	if shotID != "" {
		if _, err := p.Find(shotID); err != nil {
			a.message = "任务对应的视频已移除，请在项目中选择其他视频"
			return false
		}
	}
	a.resetSelection()
	a.projectID = id
	a.shotID = shotID
	a.textError = ""
	a.refs = a.store.References()
	a.showProject(p)
	return true
}

func (a *app) resetSelection() {
	a.selectScenePreview(0)
	a.revealStage = ""
	a.showReference = false
	a.showDrafts = false
	a.reuseID = ""
	a.taskIDs = nil
}

func (a *app) deleteProject(id string) {
	if id == "" || a.busy() {
		return
	}
	name := id
	for _, r := range a.refs {
		if r.ID == id && r.Name != "" {
			name = r.Name
			break
		}
	}
	managed := a.store.IsManagedProject(id)
	var removed, removedFiles bool
	a.task(func() error {
		opts := mygo.MessageOptions{
			Parent:       a.win,
			Type:         mygo.MessageWarning,
			CancelButton: 0,
		}
		if managed {
			opts.Message = fmt.Sprintf("确认删除项目「%s」？", name)
			opts.Detail = "「仅从列表移除」会保留磁盘上的图片、配音和视频文件；「彻底删除项目文件」会一并清理该项目目录，不可恢复。"
			opts.Buttons = []string{"取消", "仅从列表移除", "彻底删除项目文件"}
		} else {
			opts.Message = fmt.Sprintf("从列表移除项目「%s」？", name)
			opts.Detail = "该项目是从外部目录导入的，仅从「我的项目」列表移除，不会删除原目录里的任何文件。"
			opts.Buttons = []string{"取消", "从列表移除"}
		}
		r, e := mygo.Dialog.Message(opts)
		if e != nil || r.Button == 0 {
			return e
		}
		deleteFiles := managed && r.Button == 2
		if e = a.store.DeleteProject(id, deleteFiles); e != nil {
			return e
		}
		removed = true
		removedFiles = deleteFiles
		return nil
	}, func() {
		if !removed {
			a.message = "已取消"
			return
		}
		a.resetSelection()
		a.projectID = ""
		a.project = nil
		a.candidates = nil
		a.shotID = ""
		a.shot = nil
		a.config = nil
		a.statuses = nil
		a.dirty = false
		a.textError = ""
		a.step = 0
		if removedFiles {
			a.message = "已彻底删除项目及本地文件"
		} else {
			a.message = "已从项目列表移除"
		}
	})
}

func (a *app) selectShot(id string) {
	if !a.save() {
		return
	}
	a.resetSelection()
	a.shotID = id
	a.shot = nil
	a.refresh()
	a.step = a.resumeStep()
	a.previewForStep()
}

func (a *app) deleteShot(id string) {
	if a.project == nil || id == "" || a.busy() {
		return
	}
	if id != a.shotID {
		if !a.save() {
			return
		}
	} else if a.dirty {
		if e := a.store.SaveConfig(a.projectID, studio.Clone(a.config)); e != nil {
			a.message = e.Error()
			return
		}
	}
	project := a.projectID
	deleted := false
	a.task(func() error {
		r, e := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:       a.win,
			Type:         mygo.MessageWarning,
			Message:      "删除当前视频？",
			Detail:       "仅从本项目的视频列表移除，已生成的本地文件不会删除。",
			Buttons:      []string{"取消", "删除"},
			CancelButton: 0,
		})
		if e != nil || r.Button != 1 {
			return e
		}
		if e = a.store.DeleteScene(project, id); e != nil {
			return e
		}
		deleted = true
		return nil
	}, func() {
		if !deleted {
			a.message = "已取消"
			return
		}
		a.resetSelection()
		a.shotID = ""
		a.shot = nil
		a.dirty = false
		a.message = "已从列表移除当前视频"
	})
}

func (a *app) taskIDPtr(stage string) *string {
	if a.taskIDs == nil {
		a.taskIDs = map[string]*string{}
	}
	if a.taskIDs[stage] == nil {
		s := ""
		a.taskIDs[stage] = &s
	}
	return a.taskIDs[stage]
}

func (a *app) applyCandidate(candidateID string) {
	if a.project == nil || a.shotID == "" || a.busy() {
		return
	}
	if a.dirty {
		if e := a.store.SaveConfig(a.projectID, studio.Clone(a.config)); e != nil {
			a.message = e.Error()
			return
		}
	}
	project, shotID := a.projectID, a.shotID
	cur := strings.TrimSpace(studio.Str(a.shot["t"]))
	next := ""
	for _, cand := range a.candidates {
		if studio.Str(cand["id"]) == candidateID {
			next = strings.TrimSpace(studio.Str(cand["t"]))
		}
	}
	needsConfirm := !studio.IsPlaceholderScript(cur) && cur != next
	applied := false
	a.task(func() error {
		if needsConfirm {
			r, e := mygo.Dialog.Message(mygo.MessageOptions{
				Parent:       a.win,
				Type:         mygo.MessageWarning,
				Message:      "用这条候选替换当前台词？",
				Detail:       "当前写好的台词会被换掉。已经确认过的场景图会尽量保留。",
				Buttons:      []string{"取消", "替换当前台词"},
				CancelButton: 0,
			})
			if e != nil || r.Button != 1 {
				return e
			}
		}
		if e := a.store.ApplyCandidateToShot(project, shotID, candidateID); e != nil {
			return e
		}
		applied = true
		return nil
	}, func() {
		if !applied {
			a.message = "已取消"
			return
		}
		a.dirty = false
		a.shot = nil
		a.selectScenePreview(0)
		a.message = "已将所选文案应用到当前视频"
	})
}

func (a *app) addCandidateToList(candidateID string) {
	if a.project == nil || a.busy() || !a.save() {
		return
	}
	project := a.projectID
	var newID string
	a.task(func() error {
		id, e := a.store.AddCandidateToScript(project, candidateID)
		newID = id
		return e
	}, func() {
		a.resetSelection()
		if newID != "" {
			a.shotID = newID
			a.shot = nil
		}
		a.message = "已加入左侧视频列表"
	})
}

func (a *app) clearCandidates() {
	if a.project == nil || a.busy() {
		return
	}
	project := a.projectID
	cleared := false
	a.task(func() error {
		r, e := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:       a.win,
			Type:         mygo.MessageWarning,
			Message:      "清空这批候选文案？",
			Detail:       "清空后需要重新生成。已经用到视频里的台词不会被删掉。",
			Buttons:      []string{"取消", "清空候选"},
			CancelButton: 0,
		})
		if e != nil || r.Button != 1 {
			return e
		}
		if e = a.store.ClearCandidates(project); e != nil {
			return e
		}
		cleared = true
		return nil
	}, func() {
		if !cleared {
			a.message = "已取消"
			return
		}
		a.message = "已清空候选文案"
	})
}

func (a *app) update(fn func()) {
	if a.win != nil {
		a.win.Update(fn)
	} else {
		fn()
	}
}

var errDialogCanceled = errors.New("已取消")

func (a *app) task(work func() error, done func()) {
	if a.busy() {
		a.message = "请等待当前操作结束"
		return
	}
	a.working = true
	run := func() {
		err := work()
		a.update(func() {
			a.working = false
			if errors.Is(err, errDialogCanceled) {
				a.message = errDialogCanceled.Error()
				return
			}
			if err != nil {
				a.message = a.store.Redact(err)
			} else {
				a.message = "操作完成"
				if done != nil {
					done()
				}
			}
			a.refresh()
		})
	}
	// Without a window there is no UI queue to serialize updates with drawing.
	if a.win == nil {
		run()
		return
	}
	go run()
}

func (a *app) chooseAsset(kind string) {
	if kind == "scene" {
		a.chooseSceneSlot(0)
		return
	}
	if !a.save() {
		return
	}
	project := a.projectID
	title, filter := "选择素材", mygo.FileFilter{Name: "图片或录音", Extensions: []string{"jpg", "jpeg", "png", "webp", "wav", "mp3", "m4a"}}
	switch kind {
	case "voice_reference":
		title, filter = "选择参考录音", mygo.FileFilter{Name: "录音", Extensions: []string{"wav", "mp3", "m4a"}}
	case "avatar":
		title, filter = "选择主播或模特照片", mygo.FileFilter{Name: "照片", Extensions: []string{"jpg", "jpeg", "png", "webp"}}
	case "product_image":
		title, filter = "选择商品图片", mygo.FileFilter{Name: "图片", Extensions: []string{"jpg", "jpeg", "png", "webp"}}
	}
	a.task(func() error {
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: title, Filters: []mygo.FileFilter{filter}})
		if e != nil {
			return e
		}
		if len(paths) == 0 {
			return errDialogCanceled
		}
		return a.store.ImportAsset(project, kind, paths[0])
	}, func() {
		if kind == "voice_reference" && a.sound != nil {
			a.stopPreview()
		}
		a.message = "素材已导入"
	})
}

func (a *app) chooseSceneSlot(slotIdx int) {
	if !a.save() {
		return
	}
	project, id := a.projectID, a.shotID
	a.task(func() error {
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: fmt.Sprintf("选择镜 %d 场景图", slotIdx+1), Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"jpg", "jpeg", "png", "webp"}}}})
		if e != nil {
			return e
		}
		if len(paths) == 0 {
			return errDialogCanceled
		}
		return a.store.ImportSceneSlot(project, id, slotIdx, paths[0])
	}, func() {
		a.selectScenePreview(slotIdx)
		a.message = "图片已导入，请在右侧预览并确认"
	})
}

// The task refresh loads the newly imported file for this slot.
func (a *app) selectScenePreview(slot int) {
	a.stopPreview()
	a.storyboardSlot = slot
	a.previewStage = studio.ImageStageKey(slot)
	a.previewTab = 0
}

func (a *app) useProductAsScene(slotIdx int) {
	if !a.save() || a.project == nil || a.shotID == "" {
		return
	}
	project, id := a.projectID, a.shotID
	a.task(func() error {
		return a.store.UseProductAsScene(project, id, slotIdx)
	}, func() {
		a.selectScenePreview(slotIdx)
		a.message = fmt.Sprintf("已直接用商品原图作为镜 %d 场景图（已自动审核通过）", slotIdx+1)
	})
}

func (a *app) addProject() {
	if a.busy() {
		return
	}
	if !a.save() {
		a.creationError = a.message
		return
	}
	mode := providers.NormalizeMode(a.modalMode)
	name := strings.TrimSpace(a.modalName)
	if name == "" {
		name = a.suggestProjectName()
	}
	var ref studio.ProjectRef
	a.creationError = ""
	a.task(func() error {
		var err error
		ref, err = a.store.CreateWithMode(name, mode)
		if err != nil {
			var syntax *json.SyntaxError
			var kind *json.UnmarshalTypeError
			switch {
			case errors.As(err, &syntax), errors.As(err, &kind):
				err = errors.New("默认配置无法读取。请在「账号设置」重新保存默认配置后再试。")
			case errors.Is(err, os.ErrPermission):
				err = errors.New("无法写入项目目录。请检查文件夹权限后重试。")
			default:
				err = fmt.Errorf("项目创建失败，请检查本机存储空间后重试。%w", err)
			}
			a.update(func() { a.creationError = a.store.Redact(err) })
		}
		return err
	}, func() {
		a.resetSelection()
		a.projectID, a.shotID = ref.ID, ""
		a.config, a.shot = nil, nil
		a.modalMode, a.modalName = providers.ModeTalkingHead, ""
		a.newModal = false
		a.textError = ""
		a.switchTab("开始创作")
		a.step = 0
		a.message = "已创建「" + ref.Name + "」，第一条视频可以开始编辑了"
	})
}

func (a *app) clearOptionalModel() {
	if a.project == nil || a.busy() {
		return
	}
	a.config["avatar"] = ""
	a.dirty = true
	if a.save() {
		a.message = "已移除可选模特参考照，当前仅按商品实拍生图"
	}
}

func (a *app) addStoryboardSlot() {
	if a.shot == nil || !a.isBroll() || a.busy() {
		return
	}
	sb := a.ensureShotStoryboard()
	if len(sb) >= studio.MaxStoryboardShots {
		return
	}
	defs := studio.DefaultBrollStoryboard()
	if sb[0]["time"] == "0-5s" && sb[1]["time"] == "5-10s" && sb[2]["time"] == "10-15s" {
		for i := range sb {
			sb[i]["time"] = defs[i]["time"]
		}
	}
	sb = append(sb, defs[len(sb)])
	a.shot["storyboard"] = sb
	a.project.SyncShotStoryboard(a.shot)
	a.dirty = true
	a.selectScenePreview(len(sb) - 1)
}

func (a *app) removeStoryboardSlot(slotIdx int) {
	if a.shot == nil || !a.isBroll() || a.busy() {
		return
	}
	sb := a.ensureShotStoryboard()
	if len(sb) <= studio.MinStoryboardShots || slotIdx < 0 || slotIdx >= len(sb) {
		return
	}
	if a.project.Unresolved() {
		a.message = "请先恢复未解决的云端任务，再删除分镜"
		return
	}
	if !a.save() {
		return
	}
	stageKey := studio.ImageStageKey(slotIdx)
	rec := a.project.Record(a.shotID, stageKey)
	st := ""
	if a.statuses != nil && a.statuses[a.shotID] != nil {
		st = a.statuses[a.shotID][stageKey]
	}
	hasMedia := st == "ready" || st == "stale" || studio.Str(rec["path"]) != "" || studio.Str(sb[slotIdx]["image_override"]) != ""
	if !hasMedia {
		a.deleteStoryboardSlot(slotIdx)
		return
	}
	removed := false
	a.task(func() error {
		r, e := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:       a.win,
			Type:         mygo.MessageWarning,
			Message:      fmt.Sprintf("删除镜 %d？", slotIdx+1),
			Detail:       "这一镜已经有图片。删除后需要重新准备；已经下载的文件仍留在工程目录里。",
			Buttons:      []string{"取消", "删除这一镜"},
			CancelButton: 0,
		})
		if e != nil || r.Button != 1 {
			return e
		}
		removed = true
		return nil
	}, func() {
		if !removed {
			a.message = "已取消"
			return
		}
		a.deleteStoryboardSlot(slotIdx)
	})
}

func (a *app) deleteStoryboardSlot(slotIdx int) {
	if err := a.store.RemoveStoryboardSlot(a.projectID, a.shotID, slotIdx); err != nil {
		a.message = err.Error()
		return
	}
	a.selectScenePreview(min(slotIdx, studio.MinStoryboardShots-1))
	a.refresh()
	a.message = "已删除这一镜，本地图片仍保存在项目文件夹中"
}

func (a *app) openAudioFile(path string) {
	a.stopPreview()
	a.previewStage = "audio"
	a.previewTab = 1
	if !studio.Exists(path) {
		a.previewError = "尚无音频文件"
		return
	}
	f, e := os.Open(path)
	if e != nil {
		a.previewError = e.Error()
		return
	}
	a.sound, e = audio.OpenStream(f)
	if e != nil {
		f.Close()
		a.previewError = "请使用 WAV 或 MP3 录音试听。"
		if strings.EqualFold(filepath.Ext(path), ".m4a") {
			a.previewError = "请在系统播放器中试听 M4A，或选择 WAV 或 MP3 录音。"
		}
		return
	}
	a.previewPath = path
}

func (a *app) importProject() {
	if !a.save() {
		return
	}
	a.task(func() error {
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择已有口播工程目录", Directory: true})
		if e != nil {
			return e
		}
		if len(paths) == 0 {
			return errDialogCanceled
		}
		refs, e := a.store.Import(paths[0])
		if e == nil && len(refs) > 0 {
			a.update(func() {
				a.projectID = refs[0].ID
				a.shotID = ""
				a.config = nil
				a.shot = nil
				a.textError = ""
				a.tab = "开始创作"
				a.step = 0
			})
		}
		return e
	}, a.resetSelection)
}

var previewStages = []string{"image", "audio", "video", "export"}

func stageToPreviewTab(stage string) int {
	if stage == "raw_export" {
		return 3
	}
	for i, s := range previewStages {
		if s == stage {
			return i
		}
	}
	return 0
}

func (a *app) openPreview(stage string) {
	a.stopPreview()
	a.previewStage = stage
	a.previewTab = stageToPreviewTab(stage)
	if i, ok := studio.ImageStageIndex(stage); ok {
		a.storyboardSlot = i
	}
	if a.project == nil {
		return
	}
	r := a.project.Record(a.shotID, stage)
	path := studio.Str(r["path"])
	if stage == "video" && studio.Exists(path) && a.isBroll() && a.project.VoiceoverAudioMode() == providers.VoiceoverAudioMix {
		if pp := studio.Str(r["preview_path"]); studio.Exists(pp) {
			path = pp
		}
	}
	if !studio.Exists(path) {
		if path != "" {
			a.previewError = "找不到本地文件，请重新导入或生成。"
		}
		return
	}
	switch {
	case studio.IsImageStage(stage):
		a.loadImagePreview(path)
	case stage == "audio":
		a.openAudioFile(path)
	default:
		a.previewPath = path
		a.player, a.previewError = openVideo(path)
	}
	a.previewHash = studio.Str(r["sha256"])
}

func (a *app) generate(stage string, force, resume bool) {
	if stage == "text" {
		a.textError = ""
	}
	// Recovery uses the saved submission. An unresolved task blocks saving
	// input changes, so leave edits in memory until the task is resolved.
	if !resume && !a.save() {
		if stage == "text" {
			a.textError = a.message
		}
		return
	}
	if a.project == nil {
		return
	}
	if !resume {
		if err := a.prepareGenerate(stage, force); err != nil {
			a.message = a.store.Redact(err)
			if stage == "text" {
				a.textError = a.message
			}
			return
		}
	}
	ids := []string{a.shotID}
	project, count := a.projectID, int(studio.Num(strings.TrimSpace(a.count)))
	action := "生成" + stageNames[stage]
	switch stage {
	case "text":
		action = fmt.Sprintf("生成 %d 条候选文案", count)
	case "enroll":
		action = "使用参考录音克隆音色"
	case "storyboard_images":
		action = "生成缺少的分镜图"
	case "image":
		if a.isBroll() {
			action = "生成分镜图 1"
		}
	}
	provider := studio.BaseProviderStage(stage)
	if provider == "audio" || provider == "enroll" {
		provider = "voice"
	}
	vendor := providers.VendorLabel(studio.Str(a.project.Config[provider+"_provider"]))
	// Dialog runs outside the UI thread; paid calls begin only after this click.
	started := false
	a.task(func() error {
		if !resume {
			r, e := mygo.Dialog.Message(mygo.MessageOptions{
				Parent: a.win, Type: mygo.MessageQuestion, Message: action + "？",
				Detail:  "本次任务所需的素材将发送至" + vendor + "。",
				Buttons: []string{"取消", "确认提交"}, CancelButton: 0,
			})
			if e != nil {
				return e
			}
			if r.Button != 1 {
				return nil
			}
		}
		started = true
		// Release the UI operation flag on completion; Engine owns the task lock.
		if err := a.engine.Start(project, stage, ids, count, force, resume); err != nil {
			if stage == "text" {
				a.update(func() { a.textError = a.store.Redact(err) })
			}
			return err
		}
		return nil
	}, func() {
		if !started {
			a.message = "已取消"
			return
		}
		if idx, ok := studio.ImageStageIndex(stage); ok {
			a.selectScenePreview(idx)
		} else if stage == "audio" || stage == "video" {
			a.stopPreview()
			a.previewStage = stage
			a.previewTab = stageToPreviewTab(stage)
		}
		if a.store.Busy() {
			a.message = "已开始生成" + stageNames[stage] + "…"
		} else {
			a.lastJobState = ""
		}
	})
}

func (a *app) prepareGenerate(stage string, force bool) error {
	if a.project == nil {
		return errors.New("请先新建或打开一个项目")
	}
	if (stage == "audio" || stage == "video") && a.shot != nil && studio.IsPlaceholderScript(studio.Str(a.shot["t"])) {
		return errors.New("台词还是占位说明。请先写成真正要说的话，再生成配音")
	}
	count := int(studio.Num(strings.TrimSpace(a.count)))
	if stage == "text" && (count < 1 || count > 5) {
		return errors.New("候选文案每次生成 1 到 5 条")
	}
	return a.engine.Check(a.projectID, stage, []string{a.shotID}, count, force)
}

func exportName(title string, raw bool) string {
	title = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("/\\:*?\"<>|", r) {
			return '-'
		}
		return r
	}, strings.TrimSpace(title))
	title = strings.Trim(title, " .")
	if title == "" {
		title = "视频"
	}
	suffix := "-成片.mp4"
	if raw {
		suffix = "-原片.mp4"
	}
	return truncateRunes(title, 60) + suffix
}

func (a *app) export(raw bool) {
	if !a.save() {
		return
	}
	if a.project == nil || a.shotID == "" {
		return
	}
	if !a.videoApproved(a.shotID) || (!raw && !a.audioStepReady()) {
		a.message = "请先在第 3 步预览并确认要导出的内容"
		return
	}
	if !raw && !a.ffStatus.Available {
		a.message = "导出成片需要视频合成组件（FFmpeg），请在本页下载、选择本机文件，或直接保存模型原片"
		return
	}
	project, shotID, ffmpeg := a.projectID, a.shotID, a.ffStatus.Path
	var destination string
	title := "导出成片"
	if raw {
		title = "保存模型原片"
	}
	suggested := exportName(studio.Str(a.shot["title"]), raw)
	a.task(func() error {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: title, DefaultPath: suggested, CreateDirectories: true, Filters: []mygo.FileFilter{{Name: "MP4 视频", Extensions: []string{"mp4"}}}})
		if err != nil {
			return err
		}
		if path == "" {
			return errDialogCanceled
		}
		destination = path
		// The native save dialog confirms replacement for its exact path.
		// An extension appended here must never overwrite a different file.
		overwrite := studio.Exists(path)
		if filepath.Ext(path) == "" {
			destination += ".mp4"
			overwrite = false
		}
		return a.store.ExportFile(a.ctx, project, shotID, destination, ffmpeg, raw, overwrite, func(msg string) { a.update(func() { a.message = msg }) })
	}, func() {
		a.stopPreview()
		a.previewStage = "export"
		if raw {
			a.previewStage = "raw_export"
		}
		a.previewTab = stageToPreviewTab("export")
		a.message = "已保存到 " + destination
	})
}

const appVersion = "0.1.0"

func main() {
	mygo.App.SetName("数字人口播工作台")
	mygo.App.SetVersion(appVersion)
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	var mainWindow atomic.Pointer[mygo.Window]
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		if w := mainWindow.Load(); w != nil {
			w.Restore()
			w.Focus()
		}
	})
	mygo.App.WhenReady(func() {
		dir, e := mygo.App.Path(mygo.PathUserData)
		if e != nil {
			log.Fatal(e)
		}
		cache, e := mygo.App.Path(mygo.PathCache)
		if e != nil {
			log.Fatal(e)
		}
		if override := os.Getenv("KOUBO_DATA_DIR"); override != "" {
			dir = override
			cache = filepath.Join(override, "cache")
		}
		mygo.App.SetPath(mygo.PathUserData, dir)
		mygo.App.SetPath(mygo.PathCache, cache)
		s, e := studio.New(dir, studio.SystemVault{})
		if e != nil {
			mygo.Dialog.Error("无法打开工程库", e.Error())
			mygo.App.Quit()
			return
		}
		if err := s.PrepareUpgradeBackup(appVersion); err != nil {
			s.Warnings = append(s.Warnings, fmt.Sprintf("升级前自动备份失败：%v", err))
		}
		a := newApp(s, filepath.Join(cache, "ffmpeg"))
		mygo.Theme.SetSource(a.appearance)
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title: "数字人口播工作台", StateKey: "main", BackgroundColor: windowBackground,
			Width: 1440, Height: 960, MinWidth: 1120, MinHeight: 720,
			Content: ui.View(a.view),
		})
		mainWindow.Store(a.win)
		mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
			if !a.canClose(event.SessionEnding) {
				event.PreventDefault()
			} else {
				a.rememberWorkspace()
			}
		})
		s.Notify = func() { a.update(a.refresh) }
		a.working = true
		a.win.OnClose(func(event *mygo.CloseEvent) {
			if !a.canClose(false) {
				event.PreventDefault()
			} else {
				a.rememberWorkspace()
			}
		})
		a.win.OnClosed(func() { a.cancel(); a.engine.Pause(); a.stopPreview() })
		go func() {
			status := a.ff.Detect()
			a.update(func() { a.setFFStatus(status); a.working = false })
			a.engine.Recover()
		}()
	})
	if e := mygo.App.Run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
