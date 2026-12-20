package providers

import (
	"fmt"
	"image"
	"os"
	"strings"
)

// https://help.aliyun.com/zh/model-studio/happywan-video-generation-api-reference
func IsHappyWan(vendor, model string) bool {
	if vendor != "aliyun" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(model)) {
	case "happywan", "happywan-prime":
		return true
	}
	return false
}

func validateHappyWanBroll(in Input) error {
	images := in.Images
	for i, path := range images {
		if err := validateReference(path, 30); err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return invalid("请重新选择可读取的参考图")
		}
		cfg, _, err := image.DecodeConfig(file)
		file.Close()
		if err != nil || min(cfg.Width, cfg.Height) < 240 || max(cfg.Width, cfg.Height) > 8000 || max(cfg.Width, cfg.Height) > 8*min(cfg.Width, cfg.Height) {
			return invalid(fmt.Sprintf("HappyWan 图 %d 不符合要求：请使用单边 240–8000 像素、长短边之比不超过 8 的 JPG、PNG 或 WebP", i+1))
		}
	}
	return nil
}

func singleProduct(in Input) bool {
	return in.Mode == ModeVoiceoverBroll && in.Shot["single_product"] == true
}

// Send small inputs directly with the request. Avoid building a huge JSON
// body for larger shoots; those use the existing temporary OSS uploader.
func useInlineReferences(images []string, audio string, includeAudio bool) bool {
	files := images
	if includeAudio {
		files = append(append([]string{}, images...), audio)
	}
	var size int64
	for _, path := range files {
		stat, err := os.Stat(path)
		if err != nil {
			return false
		}
		size += stat.Size()
	}
	return size <= 5<<20
}
