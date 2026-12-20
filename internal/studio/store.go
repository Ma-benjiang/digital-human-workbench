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

// ModelStage maps generation and recovery steps to their account setting.
func ModelStage(stage string) string {
	if stage == "audio" || stage == "enroll" {
		return "voice"
	}
	return BaseProviderStage(stage)
}

type M = map[string]any

func Obj(v any) M {
	if x, ok := v.(map[string]any); ok && x != nil {
		return x
	}
	return M{}
}

// IsPlaceholderScript reports the untouched starter line, which is an instruction, not a script.
func IsPlaceholderScript(s string) bool {
	switch strings.TrimSpace(s) {
	case "", "请填写本条口播文案。", "请填写本条画外音旁白文案。":
		return true
	default:
		return false
	}
}

// StageTitle is the name shown when a stage blocks the next action.
func StageTitle(stage string) string {
	switch stage {
	case "text":
		return "文案"
	case "enroll":
		return "音色"
	case "image":
		return "场景图"
	case "image_2":
		return "第 2 张分镜图"
	case "image_3":
		return "第 3 张分镜图"
	case "image_4":
		return "第 4 张分镜图"
	case "storyboard_images":
		return "分镜图"
	case "voice":
		return "配音"
	case "audio":
		return "参考音频"
	case "video":
		return "视频"
	case "previous_video":
		return "上一版视频"
	case "export":
		return "成片"
	default:
		return "这一步"
	}
}

func KeyLabel(k string) string {
	for i, name := range KeyNames {
		if name == k {
			return KeyLabels[i]
		}
	}
	return k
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
func Digest(v any) string {
	// encoding/json sorts string keys, including maps inside typed slices.
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func Clone(v any) M        { b, _ := json.Marshal(v); var m M; _ = json.Unmarshal(b, &m); return m }
func Exists(p string) bool { i, e := os.Stat(p); return e == nil && !i.IsDir() }

var KeyNames = []string{"DASHSCOPE_API_KEY", "MINIMAX_API_KEY"}
var KeyLabels = []string{"千问", "MiniMax"}

var errUnsupportedVendor = errors.New("仅支持千问、MiniMax")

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
		}
	}
	return s, nil
}
func (s *Store) Key(k string) (string, error) {
	if !contains(KeyNames, k) {
		return "", errUnsupportedVendor
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if v := s.keys[k]; v != "" {
		return v, nil
	}
	return "", fmt.Errorf("请先在「账号设置」保存%s的 API Key", KeyLabel(k))
}
func (s *Store) HasKey(k string) bool { s.mu.Lock(); defer s.mu.Unlock(); return s.keys[k] != "" }
func (s *Store) SaveKey(k, v string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if !contains(KeyNames, k) {
		return errUnsupportedVendor
	}
	if s.Busy() {
		return errors.New("请等待当前任务结束后更换密钥")
	}
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if k == providers.KeyName("aliyun") && strings.HasPrefix(v, "sk-sp-") {
		return errors.New("这是 Token Plan 专用密钥，请使用千问按量付费 API Key")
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
	if !contains(KeyNames, k) {
		return errUnsupportedVendor
	}
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	if e := s.Vault.Delete(k); e != nil && !errors.Is(e, keyring.ErrNotFound) {
		return e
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
func (s *Store) Import(root string) (ProjectRef, error) {
	s.action.Lock()
	defer s.action.Unlock()
	return s.importProject(root)
}
func (s *Store) importProject(root string) (ProjectRef, error) {
	if s.Busy() {
		return ProjectRef{}, errors.New("请等待任务结束")
	}
	dir, err := filepath.Abs(root)
	if err != nil {
		return ProjectRef{}, err
	}
	if !Exists(filepath.Join(dir, "project.json")) || !Exists(filepath.Join(dir, "script.json")) {
		return ProjectRef{}, errors.New("目录里没有 project.json 和 script.json")
	}
	ref := ProjectRef{ID: Digest(dir)[:16], Root: dir}
	p, err := s.loadProject(ref)
	if err != nil {
		return ProjectRef{}, err
	}
	refs := s.References()
	for _, r := range refs {
		if r.ID == ref.ID {
			return r, nil
		}
	}
	ref.Name = Str(p.Config["name"])
	refs = append(refs, ref)
	if err := Write(filepath.Join(s.Dir, "registry.json"), refs); err != nil {
		return ProjectRef{}, err
	}
	s.mu.Lock()
	s.Refs = refs
	s.mu.Unlock()
	return ref, nil
}

const portraitRatio = "9:16"

func DefaultConfig() M {
	c := M{
		"name": "新口播工程", "mode": providers.ModeTalkingHead,
		"avatar": "", "voice_reference": "", "product_image": nil,
		"ratio": portraitRatio, "resolution": "768P",
	}
	for _, stage := range modelStages {
		base := providers.QwenAPI
		if stage == "text" {
			base = providers.QwenChatAPI
		}
		c[stage+"_provider"] = ""
		c[stage+"s"] = M{
			"aliyun":  M{"model": "", "base_url": base},
			"minimax": M{"model": "", "base_url": providers.MiniMaxAPI},
		}
	}
	return c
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
			"transition": providers.DefaultTransition,
			"scene":      "暖调柔光下的商品结构与核心细节局部展示画面，干净实拍构图",
			"visual":     "缓慢横移突出做工细节、质地或使用瞬间质感",
			"sfx":        "真实轻微的操作接触物理声效",
			"use_model":  false,
		},
		{
			"time":       "12-15s",
			"shot_type":  "收尾中景 / 缓拉定格",
			"transition": providers.DefaultTransition,
			"scene":      "柔和氛围灯光下的高级商业定格桌面构图，商品清晰居中留白充足",
			"visual":     "镜头缓缓拉远定格商品整体，光影柔和收敛",
			"sfx":        "环境声柔缓收束与极轻氛围尾音",
			"use_model":  false,
		},
	}
}
func DraftScript(broll bool) string {
	if broll {
		return "请填写本条画外音旁白文案。"
	}
	return "请填写本条口播文案。"
}

func DefaultTalkingHeadShot(id, title string) M {
	return M{"id": id, "title": title, "t": DraftScript(false),
		"scene": "人物正面半身，固定机位，商品在身旁桌面上，人物始终为主。", "motion": ""}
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
		"t":            DraftScript(true),
		"scene":        Str(sb[0]["scene"]),
		"storyboard":   sb,
		"sound_design": "以细腻真实的商品物理环境声为主，搭配一点极轻舒缓的氛围纯音乐配乐，背景音乐不含人声",
	}
	shot["motion"] = FormatStoryboard(sb)
	return shot
}
func (s *Store) CreateProject(name, mode string) (ProjectRef, error) {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return ProjectRef{}, errors.New("请等待任务结束")
	}
	if strings.TrimSpace(name) == "" {
		return ProjectRef{}, errors.New("请填写项目名称")
	}
	if mode != providers.ModeTalkingHead && mode != providers.ModeVoiceoverBroll {
		return ProjectRef{}, errors.New("请选择项目制作方式")
	}
	dir := filepath.Join(s.Dir, "projects", fmt.Sprint(time.Now().UnixNano()))
	cfg, e := s.Defaults()
	if e != nil {
		return ProjectRef{}, e
	}
	cfg["name"] = name
	cfg["mode"] = mode
	var initialScript []M
	if mode == providers.ModeVoiceoverBroll {
		initialScript = []M{DefaultBrollShot("s01", "第一条旁白带货")}
	} else {
		initialScript = []M{DefaultTalkingHeadShot("s01", "第一条口播")}
	}
	if e := Write(filepath.Join(dir, "project.json"), projectFields(cfg)); e != nil {
		return ProjectRef{}, e
	}
	if e := Write(filepath.Join(dir, "script.json"), initialScript); e != nil {
		return ProjectRef{}, e
	}
	return s.importProject(dir)
}
func (s *Store) Load(id string) (*Project, error) {
	for _, r := range s.References() {
		if r.ID == id {
			return s.loadProject(r)
		}
	}
	return nil, errors.New("工程不存在")
}

func (s *Store) loadProject(ref ProjectRef) (*Project, error) {
	p := &Project{Ref: ref, Work: filepath.Join(ref.Root, "production")}
	if e := Read(filepath.Join(ref.Root, "project.json"), &p.Config); e != nil {
		return nil, e
	}
	if p.Config == nil || hasSecret(p.Config) {
		return nil, errors.New("工程配置无效")
	}
	models, err := s.Defaults()
	if err != nil {
		return nil, err
	}
	for _, stage := range modelStages {
		p.Config[stage+"_provider"] = models[stage+"_provider"]
		p.Config[stage+"s"] = models[stage+"s"]
	}
	if e := Read(filepath.Join(ref.Root, "script.json"), &p.Script); e != nil {
		return nil, e
	}
	if Exists(filepath.Join(p.Work, "manifest.json")) {
		if e := Read(filepath.Join(p.Work, "manifest.json"), &p.State); e != nil {
			return nil, fmt.Errorf("任务状态损坏，未创建新任务：%w", e)
		}
	} else {
		p.State = M{"shots": M{}, "voices": M{}}
	}
	if e := validateProject(p); e != nil {
		return nil, e
	}
	p.Config["ratio"] = portraitRatio
	matchResolution(p.Config)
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
	c["ratio"] = p.Config["ratio"]
	return c
}
func (p *Project) VoiceConfig() M {
	return Obj(Obj(p.Config["voices"])[Str(p.Config["voice_provider"])])
}
func (p *Project) VideoConfig() M {
	c := Clone(Obj(Obj(p.Config["videos"])[Str(p.Config["video_provider"])]))
	c["ratio"], c["resolution"] = p.Config["ratio"], p.Config["resolution"]
	return c
}
func (p *Project) Mode() string {
	if p == nil {
		return providers.ModeTalkingHead
	}
	return Str(p.Config["mode"])
}
func (p *Project) IsVoiceoverBroll() bool { return p.Mode() == providers.ModeVoiceoverBroll }

var errInvalidStoryboard = errors.New("旁白带货每条须包含 3–4 个有效分镜")

func (p *Project) ShotStoryboard(shot M) []M {
	var slots []M
	switch xs := shot["storyboard"].(type) {
	case []M:
		slots = xs
	case []any:
		for _, x := range xs {
			slots = append(slots, Obj(x))
		}
	}
	if len(slots) < MinStoryboardShots || len(slots) > MaxStoryboardShots {
		return nil
	}
	for _, slot := range slots {
		if len(slot) == 0 {
			return nil
		}
	}
	return slots
}

// Normalize optional model output once, before saving a new draft.
func normalizeStoryboardSlice(raw []any, scene string) []M {
	defaults := DefaultBrollStoryboard()
	parsed := make([]M, 0, len(raw))
	for _, item := range raw {
		if len(parsed) == MaxStoryboardShots {
			break
		}
		parsed = append(parsed, Obj(item))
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
			} else if i == 0 && strings.TrimSpace(scene) != "" {
				slot["scene"] = scene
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
func (p *Project) SyncShotStoryboard(shot M) {
	if shot == nil || !p.IsVoiceoverBroll() {
		return
	}
	slots := p.ShotStoryboard(shot)
	if len(slots) == 0 {
		return
	}
	delete(slots[0], "transition")
	shot["storyboard"] = slots
	shot["scene"] = slots[0]["scene"]
	shot["motion"] = FormatStoryboard(slots)
}

// SingleProduct uses the approved first picture without erasing the rest
// of a project's storyboard. Toggling back restores the authored sequence.
func (p *Project) SingleProduct(shot M) bool {
	return p.IsVoiceoverBroll() && Bool(shot["single_product"])
}

func (p *Project) MaxAudioSeconds() float64 {
	vendor, model := Str(p.Config["video_provider"]), Str(p.VideoConfig()["model"])
	if model == "" {
		return 45
	}
	return float64(providers.ReferenceAudioLimit(vendor, model))
}

func (p *Project) MaxSpeechSeconds() float64 {
	vendor, model := Str(p.Config["video_provider"]), Str(p.VideoConfig()["model"])
	if model == "" {
		return 45
	}
	return float64(providers.PerformanceLimit(vendor, model, true))
}

func (p *Project) VoiceKey() string {
	return Digest(M{"provider": p.Config["voice_provider"], "config": p.VoiceConfig(), "reference": Hash(p.Local(p.Config["voice_reference"])), "name": p.Config["clone_name"]})
}

// An interrupted enrollment can finish after the shared voice model changes.
func (p *Project) bindVoice(record M, voiceID string) {
	record["voice_id"], record["status"] = voiceID, "ready"
	Obj(p.State["voices"])[Str(record["fingerprint"])] = M{"voice_id": voiceID, "provider": record["provider"], "model": Obj(record["config"])["model"]}
}

func (p *Project) ImagePrompt(shot M) string {
	return p.ImagePromptForSlot(shot, 0)
}
func (p *Project) ImagePromptForSlot(shot M, idx int) string {
	if p.IsVoiceoverBroll() {
		slots := p.ShotStoryboard(shot)
		if idx < 0 || idx >= len(slots) {
			return ""
		}
		slot := slots[idx]
		t := "图1是商品参考图，仅提取其中的真实商品本体，严格保持其外形、颜色、结构与比例，彻底忽略图1中的电商白底卡片边框、标题文字和促销标签；若原图瓶身或包装小字模糊则保持简洁留白，严禁编造乱码汉字。"
		if Bool(slot["use_model"]) && p.Local(p.Config["avatar"]) != "" {
			t += "图2是出镜模特参考图，保持同一人的面部特征与穿搭气质，自然佩戴或展示图1中的商品，人物神态放松自然、嘴唇保持自然闭合不开口，严禁对着镜头说话。"
		} else {
			t += "画面以商品商业实拍展示为主；如场景中出现手部局部或模特佩戴/使用展示，人物须神情自然且嘴唇保持闭合不开口，严禁人物对着镜头张嘴说话。"
		}
		return t + Str(slot["scene"]) + "按 " + Str(p.Config["ratio"]) + " 构图，自然实拍光线，保留真实包装，不添加字幕、价格或宣传文字。"
	}
	t := "图1是人物定妆照，仅保持同一人的面部特征、发型配饰与服装，去除图1原本手持物品、包装盒和杂乱背景；正面半身固定机位，嘴部清晰无遮挡。"
	if p.Local(p.Config["product_image"]) != "" {
		t += "图2是商品参考图，仅提取其中的真实商品本体，严格保持其外形、颜色和比例，彻底忽略图2中的电商白底卡片边框、标题文字和促销标签；若原图瓶身或包装小字模糊则保持简洁留白，严禁编造乱码汉字。"
	}
	return t + Str(shot["scene"]) + "按 " + Str(p.Config["ratio"]) + " 构图，保留自然皮肤纹理，不添加任何字幕、价格、标签或宣传文字。"
}

// Saved media follows the creative inputs of its own video. Global provider
// choices and output settings apply to the next request, not to finished files.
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
			"photo":   Hash(p.Local(p.Config["avatar"])),
			"product": prod,
			"scene":   Str(shot["scene"]),
		})
	}
	slots := p.ShotStoryboard(shot)
	if idx < 0 || idx >= len(slots) {
		return ""
	}
	slot := slots[idx]
	override := Str(slot["image_override"])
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
		"mode":    p.Mode(),
		"slot":    idx,
		"product": prod,
		"model":   modelPhoto,
		"scene":   Str(slot["scene"]),
	})
}

// Reference audio is an explicit choice for this video, independent of other
// recordings that may still be available for preview.
func UsesReference(shot M) bool {
	return Bool(shot["use_reference"])
}

func (p *Project) videoMatches(shot, video M) bool {
	return p.FingerprintMatches(shot, "video", Str(video["fingerprint"]))
}

func (p *Project) videoFingerprint(shot M) string {
	id := Str(shot["id"])
	im := p.Record(id, "image")
	inputs := M{
		"mode": p.Mode(),
		"text": shot["t"], "image": im["sha256"], "image_input": p.imageFingerprint(shot),
	}
	if UsesReference(shot) {
		au := p.Record(id, "audio")
		inputs["audio"], inputs["seconds"] = au["sha256"], au["seconds"]
		inputs["audio_input"] = p.Fingerprint(shot, "audio")
	}
	if p.IsVoiceoverBroll() {
		inputs["sound_design"] = shot["sound_design"]
		inputs["target_seconds"] = shot["target_seconds"]
		if p.SingleProduct(shot) {
			inputs["product_motion"] = shot["product_motion"]
		} else {
			slots := p.ShotStoryboard(shot)
			inputs["storyboard"] = slots
			for i := 1; i < len(slots); i++ {
				stage := ImageStageKey(i)
				inputs[stage] = M{"sha256": p.Record(id, stage)["sha256"], "input": p.imageFingerprintSlot(shot, i)}
			}
		}
	} else {
		inputs["motion"] = shot["motion"]
		if im["source"] == "portrait" {
			inputs["portrait"] = Hash(p.Local(p.Config["avatar"]))
		}
		if file := p.Local(p.Config["product_image"]); file != "" {
			inputs["product_reference"] = Hash(file)
		}
	}
	return Digest(inputs)
}

func (p *Project) Fingerprint(shot M, stage string) string {
	if stage == "export" {
		video := p.Record(Str(shot["id"]), "video")
		return Digest(M{"input": p.videoFingerprint(shot), "video_hash": video["sha256"]})
	}
	if idx, ok := ImageStageIndex(stage); ok {
		return p.imageFingerprintSlot(shot, idx)
	}
	if stage == "audio" {
		r := p.Record(Str(shot["id"]), "audio")
		if r["provider"] == "local" {
			return recordingFingerprint(shot, Str(r["sha256"]))
		}
		return p.speechFingerprint(shot)
	}
	return p.videoFingerprint(shot)
}

func (p *Project) speechFingerprint(shot M) string {
	return Digest(M{
		"text": shot["t"], "voice": shot["voice_id"],
		"provider": shot["voice_provider"], "model": shot["voice_model"],
	})
}

func (p *Project) SelectedVoice(shot M) string {
	if shot["voice_provider"] != p.Config["voice_provider"] || shot["voice_model"] != p.VoiceConfig()["model"] {
		return ""
	}
	return Str(shot["voice_id"])
}

func (p *Project) VoiceID(shot M) string {
	if voice := strings.TrimSpace(p.SelectedVoice(shot)); voice != "" {
		return voice
	}
	return Str(Obj(Obj(p.State["voices"])[p.VoiceKey()])["voice_id"])
}

func (p *Project) FingerprintMatches(shot M, stage, saved string) bool {
	return saved != "" && saved == p.Fingerprint(shot, stage)
}
func (p *Project) Require(shot M, stage string, approved bool) (M, error) {
	label := StageTitle(stage)
	r := p.Record(Str(shot["id"]), stage)
	if r["status"] == "ready" && !p.FingerprintMatches(shot, stage, Str(r["fingerprint"])) {
		return nil, fmt.Errorf("%s的内容已经改过，需要重新生成，并在右侧再确认一次", label)
	}
	if r["status"] != "ready" || !p.FingerprintMatches(shot, stage, Str(r["fingerprint"])) {
		return nil, fmt.Errorf("%s还没准备好。请先生成，在右侧看清或听清后再确认通过", label)
	}
	if Hash(Str(r["path"])) != Str(r["sha256"]) || !Exists(Str(r["path"])) {
		return nil, fmt.Errorf("%s的文件找不到了，请重新生成后再确认", label)
	}
	if approved && !Bool(Obj(r["review"])["accepted"]) {
		return nil, fmt.Errorf("请先在右侧预览%s，确认通过后再继续", label)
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
	if p.IsVoiceoverBroll() {
		if len(p.ShotStoryboard(shot)) == 0 {
			return errInvalidStoryboard
		}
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

// RemoveStoryboardSlot keeps each remaining picture with its own description.
// Image records are indexed by position, including the generated-image fingerprint.
func (s *Store) RemoveStoryboardSlot(project, id string, index int) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待任务结束")
	}
	p, err := s.Load(project)
	if err != nil {
		return err
	}
	shot, err := p.Find(id)
	if err != nil {
		return err
	}
	slots := p.ShotStoryboard(shot)
	if !p.IsVoiceoverBroll() || len(slots) <= MinStoryboardShots || index < 0 || index >= len(slots) {
		return errors.New("分镜至少保留 3 镜")
	}
	if p.Unresolved() {
		return errors.New("请先恢复未解决的云端任务")
	}
	old := Clone(shot)
	defaults := DefaultBrollStoryboard()
	defaultTiming := true
	for i, slot := range slots {
		if slot["time"] != defaults[i]["time"] {
			defaultTiming = false
			break
		}
	}
	slots = append(slots[:index], slots[index+1:]...)
	if defaultTiming {
		for i, t := range []string{"0-5s", "5-10s", "10-15s"} {
			slots[i]["time"] = t
		}
	}
	shot["storyboard"] = slots
	p.SyncShotStoryboard(shot)
	records := Obj(Obj(p.State["shots"])[id])
	for i := index; i < len(slots); i++ {
		from, to := ImageStageKey(i+1), ImageStageKey(i)
		record := p.Record(id, from)
		if len(record) == 0 {
			delete(records, to)
			continue
		}
		if record["status"] == "ready" && p.FingerprintMatches(old, from, Str(record["fingerprint"])) {
			record["fingerprint"] = p.Fingerprint(shot, to)
		}
		records[to] = record
	}
	delete(records, ImageStageKey(len(slots)))
	path := filepath.Join(p.Ref.Root, "script.json")
	if err = Write(path, p.Script); err != nil {
		return err
	}
	if err = p.Invalidate(); err != nil {
		for i, v := range p.Script {
			if Str(v["id"]) == id {
				p.Script[i] = old
				break
			}
		}
		return errors.Join(err, Write(path, p.Script))
	}
	return nil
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

// DeleteProject unregisters a project from registry.json and deletes managed disk files only when deleteFiles is true.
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
	c["mode"] = p.Mode()
	c["ratio"] = portraitRatio
	if e := ValidateConfig(c); e != nil {
		return e
	}
	if e := Write(filepath.Join(p.Ref.Root, "project.json"), projectFields(c)); e != nil {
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
	if e := Write(filepath.Join(p.Ref.Root, "project.json"), projectFields(p.Config)); e != nil {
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

	for _, k := range []string{"title", "t", "hook_type", "hook", "body", "cta", "observed_facts", "motion", "estimated_seconds", "sound_design"} {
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
		sb := p.ShotStoryboard(cand)
		if len(sb) == 0 {
			return errInvalidStoryboard
		}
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
func (p *Project) untouchedStarter() bool {
	if len(p.Script) != 1 || !IsPlaceholderScript(Str(p.Script[0]["t"])) {
		return false
	}
	first := p.Script[0]
	return len(Obj(Obj(p.State["shots"])[Str(first["id"])])) == 0
}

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
	if p.IsVoiceoverBroll() && len(p.ShotStoryboard(shot)) == 0 {
		return "", errInvalidStoryboard
	}
	shotID := uniqueShotID(p.Script, time.Now().UnixNano())
	shot["id"] = shotID
	if p.untouchedStarter() {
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
