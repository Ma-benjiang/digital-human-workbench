package media

import (
	"context"
	"errors"
	"math"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectDelivery(t *testing.T) {
	ff, run := testFFmpeg(t)
	const tone = "sine=frequency=330:sample_rate=48000:d=1"
	for _, tc := range []struct{ name, picture, sound, failure string }{
		{"solid", "blue", tone, ""},
		{"low light", "0x040404", tone + ",volume=-40dB", ""},
		{"black product", "white,drawbox=color=black:w=94:h=126:t=fill", tone, ""},
		{"black ends and pauses", "black,drawbox=color=blue:t=fill:enable='between(n,10,11)'",
			"sine=d=0.1,adelay=700,apad=whole_dur=1", ""},
		{"black except first frame", "black,drawbox=color=blue:t=fill:enable='eq(n,0)'", tone, ""},
		{"black except last frame", "black,drawbox=color=blue:t=fill:enable='eq(n,23)'", tone, ""},
		{"all black", "black", tone, "全黑"},
		{"silent", "blue", "anullsrc=r=48000:cl=stereo:d=1", "全静音"},
		{"inaudible", "blue", tone + ",volume=-65dB", "无有效声音"},
		{"short sound", "green", "sine=d=0.5", "时长不符"},
		{"long sound", "green", "sine=d=1.5", "时长不符"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "成片.mp4")
			run("-f", "lavfi", "-i", "color=s=96x128:r=24000/1001:d=1:c="+tc.picture,
				"-f", "lavfi", "-i", tc.sound, "-c:v", "libx264", "-c:a", "aac", path)
			info, err := InspectDelivery(context.Background(), ff, path)
			if tc.failure != "" {
				if err == nil || !strings.Contains(err.Error(), tc.failure) {
					t.Fatalf("expected %q, got %+v: %v", tc.failure, info, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if info.Width != 96 || info.Height != 128 || math.Abs(info.FPS-24000.0/1001) > 0.001 ||
				math.Abs(info.VideoSeconds-1.001) > 0.001 || math.Abs(info.AudioSeconds-1) > 0.03 ||
				!(info.PeakDB > -65 && info.PeakDB < -10) {
				t.Fatalf("unexpected metadata: %+v", info)
			}
		})
	}
}

func TestInspectDeliveryMissingAudioAndCancellation(t *testing.T) {
	ff, run := testFFmpeg(t)
	file := filepath.Join(t.TempDir(), "no-audio.mp4")
	run("-f", "lavfi", "-i", "color=blue:s=96x128:d=1", "-c:v", "libx264", file)
	if _, err := InspectDelivery(context.Background(), ff, file); err == nil || !strings.Contains(err.Error(), "音轨") {
		t.Fatalf("missing audio: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := InspectDelivery(ctx, ff, file); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}

func testFFmpeg(t *testing.T) (string, func(...string) []byte) {
	t.Helper()
	status := New(t.TempDir()).Detect()
	if !status.Available {
		t.Skip("local FFmpeg unavailable")
	}
	return status.Path, func(args ...string) []byte {
		t.Helper()
		out, err := exec.Command(status.Path, append([]string{"-v", "error", "-nostdin"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("FFmpeg: %v %s", err, out)
		}
		return out
	}
}
