package providers

import (
	_ "image/jpeg"
	_ "image/png"

	_ "golang.org/x/image/webp"
)

type framing struct {
	orientation, aliyun string
}

var frames = map[string]framing{
	"9:16": {"竖屏", "720*1280"},
	"16:9": {"横屏", "1280*720"},
	"1:1":  {"方形", "1024*1024"},
	"3:4":  {"竖屏", "864*1152"},
	"4:3":  {"横屏", "1152*864"},
}

func frameLabel(in Input) string {
	ratio := str(in.Config["ratio"])
	return ratio + " " + frames[ratio].orientation
}

// ImageSize resolves the actual provider parameter (aspect_ratio for MiniMax).
// Studio can use this same function for a preview without changing saved options.
func ImageSize(in Input) (string, error) {
	ratio := str(in.Config["ratio"])
	frame, ok := frames[ratio]
	if !ok {
		return "", invalid("不支持的生图画幅：" + ratio + "，请修改项目画幅")
	}
	switch in.Provider {
	case "minimax":
		return ratio, nil
	case "aliyun":
		return frame.aliyun, nil
	default:
		return "", unsupportedVendor()
	}
}
