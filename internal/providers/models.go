package providers

import (
	"context"
	"strings"
)

const (
	qwenHost    = "https://cn-beijing.maas.qianwenaiapi.com"
	QwenAPI     = qwenHost + "/api/v1"
	QwenChatAPI = qwenHost + "/compatible-mode/v1"
	MiniMaxAPI  = "https://api.minimax.cn"
)

// The chat-compatible /models endpoints can omit the entire media catalog.
// Include only the model IDs served by the protocols this app implements.
func MediaModels(vendor, stage string) []string {
	switch vendor {
	case "aliyun":
		switch stage {
		case "video":
			return []string{"wan3.0-video", "wan3.0-video-prime", "happywan", "happywan-prime"}
		case "image":
			return []string{
				"qwen-image-3.0-pro", "qwen-image-3.0", "qwen-image-2.1-pro", "qwen-image-2.1-turbo",
				"qwen-image-2.0-pro", "qwen-image-2.0-pro-2026-06-22", "qwen-image-2.0-pro-2026-04-22",
				"qwen-image-2.0-pro-2026-03-03", "qwen-image-2.0", "qwen-image-2.0-2026-03-03",
			}
		case "voice":
			return []string{
				"qwen-audio-3.1-tts-plus", "qwen-audio-3.1-tts-flash", "qwen-audio-3.0-tts-plus", "qwen-audio-3.0-tts-flash",
			}
		}
	case "minimax":
		switch stage {
		case "video":
			return []string{"MiniMax-H3", "MiniMax-H3-Highspeed", "MiniMax-H3-Lite", "MiniMax-H3-Max"}
		case "image":
			return []string{"image-01"}
		case "voice":
			return []string{"speech-2.8-hd", "speech-2.8-turbo"}
		}
	}
	return nil
}

type ModelInfo struct {
	ID       string `json:"id"`
	Domain   string `json:"domain,omitempty"`
	Category string `json:"category,omitempty"`
}

func ListModels(ctx context.Context, vendor, baseURL, key string) ([]ModelInfo, error) {
	v := NormalizeVendor(vendor)
	if v == "" {
		return nil, unsupportedVendor()
	}
	if strings.TrimSpace(key) == "" {
		return nil, invalid("请先配置供应商 API Key")
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	var path string
	switch v {
	case "aliyun":
		if base == "" || base == QwenAPI {
			base = QwenChatAPI
		}
		path = "/models"
	case "minimax":
		if base == "" {
			base = MiniMaxAPI
		}
		c := New(v, M{"base_url": base}, key)
		path = c.v1Path("/models")
	}

	c := New(v, M{"base_url": base}, key)
	d, err := c.json(ctx, "GET", path, nil, nil)
	if err != nil {
		return nil, err
	}

	rawItems := []any{}
	if items, ok := d["data"].([]any); ok {
		rawItems = append(rawItems, items...)
	}
	if items, ok := obj(d["output"])["models"].([]any); ok {
		rawItems = append(rawItems, items...)
	}

	seen := map[string]bool{}
	out := make([]ModelInfo, 0, len(rawItems))
	for _, raw := range rawItems {
		m := obj(raw)
		id := strings.TrimSpace(str(m["id"]))
		if id == "" {
			id = strings.TrimSpace(str(m["model_id"]))
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		domain := str(m["domain"])
		if domain == "" {
			domain = str(m["provider"])
		}
		mods := stringList(obj(m["inference_metadata"])["response_modality"])
		out = append(out, ModelInfo{
			ID:       id,
			Domain:   domain,
			Category: ClassifyModel(v, id, domain, mods),
		})
	}
	return out, nil
}

func stringList(v any) []string {
	arr, _ := v.([]any)
	if len(arr) == 0 {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, x := range arr {
		if s := strings.TrimSpace(str(x)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func ClassifyModel(vendor, id, domain string, responseModalities []string) string {
	if NormalizeVendor(vendor) == "" {
		return ""
	}
	dom := strings.ToLower(domain)
	switch {
	case strings.Contains(dom, "video"):
		return "video"
	case strings.Contains(dom, "image"):
		return "image"
	case strings.Contains(dom, "audio") || strings.Contains(dom, "tts") || strings.Contains(dom, "speech"):
		return "voice"
	case dom == "llm" || dom == "vlm" || strings.Contains(dom, "text") || strings.Contains(dom, "chat"):
		return "text"
	}

	if len(responseModalities) > 0 {
		mods := strings.ToLower(strings.Join(responseModalities, ","))
		switch {
		case strings.Contains(mods, "video"):
			return "video"
		case strings.Contains(mods, "image"):
			return "image"
		case strings.Contains(mods, "audio") && !strings.Contains(mods, "text"):
			return "voice"
		case strings.Contains(mods, "text"):
			return "text"
		}
	}

	lower := strings.ToLower(strings.TrimSpace(id))
	for _, skip := range []string{"paraformer", "sensevoice", "whisper", "embedding", "rerank", "ocr", "guard", "moderation", "-asr", "_asr", "fun-asr"} {
		if strings.Contains(lower, skip) {
			return ""
		}
	}

	if vendor == "minimax" && strings.HasPrefix(lower, "h3-") {
		return "video"
	}
	for _, kw := range []string{"hailuo", "minimax-h3", "t2v", "i2v", "s2v", "kf2v", "video", "vidu", "kling"} {
		if strings.Contains(lower, kw) {
			return "video"
		}
	}
	for _, kw := range []string{"image", "wanx", "flux", "t2i", "i2i"} {
		if strings.Contains(lower, kw) {
			return "image"
		}
	}
	if strings.HasPrefix(lower, "wan") || IsHappyWan(vendor, lower) {
		return "video"
	}

	for _, kw := range []string{"tts", "speech", "cosyvoice", "voice", "sambert"} {
		if strings.Contains(lower, kw) {
			return "voice"
		}
	}

	for _, kw := range []string{"qwen", "minimax-m", "minimax-text", "minimax-vl", "abab", "deepseek", "glm", "kimi"} {
		if strings.Contains(lower, kw) {
			return "text"
		}
	}

	return ""
}
