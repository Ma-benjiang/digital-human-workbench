package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

func (a *app) naturalMode() bool {
	if a.project == nil || a.isBroll() {
		return false
	}
	v, m := setupVideo(a.config)
	return providers.IsPerformanceModel(v, m)
}

func (a *app) hasPerformance() bool {
	return a.project != nil && a.statuses[a.shotID]["video"] == "ready" && a.project.Record(a.shotID, "video")["take"] != nil
}

func (a *app) performanceOptions(c *ui.Context) {
	card(c).Children(func() {
		v, m := setupVideo(a.config)
		sectionHeader(c, iconSparkles, "自然演绎", "")
		a.shootOptions(c)
		if a.shoot.SourceOnly() {
			return
		}
		n := max(1, a.takeCount)
		labels := []string{"1 条 · 自然交流", "2 条 · 加温柔分享", "3 条 · 再加利落讲解"}
		selected := labels[n-1]
		ui.Row(c).FillWidth().Gap(spaceSM).Wrap().AlignItems(ui.Center).Children(func() {
			if ui.Select(c, &selected, labels).Label("演绎样片数量").Disabled(a.busy()).Changed() {
				for i, label := range labels {
					if selected == label {
						a.takeCount = i + 1
					}
				}
			}
			_, high := providers.ShootRange(v, m, 0)
			if studio.UsesReference(a.shot) && a.shoot.Seconds == 0 {
				high = providers.ReferenceAudioLimit(v, m)
			}
			ui.Text(c, fmt.Sprintf("每条最长 %d 秒 · 分别计费", high)).TextColor(textMuted(c)).FontSize(px(c, typeNote))
		})
		if a.takeCount > 1 {
			ui.Text(c, "多条共用同一份台词，按风格依次生成，请逐条审看。").TextColor(textMuted(c)).FontSize(px(c, typeNote)).LineHeight(1.5)
		}
	})
}

func (a *app) startPerformance() {
	a.confirmShoot(a.shoot, max(a.takeCount, 1))
}

func (a *app) confirmShoot(options studio.ShootOptions, n int) {
	before := a.shoot
	if a.busy() || !a.naturalMode() || !a.save() {
		return
	}
	if before != a.shoot {
		a.message = "素材或制作方式已变化，请重新选择拍摄选项"
		return
	}
	project, id := a.projectID, a.shotID
	ff := ""
	if a.ffStatus.Available {
		ff = a.ffStatus.Path
	}
	a.task(func() error {
		quote, err := a.engine.PlanPerformance(project, id, n, ff, options)
		if err != nil {
			return err
		}
		if a.win == nil {
			return errors.New("请在应用窗口中确认生成费用")
		}
		title := fmt.Sprintf("生成 %d 条自然演绎样片？", n)
		if options.SourceOnly() {
			title = shootLabel(options.Mode) + "？"
		}
		r, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Type: mygo.MessageQuestion, Message: title, Detail: quote.Notice, Buttons: []string{"取消", "确认提交"}, CancelButton: 0})
		if err != nil {
			return err
		}
		if r.Button != 1 {
			return errDialogCanceled
		}
		return a.engine.StartPerformance(quote)
	}, func() {
		if a.projectID == project && a.shotID == id {
			a.resetShoot()
			a.step = 2
			a.stopPreview()
			a.previewStage, a.previewTab = "video", 2
			a.message = "正在制作演绎样片…"
		}
	})
}

func (a *app) takePicker(c *ui.Context) {
	items := a.project.Takes(a.shotID)
	if len(items) == 0 || a.dirty {
		return
	}
	current := a.project.Record(a.shotID, "video")
	card(c).Children(func() {
		sectionHeader(c, iconVideo, "演绎样片", "切换只读取本机文件，不会重新计费。请在右侧播放并确认最终选择。")
		for _, r := range items {
			meta := studio.Obj(r["take"])
			path := studio.Str(r["path"])
			active := a.hasPerformance() && current["path"] == path
			ui.Row(c.Key(path)).FillWidth().AlignItems(ui.Center).Gap(spaceSM).Wrap().Children(func() {
				ui.Text(c, studio.Str(meta["style"])).FontWeight(600)
				if len(items) > 1 && studio.Bool(meta["recommended"]) {
					statusPill(c, "技术推荐", "success")
				}
				if meta["score"] != nil {
					ui.Text(c, fmt.Sprintf("技术分 %.0f", studio.Num(meta["score"]))).TextColor(textMuted(c)).FontSize(px(c, typeNote))
				}
				ui.Spacer(c)
				if active {
					quietButton(c, iconPlay, "查看当前版本", a.busy(), func() { a.openPreview("video") })
				} else {
					quietButton(c, iconPlay, "切换到"+studio.Str(meta["style"]), a.busy() || a.project.Unresolved(), func() {
						project, id := a.projectID, a.shotID
						a.task(func() error { return a.store.SelectTake(project, id, path) }, func() { a.stopPreview(); a.previewStage, a.previewTab = "video", 2 })
					})
				}
			})
			if note := strings.TrimSpace(studio.Str(meta["warning"]) + studio.Str(meta["reasons"])); note != "" {
				color := textMuted(c)
				if meta["warning"] != nil || studio.Num(meta["score"]) < 100 {
					color = palette(c).warning
				}
				ui.Text(c, note).TextColor(color).FontSize(px(c, typeNote)).LineHeight(1.5)
			}
			if active {
				if a.scriptReady() && meta["mode"] != "edit" && meta["mode"] != "extend" {
					ui.Text(c, studio.Str(a.shot["t"])).LineHeight(1.5)
				}
				if studio.CanRegenerate(current) {
					quietButton(c, iconSparkles, shootLabel("regenerate"), a.busy() || a.project.Unresolved(), func() {
						a.confirmShoot(studio.ShootOptions{Mode: "regenerate"}, 1)
					}).Description("需已开通高清再生成，另行计费").AlignSelf(ui.Start)
				}
			}
		}
		quietButton(c, iconBack, "调整场景与动作", a.busy(), func() { a.showDirection = true })
	})
}
