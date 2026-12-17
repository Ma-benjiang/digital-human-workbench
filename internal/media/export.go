package media

import (
	"bytes"
	"context"
	"fmt"
	"koubo.workbench/internal/fsutil"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// AudioMode controls how voiceover and native video audio are combined during export.
type AudioMode string

const (
	AudioModeReplaceVoice AudioMode = "voice"
	AudioModeKeepVideo    AudioMode = "video"
	AudioModeMix          AudioMode = "mix"
)

var (
	durationRe    = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+\.\d+)`)
	audioStreamRe = regexp.MustCompile(`(?m)^\s*Stream #.*Audio:`)
)

func probeDuration(ctx context.Context, ffmpeg, file string) (float64, error) {
	probe := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-i", file)
	var info bytes.Buffer
	probe.Stderr = &info
	_ = probe.Run()
	m := durationRe.FindStringSubmatch(info.String())
	if len(m) != 4 {
		return 0, fmt.Errorf("无法确认媒体时长：%s", filepath.Base(file))
	}
	h, _ := strconv.ParseFloat(m[1], 64)
	mins, _ := strconv.ParseFloat(m[2], 64)
	s, _ := strconv.ParseFloat(m[3], 64)
	return h*3600 + mins*60 + s, nil
}

func probeHasAudio(ctx context.Context, ffmpeg, file string) bool {
	probe := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-i", file)
	var info bytes.Buffer
	probe.Stderr = &info
	_ = probe.Run()
	return audioStreamRe.Match(info.Bytes())
}

func formatASSTime(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	cs := int(math.Round(seconds * 100))
	h := cs / 360000
	cs %= 360000
	m := cs / 6000
	cs %= 6000
	s := cs / 100
	rem := cs % 100
	return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, rem)
}

// Export keeps the approved voice at its original speed and pads silence to match the video duration.
func Export(ctx context.Context, ffmpeg, video, audio, destination, text string, subtitles bool) error {
	return ExportWithMode(ctx, ffmpeg, video, audio, destination, text, subtitles, AudioModeReplaceVoice)
}

// ExportWithAudioMode exports the final MP4 either replacing audio with the clean dubbed track
// or preserving the video model's lip-synced audio track to prevent A/V drift.
func ExportWithAudioMode(ctx context.Context, ffmpeg, video, audio, destination, text string, subtitles, keepVideoAudio bool) error {
	mode := AudioModeReplaceVoice
	if keepVideoAudio {
		mode = AudioModeKeepVideo
	}
	return ExportWithMode(ctx, ffmpeg, video, audio, destination, text, subtitles, mode)
}

// ExportWithMode exports the final MP4 combining video and voiceover using the selected AudioMode
// (replacing with clean voiceover, keeping native video audio, or mixing voiceover over attenuated ambient/BGM).
func ExportWithMode(ctx context.Context, ffmpeg, video, audio, destination, text string, subtitles bool, mode AudioMode) error {
	if _, e := Check(ffmpeg); e != nil {
		return e
	}
	if e := os.MkdirAll(filepath.Dir(destination), 0700); e != nil {
		return e
	}
	dir, e := os.MkdirTemp(filepath.Dir(destination), ".export-*")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	video, e = filepath.Abs(video)
	if e != nil {
		return e
	}
	if mode != AudioModeKeepVideo && strings.TrimSpace(audio) == "" {
		return fmt.Errorf("配音文件路径为空")
	}
	if strings.TrimSpace(audio) != "" {
		audio, e = filepath.Abs(audio)
		if e != nil {
			return e
		}
	}
	// Reject an abnormally short source or one significantly shorter than the voice track.
	videoSec, e := probeDuration(ctx, ffmpeg, video)
	if e != nil {
		return fmt.Errorf("无法确认原始视频时长")
	}
	if videoSec < 1.5 {
		return fmt.Errorf("原始视频只有 %.2f 秒，须重新审核或生成", videoSec)
	}
	if audio != "" {
		audioSec, audioErr := probeDuration(ctx, ffmpeg, audio)
		if audioErr != nil {
			audioSec, _ = AudioSeconds(audio)
		}
		if audioSec > 0 && videoSec+0.5 < audioSec {
			return fmt.Errorf("原始视频只有 %.2f 秒，短于配音 %.2f 秒，须重新审核或生成", videoSec, audioSec)
		}
	}
	durArg := fmt.Sprintf("%.3f", videoSec)
	args := []string{"-hide_banner", "-nostdin", "-y", "-i", video}
	switch {
	case mode == AudioModeKeepVideo:
		args = append(args, "-map", "0:v:0", "-map", "0:a:0?")
	case mode == AudioModeMix && probeHasAudio(ctx, ffmpeg, video):
		filter := fmt.Sprintf("[0:a:0]volume=0.25,apad=whole_dur=%s[bg];[1:a:0]volume=1.0,apad=whole_dur=%s[vo];[vo][bg]amix=inputs=2:duration=first:dropout_transition=0:normalize=0,alimiter=limit=0.95[aout]", durArg, durArg)
		args = append(args, "-i", audio, "-filter_complex", filter, "-map", "0:v:0", "-map", "[aout]")
	default:
		args = append(args, "-i", audio, "-map", "0:v:0", "-map", "1:a:0", "-af", "apad=whole_dur="+durArg)
	}
	args = append(args, "-t", durArg, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "192k", "-movflags", "+faststart")
	if subtitles {
		// One caption for the complete take. No invented word timestamps.
		caption := strings.NewReplacer("\\", "\\\\", "{", "\\{", "}", "\\}", "\r", "", "\n", "\\N").Replace(text)
		ass := "[Script Info]\nScriptType: v4.00+\nPlayResX: 720\nPlayResY: 1280\nWrapStyle: 0\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Arial,34,&H00FFFFFF,&H00FFFFFF,&H00101010,&H80000000,0,0,0,0,100,100,0,0,1,2,0,2,36,36,90,1\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.00," + formatASSTime(videoSec) + ",Default,,0,0,0,," + caption + "\n"
		if e = os.WriteFile(filepath.Join(dir, "caption.ass"), []byte(ass), 0600); e != nil {
			return e
		}
		args = append(args, "-vf", "ass=caption.ass")
	}
	args = append(args, "output.mp4")
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	cmd.Dir = dir
	var logs bytes.Buffer
	cmd.Stderr = &logs
	if e = cmd.Run(); e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("导出失败，请确认 FFmpeg 支持 H.264、AAC%s：%s", map[bool]string{true: " 和 ASS 字幕", false: ""}[subtitles], tail(logs.String(), 700))
	}
	return fsutil.Replace(filepath.Join(dir, "output.mp4"), destination)
}
func tail(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}
