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
	v := studio.Str(m[key])
	ui.Field(c.Key(fmt.Sprintf("%p:%s", m, key)), label, func() {
		var el ui.Element
		if multi {
			el = ui.TextArea(c, &v).Height(92)
		} else {
			el = ui.TextInput(c, &v)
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
	ui.Field(c.Key(fmt.Sprintf("%p:%s", m, key)), label, func() {
		changed = ui.Select(c, &v, options).FillWidth().Disabled(a.busy()).Changed()
		if changed {
			m[key] = v
			a.dirty = true
		}
	}).FillWidth()
	return changed
}

func (a *app) view(c *ui.Context) {
	applyStudioTheme(c)
	ui.Column(c).Fill().Background(colorCanvas).Children(func() {
		a.header(c)
		ui.Row(c).Grow(1).Basis(0).MinHeight(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
			a.sidebar(c)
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
	})
}

func (a *app) header(c *ui.Context) {
	ui.Row(c).Padding(10, 20).Gap(16).AlignItems(ui.Center).
		Background(colorCard).BorderWidth(0, 0, 1, 0).BorderColor(hairline(c)).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if logo := a.appLogo(); logo != nil {
				ui.Image(c, logo).Size(28, 28).Fit(ui.Contain).Radius(7).Label("数字人口播工作台Logo")
			} else {
				ui.Box(c).Size(28, 28).Radius(7).Background(colorAccent).Center().Children(func() {
					ui.Icon(c, iconVideo).FontSize(px(c, 15)).TextColor(colorOnAccent)
				})
			}
			ui.Text(c, "数字人口播工作台").FontSize(px(c, 15)).FontWeight(600).SingleLine()
			if a.project != nil {
				headerMode := "真人口播"
				if a.isBroll() {
					headerMode = "不出镜旁白"
				}
				statusPill(c, headerMode, "accent")
			}
		})
		keyBadge := ""
		if !a.anyKeyConfigured() {
			keyBadge = "待设置"
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			navPill(c, iconVideo, "开始创作", a.tab == "开始创作", "", false, func() { a.tab = "开始创作" })
			navPill(c, iconKey, "账号设置", a.tab == "账号设置", keyBadge, false, func() { a.tab = "账号设置" })
			navPill(c, iconList, "任务记录", a.tab == "任务记录", "", a.store.Busy(), func() { a.tab = "任务记录" })
		})
		ui.Spacer(c)
		if a.store.Busy() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(5, 12).Radius(999).Background(colorAccentSoft).Children(func() {
				busyMark(c, 13, "正在制作")
				ui.Text(c, "制作中").FontSize(px(c, 13)).FontWeight(400).TextColor(colorAccent).SingleLine()
			})
		}
		if a.dirty {
			iconButton(c, iconCheck, "保存改动", true, a.busy(), func() { a.save() })
		}
	})
}

func messageColor(c *ui.Context, msg string) ui.Color {
	if msg == "" || msg == "素材和项目都在这台电脑上" {
		return textMuted(c)
	}
	for _, s := range []string{"失败", "错误", "无法", "无效", "找不到"} {
		if strings.Contains(msg, s) {
			return colorDanger
		}
	}
	for _, s := range []string{"请先", "请填写", "还没", "未完成", "不能", "尚未", "占位", "待确认"} {
		if strings.Contains(msg, s) {
			return colorWarning
		}
	}
	return colorText
}

func (a *app) footer(c *ui.Context) {
	ui.Row(c).Padding(8, 20).Gap(10).AlignItems(ui.Center).
		Background(colorCanvas).Children(func() {
		msg := a.message
		if msg == "" {
			msg = "素材和项目都在这台电脑上"
		}
		idle := msg == "素材和项目都在这台电脑上"
		el := ui.Text(c, msg).FontWeight(400).TextColor(messageColor(c, msg)).Grow(1)
		if idle {
			el.FontSize(px(c, 12)).SingleLine().Ellipsis("…")
		} else {
			el.FontSize(px(c, 13)).MaxLines(3)
		}
		if a.dirty {
			statusPill(c, "未保存", "warning")
		}
	})
}

func (a *app) sidebar(c *ui.Context) {
	ui.Column(c).Width(268).FillHeight().Padding(16, 14).Gap(12).
		Background(colorCard).BorderWidth(0, 1, 0, 0).BorderColor(hairline(c)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, "项目").FontSize(px(c, 12)).FontWeight(600).TextColor(textMuted(c)).Grow(1)
			if a.project != nil && a.projectID != "" {
				dangerButton(c, "删除项目", a.busy(), func() { a.deleteProject(a.projectID) })
			}
			ui.Button(c, "导入").Disabled(a.busy()).Padding(4, 10).OnClick(a.importProject)
		})
		iconButton(c, iconPlus, "新建项目", true, a.busy(), func() {
			a.modalName = ""
			a.modalMode = providers.ModeTalkingHead
			a.newModal = true
		}).FillWidth()
		ui.Scroll(c.Key("project-list")).Height(152).Gap(5).Children(func() {
			for _, ref := range a.refs {
				active := ref.ID == a.projectID
				bg := colorSubCard
				fg := colorText
				border := hairline(c)
				if active {
					bg = colorAccentSoft
					fg = colorAccent
					border = colorAccentBorder
				}
				b := ui.ButtonBase(c.Key("proj-"+ref.ID)).Label(ref.Name).FillWidth().
					Padding(8, 10).Radius(10).Background(bg).Border(1, border).Cursor(ui.CursorPointer).
					Disabled(a.working).OnClick(func() { a.selectProject(ref.ID) })
				if !active && b.Hovered() {
					b.Background(colorMutedSoft)
				}
				b.Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
						ui.Icon(c, iconFolder).FontSize(px(c, 14)).TextColor(fg)
						ui.Text(c, ref.Name).FontSize(px(c, 13)).FontWeight(600).TextColor(fg).Grow(1).SingleLine().Ellipsis("…")
					})
				})
			}
			if len(a.refs) == 0 {
				ui.Text(c, "还没有项目").FontSize(px(c, 13)).FontWeight(400).TextColor(textMuted(c)).LineHeight(1.43)
			}
		})
		ui.Divider(c)
		ui.Row(c).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, "视频").FontSize(px(c, 12)).FontWeight(600).TextColor(textMuted(c)).Grow(1)
			if a.project != nil && a.shotID != "" {
				dangerButton(c, "删除当前", a.busy(), func() { a.deleteShot(a.shotID) })
			}
			if a.project != nil {
				statusPill(c, fmt.Sprintf("%d 条", len(a.project.Script)), "muted")
			}
		})
		ui.Scroll(c.Key("shot-list")).Grow(1).Gap(6).Children(func() {
			if a.project != nil {
				for i, shot := range a.project.Script {
					id := studio.Str(shot["id"])
					active := id == a.shotID
					badgeText, badgeKind := a.shotSummaryBadge(id)
					bg := colorSubCard
					border := hairline(c)
					titleColor := colorText
					if active {
						bg = colorAccentSoft
						border = colorAccent
						titleColor = colorAccent
					}
					title := studio.Str(shot["title"])
					if title == "" {
						title = fmt.Sprintf("第 %d 条口播", i+1)
					}
					b := ui.ButtonBase(c.Key("shot-"+id)).Label(fmt.Sprintf("%02d %s", i+1, title)).
						FillWidth().Padding(10).Radius(10).Background(bg).Border(1, border).
						Cursor(ui.CursorPointer).Disabled(a.working).OnClick(func() { a.selectShot(id) })
					if !active && b.Hovered() {
						b.Background(colorMutedSoft)
					}
					b.Children(func() {
						ui.Column(c).Gap(4).FillWidth().Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
								ui.Text(c, fmt.Sprintf("%02d", i+1)).FontSize(px(c, 13)).Bold().TextColor(titleColor)
								ui.Text(c, title).FontSize(px(c, 13)).FontWeight(600).TextColor(titleColor).Grow(1).SingleLine().Ellipsis("…")
							})
							ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
								ui.Text(c, truncateRunes(studio.Str(shot["t"]), 12)).FontSize(px(c, 13)).TextColor(textMuted(c)).Grow(1).SingleLine().Ellipsis("…")
								statusPill(c, badgeText, badgeKind)
							})
						})
					})
				}
			}
		})
		addLabel := "新增口播"
		if a.isBroll() {
			addLabel = "新增条目"
		}
		iconButton(c, iconPlus, addLabel, false, a.busy() || a.project == nil, func() {
			if !a.save() {
				return
			}
			id := fmt.Sprintf("s%d", time.Now().UnixNano())
			shot := studio.M{
				"id":     id,
				"title":  "新口播",
				"t":      "请填写本条口播文案。",
				"scene":  "人物正面半身，固定机位，商品在身旁桌面上，人物始终为主。",
				"motion": "自然眨眼、轻微点头、小幅手势。",
			}
			if a.isBroll() {
				shot = studio.DefaultBrollShot(id, "新旁白带货")
			}
			if e := a.store.SaveScene(a.projectID, shot); e != nil {
				a.message = e.Error()
				return
			}
			a.selectShot(id)
			a.step = 1
		}).FillWidth()
	})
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
	if a.project != nil && st["video"] == "ready" {
		if studio.Bool(studio.Obj(a.project.Record(id, "video")["review"])["accepted"]) {
			return "待导出", "success"
		}
		return "看视频", "warning"
	}
	for _, stage := range checkStages {
		if st[stage] == "stale" {
			return "待重做", "warning"
		}
	}
	imagesReady := st["image"] == "ready"
	anyImgReady := imagesReady
	if a.isBroll() && a.project != nil {
		imagesReady = false
		anyImgReady = false
		if sh, err := a.project.Find(id); err == nil {
			sb := a.project.ShotStoryboard(sh)
			imagesReady = len(sb) >= studio.MinStoryboardShots
			for i := range sb {
				if st[studio.ImageStageKey(i)] == "ready" {
					anyImgReady = true
				} else {
					imagesReady = false
				}
			}
		}
	}
	if st["audio"] == "ready" && imagesReady {
		return "可生视频", "accent"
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
	if a.isBroll() && anyImgReady {
		return "分镜图中", "accent"
	}
	return "待开始", "muted"
}

func (a *app) newProjectModal(c *ui.Context) {
	ui.Modal(c, &a.newModal, func() {
		curMode := providers.NormalizeMode(a.modalMode)
		ui.Column(c).Width(560).Gap(16).Children(func() {
			ui.Text(c, "新建项目").FontSize(px(c, 28)).FontWeight(600).LineHeight(1.15)
			ui.Text(c, "起个名字，选一种做法。创建之后不能改模式。").FontSize(px(c, 15)).FontWeight(400).TextColor(textMuted(c)).LineHeight(1.47)
			ui.Field(c, "项目名称", func() {
				placeholder := "比如：春季好物口播带货"
				if curMode == providers.ModeVoiceoverBroll {
					placeholder = "比如：珍珠耳环不出镜旁白带货"
				}
				ui.TextInput(c, &a.modalName).AutoFocus().Placeholder(placeholder).FillWidth()
			}).FillWidth()
			ui.Text(c, "做法").FontSize(px(c, 12)).FontWeight(600).TextColor(textMuted(c))
			ui.Row(c).Gap(10).FillWidth().Children(func() {
				for _, opt := range []struct {
					mode, title, desc string
				}{
					{providers.ModeTalkingHead, "真人口播带货", "真人出镜对口型讲解，适合单人种草与口播卖货"},
					{providers.ModeVoiceoverBroll, "不出镜旁白带货", "3–4 张不同场景分镜图无缝转场，画外音配音 + 环境声"},
				} {
					selected := curMode == opt.mode
					bg := colorSubCard
					border := hairline(c)
					titleCol := colorText
					if selected {
						bg = colorAccentSoft
						border = colorAccent
						titleCol = colorAccent
					}
					b := ui.ButtonBase(c.Key("modal-mode-"+opt.mode)).Label(opt.title).Grow(1).Padding(14).Radius(8).
						Background(bg).Border(1, border).Cursor(ui.CursorPointer).OnClick(func() { a.modalMode = opt.mode })
					if !selected && b.Hovered() {
						b.Background(colorCanvas)
					}
					b.Children(func() {
						ui.Column(c).Gap(6).FillWidth().Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
								ui.Text(c, opt.title).FontSize(px(c, 15)).FontWeight(600).TextColor(titleCol).Grow(1)
								if selected {
									statusPill(c, "已选", "accent")
								}
							})
							ui.Text(c, opt.desc).FontSize(px(c, 13)).FontWeight(400).TextColor(textMuted(c)).LineHeight(1.43)
						})
					})
				}
			})
			ui.Row(c).Gap(8).Justify(ui.End).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Button(c, "取消").OnClick(func() { a.newModal = false })
				if curMode == providers.ModeTalkingHead {
					iconButton(c, iconPlus, "创建空白项目", true, a.busy(), a.addProject)
				} else {
					iconButton(c, iconPlus, "创建旁白带货项目", true, a.busy(), a.addProject)
				}
			})
		})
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
	if accepted && (!a.isPreviewingRecord(stage, r) || (studio.IsImageStage(stage) && a.bitmap == nil) || (stage == "audio" && a.sound == nil) || (stage == "video" && (a.player == nil || !a.player.Ready() || a.player.Err() != nil))) {
		a.message = "请先在右侧预览当前内容，看清或听清后再确认通过"
		return
	}
	if e := a.store.Review(a.projectID, a.shotID, stage, accepted); e != nil {
		a.message = e.Error()
	} else if accepted {
		a.message = "已确认通过"
	} else {
		a.message = "已标记不通过，可修改后重新生成"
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

func stageHeight(c *ui.Context) float32 {
	_, h := c.Size()
	if h > 0 && h < 860 {
		return 240
	}
	return 420
}

func (a *app) preview(c *ui.Context) {
	ui.Column(c).Width(360).FillHeight().Padding(20, 16).Gap(12).
		Background(colorCard).BorderWidth(0, 0, 0, 1).BorderColor(hairline(c)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Text(c, "产物预览").FontSize(px(c, 17)).FontWeight(600).Grow(1)
			if a.project != nil && a.shotID != "" && a.previewStage != "" {
				st := a.statuses[a.shotID][a.previewStage]
				if st == "ready" && studio.Bool(studio.Obj(a.project.Record(a.shotID, a.previewStage)["review"])["accepted"]) {
					statusPill(c, "✓ 已确认", "success")
				} else if st != "empty" {
					statusPill(c, statusName(st), statusKind(st, false))
				}
			}
		})
		seg := a.previewTab
		imgTabLabel := "场景图"
		if a.isBroll() {
			imgTabLabel = "分镜图"
		}
		if ui.Segmented(c, &seg, imgTabLabel, "配音", "视频", "成片").FillEqually().Label("切换预览类型").Changed() {
			a.previewTab = seg
			if seg >= 0 && seg < len(previewStages) {
				target := previewStages[seg]
				if seg == 0 && studio.IsImageStage(a.previewStage) {
					target = a.previewStage
				}
				a.openPreview(target)
			}
		}
		if a.previewTab == 0 && a.isBroll() && a.project != nil && a.shot != nil {
			sb := a.ensureShotStoryboard()
			ui.Row(c).Gap(6).FillWidth().Wrap().Children(func() {
				for i := range sb {
					k := studio.ImageStageKey(i)
					active := a.previewStage == k
					var b ui.Element
					if active {
						b = ui.PrimaryButton(c.Key("preview-slot-"+k), fmt.Sprintf("镜 %d", i+1))
					} else {
						b = ui.Button(c.Key("preview-slot-"+k), fmt.Sprintf("镜 %d", i+1))
					}
					b.Padding(4, 10).OnClick(func() { a.openPreview(k) })
				}
			})
		}
		ui.Column(c).FillWidth().Height(stageHeight(c)).Radius(18).Background(colorPreviewBg).Center().Padding(10).
			Shadow(3, 5, 30, 0, ui.RGBA(0, 0, 0, 0.22)).Children(func() {
			switch {
			case a.bitmap != nil:
				ui.Image(c, a.bitmap).Fill().Fit(ui.Contain).Radius(12).Label("场景图预览")
			case a.player != nil:
				ui.Video(c, a.player).Fill().Fit(ui.Contain).Radius(12).Label("口播视频预览")
			case a.sound != nil:
				if a.sound.Playing() && !c.Preferences().ReduceMotion {
					c.After(200 * time.Millisecond)
				} else if a.sound.Playing() {
					c.After(time.Second)
				}
				ui.Column(c).Center().Gap(14).Padding(20).Children(func() {
					ui.Box(c).Size(64, 64).Radius(32).Background(colorAccent).Center().Children(func() {
						ui.Icon(c, iconMic).FontSize(px(c, 26)).TextColor(colorOnAccent)
					})
					ui.Text(c, fmt.Sprintf("配音时长 %.2f 秒", a.sound.Duration().Seconds())).FontSize(px(c, 17)).FontWeight(600).TextColor(colorOnAccent)
					ui.Row(c).Gap(10).Children(func() {
						iconButton(c, iconPlay, "播放配音", true, false, func() { a.sound.Play() })
						iconButton(c, iconPause, "暂停配音", false, false, func() { a.sound.Pause() })
					})
				})
			default:
				ui.Column(c).Center().Gap(12).Padding(28).Children(func() {
					ui.Box(c).Size(56, 56).Radius(28).Background(ui.Hex("#2C2C2E")).Center().Children(func() {
						ui.Icon(c, iconVideo).FontSize(px(c, 24)).TextColor(ui.Hex("#F5F5F7"))
					})
					ui.Text(c, "做好的画面会出现在这里").FontSize(px(c, 15)).FontWeight(400).TextColor(ui.Hex("#CCCCCC")).TextAlign(ui.Center).LineHeight(1.4)
				})
			}
		})
		if a.player != nil {
			if er := a.player.Err(); er != nil {
				statusPill(c, "视频解码失败："+er.Error(), "danger")
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				label := "播放"
				icon := iconPlay
				if a.player.Playing() {
					label = "暂停"
					icon = iconPause
				}
				iconButton(c, icon, label, true, false, func() {
					if a.player.Playing() {
						a.player.Pause()
					} else {
						a.player.Play()
					}
				})
				ui.Button(c, "重头播放").OnClick(func() { a.player.Seek(0); a.player.Play() })
				ui.Spacer(c)
				pos := a.player.Position().Seconds()
				ui.Text(c, fmt.Sprintf("%.1f / %.1f 秒", pos, a.player.Duration().Seconds())).FontSize(px(c, 13)).TextColor(textMuted(c))
			})
			pos := a.player.Position().Seconds()
			if ui.Slider(c, &pos, 0, max(a.player.Duration().Seconds(), 0.1)).FillWidth().Label("视频播放位置").Changed() {
				a.player.Seek(time.Duration(pos * float64(time.Second)))
			}
		}
		if a.sound != nil {
			pos := a.sound.Position().Seconds()
			dur := a.sound.Duration().Seconds()
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Button(c, "重头播放").OnClick(func() { a.sound.Seek(0); a.sound.Play() })
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf("%.1f / %.1f 秒", pos, dur)).FontSize(px(c, 13)).TextColor(textMuted(c))
			})
			if ui.Slider(c, &pos, 0, max(dur, 0.1)).FillWidth().Label("配音播放位置").Changed() {
				a.sound.Seek(time.Duration(pos * float64(time.Second)))
			}
		}
		if a.previewError != "" {
			ui.Text(c, a.previewError).FontSize(px(c, 13)).TextColor(colorWarning)
		}
		if a.project != nil && a.shotID != "" && a.previewStage != "" && a.previewStage != "export" {
			r := a.project.Record(a.shotID, a.previewStage)
			st := a.statuses[a.shotID][a.previewStage]
			accepted := studio.Bool(studio.Obj(r["review"])["accepted"])
			if st == "ready" && a.isPreviewingRecord(a.previewStage, r) {
				if accepted {
					statusPill(c, "✓ 本项已确认通过", "success")
				} else {
					successButton(c, iconCheck, "满意，确认通过", a.busy(), func() { a.review(a.previewStage, true) })
				}
			}
		}
		if a.previewPath != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Text(c, filepath.Base(a.previewPath)).FontSize(px(c, 13)).TextColor(textMuted(c)).Grow(1).SingleLine().Ellipsis("…")
				ui.Button(c, "打开所在文件夹").Padding(4, 10).OnClick(func() { mygo.Shell.ShowItemInFolder(a.previewPath) })
			})
		}
		ui.Divider(c)
		softCard(c).Children(func() {
			ui.Text(c, "看这三处").FontSize(px(c, 14)).FontWeight(600)
			tip := "1. 主播五官、服装和商品外观自然一致\n2. 台词完整无漏词，声音像本人\n3. 开头、中间、结尾口型都贴合说话节奏"
			if a.isBroll() {
				tip = "1. 3–4 张分镜图场景各异，且无人物张嘴对着镜头说话\n2. 旁白配音吐字清晰完整，商品名称和卖点准确\n3. 画面切换与转场自然流畅，配音与环境声比例舒适"
			}
			ui.Text(c, tip).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.5)
		})
	})
}
