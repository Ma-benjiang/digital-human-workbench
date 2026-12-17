package providers

import (
	"context"
	"strings"
)

type ModelInfo struct {
	ID       string `json:"id"`
	Domain   string `json:"domain,omitempty"`
	Category string `json:"category,omitempty"`
}

func ListModels(ctx context.Context, vendor, baseURL, key string) ([]ModelInfo, error) {
	v := NormalizeVendor(vendor)
	if v == "" {
		return nil, invalid("仅支持阿里百炼、MiniMax、字节火山引擎")
	}
	if strings.TrimSpace(key) == "" {
		return nil, invalid("请先配置供应商 API Key")
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	var path string
	switch v {
	case "aliyun":
		if base == "" || base == "https://dashscope.aliyuncs.com" || base == "https://dashscope.aliyuncs.com/api/v1" {
			base = "https://dashscope.aliyuncs.com/compatible-mode/v1"
		}
		path = "/models"
	case "minimax":
		if base == "" {
			base = "https://api.minimax.cn"
		}
		c := New(v, M{"base_url": base}, key)
		path = c.v1Path("/models")
	case "volcengine":
		if base == "" || base == "https://openspeech.bytedance.com" {
			base = "https://ark.cn-beijing.volces.com/api/v3"
		}
		path = "/models"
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

	lower := strings.ToLower(id)
	for _, skip := range []string{"paraformer", "sensevoice", "whisper", "embedding", "rerank", "ocr", "guard", "moderation", "-asr", "_asr", "fun-asr"} {
		if strings.Contains(lower, skip) {
			return ""
		}
	}

	for _, kw := range []string{"seedance", "hailuo", "minimax-h3", "h3-", "t2v", "i2v", "s2v", "kf2v", "video", "vidu", "kling"} {
		if strings.Contains(lower, kw) {
			return "video"
		}
	}
	if strings.Contains(lower, "wan") && !strings.Contains(lower, "wanx") && !strings.Contains(lower, "t2i") && !strings.Contains(lower, "image") {
		return "video"
	}

	for _, kw := range []string{"image", "seedream", "wanx", "flux", "t2i", "i2i"} {
		if strings.Contains(lower, kw) {
			return "image"
		}
	}

	for _, kw := range []string{"tts", "speech", "cosyvoice", "voice", "sambert", "seed-icl"} {
		if strings.Contains(lower, kw) {
			return "voice"
		}
	}

	for _, kw := range []string{"qwen", "doubao", "minimax-m", "minimax-text", "abab", "deepseek", "glm", "kimi", "seed-1", "seed-2", "ep-"} {
		if strings.Contains(lower, kw) {
			return "text"
		}
	}

	return ""
}
