package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"koubo.workbench/internal/fsutil"
	"koubo.workbench/internal/media"
	"koubo.workbench/internal/providers"
	"math"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Factory func(string, M, string) providers.Adapter
type Engine struct {
	Store         *Store
	Factory       Factory
	PollInterval  time.Duration
	Download      func(context.Context, string, string) error
	Measure       func(string) (float64, error)
	mu            sync.Mutex
	cancel        context.CancelFunc
	done          chan struct{}
	scriptSeconds int
}

// UseScriptSeconds sets the talking-head writing budget for the next text job.
func (e *Engine) UseScriptSeconds(seconds int) {
	e.mu.Lock()
	e.scriptSeconds = seconds
	e.mu.Unlock()
}

func NewEngine(s *Store) *Engine {
	return &Engine{Store: s, Factory: func(p string, c M, k string) providers.Adapter { return providers.New(p, c, k) }, PollInterval: 5 * time.Second, Download: providers.Download, Measure: media.AudioSeconds}
}
func stageConfig(p *Project, stage string) (string, M) {
	switch BaseProviderStage(stage) {
	case "text":
		return Str(p.Config["text_provider"]), p.TextConfig()
	case "image":
		return Str(p.Config["image_provider"]), p.ImageConfig()
	case "audio", "enroll":
		return Str(p.Config["voice_provider"]), p.VoiceConfig()
	case "video":
		return Str(p.Config["video_provider"]), p.VideoConfig()
	}
	return "", M{}
}
func (p *Project) StageRecord(id, stage string) M {
	if stage == "text" || stage == "enroll" {
		return Obj(p.State[stage])
	}
	return p.Record(id, stage)
}
func (p *Project) SetStage(id, stage string, r M) {
	if stage == "text" || stage == "enroll" {
		p.State[stage] = r
	} else {
		p.Put(id, stage, r)
	}
}
func (p *Project) Input(id, stage string, count int) (providers.Input, error) {
	provider, c := stageConfig(p, stage)
	if provider == "" || Str(c["model"]) == "" {
		return providers.Input{}, fmt.Errorf("请在「账号设置」选择%s模型", StageTitle(ModelStage(stage)))
	}
	baseStage := BaseProviderStage(stage)
	if baseStage == "text" || baseStage == "image" {
		c = Clone(c)
		c["ratio"] = p.Config["ratio"]
	}
	in := providers.Input{
		Provider: provider,
		Stage:    baseStage,
		Mode:     p.Mode(),
		Config:   c,
		Count:    count,
		Avatar:   p.Local(p.Config["avatar"]),
		Product:  p.Local(p.Config["product_image"]),
	}
	if stage == "text" {
		var usedHooks, openings []string
		seenOpen := map[string]bool{}
		collect := func(items []M) {
			for _, sh := range items {
				tTrim := strings.TrimSpace(Str(sh["t"]))
				if tTrim == "请填写本条口播文案。" || tTrim == "请填写本条画外音旁白文案。" {
					continue
				}
				ht := strings.TrimSpace(Str(sh["hook_type"]))
				if ht != "" {
					usedHooks = append(usedHooks, ht)
				}
				if op := extractOpening(sh); op != "" && !seenOpen[op] {
					seenOpen[op] = true
					openings = append(openings, op)
				}
			}
		}
		collect(p.Script)
		collect(p.Candidates())
		if len(openings) > 12 {
			openings = openings[len(openings)-12:]
		}
		nextHook := ""
		if len(usedHooks) > 0 {
			nextHook = providers.NextHookType(usedHooks)
		} else if len(openings) > 0 && len(providers.HookTypes) > 1 {
			pool := providers.HookTypes[1:]
			nextHook = pool[len(openings)%len(pool)]
		}
		in.Shot = M{
			"brief":             p.Config["brief"],
			"style_reference":   p.Config["style_reference"],
			"hook_type":         p.Config["hook_type"],
			"existing_hooks":    usedHooks,
			"existing_openings": openings,
			"next_hook_type":    nextHook,
		}
		return in, nil
	}
	if stage == "enroll" {
		in.VoiceID = strings.TrimSpace(Str(p.Config["clone_name"]))
		in.Reference = p.Local(p.Config["voice_reference"])
		return in, nil
	}
	shot, e := p.Find(id)
	if e != nil {
		return in, e
	}
	in.Shot = Clone(shot)
	delete(in.Shot, "voice_id")
	delete(in.Shot, "voice_provider")
	delete(in.Shot, "voice_model")
	if idx, ok := ImageStageIndex(stage); ok {
		in.Shot["prompt"] = p.ImagePromptForSlot(shot, idx)
		if p.IsVoiceoverBroll() {
			sb := p.ShotStoryboard(shot)
			if idx >= len(sb) || !Bool(sb[idx]["use_model"]) {
				in.Avatar = ""
			}
		}
	} else {
		in.Shot["prompt"] = p.ImagePrompt(shot)
	}
	if stage == "audio" {
		if !UsesReference(shot) || IsPlaceholderScript(Str(shot["t"])) {
			return in, errors.New("请先填写台词并选择参考音频")
		}
		in.VoiceID = p.VoiceID(shot)
	}
	if stage == "video" {
		if IsPlaceholderScript(Str(shot["t"])) {
			return in, errors.New("请先填写本条视频的台词")
		}
		in.NativeSpeech = !UsesReference(shot)
		timing := p.VideoTiming(shot)
		in.Seconds, in.TargetSeconds = timing.Seconds, timing.TargetSeconds
		if !in.NativeSpeech {
			au, err := p.Require(shot, "audio", true)
			if err != nil {
				return in, err
			}
			in.Audio = Str(au["path"])
		}
		if p.IsVoiceoverBroll() {
			sb := p.ShotStoryboard(shot)
			if p.SingleProduct(shot) {
				im, err := p.Require(shot, "image", true)
				if err != nil {
					return in, err
				}
				in.Image = Str(im["path"])
				in.Images = []string{in.Image}
				delete(in.Shot, "storyboard")
				delete(in.Shot, "motion")
				return in, nil
			}
			if len(sb) < MinStoryboardShots || len(sb) > MaxStoryboardShots {
				return in, errors.New("不出镜旁白带货须配置 3–4 个分镜")
			}
			imgs := make([]string, 0, len(sb))
			for i := range sb {
				im, err := p.Require(shot, ImageStageKey(i), true)
				if err != nil {
					return in, err
				}
				imgs = append(imgs, Str(im["path"]))
			}
			in.Images = imgs
			in.Image = imgs[0]
			in.Shot["storyboard"] = sb
			in.Shot["motion"] = FormatStoryboard(sb)
		} else {
			im, e := p.Require(shot, "image", true)
			if e != nil {
				return in, e
			}
			in.Image = Str(im["path"])
			if providers.IsPerformanceModel(in.Provider, Str(c["model"])) && in.Product != "" && Hash(in.Product) != Str(im["sha256"]) {
				in.Images = []string{in.Image, in.Product}
			}
		}
	}
	return in, nil
}

// VideoTiming keeps the recording length separate from the planned clip length.
func (p *Project) VideoTiming(shot M) providers.Input {
	in := providers.Input{Provider: Str(p.Config["video_provider"]), Config: p.VideoConfig()}
	minimum := 2
	if p.IsVoiceoverBroll() {
		in.TargetSeconds = int(Num(shot["target_seconds"]))
		if !p.SingleProduct(shot) {
			minimum = providers.MinShotSeconds * len(p.ShotStoryboard(shot))
		}
	}
	if UsesReference(shot) {
		in.Seconds = Num(p.Record(Str(shot["id"]), "audio")["seconds"])
		if in.TargetSeconds == 0 && in.Seconds < float64(minimum) {
			in.TargetSeconds = minimum
		}
	} else {
		_, estimate := EstimateSpeech(Str(shot["t"]))
		in.Seconds = max(float64(minimum), estimate)
	}
	return in
}

// Check reports why a generation cannot start, without creating a task or contacting a provider.
func (e *Engine) Check(project, stage string, ids []string, count int, force bool) error {
	p, err := e.Store.Load(project)
	if err != nil {
		return err
	}
	return e.preflight(p, stage, normalizeStageIDs(stage, ids), count, force, false)
}

func normalizeStageIDs(stage string, ids []string) []string {
	if stage == "text" || stage == "enroll" {
		return []string{"project"}
	}
	return ids
}

func (e *Engine) preflight(p *Project, stage string, ids []string, count int, force, resume bool) error {
	if len(ids) == 0 || ids[0] == "" {
		return errors.New("请先在左侧选择一条视频")
	}
	if stage != "text" && stage != "enroll" && len(ids) > 1 {
		return errors.New("当前仅支持单条生成，不支持批量提交")
	}
	if resume {
		return nil
	}
	return e.checkInputs(p, stage, ids, count, force)
}

func (e *Engine) checkInputs(p *Project, stage string, ids []string, count int, force bool) error {
	s := e.Store
	if stage == "storyboard_images" {
		toGen := 0
		for _, id := range ids {
			shot, er := p.Find(id)
			if er != nil {
				return er
			}
			if p.SingleProduct(shot) {
				return errors.New("商品单图只需确认一张商品图")
			}
			for i := range p.ShotStoryboard(shot) {
				stKey := ImageStageKey(i)
				r := p.StageRecord(id, stKey)
				if contains([]string{"pending", "submitting", "uncertain", "download_failed"}, Str(r["status"])) {
					return errors.New("有提交还没确认结果。请先恢复已有任务，不要重新生成，以免重复扣费")
				}
				if !force {
					if _, ok := p.Require(shot, stKey, false); ok == nil {
						continue
					}
				}
				toGen++
				in, er := p.Input(id, stKey, 0)
				if er != nil {
					return er
				}
				key, er := s.Key(providers.KeyName(in.Provider))
				if er != nil {
					return er
				}
				if er = e.Factory(in.Provider, in.Config, key).Validate(in); er != nil {
					return er
				}
			}
		}
		if !force && toGen == 0 {
			return errors.New("全部分镜场景图均已就绪")
		}
		return nil
	}
	for _, id := range ids {
		r := p.StageRecord(id, stage)
		if stage != "text" && contains([]string{"pending", "submitting", "uncertain", "download_failed"}, Str(r["status"])) {
			return errors.New("有提交还没确认结果。请先恢复已有任务，不要重新生成，以免重复扣费")
		}
		in, er := p.Input(id, stage, count)
		if er != nil {
			return er
		}
		if stage == "text" {
			e.mu.Lock()
			in.TargetSeconds = e.scriptSeconds
			e.mu.Unlock()
		}
		key, er := s.Key(providers.KeyName(in.Provider))
		if er != nil {
			return er
		}
		if er = e.Factory(in.Provider, in.Config, key).Validate(in); er != nil {
			return er
		}
	}
	return nil
}
func (e *Engine) notify() { e.Store.Notify() }
func (e *Engine) saveJob(j Job) error {
	s := e.Store
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for i := range s.Jobs {
		if s.Jobs[i].ID == j.ID {
			s.Jobs[i] = j
			found = true
			break
		}
	}
	if !found {
		s.Jobs = append(s.Jobs, j)
	}
	return Write(filepath.Join(s.Dir, "jobs.json"), s.Jobs)
}

// Start durably records one task. No HTTP calls occur until it is saved.
func (e *Engine) Start(project, stage string, ids []string, count int, force, resume bool) error {
	return e.start(project, stage, ids, count, force, resume, nil)
}

func (e *Engine) start(project, stage string, ids []string, count int, force, resume bool, plan *Performance) error {
	s := e.Store
	s.action.Lock()
	defer s.action.Unlock()
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		return errors.New("当前任务正在执行，请等待或暂停")
	}
	s.busy = true
	s.mu.Unlock()
	reset := func() { s.mu.Lock(); s.busy = false; s.mu.Unlock() }
	p, err := s.Load(project)
	if err != nil {
		reset()
		return err
	}
	ids = normalizeStageIDs(stage, ids)
	if plan != nil {
		var current Performance
		current, err = e.planPerformance(p, ids[0], count, plan.FFmpeg, plan.options)
		if err == nil && current != *plan {
			err = errors.New("素材或服务已更改，请重新确认生成范围")
		}
	} else if stage == "performance" {
		err = errors.New("请在自然演绎中确认本次生成数量")
	} else {
		err = e.preflight(p, stage, ids, count, force, resume)
	}
	if err != nil {
		reset()
		return err
	}
	j := Job{ID: fmt.Sprint(time.Now().UnixNano()), Project: project, Stage: stage, IDs: append([]string(nil), ids...), Status: "queued", Started: time.Now(), Force: force, Resume: resume, Count: count}
	if err = e.saveJob(j); err != nil {
		reset()
		return err
	}
	e.launch(j, plan)
	return nil
}
func (e *Engine) launch(j Job, plan *Performance) {
	ctx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	e.cancel = cancel
	e.done = make(chan struct{})
	done := e.done
	e.mu.Unlock()
	go func() {
		defer cancel()
		defer close(done)
		j.Status = "running"
		err := e.saveJob(j)
		if err == nil {
			e.notify()
			for _, id := range j.IDs {
				if err = ctx.Err(); err != nil {
					break
				}
				if plan != nil {
					err = e.runPerformance(ctx, j, *plan)
				} else {
					err = e.run(ctx, j, id)
				}
				if err != nil {
					break
				}
			}
		}
		j.Status = "completed"
		j.Message = "已完成"
		if err != nil {
			j.Status = "interrupted"
			if j.Stage == "text" || providers.Definitive(err) {
				j.Status = "failed"
			}
			j.Message = e.Store.Redact(err)
			if ctx.Err() != nil {
				if j.Stage == "text" {
					j.Status = "interrupted"
					j.Message = "已取消本次文案生成"
				} else {
					j.Message = "已暂停；云端任务可能仍在执行，请恢复查询"
				}
			}
		}
		now := time.Now()
		j.Ended = &now
		if er := e.saveJob(j); er != nil {
			j.Message = "任务记录保存失败：" + er.Error()
		}
		e.Store.mu.Lock()
		e.Store.busy = false
		e.Store.mu.Unlock()
		e.notify()
	}()
}
func (e *Engine) Pause() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cancel != nil {
		e.cancel()
	}
}
func (e *Engine) Wait() {
	e.mu.Lock()
	done := e.done
	e.mu.Unlock()
	if done != nil {
		<-done
	}
}
func (e *Engine) run(ctx context.Context, j Job, id string) error {
	if j.Stage == "storyboard_images" {
		p, err := e.Store.Load(j.Project)
		if err != nil {
			return err
		}
		shot, err := p.Find(id)
		if err != nil {
			return err
		}
		for i := range p.ShotStoryboard(shot) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if err := e.runStage(ctx, j, id, ImageStageKey(i)); err != nil {
				return err
			}
		}
		return nil
	}
	return e.runStage(ctx, j, id, j.Stage)
}

func (e *Engine) runStage(ctx context.Context, j Job, id, stage string) error {
	return e.runInput(ctx, j, id, stage, nil)
}

func (e *Engine) runInput(ctx context.Context, j Job, id, stage string, prepared *providers.Input) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p, err := e.Store.Load(j.Project)
	if err != nil {
		return err
	}
	r := p.StageRecord(id, stage)
	if stage != "text" {
		if Str(r["status"]) == "submitting" {
			r["status"] = "uncertain"
			r["message"] = "提交期间中断，请核实供应商控制台"
			if err = p.Save(); err != nil {
				return err
			}
		}
		if r["status"] == "uncertain" {
			return errors.New("提交结果待确认，请在产物卡中填写原任务 ID 或核实未创建任务")
		}
	}
	if !j.Force && stage != "text" && stage != "enroll" {
		shot, _ := p.Find(id)
		if _, err = p.Require(shot, stage, false); err == nil {
			return nil
		}
	}
	if j.Resume && !contains([]string{"pending", "download_failed"}, Str(r["status"])) {
		return errors.New("没有可恢复的云端任务；不会重新提交")
	}
	if stage == "text" || (r["status"] != "pending" && r["status"] != "download_failed") {
		var in providers.Input
		var er error
		if prepared != nil {
			in = *prepared
		} else {
			in, er = p.Input(id, stage, j.Count)
		}
		if er != nil {
			return er
		}
		if stage == "text" && prepared == nil {
			e.mu.Lock()
			in.TargetSeconds = e.scriptSeconds
			e.mu.Unlock()
		}
		if stage == "image" && !j.Force && !p.IsVoiceoverBroll() {
			for _, other := range p.Script {
				or := p.Record(Str(other["id"]), "image")
				if or["provider"] != in.Provider || Obj(or["config"])["model"] != in.Config["model"] {
					continue
				}
				if p.FingerprintMatches(in.Shot, "image", Str(or["fingerprint"])) && or["status"] == "ready" && Hash(Str(or["path"])) == Str(or["sha256"]) {
					copy := Clone(or)
					copy["reused_from"] = other["id"]
					p.Put(id, stage, copy)
					return p.Save()
				}
			}
		}
		key, er := e.Store.Key(providers.KeyName(in.Provider))
		if er != nil {
			return er
		}
		adapter := e.Factory(in.Provider, in.Config, key)
		if er = adapter.Validate(in); er != nil {
			return er
		}
		fp := ""
		if stage == "enroll" {
			fp = p.VoiceKey()
		} else if stage == "audio" {
			shot, _ := p.Find(id)
			fp = p.speechFingerprint(shot)
		} else if stage == "video" {
			shot, _ := p.Find(id)
			fp = p.videoFingerprint(shot)
		} else if stage != "text" && stage != "enroll" {
			// Fingerprint the saved inputs, not the provider request.
			shot, _ := p.Find(id)
			fp = p.Fingerprint(shot, stage)
		}
		if stage == "video" {
			p.keepPreviousVideo(id)
		}
		r = M{"status": "submitting", "fingerprint": fp, "snapshot": in, "provider": in.Provider, "config": in.Config, "started": time.Now().UTC(), "previous": archive(r)}
		if j.Stage == "performance" && stage == "video" {
			mode := in.Cinema
			if in.SourceTaskID != "" {
				mode = "regenerate"
			}
			r["take"] = M{"style": in.Shot["performance_style"], "mode": mode, "native": in.NativeSpeech, "batch": in.Shot["performance_batch"], "duration": in.TargetSeconds}
		}
		p.SetStage(id, stage, r)
		if err = p.Save(); err != nil {
			return err
		}
		e.notify()
		result, er := adapter.Submit(ctx, in)
		if er != nil {
			r["status"] = "uncertain"
			if stage == "text" || providers.Definitive(er) {
				r["status"] = "failed"
			}
			r["message"] = e.Store.Redact(er)
			if saveErr := p.Save(); saveErr != nil {
				return fmt.Errorf("%v；状态保存失败：%w", er, saveErr)
			}
			return er
		}
		// Save remote IDs and URLs BEFORE polling or downloading anything.
		r["task_id"], r["url"], r["extension"], r["voice_id"], r["usage"] = result.TaskID, result.URL, result.Extension, result.VoiceID, result.Usage
		r["status"] = "pending"
		if err = p.Save(); err != nil {
			return err
		}
		e.notify()
		if result.Status == "succeeded" {
			return e.finish(ctx, p, j, id, stage, r, result)
		}
	}
	provider := Str(r["provider"])
	config := Obj(r["config"])
	key, err := e.Store.Key(providers.KeyName(provider))
	if err != nil {
		return err
	}
	adapter := e.Factory(provider, config, key)
	if Str(r["task_id"]) == "" {
		if Str(r["url"]) != "" {
			return e.finish(ctx, p, j, id, stage, r, providers.Result{Status: "succeeded", URL: Str(r["url"]), Extension: Str(r["extension"]), VoiceID: Str(r["voice_id"])})
		}
		r["status"] = "uncertain"
		r["message"] = "同步响应未完整保存，请核实控制台"
		if err = p.Save(); err != nil {
			return err
		}
		return errors.New(Str(r["message"]))
	}
	for {
		result, er := adapter.Poll(ctx, BaseProviderStage(stage), Str(r["task_id"]))
		if er != nil {
			if result.Status == "failed" {
				r["status"] = "failed"
			}
			r["message"] = e.Store.Redact(er)
			if saveErr := p.Save(); saveErr != nil {
				return saveErr
			}
			return er
		}
		if result.Status == "succeeded" {
			r["url"], r["extension"], r["usage"] = result.URL, result.Extension, result.Usage
			if err = p.Save(); err != nil {
				return err
			}
			return e.finish(ctx, p, j, id, stage, r, result)
		}
		e.notify()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(e.PollInterval):
		}
	}
}
func archive(r M) any {
	if len(r) == 0 {
		return nil
	}
	copy := Clone(r)
	delete(copy, "snapshot")
	delete(copy, "previous")
	return copy
}
func (e *Engine) finish(ctx context.Context, p *Project, j Job, id, stage string, r M, result providers.Result) error {
	if stage == "text" {
		file := filepath.Join(p.Work, "drafts", j.ID+".json")
		if err := fsutil.Write(file, []byte(result.Text), 0600); err != nil {
			return err
		}
		r["path"] = file
		r["sha256"] = Hash(file)
		if err := p.SaveDraftCandidates(result.Text, j.Count); err != nil {
			r["status"] = "failed"
			r["message"] = e.Store.Redact(err)
			if saveErr := p.Save(); saveErr != nil {
				return fmt.Errorf("%v；状态保存失败：%w", err, saveErr)
			}
			return err
		}
		r["status"] = "ready"
		r["message"] = ""
		return p.Save()
	}
	if stage == "enroll" {
		if result.VoiceID == "" {
			return errors.New("服务未返回音色 ID")
		}
		p.bindVoice(r, result.VoiceID)
		return p.Save()
	}
	ext := result.Extension
	if ext != ".mp4" && ext != ".png" && ext != ".wav" && ext != ".mp3" {
		return errors.New("供应商返回的文件类型无效")
	}
	file := filepath.Join(p.Work, "assets", id+"-"+stage+"-"+j.ID+ext)
	// Synchronous bytes are persisted first; a later decode failure must not resubmit.
	var err error
	if len(result.Data) > 0 {
		err = fsutil.Write(file, result.Data, 0600)
	} else {
		err = e.Download(ctx, result.URL, file)
	}
	if err != nil {
		r["status"] = "download_failed"
		r["message"] = e.Store.Redact(err)
		if se := p.Save(); se != nil {
			return se
		}
		return err
	}
	r["path"], r["sha256"], r["status"], r["review"], r["message"] = file, Hash(file), "ready", M{"accepted": false}, ""
	if stage == "video" && r["take"] != nil {
		p.addTake(id, r)
	}
	if stage == "audio" {
		seconds, er := e.Measure(file)
		if er != nil {
			r["status"] = "invalid"
			r["message"] = er.Error()
		} else {
			r["seconds"] = seconds
			maxSec := p.MaxAudioSeconds()
			if seconds < 2 || seconds > maxSec {
				r["message"] = fmt.Sprintf("配音须为 2–%.0f 秒，请修改文案或重新配音", maxSec)
			}
		}
	}
	if err = p.Save(); err != nil {
		return err
	}
	e.notify()
	return nil
}

// Recover only queries tasks that have known IDs or result URLs. It never generates.
func (e *Engine) Recover() {
	for _, ref := range e.Store.References() {
		p, err := e.Store.Load(ref.ID)
		if err != nil {
			continue
		}
		for _, stage := range []string{"enroll", "image", "image_2", "image_3", "image_4", "audio", "video"} {
			ids := []string{}
			shots := p.Script
			if stage == "enroll" {
				shots = []M{{"id": "project"}}
			}
			for _, shot := range shots {
				id := Str(shot["id"])
				r := p.StageRecord(id, stage)
				if r["status"] == "submitting" {
					r["status"] = "uncertain"
					r["message"] = "上次提交中断，请核实控制台"
					_ = p.Save()
				}
				if contains([]string{"pending", "download_failed"}, Str(r["status"])) && (Str(r["task_id"]) != "" || Str(r["url"]) != "") {
					ids = append(ids, id)
				}
			}
			if len(ids) > 0 {
				if err = e.Start(ref.ID, stage, ids, 0, false, true); err == nil {
					e.Wait()
				}
			}
		}
	}
}

var (
	stageCueRe      = regexp.MustCompile(`【[^】]*】|\[[^\]]*\]`)
	speakerPrefixRe = regexp.MustCompile(`^\s*(?:主播|口播|旁白|台词|文案)\s*[：:]\s*`)
	dupCommaRe      = regexp.MustCompile(`，{2,}`)
	commaBeforeEnd  = regexp.MustCompile(`，+([。！？])`)
	multiSpaceRe    = regexp.MustCompile(`[ \t\r\n]+`)
)

func extractOpening(shot M) string {
	if h := strings.TrimSpace(Str(shot["hook"])); h != "" {
		return h
	}
	t := strings.TrimSpace(Str(shot["t"]))
	if t == "" {
		return ""
	}
	var out []rune
	for _, r := range t {
		out = append(out, r)
		if r == '。' || r == '！' || r == '？' || r == '!' || r == '?' || r == '\n' {
			break
		}
		if len(out) >= 22 {
			return string(out) + "…"
		}
	}
	return strings.TrimSpace(string(out))
}

func extractJSONArray(raw string) string {
	text := strings.TrimSpace(raw)
	text = strings.TrimPrefix(text, "```json")
	text = strings.TrimPrefix(text, "```JSON")
	text = strings.TrimPrefix(text, "```")
	text = strings.TrimSuffix(strings.TrimSpace(text), "```")
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") {
		var tmp []M
		if json.Unmarshal([]byte(text), &tmp) == nil {
			return text
		}
	}
	for i := 0; i < len(text); i++ {
		if text[i] != '[' {
			continue
		}
		for j := len(text) - 1; j > i; j-- {
			if text[j] != ']' {
				continue
			}
			candidate := strings.TrimSpace(text[i : j+1])
			var tmp []M
			if json.Unmarshal([]byte(candidate), &tmp) == nil {
				return candidate
			}
		}
	}
	// Recover arrays missing a trailing closing bracket (e.g. truncated fence output).
	if firstBracket, lastBrace := strings.IndexByte(text, '['), strings.LastIndexByte(text, '}'); firstBracket >= 0 && lastBrace > firstBracket {
		candidate := strings.TrimRight(strings.TrimSpace(text[firstBracket:lastBrace+1]), ", \t\r\n") + "]"
		var tmp []M
		if json.Unmarshal([]byte(candidate), &tmp) == nil {
			return candidate
		}
	}
	// Wrap a single JSON object into a 1-element array when the model omits [ ].
	if firstBrace, lastBrace := strings.IndexByte(text, '{'), strings.LastIndexByte(text, '}'); firstBrace >= 0 && lastBrace > firstBrace {
		candidate := "[" + strings.TrimSpace(text[firstBrace:lastBrace+1]) + "]"
		var tmp []M
		if json.Unmarshal([]byte(candidate), &tmp) == nil {
			return candidate
		}
	}
	return text
}

// CleanSpokenScript strips narrator tags, stage cues, dashes, and semicolons for clean TTS delivery.
func CleanSpokenScript(s string) string {
	s = stageCueRe.ReplaceAllString(s, "")
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		line = speakerPrefixRe.ReplaceAllString(line, "")
		line = strings.TrimSpace(line)
		if line != "" {
			cleaned = append(cleaned, line)
		}
	}
	out := strings.Join(cleaned, " ")
	out = strings.NewReplacer("——", "，", "—", "，", "；", "，", ";", "，").Replace(out)
	out = multiSpaceRe.ReplaceAllString(out, " ")
	out = dupCommaRe.ReplaceAllString(out, "，")
	out = commaBeforeEnd.ReplaceAllString(out, "$1")
	out = strings.TrimLeft(out, "， ")
	return strings.TrimSpace(out)
}

// EstimateSpeech allows about 1.5 seconds for breathing in a 52-character
// short script. Scale the allowance down for short lines and up for long reads.
func EstimateSpeech(s string) (int, float64) {
	n := 0
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			continue
		}
		n++
	}
	seconds := float64(n)/4.5 + float64(n)*1.5/52
	return n, math.Round(seconds*10) / 10
}

// FormatStoryboard converts a slice of storyboard shots into an editable timecode script summary.
func FormatStoryboard(rawList []M) string {
	if len(rawList) == 0 {
		return ""
	}
	lines := make([]string, 0, len(rawList))
	for i, s := range rawList {
		tm := strings.TrimSpace(Str(s["time"]))
		if tm == "" {
			tm = fmt.Sprintf("镜 %d", i+1)
		}
		var tags []string
		if st := strings.TrimSpace(Str(s["shot_type"])); st != "" {
			tags = append(tags, st)
		}
		if i > 0 {
			if tr := providers.NormalizeTransition(Str(s["transition"])); tr != "" {
				tags = append(tags, tr)
			}
		}
		tagStr := ""
		if len(tags) > 0 {
			tagStr = "（" + strings.Join(tags, " · ") + "）"
		}
		vis := strings.TrimSpace(Str(s["visual"]))
		if vis == "" {
			vis = strings.TrimSpace(Str(s["scene"]))
		}
		sfx := strings.TrimSpace(Str(s["sfx"]))
		line := fmt.Sprintf("[%s] %s%s", tm, tagStr, vis)
		if sfx != "" {
			line += " [环境声: " + sfx + "]"
		}
		lines = append(lines, strings.TrimSpace(line))
	}
	return strings.Join(lines, "\n")
}

// ParseDraftsForMode decodes and validates drafts according to project creation mode (requiring 3-4 storyboard scenes in voiceover_broll).
func ParseDraftsForMode(raw string, count int, mode string) ([]M, error) {
	text := extractJSONArray(raw)
	var drafts []M
	// Decode in memory; the raw response already lives in drafts/ for recovery.

	if err := json.Unmarshal([]byte(text), &drafts); err != nil {
		return nil, err
	}
	if len(drafts) == 0 {
		return nil, errors.New("模型未返回有效文案条目，原文已保存在文案产物中")
	}
	if count > 0 && len(drafts) != count {
		return nil, fmt.Errorf("模型返回 %d 条，预期 %d 条；原文已保存在文案产物中", len(drafts), count)
	}
	isBroll := mode == providers.ModeVoiceoverBroll
	for _, d := range drafts {
		if d == nil {
			return nil, errors.New("模型返回空文案条目")
		}
		for _, k := range []string{"hook", "body", "cta"} {
			if cleaned := CleanSpokenScript(Str(d[k])); cleaned != "" {
				d[k] = cleaned
			}
		}
		line, _ := d["spoken_text"].(string)
		spoken := CleanSpokenScript(line)
		if spoken == "" {
			return nil, errors.New("模型返回空文案，原文已保留")
		}
		// Translate the writer's response once. Project data has one source of truth.
		action := strings.TrimSpace(Str(d["visual_action"]))
		delete(d, "spoken_text")
		delete(d, "visual_action")
		d["t"] = spoken

		if isBroll {
			rawList, _ := d["storyboard"].([]any)
			if len(rawList) < MinStoryboardShots || len(rawList) > MaxStoryboardShots {
				return nil, errors.New("不出镜旁白带货每条须包含 3–4 个分镜，原文已保存在文案产物中")
			}
			for _, item := range rawList {
				if len(Obj(item)) == 0 {
					return nil, errInvalidStoryboard
				}
			}
			sb := normalizeStoryboardSlice(rawList, Str(d["scene"]))
			d["storyboard"] = sb
			if Str(d["scene"]) == "" {
				d["scene"] = Str(sb[0]["scene"])
			}
			d["motion"] = FormatStoryboard(sb)
			sd := strings.TrimSpace(Str(d["sound_design"]))
			if sd == "" {
				sd = "以细腻真实的商品物理环境声为主，搭配一点极轻舒缓的氛围纯音乐配乐，绝对无人声对白"
			}
			d["sound_design"] = sd
		} else {
			d["motion"] = action
			if Str(d["scene"]) == "" {
				d["scene"] = "人物正面半身，商品在身旁，固定机位"
			}
		}

		if Num(d["estimated_seconds"]) <= 0 {
			_, d["estimated_seconds"] = EstimateSpeech(spoken)
		}
	}
	return drafts, nil
}

func (p *Project) candidatesPath() string {
	return filepath.Join(p.Work, "candidates.json")
}

// Candidates loads pending AI script candidates awaiting user selection.
func (p *Project) Candidates() []M {
	if p == nil || p.Work == "" || !Exists(p.candidatesPath()) {
		return nil
	}
	var list []M
	if err := Read(p.candidatesPath(), &list); err != nil {
		return nil
	}
	return list
}

// SaveDraftCandidates parses and stores generated script candidates without adding them to script.json.
func (p *Project) SaveDraftCandidates(raw string, count int) error {
	drafts, err := ParseDraftsForMode(raw, 0, p.Mode())
	if err != nil {
		return err
	}
	if count > 0 && len(drafts) > count {
		drafts = drafts[:count]
	}
	stamp := time.Now().UnixNano()
	for i, d := range drafts {
		d["id"] = fmt.Sprintf("c%d_%02d", stamp, i+1)
	}
	return Write(p.candidatesPath(), drafts)
}
