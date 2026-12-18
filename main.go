package main

import (
	"context"
	_ "embed"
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

type app struct {
	win                                  *mygo.Window
	store                                *studio.Store
	engine                               *studio.Engine
	ff                                   *media.Manager
	ffStatus                             media.Status
	ffCancel                             context.CancelFunc
	cacheDir                             string
	project                              *studio.Project
	refs                                 []studio.ProjectRef
	jobs                                 []studio.Job
	config, shot                         studio.M
	candidates                           []studio.M
	statuses                             map[string]map[string]string
	projectID, shotID, tab, previewStage string
	step, previewTab, storyboardSlot     int
	showAdvanced, newModal               bool
	showAllModels                        bool
	modalName, newName, message          string
	keys                                 map[string]string
	modelCache                           map[string]studio.VendorModels
	modelLoading                         map[string]bool
	dirty, working                       bool
	count, reuseID                       string
	taskIDs                              map[string]*string
	lastJobState, textError              string
	jobStateReady                        bool
	forceQuit, closePrompting            bool
	modalMode                            string
	ffPath                               atomic.Value
	promptQuitFn                         func(reason string)
	player                               *ui.VideoPlayer
	sound                                *audio.Player
	bitmap, logo                         *ui.Bitmap
	thumbs                               map[string]*ui.Bitmap
	previewPath, previewError            string
	ctx                                  context.Context
	cancel                               context.CancelFunc
}

func newApp(s *studio.Store, cache string) *app {
	ctx, cancel := context.WithCancel(context.Background())
	a := &app{
		store:        s,
		engine:       studio.NewEngine(s),
		ff:           media.New(cache),
		cacheDir:     cache,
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
	var settings struct{ Path string }
	if studio.Read(filepath.Join(s.Dir, "ffmpeg.json"), &settings) == nil {
		a.ff.Configured = settings.Path
	}
	a.refresh()
	return a
}

func (a *app) refresh() {
	a.refs = a.store.References()
	a.jobs = a.store.JobList()
	if a.projectID == "" && len(a.refs) > 0 {
		a.projectID = a.refs[0].ID
	}
	if a.projectID != "" {
		p, e := a.store.Load(a.projectID)
		if e != nil {
			a.message = e.Error()
			return
		}
		a.project = p
		a.candidates = p.Candidates()
		if a.shotID != "" {
			if _, err := p.Find(a.shotID); err != nil {
				a.shotID = ""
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
		a.statuses = map[string]map[string]string{}
		checkStages := append(append([]string{}, studio.AllShotImageStages...), "audio", "video", "export")
		for _, shot := range p.Script {
			id := studio.Str(shot["id"])
			a.statuses[id] = map[string]string{}
			for _, stage := range checkStages {
				a.statuses[id][stage] = p.DisplayStatus(shot, stage)
			}
		}
		a.syncScenePreviewIfIdle()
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
		if last.Stage == "text" {
			a.textError = ""
			a.message = fmt.Sprintf("已生成 %d 条候选文案，请在下方「AI 候选文案」中挑选采纳", len(a.candidates))
		} else {
			a.message = name + "已完成"
		}
	case "failed", "interrupted":
		msg := strings.TrimSpace(last.Message)
		if msg == "" {
			msg = statusName(last.Status)
		}
		a.message = name + "失败：" + msg
	}
}

func (a *app) syncScenePreviewIfIdle() {
	if a.previewPath != "" || a.player != nil || a.sound != nil || a.project == nil || a.shotID == "" {
		return
	}
	path := studio.Str(a.project.Record(a.shotID, "image")["path"])
	if studio.Exists(path) {
		a.previewStage = "image"
		a.previewTab = 0
		a.loadImagePreview(path)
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
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil
	}
	key := fmt.Sprintf("file:%s:%d:%d", path, info.Size(), info.ModTime().UnixNano())
	if bm, ok := a.thumbs[key]; ok {
		return bm
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	bm, err := ui.DecodeBitmapScaled(b, 480)
	if err != nil {
		return nil
	}
	a.thumbs[key] = bm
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

func (a *app) refreshVendorModels(vendor string, silent bool) {
	v := providers.NormalizeVendor(vendor)
	if v == "" {
		return
	}
	if !a.store.HasKey(providers.KeyName(v)) {
		if !silent {
			a.message = "请先保存 " + providers.VendorLabel(v) + " 的 API Key"
		}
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
				a.message = providers.VendorLabel(v) + " 查询模型失败：" + err.Error()
			} else if !silent || len(vm.Models) > 0 {
				a.message = fmt.Sprintf("%s 已查到 %d 个可用模型", providers.VendorLabel(v), len(vm.Models))
			}
		})
	}()
}

func (a *app) refreshAllConfiguredModels() {
	any := false
	for _, v := range providers.SupportedVendors {
		if a.store.HasKey(providers.KeyName(v)) {
			any = true
			a.refreshVendorModels(v, false)
		}
	}
	if !any {
		a.message = "请先填写并保存至少一家服务商的 API Key"
	}
}

func (a *app) stopPreview() {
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
	a.previewError = ""
}

func (a *app) save() bool {
	if !a.dirty || a.project == nil {
		return true
	}
	if a.busy() {
		a.message = "请等待当前操作结束后保存"
		return false
	}
	if e := a.store.SaveConfig(a.projectID, studio.Clone(a.config)); e != nil {
		a.message = e.Error()
		return false
	}
	if a.shot != nil {
		if e := a.store.SaveScene(a.projectID, studio.Clone(a.shot)); e != nil {
			a.message = e.Error()
			return false
		}
	}
	a.dirty = false
	a.refresh()
	a.message = "已保存"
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
	if !a.save() {
		return
	}
	a.stopPreview()
	a.projectID = id
	a.candidates = nil
	a.shotID = ""
	a.config = nil
	a.shot = nil
	a.textError = ""
	a.refresh()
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
		a.stopPreview()
		a.projectID = ""
		a.project = nil
		a.candidates = nil
		a.shotID = ""
		a.shot = nil
		a.config = nil
		a.statuses = nil
		a.dirty = false
		a.reuseID = ""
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
	a.stopPreview()
	a.shotID = id
	a.shot = nil
	a.storyboardSlot = 0
	a.refresh()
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
			Message:      "确认删除当前口播条目？",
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
		a.stopPreview()
		a.shotID = ""
		a.shot = nil
		a.dirty = false
		a.reuseID = ""
		a.message = "已从视频列表移除该条口播"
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
		a.stopPreview()
		a.message = "已将所选候选文案用到当前条目"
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
		a.stopPreview()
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

func (a *app) task(work func() error, done func()) {
	if a.busy() {
		a.message = "请等待当前操作结束"
		return
	}
	a.working = true
	go func() {
		err := work()
		a.update(func() {
			a.working = false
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
	}()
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
		if e != nil || len(paths) == 0 {
			return e
		}
		return a.store.ImportAsset(project, kind, paths[0])
	}, func() { a.stopPreview() })
}

func (a *app) chooseSceneSlot(slotIdx int) {
	if !a.save() {
		return
	}
	project, id := a.projectID, a.shotID
	a.task(func() error {
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: fmt.Sprintf("选择镜 %d 场景图", slotIdx+1), Filters: []mygo.FileFilter{{Name: "图片", Extensions: []string{"jpg", "jpeg", "png", "webp"}}}})
		if e != nil || len(paths) == 0 {
			return e
		}
		return a.store.ImportSceneSlot(project, id, slotIdx, paths[0])
	}, func() {
		a.shot = nil
		a.stopPreview()
	})
}

func (a *app) useProductAsScene(slotIdx int) {
	if !a.save() || a.project == nil || a.shotID == "" {
		return
	}
	project, id := a.projectID, a.shotID
	a.task(func() error {
		return a.store.UseProductAsScene(project, id, slotIdx)
	}, func() {
		a.shot = nil
		a.stopPreview()
		a.message = fmt.Sprintf("已直接用商品原图作为镜 %d 场景图（已自动审核通过）", slotIdx+1)
	})
}

func (a *app) addProject() {
	if !a.save() {
		return
	}
	mode := providers.NormalizeMode(a.modalMode)
	name := strings.TrimSpace(a.modalName)
	if name == "" {
		name = strings.TrimSpace(a.newName)
	}
	if name == "" {
		if mode == providers.ModeVoiceoverBroll {
			name = "新旁白带货项目"
		} else {
			name = "新口播项目"
		}
	}
	a.task(func() error {
		ref, e := a.store.CreateWithMode(name, mode)
		if e == nil {
			a.update(func() {
				a.projectID = ref.ID
				a.shotID = ""
				a.config = nil
				a.shot = nil
				a.newName = ""
				a.modalName = ""
				a.newModal = false
				a.textError = ""
				a.tab = "开始创作"
				a.step = 0
			})
		}
		return e
	}, func() { a.stopPreview() })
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
	idx := len(sb)
	if idx >= len(defs) {
		idx = len(defs) - 1
	}
	newSlot := studio.Clone(defs[idx])
	sb = append(sb, newSlot)
	a.shot["storyboard"] = sb
	a.project.SyncShotStoryboard(a.shot)
	a.dirty = true
}

func (a *app) removeStoryboardSlot(slotIdx int) {
	if a.shot == nil || !a.isBroll() || a.busy() {
		return
	}
	sb := a.ensureShotStoryboard()
	if len(sb) <= studio.MinStoryboardShots || slotIdx < 0 || slotIdx >= len(sb) {
		return
	}
	for i := slotIdx; i < len(sb); i++ {
		st := studio.Str(a.project.Record(a.shotID, studio.ImageStageKey(i))["status"])
		if st == "pending" || st == "submitting" || st == "uncertain" || st == "download_failed" {
			a.message = fmt.Sprintf("镜 %d 有未解决的云端任务，请先恢复后再删减分镜", i+1)
			return
		}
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
		a.message = "已删除这一镜，本地图片仍留在工程目录"
	})
}

func (a *app) deleteStoryboardSlot(slotIdx int) {
	sb := a.ensureShotStoryboard()
	if len(sb) <= studio.MinStoryboardShots || slotIdx < 0 || slotIdx >= len(sb) {
		return
	}
	sb = append(append([]studio.M{}, sb[:slotIdx]...), sb[slotIdx+1:]...)
	if len(sb) > 0 {
		delete(sb[0], "transition")
	}
	a.shot["storyboard"] = sb
	a.project.SyncShotStoryboard(a.shot)
	a.dirty = true
}

func (a *app) playAudioFile(path string) {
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
		a.previewError = e.Error()
		return
	}
	a.previewPath = path
	a.sound.Play()
}

func (a *app) importProject() {
	if !a.save() {
		return
	}
	a.task(func() error {
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择已有口播工程目录", Directory: true})
		if e != nil || len(paths) == 0 {
			return e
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
			})
		}
		return e
	}, func() { a.stopPreview() })
}

var previewStages = []string{"image", "audio", "video", "export"}

func stageToPreviewTab(stage string) int {
	if studio.IsImageStage(stage) {
		return 0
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
	if a.project == nil {
		return
	}
	r := a.project.Record(a.shotID, stage)
	path := studio.Str(r["path"])
	if stage == "video" && a.isBroll() && a.project.VoiceoverAudioMode() == providers.VoiceoverAudioMix {
		if pp := studio.Str(r["preview_path"]); studio.Exists(pp) {
			path = pp
		}
	}
	if stage == "export" && !studio.Exists(path) {
		path = studio.Str(a.project.Record(a.shotID, "raw_export")["path"])
	}
	if !studio.Exists(path) {
		a.previewError = "这一步还没有生成文件"
		return
	}
	a.previewPath = path
	if studio.IsImageStage(stage) {
		a.loadImagePreview(path)
		return
	}
	if stage == "audio" {
		a.playAudioFile(path)
		return
	}
	a.player, a.previewError = openVideo(path)
}

func (a *app) generate(stage string, force, resume bool) {
	if stage == "text" {
		a.textError = ""
	}
	if !a.save() {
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
	estimate := a.project.Estimate(stage, ids)
	if stage == "text" {
		estimate = a.project.Estimate(stage, make([]string, countSafe(count)))
	}
	if stage == "storyboard_images" && a.shot != nil {
		n := 0
		for i := range a.project.ShotStoryboard(a.shot) {
			if force {
				n++
			} else if _, er := a.project.Require(a.shot, studio.ImageStageKey(i), false); er != nil {
				n++
			}
		}
		if n == 0 {
			n = len(a.project.ShotStoryboard(a.shot))
		}
		estimate = a.project.Estimate("image", make([]string, n))
	}
	if stage == "enroll" {
		estimate = "创建音色可能产生供应商费用"
	}
	// Dialog runs outside the UI thread; paid calls begin only after this click.
	started := false
	a.task(func() error {
		if !resume {
			name := stageNames[stage]
			if name == "" {
				name = "这一步"
			}
			r, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Type: mygo.MessageQuestion, Message: "开始生成" + name + "？", Detail: estimate + "。取消不会向供应商提交。", Buttons: []string{"取消", "生成"}, CancelButton: 0})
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
		if stage == "image" {
			a.stopPreview()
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

func countSafe(n int) int {
	if n < 1 || n > 30 {
		return 1
	}
	return n
}

func (a *app) export(raw bool) {
	if !a.save() {
		return
	}
	if a.project == nil || a.shotID == "" {
		return
	}
	if !raw && !a.ffStatus.Available {
		a.message = "导出成片需要视频合成组件（FFmpeg），请在本页下载、选择本机文件，或直接保存模型原片"
		return
	}
	project, shotID, ffmpeg := a.projectID, a.shotID, a.ffStatus.Path
	a.task(func() error {
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择导出文件夹", Directory: true})
		if e != nil || len(paths) == 0 {
			return e
		}
		overwrite := false
		if studio.Exists(filepath.Join(paths[0], shotID+".mp4")) {
			r, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Type: mygo.MessageWarning, Message: "存在同名文件", Detail: "覆盖同名 MP4，或取消后选择其他文件夹。", Buttons: []string{"取消", "覆盖"}, CancelButton: 0})
			if e != nil {
				return e
			}
			if r.Button != 1 {
				return nil
			}
			overwrite = true
		}
		return a.store.Export(a.ctx, project, shotID, paths[0], ffmpeg, raw, overwrite, func(msg string) { a.update(func() { a.message = msg }) })
	}, func() { a.stopPreview() })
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
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "数字人口播工作台", Width: 1440, Height: 960, MinWidth: 1120, MinHeight: 720, StateKey: "main", Content: ui.View(a.view)})
		mainWindow.Store(a.win)
		mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
			if !a.canClose(event.SessionEnding) {
				event.PreventDefault()
			}
		})
		s.Notify = func() { a.update(a.refresh) }
		a.working = true
		a.win.OnClose(func(event *mygo.CloseEvent) {
			if !a.canClose(false) {
				event.PreventDefault()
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
