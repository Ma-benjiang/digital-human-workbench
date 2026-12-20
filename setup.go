package main

import (
	"strings"

	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

var setupStages = []struct{ id, label, modelLabel string }{
	{"text", "文案", "文案模型"},
	{"image", "生图", "生图模型"},
	{"voice", "配音", "配音模型"},
	{"video", "视频", "视频模型"},
}

type setupState struct {
	setupDraft studio.M
}

func (a *app) setupConfig() studio.M {
	if a.setupDraft == nil {
		if a.config == nil {
			a.config = studio.DefaultConfig()
		}
		a.setupDraft = studio.Clone(a.config)
	}
	return a.setupDraft
}

func setupStage(cfg studio.M, stage string) (string, studio.M) {
	v := studio.Str(cfg[stage+"_provider"])
	return v, studio.Obj(studio.Obj(cfg[stage+"s"])[v])
}

func setupVideo(cfg studio.M) (string, string) {
	v, params := setupStage(cfg, "video")
	return v, studio.Str(params["model"])
}

func (a *app) saveModels() {
	if !a.save() {
		return
	}
	cfg := a.setupConfig()
	if err := a.store.SaveModels(cfg); err != nil {
		a.message = err.Error()
		return
	}
	a.setupDraft = nil
	a.refresh()
	a.message = "已保存模型配置，所有项目共用"
}

func (a *app) missingService(stage string) (string, string) {
	stage = studio.ModelStage(stage)
	v, params := setupStage(a.config, stage)
	if v == "" || strings.TrimSpace(studio.Str(params["model"])) == "" {
		for _, item := range setupStages {
			if item.id == stage {
				return "选择" + item.modelLabel, stage + "-model"
			}
		}
	}
	key := providers.KeyName(v)
	if !a.store.HasKey(key) {
		return "设置" + providers.VendorLabel(v) + "密钥", key
	}
	return "", ""
}

func (a *app) configureService(target string) {
	a.switchTab("账号设置")
	a.revealStage = target
}
