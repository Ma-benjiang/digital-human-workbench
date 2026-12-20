package studio

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"koubo.workbench/internal/providers"
)

var modelStages = []string{"text", "image", "voice", "video"}

// Model choices are shared by all projects. Only the explicit selections are
// persisted. Service URLs and credentials are never read from project files.
func ModelSettings(c M) M {
	settings := M{}
	for _, stage := range modelStages {
		v := Str(c[stage+"_provider"])
		params := Obj(Obj(c[stage+"s"])[v])
		settings[stage] = M{"provider": v, "model": strings.TrimSpace(Str(params["model"]))}
	}
	return settings
}

func validateModels(settings M) error {
	for _, stage := range modelStages {
		choice := Obj(settings[stage])
		v, model := Str(choice["provider"]), Str(choice["model"])
		if v == "" && model == "" {
			continue
		}
		if providers.NormalizeVendor(v) == "" {
			return errUnsupportedVendor
		}
		if model == "" || !providers.Describe(v, stage, model).Ready {
			return fmt.Errorf("请选择%s支持的%s模型", providers.VendorLabel(v), StageTitle(stage))
		}
	}
	return nil
}

func ValidateConfig(c M) error {
	if hasSecret(c) {
		return errors.New("密钥必须保存在系统密钥库，不能写入工程配置")
	}
	if c["mode"] != providers.ModeTalkingHead && c["mode"] != providers.ModeVoiceoverBroll {
		return errors.New("项目制作方式缺失或无效")
	}
	if !contains([]string{"9:16", "16:9", "1:1", "3:4", "4:3"}, Str(c["ratio"])) {
		return errors.New("画幅比例无效")
	}
	if !contains([]string{"480P", "720P", "768P", "1080P", "2K", "4K"}, Str(c["resolution"])) {
		return errors.New("分辨率无效")
	}
	return validateModels(ModelSettings(c))
}

func (s *Store) Defaults() (M, error) {
	c := DefaultConfig()
	file := filepath.Join(s.Dir, "models.json")
	if !Exists(file) {
		return c, nil
	}
	var settings M
	if err := Read(file, &settings); err != nil {
		return nil, err
	}
	// An unavailable speech model must not lock projects out of the settings page.
	voice := Obj(settings["voice"])
	if v := providers.NormalizeVendor(Str(voice["provider"])); v != "" && !providers.Describe(v, "voice", Str(voice["model"])).Ready {
		delete(settings, "voice")
	}
	if err := validateModels(settings); err != nil {
		return nil, err
	}
	for _, stage := range modelStages {
		choice := Obj(settings[stage])
		v, model := Str(choice["provider"]), Str(choice["model"])
		if v == "" {
			continue
		}
		c[stage+"_provider"] = v
		params := Obj(Obj(c[stage+"s"])[v])
		params["model"] = model
	}
	matchResolution(c)
	return c, nil
}

func matchResolution(c M) {
	v := Str(c["video_provider"])
	model := Str(Obj(Obj(c["videos"])[v])["model"])
	valid := providers.Describe(v, "video", model).Resolutions
	if len(valid) == 0 || slices.Contains(valid, Str(c["resolution"])) {
		return
	}
	for _, resolution := range []string{"720P", "768P", "1080P"} {
		if slices.Contains(valid, resolution) {
			c["resolution"] = resolution
			return
		}
	}
}

func (s *Store) SaveModels(c M) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	if err := ValidateConfig(c); err != nil {
		return err
	}
	return Write(filepath.Join(s.Dir, "models.json"), ModelSettings(c))
}

func projectFields(c M) M {
	fields := maps.Clone(c)
	for _, stage := range modelStages {
		delete(fields, stage+"_provider")
		delete(fields, stage+"s")
	}
	return fields
}

func (p *Project) Invalidate() error {
	stages := append(append([]string{}, AllShotCheckStages...), "export")
	for _, shot := range p.Script {
		for _, stage := range stages {
			r := p.Record(Str(shot["id"]), stage)
			if r["status"] == "ready" && !p.FingerprintMatches(shot, stage, Str(r["fingerprint"])) {
				// A transcript change requires listening again, not importing the
				// same recording again. Require still verifies the original bytes.
				if stage == "audio" && r["provider"] == "local" {
					r["fingerprint"] = p.Fingerprint(shot, stage)
					r["review"] = M{"accepted": false}
					continue
				}
				if stage == "video" && Bool(Obj(r["review"])["accepted"]) {
					p.keepPreviousVideo(Str(shot["id"]))
				}
				r["status"] = "stale"
				r["review"] = M{"accepted": false}
				r["message"] = "输入已变化，旧文件保留"
			}
		}
	}
	return p.Save()
}
func (p *Project) Unresolved() bool {
	if contains([]string{"submitting", "pending", "uncertain", "download_failed"}, Str(p.StageRecord("project", "enroll")["status"])) {
		return true
	}
	for _, shot := range p.Script {
		for _, st := range AllShotCheckStages {
			if contains([]string{"submitting", "pending", "uncertain", "download_failed"}, Str(p.Record(Str(shot["id"]), st)["status"])) {
				return true
			}
		}
	}
	return false
}
func (p *Project) DisplayStatus(shot M, stage string) string {
	r := p.Record(Str(shot["id"]), stage)
	st := Str(r["status"])
	if st == "ready" {
		if _, err := p.Require(shot, stage, false); err != nil {
			return "stale"
		}
	}
	if st == "" {
		return "empty"
	}
	return st
}
func (s *Store) Review(project, id, stage string, accepted bool) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	p, e := s.Load(project)
	if e != nil {
		return e
	}
	shot, e := p.Find(id)
	if e != nil {
		return e
	}
	r, e := p.Require(shot, stage, false)
	if e != nil {
		return e
	}
	maxSec := p.MaxAudioSeconds()
	if stage == "audio" && (Num(r["seconds"]) < 2 || Num(r["seconds"]) > maxSec) {
		return fmt.Errorf("配音须为 2–%.0f 秒，请修改文案或重新配音", maxSec)
	}
	r["review"] = M{"accepted": accepted, "at": time.Now().UTC()}
	return p.Save()
}
func (s *Store) ImportSceneSlot(project, id string, slotIdx int, file string) error {
	s.action.Lock()
	defer s.action.Unlock()
	return s.importSceneSlot(project, id, slotIdx, file, "uploaded", false)
}
func (s *Store) UseProductAsScene(project, id string, slotIdx int) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	p, e := s.Load(project)
	if e != nil {
		return e
	}
	prod := p.Local(p.Config["product_image"])
	if !Exists(prod) {
		return errors.New("请先在第 1 步上传商品图片")
	}
	return s.importSceneSlot(project, id, slotIdx, prod, "product_image", true)
}
func (s *Store) importSceneSlot(project, id string, slotIdx int, file, source string, accepted bool) error {
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	if slotIdx < 0 || slotIdx >= MaxStoryboardShots {
		return errors.New("分镜序号超出范围")
	}
	p, e := s.Load(project)
	if e != nil {
		return e
	}
	if p.Unresolved() {
		return errors.New("请先恢复未解决的云端任务")
	}
	shot, e := p.Find(id)
	if e != nil {
		return e
	}
	if (!p.IsVoiceoverBroll() && slotIdx != 0) || (p.IsVoiceoverBroll() && slotIdx >= len(p.ShotStoryboard(shot))) {
		return errors.New("分镜序号不存在")
	}
	stKey := ImageStageKey(slotIdx)
	if status := Str(p.Record(id, stKey)["status"]); status == "pending" || status == "submitting" || status == "uncertain" || status == "download_failed" {
		return errors.New("该分镜仍有未解决的生图任务，请先查询或恢复")
	}
	ext := strings.ToLower(filepath.Ext(file))
	if !contains([]string{".jpg", ".jpeg", ".png", ".webp"}, ext) {
		return errors.New("请选择图片")
	}
	h := Hash(file)
	if h == "" {
		return errors.New("无法读取图片")
	}
	target := filepath.Join(p.Ref.Root, "inputs", "scene-"+h[:16]+ext)
	if e = Copy(file, target); e != nil {
		return e
	}
	rel, _ := filepath.Rel(p.Ref.Root, target)
	if p.IsVoiceoverBroll() {
		sb := p.ShotStoryboard(shot)
		sb[slotIdx]["image_override"] = rel
		shot["storyboard"] = sb
	} else {
		shot["image_override"] = rel
	}
	if e = Write(filepath.Join(p.Ref.Root, "script.json"), p.Script); e != nil {
		return e
	}
	review := M{"accepted": accepted}
	if accepted {
		review["at"] = time.Now().UTC()
	}
	p.Put(id, stKey, M{"status": "ready", "path": target, "sha256": h, "fingerprint": p.Fingerprint(shot, stKey), "source": source, "review": review})
	return p.Invalidate()
}
func (s *Store) reuseShotImageSlotLocked(p *Project, shot M, slotIdx int, from string, srcRecord M) error {
	id := Str(shot["id"])
	stKey := ImageStageKey(slotIdx)
	if status := Str(p.Record(id, stKey)["status"]); status == "pending" || status == "submitting" || status == "uncertain" || status == "download_failed" {
		return errors.New("目标条目仍有未解决的场景生图任务，请先查询或恢复")
	}
	srcPath := Str(srcRecord["path"])
	h := Hash(srcPath)
	if h == "" {
		return errors.New("无法读取源场景图片")
	}
	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext == "" {
		ext = ".png"
	}
	target := filepath.Join(p.Ref.Root, "inputs", "scene-"+h[:16]+ext)
	if e := Copy(srcPath, target); e != nil {
		return e
	}
	rel, _ := filepath.Rel(p.Ref.Root, target)
	if p.IsVoiceoverBroll() {
		sb := p.ShotStoryboard(shot)
		if slotIdx < len(sb) {
			sb[slotIdx]["image_override"] = rel
			shot["storyboard"] = sb
		}
	} else {
		shot["image_override"] = rel
	}
	p.Put(id, stKey, M{
		"status":      "ready",
		"path":        target,
		"sha256":      h,
		"fingerprint": p.Fingerprint(shot, stKey),
		"source":      "reused",
		"reused_from": from,
		"review":      M{"accepted": true, "at": time.Now().UTC()},
	})
	return nil
}

func (s *Store) approvedSceneSet(p *Project, shot M) ([]M, error) {
	if !p.IsVoiceoverBroll() || p.SingleProduct(shot) {
		r, err := p.Require(shot, "image", true)
		if err != nil {
			return nil, err
		}
		return []M{r}, nil
	}
	sb := p.ShotStoryboard(shot)
	recs := make([]M, 0, len(sb))
	for i := range sb {
		r, err := p.Require(shot, ImageStageKey(i), true)
		if err != nil {
			return nil, fmt.Errorf("镜 %d %v", i+1, err)
		}
		recs = append(recs, r)
	}
	return recs, nil
}

func (s *Store) ReuseScene(project, id, from string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	p, e := s.Load(project)
	if e != nil {
		return e
	}
	if p.Unresolved() {
		return errors.New("请先恢复未解决的云端任务")
	}
	if id == from {
		return errors.New("不能复用同一条目的场景图")
	}
	a, e := p.Find(from)
	if e != nil {
		return e
	}
	srcRecs, e := s.approvedSceneSet(p, a)
	if e != nil {
		return e
	}
	shot, e := p.Find(id)
	if e != nil {
		return e
	}
	if p.IsVoiceoverBroll() && !p.SingleProduct(shot) {
		dstSB := p.ShotStoryboard(shot)
		if len(srcRecs) < len(dstSB) {
			return fmt.Errorf("源条目仅通过 %d 张分镜图，目标需要 %d 张", len(srcRecs), len(dstSB))
		}
		for i := range dstSB {
			if e := s.reuseShotImageSlotLocked(p, shot, i, from, srcRecs[i]); e != nil {
				return e
			}
		}
	} else {
		if e := s.reuseShotImageSlotLocked(p, shot, 0, from, srcRecs[0]); e != nil {
			return e
		}
	}
	if e = Write(filepath.Join(p.Ref.Root, "script.json"), p.Script); e != nil {
		return e
	}
	return p.Invalidate()
}

// Resolve never creates a task: it only attaches an ID copied from the provider console.
func (s *Store) Resolve(project, id, stage, taskID string, abandon bool) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	p, e := s.Load(project)
	if e != nil {
		return e
	}
	r := p.StageRecord(id, stage)
	if !contains([]string{"uncertain", "submitting"}, Str(r["status"])) {
		return errors.New("此产物没有待确认提交")
	}
	if abandon {
		r["status"] = "failed"
		r["message"] = "用户已核实供应商控制台并解除提交锁定"
	} else {
		if strings.TrimSpace(taskID) == "" {
			return errors.New("请填写供应商任务 ID")
		}
		r["task_id"] = strings.TrimSpace(taskID)
		r["status"] = "pending"
		if stage == "enroll" && r["provider"] == "minimax" {
			p.bindVoice(r, strings.TrimSpace(taskID))
		}
	}
	return p.Save()
}
func hasSecret(v any) bool {
	switch x := v.(type) {
	case M:
		for k, v := range x {
			clean := strings.ToLower(strings.ReplaceAll(k, "_", ""))
			if contains([]string{"apikey", "authorization", "secret", "accesstoken", "token"}, clean) && Str(v) != "" {
				return true
			}
			if hasSecret(v) {
				return true
			}
		}
	case []any:
		for _, v := range x {
			if hasSecret(v) {
				return true
			}
		}
	}
	return false
}

// Imported JSON is editable data, so malformed state must fail before any POST.
func validateProject(p *Project) error {
	if err := ValidateConfig(p.Config); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, shot := range p.Script {
		id := Str(shot["id"])
		if !validID.MatchString(id) || seen[id] {
			return errors.New("口播条目 ID 无效或重复")
		}
		if _, ok := shot["t"].(string); !ok {
			return errors.New("口播条目缺少台词字段")
		}
		if p.IsVoiceoverBroll() && len(p.ShotStoryboard(shot)) == 0 {
			return errInvalidStoryboard
		}
		seen[id] = true
	}
	if p.State == nil {
		return errors.New("任务状态损坏，未覆盖原文件")
	}
	for _, key := range []string{"shots", "voices"} {
		if _, ok := p.State[key].(M); !ok {
			return errors.New("任务状态结构损坏：" + key)
		}
	}
	for _, v := range Obj(p.State["shots"]) {
		shot, ok := v.(map[string]any)
		if !ok {
			return errors.New("产物记录结构损坏")
		}
		checkStages := append(append([]string{}, AllShotImageStages...), "audio", "video", "export")
		for _, stage := range checkStages {
			if v := shot[stage]; v != nil {
				if _, ok := v.(map[string]any); !ok {
					return errors.New("产物状态结构损坏：" + stage)
				}
			}
		}
	}
	return nil
}
