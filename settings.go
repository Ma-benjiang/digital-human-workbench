package main

import (
	"context"
	"reflect"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

func (a *app) settings(c *ui.Context) {
	cfg := a.setupConfig()
	ui.Scroll(c.Key("settings-view")).Grow(1).FillHeight().Padding(spaceXL, 32).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Role(ui.RoleMain).FillWidth().MaxWidth(920).Gap(spaceLG).Children(func() {
			ui.Text(c, "账号设置").Role(ui.RoleHeading).Level(1).FontSize(px(c, typePage)).FontWeight(600)
			card(c).Children(func() {
				sectionHeader(c, iconKey, "模型供应商", "API Key 保存到系统密钥库，所有项目共用。")
				for i, v := range providers.SupportedVendors {
					if i > 0 {
						ui.Divider(c)
					}
					a.accountPanel(c, v)
				}
			})
			card(c).Children(func() {
				sectionHeader(c, iconSettings, "功能模型", "按需选择，所有项目共用。生图、配音和视频可直接选，调用权限以供应商账号为准。")
				for _, stage := range setupStages {
					a.modelRow(c, cfg, stage.id, stage.label, stage.modelLabel)
				}
			})
		})
	})
}

func (a *app) modelsChanged() bool {
	return a.setupDraft != nil && !reflect.DeepEqual(studio.ModelSettings(a.config), studio.ModelSettings(a.setupDraft))
}

func (a *app) modelActions(c *ui.Context, changed bool) {
	if changed {
		quietButton(c, nil, "取消更改", a.busy(), func() { a.setupDraft = nil })
	}
	invalid := !changed || studio.ValidateConfig(a.setupDraft) != nil
	iconButton(c, iconCheck, "保存模型配置", true, invalid || a.busy(), a.saveModels).KeyShortcuts(ui.Cmd, ui.KeyS)
}

func (a *app) unlockProject(stage string) {
	project := a.projectID
	a.task(func() error {
		r, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Type: mygo.MessageWarning, Message: "已核实供应商控制台？", Detail: "解除锁定后重新生成可能产生费用。", Buttons: []string{"取消", "确认解锁"}, CancelButton: 0})
		if e != nil || r.Button != 1 {
			return e
		}
		return a.store.Resolve(project, "project", stage, "", true)
	}, nil)
}

func (a *app) openJob(job studio.Job) {
	shotID := ""
	if job.Stage != "text" && job.Stage != "enroll" && len(job.IDs) > 0 {
		shotID = job.IDs[0]
	}
	sameSelection := job.Project == a.projectID && a.project != nil && (shotID == "" || shotID == a.shotID)
	if !sameSelection && !a.openProject(job.Project, shotID) {
		return
	}
	a.switchTab("开始创作")
	if job.Stage == "performance" {
		job.Stage = performanceStage(a.project, shotID)
	}
	a.revealStage = job.Stage
	switch job.Stage {
	case "enroll":
		a.step = 1
		a.previewForStep()
	case "audio":
		a.step = 1
		a.openPreview(job.Stage)
	case "video":
		a.step = 2
		a.openPreview(job.Stage)
	case "export":
		a.step = 3
		a.openPreview(job.Stage)
	case "text":
		a.step = 1
		a.showDrafts = true
		a.previewForStep()
	default:
		a.step = 2
		stage := job.Stage
		if stage == "storyboard_images" {
			stage = "image"
			missing := false
			for i := range a.ensureShotStoryboard() {
				key := studio.ImageStageKey(i)
				status := a.statuses[a.shotID][key]
				if stageLocked(status) {
					stage = key
					break
				}
				if !missing && status != "ready" {
					stage, missing = key, true
				}
			}
		}
		if idx, ok := studio.ImageStageIndex(stage); ok && (!a.isBroll() || idx < len(a.ensureShotStoryboard())) {
			a.revealStage = stage
			a.openPreview(stage)
		}
	}
}

func (a *app) revealJobStage(el ui.Element, stage string) {
	if a.revealStage == stage {
		el.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
		a.revealStage = ""
	}
}

func (a *app) downloadFFmpeg() {
	ctx, cancel := context.WithCancel(a.ctx)
	a.ffCancel = cancel
	a.task(func() error {
		defer cancel()
		st, e := a.ff.Download(ctx, true, func(message string) { a.update(func() { a.message = message }) })
		if e == nil {
			a.update(func() { a.setFFStatus(st) })
		}
		a.update(func() { a.ffCancel = nil })
		return e
	}, nil)
}

func (a *app) continueJob(job studio.Job) {
	if !a.save() {
		return
	}
	ids, err := a.store.Remaining(job)
	if err != nil {
		a.message = err.Error()
		return
	}
	started := false
	a.task(func() error {
		r, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Type: mygo.MessageQuestion, Message: "继续未完成任务？", Detail: "使用项目当前配置继续生成" + stageNames[job.Stage] + "，跳过已完成的内容。", Buttons: []string{"取消", "继续生成"}, CancelButton: 0})
		if e != nil || r.Button != 1 {
			return e
		}
		started = true
		return a.engine.Start(job.Project, job.Stage, ids, job.Count, false, false)
	}, func() {
		if !started {
			a.message = "已取消"
			return
		}
		if a.store.Busy() {
			a.message = "已开始继续" + stageNames[job.Stage] + "…"
		} else {
			a.lastJobState = ""
		}
	})
}
