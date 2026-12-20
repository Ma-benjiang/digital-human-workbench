package media

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// DeliveryInfo describes the decoded master. FPS is the average frame rate;
// PeakDB is the highest sample level across all channels, in dBFS.
type DeliveryInfo struct {
	Width, Height                           int
	FPS, VideoSeconds, AudioSeconds, PeakDB float64
}

var (
	deliveryPeak       = regexp.MustCompile(`(?m)^\[Parsed_astats_[^]]+\] Peak level dB: (\S+)`)
	deliveryBlackStart = regexp.MustCompile(`(?m)^\[Parsed_metadata_[^]]+\] lavfi\.black_start=0(?:\.0+)?\r?$`)
)

// InspectDelivery checks the generated clip.
// Each stream is decoded once. framecrc gives us independent stream clocks;
// wrapped_avframe avoids copying or checksumming the actual video pixels.
func InspectDelivery(ctx context.Context, ffmpeg, path string) (DeliveryInfo, error) {
	// Only reject black from the first frame without a single transition
	// back to visible content. Use the pixel format's black level, not the
	// default 10% luma threshold, and require every pixel to be black.
	const video = "setpts=PTS-STARTPTS,blackdetect=pic_th=1:pix_th=0," +
		"metadata=mode=print:key=lavfi.black_start,metadata=mode=print:key=lavfi.black_end"
	const audio = "asetpts=N/SR/TB,astats=measure_perchannel=none:measure_overall=Peak_level"
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-nostdin", "-nostats", "-xerror",
		"-abort_on", "empty_output_stream", "-protocol_whitelist", "file", "-i", path,
		"-map", "0:V:0", "-map", "0:a:0", "-vf", video, "-af", audio,
		"-fps_mode:v", "passthrough", "-c:v", "wrapped_avframe", "-c:a", "pcm_s16le", "-f", "framecrc", "pipe:1")
	var logs bytes.Buffer
	cmd.Stderr = &logs
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return DeliveryInfo{}, ctx.Err()
	}
	if err != nil {
		return DeliveryInfo{}, fmt.Errorf("成片画面或音轨无法完整解码，请检查文件和 FFmpeg：%w %s", err, tail(logs.String(), 400))
	}
	info, err := deliveryTiming(out)
	if err != nil {
		return DeliveryInfo{}, err
	}
	log := logs.String()
	if deliveryBlackStart.MatchString(log) && !strings.Contains(log, "] lavfi.black_end=") {
		return DeliveryInfo{}, fmt.Errorf("成片画面全黑，请重新生成")
	}
	m := deliveryPeak.FindStringSubmatch(log)
	if m == nil {
		return DeliveryInfo{}, fmt.Errorf("无法检测成片音轨峰值，请检查 FFmpeg")
	}
	peak, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsNaN(peak) || math.IsInf(peak, 1) {
		return DeliveryInfo{}, fmt.Errorf("成片音轨峰值无效，请检查配音")
	}
	// A whole-track peak below -72 dBFS is at most ~8 counts in 16-bit
	// audio. This includes digital silence (-inf), but allows long pauses.
	if peak <= -72 {
		return DeliveryInfo{}, fmt.Errorf("成片音轨全静音或无有效声音，请重新生成")
	}
	info.PeakDB = peak
	return info, nil
}

func deliveryTiming(out []byte) (DeliveryInfo, error) {
	var info DeliveryInfo
	var num, den, rate, frames int
	var last [2]string
	for line := range bytes.Lines(out) {
		s := string(line)
		switch {
		case strings.HasPrefix(s, "#dimensions 0:"):
			fmt.Sscanf(s, "#dimensions 0: %dx%d", &info.Width, &info.Height)
		case strings.HasPrefix(s, "#tb 0:"):
			fmt.Sscanf(s, "#tb 0: %d/%d", &num, &den)
		case strings.HasPrefix(s, "#sample_rate 1:"):
			fmt.Sscanf(s, "#sample_rate 1: %d", &rate)
		case strings.HasPrefix(s, "0,"):
			frames++
			last[0] = s
		case strings.HasPrefix(s, "1,"):
			last[1] = s
		}
	}
	if info.Width <= 0 || info.Height <= 0 || num <= 0 || den <= 0 || rate <= 0 {
		return DeliveryInfo{}, fmt.Errorf("无法读取成片分辨率、帧率或采样率，请检查 FFmpeg")
	}
	// framecrc rows: stream, DTS, PTS, duration, size, checksum. Audio PTS
	// is based on decoded sample count, so timestamp gaps cannot mask cuts.
	var end [2]float64
	for i, row := range last {
		var stream, dts, pts, duration int64
		if _, err := fmt.Sscanf(row, "%d, %d, %d, %d,", &stream, &dts, &pts, &duration); err != nil || pts < 0 || duration <= 0 {
			return DeliveryInfo{}, fmt.Errorf("无法读取成片画面或音轨时长，请检查源文件")
		}
		end[i] = float64(pts) + float64(duration)
	}
	info.VideoSeconds = end[0] * float64(num) / float64(den)
	info.AudioSeconds = end[1] / float64(rate)
	info.FPS = float64(frames) / info.VideoSeconds
	if math.Abs(info.AudioSeconds-info.VideoSeconds) > 0.15 {
		return DeliveryInfo{}, fmt.Errorf("成片时长不符（画面 %.2f 秒、音轨 %.2f 秒），请检查原片和配音后重新生成", info.VideoSeconds, info.AudioSeconds)
	}
	return info, nil
}

func tail(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}
