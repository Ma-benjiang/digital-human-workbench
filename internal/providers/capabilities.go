package providers

import "strings"

const (
	ModeTalkingHead    = "talking_head"
	ModeVoiceoverBroll = "voiceover_broll"

	VoiceoverAudioMix    = "ambient_bgm_mix"
	VoiceoverAudioNative = "native_voiceover"

	MinStoryboardShots = 3
	MaxStoryboardShots = 4

	DefaultTransition = "动势匹配转场"
)

// StoryboardTransitions enumerates cinematic in-camera commercial video transitions for multi-scene B-roll cuts.
var StoryboardTransitions = []string{
	"动势匹配转场",
	"移焦柔光过渡",
	"快速甩镜转场",
	"推拉无缝变焦",
	"前景遮挡转场",
}

// NormalizeTransition resolves a transition preset label to a supported commercial transition name.
func NormalizeTransition(t string) string {
	s := strings.TrimSpace(t)
	switch {
	case s == "移焦柔光过渡" || strings.Contains(s, "移焦") || strings.Contains(s, "柔光") || strings.Contains(strings.ToLower(s), "rack") || strings.Contains(strings.ToLower(s), "light"):
		return "移焦柔光过渡"
	case s == "快速甩镜转场" || strings.Contains(s, "甩镜") || strings.Contains(strings.ToLower(s), "whip"):
		return "快速甩镜转场"
	case s == "推拉无缝变焦" || strings.Contains(s, "变焦") || strings.Contains(s, "推拉") || strings.Contains(strings.ToLower(s), "zoom"):
		return "推拉无缝变焦"
	case s == "前景遮挡转场" || strings.Contains(s, "遮挡") || strings.Contains(strings.ToLower(s), "occlusion") || strings.Contains(strings.ToLower(s), "wipe"):
		return "前景遮挡转场"
	default:
		return DefaultTransition
	}
}

// TransitionDirective converts a Chinese transition preset into explicit film-language direction for video models.
func TransitionDirective(t string) string {
	switch NormalizeTransition(t) {
	case "移焦柔光过渡":
		return "通过浅景深柔焦散景与自然光线轻拂扫过（Rack Focus / Light Leak）顺滑过渡"
	case "快速甩镜转场":
		return "通过短促干净的动态甩镜（Whip Pan with brief motion blur）自然切入"
	case "推拉无缝变焦":
		return "通过镜组推拉无缝变焦（Seamless Zoom Push-through）自然衔接"
	case "前景遮挡转场":
		return "通过前景手部或物体自然掠过遮挡一瞬（Natural Occlusion Wipe）无缝切换"
	default:
		return "顺滑承接上镜运动势能，通过动势匹配转场（Match Cut on motion）无缝过渡"
	}
}

var SupportedVendors = []string{"aliyun", "minimax", "volcengine"}

// NormalizeMode maps project mode values to a supported creation category, defaulting legacy projects to talking_head.
func NormalizeMode(m string) string {
	switch strings.TrimSpace(strings.ToLower(m)) {
	case ModeVoiceoverBroll:
		return ModeVoiceoverBroll
	default:
		return ModeTalkingHead
	}
}

// ModeLabel returns the user-facing Chinese label for a creation category.
func ModeLabel(m string) string {
	if NormalizeMode(m) == ModeVoiceoverBroll {
		return "不出镜旁白带货"
	}
	return "数字人口播"
}

// NormalizeVoiceoverAudioMode maps the voiceover B-roll audio generation strategy to a valid mode.
func NormalizeVoiceoverAudioMode(m string) string {
	switch strings.TrimSpace(strings.ToLower(m)) {
	case VoiceoverAudioNative:
		return VoiceoverAudioNative
	default:
		return VoiceoverAudioMix
	}
}

// IsAliyunS2V reports whether the provider/model targets Aliyun's audio-driven lip-sync model (e.g. wan2.2-s2v).
func IsAliyunS2V(provider, model string) bool {
	return NormalizeVendor(provider) == "aliyun" && strings.Contains(strings.ToLower(strings.TrimSpace(model)), "s2v")
}

func NormalizeVendor(p string) string {
	switch p {
	case "aliyun", "wan":
		return "aliyun"
	case "minimax":
		return "minimax"
	case "volcengine", "doubao", "seedance":
		return "volcengine"
	default:
		return ""
	}
}

func VendorLabel(p string) string {
	switch NormalizeVendor(p) {
	case "aliyun":
		return "阿里百炼"
	case "minimax":
		return "MiniMax"
	case "volcengine":
		return "字节火山引擎"
	default:
		return p
	}
}

// Capability is shared by UI controls and preflight validation.
type Capability struct {
	Ready          bool
	Resolutions    []string
	AudioReference bool
	AudioDriven    bool
	Duration       int
}

func Describe(provider, stage, model string) Capability {
	v := NormalizeVendor(provider)
	if v == "" {
		return Capability{}
	}
	switch stage {
	case "text", "image", "audio", "enroll":
		return Capability{Ready: true}
	case "video":
		if v == "minimax" {
			var r []string
			switch model {
			case "MiniMax-H3":
				r = []string{"768P", "2K"}
			case "MiniMax-H3-Lite", "MiniMax-H3-Highspeed", "MiniMax-H3-Max":
				r = []string{"480P", "768P"}
			default:
				r = []string{"480P", "720P", "768P", "1080P", "2K"}
			}
			return Capability{Ready: true, Resolutions: r, AudioReference: true, Duration: 15}
		}
		if IsAliyunS2V(v, model) {
			return Capability{Ready: true, Resolutions: []string{"480P", "720P"}, AudioReference: true, AudioDriven: true, Duration: 20}
		}
		return Capability{Ready: true, Resolutions: []string{"480P", "720P", "1080P"}, AudioReference: true, Duration: 15}
	}
	return Capability{}
}

func member(values []string, s string) bool {
	for _, v := range values {
		if v == s {
			return true
		}
	}
	return false
}
