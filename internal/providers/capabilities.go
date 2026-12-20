package providers

import "strings"

const (
	ModeTalkingHead    = "talking_head"
	ModeVoiceoverBroll = "voiceover_broll"

	MinStoryboardShots = 3
	MaxStoryboardShots = 4

	DefaultTransition = "自然直切"
)

// StoryboardTransitions keeps authored effects available alongside the default clean cut.
var StoryboardTransitions = []string{
	DefaultTransition,
	"动势匹配转场",
	"移焦柔光过渡",
	"快速甩镜转场",
	"推拉无缝变焦",
	"前景遮挡转场",
}

// NormalizeTransition resolves a transition preset label to a supported commercial transition name.
func NormalizeTransition(t string) string {
	s := strings.TrimSpace(t)
	if member(StoryboardTransitions, s) {
		return s
	}
	return DefaultTransition
}

// TransitionDirective converts a Chinese transition preset into explicit film-language direction for video models.
func TransitionDirective(t string) string {
	switch NormalizeTransition(t) {
	case "动势匹配转场":
		return "顺滑承接上镜运动势能，通过动势匹配转场（Match Cut on motion）无缝过渡"
	case "移焦柔光过渡":
		return "通过浅景深柔焦散景与自然光线轻拂扫过（Rack Focus / Light Leak）顺滑过渡"
	case "快速甩镜转场":
		return "通过短促干净的动态甩镜（Whip Pan with brief motion blur）自然切入"
	case "推拉无缝变焦":
		return "通过镜组推拉无缝变焦（Seamless Zoom Push-through）自然衔接"
	case "前景遮挡转场":
		return "通过前景手部或物体自然掠过遮挡一瞬（Natural Occlusion Wipe）无缝切换"
	default:
		return "在语意或动作落点自然直切，保持运动方向一致"
	}
}

var SupportedVendors = []string{"aliyun", "minimax"}

func NormalizeVendor(p string) string {
	switch p {
	case "aliyun", "minimax":
		return p
	default:
		return ""
	}
}

func VendorLabel(p string) string {
	switch NormalizeVendor(p) {
	case "aliyun":
		return "千问"
	case "minimax":
		return "MiniMax"
	default:
		return p
	}
}

// Capability is shared by UI controls and preflight validation.
type Capability struct {
	Ready            bool
	Resolutions      []string
	ProductReference bool
	AudioReference   bool
	Duration         int
}

// The domestic H3 Create API has a closed model and resolution list.
func h3Resolutions(id string) []string {
	switch id {
	case "minimax-h3":
		return []string{"768P", "2K"}
	case "minimax-h3-lite", "minimax-h3-highspeed", "minimax-h3-max":
		return []string{"480P", "768P"}
	}
	return nil
}

func Describe(provider, stage, model string) Capability {
	v := NormalizeVendor(provider)
	if v == "" || strings.TrimSpace(model) == "" {
		return Capability{}
	}
	id := strings.ToLower(strings.TrimSpace(model))
	if strings.HasPrefix(id, "minimax-h3") {
		r := h3Resolutions(id)
		if v != "minimax" || stage != "video" || r == nil {
			return Capability{}
		}
		return Capability{Ready: true, Resolutions: r, AudioReference: true, ProductReference: true, Duration: 15}
	}
	if strings.HasPrefix(id, "happywan") {
		if stage != "video" || !IsHappyWan(v, id) {
			return Capability{}
		}
		r := []string{"480P", "720P", "1080P"}
		if id == "happywan-prime" {
			r = append(r, "4K")
		}
		return Capability{Ready: true, Resolutions: r, AudioReference: true, ProductReference: true, Duration: 45}
	}
	// A model listing isn't proof that a particular wire protocol works.
	// Catch obvious mismatches while leaving opaque deployment IDs editable.
	if stage == "voice" || stage == "audio" || stage == "enroll" {
		return Capability{Ready: member(MediaModels(v, "voice"), model)}
	}
	if stage != "video" {
		if category := ClassifyModel(v, id, "", nil); category != "" && category != stage {
			return Capability{}
		}
	}
	if stage == "image" || stage == "video" {
		switch {
		case id == "image-01":
			if v != "minimax" {
				return Capability{}
			}
		case strings.HasPrefix(id, "qwen-image"), strings.HasPrefix(id, "wan"):
			if v != "aliyun" {
				return Capability{}
			}
		}
	}
	switch stage {
	case "text":
		return Capability{Ready: true, ProductReference: modelSupportsVision(v, model)}
	case "image":
		return Capability{Ready: true, ProductReference: v == "aliyun"}
	case "video":
		if IsWan3(v, id) {
			return Capability{Ready: true, Resolutions: []string{"480P", "720P", "1080P"}, AudioReference: true, ProductReference: true, Duration: 30}
		}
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
