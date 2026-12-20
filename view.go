package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

var stageNames = map[string]string{
	"performance":       "自然演绎样片",
	"text":              "文案",
	"enroll":            "音色",
	"image":             "场景图",
	"image_2":           "分镜图 2",
	"image_3":           "分镜图 3",
	"image_4":           "分镜图 4",
	"storyboard_images": "全部分镜图",
	"audio":             "参考音频",
	"video":             "原始视频",
	"export":            "最终成片",
}
var statusNames = map[string]string{
	"empty":           "未制作",
	"queued":          "排队中",
	"running":         "执行中",
	"pending":         "云端处理中",
	"submitting":      "提交中",
	"uncertain":       "待确认 · 勿重复提交",
	"download_failed": "下载失败 · 可恢复",
	"ready":           "待确认",
	"stale":           "内容已改 · 需重做",
	"failed":          "制作失败",
	"invalid":         "文件无效",
	"completed":       "已完成",
	"interrupted":     "已暂停／中断",
}

func statusName(st string) string {
	if s := statusNames[st]; s != "" {
		return s
	}
	return st
}

func statusKind(st string, approved bool) string {
	if st == "ready" && approved {
		return "success"
	}
	switch st {
	case "completed":
		return "success"
	case "ready":
		return "warning"
	case "queued", "running", "pending", "submitting":
		return "accent"
	case "uncertain", "download_failed", "failed", "invalid":
		return "danger"
	case "stale", "interrupted":
		return "warning"
	default:
		return "muted"
	}
}

func truncateRunes(s string, maxLen int) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen]) + "…"
}

func (a *app) field(c *ui.Context, m studio.M, key, label string, multi bool) {
	v := studio.Str(m[key])
	if key == "t" && studio.IsPlaceholderScript(v) {
		v = ""
	}
	ui.Field(c.Key(a.projectID+":"+a.shotID+":"+key+":"+label), label, func() {
		var el ui.Element
		if multi {
			el = ui.TextArea(c, &v).Height(max(90, px(c, 66))).Padding(10, 12)
			switch key {
			case "t":
				el.Placeholder("输入你想说的话…").Height(max(118, px(c, 82)))
				if a.revealStage == "script" || a.revealStage == "new-draft" {
					el.Focus()
					if a.revealStage == "script" {
						el.ScrollIntoView()
					}
					a.revealStage = ""
				}
			case "brief":
				el.Placeholder("例如：磨砂玻璃瓶，30 毫升，清淡木质香。只写真实卖点。")
			}
		} else {
			el = ui.TextInput(c, &v)
		}
		inputFace(c, el)
		if el.FillWidth().Disabled(a.busy()).Changed() {
			m[key] = v
			a.dirty = true
		}
	}).FillWidth()
}

func (a *app) selectField(c *ui.Context, m studio.M, key, label string, options []string) bool {
	changed := false
	v := studio.Str(m[key])
	ui.Field(c.Key(a.projectID+":"+a.shotID+":"+key+":"+label), label, func() {
		changed = inputFace(c, ui.Select(c, &v, options).FillWidth()).Disabled(a.busy()).Changed()
		if changed {
			m[key] = v
			a.dirty = true
		}
	}).FillWidth()
	return changed
}

func (a *app) view(c *ui.Context) {
	applyStudioTheme(c, a.appearance)
	colors := palette(c)
	if !a.newModal && !a.newVideo && !a.zoomPreview && !a.busy() && c.Shortcut(ui.Cmd, ui.KeyS) {
		if a.tab == "账号设置" {
			a.saveModels()
		} else if a.dirty {
			a.save()
		}
	}
	ui.Column(c).Fill().Background(colors.canvas).Children(func() {
		a.header(c)
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
			switch a.tab {
			case "我的项目":
				a.projectBrowser(c)
			case "账号设置":
				a.settings(c)
			case "任务记录":
				a.taskView(c)
			default:
				if a.project != nil {
					a.sidebar(c)
				}
				a.workbench(c)
			}
		})
		a.footer(c)
		a.newProjectModal(c)
		a.videoModal(c)
		if a.bitmap != nil {
			ui.Modal(c.Key("full-image"), &a.zoomPreview, func() {
				width, height := c.Size()
				iw, ih := a.bitmap.Size()
				scale := min((width-140)/float32(iw), (height-184)/float32(ih))
				ui.Column(c).Width(max(320, float32(iw)*scale)).Gap(12).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(16).Children(func() {
						title := "场景图"
						if a.isBroll() {
							title = fmt.Sprintf("分镜图 %d", a.storyboardSlot+1)
						}
						ui.Text(c, title).Role(ui.RoleHeading).Level(1).FontSize(px(c, 17)).FontWeight(600).Grow(1)
						quietButton(c, iconClose, "关闭大图", false, func() { a.zoomPreview = false }).AutoFocus()
					})
					ui.Image(c, a.bitmap).FillWidth().Height(float32(ih) * scale).Fit(ui.Contain).Label("画面细节")
				})
			})
		}
	})
}

func (a *app) switchTab(tab string) {
	if tab != a.tab {
		clear(a.keys)
		if a.player != nil {
			a.player.Pause()
		}
		if a.sound != nil {
			a.sound.Pause()
		}
		a.revealStage = ""
		if a.tab == "我的项目" {
			a.projectList = nil
		}
		a.tab = tab
		if tab == "任务记录" {
			a.loadHistoryProjects()
		} else {
			a.historyRows = nil
		}
	}
}

func (a *app) header(c *ui.Context) {
	colors := palette(c)
	ui.Row(c).Role(ui.RoleBanner).FillWidth().Padding(spaceMD, spaceXL).Gap(spaceLG).Wrap().AlignItems(ui.Center).Background(colors.rail).BorderWidth(0, 0, 1, 0).BorderColor(hairline(c)).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if logo := a.appLogo(); logo != nil {
				ui.Image(c, logo).Size(36, 36).Fit(ui.Contain).Role(ui.RoleNone)
			}
			ui.Text(c, "数字人口播工作台").FontSize(px(c, typeTitle)).FontWeight(600).SingleLine()
		})
		ui.Spacer(c)
		ui.Row(c).Role(ui.RoleNavigation).Label("主导航").Gap(4).AlignItems(ui.Center).Children(func() {
			if len(a.refs) > 0 {
				navPill(c, iconFolder, "我的项目", a.tab == "我的项目", false, a.showProjects)
			}
			navPill(c, iconStudio, "开始创作", a.tab == "开始创作", false, func() { a.switchTab("开始创作") })
			navPill(c, iconHistory, "任务记录", a.tab == "任务记录", a.store.Busy(), func() { a.switchTab("任务记录") })
			navPill(c, iconSettings, "账号设置", a.tab == "账号设置", false, func() { a.switchTab("账号设置") })
		})
		a.appearanceSwitch(c)
	})
}

func messageColor(c *ui.Context, msg string) ui.Color {
	colors := palette(c)
	if msg == "" {
		return textMuted(c)
	}
	for _, s := range []string{"失败", "错误", "无法", "无效", "找不到"} {
		if strings.Contains(msg, s) {
			return colors.danger
		}
	}
	for _, s := range []string{"请先", "请填写", "还没", "未完成", "不能", "尚未", "占位", "待确认"} {
		if strings.Contains(msg, s) {
			return colors.warning
		}
	}
	return colors.text
}

func (a *app) footer(c *ui.Context) {
	colors := palette(c)
	ui.Row(c).Role(ui.RoleContentInfo).Padding(6, 20).Gap(10).MinHeight(24+px(c, 20)).AlignItems(ui.Center).FillWidth().Background(colors.rail).BorderWidth(1, 0, 0, 0).BorderColor(hairline(c)).Children(func() {
		msg := a.message
		changed := a.tab == "账号设置" && a.modelsChanged()
		if changed {
			if msg == "" || msg == "已保存" || msg == "已保存模型配置，所有项目共用" {
				msg = "模型选择尚未保存"
			} else {
				msg = "模型选择尚未保存 · " + msg
			}
			if err := studio.ValidateConfig(a.setupDraft); err != nil {
				msg = err.Error()
			}
		} else if a.dirty && (msg == "" || msg == "已保存" || msg == "已确认通过") {
			msg = "有未保存的改动"
		} else if msg == "" {
			msg = "素材保存在本机，确认生成后才会发送给服务商"
		}
		if a.busy() {
			busyMark(c, 14, "正在处理")
		} else {
			icon := iconShield
			if a.dirty {
				icon = iconScript
			} else if msg == "已保存" || msg == "已确认通过" {
				icon = iconCheck
			}
			ui.Icon(c, icon).FontSize(px(c, 14)).TextColor(textMuted(c))
		}
		ui.Text(c.Key("workbench-message"), msg).Role(ui.RoleStatus).TextColor(messageColor(c, msg)).FontSize(px(c, 13)).Grow(1).Basis(0).MaxLines(3).Tooltip(msg)
		if a.tab == "账号设置" {
			a.modelActions(c, changed)
		} else if a.dirty {
			quietButton(c, iconCheck, "保存改动", a.busy(), func() { a.save() }).KeyShortcuts(ui.Cmd, ui.KeyS).Tooltip(ui.ShortcutText(ui.Cmd, ui.KeyS))
		}
	})
}

func moreActions(c *ui.Context, label string, build func(*ui.Menu)) {
	colors := palette(c)
	b := ui.ButtonBase(c).Size(32, 32).Radius(7).Label(label).Tooltip(label).PopoverMenuButton(build)
	controlFace(c, b, colors.rail, colors.hover)
	b.Children(func() { ui.Icon(c, iconMore).FontSize(18).TextColor(textMuted(c)) })
}

func (a *app) sidebar(c *ui.Context) {
	colors := palette(c)
	ui.Column(c).Role(ui.RoleNavigation).Label("项目和视频").Width(railWidth).FillHeight().Padding(16, 12).Gap(spaceMD).Background(colors.rail).BorderWidth(0, 1, 0, 0).BorderColor(hairline(c)).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(5).Children(func() {
			ui.Text(c, "当前项目").FontSize(px(c, 13)).TextColor(textMuted(c)).Grow(1).PaddingLeft(6)
			add := ui.ButtonBase(c.Key("new-project")).Size(32, 32).Radius(7).Center().Label("新建项目").Tooltip("新建项目").Disabled(a.busy()).OnClick(a.startProject)
			controlFace(c, add, colors.rail, colors.hover)
			add.Children(func() { ui.Icon(c, iconPlus).FontSize(18).TextColor(textMuted(c)) })
			moreActions(c, "项目操作", func(m *ui.Menu) {
				if m.Item("导入已有项目").Disabled(a.busy()).Chosen() {
					a.importProject()
				}
				m.Separator()
				if m.Item("删除项目").Danger().Disabled(a.busy()).Chosen() {
					a.deleteProject(a.projectID)
				}
			})
		})
		name := a.project.Ref.Name
		picker := ui.ButtonBase(c.Key("project-switcher")).Label("切换项目").Description(name).Tooltip(name + " · 切换项目").FillWidth().Gap(spaceSM).Radius(radiusInset).Padding(spaceSM).OnClick(a.showProjects)
		controlFace(c, picker, colors.rail, colors.hover)
		picker.Children(func() {
			ui.Icon(c, iconFolder).FontSize(20).TextColor(textMuted(c))
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, name).FontSize(px(c, 15)).FontWeight(600).MaxLines(2).Ellipsis("…")
				mode := "真人口播"
				if a.isBroll() {
					mode = "不出镜旁白"
				}
				ui.Text(c, mode).FontSize(px(c, 12)).TextColor(textMuted(c))
			})
			ui.Icon(c, iconChevron).FontSize(16).TextColor(textMuted(c))
		})
		ui.Box(c).Height(1).FillWidth().Background(hairline(c)).MarginY(3)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, fmt.Sprintf("视频 · %d", len(a.project.Script))).Role(ui.RoleHeading).Level(2).FontSize(px(c, 14)).TextColor(textMuted(c)).Grow(1).PaddingLeft(6)
			if a.shot != nil {
				moreActions(c, "视频操作", func(m *ui.Menu) {
					if m.Item("删除当前视频").Danger().Disabled(a.busy()).Chosen() {
						a.deleteShot(a.shotID)
					}
				})
			}
		})
		quietButton(c, iconPlus, a.videoAction(), a.busy(), a.startVideo).FillWidth().Justify(ui.Start)
		ui.Scroll(c.Key("shot-list-" + a.projectID)).Grow(1).MinHeight(0).Gap(6).FillWidth().Children(func() {
			for i, shot := range a.project.Script {
				id := studio.Str(shot["id"])
				active := id == a.shotID
				if active && a.shot != nil {
					shot = a.shot
				}
				title := strings.TrimSpace(studio.Str(shot["title"]))
				if title == "" {
					title = fmt.Sprintf("第 %d 条视频", i+1)
				}
				state, kind := a.shotSummaryBadge(shot)
				_, fg := pillColors(c, kind)
				bg := colors.rail
				b := ui.ButtonBase(c.Key("shot-"+id)).Label(fmt.Sprintf("%02d %s", i+1, title)).Tooltip(title).Description(state).FillWidth().Padding(10, 8).Gap(spaceSM).Radius(radiusInset).AlignItems(ui.Center).Disabled(a.working).OnClick(func() {
					if !active {
						a.selectShot(id)
					}
				})
				if active {
					bg = colors.subCard
					b.Current(ui.CurrentItem)
					if c.Preferences().HighContrast {
						b.Border(1, colors.text)
					}
					if a.revealStage == "new-draft" {
						b.ScrollIntoView()
					}
				}
				controlFace(c, b, bg, colors.hover)
				b.Children(func() {
					mark := ui.Box(c).Width(3).Height(28).Radius(1.5)
					if active {
						mark.Background(colors.accentBorder)
					}
					path := studio.Str(a.project.Record(id, "image")["path"])
					if thumb := a.fileThumb(path); thumb != nil {
						ui.Image(c, thumb).Size(38, 44).Radius(7).Fit(ui.Cover).Role(ui.RoleNone)
					} else {
						ui.Box(c).Size(32, 40).Center().Children(func() {
							ui.Text(c, fmt.Sprintf("%02d", i+1)).FontFeatures("tnum").FontSize(px(c, typeNote)).FontWeight(500).TextColor(textMuted(c))
						})
					}
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, title).FontSize(px(c, 14)).FontWeight(500).MaxLines(2)
						ui.Text(c, state).FontSize(px(c, 13)).TextColor(fg)
					})
				})
			}
		})
	})
}

func (a *app) shotSummaryBadge(shot studio.M) (string, string) {
	id := studio.Str(shot["id"])
	st := a.statuses[id]
	if st == nil {
		return "待开始", "muted"
	}
	checkStages := []string{"image", "video"}
	if a.isBroll() && !a.project.SingleProduct(shot) {
		checkStages = append(checkStages, studio.AllShotImageStages[1:]...)
	}
	if studio.UsesReference(shot) || stageLocked(st["audio"]) {
		checkStages = append(checkStages, "audio")
	}
	for _, stage := range checkStages {
		s := st[stage]
		if s == "uncertain" || s == "download_failed" || s == "failed" || s == "invalid" {
			return "需处理", "danger"
		}
		if s == "pending" || s == "submitting" || s == "running" || s == "queued" {
			return "处理中", "accent"
		}
	}
	if st["export"] == "ready" {
		return "已导出", "success"
	}
	if a.project != nil && st["video"] == "ready" {
		if studio.Bool(studio.Obj(a.project.Record(id, "video")["review"])["accepted"]) {
			return "待导出", "success"
		}
		return "待确认视频", "warning"
	}
	for _, stage := range checkStages {
		if st[stage] == "stale" {
			return "待重做", "warning"
		}
	}
	approved, total := a.shotApprovedImageCount(id)
	imagesReady := total > 0 && approved == total
	for i := range total {
		key := studio.ImageStageKey(i)
		if st[key] == "ready" && !studio.Bool(studio.Obj(a.project.Record(id, key)["review"])["accepted"]) {
			return "待确认画面", "warning"
		}
	}
	if studio.IsPlaceholderScript(studio.Str(shot["t"])) {
		return "待写台词", "muted"
	}
	if studio.UsesReference(shot) {
		if st["audio"] != "ready" {
			return "待准备参考音频", "accent"
		}
		if !studio.Bool(studio.Obj(a.project.Record(id, "audio")["review"])["accepted"]) {
			return "待试听", "warning"
		}
	}
	if imagesReady {
		return "可生成视频", "accent"
	}
	if a.isBroll() && approved > 0 {
		return fmt.Sprintf("分镜 %d/%d", approved, total), "accent"
	}
	return "待准备画面", "muted"
}

func (a *app) newProjectModal(c *ui.Context) {
	ui.Modal(c, &a.newModal, func() {
		ui.Column(c).Width(730).Gap(16).Children(func() {
			ui.Text(c, "新建项目").Role(ui.RoleHeading).Level(1).FontSize(px(c, 24)).FontWeight(600)
			a.projectForm(c, true)
		})
	})
}

func (a *app) projectForm(c *ui.Context, modal bool) {
	colors := palette(c)
	mode := a.modalMode
	h := float32(224)
	if modal {
		h = 164
	}
	if c.Preferences().TextScale > 1.4 {
		h = 134
	}
	ui.Row(c).Gap(16).FillWidth().AlignItems(ui.Stretch).Children(func() {
		for i, opt := range []struct{ mode, title, desc string }{
			{providers.ModeTalkingHead, "真人口播带货", "用主播照和台词生成自然讲解的带货视频。"},
			{providers.ModeVoiceoverBroll, "不出镜旁白带货", "用商品单图或多张分镜图生成带画外音的视频。"},
		} {
			selected := mode == opt.mode
			bg, border, fg := colors.card, hairline(c), colors.text
			b := ui.ButtonBase(c.Key("project-mode-" + opt.mode)).Column().AlignItems(ui.Stretch).Justify(ui.Start).Label(opt.title).Description(opt.desc).Basis(0).Grow(1).Padding(0).Radius(radiusPanel).Clip().Disabled(a.busy()).OnClick(func() { a.modalMode = opt.mode })
			if selected {
				b.Current(ui.CurrentItem)
				bg, border, fg = colors.card, colors.accentBorder, colors.text
			}
			b.Border(2, border)
			controlFace(c, b, bg, colors.hover)
			b.Children(func() {
				if bm := a.modeExample(i); bm != nil && (!modal || c.Preferences().TextScale <= 1.4) {
					ui.Image(c, bm).Fit(ui.Cover).FillWidth().Height(h).ObjectPosition(.5, .35).Label(opt.title + "示例")
				}
				ui.Column(c).Padding(spaceLG).Gap(spaceSM).FillWidth().Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
						ui.Text(c, opt.title).Grow(1).FontSize(px(c, 18)).FontWeight(600).TextColor(fg)
						if selected {
							ui.Box(c).Size(20, 20).Radius(10).Center().Background(colors.primary).Children(func() { ui.Icon(c, iconCheck).FontSize(14).TextColor(colors.onAccent) })
						} else {
							ui.Box(c).Size(20, 20).Radius(10).Border(1, colors.borderStrong)
						}
					})
					ui.Text(c, opt.desc).FontSize(px(c, 14)).TextColor(textMuted(c)).LineHeight(1.45)
				})
			})
		}
	})
	a.creationFeedback(c)
	ui.Field(c, "项目名称", func() {
		field := ui.TextInput(c, &a.modalName).Placeholder(a.suggestProjectName()).FillWidth().Disabled(a.busy()).OnSubmit(a.addProject)
		inputFace(c, field)
		if modal {
			field.AutoFocus()
		}
	}).FillWidth()
	ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
		if modal {
			ui.Text(c, "包含第一条视频草稿").FontSize(px(c, 13)).TextColor(textMuted(c))
		} else if !a.anyKeyConfigured() {
			ui.Text(c, "可以先写文案、整理素材，生成时再配置 API Key。").TextColor(textMuted(c)).FontSize(px(c, 13)).LineHeight(1.5).Grow(1)
		}
		ui.Spacer(c)
		if modal {
			quietButton(c, nil, "取消", a.working, func() { a.newModal = false }).MinHeight(36)
		}
		label := "创建真人口播项目"
		if mode == providers.ModeVoiceoverBroll {
			label = "创建旁白带货项目"
		}
		iconButton(c, iconArrow, label, true, a.busy(), a.addProject)
	})
}

func (a *app) isPreviewingRecord(stage string, r studio.M) bool {
	return a.previewPath != "" && a.previewPath == studio.Str(r["path"])
}

func (a *app) previewReady(stage string, r studio.M) bool {
	if !a.isPreviewingRecord(stage, r) {
		return false
	}
	switch {
	case studio.IsImageStage(stage):
		return a.bitmap != nil
	case stage == "audio":
		return a.sound != nil
	case stage == "video":
		return a.player != nil && a.player.Ready() && a.player.Err() == nil
	default:
		return true
	}
}

func (a *app) review(stage string, accepted bool) {
	if !a.save() {
		return
	}
	r := a.project.Record(a.shotID, stage)
	if accepted && !a.previewReady(stage, r) {
		a.message = "请先在右侧预览当前内容，看清或听清后再确认通过"
		return
	}
	if e := a.store.Review(a.projectID, a.shotID, stage, accepted); e != nil {
		a.message = e.Error()
	} else if accepted {
		a.message = "已确认通过"
	} else {
		a.message = "已取消确认，可重新预览并确认，或修改后重新生成"
	}
	a.refresh()
}

func (a *app) unlock(stage string) {
	project, id := a.projectID, a.shotID
	a.task(func() error {
		r, e := mygo.Dialog.Message(mygo.MessageOptions{
			Parent:       a.win,
			Type:         mygo.MessageWarning,
			Message:      "已核实供应商控制台？",
			Detail:       "仅在确认没有创建任务，或已自行处理原任务后解除锁定。解锁后重新生成可能再次计费。",
			Buttons:      []string{"取消", "确认解锁"},
			CancelButton: 0,
		})
		if e != nil || r.Button != 1 {
			return e
		}
		return a.store.Resolve(project, id, stage, "", true)
	}, nil)
}

func (a *app) previewTabs(c *ui.Context) {
	colors := palette(c)
	type source struct{ stage, label string }
	var sources []source
	imageName := "场景图"
	if a.isBroll() {
		imageName = "分镜图"
		if a.project.SingleProduct(a.shot) {
			imageName = "商品图"
		}
	}
	imageStage := studio.ImageStageKey(a.storyboardSlot)
	for _, src := range []source{{imageStage, imageName}, {"audio", "参考音频"}, {"video", "视频"}, {"export", "成片"}} {
		if src.stage == "audio" && !studio.UsesReference(a.shot) {
			continue
		}
		available := a.previewStage == src.stage || studio.Str(a.project.Record(a.shotID, src.stage)["path"]) != ""
		if src.stage == imageStage && a.isBroll() && !a.project.SingleProduct(a.shot) {
			for i := range a.ensureShotStoryboard() {
				if a.statuses[a.shotID][studio.ImageStageKey(i)] == "ready" {
					available = true
					break
				}
			}
		}
		if available {
			sources = append(sources, src)
		}
	}
	if len(sources) > 1 {
		ui.Row(c).FillWidth().Padding(spaceXS).Gap(spaceXS).Radius(radiusInset).Wrap().Background(colors.canvas).Role(ui.RoleNavigation).Label("切换预览类型").Children(func() {
			for _, src := range sources {
				b := ui.ButtonBase(c.Key("preview-"+src.stage)).Label(src.label+"预览").Grow(1).Basis(0).MinWidth(px(c, 54)).MinHeight(32).Radius(radiusControl).Padding(8, 3).OnClick(func() {
					if src.stage != a.previewStage || a.previewError != "" || !a.isPreviewingRecord(src.stage, a.project.Record(a.shotID, src.stage)) {
						a.openPreview(src.stage)
					}
				})
				bg, fg := colors.canvas, textMuted(c)
				if src.stage == a.previewStage {
					b.Current(ui.CurrentItem)
					bg, fg = colors.accentSoft, colors.accent
					if c.Preferences().HighContrast {
						b.Border(1, colors.text)
					}
				}
				controlFace(c, b, bg, colors.hover)
				b.Children(func() { ui.Text(c, src.label).FontSize(px(c, 13)).FontWeight(500).TextColor(fg).SingleLine() })
			}
		})
	}
	if a.previewTab != 0 || !a.isBroll() || a.project.SingleProduct(a.shot) || (a.step == 0 && a.bitmap == nil) {
		return
	}
	ui.Row(c).Gap(6).FillWidth().Role(ui.RoleNavigation).Label("分镜预览").Children(func() {
		for i := range a.ensureShotStoryboard() {
			k := studio.ImageStageKey(i)
			st := a.statuses[a.shotID][k]
			approved := st == "ready" && studio.Bool(studio.Obj(a.project.Record(a.shotID, k)["review"])["accepted"])
			state := statusName(st)
			if approved {
				state = "已确认"
			}
			b := ui.ButtonBase(c.Key("preview-slot-" + k)).Column().Label(fmt.Sprintf("预览镜 %d", i+1)).Description(state).Tooltip(state).Grow(1).Basis(0).MinWidth(0).Padding(4).Gap(5).Radius(8).OnClick(func() { a.openPreview(k) })
			bg, fg := colors.subCard, textMuted(c)
			if a.previewStage == k {
				b.Current(ui.CurrentItem).Border(1, colors.accentBorder)
				bg, fg = colors.accentSoft, colors.accent
			}
			controlFace(c, b, bg, colors.hover)
			b.Children(func() {
				if thumb := a.fileThumb(studio.Str(a.project.Record(a.shotID, k)["path"])); thumb != nil {
					ui.Image(c, thumb).FillWidth().Height(44).Radius(5).Fit(ui.Cover).Role(ui.RoleNone)
				} else {
					ui.Box(c).FillWidth().Height(44).Center().Children(func() { ui.Icon(c, iconImage).FontSize(18).TextColor(fg) })
				}
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					if approved {
						ui.Icon(c, iconCheck).FontSize(14).TextColor(colors.success)
					}
					ui.Text(c, fmt.Sprint(i+1)).FontSize(px(c, 13)).FontWeight(500).TextColor(fg)
				})
			})
		}
	})
}

func (a *app) imageExample(c *ui.Context) {
	colors := palette(c)
	idx := 0
	label := "真人口播示例"
	hint := "在第 3 步上传场景图，或用主播照生成画面。"
	if a.isBroll() {
		idx = 1
		label = "商品分镜示例"
		hint = "第 3 步可为每一镜选择实拍素材或生成画面。"
	}
	source := "avatar"
	if a.isBroll() || !studio.Exists(a.project.Local(a.config[source])) {
		source = "product_image"
	}
	bm := a.fileThumb(a.project.Local(a.config[source]))
	ratio := float32(.96)
	fit := ui.Cover
	if bm == nil {
		bm = a.modeExample(idx)
		hint = "静态构图示意，不是生成视频。" + hint
	} else {
		label = "参考素材 · 商品图"
		if source == "avatar" {
			label = "参考素材 · 主播照"
		}
		iw, ih := bm.Size()
		ratio = max(float32(iw)/float32(ih), .8)
		fit = ui.Contain
		hint = "在第 3 步上传或生成场景图后，在这里确认画面。"
		if a.isBroll() {
			hint = "在第 3 步选择实拍素材或生成分镜图后，在这里确认画面。"
			if a.project.SingleProduct(a.shot) {
				hint = "第 3 步可直接使用这张商品图。"
			}
		}
	}
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		if bm != nil {
			ui.Text(c, label).FontSize(px(c, typeNote)).TextColor(textMuted(c))
			ui.Image(c, bm).FillWidth().AspectRatio(ratio).Radius(radiusInset).Background(colors.previewBg).Fit(fit).Label(label)
		}
		ui.Text(c, hint).TextColor(textMuted(c)).FontSize(px(c, typeNote)).LineHeight(1.55)
		ui.Divider(c)
		ui.Row(c).AlignItems(ui.Center).Gap(spaceSM).Children(func() {
			ui.Icon(c, iconFocus).FontSize(18).TextColor(textMuted(c))
			ui.Text(c, "选图建议").FontSize(px(c, typeLabel)).FontWeight(600)
		})
		notes := []string{"正面半身，嘴部清晰无遮挡", "光线柔和，保留皮肤真实纹理", "主体周围留出裁切空间"}
		if a.isBroll() {
			notes = []string{"包装完整，商标和小字清晰", "统一光向、背景与商品颜色", "准备全景和细节两种景别"}
		}
		for _, note := range notes {
			ui.Row(c).Gap(spaceSM).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(4, 4).Radius(2).Background(textMuted(c))
				ui.Text(c, note).Grow(1).FontSize(px(c, typeNote)).TextColor(textMuted(c)).LineHeight(1.5)
			})
		}
	})
}

func (a *app) emptyPreview(c *ui.Context) {
	icon, title, hint := iconImage, "等待场景图", "上传实拍图，或根据场景描述生成。"
	switch a.previewTab {
	case 0:
		if a.project.SingleProduct(a.shot) {
			title, hint = "等待商品图", "在左侧选择商品原图或上传实拍图。"
		} else if a.isBroll() {
			title = fmt.Sprintf("等待第 %d 镜", a.storyboardSlot+1)
			hint = "为这一镜上传照片，或根据分镜描述生成。"
		}
	case 1:
		icon, title, hint = iconSound, "等待参考音频", "在第 2 步上传或生成参考音频后试听。"
	case 2:
		icon, title, hint = iconVideo, "等待视频", "确认台词和画面后，在第 3 步生成视频。"
	case 3:
		icon, title, hint = iconDownload, "等待成片", "在第 4 步导出后查看成片。"
		if a.step == 3 && !a.step2Done() {
			icon, title, hint = iconVideo, "等待审片", "确认视频后，在这里检查最终声画。"
		}
	}
	st := a.statuses[a.shotID][a.previewStage]
	if st != "empty" && st != "" {
		title = statusName(st)
		hint = "请在对应步骤查看进度或恢复任务。"
	}
	if a.previewError != "" {
		icon, title, hint = iconAlert, "暂时无法预览", a.previewError
	}
	ui.Column(c).FillWidth().Center().Padding(12).Gap(12).Children(func() {
		ui.Icon(c, icon).FontSize(30).TextColor(textMuted(c))
		ui.Text(c, title).TextAlign(ui.Center).FontSize(px(c, 16)).FontWeight(500)
		ui.Text(c, hint).TextColor(textMuted(c)).TextAlign(ui.Center).FontSize(px(c, 13)).LineHeight(1.45).MaxLines(4).Tooltip(hint)
	})
}

func (a *app) playback(c *ui.Context) {
	colors := palette(c)
	var playing bool
	var duration, position time.Duration
	var pause, play func()
	var seek func(time.Duration)
	label := "视频"
	if a.sound != nil {
		playing, duration, position = a.sound.Playing(), a.sound.Duration(), a.sound.Position()
		pause, play, seek = a.sound.Pause, a.sound.Play, a.sound.Seek
		label = "参考音频"
		if !a.isPreviewingRecord("audio", a.project.Record(a.shotID, "audio")) {
			label = "参考录音"
		}
	} else if a.player != nil {
		if err := a.player.Err(); err != nil {
			ui.Text(c, "视频解码失败，请点击「定位文件」查看原文件。"+err.Error()).TextColor(colors.danger)
			return
		}
		if !a.player.Ready() {
			ui.Text(c, "正在载入视频…").Role(ui.RoleStatus)
			return
		}
		playing, duration, position = a.player.Playing(), a.player.Duration(), a.player.Position()
		pause, play, seek = a.player.Pause, a.player.Play, a.player.Seek
	} else {
		return
	}
	if a.loopEnd > 0 && position >= a.loopEnd && (playing || position >= duration) {
		seek(a.loopStart)
		play()
	}
	if playing {
		if a.loopEnd > 0 {
			c.After(40 * time.Millisecond)
		} else if c.Preferences().ReduceMotion {
			c.After(time.Second)
		} else {
			c.After(200 * time.Millisecond)
		}
	}
	pos := position.Seconds()
	if ui.Slider(c, &pos, 0, max(duration.Seconds(), 0.1)).FillWidth().Label(label + "播放位置").Changed() {
		a.loopEnd = 0
		seek(time.Duration(pos * float64(time.Second)))
	}
	ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).FillWidth().Children(func() {
		action, icon := "播放", iconPlay
		if playing {
			action, icon = "暂停", iconPause
		}
		iconButton(c.Key("play-toggle"), icon, action, false, false, func() {
			if playing {
				pause()
				return
			}
			if position >= duration {
				seek(0)
			}
			play()
		}).Description(label)
		quietButton(c, iconRefresh, "重播", false, func() { a.loopEnd = 0; seek(0); play() })
		ui.Spacer(c)
		ui.Text(c, fmt.Sprintf("%.1f / %.1f 秒", pos, duration.Seconds())).FontFeatures("tnum").FontSize(px(c, 13)).TextColor(textMuted(c)).Role(ui.RoleTimer)
	})
	if a.player != nil && duration > 0 {
		if a.loopEnd > 0 {
			quietButton(c, iconLoop, "退出循环", false, func() { a.loopEnd = 0 }).AlignSelf(ui.Start)
			ui.Text(c, fmt.Sprintf("%.1f – %.1f 秒", a.loopStart.Seconds(), a.loopEnd.Seconds())).FontFeatures("tnum").TextColor(textMuted(c))
		} else {
			quietButton(c, iconLoop, "循环检查前后 1 秒", false, func() {
				a.loopStart, a.loopEnd = max(0, position-time.Second), min(duration, position+time.Second)
				seek(a.loopStart)
				play()
			}).AlignSelf(ui.Start)
		}
	}
}

func (a *app) preview(c *ui.Context) {
	colors := palette(c)
	width, _ := c.Size()
	panelWidth := min(float32(456), max(float32(328), width*.285))
	gap, top := float32(spaceLG), float32(spaceXL)
	if compactSteps(c) || a.player != nil {
		gap, top = 10, 14
	}
	ui.Scroll(c.Key("preview-panel-"+a.projectID+":"+a.shotID+":"+a.previewStage)).Label("产物预览").Width(panelWidth).FillHeight().Padding(top, 16).Gap(gap).Background(colors.rail).BorderWidth(0, 0, 0, 1).BorderColor(hairline(c)).Children(func() {
		r := a.project.Record(a.shotID, a.previewStage)
		st := a.statuses[a.shotID][a.previewStage]
		if a.dirty && (a.previewStage == "export" || a.previewStage == "video") {
			st = "stale"
		}
		accepted := studio.Bool(studio.Obj(r["review"])["accepted"])
		reference := a.sound != nil && !a.isPreviewingRecord("audio", r)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().FillWidth().Children(func() {
			title := studio.StageTitle(a.previewStage)
			if a.previewTab == 0 && a.isBroll() {
				title = fmt.Sprintf("分镜 %d", a.storyboardSlot+1)
				if a.project.SingleProduct(a.shot) {
					title = "商品参考图"
				}
			}
			if a.previewTab == 0 && st == "empty" && a.step == 0 {
				title = "素材预览"
			}
			if reference {
				title = "试听"
			}
			ui.Text(c, title).Role(ui.RoleHeading).Level(2).FontSize(px(c, 18)).FontWeight(600).Grow(1).Basis(0).MinWidth(px(c, 40))
			switch {
			case reference:
				statusPill(c, "参考录音", "accent")
			case st == "ready" && a.previewStage == "export":
				statusPill(c, "已导出", "success")
			case st == "ready" && accepted:
				statusPill(c, "已确认", "success")
			case st != "empty" && st != "":
				statusPill(c, statusName(st), statusKind(st, false))
			}
		})
		a.previewTabs(c)
		if st == "stale" && a.previewPath != "" {
			ui.Text(c, "正在查看旧版，不包含最新修改。").TextColor(colors.warning).FontSize(px(c, typeNote))
		}
		if a.step == 0 && a.previewTab == 0 && st == "empty" && a.previewPath == "" && a.previewError == "" {
			a.imageExample(c)
			return
		}
		_, h := c.Size()
		height := min(float32(568), max(float32(240), h-462))
		if a.bitmap != nil {
			width, rows := a.bitmap.Size()
			if compactSteps(c) && a.isBroll() && c.Preferences().TextScale > 1.4 {
				height = min(height, max(float32(128), h-580))
			}
			height = min(height, (panelWidth-33)*float32(rows)/float32(width))
		} else if a.sound != nil {
			height = 154
		} else if a.player != nil {
			// Leave the timeline and the review action visible under portrait footage.
			height = min(height, max(float32(176), h-554))
		} else {
			height = max(238, px(c, 172))
		}
		ui.Column(c).FillWidth().Height(height).Radius(radiusInset).Clip().Background(colors.previewBg).Center().Children(func() {
			switch {
			case a.bitmap != nil:
				label := "场景图预览"
				if a.isBroll() {
					label = fmt.Sprintf("第 %d 镜预览", a.storyboardSlot+1)
				}
				ui.ButtonBase(c.Key("show-full-image")).Fill().Padding(0).Label("放大查看").Description(label).Tooltip("放大查看").FocusRingOffset(-3).OnClick(func() { a.zoomPreview = true }).Children(func() {
					ui.Image(c, a.bitmap).Fill().Fit(ui.Contain).Label(label)
					ui.Box(c).Absolute().Right(10).Bottom(10).Size(32, 32).Radius(radiusControl).Center().Background(colors.mediaOverlay).Children(func() { ui.Icon(c, iconExpand).FontSize(18).TextColor(colors.mediaInk) })
				})
			case a.player != nil:
				ui.Video(c, a.player).Fill().Fit(ui.Contain).Label("视频预览")
			case a.sound != nil:
				ui.Icon(c, iconSound).FontSize(58).TextColor(colors.accent)
			default:
				a.emptyPreview(c)
			}
		})
		a.playback(c)
		if a.previewError != "" {
			iconButton(c, iconRefresh, "重新载入", false, false, func() { a.openPreview(a.previewStage) }).FillWidth()
		}
		if a.previewPath == "" {
			return
		}
		if st == "ready" && !accepted && a.previewTab != 3 && !reference && a.isPreviewingRecord(a.previewStage, r) {
			hint := "检查人物和商品细节是否自然。"
			if a.isBroll() {
				hint = "检查商品与分镜描述是否一致。"
			}
			if a.previewStage == "audio" {
				hint = "试听商品名和卖点，检查发音与节奏。"
			}
			if a.previewStage == "video" {
				hint = "检查声音与口型是否同步。"
				if a.isBroll() {
					hint = "检查转场和声音是否自然。"
				}
			}
			ui.Text(c, hint).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.45)
			emphasized := a.step == 1 && a.previewStage == "audio" || a.step == 2 && a.audioStepReady() || a.step == 3 && a.previewStage == "video"
			iconButton(c, iconCheck, "满意，确认通过", emphasized, a.busy() || !a.previewReady(a.previewStage, r), func() { a.review(a.previewStage, true) }).FillWidth()
		}
		if st == "ready" && accepted && !reference && a.previewTab != 3 && a.isPreviewingRecord(a.previewStage, r) {
			ui.Row(c).Gap(8).Wrap().FillWidth().AlignItems(ui.Center).Children(func() {
				quietButton(c, iconHistory, "撤销确认", a.busy(), func() { a.review(a.previewStage, false) })
				if a.isBroll() && a.previewTab == 0 && !a.imageStepReady() {
					iconButton(c, iconArrow, "下一张待确认", false, false, func() { a.openPreview(a.nextImageStage()) })
				}
			})
		}
		ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).FillWidth().Wrap().Children(func() {
			meta := strings.ToUpper(strings.TrimPrefix(filepath.Ext(a.previewPath), "."))
			ui.Text(c, meta).FontFeatures("tnum").FontSize(px(c, typeNote)).TextColor(textMuted(c)).Tooltip(a.previewPath)
			ui.Spacer(c)
			locateFile(c, a.previewPath)
		})
	})
}
