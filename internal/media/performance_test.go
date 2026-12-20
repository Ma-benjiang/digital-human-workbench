package media

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssessPerformance(t *testing.T) {
	ff, run := testFFmpeg(t)
	const (
		moving = "testsrc2=s=160x120:r=24:d=3"
		tone   = "sine=frequency=330:sample_rate=48000:d=3"
		freeze = moving + ",split[a][b];[a][b]freezeframes=first=12:replace=12:last="
	)
	sample := func(t *testing.T, picture, audio string) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "候选.mov")
		run("-f", "lavfi", "-i", picture, "-f", "lavfi", "-i", audio,
			"-c:v", "libx264", "-c:a", "pcm_s16le", path)
		return path
	}
	ctx := context.Background()
	normal := sample(t, moving, tone)
	baseline, err := AssessPerformance(ctx, ff, normal, 3)
	if err != nil || baseline.Score != 100 || len(baseline.Reasons) == 0 {
		t.Fatalf("moving sample: %+v, %v", baseline, err)
	}
	for _, tc := range []struct {
		name, picture, audio string
		voice                float64
		reason               string
	}{
		{"short pause", freeze + "23", tone, 3, ""},
		{"small timing difference", moving, tone, 3.2, ""},
		{"no reference", moving, tone, 0, ""},
		{"hold in middle", freeze + "47", tone, 3, "累计 1.5 秒"},
		{"hold through end", freeze + "71", tone, 3, "累计 2.5 秒"},
		{"frequent cuts", moving + ",drawbox=color=white:t=fill:enable='lt(mod(n,12),6)'", tone, 3, "画面突变"},
		{"short", moving, tone, 5, "比参考语音短"},
		{"tail", moving, tone, 1, "比参考语音长"},
		{"quiet", moving, tone + ",volume=-25dB", 3, "偏低"},
		{"full scale", moving, tone + ",volume=12", 3, "满幅"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := normal
			if tc.picture != moving || tc.audio != tone {
				path = sample(t, tc.picture, tc.audio)
			}
			got, err := AssessPerformance(ctx, ff, path, tc.voice)
			if err != nil {
				t.Fatal(err)
			}
			if tc.reason == "" {
				if got.Score != baseline.Score {
					t.Fatalf("unexpected penalty: %+v", got)
				}
			} else if got.Score < 0 || got.Score >= baseline.Score || !strings.Contains(strings.Join(got.Reasons, " "), tc.reason) {
				t.Fatalf("expected lower score for %q, got %+v", tc.reason, got)
			}
		})
	}

	for _, tc := range []struct{ picture, audio, failure string }{
		{"color=black:s=160x120:r=24:d=3", tone, "全黑"},
		{moving, "anullsrc=d=3", "全静音"},
		{moving, "sine=d=2", "时长不符"},
	} {
		t.Run(tc.failure, func(t *testing.T) {
			got, err := AssessPerformance(ctx, ff, sample(t, tc.picture, tc.audio), 3)
			if err == nil || !strings.Contains(err.Error(), tc.failure) || got.Score != 0 {
				t.Fatalf("expected rejection for %q, got %+v, %v", tc.failure, got, err)
			}
		})
	}
}

func TestAssessPerformanceCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AssessPerformance(ctx, "ffmpeg", "unused.mp4", 3); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
}
