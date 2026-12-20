package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestProjectFrameAcrossRequests(t *testing.T) {
	for _, tc := range []struct{ ratio, orientation, ali string }{
		{"9:16", "竖屏", "720*1280"},
		{"16:9", "横屏", "1280*720"},
		{"1:1", "方形", "1024*1024"},
		{"3:4", "竖屏", "864*1152"},
		{"4:3", "横屏", "1152*864"},
	} {
		for _, vendor := range []string{"aliyun", "minimax"} {
			in := videoInput()
			in.Provider = vendor
			in.Config["ratio"] = tc.ratio
			want := tc.ratio
			if vendor == "aliyun" {
				in.Config["model"], in.Config["resolution"] = "wan3.0-video", "720P"
				want = tc.ali
			} else {
				in.Config["model"] = "MiniMax-H3"
			}
			if got, err := ImageSize(in); err != nil || got != want {
				t.Fatalf("%s %s: got %q, %v; want %q", vendor, tc.ratio, got, err, want)
			}
			for _, mode := range []string{ModeTalkingHead, ModeVoiceoverBroll} {
				in.Mode = mode
				images := []string{"1"}
				if mode == ModeVoiceoverBroll {
					images = []string{"1", "2", "3"}
					in.NativeSpeech, in.Audio = true, ""
					in.Shot["storyboard"] = []M{{"scene": "全貌"}, {"scene": "细节"}, {"scene": "收尾"}}
				}
				system := str(BuildScriptMessages(in, "")[0]["content"])
				body := VideoBodyMulti(in, images, "voice")
				if body == nil {
					t.Fatalf("missing %s %s request", vendor, mode)
				}
				var prompt, ratio string
				if vendor == "aliyun" {
					prompt, ratio = str(obj(body["input"])["prompt"]), str(obj(body["parameters"])["ratio"])
				} else {
					prompt, ratio = str(body["content"].([]M)[0]["text"]), str(body["ratio"])
				}
				if ratio != tc.ratio {
					t.Errorf("wire ratio %q != %q", ratio, tc.ratio)
				}
				for _, text := range []string{system, prompt} {
					if !strings.Contains(text, tc.ratio+" "+tc.orientation) || (tc.ratio != "9:16" && strings.Contains(text, "9:16")) {
						t.Errorf("%s %s: conflicting frame: %s", vendor, mode, text)
					}
				}
				if mode == ModeTalkingHead {
					for _, phrase := range []string{"一镜到底", "自然呼吸", "原速", "停顿", "允许静止"} {
						if !strings.Contains(prompt, phrase) {
							t.Errorf("missing %s: %s", phrase, prompt)
						}
					}
				} else if strings.Count(prompt, "自然直切") != 2 || strings.Contains(prompt, "甩镜") {
					t.Errorf("unexpected default transitions: %s", prompt)
				}
			}
		}
	}
}

func TestImageReferenceOrderAndSizeOnWire(t *testing.T) {
	dir := t.TempDir()
	product, avatar := filepath.Join(dir, "product.png"), filepath.Join(dir, "avatar.png")
	for _, path := range []string{product, avatar} {
		if err := os.WriteFile(path, []byte(filepath.Base(path)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, _ := DataURL(product, 30)
	a, _ := DataURL(avatar, 30)
	for _, tc := range []struct {
		mode, avatar, product string
		want                  []string
	}{
		{ModeVoiceoverBroll, "", product, []string{p}},
		{ModeVoiceoverBroll, avatar, product, []string{p, a}},
		{ModeTalkingHead, avatar, product, []string{a, p}},
		{ModeTalkingHead, avatar, "", []string{a}},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body M
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				return
			}
			var refs []string
			var prompt string
			if r.URL.Path != "/services/aigc/multimodal-generation/generation" || r.Header.Get("X-DashScope-Async") != "" {
				t.Errorf("expected synchronous reference image editing, got %s %v", r.URL.Path, r.Header.Get("X-DashScope-Async"))
			}
			if obj(body["parameters"])["size"] != "720*1280" {
				t.Errorf("wrong Qwen size: %v", body)
			}
			msg := obj(obj(body["input"])["messages"].([]any)[0])
			for _, part := range msg["content"].([]any) {
				if img := str(obj(part)["image"]); img != "" {
					refs = append(refs, img)
				} else {
					prompt = str(obj(part)["text"])
				}
			}
			fmt.Fprint(w, `{"output":{"choices":[{"message":{"content":[{"image":"https://example.org/img.png"}]}}]}}`)
			if !slices.Equal(refs, tc.want) || !strings.Contains(prompt, "9:16 竖屏") || !strings.Contains(prompt, "商品实拍") {
				t.Errorf("%s: wrong reference order or prompt: %v %s", tc.mode, refs, prompt)
			}
			for i, ref := range refs {
				role := map[string]string{a: "人物参考", p: "商品参考"}[ref]
				if !strings.Contains(prompt, fmt.Sprintf("图%d为%s", i+1, role)) {
					t.Errorf("attachment %d does not match its role: %s", i+1, prompt)
				}
			}
			if len(refs) == 1 && strings.Contains(prompt, "图2") {
				t.Errorf("missing attachment referenced: %s", prompt)
			}
			if tc.product != "" && !strings.Contains(prompt, "原包装") {
				t.Errorf("product reference missing packaging: %s", prompt)
			}
			if (tc.mode == ModeTalkingHead) != strings.Contains(prompt, "嘴部清晰无遮挡") ||
				(tc.mode == ModeVoiceoverBroll) != strings.Contains(prompt, "静默闭口") {
				t.Errorf("incorrect speaker direction: %s", prompt)
			}
		}))
		cfg := M{"base_url": srv.URL, "ratio": "9:16", "model": "qwen-image-3.0-pro"}
		in := Input{Provider: "aliyun", Stage: "image", Mode: tc.mode, Avatar: tc.avatar, Product: tc.product, Config: cfg, Shot: M{"prompt": "商品实拍"}}
		_, err := New(in.Provider, cfg, "test").Submit(context.Background(), in)
		srv.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestGenerativeVideoRespectsAudioAndShotIntent(t *testing.T) {
	in := videoInput()
	in.Seconds = 11.48
	in.Shot = M{"t": "瓶盖上有一圈细纹。", "motion": "看向杯子再抬眼"}
	body := VideoBodyMulti(in, []string{"portrait"}, "voice")
	prompt := str(body["content"].([]M)[0]["text"])
	for _, want := range []string{"<Audio 1>原速", "瓶盖上有一圈细纹。", "看向杯子再抬眼", "皮肤纹理", "包装印刷", "手指", "自然闭口", "末尾约 0.52 秒"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("missing %q: %s", want, prompt)
		}
	}
	if body["duration"] != 12 || body["aigc_watermark"] != false || strings.Contains(prompt, "点头") || strings.Contains(prompt, "仅择一处") {
		t.Fatalf("wrong duration, watermark or imposed motion: %v", body)
	}
	in.Seconds = 15
	in.Shot = nil // Uploaded audio without a transcript.
	full := VideoBodyMulti(in, []string{"portrait"}, "voice")["content"].([]M)[0]["text"].(string)
	if strings.Contains(full, "末尾约") || strings.Contains(full, "台词") || !strings.Contains(full, "自然闭口") {
		t.Errorf("invented time or dialogue for full-length audio: %s", full)
	}

	in.Provider, in.Mode, in.Seconds = "aliyun", ModeVoiceoverBroll, 11.48
	in.Config["model"], in.Config["resolution"] = "wan3.0-video", "720P"
	in.Shot = M{
		"t":            "瓶盖上有一圈细纹。",
		"sound_design": "只有室内底噪",
		"storyboard": []M{
			{"time": "0-4s", "scene": "木桌上的瓶子"},
			{"time": "4-8s", "scene": "瓶盖纹理特写", "visual": "镜头向右缓移"},
			{"time": "8-12s", "scene": "瓶子全貌", "transition": "快速甩镜转场"},
		},
	}
	for _, native := range []bool{false, true} {
		in.NativeSpeech = native
		body := VideoBodyMulti(in, []string{"wide", "detail", "end"}, "voice")
		input, params := obj(body["input"]), obj(body["parameters"])
		prompt, media := str(input["prompt"]), input["media"].([]M)
		for _, want := range []string{"[0:04-0:08]", "@图片2为画面基准，场景：瓶盖纹理特写，镜头向右缓移", "只有室内底噪", "瓶盖上有一圈细纹。"} {
			if !strings.Contains(prompt, want) {
				t.Errorf("native=%v: missing %q: %s", native, want, prompt)
			}
		}
		if params["duration"] != 12 || params["watermark"] != false || strings.Count(prompt, "甩镜") != 1 || strings.Count(prompt, "自然直切") != 1 || strings.Contains(prompt, "音乐") {
			t.Errorf("altered cut, soundtrack, duration or watermark: %v", body)
		}
		if strings.Contains(prompt, "@音频1") == native || strings.Contains(prompt, "句尾停顿") == native {
			t.Errorf("native=%v: incorrect narration: %s", native, prompt)
		}
		if (!native && (len(media) != 4 || media[3]["url"] != "voice")) || (native && len(media) != 3) {
			t.Errorf("native=%v: wrong references %v", native, media)
		}
	}
}

func TestScriptMessagesGroundClaimsAndPace(t *testing.T) {
	for _, mode := range []string{ModeTalkingHead, ModeVoiceoverBroll} {
		in := Input{Mode: mode, Count: 1, Config: M{"ratio": "9:16"}, Shot: M{"style_reference": "这只拿着真轻。"}}
		sys := str(BuildScriptMessages(in, "data:image/png;base64,abc")[0]["content"])
		for _, want := range []string{"图文冲突", "不虚构亲测", "4.5 字/秒", "句尾停顿", "不加快语速"} {
			if !strings.Contains(sys, want) {
				t.Errorf("%s: missing guidance %q", mode, want)
			}
		}
		if mode == ModeVoiceoverBroll {
			in.Avatar = "avatar.png"
			withModel := str(BuildScriptMessages(in, "")[0]["content"])
			if !strings.Contains(sys, "均设为 false") || strings.Contains(withModel, "均设为 false") || !strings.Contains(withModel, "use_model: true") {
				t.Error("model direction must match configured references")
			}
		}
	}
	long := str(BuildScriptMessages(Input{Mode: ModeTalkingHead, Count: 1, TargetSeconds: 30, Config: M{"ratio": "9:16"}}, "")[0]["content"])
	if !strings.Contains(long, "30 秒短口播") || !strings.Contains(long, "建议 96–112 个汉字") || strings.Contains(long, "48–56") {
		t.Fatalf("chosen duration did not change the writing budget: %s", long)
	}
}

func TestPreflightRejectsWithoutSubmitting(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("unexpected network request")
	}))
	defer srv.Close()
	check := func(in Input, reason string) {
		t.Helper()
		c := New(in.Provider, M{"base_url": srv.URL}, "test")
		preflight := c.Validate(in)
		_, submit := c.Submit(context.Background(), in)
		if !Definitive(preflight) || !Definitive(submit) || submit.Error() != preflight.Error() || !strings.Contains(submit.Error(), reason) {
			t.Errorf("%s: expected %q in both errors: %v, %v", in.Stage, reason, preflight, submit)
		}
	}
	for _, mode := range []string{ModeTalkingHead, ModeVoiceoverBroll} {
		check(Input{Stage: "image", Provider: "minimax", Mode: mode, Config: M{"model": "image-01", "ratio": "9:16"}, Avatar: "a", Product: "p"}, "上传实拍场景图")
	}
	for _, stage := range []string{"text", "image", "video"} {
		in := videoInput()
		in.Stage = stage
		in.Config["model"] = map[string]string{"text": "MiniMax-M2.7", "image": "image-01", "video": "MiniMax-H3-Lite"}[stage]
		in.Config["ratio"] = "7:3"
		check(in, "画幅")
		delete(in.Config, "ratio")
		check(in, "画幅")
	}
	for _, vendor := range []string{"aliyun", "minimax"} {
		if size, err := ImageSize(Input{Provider: vendor, Stage: "image"}); size != "" || !Definitive(err) {
			t.Errorf("%s: missing ratio returned %q, %v", vendor, size, err)
		}
	}
	check(Input{Stage: "video", Provider: "aliyun", Config: M{"model": "wan2.2-s2v", "resolution": "720P"}}, "不兼容")
	check(Input{Stage: "text", Count: 1, Provider: "minimax", Product: "p", Config: M{"model": "MiniMax-Text-01", "ratio": "9:16"}}, "看图")
	check(Input{Stage: "text", Count: 1, Provider: "aliyun", Product: "missing.png", Config: M{"model": "qwen-vl-max", "ratio": "9:16"}}, "读取")
	in := videoInput()
	in.Mode = ModeVoiceoverBroll
	in.NativeSpeech, in.Audio = true, ""
	in.Images = []string{"one", "two", "three", "four"}
	for _, in.Seconds = range []float64{3.2, 6.4, 7.99} {
		check(in, "至少")
		if body := VideoBodyMulti(in, in.Images, ""); body != nil {
			t.Errorf("built a rushed request: %v", body)
		}
	}
	in.Seconds = 12
	in.Shot["storyboard"] = []M{{"time": "0-4s"}, {"time": "4-8s"}, {"time": "8-12s"}}
	check(in, "一一对应")
	in.Images = in.Images[:3]
	for _, bad := range []string{"5-8s", "3-8s", "4-5s", "4-8s 另切", ""} {
		in.Shot["storyboard"].([]M)[1]["time"] = bad
		check(in, "时间码")
	}
}

func TestStoryboardTimingAndAuthoredCuts(t *testing.T) {
	in := videoInput()
	in.Mode = ModeVoiceoverBroll
	in.NativeSpeech, in.Audio = true, ""
	in.Shot["storyboard"] = []any{
		M{"time": "0-3s"}, M{"time": "3-8s", "transition": "动势匹配转场"},
		M{"time": "8-12s"}, M{"time": "12-15s", "transition": "快速甩镜转场"},
	}
	for _, tc := range []struct {
		seconds float64
		want    []int
	}{
		{8, []int{0, 2, 4, 6, 8}},
		{8.1, []int{0, 2, 5, 7, 9}},
		{14.8, []int{0, 3, 8, 12, 15}},
	} {
		in.Seconds = tc.seconds
		if cuts, err := storyboardPlan(in, 4); err != nil || !slices.Equal(cuts, tc.want) {
			t.Fatalf("duration %v cuts %v, err %v", in.Seconds, cuts, err)
		}
	}
	prompt := voiceoverVideoPrompt(in, "minimax", 4)
	for _, expected := range []string{"动势匹配转场", "自然直切", "甩镜", "<Picture 4>"} {
		if !strings.Contains(prompt, expected) {
			t.Errorf("missing %q: %s", expected, prompt)
		}
	}
	in.Seconds = 6.4
	in.Shot = M{"storyboard": []M{{}, {}, {}}}
	if cuts, err := storyboardPlan(in, 3); err != nil || !slices.Equal(cuts, []int{0, 2, 5, 7}) {
		t.Errorf("three-shot plan should fit: %v %v", cuts, err)
	}
}

func TestModelRoutingGuards(t *testing.T) {
	if Describe("aliyun", "video", "wan2.2-s2v").Ready {
		t.Error("accepted an unsupported video protocol")
	}
	if Describe("aliyun", "video", "qwen-plus").Ready || Describe("aliyun", "video", "wan2.6-i2v").Ready || Describe("aliyun", "video", "MiniMax-H3").Ready || Describe("minimax", "image", "image-01").ProductReference {
		t.Error("unsupported request advertised as ready")
	}
	if ClassifyModel("aliyun", "custom-123", "", nil) != "" || ClassifyModel("aliyun", "wan2.6-i2i", "", nil) != "image" || ClassifyModel("minimax", "speech3-test", "", nil) != "voice" {
		t.Error("incorrect model modality")
	}
	in := videoInput()
	in.Seconds = 3.2
	in.Config["model"] = "MiniMax-H3-Maximum-Custom"
	if VideoDuration(in) != 4 {
		t.Error("custom ID accidentally received the H3-Max minimum")
	}
}

func TestMiniMaxBrollPreservesImageOrder(t *testing.T) {
	in := videoInput()
	in.Mode = ModeVoiceoverBroll
	in.NativeSpeech, in.Audio = true, ""
	in.Shot["storyboard"] = []M{{}, {}, {}}
	dir := t.TempDir()
	var want []string
	for _, name := range []string{"one.png", "two.png", "three.png"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		in.Images = append(in.Images, path)
		url, _ := DataURL(path, 30)
		want = append(want, url)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		var got []string
		for _, item := range body["content"].([]any)[1:] {
			got = append(got, str(obj(obj(item)["image_url"])["url"]))
		}
		if !slices.Equal(got, want) {
			t.Errorf("wrong reference sequence: %v", got)
		}
		fmt.Fprint(w, `{"task_id":"video"}`)
	}))
	defer srv.Close()
	in.Config["base_url"] = srv.URL
	if _, err := New(in.Provider, in.Config, "test").Submit(context.Background(), in); err != nil {
		t.Fatal(err)
	}
}
