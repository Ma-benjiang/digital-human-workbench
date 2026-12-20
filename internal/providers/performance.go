package providers

import (
	"fmt"
	"image"
	"os"
	"strings"
)

func IsWan3(vendor, model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	return vendor == "aliyun" && (model == "wan3.0-video" || model == "wan3.0-video-prime")
}

func IsPerformanceModel(vendor, model string) bool {
	if vendor == "minimax" {
		return h3Resolutions(strings.ToLower(strings.TrimSpace(model))) != nil
	}
	return IsHappyWan(vendor, model) || IsWan3(vendor, model)
}

// PerformanceLimit is the longest talking-head clip the model can emit.
func PerformanceLimit(vendor, model string, native bool) int {
	if IsHappyWan(vendor, model) {
		return 45
	}
	if IsWan3(vendor, model) {
		return 30
	}
	return 15
}

// ReferenceAudioLimit is the longest sample that may be uploaded as a voice
// guide. Wan 3.0 can emit a longer clip than this sample.
func ReferenceAudioLimit(vendor, model string) int {
	if IsHappyWan(vendor, model) {
		return 45
	}
	return 15
}

func nativeSpeech(in Input) bool {
	return in.NativeSpeech && IsPerformanceModel(in.Provider, str(in.Config["model"]))
}

// Validate all local files before any uploads for a directed take.
func validatePerformance(in Input) error {
	model := str(in.Config["model"])
	if in.NativeSpeech && (!nativeSpeech(in) || in.Audio != "" || spokenLine(in.Shot) == "") {
		return invalid("原生演绎需要完整台词，不能同时传入参考录音")
	}
	limit := PerformanceLimit(in.Provider, model, in.NativeSpeech)
	if !in.NativeSpeech {
		limit = ReferenceAudioLimit(in.Provider, model)
	}
	if !(in.Seconds >= 2 && in.Seconds <= float64(limit)) {
		if in.NativeSpeech {
			return invalid(fmt.Sprintf("本次演绎需要 2–%d 秒，请调整台词或录音", limit))
		}
		return invalid(fmt.Sprintf("参考配音须为 2–%d 秒，请修改文案或重新配音", limit))
	}
	images := []string{in.Image}
	if len(in.Images) > 0 {
		if len(in.Images) != 2 || in.Images[0] != in.Image || in.Images[1] != in.Product {
			return invalid("请确认主播图和商品图顺序")
		}
		images = in.Images
	}
	var bytes int64
	for i, path := range images {
		mb, low, high, aspect := 30, 240, 8000, 8.0
		if IsWan3(in.Provider, model) {
			mb = 20
		}
		if in.Provider == "minimax" {
			low, high, aspect = 256, 5760, 2.5
		}
		if err := validateReference(path, mb); err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return invalid("无法打开参考图")
		}
		cfg, _, decodeErr := image.DecodeConfig(f)
		info, statErr := f.Stat()
		f.Close()
		if statErr != nil || decodeErr != nil || min(cfg.Width, cfg.Height) < low || max(cfg.Width, cfg.Height) > high || float64(max(cfg.Width, cfg.Height)) > aspect*float64(min(cfg.Width, cfg.Height)) {
			return invalid(fmt.Sprintf("参考图 %d 需要可读取的图片，单边 %d–%d 像素，长短边之比不超过 %g", i+1, low, high, aspect))
		}
		if in.Provider == "minimax" && in.Cinema == "frames" && in.Config["ratio"] == "9:16" && cfg.Width*16 != cfg.Height*9 {
			return invalid("MiniMax 指定开场和结尾会沿用原图比例，请使用 9:16 竖图，或切换为自然演绎")
		}
		bytes += info.Size()
	}
	if !in.NativeSpeech {
		if err := validateReference(in.Audio, 15); err != nil {
			return err
		}
		info, err := os.Stat(in.Audio)
		if err != nil {
			return invalid("请重新选择录音")
		}
		bytes += info.Size()
	}
	if in.Provider == "minimax" && bytes > 47<<20 {
		return invalid("图片与配音编码后接近请求上限，请压缩至合计 47 MB 以内")
	}
	return nil
}

func referenceRoles(in Input, vendor string) string {
	first, second := videoPictureTag(in, vendor, 1), videoPictureTag(in, vendor, 2)
	return fmt.Sprintf("%s 只参考主播身份、服饰和构图；%s 只参考商品，不引用背景或人物。已有商品就地保留，否则在身旁台面稳定陈列，保持实物尺度，不凭空拿起。", first, second)
}
