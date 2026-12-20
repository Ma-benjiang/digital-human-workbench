package providers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPerformanceReferencesAndNativeSpeech(t *testing.T) {
	audio := filepath.Join(t.TempDir(), "guide.wav")
	if err := os.WriteFile(audio, []byte("guide"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		vendor, model, resolution, base, picture, voice string
		limit, reference                                int
	}{
		{"aliyun", "happywan", "720P", QwenAPI, "@图2", "@音频1", 45, 45},
		{"aliyun", "wan3.0-video", "720P", QwenAPI, "@图片2", "@音频1", 30, 15},
		{"minimax", "MiniMax-H3-Max", "768P", "https://api.minimax.cn", "<Picture 2>", "<Audio 1>", 15, 15},
	} {
		t.Run(tc.model, func(t *testing.T) {
			conf := M{"base_url": tc.base, "model": tc.model, "ratio": "9:16", "resolution": tc.resolution}
			client := New(tc.vendor, conf, "offline")
			in := Input{Provider: tc.vendor, Config: conf, Stage: "video", Mode: ModeTalkingHead,
				Shot:  M{"t": "瓶口有一道细纹。", "performance_style": "温柔分享"},
				Image: "../../resources/talking-head.jpg", Product: "../../resources/voiceover.jpg"}
			in.Images = []string{in.Image, in.Product}
			for _, native := range []bool{true, false} {
				in.NativeSpeech = native
				in.Audio, in.Seconds = "", float64(tc.limit)
				want := 2
				if !native {
					in.Audio, in.Seconds = audio, float64(tc.reference)
					want++
				}
				if err := client.Validate(in); err != nil {
					t.Fatal(err)
				}
				body := VideoBodyMulti(in, []string{"face", "product"}, in.Audio)
				var prompt string
				var refs []M
				params := body
				if tc.vendor == "aliyun" {
					input := obj(body["input"])
					prompt, refs = str(input["prompt"]), input["media"].([]M)
					params = obj(body["parameters"])
					if params["watermark"] != false || params["audio"] != true || refs[0]["url"] != "face" || refs[1]["url"] != "product" {
						t.Fatalf("incorrect references: %v", body)
					}
				} else {
					content := body["content"].([]M)
					prompt, refs = str(content[0]["text"]), content[1:]
					if body["aigc_watermark"] != false || body["generate_audio"] != true || obj(body["extra"])["prompt_expansion_mode"] != "disabled" || obj(refs[1]["image_url"])["url"] != "product" {
						t.Fatalf("incorrect H3 options: %v", body)
					}
				}
				if len(refs) != want || params["duration"] != int(in.Seconds) || !strings.Contains(prompt, tc.picture) || !strings.Contains(prompt, "瓶口有一道细纹。") || strings.Contains(prompt, tc.voice) == native {
					t.Fatalf("incorrect native=%v request: %v", native, body)
				}
				in.Seconds += .1
				if err := client.Validate(in); err == nil {
					t.Fatal("accepted overlong take")
				}
			}
			in.NativeSpeech, in.Seconds = true, 9
			if client.Validate(in) == nil {
				t.Fatal("mixed native and guide speech")
			}
			in.Audio = ""
			in.Images[0], in.Images[1] = in.Product, in.Image
			if client.Validate(in) == nil {
				t.Fatal("accepted swapped references")
			}
		})
	}
}

func TestWan3ReferenceAudioDoesNotCapOutput(t *testing.T) {
	audio := filepath.Join(t.TempDir(), "guide.wav")
	if err := os.WriteFile(audio, []byte("guide"), 0600); err != nil {
		t.Fatal(err)
	}
	conf := M{"base_url": QwenAPI, "model": "wan3.0-video", "ratio": "9:16", "resolution": "720P"}
	client := New("aliyun", conf, "offline")
	in := Input{Provider: "aliyun", Config: conf, Stage: "video", Mode: ModeTalkingHead,
		Shot: M{"t": "瓶口有一道细纹，握在手里刚刚好。"}, Image: "../../resources/talking-head.jpg",
		Audio: audio, Seconds: 8, TargetSeconds: 25}
	if err := client.Validate(in); err != nil {
		t.Fatal(err)
	}
	if got := VideoDuration(in); got != 25 {
		t.Fatalf("output duration=%d want 25", got)
	}
	in.Seconds = 15.1
	if err := client.Validate(in); err == nil {
		t.Fatal("accepted overlong reference audio")
	}
}
