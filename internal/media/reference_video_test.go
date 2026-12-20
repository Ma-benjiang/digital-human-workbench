package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectReferenceVideo(t *testing.T) {
	ff, run := testFFmpeg(t)
	dir := t.TempDir()
	video := filepath.Join(dir, "private 演示.MP4")
	run("-f", "lavfi", "-i", "testsrc2=s=256x320:r=24:d=2", "-c:v", "libx264", "-an", video)
	if _, err := InspectReferenceVideo(context.Background(), ff, video, "aliyun", "happywan", true); err == nil || !strings.Contains(err.Error(), "9:16") {
		t.Fatalf("allowed non-portrait original for adaptive output: %v", err)
	}
	withSound := func(name, codec, duration string) string {
		t.Helper()
		dst := filepath.Join(dir, "private-"+name)
		run("-i", video, "-f", "lavfi", "-i", "sine=frequency=330:d="+duration,
			"-c:v", "copy", "-c:a", codec, "-metadata", "title=private-metadata", dst)
		return dst
	}
	aac := withSound("aac.mp4", "aac", "2")
	pcm := withSound("pcm.mov", "pcm_s16le", "2")
	longAudio := withSound("long.mp4", "aac", "16")
	mixed := filepath.Join(dir, "private-mixed.mov")
	run("-i", aac, "-i", pcm, "-map", "0:v", "-map", "0:a", "-map", "1:a", "-c", "copy", mixed)
	unsupported := filepath.Join(dir, "private-mpeg4.mp4")
	run("-i", video, "-c:v", "mpeg4", unsupported)
	fractional := filepath.Join(dir, "private-ntsc.mp4")
	run("-f", "lavfi", "-i", "color=s=256x256:r=24000/1001:d=2", "-c:v", "libx264", fractional)
	short := filepath.Join(dir, "private-short.mp4")
	run("-f", "lavfi", "-i", "color=s=256x256:r=16:d=1", "-f", "lavfi", "-i", "sine=d=2",
		"-c:v", "libx264", "-c:a", "aac", short)
	renamed := filepath.Join(dir, "private-renamed.mp4")
	if err := os.Link(pcm, renamed); err != nil {
		t.Fatal(err)
	}
	corrupt := filepath.Join(dir, "private-corrupt.mp4")
	original, err := os.ReadFile(aac)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corrupt, original[:len(original)/2], 0600); err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(dir, "private-report.log")
	t.Setenv("FFREPORT", "file="+report)
	for _, tc := range []struct {
		name, path, vendor, model string
		want                      float64
	}{
		{"silent", video, "aliyun", "happywan", 2},
		{"aac", aac, "minimax", "MiniMax-H3-Max", 2},
		{"pcm mov", pcm, "aliyun", "happywan-prime", 2},
		{"pcm forbidden", pcm, "aliyun", "wan3.0-video", 0},
		{"second audio track", mixed, "aliyun", "wan3.0-video", 0},
		{"mov forbidden", pcm, "minimax", "MiniMax-H3", 0},
		{"renamed mov", renamed, "minimax", "MiniMax-H3", 0},
		{"wrong codec", unsupported, "aliyun", "happywan", 0},
		{"fractional fps", fractional, "minimax", "MiniMax-H3-Lite", 2.002},
		{"under 24 fps", fractional, "aliyun", "happywan", 0},
		{"one second picture", short, "aliyun", "wan3.0-video-prime", 1},
		{"longer sound cannot mask short picture", short, "aliyun", "happywan", 0},
		{"audio exceeds duration limit", longAudio, "aliyun", "wan3.0-video", 0},
		{"damaged", corrupt, "aliyun", "happywan", 0},
		{"wrong vendor", video, "minimax", "happywan", 0},
		{"unsupported model", video, "aliyun", "wan2.2-s2v", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := InspectReferenceVideo(context.Background(), ff, tc.path, tc.vendor, tc.model, false)
			if (err != nil) != (tc.want == 0) || math.Abs(got-tc.want) > 1e-6 {
				t.Fatalf("want %g, got %g: %v", tc.want, got, err)
			}
			if err != nil && (strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), dir) ||
				strings.Contains(err.Error(), "Stream #") || strings.Contains(err.Error(), "moov atom")) {
				t.Fatal("input path, metadata or FFmpeg log leaked")
			}
		})
	}
	if after, err := os.ReadFile(aac); err != nil || !bytes.Equal(original, after) {
		t.Fatal("inspection changed the original")
	}
	if _, err := os.Stat(report); !os.IsNotExist(err) {
		t.Fatal("inspection wrote an FFmpeg report")
	}
	if _, err := InspectReferenceVideo(context.Background(), filepath.Join(dir, "private-ffmpeg"), video, "aliyun", "happywan", false); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("missing FFmpeg not handled privately")
	}
}

func TestInspectReferenceVideoHEVCAndMP3(t *testing.T) {
	ff, run := testFFmpeg(t)
	encoders := string(run("-encoders"))
	if !strings.Contains(encoders, "libx265") || !strings.Contains(encoders, "libmp3lame") {
		t.Skip("local FFmpeg lacks test encoders")
	}
	path := filepath.Join(t.TempDir(), "example.mov")
	run("-f", "lavfi", "-i", "color=s=256x256:r=30:d=2", "-f", "lavfi", "-i", "sine=d=2",
		"-c:v", "libx265", "-preset", "ultrafast", "-x265-params", "pools=1", "-tag:v", "hvc1", "-c:a", "libmp3lame", path)
	if got, err := InspectReferenceVideo(context.Background(), ff, path, "aliyun", "wan3.0-video", false); err != nil || got != 2 {
		t.Fatalf("HEVC + MP3: %g, %v", got, err)
	}
}

func TestReferenceVideoLocalFilesOnly(t *testing.T) {
	dir := t.TempDir()
	playlist := filepath.Join(dir, "private.mp4")
	if err := os.WriteFile(playlist, []byte("#EXTM3U\n#EXTINF:3,\nhttps://private.invalid/segment.ts\n"), 0600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(dir, "private-empty.mp4")
	if err := os.WriteFile(empty, nil, 0600); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "private-dir.mp4")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", empty, folder, playlist, "file:" + playlist, "https://private.invalid/video.mp4",
		"//private/share/video.mp4", `\\private\share\video.mp4`, "concat:private.mp4", "private.m3u8", "private-missing.mp4"} {
		if _, err := InspectReferenceVideo(context.Background(), "", path, "aliyun", "happywan", false); err == nil ||
			strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "FFmpeg") {
			t.Fatalf("expected private rejection before FFmpeg, got %v", err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := InspectReferenceVideo(ctx, "", playlist, "aliyun", "happywan", false); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	for _, tc := range []struct {
		vendor, model string
		mb            int64
	}{
		{"minimax", "MiniMax-H3", 50}, {"aliyun", "wan3.0-video", 100}, {"aliyun", "happywan", 200},
	} {
		if err := os.Truncate(empty, (tc.mb<<20)+1); err != nil {
			t.Fatal(err)
		}
		if _, err := InspectReferenceVideo(context.Background(), "", empty, tc.vendor, tc.model, false); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%d MB", tc.mb)) {
			t.Fatalf("expected size rejection, got %v", err)
		}
	}
}

func TestReferenceVideoFrameLimits(t *testing.T) {
	for _, tc := range []struct {
		model                    string
		width, height, fps, secs int
		ok                       bool
	}{
		{"happywan", 240, 1920, 24, 2, true},
		{"happywan", 4096, 512, 60, 45, true},
		{"happywan", 4097, 1024, 24, 2, false},
		{"happywan", 240, 1921, 24, 2, false},
		{"happywan", 256, 256, 61, 2, false},
		{"happywan", 256, 256, 24, 46, false},
		{"wan3.0-video", 240, 240, 16, 1, true},
		{"wan3.0-video", 240, 240, 120, 15, true},
		{"wan3.0-video", 240, 240, 15, 1, false},
		{"wan3.0-video", 239, 240, 16, 1, false},
		{"wan3.0-video", 240, 240, 16, 16, false},
		{"MiniMax-H3", 256, 640, 24, 2, true},
		{"MiniMax-H3", 5760, 2304, 60, 15, true},
		{"MiniMax-H3", 641, 256, 24, 2, false},
		{"MiniMax-H3", 256, 255, 24, 2, false},
		{"MiniMax-H3", 256, 256, 23, 2, false},
		{"MiniMax-H3", 256, 256, 61, 2, false},
		{"MiniMax-H3", 256, 256, 24, 1, false},
	} {
		vendor := "aliyun"
		if tc.model == "MiniMax-H3" {
			vendor = "minimax"
		}
		limits, err := referenceVideoLimits(vendor, tc.model)
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		fmt.Fprintf(&out, "#dimensions 0: %dx%d\n#tb 0: 1/%d\n", tc.width, tc.height, tc.fps)
		for i := range tc.secs * tc.fps {
			fmt.Fprintf(&out, "0, %d, %d, 1, 416, 0x00000000\n", i, i)
		}
		if got, err := limits.checkFrames(out.Bytes(), false); (err == nil) != tc.ok || tc.ok && got != float64(tc.secs) {
			t.Errorf("%+v: %g, %v", tc, got, err)
		}
	}
}
