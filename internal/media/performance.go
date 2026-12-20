package media

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// PerformanceAssessment ranks technically valid takes from 0 to 100.
// It measures the media signals, not the speaker or the content.
type PerformanceAssessment struct {
	Score   int
	Reasons []string
}

// AssessPerformance compares a local take with an optional reference voice.
// A missing or invalid reference duration disables only the length comparison.
func AssessPerformance(ctx context.Context, ffmpeg, path string, voiceSeconds float64) (PerformanceAssessment, error) {
	info, err := InspectDelivery(ctx, ffmpeg, path)
	if err != nil {
		return PerformanceAssessment{}, err
	}
	held, jumps, err := performanceMotion(ctx, ffmpeg, path, info.VideoSeconds)
	if err != nil {
		return PerformanceAssessment{}, err
	}

	result := PerformanceAssessment{Score: 100}
	deduct := func(points int, reason string) {
		result.Score = max(0, result.Score-points)
		result.Reasons = append(result.Reasons, reason)
	}
	seconds := info.VideoSeconds
	if held > 0 {
		deduct(10+int(math.Round(45*held/seconds)),
			fmt.Sprintf("画面有较长时间近乎静止，累计 %.1f 秒", held))
	}
	// Allow isolated cuts, including the two edges of a single insert.
	if jumps >= 3 && float64(jumps)/seconds > 0.5 {
		deduct(min(30, 5+int(10*float64(jumps)/seconds)),
			fmt.Sprintf("%.1f 秒内出现 %d 次画面突变，切换较频繁", seconds, jumps))
	}
	if voiceSeconds > 0 && !math.IsInf(voiceSeconds, 0) {
		delta := seconds - voiceSeconds
		// Allow small lead-ins, pauses and rounding, but not a long tail.
		tolerance := min(1.0, max(0.4, 0.05*voiceSeconds))
		if math.Abs(delta) > tolerance {
			points := 8 + int(math.Min(22, 60*math.Abs(delta)/voiceSeconds))
			if delta < 0 {
				deduct(points, fmt.Sprintf("视频比参考语音短 %.1f 秒，请检查结尾是否完整", -delta))
			} else {
				deduct(points, fmt.Sprintf("视频比参考语音长 %.1f 秒，请检查片尾是否拖长", delta))
			}
		}
	}
	switch {
	case info.PeakDB < -30:
		deduct(15, fmt.Sprintf("音频峰值仅 %.1f dBFS，音量可能偏低", info.PeakDB))
	case info.PeakDB >= -0.1:
		deduct(8, fmt.Sprintf("音频峰值为 %.1f dBFS，接近或达到满幅，请留意失真", info.PeakDB))
	}
	if len(result.Reasons) == 0 {
		result.Reasons = []string{"音画时长一致，未检测到长时间静止、频繁突变或音频峰值异常"}
	}
	return result, nil
}

// ReviewMarkers reports starts even for short pauses. Use the same visual
// thresholds, but keep the ends of long holds to measure their total duration.
func performanceMotion(ctx context.Context, ffmpeg, path string, seconds float64) (float64, int, error) {
	// Direct writes keep start/end events in order across metadata filters.
	const filter = "setpts=PTS-STARTPTS,scale=192:-2,freezedetect=n=-50dB:d=1,scdet=t=12," +
		"metadata=mode=print:key=lavfi.freezedetect.freeze_start:file=-:direct=1," +
		"metadata=mode=print:key=lavfi.freezedetect.freeze_end:file=-:direct=1," +
		"metadata=mode=print:key=lavfi.scd.time:file=-:direct=1"
	cmd := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-nostdin", "-loglevel", "error", "-xerror",
		"-protocol_whitelist", "file", "-i", path, "-map", "0:V:0", "-vf", filter, "-f", "null", "-")
	var logs bytes.Buffer
	cmd.Stderr = &logs
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return 0, 0, ctx.Err()
	}
	if err != nil {
		return 0, 0, fmt.Errorf("无法检测画面静止和突变：%w %s", err, tail(logs.String(), 240))
	}
	var held float64
	var jumps int
	start := -1.0
	for line := range bytes.Lines(out) {
		key, value, ok := strings.Cut(strings.TrimSpace(string(line)), "=")
		if !ok {
			continue
		}
		t, err := strconv.ParseFloat(value, 64)
		if err != nil || math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
			continue
		}
		switch key {
		case "lavfi.freezedetect.freeze_start":
			start = t
		case "lavfi.freezedetect.freeze_end":
			if start >= 0 {
				held += max(0, t-start)
				start = -1
			}
		case "lavfi.scd.time":
			jumps++
		}
	}
	// A hold that continues through EOF never emits freeze_end.
	if start >= 0 {
		held += max(0, seconds-start)
	}
	return min(held, seconds), jumps, nil
}
