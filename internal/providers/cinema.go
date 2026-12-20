package providers

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Client.Validate checks the shoot options, including local video size, before
// this step. Neither frame-driven speech nor video edits accept extra media.
func validateCinema(in Input) error {
	if !nativeSpeech(in) || in.Audio != "" || in.Reference != "" || in.Product != "" || in.Avatar != "" || len(in.Images) != 0 {
		return invalid("此拍摄方式只使用指定画面和原声，不能同时添加其他图片或录音")
	}
	model := str(in.Config["model"])
	happy := IsHappyWan(in.Provider, model)
	switch in.Cinema {
	case "frames":
		if in.Image == "" || in.ReferenceVideo != "" || in.ReferenceSeconds != 0 || spokenLine(in.Shot) == "" || in.Instruction != "" {
			return invalid("请提供主播首帧和完整台词，可选一张尾帧，不能同时添加原片或修改要求")
		}
		if in.Config["resolution"] == "4K" {
			return invalid("首帧和首尾帧拍摄不支持 4K，请降低分辨率")
		}
		// Reuse the two-image checks (including H3's combined size limit)
		// on a copy only. The tail is never sent as a product reference.
		check := in
		if in.LastFrame != "" {
			check.Product = in.LastFrame
			check.Images = []string{in.Image, in.LastFrame}
		}
		if err := validatePerformance(check); err != nil {
			return err
		}
	case "edit", "extend":
		if !happy && !IsWan3(in.Provider, model) {
			return invalid("原片修改和延长仅支持千问的 HappyWan 或万相 3")
		}
		if in.Image != "" || in.LastFrame != "" || spokenLine(in.Shot) != "" || strings.TrimSpace(in.Instruction) == "" {
			return invalid("请只提供一段原片和修改或延长要求，不要同时添加图片或台词")
		}
		if ext := strings.ToLower(filepath.Ext(in.ReferenceVideo)); ext != ".mp4" && ext != ".mov" {
			return invalid("请选择 MP4 或 MOV 格式的原片")
		}
		if happy {
			if !(in.ReferenceSeconds >= 2 && in.ReferenceSeconds <= 45) {
				return invalid("HappyWan 原片须为 2–45 秒")
			}
			if in.Cinema == "edit" && in.TargetSeconds > 0 {
				return invalid("HappyWan 修改原片只支持智能时长，请取消指定秒数")
			}
		} else if !(in.ReferenceSeconds >= 1 && in.ReferenceSeconds <= 15) {
			return invalid("万相 3 原片须为 1–15 秒")
		}
		// There is no dialogue to time. Never let a zero target silently
		// request VideoDuration's maximum billable extension.
		if in.Cinema == "extend" && in.TargetSeconds == 0 {
			return invalid("请选择智能时长或指定要向后延长的秒数")
		}
	default:
		return invalid("请重新选择拍摄方式")
	}
	low, high := ShootRange(in.Provider, model, in.ReferenceSeconds)
	smart := in.TargetSeconds == -1 && in.Provider == "aliyun"
	if d := in.TargetSeconds; d != 0 && !smart && (d < low || d > high) {
		if IsWan3(in.Provider, model) && in.ReferenceVideo != "" {
			return invalid(fmt.Sprintf("万相 3 原片与输出合计不能超过 30 秒，本次输出请选择 %d–%d 秒或智能时长", low, high))
		}
		return invalid(fmt.Sprintf("本次拍摄请指定 %d–%d 秒", low, high))
	}
	if in.Provider == "aliyun" {
		limit := 20000
		if happy {
			limit = 25000
		}
		if utf8.RuneCountInString(cinemaPrompt(in)) > limit {
			return invalid("拍摄要求过长，请精简后再生成，以免内容被截断")
		}
	}
	return nil
}

func cinemaPrompt(in Input) string {
	instruction := strings.TrimSpace(in.Instruction)
	switch in.Cinema {
	case "edit":
		return "修改视频1，保留未指定修改的画面和声音。修改要求：" + instruction
	case "extend":
		return "将视频1向后延长，从原片结尾继续，画面与声音自然衔接。续拍要求：" + instruction
	}
	var b strings.Builder
	b.WriteString("以首帧为起点，一镜到底，保持主播身份和面部特征一致。")
	if in.LastFrame != "" {
		b.WriteString("动作连续自然，随台词推进，结尾平稳过渡到指定尾帧。")
	}
	fmt.Fprintf(&b, "主播本人用自然普通话逐字说出完整台词：「%s」。单人原声，口型同步，不增删台词，不加字幕、音乐或旁白。演绎基调：%s。", spokenLine(in.Shot), styleFor(in.Shot).name)
	if motion := performanceMotion(in.Shot); motion != "" {
		fmt.Fprintf(&b, "动作要求：%s。", motion)
	}
	return b.String()
}

func cinemaBody(in Input, firstURL, lastURL, videoURL string) M {
	model := str(in.Config["model"])
	if !IsPerformanceModel(in.Provider, model) {
		return nil
	}
	prompt := cinemaPrompt(in)
	duration := in.TargetSeconds
	var media []M
	task := in.Cinema
	switch task {
	case "frames":
		if firstURL == "" || (in.LastFrame == "") != (lastURL == "") || videoURL != "" {
			return nil
		}
		duration = VideoDuration(in)
		task = "auto"
		media = []M{{"type": "first_frame", "url": firstURL}}
		if lastURL != "" {
			media = append(media, M{"type": "last_frame", "url": lastURL})
		}
	case "edit", "extend":
		if in.Provider != "aliyun" || videoURL == "" || firstURL != "" || lastURL != "" {
			return nil
		}
		if task == "edit" && (IsHappyWan(in.Provider, model) || in.TargetSeconds == 0) {
			duration = -1
		}
		if duration == 0 {
			return nil
		}
		media = []M{{"type": "reference_video", "url": videoURL}}
	default:
		return nil
	}
	if in.Provider == "minimax" {
		content := []M{{"type": "text", "text": prompt}}
		for _, frame := range media {
			content = append(content, M{"type": "image_url", "role": frame["type"], "image_url": M{"url": frame["url"]}})
		}
		body := M{"model": model, "content": content, "ratio": "adaptive", "resolution": in.Config["resolution"],
			"duration": duration, "generate_audio": true, "aigc_watermark": false}
		if strings.EqualFold(model, "MiniMax-H3-Max") {
			body["extra"] = M{"prompt_expansion_mode": "disabled"}
		}
		return body
	}
	ratio := in.Config["ratio"]
	if IsHappyWan(in.Provider, model) && (task == "edit" || task == "extend") {
		ratio = "adaptive"
	}
	params := M{"ratio": ratio, "resolution": in.Config["resolution"], "duration": duration, "audio": true, "watermark": false}
	if IsHappyWan(in.Provider, model) {
		params["reference_task_type"] = task
		params["output_format"] = "mp4"
	} else {
		params["prompt_extend"] = false
	}
	return M{"model": model, "input": M{"prompt": prompt, "media": media}, "parameters": params}
}
