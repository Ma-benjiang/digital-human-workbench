package providers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func videoInput() Input {
	return Input{Provider: "minimax", Stage: "video", Seconds: 12, Config: M{"model": "MiniMax-H3-Lite", "duration": 15, "ratio": "9:16", "resolution": "768P", "base_url": "https://api.minimax.cn"}, Shot: M{"t": "这款树脂玩偶涂装细腻，摆在桌面很有质感。", "motion": "自然眨眼"}, Image: "image.png", Audio: "voice.wav"}
}
func TestMiniMaxWireAndPolling(t *testing.T) {
	dir := t.TempDir()
	in := videoInput()
	in.Image = "../../resources/talking-head.jpg"
	in.Audio = filepath.Join(dir, "voice.wav")
	_ = os.WriteFile(in.Audio, []byte("voice"), 0600)
	posts, gets := 0, 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer example-key" {
			t.Error("missing auth")
		}
		if r.Method == "POST" {
			posts++
			if r.URL.Path != "/v2/video_generation" {
				t.Error(r.URL.Path)
			}
			var body M
			if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
				t.Error(e)
			}
			if number(body["duration"]) != 12 || str(body["resolution"]) != "768P" || str(body["ratio"]) != "9:16" {
				t.Errorf("bad settings: %v", body)
			}
			items := body["content"].([]any)
			if len(items) != 3 || obj(items[1])["role"] != "reference_image" || obj(items[2])["role"] != "reference_audio" {
				t.Errorf("bad multimodal roles: %v", items)
			}
			promptText := str(obj(items[0])["text"])
			if !strings.Contains(promptText, "<Picture 1>") || !strings.Contains(promptText, "<Audio 1>") || !strings.Contains(promptText, "这款树脂玩偶涂装细腻") {
				t.Errorf("prompt missing references or script: %s", promptText)
			}
			fmt.Fprint(w, `{"task_id":"cloud-123"}`)
			return
		}
		gets++
		if r.URL.Path != "/v2/query/video_generation/cloud-123" {
			t.Error(r.URL.Path)
		}
		fmt.Fprint(w, `{"task":{"id":"cloud-123","status":"succeeded","content":{"url":"https://cdn.example/video.mp4"}}}`)
	}))
	defer s.Close()
	in.Config["base_url"] = s.URL
	c := New("minimax", in.Config, "example-key")
	r, e := c.Submit(context.Background(), in)
	if e != nil || r.TaskID != "cloud-123" {
		t.Fatalf("%+v %v", r, e)
	}
	r, e = c.Poll(context.Background(), "video", r.TaskID)
	if e != nil || r.Status != "succeeded" || r.URL != "https://cdn.example/video.mp4" {
		t.Fatalf("%+v %v", r, e)
	}
	if posts != 1 || gets != 1 {
		t.Fatal(posts, gets)
	}
}
func TestErrorsNeverRetryPosts(t *testing.T) {
	for _, code := range []int{401, 402, 429, 500} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			calls := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.WriteHeader(code)
				fmt.Fprint(w, `{"error":{"message":"do not disclose credentials"}}`)
			}))
			defer s.Close()
			c := New("aliyun", M{"base_url": s.URL, "model": "qwen-plus"}, "key")
			_, e := c.Submit(context.Background(), Input{Stage: "text", Provider: "aliyun", Count: 1, Config: M{"model": "qwen-plus", "ratio": "9:16"}, Shot: M{}})
			if e == nil || calls != 1 {
				t.Fatalf("calls %d error %v", calls, e)
			}
			if Definitive(e) != (code < 500) {
				t.Errorf("incorrect ambiguity: %v", e)
			}
		})
	}
}
func TestMiniMaxH3Resolutions(t *testing.T) {
	for _, tc := range []struct {
		model string
		want  []string
	}{
		{"MiniMax-H3", []string{"768P", "2K"}},
		{"MiniMax-H3-Max", []string{"480P", "768P"}},
		{"MiniMax-H3-Lite", []string{"480P", "768P"}},
		{"MiniMax-H3-Highspeed", []string{"480P", "768P"}},
		{"MiniMax-H3-Max-Turbo", nil},
		{" MiniMax-H3-Unknown ", nil},
	} {
		in := videoInput()
		in.Image = "../../resources/talking-head.jpg"
		in.Audio, in.NativeSpeech = "", true
		in.Config["model"] = tc.model
		got := Describe(in.Provider, in.Stage, tc.model)
		if got.Ready != (tc.want != nil) || IsPerformanceModel(in.Provider, tc.model) != got.Ready || !slices.Equal(got.Resolutions, tc.want) {
			t.Errorf("%s: got %+v, want %v", tc.model, got, tc.want)
		}
		c := New(in.Provider, in.Config, "test")
		for _, res := range []string{"480P", "720P", "768P", "1080P", "2K", "4K", ""} {
			in.Config["resolution"] = res
			err := c.Validate(in)
			if (err == nil) != slices.Contains(tc.want, res) || (err != nil && !Definitive(err)) {
				t.Errorf("%s %q: unexpected validation result: %v", tc.model, res, err)
			}
		}
	}
}

func TestHappyWanResolutions(t *testing.T) {
	for _, tc := range []struct {
		model string
		want  []string
	}{
		{"happywan", []string{"480P", "720P", "1080P"}},
		{"happywan-prime", []string{"480P", "720P", "1080P", "4K"}},
	} {
		in := videoInput()
		in.Provider, in.Image = "aliyun", "../../resources/talking-head.jpg"
		in.Audio, in.NativeSpeech = "", true
		in.Config["model"], in.Config["base_url"] = tc.model, QwenAPI
		if got := Describe(in.Provider, in.Stage, tc.model).Resolutions; !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.model, got, tc.want)
		}
		c := New(in.Provider, in.Config, "test")
		for _, res := range []string{"480P", "720P", "1080P", "2K", "4K"} {
			in.Config["resolution"] = res
			if err := c.Validate(in); (err == nil) != slices.Contains(tc.want, res) {
				t.Errorf("%s %q: unexpected validation result: %v", tc.model, res, err)
			}
		}
	}
}

func TestMiniMaxRejectsOverlongAudio(t *testing.T) {
	in := videoInput()
	c := New(in.Provider, in.Config, "test")
	in.Seconds = 15.1
	if c.Validate(in) == nil {
		t.Fatal("accepted overlong audio")
	}
}
func TestMalformedResponseIsUncertain(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"task_id":`) }))
	defer s.Close()
	c := New("minimax", M{"base_url": s.URL}, "key")
	_, e := c.json(context.Background(), "POST", "/test", M{}, nil)
	if e == nil || Definitive(e) {
		t.Fatal(e)
	}
}
func TestDownloadNoCredentialsAndPreservesExistingFile(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("download leaked auth")
		}
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, "short")
	}))
	defer s.Close()
	p := filepath.Join(t.TempDir(), "中文.mp4")
	_ = os.WriteFile(p, []byte("original"), 0600)
	if e := Download(context.Background(), s.URL, p); e == nil {
		t.Fatal("expected interrupted download")
	}
	b, _ := os.ReadFile(p)
	if string(b) != "original" {
		t.Fatal("overwrote original")
	}
}
func TestUnsupportedVendorsRejectedAndUnifiedKeys(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unsupported provider reached the network")
	}))
	defer s.Close()
	if !slices.Equal(SupportedVendors, []string{"aliyun", "minimax"}) {
		t.Fatalf("unexpected vendors: %v", SupportedVendors)
	}
	cfg := M{"base_url": s.URL, "model": "qwen-plus", "ratio": "9:16"}
	ctx := context.Background()
	if _, err := New("minimax", cfg, "test").Submit(ctx, Input{Provider: "aliyun", Stage: "text", Count: 1, Config: cfg}); !Definitive(err) {
		t.Fatalf("mismatched provider reached submission: %v", err)
	}
	for _, bad := range []string{"", "wan", "mimo", "openai", "unknown"} {
		if NormalizeVendor(bad) != "" || KeyName(bad) != "" || ClassifyModel(bad, "qwen-plus", "LLM", nil) != "" {
			t.Fatalf("unsupported vendor %q was recognized", bad)
		}
		for _, stage := range []string{"text", "image", "audio", "enroll", "video"} {
			if Describe(bad, stage, "x").Ready {
				t.Fatalf("unsupported vendor %q enabled for %s", bad, stage)
			}
		}
		c := New(bad, cfg, "test")
		in := Input{Provider: bad, Stage: "text", Count: 1, Config: cfg}
		if _, err := c.Submit(ctx, in); !Definitive(err) {
			t.Fatalf("expected submission error for %q: %v", bad, err)
		}
		in.Provider = "aliyun"
		if err := c.Validate(in); !Definitive(err) {
			t.Fatalf("accepted unsupported client %q", bad)
		}
		for _, stage := range []string{"video", "image", "enroll"} {
			if _, err := c.Poll(ctx, stage, "task"); !Definitive(err) {
				t.Fatalf("expected polling error for %q %s: %v", bad, stage, err)
			}
		}
		if _, err := ListModels(ctx, bad, s.URL, "test"); !Definitive(err) {
			t.Fatalf("expected model list error for %q: %v", bad, err)
		}
		if _, err := ImageSize(Input{Provider: bad, Config: cfg}); !Definitive(err) {
			t.Fatalf("accepted unsupported image vendor %q", bad)
		}
	}
	if KeyName("aliyun") != "DASHSCOPE_API_KEY" || KeyName("minimax") != "MINIMAX_API_KEY" {
		t.Fatal("provider key mismatch")
	}
}

func TestSpeechProviderResponses(t *testing.T) {
	for _, tc := range []struct {
		vendor, model, path, response, extension, data, url string
	}{
		{"aliyun", "qwen-audio-3.1-tts-plus", "/services/audio/tts/SpeechSynthesizer", `{"output":{"audio":{"url":"https://example.org/voice.wav"}}}`, ".wav", "", "https://example.org/voice.wav"},
		{"minimax", "speech-2.8-hd", "/v1/t2a_v2", `{"data":{"audio":"616263"}}`, ".mp3", "abc", ""},
	} {
		t.Run(tc.vendor, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body M
				if r.Method != "POST" || r.URL.Path != tc.path || json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != tc.model {
					t.Errorf("unexpected speech request: %s %s %+v", r.Method, r.URL.Path, body)
				}
				fmt.Fprint(w, tc.response)
			}))
			defer s.Close()
			in := Input{Provider: tc.vendor, Stage: "audio", VoiceID: "voice", Shot: M{"t": "你好"}, Config: M{"base_url": s.URL, "model": tc.model}}
			c := New(in.Provider, in.Config, "test")
			result, err := c.Submit(context.Background(), in)
			if err != nil || result.Status != "succeeded" || result.Extension != tc.extension || string(result.Data) != tc.data || result.URL != tc.url {
				t.Fatalf("unexpected speech result: %+v, %v", result, err)
			}
			in.VoiceID = ""
			if _, err := c.Submit(context.Background(), in); !Definitive(err) {
				t.Fatalf("expected a missing voice ID error: %v", err)
			}
		})
	}
}

func TestMiniMaxTextAndImage(t *testing.T) {
	dir := t.TempDir()
	avatar := filepath.Join(dir, "avatar.jpg")
	_ = os.WriteFile(avatar, []byte("jpg"), 0600)
	b64 := base64.StdEncoding.EncodeToString([]byte("png-bytes"))

	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/text/chatcompletion_v2":
			fmt.Fprint(w, `{"choices":[{"message":{"content":"[{\"title\":\"t1\",\"t\":\"hello\"}]"}}]}`)
		case "/v1/image_generation":
			var body M
			_ = json.NewDecoder(r.Body).Decode(&body)
			if str(body["model"]) != "image-01" || str(body["aspect_ratio"]) != "16:9" || !strings.Contains(str(body["prompt"]), "16:9 横屏") {
				t.Errorf("bad minimax image body: %v", body)
			}
			refs, _ := body["subject_reference"].([]any)
			if len(refs) != 1 || obj(refs[0])["type"] != "character" {
				t.Errorf("missing subject_reference: %v", body)
			}
			if strings.HasSuffix(str(body["prompt"]), "b64") {
				fmt.Fprintf(w, `{"data":{"image_base64":[%q]}}`, b64)
				return
			}
			fmt.Fprint(w, `{"data":{"image_urls":["https://cdn.example/img.png"]}}`)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer s.Close()

	c := New("minimax", M{"base_url": s.URL, "model": "MiniMax-M2.7"}, "key")
	tr, err := c.Submit(context.Background(), Input{Provider: "minimax", Stage: "text", Count: 1, Config: M{"model": "MiniMax-M2.7", "ratio": "9:16"}, Shot: M{"brief": "小熊"}})
	if err != nil || tr.Text == "" {
		t.Fatalf("%+v %v", tr, err)
	}

	c2 := New("minimax", M{"base_url": s.URL, "model": "image-01"}, "key")
	ir, err := c2.Submit(context.Background(), Input{Provider: "minimax", Stage: "image", Avatar: avatar, Config: M{"model": "image-01", "ratio": "16:9"}, Shot: M{"prompt": "scene"}})
	if err != nil || ir.Status != "succeeded" || ir.URL != "https://cdn.example/img.png" {
		t.Fatalf("%+v %v", ir, err)
	}

	ir2, err := c2.Submit(context.Background(), Input{Provider: "minimax", Stage: "image", Avatar: avatar, Config: M{"model": "image-01", "ratio": "16:9"}, Shot: M{"prompt": "b64"}})
	if err != nil || string(ir2.Data) != "png-bytes" {
		t.Fatalf("%+v %v", ir2, err)
	}
}

func TestListModelsAndClassify(t *testing.T) {
	// 1. Aliyun OpenAI-compatible format
	ali := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/compatible-mode/v1/models" || r.Header.Get("Authorization") != "Bearer ali-k" {
			t.Errorf("bad aliyun request: %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		fmt.Fprint(w, `{"object":"list","data":[{"id":"qwen-plus"},{"id":"qwen-image-max"},{"id":"qwen3-tts-flash"},{"id":"wan2.6-i2v"},{"id":"text-embedding-v3"},{"id":"qwen-plus"}]}`)
	}))
	defer ali.Close()
	models, err := ListModels(context.Background(), "aliyun", ali.URL+"/compatible-mode/v1", "ali-k")
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 5 {
		t.Fatalf("expected 5 deduplicated models, got %+v", models)
	}
	wantCats := map[string]string{
		"qwen-plus":         "text",
		"qwen-image-max":    "image",
		"qwen3-tts-flash":   "voice",
		"wan2.6-i2v":        "video",
		"text-embedding-v3": "",
	}
	for _, m := range models {
		if m.Category != wantCats[m.ID] {
			t.Errorf("model %s category=%q want %q", m.ID, m.Category, wantCats[m.ID])
		}
	}

	// 2. Aliyun native /api/v1/models format
	aliNative := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"code":null,"success":true,"output":{"models":[{"model_id":"wan3.0-video","inference_metadata":{"response_modality":["Video"]}},{"model_id":"custom-a","domain":"ImageGeneration"},{"model_id":"custom-b","domain":"VideoGeneration"},{"model_id":"custom-c","domain":"LLM"}]}}`)
	}))
	defer aliNative.Close()
	nm, err := ListModels(context.Background(), "aliyun", aliNative.URL, "ali-k")
	if err != nil || len(nm) != 4 || nm[0].ID != "wan3.0-video" || nm[0].Category != "video" || nm[1].Category != "image" || nm[2].Category != "video" || nm[3].Category != "text" {
		t.Fatalf("native aliyun parse failed: %+v %v", nm, err)
	}

	// 3. MiniMax /v1/models
	mm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Errorf("bad minimax path: %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"data":[{"id":"MiniMax-M4"},{"id":"MiniMax-H3-New"}]}`)
	}))
	defer mm.Close()
	mmModels, err := ListModels(context.Background(), "minimax", mm.URL, "mm-k")
	if err != nil || len(mmModels) != 2 || mmModels[0].Category != "text" || mmModels[1].Category != "video" {
		t.Fatalf("minimax list failed: %+v %v", mmModels, err)
	}

	// 4. Discovery alone does not establish support for an unknown H3 suffix.
	dir := t.TempDir()
	in := videoInput()
	in.Image = filepath.Join(dir, "i.png")
	in.Audio = filepath.Join(dir, "a.wav")
	_ = os.WriteFile(in.Image, []byte("x"), 0600)
	_ = os.WriteFile(in.Audio, []byte("y"), 0600)
	in.Config["model"] = mmModels[1].ID
	in.Config["resolution"] = "768P"
	c := New("minimax", in.Config, "key")
	if err := c.Validate(in); !Definitive(err) {
		t.Fatalf("unexpected validation result for unrecognized H3 model: %v", err)
	}
}

func TestAdaptiveVideoDurationAndPrompts(t *testing.T) {
	cases := []struct {
		seconds float64
		want    int
	}{
		{8.48, 9},
		{3.2, 4},
		{15.0, 15},
		{0, 15},
	}
	for _, tc := range cases {
		in := videoInput()
		in.Seconds = tc.seconds
		if got := VideoDuration(in); got != tc.want {
			t.Errorf("seconds=%.2f got %d want %d", tc.seconds, got, tc.want)
		}
	}

	h3MaxIn := videoInput()
	h3MaxIn.Config["model"] = "MiniMax-H3-Max"
	h3MaxIn.Seconds = 3.2
	if got := VideoDuration(h3MaxIn); got != 5 {
		t.Errorf("MiniMax-H3-Max seconds=3.2 got %d want 5", got)
	}

	aliIn := videoInput()
	aliIn.Provider = "aliyun"
	aliIn.Config["model"] = "wan3.0-video"
	aliIn.Seconds = 8.48
	aliBody := VideoBodyMulti(aliIn, []string{"oss://img.png"}, "oss://aud.wav")
	if number(obj(aliBody["parameters"])["duration"]) != 9 {
		t.Fatalf("aliyun duration=%v want 9", obj(aliBody["parameters"])["duration"])
	}
	aliPrompt := str(obj(aliBody["input"])["prompt"])
	if !strings.Contains(aliPrompt, "@图片1") || !strings.Contains(aliPrompt, "@音频1") || !strings.Contains(aliPrompt, "这款树脂玩偶涂装细腻") || !strings.Contains(aliPrompt, "不强行抓握") || !strings.Contains(aliPrompt, "一律以参考图实际外观为准") {
		t.Fatalf("aliyun prompt missing tags/script/conflict-guard: %s", aliPrompt)
	}

}

func inspectScriptMessages(msgs []any) (hasSystem, hasImage bool) {
	for _, raw := range msgs {
		m := obj(raw)
		switch str(m["role"]) {
		case "system":
			if strings.TrimSpace(str(m["content"])) != "" {
				hasSystem = true
			}
		case "user":
			if parts, ok := m["content"].([]any); ok {
				for _, p := range parts {
					if str(obj(p)["type"]) == "image_url" {
						hasImage = true
					}
				}
			}
		}
	}
	return hasSystem, hasImage
}

func TestTextWithProductImageNeverDropsReference(t *testing.T) {
	dir := t.TempDir()
	prod := filepath.Join(dir, "doll.png")
	_ = os.WriteFile(prod, []byte("png-data"), 0600)

	// 1. Vision-capable model receives system + user multimodal content with image_url
	var gotSystem, gotMultimodal bool
	s1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotSystem, gotMultimodal = inspectScriptMessages(body["messages"].([]any))
		fmt.Fprint(w, `{"choices":[{"message":{"content":"[{\"title\":\"BJD\",\"t\":\"树脂质感\"}]"}}]}`)
	}))
	defer s1.Close()
	c1 := New("aliyun", M{"base_url": s1.URL, "model": "qwen-vl-max"}, "k")
	_, err := c1.Submit(context.Background(), Input{Provider: "aliyun", Stage: "text", Count: 1, Product: prod, Config: M{"model": "qwen-vl-max", "ratio": "9:16"}, Shot: M{"brief": "玩偶"}})
	if err != nil || !gotSystem || !gotMultimodal {
		t.Fatalf("expected system+multimodal call for qwen-vl-max: err=%v sys=%v multimodal=%v", err, gotSystem, gotMultimodal)
	}

	// 2. Explicit rejection must not cause a new, ungrounded text-only request.
	calls := 0
	s2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body M
		_ = json.NewDecoder(r.Body).Decode(&body)
		_, hasImg := inspectScriptMessages(body["messages"].([]any))
		if hasImg {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":{"message":"multimodal not supported"}}`)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"[{\"title\":\"fallback\",\"t\":\"ok\"}]"}}]}`)
	}))
	defer s2.Close()
	c2 := New("aliyun", M{"base_url": s2.URL, "model": "qwen-vl-plus"}, "k")
	res, err := c2.Submit(context.Background(), Input{Provider: "aliyun", Stage: "text", Count: 1, Product: prod, Config: M{"model": "qwen-vl-plus", "ratio": "9:16"}, Shot: M{"brief": "玩偶"}})
	if !Definitive(err) || !strings.Contains(err.Error(), "商品图") || calls != 1 || res.Text != "" {
		t.Fatalf("unexpected fallback on 400: calls=%d err=%v text=%q", calls, err, res.Text)
	}

	// 3. Qwen 3.5+ and Qwen 4 models inspect product image by default
	for _, model := range []string{"qwen4-35b-a3b", "qwen3.7-plus"} {
		seenSys, seenImage := false, false
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body M
			_ = json.NewDecoder(r.Body).Decode(&body)
			seenSys, seenImage = inspectScriptMessages(body["messages"].([]any))
			fmt.Fprint(w, `{"choices":[{"message":{"content":"[{\"title\":\"ok\",\"t\":\"ok\"}]"}}]}`)
		}))
		cl := New("aliyun", M{"base_url": srv.URL, "model": model}, "k")
		_, err := cl.Submit(context.Background(), Input{Provider: "aliyun", Stage: "text", Count: 1, Product: prod, Config: M{"model": model, "ratio": "9:16"}, Shot: M{"brief": "玩偶"}})
		srv.Close()
		if err != nil || !seenSys || !seenImage {
			t.Fatalf("model %s expected system+vision input: err=%v sys=%v seenImage=%v", model, err, seenSys, seenImage)
		}
	}

	// 4. Multimodal text calls NEVER retry on auth/quota/rate/server errors
	for _, code := range []int{401, 402, 403, 429, 500} {
		attempts := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			attempts++
			w.WriteHeader(code)
			fmt.Fprint(w, `{"error":{"message":"must not retry"}}`)
		}))
		cl := New("aliyun", M{"base_url": srv.URL, "model": "qwen4-35b-a3b"}, "k")
		_, err := cl.Submit(context.Background(), Input{Provider: "aliyun", Stage: "text", Count: 1, Product: prod, Config: M{"model": "qwen4-35b-a3b", "ratio": "9:16"}, Shot: M{"brief": "玩偶"}})
		srv.Close()
		if err == nil || attempts != 1 {
			t.Fatalf("HTTP %d triggered retry: attempts=%d err=%v", code, attempts, err)
		}
	}
}

func TestScriptPromptQualityRules(t *testing.T) {
	in := Input{
		Count:  3,
		Config: M{"ratio": "9:16"},
		Shot: M{
			"brief":           "树脂男娃玩偶",
			"hook_type":       "细节观察",
			"style_reference": "你看这个关节，拿在手里沉甸甸的，摆桌上挺耐看。",
		},
	}

	plainMsgs := BuildScriptMessages(in, "")
	if len(plainMsgs) != 2 || str(plainMsgs[0]["role"]) != "system" || str(plainMsgs[1]["role"]) != "user" {
		t.Fatalf("unexpected plain messages structure: %+v", plainMsgs)
	}
	sysPlain := str(plainMsgs[0]["content"])
	for _, kw := range []string{
		"不加快语速", "5.0 字/秒", "hook_type", "hook", "body", "cta",
		"spoken_text", "visual_action", "estimated_seconds",
		"痛点直击", "人群点名", "日常场景", "细节观察", "反常识避坑", "结果前置",
		"左右方位", "抓握", "开头去重", "不是……而是……", "破折号", "大家好",
	} {
		if !strings.Contains(sysPlain, kw) {
			t.Errorf("plain system prompt missing rule %q", kw)
		}
	}
	userPlain := str(plainMsgs[1]["content"])
	if !strings.Contains(userPlain, "细节观察") || !strings.Contains(userPlain, "拿在手里沉甸甸的") {
		t.Fatalf("user prompt missing hook_type/style_reference injection: %s", userPlain)
	}

	autoIn := Input{Count: 1, Config: M{"ratio": "9:16"}, Shot: M{"brief": "洁颜油", "hook_type": HookTypeAuto}}
	autoUser := str(BuildScriptMessages(autoIn, "")[1]["content"])
	if strings.Contains(autoUser, "开场钩子偏好") {
		t.Fatalf("HookTypeAuto should not force hook preference: %s", autoUser)
	}

	imgMsgs := BuildScriptMessages(in, "data:image/png;base64,abc")
	if len(imgMsgs) != 2 {
		t.Fatalf("unexpected image messages len: %d", len(imgMsgs))
	}
	sysImg := str(imgMsgs[0]["content"])
	if !strings.Contains(sysImg, "observed_facts") {
		t.Fatalf("image system prompt missing observed_facts rule: %s", sysImg)
	}
	parts, ok := imgMsgs[1]["content"].([]M)
	if !ok || len(parts) != 2 || str(parts[0]["type"]) != "image_url" || !strings.Contains(str(parts[1]["text"]), "observed_facts") {
		t.Fatalf("unexpected image user parts: %+v", imgMsgs[1]["content"])
	}
}

func TestAliyunThinkingToggleAndImageNoWatermark(t *testing.T) {
	dir := t.TempDir()
	prod := filepath.Join(dir, "prod.png")
	avatar := filepath.Join(dir, "avatar.jpg")
	_ = os.WriteFile(prod, []byte("png-data"), 0600)
	_ = os.WriteFile(avatar, []byte("jpg-data"), 0600)

	// 1. qwen4-35b-a3b / qwen3.7-plus send enable_thinking=false; qwen3-32b-thinking / qwq-32b omit it
	for _, tc := range []struct {
		model     string
		wantField bool
	}{
		{"qwen4-35b-a3b", true},
		{"qwen3.7-plus", true},
		{"qwen3-32b-thinking", false},
		{"qwq-32b", false},
	} {
		var sawField bool
		var gotFalse bool
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body M
			_ = json.NewDecoder(r.Body).Decode(&body)
			v, exists := body["enable_thinking"]
			sawField = exists
			if b, ok := v.(bool); ok && !b {
				gotFalse = true
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"[{\"title\":\"ok\",\"spoken_text\":\"ok\"}]"}}]}`)
		}))
		cl := New("aliyun", M{"base_url": srv.URL, "model": tc.model}, "k")
		_, err := cl.Submit(context.Background(), Input{Provider: "aliyun", Stage: "text", Count: 1, Config: M{"model": tc.model, "ratio": "9:16"}, Shot: M{"brief": "洁颜油"}})
		srv.Close()
		if err != nil {
			t.Fatalf("%s error: %v", tc.model, err)
		}
		if sawField != tc.wantField || (tc.wantField && !gotFalse) {
			t.Fatalf("%s enable_thinking mismatch: saw=%v gotFalse=%v want=%v", tc.model, sawField, gotFalse, tc.wantField)
		}
	}

	// 2. A rejected request must not be resubmitted with different parameters.
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		var body M
		_ = json.NewDecoder(r.Body).Decode(&body)
		if _, hasThinking := body["enable_thinking"]; hasThinking {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":{"message":"unknown parameter enable_thinking"}}`)
			return
		}
		t.Error("request missing the configured option")
	}))
	cl := New("aliyun", M{"base_url": srv.URL, "model": "qwen4-35b-a3b"}, "k")
	_, err := cl.Submit(context.Background(), Input{Provider: "aliyun", Stage: "text", Count: 1, Product: prod, Config: M{"model": "qwen4-35b-a3b", "ratio": "9:16"}, Shot: M{"brief": "洁颜油"}})
	srv.Close()
	if !Definitive(err) || attempts != 1 {
		t.Fatalf("expected one rejection: err=%v attempts=%d", err, attempts)
	}

	// 3. aliyunImage sends watermark=false
	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		_ = json.NewDecoder(r.Body).Decode(&body)
		wm, ok := obj(body["parameters"])["watermark"].(bool)
		if !ok || wm {
			t.Errorf("aliyunImage must set watermark=false: %v", body["parameters"])
		}
		fmt.Fprint(w, `{"output":{"choices":[{"message":{"content":[{"image":"https://example.org/img.png"}]}}]}}`)
	}))
	defer imgSrv.Close()
	imgCl := New("aliyun", M{"base_url": imgSrv.URL, "model": "qwen-image-3.0-pro"}, "k")
	if _, err := imgCl.Submit(context.Background(), Input{Provider: "aliyun", Stage: "image", Avatar: avatar, Product: prod, Config: M{"model": "qwen-image-3.0-pro", "ratio": "9:16"}, Shot: M{"prompt": "scene"}}); err != nil {
		t.Fatalf("aliyunImage failed: %v", err)
	}
}

func TestNextHookTypeAndCrossRunDedup(t *testing.T) {
	if got := NextHookType(nil); got != "痛点直击" {
		t.Fatalf("NextHookType(nil)=%q want 痛点直击", got)
	}
	if got := NextHookType([]string{"痛点直击", "痛点直击"}); got != "人群点名" {
		t.Fatalf("NextHookType([痛点直击x2])=%q want 人群点名", got)
	}
	all := []string{"痛点直击", "人群点名", "日常场景", "细节观察", "反常识避坑", "结果前置", "痛点直击"}
	if got := NextHookType(all); got != "人群点名" {
		t.Fatalf("NextHookType(all+1)=%q want 人群点名", got)
	}

	sys := ScriptSystemPrompt(true, 0)
	if !strings.Contains(sys, "严禁编造或猜测品牌名") {
		t.Fatalf("system prompt missing brand-guessing ban: %s", sys)
	}

	msgs := BuildScriptMessages(Input{
		Count:  1,
		Config: M{"ratio": "9:16"},
		Shot: M{
			"brief":             "绿色瓶身洁颜油",
			"hook_type":         HookTypeAuto,
			"existing_hooks":    []string{"痛点直击"},
			"existing_openings": []string{"每次卸完妆脸上都感觉油乎乎？"},
			"next_hook_type":    "人群点名",
		},
	}, "")
	userText := str(msgs[1]["content"])
	for _, want := range []string{"自动轮换钩子", "人群点名", "每次卸完妆脸上都感觉油乎乎？"} {
		if !strings.Contains(userText, want) {
			t.Errorf("user prompt missing %q in %s", want, userText)
		}
	}
}

func TestTextNetworkErrorIsDefinitiveWithDiagnosticAndPreservesMediaLock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := srv.URL
	srv.Close()

	dir := t.TempDir()
	avatar := filepath.Join(dir, "avatar.jpg")
	if err := os.WriteFile(avatar, []byte("fake-avatar"), 0600); err != nil {
		t.Fatal(err)
	}

	// 1. Stateless text stage turns network failure into Definitive retryable error without "不要直接重新提交".
	txtCl := New("aliyun", M{"base_url": closedURL, "model": "qwen-max"}, "k")
	_, txtErr := txtCl.Submit(context.Background(), Input{
		Provider: "aliyun",
		Stage:    "text",
		Count:    2,
		Config:   M{"model": "qwen-max", "base_url": closedURL, "ratio": "9:16"},
		Shot:     M{"brief": "洁颜油"},
	})
	if txtErr == nil {
		t.Fatal("expected error from closed server")
	}
	if !Definitive(txtErr) {
		t.Fatalf("expected text network error to be Definitive, got %+v", txtErr)
	}
	if strings.Contains(txtErr.Error(), "不要直接重新提交") {
		t.Fatalf("text error should not forbid resubmission: %s", txtErr)
	}
	if !strings.Contains(txtErr.Error(), "请检查网络或代理后重试") || !strings.Contains(txtErr.Error(), "（") {
		t.Fatalf("expected diagnostic cause and retry guidance in text error: %s", txtErr)
	}

	// 2. Paid image stage preserves non-Definitive uncertain lock with diagnostic details.
	imgCl := New("aliyun", M{"base_url": closedURL, "model": "qwen-image-3.0-pro"}, "k")
	_, imgErr := imgCl.Submit(context.Background(), Input{
		Provider: "aliyun",
		Stage:    "image",
		Avatar:   avatar,
		Config:   M{"model": "qwen-image-3.0-pro", "base_url": closedURL, "ratio": "9:16"},
		Shot:     M{"prompt": "scene"},
	})
	if imgErr == nil {
		t.Fatal("expected image error from closed server")
	}
	if Definitive(imgErr) {
		t.Fatalf("image network error must stay non-Definitive: %+v", imgErr)
	}
	if !strings.Contains(imgErr.Error(), "不要直接重新提交") || !strings.Contains(imgErr.Error(), "（") {
		t.Fatalf("image error missing diagnostic or resubmit guard: %s", imgErr)
	}

	// 3. Query strings are scrubbed from unknown net error messages.
	got := describeNetError(fmt.Errorf(`Post "https://example.com/v1?api_key=secret-token": dial failed`))
	if strings.Contains(got, "secret-token") || strings.Contains(got, "api_key") {
		t.Fatalf("describeNetError leaked query string: %q", got)
	}
}

func TestVoiceoverBrollPromptsValidationAndPayloads(t *testing.T) {
	dir := t.TempDir()
	prod := filepath.Join(dir, "product.png")
	avatar := filepath.Join(dir, "avatar.jpg")
	aud := filepath.Join(dir, "voice.wav")
	img1 := filepath.Join(dir, "s1.png")
	img2 := filepath.Join(dir, "s2.png")
	img3 := filepath.Join(dir, "s3.png")
	img4 := filepath.Join(dir, "s4.png")
	for _, p := range []string{prod, avatar, aud, img1, img2, img3, img4} {
		if err := os.WriteFile(p, []byte("fixture-bytes"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Validate enforces product (optional avatar) for image, and strict 3-4 images + no S2V for video.
	cl := New("minimax", M{"model": "MiniMax-H3-Lite", "base_url": "https://api.minimax.cn"}, "k")
	mmImgCfg := M{"model": "image-01", "base_url": "https://api.minimax.cn", "ratio": "9:16"}
	mmVidCfg := M{"model": "MiniMax-H3-Lite", "base_url": "https://api.minimax.cn", "duration": 15, "ratio": "9:16", "resolution": "768P"}
	if err := cl.Validate(Input{Provider: "minimax", Stage: "image", Mode: ModeVoiceoverBroll, Config: mmImgCfg}); err == nil || !strings.Contains(err.Error(), "商品") {
		t.Fatalf("expected missing product error for voiceover_broll image, got %v", err)
	}
	if err := cl.Validate(Input{Provider: "minimax", Stage: "image", Mode: ModeVoiceoverBroll, Config: mmImgCfg, Product: prod}); err == nil || !strings.Contains(err.Error(), "上传实拍") {
		t.Fatalf("MiniMax cannot accept a product reference: %v", err)
	}
	for _, badCount := range [][]string{nil, {img1}, {img1, img2}} {
		if err := cl.Validate(Input{Provider: "minimax", Stage: "video", Mode: ModeVoiceoverBroll, Config: mmVidCfg, Seconds: 12, Images: badCount, Image: img1, Audio: aud}); err == nil {
			t.Fatalf("expected strict 3-4 image error for len=%d", len(badCount))
		}
	}
	for _, images := range [][]string{{img1, img2, img3}, {img1, img2, img3, img4}} {
		in := Input{Provider: "minimax", Stage: "video", Mode: ModeVoiceoverBroll, Config: mmVidCfg, Seconds: 12, Images: images, Audio: aud}
		if cl.Validate(in) == nil {
			t.Fatal("accepted missing storyboard")
		}
		in.Shot = M{"t": "看一下杯身。", "storyboard": []M{{}, {}, {}, {}}[:len(images)]}
		if err := cl.Validate(in); err != nil {
			t.Fatalf("%d-shot storyboard rejected: %v", len(images), err)
		}
	}

	s2vCl := New("aliyun", M{"model": "wan2.2-s2v", "base_url": QwenAPI}, "k")
	if err := s2vCl.Validate(Input{Provider: "aliyun", Stage: "video", Mode: ModeVoiceoverBroll, Seconds: 12, Images: []string{img1, img2, img3}, Audio: aud, Config: M{"model": "wan2.2-s2v", "base_url": QwenAPI, "duration": 15, "ratio": "9:16", "resolution": "720P"}}); err == nil {
		t.Fatal("expected wan2.2-s2v to be rejected in voiceover_broll")
	}

	// 2. Three default shots with clean cuts; authored effects remain optional.
	for _, hasModel := range []bool{false, true} {
		sys := VoiceoverScriptSystemPrompt(true, hasModel)
		if strings.Contains(sys, "硬切转场") {
			t.Fatalf("voiceover system prompt must not contain 硬切转场: %s", sys)
		}
		for _, want := range append([]string{"3–4", "默认 3 镜", "闭", "storyboard", "sound_design"}, StoryboardTransitions...) {
			if !strings.Contains(sys, want) {
				t.Errorf("VoiceoverScriptSystemPrompt(hasModel=%v) missing %q", hasModel, want)
			}
		}
	}

	if cuts := scaleCuts([]int{3, 8, 12, 15}, 10); !slices.Equal(cuts, []int{0, 2, 5, 8, 10}) {
		t.Fatalf("unexpected 10s cut points: %v", cuts)
	}

	// 4. VideoBodyMulti payloads across MiniMax and Aliyun Wan 3.0.
	shot := M{
		"t":            "这款珍珠耳环戴上去显脸小又提气色，日常通勤戴一整天也不会觉得坠耳朵。",
		"sound_design": "柔和清晨室内环境声搭配一点轻柔木吉他纯音乐",
		"storyboard": []M{
			{"time": "0-3s", "shot_type": "微距推镜", "scene": "木桌特写", "visual": "镜头缓推", "sfx": "轻触声"},
			{"time": "3-8s", "shot_type": "半身佩戴", "transition": "动势匹配转场", "scene": "窗边光影", "visual": "人物轻抬手撩发展示耳环且嘴唇闭合", "sfx": "丝绸轻拂声", "use_model": true},
			{"time": "8-12s", "shot_type": "细节横移", "transition": "移焦柔光过渡", "scene": "首饰托盘", "visual": "横移展示光泽", "sfx": "轻放声"},
			{"time": "12-15s", "shot_type": "缓拉定格", "transition": "推拉无缝变焦", "scene": "礼盒氛围", "visual": "缓缓拉远定格", "sfx": "氛围尾音"},
		},
	}
	imgData := []string{"d1", "d2", "d3", "d4"}

	// MiniMax native narration: 4 reference_images, zero reference_audio, <Picture 1..4>, zero 硬切转场.
	mmNative := VideoBodyMulti(Input{
		Provider:     "minimax",
		Mode:         ModeVoiceoverBroll,
		NativeSpeech: true,
		Seconds:      12,
		Config:       M{"model": "MiniMax-H3-Lite", "duration": 15, "ratio": "9:16", "resolution": "768P"},
		Shot:         shot,
	}, imgData, "audio-data")
	mmItems := mmNative["content"].([]M)
	if len(mmItems) != 5 {
		t.Fatalf("expected 1 text + 4 reference_image items in native narration, got %d", len(mmItems))
	}
	mmPrompt := str(mmItems[0]["text"])
	for _, want := range []string{"<Picture 1>", "<Picture 2>", "<Picture 3>", "<Picture 4>", "这款珍珠耳环戴上去显脸小", "柔和清晨室内环境声"} {
		if !strings.Contains(mmPrompt, want) {
			t.Errorf("minimax native prompt missing %q: %s", want, mmPrompt)
		}
	}
	if strings.Contains(mmPrompt, "硬切转场") || strings.Contains(mmPrompt, "<Audio 1>") {
		t.Fatalf("minimax native prompt leaked forbidden cut or audio tag: %s", mmPrompt)
	}

	// Aliyun Wan 3.0 native narration: @图片1..4 and 00:xx timecodes, media contains only reference_images.
	aliNative := VideoBodyMulti(Input{
		Provider:     "aliyun",
		Mode:         ModeVoiceoverBroll,
		NativeSpeech: true,
		Seconds:      12,
		Config:       M{"model": "wan3.0-video", "duration": 15, "ratio": "9:16", "resolution": "720P"},
		Shot:         shot,
	}, imgData, "https://example.com/vo.wav")
	aliInput := obj(aliNative["input"])
	aliMedia := aliInput["media"].([]M)
	if len(aliMedia) != 4 {
		t.Fatalf("expected 4 reference_image items for aliyun native, got %d", len(aliMedia))
	}
	aliPrompt := str(aliInput["prompt"])
	for _, want := range []string{"@图片1", "@图片2", "@图片3", "@图片4", "[0:00-"} {
		if !strings.Contains(aliPrompt, want) {
			t.Errorf("aliyun native prompt missing %q: %s", want, aliPrompt)
		}
	}

	// MiniMax reference voiceover: includes reference_audio and off-screen voiceover directive.
	shot["storyboard"] = shot["storyboard"].([]M)[:3]
	mmReference := VideoBodyMulti(Input{
		Provider:     "minimax",
		Mode:         ModeVoiceoverBroll,
		NativeSpeech: false,
		Seconds:      12,
		Config:       mmVidCfg,
		Shot:         shot,
	}, imgData[:3], "aud-uri")
	referenceItems := mmReference["content"].([]M)
	if len(referenceItems) != 5 { // 1 text + 3 images + 1 audio
		t.Fatalf("expected 5 content items for MiniMax reference voiceover, got %d", len(referenceItems))
	}
	if referenceItems[4]["role"] != "reference_audio" || obj(referenceItems[4]["audio_url"])["url"] != "aud-uri" {
		t.Fatalf("expected trailing reference_audio item, got %+v", referenceItems[4])
	}
	referencePrompt := str(referenceItems[0]["text"])
	for _, want := range []string{"<Picture 1>", "<Picture 2>", "<Picture 3>", "<Audio 1>", "off-screen voiceover", "静默闭口"} {
		if !strings.Contains(referencePrompt, want) {
			t.Errorf("MiniMax reference prompt missing %q: %s", want, referencePrompt)
		}
	}
}
