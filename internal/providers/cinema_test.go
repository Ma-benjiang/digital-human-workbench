package providers

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func cinemaInput(model string) Input {
	vendor, resolution, base := "aliyun", "720P", "https://example.invalid"
	if IsHappyWan(vendor, model) {
		base = QwenAPI
	} else if strings.HasPrefix(model, "MiniMax-") {
		vendor, resolution = "minimax", "768P"
	}
	return Input{Provider: vendor, Mode: ModeTalkingHead, Stage: "video", NativeSpeech: true,
		Config: M{"base_url": base, "model": model, "resolution": resolution, "ratio": "9:16"}}
}

func TestCinemaFrames(t *testing.T) {
	portrait := filepath.Join(t.TempDir(), "portrait.png")
	f, err := os.Create(portrait)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 360, 640))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		model        string
		target, want int
	}{
		{"happywan", 0, 4},
		{"happywan-prime", -1, -1},
		{"wan3.0-video", 30, 30},
		{"MiniMax-H3", 0, 4},
		{"MiniMax-H3-Lite", 15, 15},
		{"MiniMax-H3-Highspeed", 4, 4},
		{"MiniMax-H3-Max", 0, 5},
	} {
		t.Run(tc.model, func(t *testing.T) {
			in := cinemaInput(tc.model)
			in.Cinema, in.TargetSeconds, in.Seconds = "frames", tc.target, 3.2
			in.Image = "../../resources/talking-head.jpg"
			in.Shot = M{"t": "明天见。", "motion": "轻轻点头", "performance_style": "温柔分享"}
			if in.Provider == "minimax" {
				if err := New(in.Provider, in.Config, "offline").Validate(in); err == nil || !strings.Contains(err.Error(), "9:16") {
					t.Fatalf("accepted a landscape first frame: %v", err)
				}
				in.Image = portrait
			}
			for _, last := range []string{"", "end"} {
				urls := []string{"start"}
				if last != "" {
					in.LastFrame = portrait
					urls = append(urls, last)
				}
				if err := New(in.Provider, in.Config, "offline").Validate(in); err != nil {
					t.Fatal(err)
				}
				body := shootBody(in, urls, "", "")
				params, input := obj(body["parameters"]), obj(body["input"])
				prompt := str(input["prompt"])
				var refs []M
				if in.Provider == "minimax" {
					params = body
					content := body["content"].([]M)
					prompt, refs = str(content[0]["text"]), content[1:]
					if content[0]["type"] != "text" || body["generate_audio"] != true || body["aigc_watermark"] != false {
						t.Fatalf("bad domestic H3 settings: %v", body)
					}
					if tc.model == "MiniMax-H3-Max" && obj(body["extra"])["prompt_expansion_mode"] != "disabled" {
						t.Fatal("H3 Max must keep the exact dialogue")
					}
				} else {
					refs = input["media"].([]M)
					checkCinemaAli(t, in, params, "auto")
				}
				if (in.Provider == "minimax" && params["ratio"] != "adaptive") || params["duration"] != tc.want || len(refs) != len(urls) {
					t.Fatalf("incorrect frame request: %v", body)
				}
				for i, u := range urls {
					role := []string{"first_frame", "last_frame"}[i]
					want := M{"type": role, "url": u}
					if in.Provider == "minimax" {
						want = M{"type": "image_url", "role": role, "image_url": M{"url": u}}
					}
					if !reflect.DeepEqual(refs[i], want) {
						t.Fatalf("frame %d: %v, want %v", i, refs[i], want)
					}
				}
				for _, s := range []string{"首帧", "明天见。", "原声", "口型同步", "轻轻点头", "温柔分享"} {
					if !strings.Contains(prompt, s) {
						t.Fatalf("missing %q: %s", s, prompt)
					}
				}
				if strings.Contains(prompt, "尾帧") != (last != "") || strings.ContainsAny(prompt, "@<") || strings.Contains(prompt, "商品") {
					t.Fatalf("conflicting directions: %s", prompt)
				}
			}
		})
	}
}

func checkCinemaAli(t *testing.T, in Input, params M, task string) {
	t.Helper()
	wantRatio := "9:16"
	if task != "auto" && IsHappyWan(in.Provider, str(in.Config["model"])) {
		wantRatio = "adaptive"
	}
	if params["audio"] != true || params["watermark"] != false || params["ratio"] != wantRatio || params["resolution"] != in.Config["resolution"] {
		t.Fatalf("incorrect settings: %v", params)
	}
	if IsHappyWan(in.Provider, str(in.Config["model"])) {
		if params["reference_task_type"] != task || params["output_format"] != "mp4" {
			t.Fatalf("incorrect HappyWan task: %v", params)
		}
	} else if params["reference_task_type"] != nil || params["prompt_extend"] != false {
		t.Fatalf("incorrect Wan 3 task: %v", params)
	}
}

func TestCinemaVideo(t *testing.T) {
	video := filepath.Join(t.TempDir(), "clip.MOV")
	if err := os.WriteFile(video, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		model, task  string
		input        float64
		target, want int
	}{
		{"happywan", "edit", 2, 0, -1},
		{"happywan-prime", "edit", 45, -1, -1},
		{"happywan", "extend", 45, 45, 45},
		{"happywan", "extend", 2, -1, -1},
		{"wan3.0-video", "edit", 1, 29, 29},
		{"wan3.0-video-prime", "edit", 15, -1, -1},
		{"wan3.0-video", "extend", 14.01, 15, 15},
		{"wan3.0-video", "extend", 15, -1, -1},
	} {
		t.Run(tc.model+"/"+tc.task, func(t *testing.T) {
			in := cinemaInput(tc.model)
			in.Cinema, in.Instruction = tc.task, "灯光变暖"
			in.ReferenceVideo, in.ReferenceSeconds, in.TargetSeconds = video, tc.input, tc.target
			if err := New(in.Provider, in.Config, "offline").Validate(in); err != nil {
				t.Fatal(err)
			}
			body := shootBody(in, nil, "", "clip")
			params, input := obj(body["parameters"]), obj(body["input"])
			checkCinemaAli(t, in, params, tc.task)
			if params["duration"] != tc.want || !reflect.DeepEqual(input["media"], []M{{"type": "reference_video", "url": "clip"}}) {
				t.Fatalf("incorrect video settings: %v", body)
			}
			prompt := str(input["prompt"])
			if !strings.Contains(prompt, in.Instruction) || strings.Contains(prompt, "向后延长") != (tc.task == "extend") || strings.Contains(prompt, "台词") {
				t.Fatalf("incorrect video direction: %s", prompt)
			}
		})
	}
}

func TestCinemaInvalid(t *testing.T) {
	frames := cinemaInput("happywan-prime")
	frames.Cinema, frames.Image, frames.Shot, frames.Seconds = "frames", "../../resources/talking-head.jpg", M{"t": "你好。"}, 4
	video := cinemaInput("wan3.0-video")
	video.Cinema, video.Instruction, video.ReferenceVideo = "extend", "灯光变暖", "clip.mp4"
	video.ReferenceSeconds, video.TargetSeconds = 14.01, 15
	for _, tc := range []struct {
		name string
		base Input
		fail func(*Input)
	}{
		{"mixed audio", frames, func(i *Input) { i.Audio = "audio" }},
		{"mixed product", frames, func(i *Input) { i.Product = "product" }},
		{"mixed video", frames, func(i *Input) { i.ReferenceVideo = "clip.mp4" }},
		{"mixed instruction", frames, func(i *Input) { i.Instruction = "修改原片" }},
		{"missing last", frames, func(i *Input) { i.LastFrame = "missing" }},
		{"empty script", frames, func(i *Input) { i.Shot = M{"t": " "} }},
		{"4K frames", frames, func(i *Input) { i.Config = M{"model": "happywan-prime", "resolution": "4K"} }},
		{"H3 smart", frames, func(i *Input) { i.Provider, i.Config, i.TargetSeconds = "minimax", M{"model": "MiniMax-H3"}, -1 }},
		{"unknown task", video, func(i *Input) { i.Cinema = "other" }},
		{"mixed frames", video, func(i *Input) { i.LastFrame = "end" }},
		{"script", video, func(i *Input) { i.Shot = frames.Shot }},
		{"missing instruction", video, func(i *Input) { i.Instruction = "  " }},
		{"truncated instruction", video, func(i *Input) { i.Instruction = strings.Repeat("光", 20000) }},
		{"missing video", video, func(i *Input) { i.ReferenceVideo = "" }},
		{"wrong format", video, func(i *Input) { i.ReferenceVideo = "clip.avi" }},
		{"missing duration", video, func(i *Input) { i.TargetSeconds = 0 }},
		{"invalid duration", video, func(i *Input) { i.TargetSeconds = -2 }},
		{"short output", video, func(i *Input) { i.TargetSeconds = 1 }},
		{"fractional overflow", video, func(i *Input) { i.TargetSeconds = 16 }},
		{"edit overflow", video, func(i *Input) { i.Cinema, i.TargetSeconds = "edit", 16 }},
		{"nonfinite", video, func(i *Input) { i.ReferenceSeconds = math.NaN() }},
		{"long source", video, func(i *Input) { i.ReferenceSeconds = 15.01 }},
		{"short source", video, func(i *Input) { i.ReferenceSeconds = 0.99 }},
		{"happy short", video, func(i *Input) { i.Config, i.ReferenceSeconds = M{"model": "happywan"}, 1.99 }},
		{"happy long", video, func(i *Input) { i.Config, i.ReferenceSeconds = M{"model": "happywan"}, 45.01 }},
		{"happy edit fixed", video, func(i *Input) { i.Config, i.Cinema = M{"model": "happywan"}, "edit" }},
		{"H3 video", video, func(i *Input) { i.Provider, i.Config = "minimax", M{"model": "MiniMax-H3"} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := tc.base
			tc.fail(&in)
			if err := validateCinema(in); !Definitive(err) {
				t.Fatalf("expected definitive rejection, got %v", err)
			}
		})
	}
	if cinemaBody(video, "first", "", "clip") != nil || cinemaBody(video, "", "", "") != nil || cinemaBody(frames, "", "", "") != nil {
		t.Fatal("unsafe request after missing or mixed uploads")
	}
	video.TargetSeconds = 0
	if cinemaBody(video, "", "", "clip") != nil {
		t.Fatal("missing extension length must not fall back to a maximum-duration request")
	}
}
