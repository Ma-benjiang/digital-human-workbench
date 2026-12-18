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
	"text":              "文案",
	"enroll":            "音色",
	"image":             "场景图",
	"image_2":           "分镜图 2",
	"image_3":           "分镜图 3",
	"image_4":           "分镜图 4",
	"storyboard_images": "全部分镜图",
	"audio":             "配音",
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
	colors := palette(c)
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
				el.Placeholder("输入你想说的话…").Height(max(104, px(c, 82)))
			case "brief":
				el.Placeholder("例如：磨砂玻璃瓶，30 毫升，清淡木质香。只写真实卖点。")
			}
		} else {
			el = ui.TextInput(c, &v)
		}
		el.Background(colors.rail).Border(1, inputEdge(c)).Radius(9)
		if !multi {
			el.Padding(10, 12)
		}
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
		changed = ui.Select(c, &v, options).FillWidth().Border(1, inputEdge(c)).Disabled(a.busy()).Changed()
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
	if !a.newModal && !a.zoomPreview && a.dirty && !a.busy() && c.Shortcut(ui.Cmd, ui.KeyS) {
		a.save()
	}
	ui.Column(c).Fill().Background(colors.canvas).Children(func() {
		a.header(c)
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
			if a.project != nil || len(a.refs) > 0 {
				a.sidebar(c)
			}
			switch a.tab {
			case "账号设置":
				a.settings(c)
			case "任务记录":
				a.taskView(c)
			default:
				a.workbench(c)
			}
			if a.tab == "开始创作" && a.project != nil {
				a.preview(c)
			}
		})
		a.footer(c)
		a.newProjectModal(c)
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
						ui.Button(c, "关闭大图").AutoFocus().OnClick(func() { a.zoomPreview = false })
					})
					ui.Image(c, a.bitmap).FillWidth().Height(float32(ih) * scale).Fit(ui.Contain).Label("画面细节")
				})
			})
		}
	})
}

func (a *app) switchTab(tab string) {
	if tab != a.tab {
		if a.player != nil {
			a.player.Pause()
		}
		if a.sound != nil {
			a.sound.Pause()
		}
		a.revealStage = ""
		a.tab = tab
	}
}

func (a *app) header(c *ui.Context) {
	colors := palette(c)
	ui.Row(c).Role(ui.RoleBanner).FillWidth().Padding(13, 24).Gap(16).Wrap().AlignItems(ui.Center).Background(colors.rail).BorderWidth(0, 0, 1, 0).BorderColor(hairline(c)).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if logo := a.appLogo(); logo != nil {
				ui.Image(c, logo).Size(40, 40).Fit(ui.Contain).Role(ui.RoleNone)
			}
			ui.Text(c, "数字人口播工作台").FontSize(px(c, 17)).FontWeight(600).SingleLine()
		})
		ui.Spacer(c)
		ui.Row(c).Role(ui.RoleNavigation).Label("主导航").Gap(4).AlignItems(ui.Center).Children(func() {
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
		if a.dirty && (msg == "" || msg == "已保存" || msg == "已保存新项目的默认配置" || msg == "已确认通过") {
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
		ui.Text(c.Key("workbench-message"), msg).Role(ui.RoleStatus).TextColor(messageColor(c, a.message)).FontSize(px(c, 13)).Grow(1).Basis(0).MaxLines(3).Tooltip(msg)
		if a.dirty {
			label := "保存改动"
			if a.project == nil {
				label = "保存默认配置"
			}
			iconButton(c, iconCheck, label, true, a.busy(), func() { a.save() }).Padding(6, 12).KeyShortcuts(ui.Cmd, ui.KeyS).Tooltip(ui.ShortcutText(ui.Cmd, ui.KeyS))
		}
	})
}

func moreActions(c *ui.Context, label string, build func(*ui.Menu)) {
	colors := palette(c)
	b := ui.ButtonBase(c).Size(32, 32).Radius(7).Label(label).Tooltip(label).PopoverMenuButton(build)
	controlFace(c, b, colors.rail, colors.hover)
	b.Children(func() { ui.Icon(c, iconMore).FontSize(18).TextColor(textMuted(c)) })
}

func sidebarAdd(c *ui.Context, label string, disabled bool, add func()) {
	colors := palette(c)
	b := ui.ButtonBase(c.Key(label)).FillWidth().Padding(10, 12).Gap(9).Justify(ui.Start).AlignItems(ui.Center).Label(label).Radius(8).Disabled(disabled).OnClick(add)
	controlFace(c, b, colors.rail, colors.hover)
	b.Children(func() {
		ui.Icon(c, iconPlus).FontSize(px(c, 17)).TextColor(colors.accent)
		ui.Text(c, label).FontSize(px(c, 14)).TextColor(colors.text)
	})
}

func (a *app) sidebar(c *ui.Context) {
	colors := palette(c)
	ui.Column(c).Role(ui.RoleNavigation).Label("项目和视频").Width(232).FillHeight().Padding(16, 14).Gap(10).Background(colors.rail).BorderWidth(0, 1, 0, 0).BorderColor(hairline(c)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, "项目").Role(ui.RoleHeading).Level(2).FontSize(px(c, 14)).FontWeight(500).TextColor(textMuted(c)).Grow(1).PaddingLeft(6)
			moreActions(c, "项目操作", func(m *ui.Menu) {
				if m.Item("导入已有项目").Disabled(a.busy()).Chosen() {
					a.importProject()
				}
				if a.project != nil {
					m.Separator()
					if m.Item("删除项目").Danger().Disabled(a.busy()).Chosen() {
						a.deleteProject(a.projectID)
					}
				}
			})
		})
		ui.Scroll(c.Key("project-list")).MaxHeight(176).Gap(4).FillWidth().Children(func() {
			for _, ref := range a.refs {
				active := ref.ID == a.projectID
				bg, fg := colors.rail, textMuted(c)
				b := ui.ButtonBase(c.Key("proj-" + ref.ID)).Label(ref.Name).Tooltip(ref.Name).FillWidth().Padding(10).Gap(9).Radius(8).Disabled(a.working).OnClick(func() {
					if !active {
						a.selectProject(ref.ID)
					}
				})
				if active {
					bg, fg = colors.subCard, colors.text
					b.Current(ui.CurrentItem)
				}
				controlFace(c, b, bg, colors.hover)
				b.Children(func() {
					ui.Icon(c, iconFolder).FontSize(px(c, 18)).TextColor(colors.accent)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(5).Children(func() {
						ui.Text(c, ref.Name).FontSize(px(c, 14)).FontWeight(500).TextColor(fg).SingleLine().Ellipsis("…")
						if active {
							mode := "真人口播"
							if a.isBroll() {
								mode = "不出镜旁白"
							}
							ui.Text(c, mode).FontSize(px(c, 12)).TextColor(textMuted(c))
						}
					})
				})
			}
		})
		sidebarAdd(c, "新建项目", a.busy(), func() { a.modalName = ""; a.modalMode = providers.ModeTalkingHead; a.newModal = true })
		ui.Box(c).Height(1).FillWidth().MarginY(4).Background(hairline(c))
		if a.project == nil {
			return
		}
		ui.Row(c).AlignItems(ui.Center).FillWidth().Gap(8).Children(func() {
			ui.Text(c, "视频").Role(ui.RoleHeading).Level(2).FontSize(px(c, 14)).FontWeight(500).TextColor(textMuted(c)).PaddingLeft(6)
			ui.Text(c, fmt.Sprint(len(a.project.Script))).FontSize(px(c, 13)).TextColor(textMuted(c)).Grow(1)
			if a.shot != nil {
				moreActions(c, "视频操作", func(m *ui.Menu) {
					if m.Item("删除当前视频").Danger().Disabled(a.busy()).Chosen() {
						a.deleteShot(a.shotID)
					}
				})
			}
		})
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
				state, kind := a.shotSummaryBadge(id)
				_, fg := pillColors(c, kind)
				bg := colors.rail
				b := ui.ButtonBase(c.Key("shot-" + id)).Label(fmt.Sprintf("%02d %s", i+1, title)).Tooltip(title).Description(state).FillWidth().Padding(12).Gap(10).Radius(9).AlignItems(ui.Start).Disabled(a.working).OnClick(func() {
					if !active {
						a.selectShot(id)
					}
				})
				if active {
					bg = colors.accentSoft
					b.Current(ui.CurrentItem)
				}
				controlFace(c, b, bg, colors.hover)
				b.Children(func() {
					ui.Icon(c, iconVideo).FontSize(px(c, 17)).TextColor(colors.accent)
					ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, title).FontSize(px(c, 14)).FontWeight(500).MaxLines(2)
						ui.Text(c, state).FontSize(px(c, 13)).TextColor(fg)
					})
				})
			}
		})
		add := "新增口播"
		if a.isBroll() {
			add = "新增旁白"
		}
		sidebarAdd(c, add, a.busy(), a.addShot)
	})
}

func (a *app) addShot() {
	if !a.save() {
		return
	}
	id := fmt.Sprintf("s%d", time.Now().UnixNano())
	shot := studio.M{"id": id, "title": "新口播", "t": "请填写本条口播文案。", "scene": "人物正面半身，固定机位，商品在身旁桌面上，人物始终为主。", "motion": "自然眨眼、轻微点头、小幅手势。"}
	if a.isBroll() {
		shot = studio.DefaultBrollShot(id, "新旁白带货")
	}
	if err := a.store.SaveScene(a.projectID, shot); err != nil {
		a.message = err.Error()
		return
	}
	a.switchTab("开始创作")
	a.step = 1
	a.selectShot(id)
}

func (a *app) shotSummaryBadge(id string) (string, string) {
	st := a.statuses[id]
	if st == nil {
		return "待开始", "muted"
	}
	checkStages := []string{"image", "audio", "video"}
	if a.isBroll() {
		checkStages = studio.AllShotCheckStages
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
	if st["raw_export"] == "ready" {
		return "已存原片", "success"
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
	if st["audio"] == "ready" && !studio.Bool(studio.Obj(a.project.Record(id, "audio")["review"])["accepted"]) {
		return "待试听", "warning"
	}
	if st["audio"] == "ready" && imagesReady {
		return "可生成视频", "accent"
	}
	if imagesReady {
		return "可配音", "accent"
	}
	if st["audio"] == "ready" {
		if a.isBroll() {
			return "待补分镜图", "accent"
		}
		return "待选场景", "accent"
	}
	if a.isBroll() && approved > 0 {
		return fmt.Sprintf("分镜 %d/%d", approved, total), "accent"
	}
	return "待开始", "muted"
}

func (a *app) newProjectModal(c *ui.Context) {
	ui.Modal(c, &a.newModal, func() {
		ui.Column(c).Width(680).Gap(18).Children(func() {
			ui.Text(c, "新建项目").Role(ui.RoleHeading).Level(1).FontSize(px(c, 24)).FontWeight(600)
			a.projectForm(c, true)
		})
	})
}

func (a *app) projectForm(c *ui.Context, modal bool) {
	colors := palette(c)
	mode := providers.NormalizeMode(a.modalMode)
	h := float32(224)
	if modal {
		h = 164
	}
	if c.Preferences().TextScale > 1.4 {
		h = 134
	}
	ui.Row(c).Gap(16).FillWidth().AlignItems(ui.Stretch).Children(func() {
		for i, opt := range []struct{ mode, title, desc string }{
			{providers.ModeTalkingHead, "真人口播带货", "用主播正面照和声音，让主角出镜讲解。"},
			{providers.ModeVoiceoverBroll, "不出镜旁白带货", "用旁白串联 3–4 个镜头，突出商品细节。"},
		} {
			selected := mode == opt.mode
			bg, border, fg := colors.card, hairline(c), colors.text
			b := ui.ButtonBase(c.Key("project-mode-" + opt.mode)).Column().AlignItems(ui.Stretch).Justify(ui.Start).Label(opt.title).Description(opt.desc).Basis(0).Grow(1).Padding(0).Radius(18).Clip().Disabled(a.busy()).OnClick(func() { a.modalMode = opt.mode })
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
				ui.Column(c).Padding(17, 18, 18, 18).Gap(7).FillWidth().Children(func() {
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
	ui.Field(c, "项目名称", func() {
		field := ui.TextInput(c, &a.modalName).Placeholder("例如：春季香水新品").FillWidth().Padding(13, 14).Border(1, inputEdge(c)).Radius(10).Disabled(a.busy()).OnSubmit(a.addProject)
		if modal {
			field.AutoFocus()
		}
	}).FillWidth()
	ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
		if modal {
			ui.Button(c, "取消").Disabled(a.working).OnClick(func() { a.newModal = false })
		} else if !a.anyKeyConfigured() {
			ui.Text(c, "可以先写文案、整理素材，生成时再配置 API Key。").TextColor(textMuted(c)).FontSize(px(c, 13)).LineHeight(1.5).Grow(1)
		}
		ui.Spacer(c)
		label := "创建真人口播项目"
		if mode == providers.ModeVoiceoverBroll {
			label = "创建旁白带货项目"
		}
		iconButton(c, iconArrow, label, true, a.busy(), a.addProject)
	})
}

func (a *app) isPreviewingRecord(stage string, r studio.M) bool {
	if a.previewPath == "" {
		return false
	}
	if a.previewPath == studio.Str(r["path"]) {
		return true
	}
	return stage == "video" && studio.Str(r["preview_path"]) != "" && a.previewPath == studio.Str(r["preview_path"])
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
	labels := [4]string{"场景图", "配音", "视频", "成片"}
	if a.isBroll() {
		labels[0] = "分镜图"
	}
	ui.Row(c).FillWidth().Padding(4).Gap(3).Radius(9).Background(colors.canvas).Role(ui.RoleNavigation).Label("切换预览类型").Children(func() {
		for i, label := range labels {
			if i == 0 && c.Preferences().TextScale > 1.45 {
				label = "画面"
			}
			b := ui.ButtonBase(c.Key("preview-"+previewStages[i])).Label(label+"预览").Grow(1).Basis(0).MinWidth(0).Radius(6).Padding(8, 2).OnClick(func() {
				target := previewStages[i]
				if i == 0 && a.isBroll() {
					target = studio.ImageStageKey(a.storyboardSlot)
				}
				if i != a.previewTab || a.previewError != "" || a.previewPath == "" || !a.isPreviewingRecord(target, a.project.Record(a.shotID, target)) {
					a.openPreview(target)
				}
			})
			bg, fg := colors.canvas, textMuted(c)
			if a.previewTab == i {
				b.Current(ui.CurrentItem)
				bg, fg = colors.hover, colors.text
			}
			controlFace(c, b, bg, colors.hover)
			b.Children(func() { ui.Text(c, label).FontSize(px(c, 13)).FontWeight(500).TextColor(fg).SingleLine() })
		}
	})
	if a.previewTab != 0 || !a.isBroll() || a.shot == nil {
		return
	}
	ui.Row(c).Gap(6).FillWidth().Children(func() {
		for i := range a.ensureShotStoryboard() {
			k := studio.ImageStageKey(i)
			b := ui.ButtonBase(c.Key("preview-slot-"+k)).Label(fmt.Sprintf("预览镜 %d", i+1)).Grow(1).Basis(0).Padding(7, 2).Radius(7).OnClick(func() { a.openPreview(k) })
			bg, fg := colors.subCard, textMuted(c)
			if a.previewStage == k {
				b.Current(ui.CurrentItem)
				bg, fg = colors.accentSoft, colors.accent
			}
			controlFace(c, b, bg, colors.hover)
			b.Children(func() { ui.Text(c, fmt.Sprintf("镜 %d", i+1)).FontSize(px(c, 13)).TextColor(fg) })
		}
	})
}

func (a *app) imageExample(c *ui.Context) {
	colors := palette(c)
	idx := 0
	label := "真人口播示例"
	hint := "在第 2 步上传场景图，或用主播照生成画面。"
	if a.isBroll() {
		idx = 1
		label = "商品分镜示例"
		hint = "第 2 步可为每一镜上传图片或生成画面。"
	}
	source := "avatar"
	if a.isBroll() || !studio.Exists(a.project.Local(a.config[source])) {
		source = "product_image"
	}
	bm := a.fileThumb(a.project.Local(a.config[source]))
	ratio := float32(1.12)
	fit := ui.Cover
	if bm == nil {
		bm = a.modeExample(idx)
	} else {
		label = "参考素材 · 商品图"
		if source == "avatar" {
			label = "参考素材 · 主播照"
		}
		iw, ih := bm.Size()
		ratio = max(float32(iw)/float32(ih), .8)
		fit = ui.Contain
		hint = "在第 2 步上传或生成场景图后，在这里确认画面。"
		if a.isBroll() {
			hint = "在第 2 步上传或生成分镜图后，在这里逐镜确认。"
		}
	}
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		if bm != nil {
			ui.Column(c).FillWidth().Radius(14).Clip().Background(colors.subCard).Children(func() {
				ui.Row(c).FillWidth().Padding(10, 12).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconImage).FontSize(px(c, 15)).TextColor(colors.accent)
					ui.Text(c, label).FontSize(px(c, 13)).FontWeight(500).Grow(1)
				})
				ui.Image(c, bm).FillWidth().AspectRatio(ratio).Background(colors.previewBg).Fit(fit).Role(ui.RoleNone)
			})
		}
		ui.Text(c, hint).TextColor(textMuted(c)).FontSize(px(c, 14)).LineHeight(1.55)
	})
}

func (a *app) emptyPreview(c *ui.Context) {
	colors := palette(c)
	icon, title, hint := iconImage, "等待场景图", "在第 2 步上传或生成场景图。"
	switch a.previewTab {
	case 0:
		if a.isBroll() {
			title = fmt.Sprintf("等待第 %d 镜", a.storyboardSlot+1)
			hint = "在第 2 步上传或生成分镜图。"
		}
	case 1:
		icon, title, hint = iconSound, "等待配音", "在第 3 步生成配音后试听。"
	case 2:
		icon, title, hint = iconVideo, "等待视频", "确认画面和配音后，在第 3 步生成视频。"
	case 3:
		icon, title, hint = iconDownload, "等待成片", "在第 4 步导出后查看成片。"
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
		ui.Box(c).Size(54, 54).Radius(14).Background(colors.subCard).Center().Children(func() { ui.Icon(c, icon).FontSize(26).TextColor(colors.accent) })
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
		label = "配音"
		if !a.isPreviewingRecord("audio", a.project.Record(a.shotID, "audio")) {
			label = "参考录音"
		}
	} else if a.player != nil {
		if err := a.player.Err(); err != nil {
			ui.Text(c, "视频解码失败，请打开所在文件夹查看原文件。"+err.Error()).TextColor(colors.danger)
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
	if playing {
		if c.Preferences().ReduceMotion {
			c.After(time.Second)
		} else {
			c.After(200 * time.Millisecond)
		}
	}
	pos := position.Seconds()
	if ui.Slider(c, &pos, 0, max(duration.Seconds(), 0.1)).FillWidth().Label(label + "播放位置").Changed() {
		seek(time.Duration(pos * float64(time.Second)))
	}
	ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).FillWidth().Children(func() {
		action, icon := "播放", iconPlay
		if playing {
			action, icon = "暂停", iconPause
		}
		iconButton(c.Key("play-toggle"), icon, action, true, false, func() {
			if playing {
				pause()
				return
			}
			if position >= duration {
				seek(0)
			}
			play()
		}).Description(label)
		ui.Button(c, "重播").OnClick(func() { seek(0); play() })
		ui.Spacer(c)
		ui.Text(c, fmt.Sprintf("%.1f / %.1f 秒", pos, duration.Seconds())).FontFeatures("tnum").FontSize(px(c, 13)).TextColor(textMuted(c)).Role(ui.RoleTimer)
	})
}

func (a *app) preview(c *ui.Context) {
	colors := palette(c)
	ui.Scroll(c.Key("preview-panel")).Label("产物预览").Width(360).FillHeight().Padding(20, 16).Gap(14).Background(colors.rail).BorderWidth(0, 0, 0, 1).BorderColor(hairline(c)).Children(func() {
		r := a.project.Record(a.shotID, a.previewStage)
		st := a.statuses[a.shotID][a.previewStage]
		accepted := studio.Bool(studio.Obj(r["review"])["accepted"])
		reference := a.sound != nil && !a.isPreviewingRecord("audio", r)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().FillWidth().Children(func() {
			ui.Text(c, "预览").Role(ui.RoleHeading).Level(2).FontSize(px(c, 18)).FontWeight(600).Grow(1).Basis(0).MinWidth(px(c, 40))
			switch {
			case reference:
				statusPill(c, "参考录音", "accent")
			case st == "ready" && a.previewStage == "raw_export":
				statusPill(c, "模型原片", "success")
			case st == "ready" && a.previewStage == "export":
				statusPill(c, "已导出", "success")
			case st == "ready" && accepted:
				statusPill(c, "已确认", "success")
			case st != "empty" && st != "":
				statusPill(c, statusName(st), statusKind(st, false))
			}
		})
		a.previewTabs(c)
		if a.shot != nil && a.previewTab == 0 && st == "empty" && a.previewPath == "" && a.previewError == "" {
			a.imageExample(c)
			return
		}
		_, h := c.Size()
		height := min(float32(568), max(float32(240), h-462))
		if a.bitmap != nil {
			width, rows := a.bitmap.Size()
			height = min(height, 328*float32(rows)/float32(width))
		} else if a.sound != nil {
			height = 154
		} else if a.player == nil {
			height = max(238, px(c, 172))
		}
		ui.Column(c).FillWidth().Height(height).Radius(12).Clip().Background(colors.previewBg).Center().Children(func() {
			switch {
			case a.bitmap != nil:
				label := "场景图预览"
				if a.isBroll() {
					label = fmt.Sprintf("第 %d 镜预览", a.storyboardSlot+1)
				}
				ui.ButtonBase(c.Key("show-full-image")).Fill().Padding(0).Label("放大查看").Description(label).Tooltip("放大查看").FocusRingOffset(-3).OnClick(func() { a.zoomPreview = true }).Children(func() {
					ui.Image(c, a.bitmap).Fill().Fit(ui.Contain).Label(label)
					ui.Box(c).Absolute().Right(10).Bottom(10).Size(32, 32).Radius(8).Center().Background(ui.RGBA(10, 10, 20, .76)).Children(func() { ui.Icon(c, iconExpand).FontSize(18).TextColor(ui.Hex("#FFFFFF")) })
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
					if a.project.VoiceoverAudioMode() == providers.VoiceoverAudioMix && a.previewPath == studio.Str(r["path"]) {
						hint = "当前预览为模型原片，导出合成 MP4 时才会加入旁白。"
					}
				}
			}
			ui.Text(c, hint).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.45)
			iconButton(c, iconCheck, "满意，确认通过", true, a.busy() || !a.previewReady(a.previewStage, r), func() { a.review(a.previewStage, true) }).FillWidth()
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, strings.ToUpper(strings.TrimPrefix(filepath.Ext(a.previewPath), "."))).FontSize(px(c, 13)).TextColor(textMuted(c)).Grow(1).SingleLine().Ellipsis("…").Tooltip(a.previewPath)
			ui.Button(c, "打开所在文件夹").Padding(6, 10).OnClick(func() {
				mygo.Shell.ShowItemInFolder(a.previewPath)
			})
		})
	})
}
