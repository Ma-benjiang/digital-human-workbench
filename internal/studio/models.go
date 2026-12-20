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
		return VendorModels{}, errUnsupportedVendor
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

func (s *Store) ModelOptions(cache map[string]VendorModels, vendor, stage string) []string {
	v := providers.NormalizeVendor(vendor)
	if v == "" {
		return nil
	}
	if stage != "text" {
		return providers.MediaModels(v, stage)
	}
	var out []string
	seen := map[string]bool{}
	for _, m := range cache[v].Models {
		id := strings.TrimSpace(m.ID)
		if !seen[id] && m.Category == stage && providers.Describe(v, stage, id).Ready {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out
}
