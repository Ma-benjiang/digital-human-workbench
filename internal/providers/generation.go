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
	"sort"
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
	if m == "" {
		return false
	}
	switch v {
	case "aliyun":
		return strings.Contains(m, "vl") || strings.Contains(m, "omni") ||
			strings.Contains(m, "qwen3.5") || strings.Contains(m, "qwen3.6") ||
			strings.Contains(m, "qwen3.7") || strings.Contains(m, "qwen3.8") ||
			strings.Contains(m, "qwen4")
	case "volcengine":
		return strings.Contains(m, "seed-1-6") || strings.Contains(m, "seed-2") || strings.Contains(m, "vision") || strings.Contains(m, "vl")
	case "minimax":
		return strings.Contains(m, "text-01") || strings.Contains(m, "vl")
	default:
		return false
	}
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
	d, e := c.json(ctx, "POST", path, body, nil)
	if e != nil && body["enable_thinking"] != nil && isParamRejected(e) {
		// Retry once without enable_thinking when the endpoint rejects that parameter, preserving image messages.
		delete(body, "enable_thinking")
		d, e = c.json(ctx, "POST", path, body, nil)
	}
	return d, e
}

func (c *Client) text(ctx context.Context, in Input) (Result, error) {
	path := "/chat/completions"
	v := NormalizeVendor(in.Provider)
	if v == "minimax" {
		path = c.v1Path("/text/chatcompletion_v2")
	}
	model := str(in.Config["model"])
	var d M
	var e error
	if in.Product != "" && modelSupportsVision(v, model) {
		if prodURL, err := DataURL(in.Product, 20); err == nil {
			d, e = c.chatText(ctx, path, v, model, BuildScriptMessages(in, prodURL))
			if e != nil && isParamRejected(e) {
				// Fallback to text-only only when the model explicitly rejects multimodal payloads.
				d, e = c.chatText(ctx, path, v, model, BuildScriptMessages(in, ""))
			}
		}
	}
	if d == nil && e == nil {
		d, e = c.chatText(ctx, path, v, model, BuildScriptMessages(in, ""))
	}
	if e != nil {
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
	if NormalizeMode(in.Mode) == ModeVoiceoverBroll {
		prod, e := DataURL(in.Product, 30)
		if e != nil {
			return Result{}, e
		}
		refs := []string{prod}
		modelPhoto := ""
		if in.Avatar != "" {
			modelPhoto, e = DataURL(in.Avatar, 30)
			if e != nil {
				return Result{}, e
			}
			refs = append(refs, modelPhoto)
		}
		switch NormalizeVendor(in.Provider) {
		case "minimax":
			return c.minimaxImage(ctx, in, modelPhoto)
		case "volcengine":
			return c.volcengineImageRefs(ctx, in, refs)
		default:
			return c.aliyunImageRefs(ctx, in, refs)
		}
	}
	photo, e := DataURL(in.Avatar, 30)
	if e != nil {
		return Result{}, e
	}
	refs := []string{photo}
	if in.Product != "" {
		prod, e := DataURL(in.Product, 30)
		if e != nil {
			return Result{}, e
		}
		refs = append(refs, prod)
	}
	switch NormalizeVendor(in.Provider) {
	case "minimax":
		return c.minimaxImage(ctx, in, photo)
	case "volcengine":
		return c.volcengineImageRefs(ctx, in, refs)
	default:
		return c.aliyunImageRefs(ctx, in, refs)
	}
}

func (c *Client) aliyunImageRefs(ctx context.Context, in Input, refs []string) (Result, error) {
	content := make([]M, 0, len(refs)+1)
	for _, ref := range refs {
		content = append(content, M{"image": ref})
	}
	content = append(content, M{"text": in.Shot["prompt"]})
	h := c.headers()
	h["X-DashScope-Async"] = "enable"
	d, e := c.json(ctx, "POST", "/services/aigc/image-generation/generation", M{"model": in.Config["model"], "input": M{"messages": []M{{"role": "user", "content": content}}}, "parameters": M{"n": 1, "size": in.Config["size"], "watermark": false}}, h)
	if e != nil {
		return Result{}, e
	}
	out := obj(d["output"])
	if id := str(out["task_id"]); id != "" {
		return Result{TaskID: id, Status: "pending", Extension: ".png"}, nil
	}
	if u := imageURL(out); u != "" {
		return Result{URL: u, Status: "succeeded", Extension: ".png", Usage: obj(d["usage"])}, nil
	}
	return Result{}, &Error{Message: "未取得图片任务 ID，提交结果待确认"}
}

func (c *Client) minimaxImage(ctx context.Context, in Input, subjectPhoto string) (Result, error) {
	model := str(in.Config["model"])
	if model == "" {
		model = "image-01"
	}
	aspect := str(in.Config["aspect_ratio"])
	if aspect == "" {
		aspect = str(in.Config["ratio"])
	}
	if aspect == "" {
		aspect = "9:16"
	}
	body := M{
		"model":           model,
		"prompt":          in.Shot["prompt"],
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
	if items, ok := d["data"].([]any); ok && len(items) > 0 {
		first := obj(items[0])
		if u := str(first["url"]); u != "" {
			return Result{URL: u, Status: "succeeded", Extension: ".png", Usage: usage}, nil
		}
		if b64 := str(first["b64_json"]); b64 != "" {
			raw, err := decodeImageBase64(b64)
			if err != nil {
				return Result{}, err
			}
			return Result{Data: raw, Status: "succeeded", Extension: ".png", Usage: usage}, nil
		}
	}
	return Result{}, &Error{Message: "MiniMax 未返回图片结果，请检查控制台"}
}

func (c *Client) volcengineImageRefs(ctx context.Context, in Input, refs []string) (Result, error) {
	model := str(in.Config["model"])
	if model == "" {
		model = "doubao-seedream-5-0-260128"
	}
	size := strings.ReplaceAll(str(in.Config["size"]), "*", "x")
	if size == "" {
		size = "1440x2560"
	}
	body := M{
		"model":           model,
		"prompt":          in.Shot["prompt"],
		"image":           refs,
		"size":            size,
		"response_format": "url",
		"watermark":       false,
	}
	d, e := c.json(ctx, "POST", "/images/generations", body, nil)
	if e != nil {
		return Result{}, e
	}
	items, _ := d["data"].([]any)
	if len(items) > 0 {
		first := obj(items[0])
		if u := str(first["url"]); u != "" {
			return Result{URL: u, Status: "succeeded", Extension: ".png", Usage: obj(d["usage"])}, nil
		}
		if b64 := str(first["b64_json"]); b64 != "" {
			raw, err := decodeImageBase64(b64)
			if err != nil {
				return Result{}, err
			}
			return Result{Data: raw, Status: "succeeded", Extension: ".png", Usage: obj(d["usage"])}, nil
		}
	}
	return Result{}, &Error{Message: "火山引擎未返回图片结果，请检查控制台"}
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
	minDur, maxDur := 4, 15
	m := strings.ToLower(strings.TrimSpace(str(in.Config["model"])))
	if NormalizeVendor(in.Provider) == "minimax" && strings.Contains(strings.TrimPrefix(m, "minimax"), "max") {
		minDur = 5
	}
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
	if cfg := int(math.Round(number(in.Config["duration"]))); cfg >= minDur && cfg <= maxDur {
		return cfg
	}
	return maxDur
}

func videoPrompt(in Input, vendor string) string {
	imgRef, audRef := "@图片1", "@音频1"
	if vendor == "minimax" {
		imgRef, audRef = "<Picture 1>", "<Audio 1>"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "画面严格以%s中的人物、面部特征、服装、头饰配饰、商品及背景构图为准，正面半身固定机位，人物为主，商品位置与外观保持不变，嘴部清晰无遮挡；严禁改动构图、拆改配饰或替换商品。", imgRef)
	script := strings.TrimSpace(str(in.Shot["t"]))
	if script == "" {
		script = strings.TrimSpace(str(in.Shot["spoken_text"]))
	}
	if script != "" {
		fmt.Fprintf(&b, "人物使用%s的音色、语速和停顿，完整、逐字说出以下中文口播台词：「%s」。严禁自行编造、增删或改写台词，不替换说话人，不添加背景音乐、音效、字幕或文字。", audRef, script)
	} else {
		fmt.Fprintf(&b, "人物严格按照%s的完整台词、发音和停顿说话，不替换说话人，不添加背景音乐、音效、字幕或文字。", audRef)
	}
	motion := strings.TrimSpace(str(in.Shot["motion"]))
	if motion == "" {
		motion = strings.TrimSpace(str(in.Shot["visual_action"]))
	}
	if motion != "" {
		fmt.Fprintf(&b, "动作表现：%s（手部保持自然稳定，不强行抓握、按压或贴近细小商品，不遮挡嘴部；如动作描述与参考图中的商品材质、外观或左右方位存在冲突，一律以参考图实际外观为准，仅做自然眨眼、轻微点头与小幅口播表情）。", motion)
	}
	return b.String()
}

var timecodeRangeRe = regexp.MustCompile(`(?i)(?:0:(\d{2})\s*[-–~至]\s*0:(\d{2})|(\d{1,2})\s*[-–~至]\s*(\d{1,2})\s*(s|秒))`)

// ScaleTimecodesForDuration proportionally rescales contiguous time ranges (such as 0-3s / 3-8s / 8-12s / 12-15s)
// inside storyboard text so the final cut finishes cleanly at targetSec.
func ScaleTimecodesForDuration(text string, targetSec int) string {
	if targetSec <= 0 || strings.TrimSpace(text) == "" {
		return text
	}
	matches := timecodeRangeRe.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	type seg struct {
		startIdx, endIdx int
		a, b             int
		clock            bool
		unit             string
	}
	segs := make([]seg, 0, len(matches))
	pointsMap := map[int]bool{}
	maxEnd := 0
	for _, m := range matches {
		var a, b int
		clock := m[2] >= 0 && m[4] >= 0
		unit := ""
		if clock {
			a, _ = strconv.Atoi(text[m[2]:m[3]])
			b, _ = strconv.Atoi(text[m[4]:m[5]])
		} else {
			a, _ = strconv.Atoi(text[m[6]:m[7]])
			b, _ = strconv.Atoi(text[m[8]:m[9]])
			if m[10] >= 0 {
				unit = text[m[10]:m[11]]
			}
		}
		if b <= a {
			continue
		}
		if b > maxEnd {
			maxEnd = b
		}
		pointsMap[a] = true
		pointsMap[b] = true
		segs = append(segs, seg{startIdx: m[0], endIdx: m[1], a: a, b: b, clock: clock, unit: unit})
	}
	if len(segs) == 0 || maxEnd <= 0 || maxEnd == targetSec {
		return text
	}
	pts := make([]int, 0, len(pointsMap))
	for p := range pointsMap {
		pts = append(pts, p)
	}
	sort.Ints(pts)
	scaled := make(map[int]int, len(pts))
	prev := -1
	for i, p := range pts {
		var val int
		switch {
		case p == 0:
			val = 0
		case p == maxEnd:
			val = targetSec
		default:
			val = int(math.Round(float64(p) * float64(targetSec) / float64(maxEnd)))
			minAllowed := prev + 1
			remaining := len(pts) - 1 - i
			maxAllowed := targetSec - remaining
			if targetSec >= len(pts)-1 {
				if val < minAllowed {
					val = minAllowed
				}
				if val > maxAllowed {
					val = maxAllowed
				}
			}
			if val < 0 {
				val = 0
			}
			if val > targetSec {
				val = targetSec
			}
		}
		scaled[p] = val
		prev = val
	}
	var out strings.Builder
	cursor := 0
	for _, s := range segs {
		out.WriteString(text[cursor:s.startIdx])
		na, nb := scaled[s.a], scaled[s.b]
		if s.clock {
			fmt.Fprintf(&out, "0:%02d-0:%02d", na, nb)
		} else {
			fmt.Fprintf(&out, "%d-%d%s", na, nb, s.unit)
		}
		cursor = s.endIdx
	}
	out.WriteString(text[cursor:])
	return out.String()
}

func formatSecondsTag(sec int, wanClock bool) string {
	if wanClock {
		return fmt.Sprintf("0:%02d", sec)
	}
	return fmt.Sprintf("%d", sec)
}

func pictureTag(vendor string, picNum int) string {
	if vendor == "minimax" {
		return fmt.Sprintf("<Picture %d>", picNum)
	}
	return fmt.Sprintf("@图片%d", picNum)
}

func extractStoryboardItems(v any) []M {
	switch xs := v.(type) {
	case []M:
		return xs
	case []any:
		out := make([]M, 0, len(xs))
		for _, item := range xs {
			if m := obj(item); len(m) > 0 {
				out = append(out, m)
			}
		}
		return out
	default:
		return nil
	}
}

func voiceoverVideoPrompt(in Input, vendor string, imageCount int) string {
	if imageCount <= 0 {
		imageCount = 1
	}
	targetDur := VideoDuration(in)
	audioMode := NormalizeVoiceoverAudioMode(in.AudioMode)
	audRef := "@音频1"
	if vendor == "minimax" {
		audRef = "<Audio 1>"
	}
	wanClock := vendor == "aliyun"

	var b strings.Builder
	fmt.Fprintf(&b, "总体描述：9:16 竖屏商业实拍多场景商品展示视频（共 %d 秒）。严格保持各参考图中商品的外形、颜色、结构与材质比例，若有模特静默佩戴或手部展示参考图须保持外观一致；按时间码通过自然机内运镜与光影转场流畅衔接多个镜头，全程严禁任何人对着镜头开口说话或口播，所有入画人物须嘴唇保持自然闭合，不添加任何字幕、价格、标签或宣传文字。", targetDur)

	items := extractStoryboardItems(in.Shot["storyboard"])
	if len(items) > 0 {
		var rawTimes strings.Builder
		for i, item := range items {
			if i > 0 {
				rawTimes.WriteByte('\n')
			}
			t := strings.TrimSpace(strings.ReplaceAll(str(item["time"]), "\n", " "))
			if t == "" {
				t = fmt.Sprintf("%d-%ds", i*4, (i+1)*4)
			}
			rawTimes.WriteString(t)
		}
		scaledLines := strings.Split(ScaleTimecodesForDuration(rawTimes.String(), targetDur), "\n")
		for i, item := range items {
			t := scaledLines[i]
			if wanClock && !strings.Contains(t, "0:") {
				if m := timecodeRangeRe.FindStringSubmatch(t); len(m) > 0 && m[3] != "" && m[4] != "" {
					a, _ := strconv.Atoi(m[3])
					bv, _ := strconv.Atoi(m[4])
					t = formatSecondsTag(a, true) + "-" + formatSecondsTag(bv, true)
				}
			}
			picNum := i + 1
			if picNum > imageCount {
				picNum = imageCount
			}
			pic := pictureTag(vendor, picNum)
			shotType := strings.TrimSpace(str(item["shot_type"]))
			visual := strings.TrimSpace(str(item["visual"]))
			if visual == "" {
				visual = strings.TrimSpace(str(item["scene"]))
			}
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
			if visual != "" {
				fmt.Fprintf(&b, "，%s", visual)
			}
			if sfx != "" {
				fmt.Fprintf(&b, "（环境声：%s）", sfx)
			}
			b.WriteString("。")
		}
	} else {
		motion := strings.TrimSpace(str(in.Shot["motion"]))
		if motion == "" {
			motion = strings.TrimSpace(str(in.Shot["visual_action"]))
		}
		if motion == "" {
			motion = fmt.Sprintf("0-%ds：以%s微距推镜开场，经动势匹配转场切至%s主场景环绕展示，再经移焦柔光过渡到%s收尾定格", targetDur, pictureTag(vendor, 1), pictureTag(vendor, min(2, imageCount)), pictureTag(vendor, imageCount))
		} else {
			motion = ScaleTimecodesForDuration(motion, targetDur)
		}
		fmt.Fprintf(&b, " 分镜时间码与转场要求：%s。", motion)
	}

	soundDesign := strings.TrimSpace(str(in.Shot["sound_design"]))
	if soundDesign == "" {
		soundDesign = "细腻真实的商品物理环境声，搭配一点极轻舒缓的氛围纯音乐配乐"
	}
	if audioMode == VoiceoverAudioNative {
		script := strings.TrimSpace(str(in.Shot["t"]))
		if script == "" {
			script = strings.TrimSpace(str(in.Shot["spoken_text"]))
		}
		if script != "" {
			fmt.Fprintf(&b, " 画外音旁白（off-screen voiceover）：画面中严禁任何人对着镜头讲话或口播，任何出镜模特嘴唇保持完全闭合；全程由画外音使用%s的音色和语速跨镜头连贯清晰念出：「%s」，并保留%s（声音不突兀中断）。", audRef, script, soundDesign)
		} else {
			fmt.Fprintf(&b, " 画外音旁白（off-screen voiceover）：画面中无人说话，由画外音使用%s清晰旁白，并保留%s。", audRef, soundDesign)
		}
	} else {
		fmt.Fprintf(&b, " overall_soundscape / 声音要求：只要%s；绝对不要出现任何人声说话、人声旁白或人物开口发声，全片保持纯净物理环境声与轻音乐氛围。", soundDesign)
	}
	return b.String()
}

func VideoBody(in Input, image, audio string) M {
	var images []string
	if image != "" {
		images = []string{image}
	}
	return VideoBodyMulti(in, images, audio)
}

// VideoBodyMulti constructs the vendor-specific video generation request body, supporting
// multiple reference images and mode-aware audio handling (dubbed lip-sync vs B-roll soundscape).
func VideoBodyMulti(in Input, images []string, audio string) M {
	v := NormalizeVendor(in.Provider)
	model := str(in.Config["model"])
	firstImage := ""
	if len(images) > 0 {
		firstImage = images[0]
	}
	if IsAliyunS2V(v, model) {
		res := str(in.Config["resolution"])
		if res != "480P" && res != "720P" {
			res = "720P"
		}
		return M{
			"model": model,
			"input": M{
				"image_url": firstImage,
				"audio_url": audio,
			},
			"parameters": M{
				"resolution": res,
				"style":      "speech",
			},
		}
	}
	isBroll := NormalizeMode(in.Mode) == ModeVoiceoverBroll
	includeAudioRef := !(isBroll && NormalizeVoiceoverAudioMode(in.AudioMode) == VoiceoverAudioMix)
	prompt := videoPrompt(in, v)
	if isBroll {
		prompt = voiceoverVideoPrompt(in, v, len(images))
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
		return M{"model": model, "input": M{"prompt": prompt, "media": media}, "parameters": M{"ratio": in.Config["ratio"], "resolution": in.Config["resolution"], "duration": duration, "audio": true, "watermark": true}}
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
	if v == "volcengine" {
		body["resolution"] = strings.ToLower(str(in.Config["resolution"]))
		body["watermark"] = true
	} else {
		body["aigc_watermark"] = true
	}
	return body
}
func (c *Client) video(ctx context.Context, in Input) (Result, error) {
	v := NormalizeVendor(in.Provider)
	model := str(in.Config["model"])
	isBroll := NormalizeMode(in.Mode) == ModeVoiceoverBroll
	includeAudioRef := IsAliyunS2V(v, model) || !(isBroll && NormalizeVoiceoverAudioMode(in.AudioMode) == VoiceoverAudioMix)
	imgPaths := in.Images
	if len(imgPaths) == 0 && in.Image != "" {
		imgPaths = []string{in.Image}
	}
	images := make([]string, 0, len(imgPaths))
	var audio string
	var e error
	if v == "aliyun" {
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
		for i, p := range imgPaths {
			if i == 0 && v == "volcengine" && strings.TrimSpace(str(in.Shot["seedance_asset"])) != "" {
				images = append(images, strings.TrimSpace(str(in.Shot["seedance_asset"])))
				continue
			}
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
	h := c.headers()
	path := "/v2/video_generation"
	if v == "aliyun" {
		path = "/services/aigc/video-generation/video-synthesis"
		if IsAliyunS2V(v, model) {
			path = "/services/aigc/image2video/video-synthesis"
		}
		h["X-DashScope-Async"] = "enable"
		h["X-DashScope-OssResourceResolve"] = "enable"
	}
	if v == "volcengine" {
		path = "/contents/generations/tasks"
	}
	d, e := c.json(ctx, "POST", path, VideoBodyMulti(in, images, audio), h)
	if e != nil {
		return Result{}, e
	}
	id := str(d["task_id"])
	if v == "aliyun" {
		id = str(obj(d["output"])["task_id"])
	}
	if v == "volcengine" {
		id = str(d["id"])
	}
	if id == "" {
		id = str(obj(d["task"])["id"])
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
	if stage == "enroll" {
		return c.pollVoice(ctx, id)
	}
	v := NormalizeVendor(c.Provider)
	path := "/tasks/" + url.PathEscape(id)
	if v == "minimax" {
		path = "/v2/query/video_generation/" + url.PathEscape(id)
	}
	if v == "volcengine" {
		path = "/contents/generations/tasks/" + url.PathEscape(id)
	}
	d, e := c.json(ctx, "GET", path, nil, nil)
	if e != nil {
		return Result{}, e
	}
	out := d
	if v == "minimax" && d["task"] != nil {
		out = obj(d["task"])
	}
	if v == "aliyun" {
		out = obj(d["output"])
	}
	st := strings.ToLower(str(out["status"]))
	if st == "" {
		st = strings.ToLower(str(out["task_status"]))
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
		} else {
			r.URL = str(out["video_url"])
			if r.URL == "" {
				r.URL = str(obj(out["results"])["video_url"])
			}
			if r.URL == "" {
				r.URL = str(obj(out["content"])["video_url"])
			}
			if r.URL == "" {
				r.URL = str(obj(out["content"])["url"])
			}
		}
		if r.URL == "" {
			return Result{}, fmt.Errorf("云端任务已完成但没有产物地址；可再次查询已有任务")
		}
	}
	return r, nil
}
func decodeAudio(data string) ([]byte, error) {
	b, e := base64.StdEncoding.DecodeString(data)
	if e != nil || len(b) == 0 {
		return nil, &Error{Message: "音频响应不完整"}
	}
	return b, nil
}
