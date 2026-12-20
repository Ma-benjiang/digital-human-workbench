package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type referenceLimits struct {
	mb, minSeconds, maxSeconds int
	minSide, maxSide           int
	maxRatio, minFPS, maxFPS   float64
	movPCM                     bool
}

func referenceVideoLimits(vendor, model string) (referenceLimits, error) {
	model = strings.ToLower(strings.TrimSpace(model))
	switch vendor {
	case "aliyun":
		switch model {
		case "happywan", "happywan-prime":
			return referenceLimits{200, 2, 45, 240, 4096, 8, 24, 60, true}, nil
		case "wan3.0-video", "wan3.0-video-prime":
			return referenceLimits{100, 1, 15, 240, 4096, 8, 16, 0, false}, nil
		}
	case "minimax":
		switch model {
		case "minimax-h3", "minimax-h3-lite", "minimax-h3-highspeed", "minimax-h3-max":
			return referenceLimits{50, 2, 15, 256, 5760, 2.5, 23.976, 60, false}, nil
		}
	}
	return referenceLimits{}, errors.New("当前模型不支持参考视频")
}

// InspectReferenceVideo decodes a local original without modifying it. The
// caller must obtain permission to upload the entire file, including audio.
func InspectReferenceVideo(ctx context.Context, ffmpeg, path, vendor, model string, requirePortrait bool) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	limits, err := referenceVideoLimits(vendor, model)
	if err != nil {
		return 0, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".mp4" && !(vendor == "aliyun" && ext == ".mov") {
		if vendor == "minimax" {
			return 0, errors.New("MiniMax H3 仅支持 MP4 参考视频")
		}
		return 0, errors.New("请选择 MP4 或 MOV 参考视频")
	}
	// Reject URLs, protocol wrappers, UNC paths and non-regular files before
	// opening anything. Pass an absolute filename to FFmpeg, never a URL.
	localErr := errors.New("请选择本机可读取的非空视频文件")
	if strings.HasPrefix(strings.ReplaceAll(path, `\`, "/"), "//") ||
		strings.Contains(strings.TrimPrefix(path, filepath.VolumeName(path)), ":") {
		return 0, localErr
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return 0, localErr
	}
	file, err := os.Lstat(path)
	if err != nil || !file.Mode().IsRegular() || file.Size() == 0 {
		return 0, localErr
	}
	if file.Size() > int64(limits.mb)<<20 {
		return 0, fmt.Errorf("参考视频不能超过 %d MB", limits.mb)
	}
	if !referenceContainer(path, ext, file.Size()) {
		return 0, errors.New("参考视频容器与文件格式不符，请选择有效的原片")
	}
	if ffmpeg == "" {
		return 0, errors.New("请先在设置中选择本机 FFmpeg")
	}
	codecs := "h264,hevc,aac,mp3,mp3float"
	audio := "AAC、MP3"
	if ext == ".mov" && limits.movPCM {
		codecs += ",pcm_u8,pcm_s8,pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,pcm_s32be,pcm_f32le,pcm_f32be,pcm_f64le,pcm_f64be,pcm_alaw,pcm_mulaw"
		audio += " 或 PCM"
	}
	// Force the MOV demuxer: even local playlists must not open other files.
	// Decode all audio tracks so a second unsupported track cannot slip by.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-hide_banner", "-nostats", "-xerror",
		"-abort_on", "empty_output_stream", "-protocol_whitelist", "file", "-f", "mov", "-enable_drefs", "0",
		"-codec_whitelist", codecs, "-max_pixels", strconv.Itoa(limits.maxSide*limits.maxSide),
		"-t", strconv.Itoa(limits.maxSeconds+1), "-i", path, "-map", "0:V", "-map", "0:a?",
		"-map_metadata", "-1", "-vf", "setpts=PTS-STARTPTS", "-fps_mode:v", "passthrough",
		"-c:v", "wrapped_avframe", "-c:a", "pcm_s16le", "-f", "framecrc", "pipe:1")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(s string) bool {
		key, _, _ := strings.Cut(s, "=")
		return strings.EqualFold(key, "FFREPORT")
	})
	var frames, logs referenceBuffer
	cmd.Stdout, cmd.Stderr = &frames, &logs
	err = cmd.Run()
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		return 0, fmt.Errorf("无法完整解码参考视频，请检查 FFmpeg 和原片（H.264/H.265，音频为 %s 或无音轨）", audio)
	}
	// Container duration also covers audio extending past the picture.
	m := durationRe.FindSubmatch(logs.buf.Bytes())
	if len(m) != 4 {
		return 0, errors.New("无法确认参考视频时长")
	}
	seconds, _ := strconv.ParseFloat(string(m[3]), 64)
	if string(m[1]) != "00" || string(m[2]) != "00" || seconds > float64(limits.maxSeconds) {
		return 0, limits.durationError()
	}
	return limits.checkFrames(frames.buf.Bytes(), requirePortrait)
}

// MP4, QuickTime and 3GP use the same demuxer. Check the actual file type
// box, not the extension or the demuxer's shared format name.
func referenceContainer(path, ext string, size int64) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var header [16]byte
	if _, err := io.ReadFull(f, header[:]); err != nil {
		return false
	}
	n := int64(binary.BigEndian.Uint32(header[:4]))
	if n < 16 || n > size || string(header[4:8]) != "ftyp" {
		return false
	}
	brand := string(header[8:12])
	if ext == ".mov" {
		return brand == "qt  "
	}
	switch brand {
	case "isom", "iso2", "iso3", "iso4", "iso5", "iso6", "iso7", "iso8", "iso9", "mp41", "mp42", "avc1", "M4V ", "MSNV", "dash":
		return true
	}
	return false
}

// Bound both metadata and per-frame output from untrusted files.
type referenceBuffer struct{ buf bytes.Buffer }

func (b *referenceBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 4<<20 {
		return 0, errors.New("参考视频信息过多")
	}
	return b.buf.Write(p)
}

func (l referenceLimits) durationError() error {
	return fmt.Errorf("参考视频时长需为 %d–%d 秒", l.minSeconds, l.maxSeconds)
}

// Like deliveryTiming, measure decoded frames, but audio here is optional
// and must not make a short picture appear long enough.
func (l referenceLimits) checkFrames(out []byte, requirePortrait bool) (float64, error) {
	var w, h, num, den, count int
	var last string
	for line := range bytes.Lines(out) {
		s := string(line)
		switch {
		case strings.HasPrefix(s, "#dimensions 0:"):
			fmt.Sscanf(s, "#dimensions 0: %dx%d", &w, &h)
		case strings.HasPrefix(s, "#dimensions "):
			return 0, errors.New("请选择只有一条画面轨道的参考视频")
		case strings.HasPrefix(s, "#tb 0:"):
			fmt.Sscanf(s, "#tb 0: %d/%d", &num, &den)
		case strings.HasPrefix(s, "0,"):
			count++
			last = s
		}
	}
	var stream, dts, pts, duration int64
	_, err := fmt.Sscanf(last, "%d, %d, %d, %d,", &stream, &dts, &pts, &duration)
	if err != nil || num <= 0 || den <= 0 || pts < 0 || duration <= 0 || w <= 0 || h <= 0 {
		return 0, errors.New("无法确认参考视频的画面参数")
	}
	seconds := (float64(pts) + float64(duration)) * float64(num) / float64(den)
	if seconds < float64(l.minSeconds) || seconds > float64(l.maxSeconds) {
		return 0, l.durationError()
	}
	if min(w, h) < l.minSide || max(w, h) > l.maxSide || float64(max(w, h)) > l.maxRatio*float64(min(w, h)) {
		return 0, fmt.Errorf("参考视频宽高均需为 %d–%d 像素，长短边之比不超过 %g", l.minSide, l.maxSide, l.maxRatio)
	}
	if requirePortrait && w*16 != h*9 {
		return 0, errors.New("HappyWan 修改和续拍会沿用原片比例，请选择 9:16 竖屏原片")
	}
	fps := float64(count) / seconds
	if l.maxFPS == 0 && fps < l.minFPS {
		return 0, fmt.Errorf("参考视频帧率需至少为 %g fps", l.minFPS)
	}
	if l.maxFPS > 0 && (fps < l.minFPS || fps > l.maxFPS) {
		return 0, fmt.Errorf("参考视频帧率需为 %g–%g fps", l.minFPS, l.maxFPS)
	}
	return seconds, nil
}

var durationRe = regexp.MustCompile(`(?m)^\s*Duration: (\d+):(\d+):(\d+\.\d+)`)
