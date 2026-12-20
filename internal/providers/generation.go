package providers

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func (c *Client) Submit(ctx context.Context, in Input) (Result, error) {
	if e := c.Validate(in); e != nil {
		return Result{}, e
	}
	switch in.Stage {
	case "text":
		return c.text(ctx, in)
	case "image":
		return c.image(ctx, in)
	case "video":
		return c.video(ctx, in)
	case "audio":
		return c.speech(ctx, in)
	case "enroll":
		return c.enroll(ctx, in)
	}
	return Result{}, invalid("此适配器尚未接入")
}

func (c *Client) v1Path(route string) string {
	if strings.HasSuffix(c.Base, "/v1") {
		return route
	}
	return "/v1" + route
}

func modelSupportsVision(provider, model string) bool {
	v := NormalizeVendor(provider)
	m := strings.ToLower(strings.TrimSpace(model))
	var families []string
	switch v {
	case "aliyun":
		families = []string{"qwen-vl", "qwen2-vl", "qwen2.5-vl", "qwen3-vl", "qwen-omni", "qwen2.5-omni", "qwen3-omni", "qwen3.5", "qwen3.6", "qwen3.7", "qwen3.8", "qwen4"}
	case "minimax":
		families = []string{"minimax-vl"}
	}
	for _, family := range families {
		if m == family || strings.HasPrefix(m, family+"-") {
			return true
		}
	}
	return false
}

func modelSupportsThinkingToggle(vendor, model string) bool {
	if NormalizeVendor(vendor) != "aliyun" {
		return false
	}
	m := strings.ToLower(strings.TrimSpace(model))
	if m == "" || strings.Contains(m, "thinking") || strings.Contains(m, "qwq") {
		return false
	}
	return strings.Contains(m, "qwen3") || strings.Contains(m, "qwen4") ||
		strings.Contains(m, "qwen-plus") || strings.Contains(m, "qwen-flash")
}

func (c *Client) chatText(ctx context.Context, path, vendor, model string, messages []M) (M, error) {
	body := M{"model": model, "messages": messages, "stream": false}
	if modelSupportsThinkingToggle(vendor, model) {
		body["enable_thinking"] = false
	}
	return c.json(ctx, "POST", path, body, nil)
}

func (c *Client) text(ctx context.Context, in Input) (Result, error) {
	path := "/chat/completions"
	v := NormalizeVendor(in.Provider)
	if v == "minimax" {
		path = c.v1Path("/text/chatcompletion_v2")
	}
	model := str(in.Config["model"])
	var prodURL string
	if in.Product != "" {
		var err error
		prodURL, err = DataURL(in.Product, 20)
		if err != nil {
			return Result{}, err
		}
	}
	d, e := c.chatText(ctx, path, v, model, BuildScriptMessages(in, prodURL))
	if e != nil {
		if prodURL != "" && isParamRejected(e) {
			return Result{}, invalid(e.Error() + "；含商品图的文案请求被拒绝，请检查图片和模型的看图能力，未改用纯文字重试")
		}
		if !Definitive(e) {
			var pe *Error
			status := 0
			if errors.As(e, &pe) {
				status = pe.Status
			}
			if status == 0 {
				msg := strings.ReplaceAll(e.Error(), "；请恢复已有任务或检查控制台，不要直接重新提交", "，请检查网络或代理后重试")
				msg = strings.ReplaceAll(msg, "，提交结果可能未知", "，请检查网络或代理后重试")
				e = &Error{Message: msg, Definitive: true}
			}
		}
		return Result{}, e
	}
	choices, _ := d["choices"].([]any)
	if len(choices) == 0 {
		return Result{}, &Error{Message: "未返回文案，请检查控制台"}
	}
	t := str(obj(obj(choices[0])["message"])["content"])
	if t == "" {
		return Result{}, &Error{Message: "文案响应为空"}
	}
	return Result{Status: "succeeded", Text: t, Usage: obj(d["usage"])}, nil
}

func (c *Client) image(ctx context.Context, in Input) (Result, error) {
	size, err := ImageSize(in)
	if err != nil {
		return Result{}, err
	}
	// Bind each role to the actual attachment index, including single-reference shots.
	type reference struct{ path, role string }
	avatar := reference{in.Avatar, "人物参考，沿用同一人的五官、发型和穿着，不带入原有道具"}
	product := reference{in.Product, "商品参考，只取商品与原包装，保留轮廓、配色、比例和可辨印刷，不复制电商贴片或补写小字"}
	broll := in.Mode == ModeVoiceoverBroll
	ordered := []reference{avatar, product}
	if broll {
		ordered = []reference{product, avatar}
	}
	var guide strings.Builder
	fmt.Fprintf(&guide, "%s构图。", frameLabel(in))
	var refs []string
	for _, r := range ordered {
		if r.path == "" {
			continue
		}
		ref, err := DataURL(r.path, 30)
		if err != nil {
			return Result{}, err
		}
		refs = append(refs, ref)
		fmt.Fprintf(&guide, "图%d为%s。", len(refs), r.role)
	}
	if broll {
		guide.WriteString("仅在分镜需要时让人物或手部入画，人物静默闭口。")
	} else {
		guide.WriteString("口播起始帧双唇自然放松，嘴部清晰无遮挡。")
	}
	guide.WriteString("物体落点有接触阴影；若有人入画，保留脸部与手部的自然皮肤纹理，手指与物体边界分明，不穿插。")
	prompt := guide.String() + str(in.Shot["prompt"])
	switch NormalizeVendor(in.Provider) {
	case "minimax":
		return c.minimaxImage(ctx, in, refs[0], size, prompt)
	default:
		return c.aliyunImageRefs(ctx, in, refs, size, prompt)
	}
}

const multimodalPath = "/services/aigc/multimodal-generation/generation"

func (c *Client) aliyunImageRefs(ctx context.Context, in Input, refs []string, size, prompt string) (Result, error) {
	content := make([]M, 0, len(refs)+1)
	for _, ref := range refs {
		content = append(content, M{"image": ref})
	}
	content = append(content, M{"text": prompt})
	d, e := c.json(ctx, "POST", multimodalPath, M{
		"model":      in.Config["model"],
		"input":      M{"messages": []M{{"role": "user", "content": content}}},
		"parameters": M{"n": 1, "size": size, "watermark": false},
	}, nil)
	if e != nil {
		return Result{}, e
	}
	out := obj(d["output"])
	if u := imageURL(out); u != "" {
		return Result{URL: u, Status: "succeeded", Extension: ".png", Usage: obj(d["usage"])}, nil
	}
	return Result{}, &Error{Message: "千问未返回图片地址，请检查控制台"}
}

func (c *Client) minimaxImage(ctx context.Context, in Input, subjectPhoto, aspect, prompt string) (Result, error) {
	body := M{
		"model":           in.Config["model"],
		"prompt":          prompt,
		"aspect_ratio":    aspect,
		"n":               1,
		"response_format": "url",
	}
	if strings.TrimSpace(subjectPhoto) != "" {
		body["subject_reference"] = []M{{"type": "character", "image_file": subjectPhoto}}
	}
	d, e := c.json(ctx, "POST", c.v1Path("/image_generation"), body, nil)
	if e != nil {
		return Result{}, e
	}
	usage := obj(d["metadata"])
	if dataMap, ok := d["data"].(map[string]any); ok {
		if urls, ok := dataMap["image_urls"].([]any); ok && len(urls) > 0 && str(urls[0]) != "" {
			return Result{URL: str(urls[0]), Status: "succeeded", Extension: ".png", Usage: usage}, nil
		}
		if b64s, ok := dataMap["image_base64"].([]any); ok && len(b64s) > 0 && str(b64s[0]) != "" {
			raw, err := decodeImageBase64(str(b64s[0]))
			if err != nil {
				return Result{}, err
			}
			return Result{Data: raw, Status: "succeeded", Extension: ".png", Usage: usage}, nil
		}
	}
	return Result{}, &Error{Message: "MiniMax 未返回图片结果，请检查控制台"}
}

func decodeImageBase64(data string) ([]byte, error) {
	if i := strings.Index(data, ","); i >= 0 && strings.HasPrefix(data, "data:") {
		data = data[i+1:]
	}
	b, e := base64.StdEncoding.DecodeString(data)
	if e != nil || len(b) == 0 {
		return nil, &Error{Message: "图片响应不完整"}
	}
	return b, nil
}

func imageURL(out M) string {
	choices, _ := out["choices"].([]any)
	for _, v := range choices {
		content, _ := obj(obj(v)["message"])["content"].([]any)
		for _, item := range content {
			if u := str(obj(item)["image"]); u != "" {
				return u
			}
		}
	}
	return ""
}

// VideoDuration computes the target clip duration in whole seconds adapted to audio length.
func VideoDuration(in Input) int {
	if in.TargetSeconds != 0 {
		return in.TargetSeconds
	}
	minDur, maxDur := ShootRange(NormalizeVendor(in.Provider), strings.TrimSpace(str(in.Config["model"])), 0)
	if in.Seconds > 0 {
		d := int(math.Ceil(in.Seconds))
		if d < minDur {
			d = minDur
		}
		if d > maxDur {
			d = maxDur
		}
		return d
	}
	return maxDur
}

func spokenLine(shot M) string {
	return strings.TrimSpace(str(shot["t"]))
}

// The cloud clip is rounded up to whole seconds. Use only that spare time
// for a hold; never ask for a fixed silent beat at the expense of speech.
func closingHold(in Input) string {
	if in.TargetSeconds != 0 {
		return "按完整台词自然分配节奏，尾句说完自然收势，不刻意停留。"
	}
	if tail := float64(VideoDuration(in)) - in.Seconds; in.Seconds > 0 && tail >= 0.1 {
		return fmt.Sprintf("末尾约 %.2f 秒保持收势后的画面，不另起动作。", tail)
	}
	return "最后一个动作自然收稳，不另起动作。"
}

const visualContinuity = "只延续图中已有主体。商品保持原有轮廓、比例、颜色和材质，包装印刷随实物移动，不漂移、不重绘标识或补字。若有人入画，保持同一张脸和自然皮肤纹理，手指与物体接触处不穿插、不粘连。"

func videoPrompt(in Input, vendor string) string {
	audRef := "@音频1"
	if vendor == "minimax" {
		audRef = "<Audio 1>"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s，以%s的构图、人物服饰和背景为准，默认固定机位一镜到底，嘴部清晰无遮挡。", frameLabel(in), videoPictureTag(in, vendor, 1))
	b.WriteString(visualContinuity)
	if nativeSpeech(in) {
		b.WriteString("主播本人用自然普通话说出以下台词，语气像面对面交谈。单人原声与口型同步，嘴唇和下巴清晰开合，句间换气，尾音结束自然闭口。")
	} else if in.TargetSeconds != 0 && spokenLine(in.Shot) != "" {
		fmt.Fprintf(&b, "参考%s的音色、语速和停顿，按下方完整台词重新表演，口型同步，呼吸自然，尾音结束自然闭口。", audRef)
	} else {
		fmt.Fprintf(&b, "像与一个人交谈，自然呼吸、眨眼。参考%s原速、音色、重音和停顿重新生成口播，口型与新生成的人声同步，停顿和说完时自然闭口。", audRef)
	}
	if script := spokenLine(in.Shot); script != "" {
		fmt.Fprintf(&b, "台词：「%s」，不增删改写。", script)
	}
	b.WriteString("只保留原说话人的口播，不加音乐、音效、字幕或贴字。允许静止，不强行抓握或触碰商品。")
	if motion := performanceMotion(in.Shot); motion != "" {
		fmt.Fprintf(&b, "优先按已写动作执行，不额外加手势：%s。若商品或左右方位冲突，一律以参考图实际外观为准。", motion)
	}
	if plan := PerformancePlan(in); plan != "" {
		fmt.Fprintf(&b, "演绎基调：%s。表演节拍以实际说话节奏和指定动作为准，不切镜、不增加停顿：%s。", styleFor(in.Shot).name, plan)
		b.WriteString("面部微动连贯，不循环做表情。未指定手部动作时沿用原姿态，不凭空增加接触或遮挡包装。")
	}
	b.WriteString(closingHold(in))
	return b.String()
}

var timecodeRangeRe = regexp.MustCompile(`(?i)(?:0{1,2}:(\d{2})\s*[-–~至]\s*0{1,2}:(\d{2})|(\d{1,2})\s*(?:s|秒)?\s*[-–~至]\s*(\d{1,2})\s*(s|秒))`)

const MinShotSeconds = 2

func timeBounds(m []string) (int, int) {
	a, b := m[1], m[2]
	if a == "" {
		a, b = m[3], m[4]
	}
	start, _ := strconv.Atoi(a)
	end, _ := strconv.Atoi(b)
	return start, end
}

// Round only the cut points. Reserve enough time for every later shot, so
// shortening an otherwise good plan cannot leave a one-second closing shot.
func scaleCuts(ends []int, targetSec int) []int {
	if len(ends) == 0 || targetSec < len(ends)*MinShotSeconds {
		return nil
	}
	total := ends[len(ends)-1]
	cuts := make([]int, len(ends)+1)
	for i, end := range ends {
		ideal := int(math.Round(float64(end) * float64(targetSec) / float64(total)))
		latest := targetSec - (len(ends)-i-1)*MinShotSeconds
		cuts[i+1] = min(latest, max(cuts[i]+MinShotSeconds, ideal))
	}
	return cuts
}

func pictureTag(vendor string, picNum int) string {
	if vendor == "minimax" {
		return fmt.Sprintf("<Picture %d>", picNum)
	}
	return fmt.Sprintf("@图片%d", picNum)
}

func videoPictureTag(in Input, vendor string, n int) string {
	if IsHappyWan(vendor, str(in.Config["model"])) {
		return fmt.Sprintf("@图%d", n)
	}
	return pictureTag(vendor, n)
}

func extractStoryboardItems(v any) []M {
	switch xs := v.(type) {
	case []M:
		return xs
	case []any:
		out := make([]M, 0, len(xs))
		for _, item := range xs {
			m, _ := item.(M)
			out = append(out, m)
		}
		return out
	default:
		return nil
	}
}

// storyboardPlan is shared by preflight and the wire prompt. Use the measured
// audio, not the rounded cloud duration, to decide whether the shots will fit.
func storyboardPlan(in Input, imageCount int) ([]int, error) {
	if imageCount < MinStoryboardShots || imageCount > MaxStoryboardShots {
		return nil, invalid("云端旁白视频须提供 3–4 张已确认的分镜场景图")
	}
	minimum := imageCount * MinShotSeconds
	if VideoDuration(in) < minimum || in.TargetSeconds == 0 && in.Seconds < float64(minimum) {
		return nil, invalid(fmt.Sprintf("%d 镜至少需要 %d 秒（每镜至少 %d 秒），请调整分镜或将成片时长设为自动", imageCount, minimum, MinShotSeconds))
	}
	items := extractStoryboardItems(in.Shot["storyboard"])
	if len(items) != imageCount {
		return nil, invalid("云端分镜须与已确认的场景图一一对应，请检查分镜数量")
	}
	ends := make([]int, imageCount)
	last, timed := 0, 0
	for i, item := range items {
		if item == nil {
			return nil, invalid(fmt.Sprintf("第 %d 镜缺少分镜信息，请检查分镜", i+1))
		}
		t := strings.TrimSpace(str(item["time"]))
		if t == "" {
			continue
		}
		m := timecodeRangeRe.FindStringSubmatch(t)
		if m == nil || m[0] != t {
			return nil, invalid(fmt.Sprintf("第 %d 镜时间码格式错误，请使用 0-5s 或 0:00-0:05", i+1))
		}
		start, end := timeBounds(m)
		if start != last || end-start < MinShotSeconds {
			return nil, invalid(fmt.Sprintf("请检查第 %d 镜：时间码须从 0 秒起连续衔接，每镜至少 2 秒", i+1))
		}
		ends[i], last = end, end
		timed++
	}
	if timed == 0 {
		for i := range ends {
			ends[i] = i + 1 // Equal weights for a plan without authored timing.
		}
	} else if timed != imageCount {
		return nil, invalid("请补全每个分镜的时间码，或全部留空使用均分节奏")
	}
	return scaleCuts(ends, VideoDuration(in)), nil
}

func voiceoverVideoPrompt(in Input, vendor string, imageCount int) string {
	cuts, err := storyboardPlan(in, imageCount)
	if err != nil {
		return ""
	}
	targetDur := VideoDuration(in)
	wanClock := vendor == "aliyun"

	var b strings.Builder
	fmt.Fprintf(&b, "%s，商品实拍展示，共 %d 秒。各镜只用对应图片，不把其他镜头的人或手带进空镜。", frameLabel(in), targetDur)
	b.WriteString(visualContinuity)
	b.WriteString("按时间码切换，光线与运动方向连贯，镜内不加切换，未写运镜时保持机位稳定。入画人物静默，嘴唇自然闭合。不添加字幕、价格、标签或宣传文字。")

	items := extractStoryboardItems(in.Shot["storyboard"])
	for i, item := range items {
		t := fmt.Sprintf("%d-%ds", cuts[i], cuts[i+1])
		if wanClock {
			t = fmt.Sprintf("0:%02d-0:%02d", cuts[i], cuts[i+1])
		}
		pic := videoPictureTag(in, vendor, i+1)
		shotType := strings.TrimSpace(str(item["shot_type"]))
		scene := strings.TrimSpace(str(item["scene"]))
		visual := strings.TrimSpace(str(item["visual"]))
		sfx := strings.TrimSpace(str(item["sfx"]))
		transNote := ""
		if i > 0 {
			transNote = TransitionDirective(str(item["transition"])) + "，"
		}
		if wanClock {
			fmt.Fprintf(&b, " 第%d个镜头[%s] %s以%s为画面基准", i+1, t, transNote, pic)
		} else {
			fmt.Fprintf(&b, " [Shot %d %s] %s以%s为画面基准", i+1, t, transNote, pic)
		}
		if shotType != "" {
			fmt.Fprintf(&b, "，%s", shotType)
		}
		if scene != "" && scene != visual {
			fmt.Fprintf(&b, "，场景：%s", scene)
		}
		if visual != "" {
			fmt.Fprintf(&b, "，%s", visual)
		}
		if sfx != "" {
			fmt.Fprintf(&b, "（环境声：%s）", sfx)
		}
		b.WriteString("。")
	}
	b.WriteString(closingHold(in))

	b.WriteString(narrationPrompt(in, vendor))
	return b.String()
}

func narrationPrompt(in Input, vendor string) string {
	var b strings.Builder
	b.WriteString(" 画外音旁白（off-screen voiceover）：入画人物始终静默闭口，由一位画外讲述者用自然普通话连贯讲解。")
	if useAudioReference(in) {
		ref := "@音频1"
		if vendor == "minimax" {
			ref = "<Audio 1>"
		}
		fmt.Fprintf(&b, "参考%s的音色、语速和句尾停顿重新生成旁白。", ref)
	}
	fmt.Fprintf(&b, "旁白台词：「%s」，不增删改写，不随切镜截断或重念，保留完整尾句。", spokenLine(in.Shot))
	sound := strings.TrimSpace(str(in.Shot["sound_design"]))
	if sound == "" {
		sound = "与画面同步的轻微环境声，可配低音量纯音乐"
	}
	fmt.Fprintf(&b, "背景声：%s，音量低于旁白。", sound)
	return b.String()
}

func productPrompt(in Input, vendor string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s，%s 是唯一商品参考。%d 秒一镜到底，商品完整入画。保留原有光向、材质和真实反射，不突然变焦、不环绕展示未知背面。", frameLabel(in), videoPictureTag(in, vendor, 1), VideoDuration(in))
	b.WriteString(visualContinuity)
	if direction := strings.TrimSpace(str(in.Shot["product_motion"])); direction != "" {
		fmt.Fprintf(&b, "镜头要求：%s。", direction)
	} else {
		b.WriteString("镜头极缓慢靠近再平稳停下。")
	}
	b.WriteString("不添加人物、手、字幕、价格或画外文字。")
	b.WriteString(narrationPrompt(in, vendor))
	return b.String()
}

func VideoBodyMulti(in Input, images []string, audio string) M {
	v := NormalizeVendor(in.Provider)
	model := str(in.Config["model"])
	firstImage := ""
	if len(images) > 0 {
		firstImage = images[0]
	}
	if !IsPerformanceModel(v, model) {
		return nil
	}
	isBroll := in.Mode == ModeVoiceoverBroll
	includeAudioRef := useAudioReference(in)
	var prompt string
	if singleProduct(in) {
		if len(images) != 1 || firstImage == "" {
			return nil
		}
		prompt = productPrompt(in, v)
	} else if isBroll {
		prompt = voiceoverVideoPrompt(in, v, len(images))
		if prompt == "" {
			return nil
		}
	} else {
		prompt = videoPrompt(in, v)
		if len(images) == 2 && IsPerformanceModel(v, model) && !IsHappyWan(v, model) {
			prompt = referenceRoles(in, v) + prompt
		}
	}
	duration := VideoDuration(in)
	if v == "aliyun" {
		media := make([]M, 0, len(images)+1)
		for _, img := range images {
			if img != "" {
				media = append(media, M{"type": "reference_image", "url": img})
			}
		}
		if includeAudioRef && audio != "" {
			media = append(media, M{"type": "reference_audio", "url": audio})
		}
		params := M{"ratio": in.Config["ratio"], "resolution": in.Config["resolution"], "duration": duration, "audio": true, "watermark": false}
		if IsWan3(v, model) {
			// Keep the approved dialogue and direction intact.
			params["prompt_extend"] = false
		}
		if IsHappyWan(v, model) {
			if firstImage == "" || (includeAudioRef && audio == "") || in.Seconds < 2 || in.Seconds > 45 {
				return nil
			}
			params["reference_task_type"] = "reference"
			params["output_format"] = "mp4"
			if !isBroll && len(images) == 2 {
				prompt = "@图1 绑定主播身份、姿态和构图，@图2 只绑定商品实物与原包装。保持商品与主播的相对尺度，已有商品就地保留，不重复生成；仅有主播时让商品从首帧起稳定入画，符合实际支撑或佩戴方式，不临时伸手取物。" + prompt
			}
		}
		return M{"model": model, "input": M{"prompt": prompt, "media": media}, "parameters": params}
	}
	content := make([]M, 0, len(images)+2)
	content = append(content, M{"type": "text", "text": prompt})
	for _, img := range images {
		if img != "" {
			content = append(content, M{"type": "image_url", "image_url": M{"url": img}, "role": "reference_image"})
		}
	}
	if includeAudioRef && audio != "" {
		content = append(content, M{"type": "audio_url", "audio_url": M{"url": audio}, "role": "reference_audio"})
	}
	body := M{"model": model, "content": content, "ratio": in.Config["ratio"], "resolution": in.Config["resolution"], "duration": duration, "generate_audio": true}
	if v != "minimax" {
		return nil
	}
	body["aigc_watermark"] = false
	if strings.EqualFold(model, "MiniMax-H3-Max") {
		// Keep the directed wording and exact dialogue instead of expanding it again.
		body["extra"] = M{"prompt_expansion_mode": "disabled"}
	}
	return body
}

func useAudioReference(in Input) bool {
	return in.Cinema == "" && !in.NativeSpeech
}

func (c *Client) video(ctx context.Context, in Input) (Result, error) {
	if in.SourceTaskID != "" {
		return c.regenerate(ctx, in)
	}
	v := NormalizeVendor(in.Provider)
	model := str(in.Config["model"])
	isBroll := in.Mode == ModeVoiceoverBroll
	includeAudioRef := useAudioReference(in)
	imgPaths := []string{in.Image}
	if isBroll || (IsPerformanceModel(v, model) && len(in.Images) > 0) {
		imgPaths = in.Images
	}
	switch in.Cinema {
	case "frames":
		if in.LastFrame != "" {
			imgPaths = append(imgPaths, in.LastFrame)
		}
	case "edit", "extend":
		imgPaths = nil
	}
	images := make([]string, 0, len(imgPaths))
	var audio string
	var e error
	if v == "aliyun" && !useInlineReferences(imgPaths, in.Audio, includeAudioRef) {
		for _, p := range imgPaths {
			u, err := c.aliUpload(ctx, p, model)
			if err != nil {
				return Result{}, err
			}
			images = append(images, u)
		}
		if includeAudioRef && in.Audio != "" {
			audio, e = c.aliUpload(ctx, in.Audio, model)
		}
	} else {
		for _, p := range imgPaths {
			imgData, err := DataURL(p, 30)
			if err != nil {
				return Result{}, err
			}
			images = append(images, imgData)
		}
		if includeAudioRef && in.Audio != "" {
			audio, e = DataURL(in.Audio, 15)
		}
	}
	if e != nil {
		return Result{}, e
	}
	var video string
	if in.ReferenceVideo != "" {
		if v == "aliyun" {
			video, e = c.aliUpload(ctx, in.ReferenceVideo, model)
		} else {
			video, e = DataURL(in.ReferenceVideo, 50)
		}
		if e != nil {
			return Result{}, e
		}
	}
	h := c.headers()
	path := "/v2/video_generation"
	if v == "aliyun" {
		path = "/services/aigc/video-generation/video-synthesis"
		h["X-DashScope-Async"] = "enable"
		if strings.HasPrefix(video, "oss://") || (len(images) > 0 && strings.HasPrefix(images[0], "oss://")) {
			h["X-DashScope-OssResourceResolve"] = "enable"
		}
	}
	body := shootBody(in, images, audio, video)
	if body == nil {
		return Result{}, invalid("视频参数与场景图或配音不匹配，请检查模型和分镜")
	}
	d, e := c.json(ctx, "POST", path, body, h)
	if e != nil {
		return Result{}, e
	}
	id := str(d["task_id"])
	if v == "aliyun" {
		id = str(obj(d["output"])["task_id"])
	}
	if id == "" {
		return Result{}, &Error{Message: "未取得云端任务 ID，提交结果待确认"}
	}
	return Result{TaskID: id, Status: "pending", Extension: ".mp4"}, nil
}
func (c *Client) aliUpload(ctx context.Context, file, model string) (string, error) {
	d, e := c.json(ctx, "GET", "/uploads?action=getPolicy&model="+url.QueryEscape(model), nil, nil)
	if e != nil {
		return "", e
	}
	p := obj(d["data"])
	key := strings.TrimRight(str(p["upload_dir"]), "/") + "/" + requestID() + filepath.Ext(file)
	fields := map[string]string{"OSSAccessKeyId": str(p["oss_access_key_id"]), "Signature": str(p["signature"]), "policy": str(p["policy"]), "x-oss-object-acl": str(p["x_oss_object_acl"]), "x-oss-forbid-overwrite": str(p["x_oss_forbid_overwrite"]), "key": key, "success_action_status": "200"}
	// OSS success responses may be empty, unlike JSON provider responses.
	_, e = c.uploadOSS(ctx, file, str(p["upload_host"]), fields)
	if e != nil {
		return "", e
	}
	return "oss://" + key, nil
}
func (c *Client) Poll(ctx context.Context, stage, id string) (Result, error) {
	if NormalizeVendor(c.Provider) == "" {
		return Result{}, invalid("此服务已停用，请重新选择服务商")
	}
	if stage == "enroll" {
		return c.pollVoice(ctx, id)
	}
	v := NormalizeVendor(c.Provider)
	path := "/tasks/" + url.PathEscape(id)
	if v == "minimax" {
		path = "/v2/query/video_generation/" + url.PathEscape(id)
	}
	d, e := c.json(ctx, "GET", path, nil, nil)
	if e != nil {
		return Result{}, e
	}
	out := obj(d["task"])
	statusField := "status"
	if v == "aliyun" {
		out = obj(d["output"])
		statusField = "task_status"
	}
	st := strings.ToLower(str(out[statusField]))
	if st == "" {
		return Result{}, fmt.Errorf("查询响应中缺少任务状态，请恢复查询原任务")
	}
	if st == "failed" || st == "cancelled" || st == "canceled" || st == "expired" {
		return Result{TaskID: id, Status: "failed"}, invalid("云端任务失败：" + str(out["message"]) + " " + str(obj(out["error"])["message"]))
	}
	r := Result{TaskID: id, Status: "pending", Extension: ".mp4", Usage: obj(out["usage"])}
	if stage == "image" {
		r.Extension = ".png"
	}
	if st == "succeeded" {
		r.Status = "succeeded"
		if stage == "image" {
			r.URL = imageURL(out)
		} else if v == "minimax" {
			r.URL = str(obj(out["content"])["url"])
		} else {
			r.URL = str(out["video_url"])
		}
		if r.URL == "" {
			return Result{}, fmt.Errorf("云端任务已完成但没有产物地址；可再次查询已有任务")
		}
	}
	return r, nil
}
