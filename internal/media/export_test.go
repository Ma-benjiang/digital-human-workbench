package media

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExportPreservesVoiceAndPadsSilence(t *testing.T) {
	status := New(t.TempDir()).Detect()
	if !status.Available {
		t.Skip("local FFmpeg unavailable")
	}
	ff := status.Path
	dir := filepath.Join(t.TempDir(), "中文 空格 ' 路径")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	video, voice := filepath.Join(dir, "原片.mp4"), filepath.Join(dir, "本人.wav")
	run := func(args ...string) []byte {
		t.Helper()
		out, e := exec.Command(ff, args...).CombinedOutput()
		if e != nil {
			t.Fatalf("FFmpeg: %v %s", e, out)
		}
		return out
	}
	run("-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=180x320:r=5:d=15", "-f", "lavfi", "-i", "sine=frequency=880:duration=15", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", video)
	run("-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=12", "-ar", "24000", "-y", voice)
	for _, subs := range []bool{false, true} {
		destination := filepath.Join(dir, map[bool]string{false: "成片.mp4", true: "字幕.mp4"}[subs])
		if e := Export(context.Background(), ff, video, voice, destination, "这是一条普通口播。", subs); e != nil {
			t.Fatal(e)
		}
		wav := filepath.Join(dir, "验证.wav")
		run("-v", "error", "-i", destination, "-vn", "-ar", "8000", "-ac", "1", "-y", wav)
		duration, e := AudioSeconds(wav)
		if e != nil || math.Abs(duration-15) > 0.1 {
			t.Fatalf("duration %.3f %v", duration, e)
		}
		data := run("-v", "error", "-ss", "1", "-i", destination, "-t", "1", "-vn", "-ar", "8000", "-ac", "1", "-f", "s16le", "pipe:1")
		energy := func(freq float64) float64 {
			var x, y float64
			for i := 0; i+1 < len(data); i += 2 {
				v := float64(int16(binary.LittleEndian.Uint16(data[i:])))
				phase := 2 * math.Pi * freq * float64(i/2) / 8000
				x += v * math.Sin(phase)
				y += v * math.Cos(phase)
			}
			return x*x + y*y
		}
		if energy(440) < energy(880)*100 {
			t.Fatal("export did not use original voice")
		}
		data = run("-v", "error", "-ss", "13", "-i", destination, "-t", "1", "-vn", "-ar", "8000", "-ac", "1", "-f", "s16le", "pipe:1")
		var maxSample int
		for i := 0; i+1 < len(data); i += 2 {
			v := int(int16(binary.LittleEndian.Uint16(data[i:])))
			maxSample = max(maxSample, int(math.Abs(float64(v))))
		}
		if maxSample > 10 {
			t.Fatalf("padded tail is not silent: %d", maxSample)
		}
	}
}

func TestExportAdaptiveDurationAndRejectsShortVideo(t *testing.T) {
	status := New(t.TempDir()).Detect()
	if !status.Available {
		t.Skip("local FFmpeg unavailable")
	}
	ff := status.Path
	dir := t.TempDir()
	run := func(args ...string) []byte {
		t.Helper()
		out, e := exec.Command(ff, args...).CombinedOutput()
		if e != nil {
			t.Fatalf("FFmpeg: %v %s", e, out)
		}
		return out
	}

	video9 := filepath.Join(dir, "v9.mp4")
	video4 := filepath.Join(dir, "v4.mp4")
	voice8 := filepath.Join(dir, "a8.wav")
	run("-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=180x320:r=5:d=9", "-f", "lavfi", "-i", "sine=frequency=880:duration=9", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", video9)
	run("-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=180x320:r=5:d=4", "-f", "lavfi", "-i", "sine=frequency=880:duration=4", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", video4)
	run("-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=8", "-ar", "24000", "-y", voice8)

	out9 := filepath.Join(dir, "out9.mp4")
	if err := Export(context.Background(), ff, video9, voice8, out9, "适配时长测试。", true); err != nil {
		t.Fatalf("adaptive 9s export failed: %v", err)
	}
	wav := filepath.Join(dir, "check9.wav")
	run("-v", "error", "-i", out9, "-vn", "-ar", "8000", "-ac", "1", "-y", wav)
	duration, err := AudioSeconds(wav)
	if err != nil || math.Abs(duration-9) > 0.25 {
		t.Fatalf("expected ~9s export, got %.3f err=%v", duration, err)
	}

	out4 := filepath.Join(dir, "out4.mp4")
	if err := Export(context.Background(), ff, video4, voice8, out4, "太短", false); err == nil {
		t.Fatal("expected short 4s video vs 8s audio to fail export")
	}
}

func TestExportWithKeepVideoAudioMode(t *testing.T) {
	status := New(t.TempDir()).Detect()
	if !status.Available {
		t.Skip("local FFmpeg unavailable")
	}
	ff := status.Path
	dir := t.TempDir()
	run := func(args ...string) []byte {
		t.Helper()
		out, e := exec.Command(ff, args...).CombinedOutput()
		if e != nil {
			t.Fatalf("FFmpeg: %v %s", e, out)
		}
		return out
	}

	video6 := filepath.Join(dir, "v6.mp4")
	video3 := filepath.Join(dir, "v3.mp4")
	voice5 := filepath.Join(dir, "a5.wav")
	run("-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=180x320:r=5:d=6", "-f", "lavfi", "-i", "sine=frequency=880:duration=6", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", video6)
	run("-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=180x320:r=5:d=3", "-f", "lavfi", "-i", "sine=frequency=880:duration=3", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", video3)
	run("-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=5", "-ar", "24000", "-y", voice5)

	outKeep := filepath.Join(dir, "keep.mp4")
	if err := ExportWithAudioMode(context.Background(), ff, video6, voice5, outKeep, "保留视频原轨测试。", false, true); err != nil {
		t.Fatalf("keepVideoAudio export failed: %v", err)
	}
	data := run("-v", "error", "-ss", "1", "-i", outKeep, "-t", "1", "-vn", "-ar", "8000", "-ac", "1", "-f", "s16le", "pipe:1")
	energy := func(freq float64) float64 {
		var x, y float64
		for i := 0; i+1 < len(data); i += 2 {
			v := float64(int16(binary.LittleEndian.Uint16(data[i:])))
			phase := 2 * math.Pi * freq * float64(i/2) / 8000
			x += v * math.Sin(phase)
			y += v * math.Cos(phase)
		}
		return x*x + y*y
	}
	if energy(880) < energy(440)*100 {
		t.Fatal("keepVideoAudio mode overwrote video audio track with voice WAV")
	}

	outShort := filepath.Join(dir, "short.mp4")
	if err := ExportWithAudioMode(context.Background(), ff, video3, voice5, outShort, "太短", false, true); err == nil {
		t.Fatal("expected short 3s video vs 5s audio to still fail validation in keepVideoAudio mode")
	}
}

func TestExportWithMixModeAndSilentVideoFallback(t *testing.T) {
	status := New(t.TempDir()).Detect()
	if !status.Available {
		t.Skip("local FFmpeg unavailable")
	}
	ff := status.Path
	dir := t.TempDir()
	run := func(args ...string) []byte {
		t.Helper()
		out, e := exec.Command(ff, args...).CombinedOutput()
		if e != nil {
			t.Fatalf("FFmpeg: %v %s", e, out)
		}
		return out
	}

	videoAmb := filepath.Join(dir, "amb.mp4")
	videoSilent := filepath.Join(dir, "silent.mp4")
	voice5 := filepath.Join(dir, "voice5.wav")
	run("-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=180x320:r=5:d=6", "-f", "lavfi", "-i", "sine=frequency=880:duration=6", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-y", videoAmb)
	run("-v", "error", "-f", "lavfi", "-i", "color=c=green:s=180x320:r=5:d=6", "-an", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", videoSilent)
	run("-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=5", "-ar", "24000", "-y", voice5)

	energyAt := func(mp4 string, freq float64) float64 {
		data := run("-v", "error", "-ss", "1", "-i", mp4, "-t", "1", "-vn", "-ar", "8000", "-ac", "1", "-f", "s16le", "pipe:1")
		var x, y float64
		for i := 0; i+1 < len(data); i += 2 {
			v := float64(int16(binary.LittleEndian.Uint16(data[i:])))
			phase := 2 * math.Pi * freq * float64(i/2) / 8000
			x += v * math.Sin(phase)
			y += v * math.Cos(phase)
		}
		return x*x + y*y
	}

	// 1. Both subtitles=false and subtitles=true succeed and mix 440Hz voiceover (1.0) + attenuated 880Hz ambient (0.25).
	for _, subs := range []bool{false, true} {
		outMix := filepath.Join(dir, map[bool]string{false: "mix.mp4", true: "mix-sub.mp4"}[subs])
		if err := ExportWithMode(context.Background(), ff, videoAmb, voice5, outMix, "旁白混音测试。", subs, AudioModeMix); err != nil {
			t.Fatalf("AudioModeMix (subs=%v) failed: %v", subs, err)
		}
		eVoice := energyAt(outMix, 440)
		eAmb := energyAt(outMix, 880)
		eNoise := energyAt(outMix, 1200)
		if eVoice <= eAmb*4 {
			t.Fatalf("voice (440Hz=%.0f) did not clearly dominate attenuated ambient (880Hz=%.0f)", eVoice, eAmb)
		}
		if eAmb <= eNoise*10 {
			t.Fatalf("ambient (880Hz=%.0f) appears muted relative to noise floor (1200Hz=%.0f)", eAmb, eNoise)
		}
	}

	// 2. Silent (no-audio-stream) video cleanly falls back to voiceover track without failing.
	outFallback := filepath.Join(dir, "silent-fallback.mp4")
	if err := ExportWithMode(context.Background(), ff, videoSilent, voice5, outFallback, "无原音轨兜底。", false, AudioModeMix); err != nil {
		t.Fatalf("silent video AudioModeMix fallback failed: %v", err)
	}
	if eVoice := energyAt(outFallback, 440); eVoice <= energyAt(outFallback, 1200)*100 {
		t.Fatalf("fallback MP4 missing voiceover track: voice=%.0f", eVoice)
	}
}
