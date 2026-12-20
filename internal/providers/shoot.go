package providers

import (
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Output duration is independent of the allowed length of an audio sample.
func ShootRange(vendor, model string, videoSeconds float64) (int, int) {
	if IsWan3(vendor, model) {
		return 2, 30 - int(math.Ceil(videoSeconds))
	}
	if IsHappyWan(vendor, model) {
		return 2, 45
	}
	if strings.EqualFold(model, "MiniMax-H3-Max") {
		return 5, 15
	}
	return 4, 15
}

func validateShootOptions(in Input) error {
	if in.Cinema == "" && in.TargetSeconds == 0 && in.ReferenceVideo == "" && in.LastFrame == "" && in.Instruction == "" {
		return nil
	}
	v, m := in.Provider, str(in.Config["model"])
	if in.Mode == ModeVoiceoverBroll && in.Cinema == "" && in.ReferenceVideo == "" && in.LastFrame == "" && in.Instruction == "" {
		low, high := ShootRange(v, m, 0)
		if in.TargetSeconds < low || in.TargetSeconds > high {
			return invalid("请调整旁白视频的成片时长")
		}
		return nil
	}
	if in.Mode != ModeTalkingHead || !IsPerformanceModel(v, m) {
		return invalid("当前制作方式不支持此拍摄选项")
	}
	if in.Cinema == "" && (in.LastFrame != "" || in.Instruction != "") {
		return invalid("请重新选择拍摄方式")
	}
	if in.ReferenceVideo != "" {
		size, minSec, maxSec := 50, 2., 15.
		if IsHappyWan(v, m) {
			size, maxSec = 200, 45
		} else if IsWan3(v, m) {
			size, minSec = 100, 1
		}
		if !(in.ReferenceSeconds >= minSec && in.ReferenceSeconds <= maxSec) {
			return invalid("请检查原片时长，或重新选择视频")
		}
		if err := validateReference(in.ReferenceVideo, size); err != nil {
			return err
		}
		if v == "minimax" {
			if !strings.EqualFold(filepath.Ext(in.ReferenceVideo), ".mp4") {
				return invalid("请选择 MP4 格式的动作示范")
			}
			paths := in.Images
			if len(paths) == 0 {
				paths = []string{in.Image}
			}
			var total int64
			for _, path := range append([]string{in.ReferenceVideo, in.Audio}, paths...) {
				if path == "" {
					continue
				}
				info, err := os.Stat(path)
				if err != nil {
					return invalid("请检查动作示范和参考素材")
				}
				total += info.Size()
			}
			if total > 47<<20 {
				return invalid("示范、图片与声音合计过大，请压缩到 47 MB 以内")
			}
		}
	}
	if in.Cinema == "edit" || in.Cinema == "extend" {
		return nil // These tasks have their own duration rules.
	}
	low, high := ShootRange(v, m, in.ReferenceSeconds)
	if in.TargetSeconds == -1 {
		if v != "aliyun" {
			return invalid("所选方式不支持智能时长")
		}
	} else if d := VideoDuration(in); d < low || d > high {
		return invalid("视频时长超出范围，请调整时长或缩短动作示范")
	}
	if in.TargetSeconds != 0 && spokenLine(in.Shot) == "" {
		return invalid("请先填写完整台词")
	}
	return nil
}

func shootBody(in Input, images []string, audio, video string) M {
	if in.Cinema != "" {
		var first, last string
		if len(images) > 0 {
			first = images[0]
		}
		if len(images) > 1 {
			last = images[1]
		}
		return cinemaBody(in, first, last, video)
	}
	body := VideoBodyMulti(in, images, audio)
	if body == nil || video == "" {
		return body
	}
	const direction = "只参考示范中自然连贯的动作节奏和表情变化。不要照搬人物身份、商品、场景、文字或声音。以指定台词与口型同步为先。"
	if in.Provider == "aliyun" {
		input := obj(body["input"])
		input["media"] = append(input["media"].([]M), M{"type": "reference_video", "url": video})
		input["prompt"] = "@视频1 是动作示范。" + direction + str(input["prompt"])
	} else {
		content := body["content"].([]M)
		content[0]["text"] = "<Video 1> 是动作示范。" + direction + str(content[0]["text"])
		body["content"] = append(content, M{"type": "video_url", "role": "reference_video", "video_url": M{"url": video}})
	}
	return body
}
