package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type happyTransport func(*http.Request) (*http.Response, error)

func (f happyTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHappyWanProductRequest(t *testing.T) {
	base := QwenAPI
	photo := "../../resources/voiceover.jpg"
	in := Input{Stage: "video", Provider: "aliyun", Mode: ModeVoiceoverBroll, NativeSpeech: true,
		Seconds: 44.1, Images: []string{photo},
		Shot:   M{"t": "杯子外侧有细纹。", "single_product": true, "product_motion": "固定镜头"},
		Config: M{"base_url": base, "model": "happywan", "resolution": "1080P", "ratio": "9:16"}}
	c := New(in.Provider, in.Config, "fixture")
	calls := 0
	c.HTTP.Transport = happyTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		response := `{"output":{"task_id":"t1"}}`
		switch r.Method + " " + r.URL.String() {
		case "POST " + base + "/services/aigc/video-generation/video-synthesis":
			if r.Header.Get("X-DashScope-Async") != "enable" || r.Header.Get("X-DashScope-OssResourceResolve") != "" {
				t.Fatal("incorrect headers")
			}
			var body M
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			params, input := obj(body["parameters"]), obj(body["input"])
			media := input["media"].([]any)
			if body["model"] != "happywan" || params["reference_task_type"] != "reference" || params["duration"] != 45.0 || params["resolution"] != "1080P" || len(media) != 1 || !strings.HasPrefix(str(obj(media[0])["url"]), "data:image/jpeg;base64,") {
				t.Fatal("wrong product request")
			}
			prompt := str(input["prompt"])
			if !strings.Contains(prompt, "@图1") || !strings.Contains(prompt, "固定镜头") || !strings.Contains(prompt, "杯子外侧有细纹。") || strings.Contains(prompt, "@音频") {
				t.Fatal(prompt)
			}
		case "GET " + base + "/tasks/t1":
			response = `{"output":{"task_status":"SUCCEEDED","video_url":"https://example.org/output.mp4"}}`
		default:
			t.Fatalf("unexpected call %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	ctx := context.Background()
	task, err := c.Submit(ctx, in)
	if err != nil || task.TaskID != "t1" {
		t.Fatalf("submit: %v %v", task, err)
	}
	done, err := c.Poll(ctx, "video", task.TaskID)
	if err != nil || done.Status != "succeeded" || done.URL != "https://example.org/output.mp4" {
		t.Fatalf("poll: %v %v", done, err)
	}
	in.Seconds = 45.1
	if _, err := c.Submit(ctx, in); err == nil || calls != 2 {
		t.Fatal("overlong recording submitted")
	}
	in.Seconds = 9
	in.Shot["single_product"] = false
	if err := c.Validate(in); err == nil {
		t.Fatal("incomplete storyboard")
	}
	in.Images = []string{photo, photo, photo}
	in.Shot["storyboard"] = []M{{"scene": "全貌"}, {"scene": "细节"}, {"scene": "收尾"}}
	if err := c.Validate(in); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(str(obj(VideoBodyMulti(in, in.Images, "")["input"])["prompt"]), "@图3") {
		t.Fatal("lost storyboard references")
	}
}

func TestHappyWanPrimePresenter(t *testing.T) {
	base := QwenAPI
	audio := filepath.Join(t.TempDir(), "audio.wav")
	if err := os.WriteFile(audio, []byte("audio fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	in := Input{Stage: "video", Provider: "aliyun", Mode: ModeTalkingHead, Seconds: 2, Audio: audio,
		Image: "../../resources/talking-head.jpg", Product: "../../resources/voiceover.jpg",
		Config: M{"base_url": base, "model": "happywan-prime", "resolution": "720P", "ratio": "9:16"}}
	in.Images = []string{in.Image, in.Product}
	c := New("aliyun", in.Config, "fixture")
	if err := c.Validate(in); err != nil {
		t.Fatal(err)
	}
	body := VideoBodyMulti(in, in.Images, audio)
	input := obj(body["input"])
	for _, ref := range []string{"@图1", "@图2", "@音频1"} {
		if !strings.Contains(str(input["prompt"]), ref) {
			t.Fatal(ref)
		}
	}
	if len(input["media"].([]M)) != 3 || obj(body["parameters"])["duration"] != 2 {
		t.Fatal("wrong presenter references or duration")
	}
	in.Images[0], in.Images[1] = in.Images[1], in.Images[0]
	if err := c.Validate(in); err == nil {
		t.Fatal("accepted reversed references")
	}
}
