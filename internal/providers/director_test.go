package providers

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestPerformancePlanUsesMeasuredSpeechAndPhrasing(t *testing.T) {
	in := videoInput()
	in.Seconds = 11.48
	in.Shot = M{"t": "看到了吗？瓶盖上有一圈细纹。你更喜欢哪种？", "estimated_seconds": 15}
	plain := PerformancePlan(in)
	if !strings.Contains(plain, "疑问") || strings.Contains(plain, "商品") || !strings.Contains(plain, "等回应") {
		t.Fatalf("wrong direction without a product: %s", plain)
	}
	in.Product = "product.jpg"
	plan := PerformancePlan(in)
	if !strings.Contains(plan, "商品") || strings.ContainsAny(plan, "拿抓握指") {
		t.Fatalf("expected a visual cue without hand contact: %s", plan)
	}
	// Four spoken characters and a question pause out of 24 total units.
	if !strings.HasPrefix(plan, "0–2.87秒 ") || !strings.Contains(plan, "–11.48秒 ") {
		t.Fatalf("timing was not based on phrase weights and actual audio: %s", plan)
	}
	in.Shot["t"] = "你也注意到这个地方了吗？瓶盖上有一圈细纹。你更喜欢哪种？"
	if strings.HasPrefix(PerformancePlan(in), "0–2.87秒 ") {
		t.Fatal("a longer opening should shift the first boundary")
	}
	in.Shot["t"] = "每天出门前，记得先看清楚。这样就行了。"
	if got := PerformancePlan(in); !strings.Contains(got, "日常") || !strings.Contains(got, "关键") || strings.Contains(got, "商品") {
		t.Fatalf("ignored change in meaning: %s", got)
	}
}

func TestPerformancePlanWireAndStyle(t *testing.T) {
	for _, tc := range []struct{ vendor, model, pic, audio string }{
		{"aliyun", "happywan", "@图1", "@音频1"},
		{"aliyun", "wan3.0-video", "@图片1", "@音频1"},
		{"minimax", "MiniMax-H3-Lite", "<Picture 1>", "<Audio 1>"},
	} {
		in := Input{Provider: tc.vendor, Config: M{"model": tc.model}, Seconds: 10.6,
			Shot: M{"t": "你平常怎么选？瓶盖上的纹路很清楚。再看看你喜欢哪种。"}}
		defaultPlan := PerformancePlan(in)
		for _, authored := range []bool{false, true} {
			if authored {
				in.Shot["motion"] = "全程平视镜头，双手不动"
			}
			plans := make(map[string]bool)
			for _, style := range []string{"自然交流", "温柔分享", "利落讲解"} {
				in.Shot["performance_style"] = style
				plan := PerformancePlan(in)
				if plan == "" || plans[plan] || plan != PerformancePlan(in) {
					t.Fatalf("missing, unchanged or unstable %s plan: %s", style, plan)
				}
				plans[plan] = true
				if !authored && style == "自然交流" && plan != defaultPlan {
					t.Fatal("missing style should use natural conversation")
				}
				body := VideoBodyMulti(in, []string{"photo"}, "audio")
				prompt := str(obj(body["input"])["prompt"])
				if tc.vendor == "minimax" {
					prompt = str(body["content"].([]M)[0]["text"])
				}
				for _, want := range []string{plan, style, tc.pic, tc.audio, "末尾约 0.40 秒", "包装印刷", "皮肤纹理"} {
					if !strings.Contains(prompt, want) {
						t.Errorf("missing %q in %s", want, prompt)
					}
				}
				if authored && (!strings.Contains(prompt, "全程平视镜头，双手不动") || strings.Contains(prompt, "看向商品") || strings.Contains(plan, "抬眉")) {
					t.Errorf("overrode authored motion: %s", prompt)
				}
			}
		}
	}
}

func TestPerformancePlanKeepsAuthoredBlocking(t *testing.T) {
	in := videoInput()
	in.Product = "product.jpg"
	in.Shot = M{"t": "平常怎么选？看看包装上的细纹。你更喜欢哪种？",
		"motion": "开场平视镜头，讲到细节时保持目光稳定，末句放松肩颈。"}
	plan := PerformancePlan(in)
	if !strings.Contains(plan, "开场平视镜头") || !strings.Contains(plan, "讲到细节时保持目光稳定") ||
		!strings.Contains(plan, "末句放松肩颈") || strings.Contains(plan, "看一眼") {
		t.Fatalf("lost authored cues: %s", plan)
	}
	in.Shot["motion"] = "0–5秒平视镜头，5–12秒保持原姿势"
	prompt := videoPrompt(in, in.Provider)
	if strings.Count(prompt, str(in.Shot["motion"])) != 1 || strings.Contains(prompt, "末句放松肩颈") {
		t.Fatalf("changed explicit timing or used stale visual action: %s", prompt)
	}
}

func TestPerformancePlanBoundaries(t *testing.T) {
	in := Input{Provider: "aliyun", Config: M{"model": "happywan"}, Product: "product.jpg",
		Shot: M{"t": strings.Repeat("嗯，看看吧！这圈细纹，记得看清楚。", 8)}}
	for _, seconds := range []float64{2, 3.9, 4, 6.2, 12.34, 25, 45} {
		in.Seconds = seconds
		plan := PerformancePlan(in)
		beats := strings.Split(plan, "；")
		if len(beats) > 5 || (seconds < 4 && len(beats) != 1) || strings.Count(plan, "短暂看一眼") > 1 {
			t.Fatalf("overdirected %.2fs: %s", seconds, plan)
		}
		var previous float64
		for _, beat := range beats {
			span, action, _ := strings.Cut(beat, "秒 ")
			left, right, _ := strings.Cut(span, "–")
			start, err1 := strconv.ParseFloat(left, 64)
			end, err2 := strconv.ParseFloat(right, 64)
			if err1 != nil || err2 != nil || action == "" || start != previous || end-start < 1.59 {
				t.Fatalf("bad boundaries: %s", plan)
			}
			previous = end
		}
		if previous != seconds {
			t.Fatalf("wrong end: %s", plan)
		}
	}
	for _, seconds := range []float64{0, -1, 45.01, math.NaN(), math.Inf(1)} {
		in.Seconds = seconds
		if PerformancePlan(in) != "" {
			t.Fatalf("invented a schedule for %v", seconds)
		}
	}
	in.Seconds, in.Mode = 8, ModeVoiceoverBroll
	if PerformancePlan(in) != "" {
		t.Fatal("B-roll should not direct a speaker")
	}

}

func TestDirectedTextContractAndNativeSpeech(t *testing.T) {
	in := Input{Count: 1, Provider: "aliyun", Config: M{"model": "wan3.0-video"}, Seconds: 18, NativeSpeech: true,
		Shot: M{"brief": "杯身有细纹", "performance_style": "温柔分享", "t": "你看这里。杯身有一圈细纹。你喜欢这种吗？"}}
	messages := BuildScriptMessages(in, "")
	sys, user := str(messages[0]["content"]), str(messages[1]["content"])
	for _, want := range []string{"不能从外观推导效果", "`scene`", "`visual_action`", "`spoken_text`", "纯 JSON 数组", "不凭空安排手部接触"} {
		if !strings.Contains(sys, want) {
			t.Errorf("script direction missing %q", want)
		}
	}
	if !strings.Contains(user, "温柔分享") || !strings.Contains(user, "轻声") {
		t.Fatalf("missing script style: %s", user)
	}
	plan := PerformancePlan(in)
	prompt := videoPrompt(in, in.Provider)
	if plan == "" || !strings.Contains(prompt, plan) || strings.Contains(prompt, "@音频") {
		t.Fatalf("bad native speech direction: %s", prompt)
	}
	in.Mode = ModeVoiceoverBroll
	if strings.Contains(str(BuildScriptMessages(in, "")[1]["content"]), "温柔分享") {
		t.Fatal("talking-head direction leaked into a storyboard")
	}
}
