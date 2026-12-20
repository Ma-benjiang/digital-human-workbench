package studio

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"koubo.workbench/internal/media"
	"koubo.workbench/internal/providers"
)

var performanceStyles = [...]string{"自然交流", "温柔分享", "利落讲解"}

// Performance is a quote for one explicit user confirmation. Only individual
// cloud receipts survive restart; recovery never launches further paid takes.
type Performance struct {
	Project, ID, FFmpeg, Notice string
	Count                       int
	options                     ShootOptions
	referenceSeconds            float64
	referenceHash, lastHash     string
	sourceTask                  string
	portrait                    bool
	inputs                      string
}

func (e *Engine) PlanPerformance(project, id string, count int, ffmpeg string, options ShootOptions) (Performance, error) {
	p, err := e.Store.Load(project)
	if err != nil {
		return Performance{}, err
	}
	return e.planPerformance(p, id, count, ffmpeg, options)
}

func (e *Engine) StartPerformance(plan Performance) error {
	return e.start(plan.Project, "performance", []string{plan.ID}, plan.Count, true, false, &plan)
}

func (e *Engine) planPerformance(p *Project, id string, count int, ffmpeg string, options ShootOptions) (Performance, error) {
	q := Performance{Project: p.Ref.ID, ID: id, Count: count, FFmpeg: ffmpeg, options: options}
	v, c := stageConfig(p, "video")
	model := Str(c["model"])
	if p.IsVoiceoverBroll() || !providers.IsPerformanceModel(v, model) {
		return q, errors.New("请在账号设置中选择支持自然演绎的视频模型")
	}
	if p.Unresolved() {
		return q, errors.New("请先查询或核实未完成的任务，避免重复付费")
	}
	if count < 1 || count > len(performanceStyles) {
		return q, errors.New("每次可生成 1–3 条样片")
	}
	shot, err := p.Find(id)
	if err != nil {
		return q, err
	}
	if err := q.checkSources(p, shot); err != nil {
		return q, err
	}
	check := func(in providers.Input) error {
		key, err := e.Store.Key(providers.KeyName(in.Provider))
		if err != nil {
			return err
		}
		return e.Factory(in.Provider, in.Config, key).Validate(in)
	}
	if options.SourceOnly() {
		in := q.sourceInput(p, shot)
		if err := check(in); err != nil {
			return q, err
		}
		q.inputs = Digest(M{"config": c, "shot": shot, "source": q.sourceTask, "file": q.referenceHash})
		q.Notice = q.sourceNotice(in)
		return q, nil
	}
	photo := p.Local(p.Config["avatar"])
	if im := p.Record(id, "image"); im["status"] == "ready" && im["source"] != "portrait" {
		if _, err := p.Require(shot, "image", true); err != nil {
			return q, err
		}
		photo = Str(im["path"])
	} else {
		q.portrait = true
		if !Exists(photo) {
			return q, errors.New("请上传一张已授权的主播正面照，或确认出镜场景图")
		}
	}
	if IsPlaceholderScript(Str(shot["t"])) {
		return q, errors.New("请在第 2 步填写台词")
	}
	var guide string
	if UsesReference(shot) {
		if options.Mode == "frames" {
			return q, errors.New("指定首尾帧仅支持原生生成声音")
		}
		recording, err := p.Require(shot, "audio", true)
		if err != nil {
			return q, err
		}
		guide = Str(recording["sha256"])
	}
	preview := p.performanceInput(shot, photo, performanceStyles[0])
	q.direct(&preview)
	if err := check(preview); err != nil {
		return q, err
	}
	outputLimit := providers.PerformanceLimit(v, model, true)
	_, maxOutput := providers.ShootRange(v, model, q.referenceSeconds)
	outputLimit = min(outputLimit, maxOutput)
	_, estimate := EstimateSpeech(Str(shot["t"]))
	if options.Seconds > 0 && estimate > float64(options.Seconds)*1.2 {
		return q, errors.New("台词可能说不完，请缩短台词或增加时长")
	}
	if estimate > float64(outputLimit) {
		return q, fmt.Errorf("所选方式最长 %d 秒，请精简台词或更换视频模型", outputLimit)
	}
	materials := "已确认的出镜图"
	if q.portrait {
		materials = "主播原照"
	}
	if len(preview.Images) == 2 {
		materials += "、商品图"
	}
	if options.Mode == "frames" {
		materials += "作为开场画面（不附商品参考图）"
		if options.LastFrame != "" {
			materials += "、指定的结尾图片"
		}
	}
	if options.Video != "" {
		materials += fmt.Sprintf("、动作示范原片（含原声，%.1f 秒，视频输入可能另计费）", q.referenceSeconds)
	}
	if preview.NativeSpeech {
		materials += "、台词（模型直接发声）"
	} else {
		materials += "、台词及已确认的参考音频"
	}
	timeLabel := fmt.Sprintf("每条预计 %d 秒", providers.VideoDuration(preview))
	if options.Seconds == -1 {
		timeLabel = fmt.Sprintf("智能时长，按实际生成计费，每条最长 %d 秒", maxOutput)
	}
	q.Notice = fmt.Sprintf("视频 %d 次 · %s · %s · %s，%s。发送%s和表演要求。", count, providers.VendorLabel(v), model, c["resolution"], timeLabel, materials)
	q.Notice += "\n\n以上服务可能分别计费。请确认肖像、声音和商品素材已获授权。样片仍须本人审看，不会自动发布。"
	q.inputs = Digest(M{"config": p.Config, "shot": shot, "photo": Hash(photo), "product": Hash(preview.Product), "guide": guide, "count": count, "project": p.Ref.ID, "id": id, "ffmpeg": ffmpeg})
	return q, nil
}

func (p *Project) performanceInput(shot M, photo, style string) providers.Input {
	v, c := stageConfig(p, "video")
	in := providers.Input{Provider: v, Stage: "video", Mode: p.Mode(), Config: c, Shot: Clone(shot), Image: photo, Product: p.Local(p.Config["product_image"]), NativeSpeech: !UsesReference(shot)}
	delete(in.Shot, "voice_id")
	delete(in.Shot, "voice_provider")
	delete(in.Shot, "voice_model")
	in.Shot["performance_style"] = style
	if in.Product != "" && Hash(in.Product) != Hash(in.Image) {
		in.Images = []string{in.Image, in.Product}
	}
	if in.NativeSpeech {
		_, in.Seconds = EstimateSpeech(Str(shot["t"]))
		in.Seconds = max(2, in.Seconds)
	} else {
		au := p.Record(Str(shot["id"]), "audio")
		in.Audio, in.Seconds = Str(au["path"]), Num(au["seconds"])
	}
	return in
}

func (e *Engine) runPerformance(ctx context.Context, j Job, q Performance) error {
	load := func() (*Project, error) { return e.Store.Load(q.Project) }
	p, err := load()
	if err != nil {
		return err
	}
	if q.options.SourceOnly() {
		shot, err := p.Find(q.ID)
		if err != nil {
			return err
		}
		if err := q.verifyFiles(); err != nil {
			return err
		}
		in := q.sourceInput(p, shot)
		in.Shot["performance_batch"] = j.ID
		if q.sourceTask != "" {
			in.Shot["performance_batch"] = Obj(p.Record(q.ID, "video")["take"])["batch"]
		}
		return e.runInput(ctx, j, q.ID, "video", &in)
	}
	shot, err := p.Find(q.ID)
	if err != nil {
		return err
	}
	if q.portrait {
		shot["image_override"] = p.Config["avatar"]
		if err := Write(filepath.Join(p.Ref.Root, "script.json"), p.Script); err != nil {
			return err
		}
		path := p.Local(shot["image_override"])
		p.Put(q.ID, "image", M{"source": "portrait", "path": path, "sha256": Hash(path), "fingerprint": p.Fingerprint(shot, "image"), "status": "ready", "review": M{"accepted": true, "source": "selected_portrait"}})
	}
	if err := p.Invalidate(); err != nil {
		return err
	}
	fp := p.videoFingerprint(shot)
	for i, style := range performanceStyles[:q.Count] {
		if err := ctx.Err(); err != nil {
			return err
		}
		p, err = load()
		if err != nil {
			return err
		}
		shot, err = p.Find(q.ID)
		if err != nil {
			return err
		}
		if p.videoFingerprint(shot) != fp {
			return errors.New("制作输入已变化，已停止提交后续样片")
		}
		im, err := p.Require(shot, "image", true)
		if err != nil {
			return err
		}
		if UsesReference(shot) {
			if _, err := p.Require(shot, "audio", true); err != nil {
				return err
			}
		}
		in := p.performanceInput(shot, Str(im["path"]), style)
		if err := q.verifyFiles(); err != nil {
			return err
		}
		q.direct(&in)
		in.Shot["performance_batch"] = j.ID
		takeJob := j
		takeJob.ID = fmt.Sprintf("%s-%d", j.ID, i+1)
		if err := e.runInput(ctx, takeJob, q.ID, "video", &in); err != nil {
			return err
		}
		if q.FFmpeg == "" {
			continue
		}
		p, err = load()
		if err != nil {
			return err
		}
		if err = p.rankTake(ctx, q.ID, q.FFmpeg); err != nil {
			return err
		}
		e.notify()
	}
	return nil
}

// Takes live beside the current video so replacing a take never recursively
// embeds the whole batch in the next take's snapshot.
func (p *Project) addTake(id string, r M) {
	batch := Obj(r["take"])["batch"]
	set := p.Record(id, "performances")
	if set["batch"] != batch {
		set = M{"batch": batch}
	}
	list, _ := set["items"].([]any)
	item := Clone(r)
	delete(item, "previous")
	set["items"] = append(list, item)
	p.Put(id, "performances", set)
}

func (p *Project) Takes(id string) []M {
	list, _ := p.Record(id, "performances")["items"].([]any)
	var out []M
	for _, item := range list {
		out = append(out, Obj(item))
	}
	return out
}

func (p *Project) rankTake(ctx context.Context, id, ffmpeg string) error {
	list := p.Takes(id)
	if len(list) == 0 {
		return errors.New("样片记录缺失")
	}
	r := list[len(list)-1]
	meta := Obj(r["take"])
	seconds := Num(p.Record(id, "audio")["seconds"])
	if Bool(meta["native"]) {
		seconds = 0
	}
	score, err := media.AssessPerformance(ctx, ffmpeg, Str(r["path"]), seconds)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		meta["warning"] = err.Error()
	} else {
		meta["score"] = score.Score
		meta["reasons"] = strings.Join(score.Reasons, "；")
	}
	best := -1
	for i, item := range list {
		m := Obj(item["take"])
		delete(m, "recommended")
		if m["score"] != nil && (best < 0 || Num(m["score"]) > Num(Obj(list[best]["take"])["score"])) {
			best = i
		}
	}
	if best >= 0 {
		Obj(list[best]["take"])["recommended"] = true
		p.Put(id, "video", Clone(list[best]))
	} else {
		// Keep the file available for manual review without endorsing it.
		p.Put(id, "video", Clone(r))
	}
	return p.Save()
}

func (s *Store) SelectTake(project, id, path string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待生成完成")
	}
	p, err := s.Load(project)
	if err != nil {
		return err
	}
	if p.Unresolved() {
		return errors.New("请先处理未完成的云端任务")
	}
	shot, err := p.Find(id)
	if err != nil {
		return err
	}
	for _, item := range p.Takes(id) {
		if Str(item["path"]) != path {
			continue
		}
		if !p.videoMatches(shot, item) || Str(item["sha256"]) == "" || Hash(path) != Str(item["sha256"]) {
			return errors.New("样片或制作输入已变化，请重新生成")
		}
		p.keepPreviousVideo(id)
		take := Clone(item)
		take["review"] = M{"accepted": false}
		p.Put(id, "video", take)
		return p.Invalidate()
	}
	return errors.New("未找到所选样片")
}
