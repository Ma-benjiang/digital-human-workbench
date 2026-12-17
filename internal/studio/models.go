package studio

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"koubo.workbench/internal/providers"
)

type VendorModels struct {
	Vendor    string                `json:"vendor"`
	FetchedAt time.Time             `json:"fetched_at"`
	Models    []providers.ModelInfo `json:"models"`
	Error     string                `json:"error,omitempty"`
}

var recommendedModels = map[string]map[string][]string{
	"text": {
		"aliyun":     {"qwen3.5-plus", "qwen-vl-max", "qwen-vl-plus", "qwen-plus", "qwen-max", "qwen-turbo"},
		"minimax":    {"MiniMax-M2.7", "MiniMax-Text-01"},
		"volcengine": {"doubao-seed-1-6-250615", "doubao-1-5-pro-32k-250115"},
	},
	"image": {
		"aliyun":     {"qwen-image-3.0-pro", "qwen-image-3.0", "qwen-image-2.1-pro"},
		"minimax":    {"image-01"},
		"volcengine": {"doubao-seedream-5-0-260128", "doubao-seedream-4-5-251128"},
	},
	"voice": {
		"aliyun":     {"qwen-audio-3.1-tts-plus", "cosyvoice-v2"},
		"minimax":    {"speech-2.8-hd", "speech-2.8-turbo", "speech-02-hd"},
		"volcengine": {"seed-icl-2.0", "seed-icl-1.0"},
	},
	"video": {
		"minimax":    {"MiniMax-H3-Lite", "MiniMax-H3-Highspeed", "MiniMax-H3", "MiniMax-H3-Max"},
		"aliyun":     {"wan2.2-s2v", "wan3.0-video", "wan3.0-video-prime"},
		"volcengine": {"doubao-seedance-2-0-260128"},
	},
}

func RecommendedModels(stage, vendor string) []string {
	v := providers.NormalizeVendor(vendor)
	return append([]string{}, recommendedModels[stage][v]...)
}

func (s *Store) LoadModelCache() map[string]VendorModels {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()
	return s.loadModelCacheLocked()
}

func (s *Store) loadModelCacheLocked() map[string]VendorModels {
	cache := map[string]VendorModels{}
	file := filepath.Join(s.Dir, "models-cache.json")
	if Exists(file) {
		_ = Read(file, &cache)
	}
	return cache
}

func (s *Store) SaveModelCache(cache map[string]VendorModels) error {
	s.modelMu.Lock()
	defer s.modelMu.Unlock()
	return s.saveModelCacheLocked(cache)
}

func (s *Store) saveModelCacheLocked(cache map[string]VendorModels) error {
	return Write(filepath.Join(s.Dir, "models-cache.json"), cache)
}

func (s *Store) RefreshModels(ctx context.Context, vendor, baseURL string) (VendorModels, error) {
	v := providers.NormalizeVendor(vendor)
	if v == "" {
		return VendorModels{}, errors.New("仅支持阿里百炼、MiniMax、字节火山引擎")
	}
	key, err := s.Key(providers.KeyName(v))
	if err != nil {
		return VendorModels{}, err
	}

	models, err := providers.ListModels(ctx, v, baseURL, key)

	s.modelMu.Lock()
	defer s.modelMu.Unlock()
	cache := s.loadModelCacheLocked()
	prev := cache[v]
	vm := VendorModels{
		Vendor:    v,
		FetchedAt: time.Now().UTC(),
		Models:    prev.Models,
	}
	if err != nil {
		vm.Error = s.Redact(err)
		cache[v] = vm
		_ = s.saveModelCacheLocked(cache)
		return vm, errors.New(vm.Error)
	}
	vm.Models = models
	vm.Error = ""
	cache[v] = vm
	if saveErr := s.saveModelCacheLocked(cache); saveErr != nil {
		return vm, saveErr
	}
	return vm, nil
}

func (s *Store) ModelOptions(cache map[string]VendorModels, vendor, stage, current string, showAll bool) []string {
	v := providers.NormalizeVendor(vendor)
	seen := map[string]bool{}
	out := []string{}
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	add(current)

	if vm, ok := cache[v]; ok {
		for _, m := range vm.Models {
			if showAll || m.Category == stage {
				add(m.ID)
			}
		}
	}
	for _, rec := range RecommendedModels(stage, v) {
		add(rec)
	}
	return out
}
