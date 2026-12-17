package studio

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"koubo.workbench/internal/providers"
)

func NormalizeConfig(c M) M {
	out := DefaultConfig()
	if c == nil {
		return out
	}
	src := Clone(c)
	for _, key := range []string{"name", "avatar", "voice_reference", "product_image", "brief", "style_reference", "hook_type", "ratio", "resolution"} {
		if v, ok := src[key]; ok {
			out[key] = v
		}
	}
	if Str(src["mode"]) != "" {
		out["mode"] = providers.NormalizeMode(Str(src["mode"]))
	}
	if Str(src["voiceover_audio_mode"]) != "" {
		out["voiceover_audio_mode"] = providers.NormalizeVoiceoverAudioMode(Str(src["voiceover_audio_mode"]))
	}
	if out["ratio"] == "" || out["ratio"] == nil {
		out["ratio"] = "9:16"
	}
	if out["resolution"] == "" || out["resolution"] == nil {
		out["resolution"] = "768P"
	}
	if len(Obj(src["output"])) > 0 {
		dstOut := Obj(out["output"])
		for k, v := range Obj(src["output"]) {
			dstOut[k] = v
		}
		dstOut["duration"] = 15
	}
	if len(Obj(src["rates"])) > 0 {
		out["rates"] = Clone(Obj(src["rates"]))
	}

	// Text provider & endpoints (supports migrating legacy "text" object)
	tp := providers.NormalizeVendor(Str(src["text_provider"]))
	if tp == "" && src["text"] != nil {
		tp = providers.NormalizeVendor(Str(Obj(src["text"])["provider"]))
	}
	if tp == "" {
		tp = "aliyun"
	}
	out["text_provider"] = tp
	if legacyText := Obj(src["text"]); len(legacyText) > 0 {
		if nv := providers.NormalizeVendor(Str(legacyText["provider"])); nv != "" {
			dst := Obj(Obj(out["texts"])[nv])
			for _, f := range []string{"model", "base_url"} {
				if Str(legacyText[f]) != "" {
					dst[f] = legacyText[f]
				}
			}
		}
	}
	mergeVendorGroup(Obj(out["texts"]), Obj(src["texts"]))

	// Image provider & endpoints (supports migrating legacy "image" object)
	ip := providers.NormalizeVendor(Str(src["image_provider"]))
	if ip == "" {
		ip = "aliyun"
	}
	out["image_provider"] = ip
	if legacyImg := Obj(src["image"]); len(legacyImg) > 0 {
		dst := Obj(Obj(out["images"])["aliyun"])
		for _, f := range []string{"model", "base_url", "size"} {
			if Str(legacyImg[f]) != "" {
				dst[f] = legacyImg[f]
			}
		}
	}
	mergeVendorGroup(Obj(out["images"]), Obj(src["images"]))

	// Voice provider & endpoints (drops mimo, maps doubao -> volcengine)
	vp := providers.NormalizeVendor(Str(src["voice_provider"]))
	if vp == "" {
		vp = "aliyun"
	}
	out["voice_provider"] = vp
	mergeVendorGroup(Obj(out["voices"]), Obj(src["voices"]))

	// Video provider & endpoints (maps wan -> aliyun, seedance -> volcengine)
	vdp := providers.NormalizeVendor(Str(src["video_provider"]))
	if vdp == "" {
		vdp = "minimax"
	}
	out["video_provider"] = vdp
	mergeVendorGroup(Obj(out["videos"]), Obj(src["videos"]))

	// Ensure migrated resolution is valid for selected video model
	vModel := Str(Obj(Obj(out["videos"])[vdp])["model"])
	cap := providers.Describe(vdp, "video", vModel)
	if len(cap.Resolutions) > 0 && !contains(cap.Resolutions, Str(out["resolution"])) {
		if vdp == "minimax" {
			out["resolution"] = "768P"
		} else {
			out["resolution"] = "720P"
		}
	}
	return out
}

func mergeVendorGroup(dst, src M) {
	for k, raw := range src {
		nv := providers.NormalizeVendor(k)
		if nv == "" {
			continue
		}
		target := Obj(dst[nv])
		for fk, fv := range Obj(raw) {
			if fv != nil {
				target[fk] = fv
			}
		}
		dst[nv] = target
	}
}

func ValidateConfig(c M) error {
	if hasSecret(c) {
		return errors.New("密钥必须保存在系统密钥库，不能写入工程配置")
	}
	for _, v := range Obj(c["rates"]) {
		if Str(v) != "" {
			n, e := strconv.ParseFloat(Str(v), 64)
			if e != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
				return errors.New("单条价格须为非负数字或留空")
			}
		}
	}
	for _, k := range []string{"text_provider", "image_provider", "voice_provider", "video_provider"} {
		if !contains(providers.SupportedVendors, Str(c[k])) {
			return errors.New("仅支持阿里百炼、MiniMax、字节火山引擎")
		}
	}
	for _, group := range []struct{ key, active string }{
		{"texts", Str(c["text_provider"])},
		{"images", Str(c["image_provider"])},
		{"voices", Str(c["voice_provider"])},
		{"videos", Str(c["video_provider"])},
	} {
		m := Obj(c[group.key])
		if len(m) == 0 {
			return errors.New("缺少供应商配置：" + group.key)
		}
		for k, v := range m {
			if !contains(providers.SupportedVendors, k) {
				return errors.New("不支持的供应商：" + k)
			}
			if err := validateEndpoint(Obj(v)); err != nil {
				return err
			}
		}
		if _, ok := m[group.active]; !ok {
			return errors.New("缺少当前所选供应商配置")
		}
	}
	if !contains([]string{"9:16", "16:9", "1:1", "3:4", "4:3"}, Str(c["ratio"])) {
		return errors.New("画幅比例无效")
	}
	return nil
}
func validateEndpoint(c M) error {
	if Str(c["model"]) == "" {
		return errors.New("模型名称不能为空")
	}
	u, err := url.Parse(Str(c["base_url"]))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
		return errors.New("接口地址须为 HTTPS，或本机 HTTP 地址；不要在地址中放密钥")
	}
	return nil
}
func (s *Store) Defaults() (M, error) {
	c := DefaultConfig()
	f := filepath.Join(s.Dir, "defaults.json")
	if Exists(f) {
		var raw M
		if err := Read(f, &raw); err != nil {
			return nil, err
		}
		c = NormalizeConfig(raw)
	}
	return c, nil
}
func (s *Store) SaveDefaults(c M) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	if err := ValidateConfig(c); err != nil {
		return err
	}
	c = Clone(c)
	for _, k := range []string{"name", "mode", "voiceover_audio_mode", "avatar", "voice_reference", "product_image", "brief", "style_reference", "hook_type"} {
		delete(c, k)
	}
	base := DefaultConfig()
	for k, v := range c {
		base[k] = v
	}
	return Write(filepath.Join(s.Dir, "defaults.json"), base)
}
func (p *Project) Invalidate() error {
	stages := append(append([]string{}, AllShotImageStages...), "audio", "video", "export")
	for _, shot := range p.Script {
		for _, stage := range stages {
			r := p.Record(Str(shot["id"]), stage)
			if r["status"] == "ready" && !p.FingerprintMatches(shot, stage, Str(r["fingerprint"])) {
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
func (s *Store) ImportScene(project, id, file string) error {
	return s.ImportSceneSlot(project, id, 0, file)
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
	if slotIdx == 0 {
		shot["image_override"] = rel
	}
	if p.IsVoiceoverBroll() {
		sb := p.ShotStoryboard(shot)
		if slotIdx >= len(sb) {
			return errors.New("分镜序号不存在")
		}
		sb[slotIdx]["image_override"] = rel
		shot["storyboard"] = sb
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
	if slotIdx == 0 {
		shot["image_override"] = rel
	}
	if p.IsVoiceoverBroll() {
		sb := p.ShotStoryboard(shot)
		if slotIdx < len(sb) {
			sb[slotIdx]["image_override"] = rel
			shot["storyboard"] = sb
		}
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
	if !p.IsVoiceoverBroll() {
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
	if p.IsVoiceoverBroll() {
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
			r["status"] = "ready"
			r["voice_id"] = strings.TrimSpace(taskID)
			Obj(p.State["voices"])[p.VoiceKey()] = M{"voice_id": strings.TrimSpace(taskID)}
		}
	}
	return p.Save()
}
func (p *Project) Estimate(stage string, ids []string) string {
	rate, ok := Obj(p.Config["rates"])[stage]
	if !ok || Str(rate) == "" {
		return fmt.Sprintf("%d 条 · 费用未知（未配置单条价格）", len(ids))
	}
	return fmt.Sprintf("%d 条 · 预计 ¥%.2f（按配置单价，实际以供应商为准）", len(ids), Num(rate)*float64(len(ids)))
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
	if p.Config == nil || hasSecret(p.Config) {
		return errors.New("工程配置为空或包含明文密钥，请移除配置中的密钥后导入")
	}
	seen := map[string]bool{}
	for _, shot := range p.Script {
		id := Str(shot["id"])
		if !validID.MatchString(id) || seen[id] {
			return errors.New("口播条目 ID 无效或重复")
		}
		seen[id] = true
	}
	if p.State == nil {
		return errors.New("任务状态损坏，未覆盖原文件")
	}
	for _, key := range []string{"shots", "voices", "seedance_assets"} {
		if v := p.State[key]; v != nil {
			if _, ok := v.(map[string]any); !ok {
				return errors.New("任务状态结构损坏：" + key)
			}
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
