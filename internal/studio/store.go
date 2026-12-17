package studio

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
	"koubo.workbench/internal/fsutil"
	"koubo.workbench/internal/providers"
)

var validID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

const (
	MinStoryboardShots = providers.MinStoryboardShots
	MaxStoryboardShots = providers.MaxStoryboardShots
)

var (
	AllShotImageStages = []string{"image", "image_2", "image_3", "image_4"}
	AllShotCheckStages = []string{"image", "image_2", "image_3", "image_4", "audio", "video"}
)

func ImageStageKey(idx int) string {
	if idx <= 0 {
		return "image"
	}
	return fmt.Sprintf("image_%d", idx+1)
}

func ImageStageIndex(stage string) (int, bool) {
	switch stage {
	case "image":
		return 0, true
	case "image_2":
		return 1, true
	case "image_3":
		return 2, true
	case "image_4":
		return 3, true
	default:
		return 0, false
	}
}

func IsImageStage(stage string) bool {
	_, ok := ImageStageIndex(stage)
	return ok
}

func BaseProviderStage(stage string) string {
	if IsImageStage(stage) || stage == "storyboard_images" {
		return "image"
	}
	return stage
}

type M = map[string]any

func Obj(v any) M {
	if x, ok := v.(map[string]any); ok && x != nil {
		return x
	}
	return M{}
}
func Str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}
func Num(v any) float64 { f, _ := strconv.ParseFloat(Str(v), 64); return f }
func Bool(v any) bool   { b, _ := v.(bool); return b }
func Read(file string, dest any) error {
	b, e := os.ReadFile(file)
	if e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e = d.Decode(dest); e != nil {
		return e
	}
	var extra any
	if e = d.Decode(&extra); e != io.EOF {
		return errors.New("JSON 文件包含多余内容，未覆盖原文件")
	}
	return nil
}
func Write(file string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return fsutil.Write(file, append(b, '\n'), 0600)
}
func Hash(file string) string {
	f, e := os.Open(file)
	if e != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
func stable(v any) string {
	switch x := v.(type) {
	case M:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		a := []string{}
		for _, k := range keys {
			a = append(a, stable(k)+": "+stable(x[k]))
		}
		return "{" + strings.Join(a, ", ") + "}"
	case []any:
		a := []string{}
		for _, v := range x {
			a = append(a, stable(v))
		}
		return "[" + strings.Join(a, ", ") + "]"
	default:
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		_ = e.Encode(v)
		return strings.TrimSuffix(b.String(), "\n")
	}
}
func Digest(v any) string  { h := sha256.Sum256([]byte(stable(v))); return hex.EncodeToString(h[:]) }
func Clone(v any) M        { b, _ := json.Marshal(v); var m M; _ = json.Unmarshal(b, &m); return m }
func Exists(p string) bool { i, e := os.Stat(p); return e == nil && !i.IsDir() }

var KeyNames = []string{"DASHSCOPE_API_KEY", "MINIMAX_API_KEY", "VOLCENGINE_API_KEY"}
var KeyLabels = []string{"阿里百炼", "MiniMax", "字节火山引擎"}

type Vault interface {
	Get(string) (string, error)
	Set(string, string) error
	Delete(string) error
}
type SystemVault struct{}

func (SystemVault) Get(k string) (string, error) { return keyring.Get("com.koubo.workbench", k) }
func (SystemVault) Set(k, v string) error        { return keyring.Set("com.koubo.workbench", k, v) }
func (SystemVault) Delete(k string) error        { return keyring.Delete("com.koubo.workbench", k) }

type ProjectRef struct {
	ID   string `json:"id"`
	Root string `json:"root"`
	Name string `json:"name"`
}
type Job struct {
	ID, Project, Stage, Status, Message string
	IDs                                 []string
	Started                             time.Time
	Ended                               *time.Time
	Force                               bool
	Count                               int
	Resume                              bool
}
type Store struct {
	Dir      string
	Vault    Vault
	Refs     []ProjectRef
	Jobs     []Job
	mu       sync.Mutex
	keys     map[string]string
	busy     bool
	Notify   func()
	Warnings []string
	action   sync.Mutex
	modelMu  sync.Mutex
}
type Project struct {
	Ref    ProjectRef
	Work   string
	Config M
	Script []M
	State  M
}

func New(dir string, v Vault) (*Store, error) {
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	if e := os.Chmod(dir, 0700); e != nil {
		return nil, e
	}
	s := &Store{Dir: dir, Vault: v, keys: map[string]string{}, Notify: func() {}}
	if Exists(filepath.Join(dir, "registry.json")) {
		if e := Read(filepath.Join(dir, "registry.json"), &s.Refs); e != nil {
			return nil, fmt.Errorf("工程列表损坏，未覆盖原文件：%w", e)
		}
	}
	if Exists(filepath.Join(dir, "jobs.json")) {
		if e := Read(filepath.Join(dir, "jobs.json"), &s.Jobs); e != nil {
			return nil, e
		}
		for i := range s.Jobs {
			if s.Jobs[i].Status == "running" {
				s.Jobs[i].Status = "interrupted"
				s.Jobs[i].Message = "上次运行中断，请查询原任务，不要直接重新生成"
			}
		}
	}
	for _, k := range KeyNames {
		if val, e := v.Get(k); e == nil && val != "" {
			s.keys[k] = val
		} else if e != nil && !errors.Is(e, keyring.ErrNotFound) {
			s.Warnings = append(s.Warnings, "系统密钥库读取失败："+k+"，请在账号设置中重新保存")
		} else if k == "VOLCENGINE_API_KEY" {
			if legacy, le := v.Get("ARK_API_KEY"); le == nil && legacy != "" {
				s.keys[k] = legacy
			}
		}
	}
	return s, nil
}
func (s *Store) Key(k string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if v := s.keys[k]; v != "" {
		return v, nil
	}
	return "", fmt.Errorf("请先在「账号设置」配置 %s", k)
}
func (s *Store) HasKey(k string) bool { s.mu.Lock(); defer s.mu.Unlock(); return s.keys[k] != "" }
func (s *Store) SaveKey(k, v string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if !contains(KeyNames, k) {
		return errors.New("仅支持阿里百炼、MiniMax、字节火山引擎")
	}
	if s.Busy() {
		return errors.New("请等待当前任务结束后更换密钥")
	}
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if e := s.Vault.Set(k, v); e != nil {
		return fmt.Errorf("系统密钥库保存失败，未写入明文文件：%w", e)
	}
	s.mu.Lock()
	s.keys[k] = v
	s.mu.Unlock()
	return nil
}
func (s *Store) DeleteKey(k string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	if e := s.Vault.Delete(k); e != nil && !errors.Is(e, keyring.ErrNotFound) {
		return e
	}
	if k == "VOLCENGINE_API_KEY" {
		_ = s.Vault.Delete("ARK_API_KEY")
	}
	s.mu.Lock()
	delete(s.keys, k)
	s.mu.Unlock()
	return nil
}
func (s *Store) Redact(v any) string {
	text := Str(v)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.keys {
		if k != "" {
			text = strings.ReplaceAll(text, k, "[已隐藏]")
		}
	}
	if len(text) > 1600 {
		text = text[:1600]
	}
	return text
}
func (s *Store) Busy() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.busy }
func (s *Store) References() []ProjectRef {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ProjectRef{}, s.Refs...)
}
func (s *Store) JobList() []Job { s.mu.Lock(); defer s.mu.Unlock(); return append([]Job{}, s.Jobs...) }
func (s *Store) Import(root string) ([]ProjectRef, error) {
	s.action.Lock()
	defer s.action.Unlock()
	return s.importProject(root)
}
func (s *Store) importProject(root string) ([]ProjectRef, error) {
	if s.Busy() {
		return nil, errors.New("请等待任务结束")
	}
	roots := []string{root}
	children, _ := filepath.Glob(filepath.Join(root, "production", "*", "project.json"))
	for _, f := range children {
		roots = append(roots, filepath.Dir(f))
	}
	added := []ProjectRef{}
	for _, dir := range roots {
		dir, _ = filepath.Abs(dir)
		if !Exists(filepath.Join(dir, "project.json")) || !Exists(filepath.Join(dir, "script.json")) {
			continue
		}
		id := Digest(dir)[:16]
		known := false
		for _, r := range s.References() {
			if r.ID == id {
				known = true
				added = append(added, r)
			}
		}
		if known {
			continue
		}
		name := filepath.Base(dir)
		var cfg M
		if e := Read(filepath.Join(dir, "project.json"), &cfg); e != nil {
			return added, e
		}
		if Str(cfg["name"]) != "" {
			name = Str(cfg["name"])
		}
		var brief M
		if Read(filepath.Join(dir, "brief.json"), &brief) == nil && Str(brief["product"]) != "" {
			name = Str(brief["product"])
		}
		r := ProjectRef{id, dir, name}
		s.mu.Lock()
		s.Refs = append(s.Refs, r)
		s.mu.Unlock()
		added = append(added, r)
	}
	if len(added) == 0 {
		return nil, errors.New("目录里没有 project.json 和 script.json")
	}
	if err := Write(filepath.Join(s.Dir, "registry.json"), s.References()); err != nil {
		return added, err
	}
	s.clearDeletedTombstones(added)
	return added, nil
}
func DefaultConfig() M {
	return M{
		"name":            "新口播工程",
		"avatar":          "",
		"voice_reference": "",
		"product_image":   nil,
		"ratio":           "9:16",
		"resolution":      "768P",
		"text_provider":   "aliyun",
		"image_provider":  "aliyun",
		"voice_provider":  "aliyun",
		"video_provider":  "minimax",
		"texts": M{
			"aliyun":     M{"model": "qwen-plus", "base_url": "https://dashscope.aliyuncs.com/compatible-mode/v1"},
			"minimax":    M{"model": "MiniMax-M2.7", "base_url": "https://api.minimax.cn"},
			"volcengine": M{"model": "doubao-seed-1-6-250615", "base_url": "https://ark.cn-beijing.volces.com/api/v3"},
		},
		"images": M{
			"aliyun":     M{"model": "qwen-image-3.0-pro", "size": "720*1280", "base_url": "https://dashscope.aliyuncs.com/api/v1"},
			"minimax":    M{"model": "image-01", "aspect_ratio": "9:16", "base_url": "https://api.minimax.cn"},
			"volcengine": M{"model": "doubao-seedream-5-0-260128", "size": "1440x2560", "base_url": "https://ark.cn-beijing.volces.com/api/v3"},
		},
		"voices": M{
			"aliyun":     M{"model": "qwen-audio-3.1-tts-plus", "base_url": "https://dashscope.aliyuncs.com/api/v1", "voice_id": ""},
			"minimax":    M{"model": "speech-2.8-hd", "base_url": "https://api.minimax.cn", "voice_id": ""},
			"volcengine": M{"model": "seed-icl-2.0", "base_url": "https://openspeech.bytedance.com", "voice_id": "", "speaker_id": "", "custom_speaker_id": ""},
		},
		"videos": M{
			"minimax":    M{"model": "MiniMax-H3-Lite", "base_url": "https://api.minimax.cn"},
			"aliyun":     M{"model": "wan3.0-video", "base_url": "https://dashscope.aliyuncs.com/api/v1"},
			"volcengine": M{"model": "doubao-seedance-2-0-260128", "base_url": "https://ark.cn-beijing.volces.com/api/v3"},
		},
		"output": M{"template": "plain-916", "duration": 15, "subtitles": false, "disclosure": true},
		"rates":  M{},
	}
}
func (s *Store) Create(name string) (ProjectRef, error) {
	return s.CreateWithMode(name, providers.ModeTalkingHead)
}
func (s *Store) CreateWithMode(name, mode string) (ProjectRef, error) {
	s.action.Lock()
	defer s.action.Unlock()
	return s.createWithMode(name, mode)
}
func (s *Store) create(name string) (ProjectRef, error) {
	return s.createWithMode(name, providers.ModeTalkingHead)
}
func DefaultBrollStoryboard() []M {
	return []M{
		{
			"time":      "0-3s",
			"shot_type": "微距特写 / 缓慢推镜",
			"scene":     "晨光斜洒在浅色质感台面上，商品居中特写，背景浅景深虚化干净，无字幕花字",
			"visual":    "镜头缓慢推近商品外观细节与材质光泽，光线柔和流动",
			"sfx":       "轻脆摆放声与柔和室内环境音",
			"use_model": false,
		},
		{
			"time":       "3-8s",
			"shot_type":  "中景 / 柔和环绕",
			"transition": providers.DefaultTransition,
			"scene":      "浅景深居家生活桌面中景，商品自然融入日常陈设，无人物对着镜头讲话",
			"visual":     "镜头平滑小幅环绕展现立体质感；若需要佩戴或手部展示，人物神态自然且嘴唇闭合不开口",
			"sfx":        "细腻自然的生活环境氛围声",
			"use_model":  false,
		},
		{
			"time":       "8-12s",
			"shot_type":  "细节特写 / 缓慢平推",
			"transition": "移焦柔光过渡",
			"scene":      "暖调柔光下的商品结构与核心细节局部展示画面，干净实拍构图",
			"visual":     "缓慢横移突出做工细节、质地或使用瞬间质感",
			"sfx":        "真实轻微的操作接触物理声效",
			"use_model":  false,
		},
		{
			"time":       "12-15s",
			"shot_type":  "收尾中景 / 缓拉定格",
			"transition": "推拉无缝变焦",
			"scene":      "柔和氛围灯光下的高级商业定格桌面构图，商品清晰居中留白充足",
			"visual":     "镜头缓缓拉远定格商品整体，光影柔和收敛",
			"sfx":        "环境声柔缓收束与极轻氛围尾音",
			"use_model":  false,
		},
	}
}
func DefaultBrollShot(id, title string) M {
	if strings.TrimSpace(id) == "" {
		id = "s01"
	}
	if strings.TrimSpace(title) == "" {
		title = "第一条旁白带货"
	}
	sb := DefaultBrollStoryboard()
	shot := M{
		"id":           id,
		"title":        title,
		"t":            "请填写本条画外音旁白文案。",
		"scene":        Str(sb[0]["scene"]),
		"storyboard":   sb,
		"sound_design": "以细腻真实的商品物理环境声为主，搭配一点极轻舒缓的氛围纯音乐配乐，绝对无人声对白",
	}
	shot["motion"] = FormatStoryboard(sb)
	return shot
}
func (s *Store) createWithMode(name, mode string) (ProjectRef, error) {
	if s.Busy() {
		return ProjectRef{}, errors.New("请等待任务结束")
	}
	if strings.TrimSpace(name) == "" {
		return ProjectRef{}, errors.New("请填写项目名称")
	}
	mode = providers.NormalizeMode(mode)
	dir := filepath.Join(s.Dir, "projects", fmt.Sprint(time.Now().UnixNano()))
	cfg, e := s.Defaults()
	if e != nil {
		return ProjectRef{}, e
	}
	cfg["name"] = name
	var initialScript []M
	if mode == providers.ModeVoiceoverBroll {
		cfg["mode"] = mode
		cfg["voiceover_audio_mode"] = providers.VoiceoverAudioMix
		if Str(cfg["video_provider"]) == "aliyun" && providers.IsAliyunS2V("aliyun", Str(Obj(Obj(cfg["videos"])["aliyun"])["model"])) {
			Obj(Obj(cfg["videos"])["aliyun"])["model"] = "wan3.0-video"
		}
		initialScript = []M{DefaultBrollShot("s01", "第一条旁白带货")}
	} else {
		initialScript = []M{{"id": "s01", "title": "第一条口播", "t": "请填写本条口播文案。", "scene": "人物正面半身，固定机位，商品在身旁桌面上，人物始终为主。", "motion": "自然眨眼、轻微点头、小幅手势。"}}
	}
	if e := Write(filepath.Join(dir, "project.json"), cfg); e != nil {
		return ProjectRef{}, e
	}
	if e := Write(filepath.Join(dir, "script.json"), initialScript); e != nil {
		return ProjectRef{}, e
	}
	refs, e := s.importProject(dir)
	if e != nil {
		return ProjectRef{}, e
	}
	return refs[0], nil
}
func (s *Store) Load(id string) (*Project, error) {
	var ref ProjectRef
	for _, r := range s.References() {
		if r.ID == id {
			ref = r
		}
	}
	if ref.ID == "" {
		return nil, errors.New("工程不存在")
	}
	p := &Project{Ref: ref, Work: filepath.Join(ref.Root, "production"), State: M{"shots": M{}, "voices": M{}, "seedance_assets": M{}}}
	if Exists(filepath.Join(ref.Root, "manifest.json")) {
		p.Work = ref.Root
	}
	if e := Read(filepath.Join(ref.Root, "project.json"), &p.Config); e != nil {
		return nil, e
	}
	if e := Read(filepath.Join(ref.Root, "script.json"), &p.Script); e != nil {
		return nil, e
	}
	if Exists(filepath.Join(p.Work, "manifest.json")) {
		if e := Read(filepath.Join(p.Work, "manifest.json"), &p.State); e != nil {
			return nil, fmt.Errorf("任务状态损坏，未创建新任务：%w", e)
		}
	}
	if e := validateProject(p); e != nil {
		return nil, e
	}
	p.Config = NormalizeConfig(p.Config)
	for _, k := range []string{"shots", "voices", "seedance_assets"} {
		if p.State[k] == nil {
			p.State[k] = M{}
		}
	}
	return p, nil
}
func (p *Project) Save() error { return Write(filepath.Join(p.Work, "manifest.json"), p.State) }
func (p *Project) Local(v any) string {
	file := Str(v)
	if file == "" {
		return ""
	}
	if filepath.IsAbs(file) {
		return file
	}
	return filepath.Join(p.Ref.Root, file)
}
func (p *Project) Find(id string) (M, error) {
	for _, v := range p.Script {
		if Str(v["id"]) == id {
			return v, nil
		}
	}
	return nil, errors.New("口播条目不存在")
}
func (p *Project) Record(id, stage string) M { return Obj(Obj(Obj(p.State["shots"])[id])[stage]) }
func (p *Project) Put(id, stage string, r M) {
	shots := Obj(p.State["shots"])
	if shots[id] == nil {
		shots[id] = M{}
	}
	Obj(shots[id])[stage] = r
}
func (p *Project) TextConfig() M {
	return Obj(Obj(p.Config["texts"])[Str(p.Config["text_provider"])])
}
func (p *Project) ImageConfig() M {
	c := Clone(Obj(Obj(p.Config["images"])[Str(p.Config["image_provider"])]))
	if c == nil {
		c = M{}
	}
	if Str(c["aspect_ratio"]) == "" && Str(p.Config["ratio"]) != "" {
		c["aspect_ratio"] = p.Config["ratio"]
	}
	return c
}
func (p *Project) VoiceConfig() M {
	return Obj(Obj(p.Config["voices"])[Str(p.Config["voice_provider"])])
}
func (p *Project) VideoConfig() M {
	c := Clone(Obj(Obj(p.Config["videos"])[Str(p.Config["video_provider"])]))
	if c == nil {
		c = M{}
	}
	c["ratio"], c["resolution"] = p.Config["ratio"], p.Config["resolution"]
	if v := Obj(p.Config["output"])["duration"]; v != nil {
		c["duration"] = v
	} else {
		c["duration"] = 15
	}
	return c
}
func (p *Project) Mode() string {
	if p == nil {
		return providers.ModeTalkingHead
	}
	return providers.NormalizeMode(Str(p.Config["mode"]))
}
func (p *Project) IsVoiceoverBroll() bool { return p.Mode() == providers.ModeVoiceoverBroll }
func (p *Project) VoiceoverAudioMode() string {
	if p == nil {
		return providers.VoiceoverAudioMix
	}
	return providers.NormalizeVoiceoverAudioMode(Str(p.Config["voiceover_audio_mode"]))
}
func normalizeStoryboardSlice(raw any, fallbackScene string) []M {
	defaults := DefaultBrollStoryboard()
	var parsed []M
	switch xs := raw.(type) {
	case []M:
		for _, item := range xs {
			if len(item) > 0 {
				parsed = append(parsed, Clone(item))
			}
		}
	case []any:
		for _, rawItem := range xs {
			if item := Obj(rawItem); len(item) > 0 {
				parsed = append(parsed, Clone(item))
			}
		}
	}
	if len(parsed) == 0 {
		if sc := strings.TrimSpace(fallbackScene); sc != "" {
			defaults[0]["scene"] = sc
		}
		return defaults
	}
	if len(parsed) > MaxStoryboardShots {
		parsed = parsed[:MaxStoryboardShots]
	}
	for len(parsed) < MinStoryboardShots {
		parsed = append(parsed, Clone(defaults[len(parsed)]))
	}
	for i, slot := range parsed {
		def := defaults[i]
		if strings.TrimSpace(Str(slot["time"])) == "" {
			slot["time"] = def["time"]
		}
		if strings.TrimSpace(Str(slot["shot_type"])) == "" {
			slot["shot_type"] = def["shot_type"]
		}
		if i > 0 {
			slot["transition"] = providers.NormalizeTransition(Str(slot["transition"]))
		} else {
			delete(slot, "transition")
		}
		if strings.TrimSpace(Str(slot["scene"])) == "" {
			if v := strings.TrimSpace(Str(slot["visual"])); v != "" {
				slot["scene"] = v
			} else if i == 0 && strings.TrimSpace(fallbackScene) != "" {
				slot["scene"] = fallbackScene
			} else {
				slot["scene"] = def["scene"]
			}
		}
		if strings.TrimSpace(Str(slot["visual"])) == "" {
			slot["visual"] = def["visual"]
		}
		if strings.TrimSpace(Str(slot["sfx"])) == "" {
			slot["sfx"] = def["sfx"]
		}
		if _, ok := slot["use_model"]; !ok {
			slot["use_model"] = false
		}
	}
	return parsed
}
func (p *Project) ShotStoryboard(shot M) []M {
	if shot == nil {
		return DefaultBrollStoryboard()
	}
	return normalizeStoryboardSlice(shot["storyboard"], Str(shot["scene"]))
}
func (p *Project) SyncShotStoryboard(shot M) {
	if shot == nil || !p.IsVoiceoverBroll() {
		return
	}
	slots := p.ShotStoryboard(shot)
	shot["storyboard"] = slots
	if sc := strings.TrimSpace(Str(slots[0]["scene"])); sc != "" {
		shot["scene"] = sc
	}
	motion := FormatStoryboard(slots)
	shot["motion"] = motion
	if _, ok := shot["visual_action"]; ok {
		shot["visual_action"] = motion
	}
}
func (p *Project) MaxAudioSeconds() float64 {
	if !p.IsVoiceoverBroll() && providers.IsAliyunS2V(Str(p.Config["video_provider"]), Str(p.VideoConfig()["model"])) {
		return 20
	}
	return 15
}
func (p *Project) VoiceKey() string {
	return Digest(M{"provider": p.Config["voice_provider"], "config": p.VoiceConfig(), "reference": Hash(p.Local(p.Config["voice_reference"]))})
}
func (p *Project) ImagePrompt(shot M) string {
	return p.ImagePromptForSlot(shot, 0)
}
func (p *Project) ImagePromptForSlot(shot M, idx int) string {
	if p.IsVoiceoverBroll() {
		slots := p.ShotStoryboard(shot)
		var slot M
		if idx >= 0 && idx < len(slots) {
			slot = slots[idx]
		} else {
			slot = slots[0]
		}
		t := "图1是商品参考图，仅提取其中的真实商品本体，严格保持其外形、颜色、结构与比例，彻底忽略图1中的电商白底卡片边框、标题文字和促销标签；若原图瓶身或包装小字模糊则保持简洁留白，严禁编造乱码汉字。"
		if Bool(slot["use_model"]) && p.Local(p.Config["avatar"]) != "" {
			t += "图2是出镜模特参考图，保持同一人的面部特征与穿搭气质，自然佩戴或展示图1中的商品，人物神态放松自然、嘴唇保持自然闭合不开口，严禁对着镜头说话。"
		} else {
			t += "画面以商品商业实拍展示为主；如场景中出现手部局部或模特佩戴/使用展示，人物须神情自然且嘴唇保持闭合不开口，严禁人物对着镜头张嘴说话。"
		}
		return t + Str(slot["scene"]) + "整体 9:16 竖屏商业实拍质感，不添加任何字幕、价格、标签或宣传文字。"
	}
	t := "图1是人物定妆照，仅保持同一人的面部特征、发型配饰与服装，去除图1原本手持物品、包装盒和杂乱背景；正面半身固定机位，嘴部清晰无遮挡。"
	if p.Local(p.Config["product_image"]) != "" {
		t += "图2是商品参考图，仅提取其中的真实商品本体，严格保持其外形、颜色和比例，彻底忽略图2中的电商白底卡片边框、标题文字和促销标签；若原图瓶身或包装小字模糊则保持简洁留白，严禁编造乱码汉字。"
	}
	return t + Str(shot["scene"]) + "整体自然实拍质感，不添加任何字幕、价格、标签或宣传文字。"
}
func (p *Project) legacyImagePrompt(shot M) string {
	t := "图1是人物定妆照，保持同一人的面部特征和服装，正面半身，嘴部清晰无遮挡。"
	if p.Local(p.Config["product_image"]) != "" {
		t += "图2是产品参考图，保持其外观、颜色和比例。"
	}
	return t + Str(shot["scene"]) + "不添加字幕、价格或宣传文字。"
}
func (p *Project) imageFingerprint(shot M) string {
	return p.imageFingerprintSlot(shot, 0)
}
func (p *Project) imageFingerprintSlot(shot M, idx int) string {
	if !p.IsVoiceoverBroll() {
		if Str(shot["image_override"]) != "" {
			return Digest(M{"override": Hash(p.Local(shot["image_override"]))})
		}
		var prod any
		if file := p.Local(p.Config["product_image"]); file != "" {
			prod = Hash(file)
		}
		return Digest(M{
			"provider": p.Config["image_provider"],
			"photo":    Hash(p.Local(p.Config["avatar"])),
			"product":  prod,
			"config":   p.ImageConfig(),
			"scene":    Str(shot["scene"]),
		})
	}
	slots := p.ShotStoryboard(shot)
	if idx < 0 || idx >= len(slots) {
		return ""
	}
	slot := slots[idx]
	override := Str(slot["image_override"])
	if idx == 0 && override == "" {
		override = Str(shot["image_override"])
	}
	if override != "" {
		return Digest(M{"override": Hash(p.Local(override))})
	}
	var prod any
	if file := p.Local(p.Config["product_image"]); file != "" {
		prod = Hash(file)
	}
	var modelPhoto any
	if Bool(slot["use_model"]) {
		if file := p.Local(p.Config["avatar"]); file != "" {
			modelPhoto = Hash(file)
		}
	}
	return Digest(M{
		"mode":     p.Mode(),
		"slot":     idx,
		"provider": p.Config["image_provider"],
		"product":  prod,
		"model":    modelPhoto,
		"config":   p.ImageConfig(),
		"scene":    Str(slot["scene"]),
	})
}
func (p *Project) legacyImageFingerprints(shot M) []string {
	if p.IsVoiceoverBroll() || Str(shot["image_override"]) != "" {
		return nil
	}
	var prod any
	if file := p.Local(p.Config["product_image"]); file != "" {
		prod = Hash(file)
	}
	fps := make([]string, 0, 2)
	for _, prompt := range []string{p.legacyImagePrompt(shot), p.ImagePrompt(shot)} {
		fps = append(fps, Digest(M{
			"provider": p.Config["image_provider"],
			"photo":    Hash(p.Local(p.Config["avatar"])),
			"product":  prod,
			"config":   p.ImageConfig(),
			"prompt":   prompt,
		}))
	}
	return fps
}
func (p *Project) voiceoverVideoFingerprint(shot M) string {
	id := Str(shot["id"])
	slots := p.ShotStoryboard(shot)
	slotInfos := make([]M, 0, len(slots))
	for i := range slots {
		stKey := ImageStageKey(i)
		im := p.Record(id, stKey)
		slotInfos = append(slotInfos, M{
			"slot":     i,
			"sha256":   im["sha256"],
			"input_fp": p.imageFingerprintSlot(shot, i),
		})
	}
	au := p.Record(id, "audio")
	audioMode := p.VoiceoverAudioMode()
	var audioHash, audioInput any
	if audioMode == providers.VoiceoverAudioNative {
		audioHash = au["sha256"]
		audioInput = p.Fingerprint(shot, "audio")
	}
	return Digest(M{
		"mode":                 p.Mode(),
		"voiceover_audio_mode": audioMode,
		"provider":             p.Config["video_provider"],
		"config":               p.VideoConfig(),
		"images":               slotInfos,
		"audio":                audioHash,
		"audio_input":          audioInput,
		"seconds":              au["seconds"],
		"motion":               shot["motion"],
		"sound_design":         shot["sound_design"],
		"storyboard":           slots,
		"seedance_asset":       shot["seedance_asset"],
	})
}
func (p *Project) videoFingerprintWithImageFP(shot M, imgFP string) string {
	im, au := p.Record(Str(shot["id"]), "image"), p.Record(Str(shot["id"]), "audio")
	var asset any
	if p.Config["video_provider"] == "volcengine" {
		asset = Obj(p.State["seedance_assets"])[Str(shot["id"])]
	}
	return Digest(M{
		"provider":       p.Config["video_provider"],
		"config":         p.VideoConfig(),
		"image":          im["sha256"],
		"audio":          au["sha256"],
		"image_input":    imgFP,
		"audio_input":    p.Fingerprint(shot, "audio"),
		"seconds":        au["seconds"],
		"motion":         shot["motion"],
		"asset":          asset,
		"seedance_asset": shot["seedance_asset"],
	})
}
func (p *Project) exportFingerprintWithVideoFP(shot M, vidFP string) string {
	return Digest(M{
		"video":          vidFP,
		"video_hash":     p.Record(Str(shot["id"]), "video")["sha256"],
		"audio":          p.Record(Str(shot["id"]), "audio")["sha256"],
		"output":         p.Config["output"],
		"text":           shot["t"],
		"enrolled_voice": Obj(Obj(p.State["voices"])[p.VoiceKey()])["voice_id"],
	})
}
func (p *Project) Fingerprint(shot M, stage string) string {
	if stage == "export" {
		if p.IsVoiceoverBroll() {
			return p.exportFingerprintWithVideoFP(shot, p.voiceoverVideoFingerprint(shot))
		}
		return p.exportFingerprintWithVideoFP(shot, p.Fingerprint(shot, "video"))
	}
	if idx, ok := ImageStageIndex(stage); ok {
		return p.imageFingerprintSlot(shot, idx)
	}
	if stage == "audio" {
		return Digest(M{"voice": p.VoiceKey(), "text": shot["t"], "enrolled_voice": Obj(Obj(p.State["voices"])[p.VoiceKey()])["voice_id"]})
	}
	if p.IsVoiceoverBroll() {
		return p.voiceoverVideoFingerprint(shot)
	}
	return p.videoFingerprintWithImageFP(shot, p.imageFingerprint(shot))
}

// FingerprintMatches reports whether a saved stage fingerprint matches either the current
// prompt-decoupled fingerprint or a preserved legacy prompt fingerprint.
func (p *Project) FingerprintMatches(shot M, stage, saved string) bool {
	if saved == "" {
		return false
	}
	if saved == p.Fingerprint(shot, stage) {
		return true
	}
	if p.IsVoiceoverBroll() {
		return false
	}
	switch stage {
	case "image":
		for _, fp := range p.legacyImageFingerprints(shot) {
			if saved == fp {
				return true
			}
		}
	case "video":
		for _, imgFP := range p.legacyImageFingerprints(shot) {
			if saved == p.videoFingerprintWithImageFP(shot, imgFP) {
				return true
			}
		}
	case "export":
		for _, imgFP := range p.legacyImageFingerprints(shot) {
			if saved == p.exportFingerprintWithVideoFP(shot, p.videoFingerprintWithImageFP(shot, imgFP)) {
				return true
			}
		}
	}
	return false
}
func (p *Project) Require(shot M, stage string, approved bool) (M, error) {
	r := p.Record(Str(shot["id"]), stage)
	if r["status"] != "ready" || !p.FingerprintMatches(shot, stage, Str(r["fingerprint"])) {
		return nil, fmt.Errorf("%s 尚未就绪或输入已变化", stage)
	}
	if Hash(Str(r["path"])) != Str(r["sha256"]) || !Exists(Str(r["path"])) {
		return nil, errors.New("产物文件丢失或已变化，请恢复后重新审核")
	}
	if approved && !Bool(Obj(r["review"])["accepted"]) {
		return nil, fmt.Errorf("请先审核 %s", stage)
	}
	return r, nil
}
func (s *Store) SaveScene(id string, shot M) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("任务执行期间不能修改")
	}
	p, e := s.Load(id)
	if e != nil {
		return e
	}
	sid := Str(shot["id"])
	if !validID.MatchString(sid) {
		return errors.New("条目ID只允许字母、数字、短横线、下划线")
	}
	if strings.TrimSpace(Str(shot["t"])) == "" {
		return errors.New("文案不能为空")
	}
	if _, ok := shot["spoken_text"]; ok {
		shot["spoken_text"] = shot["t"]
	}
	if _, ok := shot["visual_action"]; ok {
		shot["visual_action"] = shot["motion"]
	}
	if p.IsVoiceoverBroll() {
		p.SyncShotStoryboard(shot)
	}
	for _, st := range AllShotCheckStages {
		status := Str(p.Record(sid, st)["status"])
		if status == "pending" || status == "submitting" || status == "uncertain" || status == "download_failed" {
			return errors.New("此条仍有未解决的云端任务，请先查询或恢复")
		}
	}
	found := false
	for i, v := range p.Script {
		if Str(v["id"]) == sid {
			p.Script[i] = shot
			found = true
		}
	}
	if !found {
		p.Script = append(p.Script, shot)
	}
	if e := Write(filepath.Join(p.Ref.Root, "script.json"), p.Script); e != nil {
		return e
	}
	return p.Invalidate()
}

// DeleteScene removes one shot entry from script.json and state indices while preserving generated files on disk.
func (s *Store) DeleteScene(projectID, shotID string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("任务执行期间不能修改")
	}
	p, e := s.Load(projectID)
	if e != nil {
		return e
	}
	idx := -1
	for i, v := range p.Script {
		if Str(v["id"]) == shotID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return errors.New("未找到口播条目")
	}
	for _, st := range AllShotCheckStages {
		status := Str(p.Record(shotID, st)["status"])
		if status == "pending" || status == "submitting" || status == "uncertain" || status == "download_failed" {
			return errors.New("此条仍有未解决的云端任务，请先查询或恢复后再删除")
		}
	}
	p.Script = append(p.Script[:idx], p.Script[idx+1:]...)
	delete(Obj(p.State["shots"]), shotID)
	delete(Obj(p.State["seedance_assets"]), shotID)
	if e := Write(filepath.Join(p.Ref.Root, "script.json"), p.Script); e != nil {
		return e
	}
	return p.Save()
}

func isManagedProjectDir(storeDir, projectRoot string) bool {
	if strings.TrimSpace(storeDir) == "" || strings.TrimSpace(projectRoot) == "" {
		return false
	}
	baseAbs, err := filepath.Abs(filepath.Join(storeDir, "projects"))
	if err != nil {
		return false
	}
	rootAbs, err := filepath.Abs(projectRoot)
	if err != nil {
		return false
	}
	cleanRoot := filepath.Clean(rootAbs)
	rel, err := filepath.Rel(filepath.Clean(baseAbs), cleanRoot)
	if err != nil || rel == "" || rel == "." || strings.HasPrefix(rel, "..") || strings.ContainsAny(rel, `/\`) {
		return false
	}
	if info, err := os.Lstat(cleanRoot); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	return true
}

// IsManagedProject reports whether a registered project lives inside this store's managed projects directory.
func (s *Store) IsManagedProject(id string) bool {
	for _, r := range s.References() {
		if r.ID == id {
			return isManagedProjectDir(s.Dir, r.Root)
		}
	}
	return false
}

func (s *Store) tombstonesPath() string {
	return filepath.Join(s.Dir, "deleted-projects.json")
}

func (s *Store) loadDeletedTombstones() []ProjectRef {
	p := s.tombstonesPath()
	if !Exists(p) {
		return nil
	}
	var refs []ProjectRef
	if err := Read(p, &refs); err != nil {
		return nil
	}
	return refs
}

func (s *Store) recordDeletedTombstone(ref ProjectRef) error {
	cleanRoot := filepath.Clean(ref.Root)
	list := s.loadDeletedTombstones()
	for _, item := range list {
		if item.ID == ref.ID && filepath.Clean(item.Root) == cleanRoot {
			return nil
		}
	}
	list = append(list, ProjectRef{ID: ref.ID, Root: cleanRoot, Name: ref.Name})
	return Write(s.tombstonesPath(), list)
}

func (s *Store) clearDeletedTombstones(restored []ProjectRef) {
	p := s.tombstonesPath()
	if len(restored) == 0 || !Exists(p) {
		return
	}
	list := s.loadDeletedTombstones()
	if len(list) == 0 {
		return
	}
	byID := map[string]bool{}
	byRoot := map[string]bool{}
	for _, r := range restored {
		if r.ID != "" {
			byID[r.ID] = true
		}
		if strings.TrimSpace(r.Root) != "" {
			byRoot[filepath.Clean(r.Root)] = true
		}
	}
	kept := make([]ProjectRef, 0, len(list))
	for _, item := range list {
		if byID[item.ID] || byRoot[filepath.Clean(item.Root)] {
			continue
		}
		kept = append(kept, item)
	}
	if len(kept) != len(list) {
		_ = Write(p, kept)
	}
}

// DeleteProject unregisters a project from registry.json, records a deletion tombstone
// to prevent legacy merge resurrection, and deletes managed disk files only when deleteFiles is true.
func (s *Store) DeleteProject(id string, deleteFiles bool) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("任务执行期间不能删除项目")
	}
	var target ProjectRef
	idx := -1
	s.mu.Lock()
	for i, r := range s.Refs {
		if r.ID == id {
			target = r
			idx = i
			break
		}
	}
	s.mu.Unlock()
	if idx < 0 {
		return errors.New("工程不存在")
	}
	if Exists(filepath.Join(target.Root, "project.json")) && Exists(filepath.Join(target.Root, "script.json")) {
		p, err := s.Load(id)
		if err != nil {
			return err
		}
		if p.Unresolved() {
			return errors.New("该项目仍有未解决的云端任务，请先恢复或处理后再删除")
		}
	}

	s.mu.Lock()
	prev := append([]ProjectRef{}, s.Refs...)
	next := make([]ProjectRef, 0, len(s.Refs)-1)
	next = append(next, s.Refs[:idx]...)
	next = append(next, s.Refs[idx+1:]...)
	s.Refs = next
	s.mu.Unlock()

	if err := Write(filepath.Join(s.Dir, "registry.json"), next); err != nil {
		s.mu.Lock()
		s.Refs = prev
		s.mu.Unlock()
		return err
	}
	if err := s.recordDeletedTombstone(target); err != nil {
		return err
	}
	if deleteFiles && isManagedProjectDir(s.Dir, target.Root) {
		if err := os.RemoveAll(target.Root); err != nil {
			return fmt.Errorf("已从列表移除，但清理项目目录失败：%w", err)
		}
	}
	return nil
}
func (s *Store) SaveConfig(id string, c M) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("任务执行期间不能修改配置")
	}
	p, e := s.Load(id)
	if e != nil {
		return e
	}
	if p.Unresolved() && Digest(c) != Digest(p.Config) {
		return errors.New("请先处理工程中未解决的云端任务，再更换配置")
	}
	if p.IsVoiceoverBroll() {
		c["mode"] = providers.ModeVoiceoverBroll
		c["voiceover_audio_mode"] = providers.NormalizeVoiceoverAudioMode(Str(c["voiceover_audio_mode"]))
	} else {
		delete(c, "mode")
		delete(c, "voiceover_audio_mode")
	}
	for _, k := range []string{"text_provider", "image_provider", "voice_provider", "video_provider"} {
		if !contains(providers.SupportedVendors, Str(c[k])) {
			return errors.New("仅支持阿里百炼、MiniMax、字节火山引擎")
		}
	}
	if !contains([]string{"480P", "720P", "768P", "1080P", "2K"}, Str(c["resolution"])) {
		return errors.New("分辨率无效")
	}
	if c["output"] == nil {
		c["output"] = M{}
	}
	Obj(c["output"])["duration"] = 15
	if e := ValidateConfig(c); e != nil {
		return e
	}
	if e := Write(filepath.Join(p.Ref.Root, "project.json"), c); e != nil {
		return e
	}
	p.Config = c
	return p.Invalidate()
}
func contains(a []string, v string) bool {
	for _, x := range a {
		if x == v {
			return true
		}
	}
	return false
}
func (s *Store) ImportAsset(id, kind, file string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	if !contains([]string{"avatar", "voice_reference", "product_image"}, kind) {
		return errors.New("未知素材类型")
	}
	p, e := s.Load(id)
	if e != nil {
		return e
	}
	if p.Unresolved() {
		return errors.New("请先恢复未解决的云端任务")
	}
	ext := strings.ToLower(filepath.Ext(file))
	if kind == "voice_reference" && !contains([]string{".wav", ".mp3", ".m4a"}, ext) {
		return errors.New("请选择WAV、MP3或M4A录音")
	}
	if kind != "voice_reference" && !contains([]string{".jpg", ".jpeg", ".png", ".webp"}, ext) {
		return errors.New("请选择照片或产品图片")
	}
	h := Hash(file)
	if h == "" {
		return errors.New("无法读取素材")
	}
	target := filepath.Join(p.Ref.Root, "inputs", kind+"-"+h[:16]+ext)
	if e = Copy(file, target); e != nil {
		return e
	}
	p.Config[kind], _ = filepath.Rel(p.Ref.Root, target)
	if kind == "voice_reference" {
		for k, v := range Obj(p.State["voices"]) {
			if Str(Obj(v)["source"]) == "builtin" {
				delete(Obj(p.State["voices"]), k)
			}
		}
	}
	if e := Write(filepath.Join(p.Ref.Root, "project.json"), p.Config); e != nil {
		return e
	}
	return p.Invalidate()
}
func Copy(src, dst string) error {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return nil
	}
	if e := os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
		return e
	}
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.CreateTemp(filepath.Dir(dst), ".copy-*")
	if e != nil {
		return e
	}
	defer os.Remove(out.Name())
	if e = out.Chmod(0600); e != nil {
		out.Close()
		return e
	}
	_, e = io.Copy(out, in)
	if e == nil {
		e = out.Sync()
	}
	closeErr := out.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return fsutil.Replace(out.Name(), dst)
}

func uniqueShotID(script []M, base int64) string {
	used := make(map[string]bool, len(script))
	for _, s := range script {
		used[Str(s["id"])] = true
	}
	for step := int64(0); ; step++ {
		cand := fmt.Sprintf("s%d", base+step)
		if !used[cand] {
			return cand
		}
	}
}

func findCandidateIndex(list []M, id string) int {
	for i, c := range list {
		if Str(c["id"]) == id {
			return i
		}
	}
	return -1
}

// ApplyCandidateToShot replaces the active shot's script fields with a chosen AI candidate
// while preserving any approved or manually selected scene image.
func (s *Store) ApplyCandidateToShot(projectID, shotID, candidateID string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("任务执行期间不能修改")
	}
	p, e := s.Load(projectID)
	if e != nil {
		return e
	}
	shot, e := p.Find(shotID)
	if e != nil {
		return e
	}
	for _, st := range AllShotCheckStages {
		status := Str(p.Record(shotID, st)["status"])
		if status == "pending" || status == "submitting" || status == "uncertain" || status == "download_failed" {
			return errors.New("此条仍有未解决的云端任务，请先查询或恢复")
		}
	}
	cands := p.Candidates()
	idx := findCandidateIndex(cands, candidateID)
	if idx < 0 {
		return errors.New("未找到所选候选文案")
	}
	cand := cands[idx]

	for _, k := range []string{"title", "t", "spoken_text", "hook_type", "angle", "hook", "body", "cta", "observed_facts", "motion", "visual_action", "estimated_seconds", "sound_design"} {
		if v, ok := cand[k]; ok && v != nil && Str(v) != "" {
			shot[k] = v
		} else {
			delete(shot, k)
		}
	}
	if p.IsVoiceoverBroll() {
		oldOverrides := map[string]string{}
		for i, oldSlot := range p.ShotStoryboard(shot) {
			if ov := Str(oldSlot["image_override"]); ov != "" {
				oldOverrides[fmt.Sprint(i)] = ov
			}
		}
		sb := normalizeStoryboardSlice(cand["storyboard"], Str(cand["scene"]))
		for i, newSlot := range sb {
			if _, ok := p.Require(shot, ImageStageKey(i), true); ok == nil {
				if ov := oldOverrides[fmt.Sprint(i)]; ov != "" {
					newSlot["image_override"] = ov
				}
			}
		}
		shot["storyboard"] = sb
		p.SyncShotStoryboard(shot)
	} else {
		_, imgErr := p.Require(shot, "image", true)
		keepScene := imgErr == nil || Str(shot["image_override"]) != ""
		if !keepScene && strings.TrimSpace(Str(cand["scene"])) != "" {
			shot["scene"] = cand["scene"]
		}
	}

	if e := Write(filepath.Join(p.Ref.Root, "script.json"), p.Script); e != nil {
		return e
	}
	remaining := append(append([]M{}, cands[:idx]...), cands[idx+1:]...)
	if e := Write(p.candidatesPath(), remaining); e != nil {
		return e
	}
	return p.Invalidate()
}

// AddCandidateToScript promotes one AI candidate into a new shot in script.json.
func (s *Store) AddCandidateToScript(projectID, candidateID string) (string, error) {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return "", errors.New("任务执行期间不能修改")
	}
	p, e := s.Load(projectID)
	if e != nil {
		return "", e
	}
	cands := p.Candidates()
	idx := findCandidateIndex(cands, candidateID)
	if idx < 0 {
		return "", errors.New("未找到所选候选文案")
	}
	shot := Clone(cands[idx])
	shotID := uniqueShotID(p.Script, time.Now().UnixNano())
	shot["id"] = shotID
	if len(p.Script) == 1 && (Str(p.Script[0]["t"]) == "请填写本条口播文案。" || Str(p.Script[0]["t"]) == "请填写本条画外音旁白文案。") {
		p.Script = []M{shot}
	} else {
		p.Script = append(p.Script, shot)
	}
	if e := Write(filepath.Join(p.Ref.Root, "script.json"), p.Script); e != nil {
		return "", e
	}
	remaining := append(append([]M{}, cands[:idx]...), cands[idx+1:]...)
	if e := Write(p.candidatesPath(), remaining); e != nil {
		return shotID, e
	}
	return shotID, nil
}

// ClearCandidates discards all pending AI candidates without changing script.json.
func (s *Store) ClearCandidates(projectID string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("任务执行期间不能修改")
	}
	p, e := s.Load(projectID)
	if e != nil {
		return e
	}
	return Write(p.candidatesPath(), []M{})
}
