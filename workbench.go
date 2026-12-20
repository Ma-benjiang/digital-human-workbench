package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

func containsCount(s string) bool {
	switch s {
	case "1", "2", "3", "4", "5":
		return true
	default:
		return false
	}
}

func (a *app) goToStep(step int) {
	// Keep the draft in memory while navigating to an unresolved task.
	if a.project.Unresolved() || a.save() {
		if a.step == step {
			return
		}
		a.step = step
		a.previewForStep()
	}
}

func (a *app) workbench(c *ui.Context) {
	if a.project == nil {
		a.welcomeScreen(c)
		return
	}
	ui.Column(c.Key("workbench-root")).Role(ui.RoleMain).Grow(1).MinWidth(0).Basis(0).FillHeight().Children(func() {
		a.stepGuideBar(c)
		ui.Row(c).Grow(1).MinHeight(0).Basis(0).FillWidth().AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Basis(0).FillHeight().Children(func() {
				key := fmt.Sprintf("%s-%s-step-%d", a.projectID, a.shotID, a.step)
				gutter := float32(spaceXL)
				if compactSteps(c) {
					gutter = spaceLG
				}
				ui.Scroll(c.Key(key)).Grow(1).MinHeight(0).FillWidth().Padding(gutter).Gap(spaceLG).Children(func() {
					if a.shot == nil && a.step > 0 {
						card(c).Children(func() {
							sectionHeader(c, iconVideo, "还没有视频", "为当前项目添加一条视频，开始写台词。")
							iconButton(c, iconPlus, a.videoAction(), true, a.busy(), a.startVideo)
						})
						if a.step == 1 && len(a.candidates) > 0 {
							a.draftTools(c)
						}
						return
					}
					switch a.step {
					case 0:
						a.stepAssets(c)
					case 1:
						a.stepScriptAndVoice(c)
					case 2:
						a.stepVisuals(c)
					case 3:
						a.stepExport(c)
					}
				})
				if a.shot != nil {
					a.stepNavigation(c)
				}
			})
			if a.shot != nil {
				a.preview(c)
			}
		})
	})
}

func (a *app) welcomeScreen(c *ui.Context) {
	_, h := c.Size()
	top := min(float32(108), max(float32(26), (h-654)/3))
	ui.Scroll(c.Key("welcome")).Grow(1).FillHeight().Padding(top, 32, 26, 32).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Role(ui.RoleMain).MaxWidth(828).FillWidth().Gap(22).Children(func() {
			ui.Row(c).Gap(20).AlignItems(ui.Center).FillWidth().Wrap().Children(func() {
				ui.Column(c).Gap(8).Grow(1).Children(func() {
					ui.Text(c, "创建商品视频").Role(ui.RoleHeading).Level(1).FontSize(px(c, 32)).FontWeight(600).LineHeight(1.25)
					ui.Text(c, "选定项目的视频形式，工作台会同时建立第一条草稿。").FontSize(px(c, 15)).TextColor(textMuted(c)).LineHeight(1.5)
				})
				iconButton(c, iconFolder, "导入已有项目", false, a.busy(), a.importProject)
			})
			a.projectForm(c, false)
		})
	})
}

func (a *app) stepGuideBar(c *ui.Context) {
	colors := palette(c)
	steps := []string{"准备素材", "台词与声音", "画面与视频", "审片与导出"}
	short := []string{"素材", "台词与声音", "画面与视频", "审片导出"}
	if a.isBroll() {
		steps[2], short[2] = "分镜与视频", "分镜与视频"
	}
	done := [4]bool{a.step0Done(), a.step1Done(), a.step2Done(), a.step3Done()}
	ui.Row(c).Role(ui.RoleNavigation).Label("制作步骤").Padding(0, spaceXL).Gap(spaceXS).FillWidth().AlignItems(ui.Center).Background(colors.rail).BorderWidth(0, 0, 1, 0).BorderColor(hairline(c)).Children(func() {
		a.stepButtons(c, steps, short, done, compactSteps(c))
	})
}

func compactSteps(c *ui.Context) bool {
	w, _ := c.Size()
	scale := c.Preferences().TextScale
	if scale <= 0 {
		scale = 1
	}
	return (w > 0 && w < 1280) || scale > 1.15
}

func (a *app) stepButtons(c *ui.Context, steps, short []string, done [4]bool, compact bool) {
	colors := palette(c)
	for i, title := range steps {
		active := a.step == i
		label := title
		if compact {
			label = short[i]
		}
		fg, weight := textMuted(c), 500
		if i > 0 && !compact {
			ui.Icon(c, iconChevron).Rotate(-90).FontSize(14).TextColor(textMuted(c)).Role(ui.RoleNone)
		}
		b := ui.ButtonBase(c.Key(fmt.Sprintf("step-%d", i))).Label(title).Basis(0).Grow(1).MinWidth(0).Padding(13, 2).Gap(spaceSM).FocusRingOffset(-3).OnClick(func() { a.goToStep(i) })
		if active {
			b.Current(ui.CurrentStep).BorderWidth(0, 0, 2, 0).BorderColor(colors.accentBorder)
			fg, weight = colors.accent, 600
		}
		if done[i] {
			b.Description("已完成")
		}
		if c.Preferences().TextScale > 1.55 {
			label = []string{"素材", "声音", "画面", "导出"}[i]
		}
		controlFace(c, b, colors.rail, colors.hover)
		b.Children(func() {
			size := px(c, 22)
			mark := ui.Box(c).Size(size, size).Radius(size / 2).Center().Shrink(0)
			switch {
			case done[i]:
				mark.Background(colors.successSoft).Children(func() { ui.Icon(c, iconCheck).FontSize(px(c, 15)).TextColor(colors.success) })
			case active:
				mark.Background(colors.primary).Children(func() { ui.Text(c, fmt.Sprint(i+1)).FontSize(px(c, 13)).FontWeight(600).TextColor(colors.onAccent) })
			default:
				mark.Children(func() {
					ui.Text(c, fmt.Sprintf("%02d", i+1)).FontFeatures("tnum").FontSize(px(c, typeNote)).TextColor(fg)
				})
			}
			ui.Text(c, label).FontSize(px(c, typeBody)).FontWeight(weight).TextColor(fg).SingleLine()
		})
	}
}

func (a *app) step0Done() bool {
	if a.project == nil {
		return false
	}
	if a.isBroll() {
		return studio.Exists(a.project.Local(a.config["product_image"])) || a.imageStepReady()
	}
	return studio.Exists(a.project.Local(a.config["avatar"])) || a.imageStepReady()
}
func (a *app) scriptReady() bool {
	return a.shot != nil && !studio.IsPlaceholderScript(studio.Str(a.shot["t"]))
}

func (a *app) imageStepReady() bool {
	if a.project == nil || a.shotID == "" {
		return false
	}
	if a.isBroll() {
		return a.shotAllImagesApproved(a.shotID)
	}
	return a.statuses[a.shotID]["image"] == "ready" && studio.Bool(studio.Obj(a.project.Record(a.shotID, "image")["review"])["accepted"])
}

func (a *app) audioStepReady() bool {
	if !a.scriptReady() {
		return false
	}
	if !studio.UsesReference(a.shot) {
		return true
	}
	r := a.project.Record(a.shotID, "audio")
	return a.statuses[a.shotID]["audio"] == "ready" && studio.Bool(studio.Obj(r["review"])["accepted"]) && studio.Num(r["seconds"]) >= 2 && studio.Num(r["seconds"]) <= a.project.MaxAudioSeconds()
}

func (a *app) step1Done() bool {
	return a.audioStepReady()
}
func (a *app) step2Done() bool {
	return a.audioStepReady() && a.videoApproved(a.shotID)
}
func (a *app) videoApproved(id string) bool {
	return a.statuses[id]["video"] == "ready" && studio.Bool(studio.Obj(a.project.Record(id, "video")["review"])["accepted"])
}
func (a *app) step3Done() bool {
	return a.statuses[a.shotID]["export"] == "ready"
}

func (a *app) stepGaps() []string {
	switch a.step {
	case 0:
		if !a.step0Done() {
			if a.isBroll() {
				return []string{"上传商品图或在第 3 步提供画面"}
			}
			return []string{"上传主播正面照或在第 3 步自备场景图"}
		}
	case 1, 2:
		if !a.scriptReady() {
			return []string{"填写台词或选用候选文案"}
		}
		if !a.audioStepReady() {
			return []string{"试听并确认参考音频"}
		}
		if a.step == 2 && !a.imageStepReady() && !a.shoot.SourceOnly() {
			return []string{"确认画面"}
		}
	case 3:
		if !a.videoApproved(a.shotID) {
			return []string{"审看并确认视频"}
		}
	}
	return nil
}

func (a *app) currentVoiceID() string {
	if a.project == nil || a.shot == nil {
		return ""
	}
	if id := strings.TrimSpace(a.project.SelectedVoice(a.shot)); id != "" {
		return id
	}
	return a.enrolledVoice
}

func (a *app) voiceReferenceBox(c *ui.Context) {
	vp := studio.Str(a.config["voice_provider"])
	path := a.project.Local(a.config["voice_reference"])
	hasFile := studio.Exists(path)
	box := ui.Column(c.Key("clone-voice")).Gap(10).FillWidth()
	a.revealJobStage(box, "enroll")
	box.Children(func() {
		if vp == "minimax" {
			a.field(c, a.config, "clone_name", "新音色 ID", false)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			label := "上传克隆样本"
			if hasFile {
				label = "更换克隆样本"
			}
			softButton(c, iconUpload, label, a.busy() || a.project.Unresolved(), func() { a.chooseAsset("voice_reference") })
			if hasFile {
				quietButton(c, iconPlay, "试听样本", false, func() {
					a.openAudioFile(path)
					if a.sound != nil {
						a.sound.Play()
					}
				}).Tooltip(filepath.Base(path))
			}
		})
		rec := a.project.StageRecord("project", "enroll")
		switch rec["status"] {
		case "pending", "download_failed":
			iconButton(c, iconRefresh, "恢复音色查询", true, a.busy(), func() { a.generate("enroll", false, true) })
		case "uncertain", "submitting":
			id := a.taskIDPtr("enroll")
			inputFace(c, ui.TextInput(c, id).Placeholder("原音色 ID").Label("原音色 ID").FillWidth()).Disabled(a.busy())
			ui.Row(c).Gap(8).Wrap().Children(func() {
				softButton(c, iconHistory, "关联原音色 ID", a.busy() || strings.TrimSpace(*id) == "", func() {
					if err := a.store.Resolve(a.projectID, "project", "enroll", strings.TrimSpace(*id), false); err != nil {
						a.message = err.Error()
						return
					}
					delete(a.taskIDs, "enroll")
					a.refresh()
				})
				quietButton(c, iconKey, "已核实后解锁", a.busy(), func() { a.unlockProject("enroll") })
			})
		default:
			if a.enrolledVoice != "" {
				ui.Text(c, "已克隆音色 · "+a.enrolledVoice).TextColor(palette(c).success)
			}
			if hasFile {
				softButton(c, iconMic, "克隆音色", a.busy() || (vp == "minimax" && strings.TrimSpace(studio.Str(a.config["clone_name"])) == ""), func() { a.generate("enroll", false, false) })
			}
		}
	})
}

func (a *app) pictureInput(c *ui.Context, kind, name, guidance string) {
	colors := palette(c)
	path := a.project.Local(a.config[kind])
	pick := "上传" + name
	bm := a.fileThumb(path)
	if bm != nil {
		pick = "更换" + name
		w, h := bm.Size()
		shape := "方形"
		if w > h {
			shape = "横图"
		} else if h > w {
			shape = "竖图"
		}
		guidance = shape + " · " + strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), "."))
	} else if path != "" {
		pick = "重新上传" + name
		guidance = "图片缺失或无法读取，请选择其他文件。"
	}
	b := ui.ButtonBase(c.Key("asset-" + kind)).FillWidth().Label(pick).Description(guidance).Gap(spaceLG).Padding(spaceLG).Radius(radiusInset).Disabled(a.busy()).OnClick(func() { a.chooseAsset(kind) })
	controlFace(c, b, colors.subCard, colors.hover)
	if path != "" {
		b.Tooltip(path)
	}
	if c.Preferences().HighContrast {
		b.Border(1, hairline(c))
	}
	b.Children(func() {
		if bm != nil {
			ui.Image(c, bm).Size(68, 68).Fit(ui.Cover).Radius(7).Label(name)
		} else {
			icon := iconImage
			if kind == "avatar" {
				icon = iconUser
			}
			ui.Icon(c, icon).FontSize(25).TextColor(textMuted(c))
		}
		ui.Column(c).Basis(0).MinWidth(0).Grow(1).Gap(5).Children(func() {
			ui.Text(c, pick).FontWeight(500).FontSize(px(c, 15)).TextColor(colors.text)
			ui.Text(c, guidance).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.45).MaxLines(3)
		})
		ui.Icon(c, iconUpload).FontSize(px(c, 18)).TextColor(textMuted(c))
	})
}

func (a *app) productAssetsCard(c *ui.Context) {
	card(c).Children(func() {
		hint := "可选。视频模型可分别参考商品图和主播照。"
		if a.isBroll() {
			hint = "可直接用商品图生成视频，也可在第 3 步准备分镜图。"
		}
		sectionHeader(c, iconBag, "商品图片与卖点", hint)
		a.pictureInput(c, "product_image", "商品图", "选择清晰的单品照片，避免带大片文字的电商列表截图。")
		a.field(c, a.config, "brief", "商品核心卖点", true)
		ui.Collapsible(c, "参考样稿（可选）", &a.showReference, func() {
			a.field(c, a.config, "style_reference", "参考语气和节奏，可粘贴 1–2 条样稿", true)
		})
	})
}

func (a *app) stepAssets(c *ui.Context) {
	if !a.isBroll() {
		card(c).Children(func() {
			sectionHeader(c, iconUser, "主播形象", "")
			a.pictureInput(c, "avatar", "主播正面照", "选择光线自然、嘴部无遮挡的授权照片。已有场景图可在第 3 步上传。")
		})
	}
	a.productAssetsCard(c)
	if a.isBroll() {
		card(c).Children(func() {
			sectionHeader(c, iconUser, "模特参考照（可选）", "用于分镜里的试戴或手持展示，旁白来自画外。")
			a.pictureInput(c, "avatar", "模特参考照", "仅在开启模特展示的分镜中使用。")
			if studio.Exists(a.project.Local(a.config["avatar"])) {
				dangerButton(c, "移除模特照", a.busy(), a.clearOptionalModel).AlignSelf(ui.Start)
			}
		})
	}
}

func (a *app) stepNavigation(c *ui.Context) {
	colors := palette(c)
	gaps := a.stepGaps()
	ui.Column(c).FillWidth().Padding(spaceMD, spaceXL).Gap(spaceSM).Background(colors.rail).BorderWidth(1, 0, 0, 0).BorderColor(hairline(c)).Children(func() {
		if len(gaps) > 0 && a.lockedStepStage() == "" {
			msg := "还需要：" + strings.Join(gaps, " · ")
			ui.Text(c, msg).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.4).MaxLines(2).Tooltip(msg)
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if a.step > 0 {
				quietButton(c, iconBack, "上一步", false, func() { a.goToStep(a.step - 1) })
			}
			ui.Spacer(c)
			if target := a.lockedStepStage(); target != "" {
				quietButton(c, iconFocus, "定位未完成任务", a.busy(), func() {
					a.revealStage = target
					if target == "text" {
						a.showDrafts = true
					} else if target != "enroll" {
						a.openPreview(target)
					}
				})
				return
			}
			switch a.step {
			case 0:
				iconButton(c, iconArrow, "下一步：台词与声音", true, false, func() { a.goToStep(1) })
			case 1:
				if !a.scriptReady() {
					iconButton(c, iconEdit, "填写台词", true, false, func() { a.revealStage = "script" })
				} else if !a.audioStepReady() {
					a.reviewShortcut(c, "audio")
				} else {
					iconButton(c, iconArrow, "下一步：安排画面", true, false, func() { a.goToStep(2) })
				}
			case 2:
				switch {
				case a.shoot.SourceOnly():
					iconButton(c, iconSparkles, shootLabel(a.shoot.Mode), true, a.busy() || a.project.Unresolved(), a.startPerformance)
				case !a.scriptReady():
					iconButton(c, iconEdit, "填写台词", true, false, func() { a.goToStep(1); a.revealStage = "script" }).Description("先填写台词，再选择原生生成或参考音频")
				case !a.audioStepReady():
					iconButton(c, iconSound, "准备参考音频", true, false, func() { a.goToStep(1); a.revealStage = "audio" })
				case !a.imageStepReady():
					a.reviewShortcut(c, "image")
				case a.statuses[a.shotID]["video"] == "ready" && !a.dirty:
					iconButton(c, iconArrow, "下一步：审片与导出", true, false, func() { a.goToStep(3) })
				default:
					if label, target := a.missingService("video"); label != "" {
						iconButton(c, iconSettings, label, true, a.busy(), func() { a.configureService(target) })
					} else if _, err := a.cloudTiming(); err != nil {
						iconButton(c, iconEdit, "调整分镜时间", true, false, func() { a.revealStage = "timing" }).Tooltip(err.Error())
					} else if a.isBroll() {
						iconButton(c, iconSparkles, "生成旁白视频", true, a.busy() || a.project.Unresolved(), func() {
							a.generate("video", a.statuses[a.shotID]["video"] == "ready", false)
						})
					} else {
						iconButton(c, iconSparkles, "生成演绎样片", true, a.busy() || a.project.Unresolved(), a.startPerformance)
					}
				}
			case 3:
				if a.statuses[a.shotID]["video"] != "ready" {
					iconButton(c, iconVideo, "前往制作视频", true, false, func() { a.goToStep(2) })
				} else if !a.videoApproved(a.shotID) {
					a.reviewShortcut(c, "video")
				} else {
					iconButton(c, iconDownload, "导出当前视频 (MP4)", true, a.busy(), a.export)
				}
			}
		})
	})
}

func (a *app) lockedStepStage() string {
	switch a.step {
	case 1:
		for _, stage := range []string{"enroll", "text"} {
			if stageLocked(studio.Str(a.project.StageRecord("project", stage)["status"])) {
				return stage
			}
		}
		if stageLocked(a.statuses[a.shotID]["audio"]) {
			return "audio"
		}
	case 2:
		for _, stage := range append([]string{"video"}, studio.AllShotImageStages...) {
			if stageLocked(a.statuses[a.shotID][stage]) {
				return stage
			}
		}
	}
	return ""
}

func (a *app) nextImageStage() string {
	if a.isBroll() && !a.project.SingleProduct(a.shot) {
		for i := range a.ensureShotStoryboard() {
			k := studio.ImageStageKey(i)
			if a.statuses[a.shotID][k] != "ready" || !studio.Bool(studio.Obj(a.project.Record(a.shotID, k)["review"])["accepted"]) {
				return k
			}
		}
	}
	return "image"
}

func (a *app) reviewShortcut(c *ui.Context, stage string) {
	label := "准备画面"
	if stage == "image" && a.isBroll() && !a.project.SingleProduct(a.shot) {
		stage = a.nextImageStage()
		i, _ := studio.ImageStageIndex(stage)
		label = fmt.Sprintf("准备第 %d 镜", i+1)
	} else if stage == "audio" {
		label = "准备参考音频"
	} else if stage == "video" {
		label = "前往制作视频"
	}
	st := a.statuses[a.shotID][stage]

	if st == "ready" {
		if a.previewStage == stage && a.previewReady(stage, a.project.Record(a.shotID, stage)) {
			ui.Text(c, "请在右侧确认").FontSize(px(c, 13)).TextColor(palette(c).accent)
			return
		}
		label = "预览并确认"
	}
	iconButton(c, iconArrow, label, false, false, func() { a.openPreview(stage); a.revealStage = stage })
}

func (a *app) stepScriptAndVoice(c *ui.Context) {
	if a.revealStage == "text" {
		a.showDrafts = true
	}
	a.scriptEditor(c)
	if a.showDrafts {
		a.draftTools(c)
	}
	a.voiceCard(c)
}

func (a *app) stepVisuals(c *ui.Context) {
	a.versionControls(c)
	v, m := setupVideo(a.config)
	card(c).Children(func() {
		if m == "" {
			quietButton(c, iconSettings, "选择视频模型", a.busy(), func() { a.configureService("video-model") })
		} else {
			sectionHeader(c, iconVideo, providers.VendorLabel(v)+" · "+m, "")
			a.selectField(c, a.config, "resolution", "清晰度", providers.Describe(v, "video", m).Resolutions)
		}
		if a.isBroll() {
			single := a.project.SingleProduct(a.shot)
			ui.RadioGroup(c.Key("image-mode"), func() {
				for _, option := range []struct {
					single bool
					label  string
				}{{true, "商品单图"}, {false, "多分镜"}} {
					ui.Radio(c, &single, option.single, option.label).Disabled(a.busy() || a.project.Unresolved())
				}
			}).Row().Wrap().Gap(spaceLG).Label("画面方式")
			if single != a.project.SingleProduct(a.shot) {
				a.shot["single_product"] = single
				a.dirty = true
				a.openPreview("image")
			}
			if m != "" {
				a.brollDuration(c, v, m)
			}
		}
	})
	if a.isBroll() {
		if a.project.SingleProduct(a.shot) {
			a.singleProductCard(c)
		} else {
			a.stepBrollSceneEditor(c)
		}
		a.videoCard(c)
		return
	}
	if a.naturalMode() {
		a.performanceOptions(c)
		a.takePicker(c)
	}
	if !a.shoot.SourceOnly() {
		if a.hasPerformance() && !a.dirty {
			ui.Collapsible(c, "调整场景与动作", &a.showDirection, func() { a.stepTalkingHeadSceneCard(c) })
		} else {
			a.stepTalkingHeadSceneCard(c)
		}
	}
	if stageLocked(a.statuses[a.shotID]["video"]) || a.statuses[a.shotID]["video"] == "failed" || a.hasPerformance() {
		a.videoCard(c)
	}
}

func (a *app) brollDuration(c *ui.Context, vendor, model string) {
	low, high := providers.ShootRange(vendor, model, 0)
	if !a.project.SingleProduct(a.shot) {
		low = max(low, providers.MinShotSeconds*len(a.ensureShotStoryboard()))
	}
	current := int(studio.Num(a.shot["target_seconds"]))
	labels := []string{"自动"}
	selected := labels[0]
	if current > 0 {
		selected = fmt.Sprintf("%d 秒", current)
	}
	for i := low; i <= high; i++ {
		labels = append(labels, fmt.Sprintf("%d 秒", i))
	}
	field := ui.Field(c, "成片时长", func() {
		if inputFace(c, ui.Select(c, &selected, labels).FillWidth()).Disabled(a.busy()).Changed() {
			delete(a.shot, "target_seconds")
			if selected != labels[0] {
				a.shot["target_seconds"] = int(studio.Num(strings.TrimSuffix(selected, " 秒")))
			}
			a.dirty = true
		}
	}).FillWidth()
	a.revealJobStage(field, "timing")
}

func (a *app) singleProductCard(c *ui.Context) {
	card(c).Children(func() {
		sectionHeader(c, iconBag, "商品单图", "只使用第一张确认图，其他分镜保留。尽量选包装完整、文字清晰的实拍照。")
		ui.Row(c).Gap(spaceSM).Wrap().Children(func() {
			if studio.Exists(a.project.Local(a.config["product_image"])) {
				softButton(c, iconBag, "用商品原图", a.busy(), func() { a.useProductAsScene(0) })
			}
			quietButton(c, iconUpload, "上传商品实拍图", a.busy(), func() { a.chooseSceneSlot(0) })
		})
		a.field(c, a.shot, "product_motion", "镜头要求（可选）", false)
		ui.Text(c, "默认轻推后停稳。可改为固定镜头，让自然光缓慢扫过商品表面。").FontSize(px(c, typeNote)).TextColor(textMuted(c))
	})
}

func (a *app) draftTools(c *ui.Context) {
	colors := palette(c)
	drafts := card(c)
	a.revealJobStage(drafts, "text")
	drafts.Children(func() {
		textRec := a.project.StageRecord("project", "text")
		textStatus := studio.Str(textRec["status"])
		locked := stageLocked(textStatus)
		vendor, params := setupStage(a.config, "text")
		model := studio.Str(params["model"])
		needsVision := studio.Str(a.config["product_image"]) != "" && !providers.Describe(vendor, "text", model).ProductReference
		label, target := a.missingService("text")
		sectionHeader(c, iconSparkles, "AI 候选文案", "根据商品资料生成草稿，选择后再应用。")
		if needsVision && label == "" && !locked {
			ui.Text(c, "有商品图时请选择支持看图的文案模型。").TextColor(colors.warning)
			label, target = "选择文案模型", "text-model"
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Wrap().FillWidth().Children(func() {
			if !containsCount(a.count) {
				a.count = "3"
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "条数").FontSize(px(c, 13)).TextColor(textMuted(c))
				ui.Select(c, &a.count, []string{"1", "2", "3", "4", "5"}).Label("生成条数").MinWidth(76).Width(px(c, 76)).Disabled(a.busy())
			})
			hookPref := studio.Str(a.config["hook_type"])
			if hookPref == "" {
				hookPref = providers.HookTypeAuto
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "开场").FontSize(px(c, 13)).TextColor(textMuted(c))
				if ui.Select(c, &hookPref, providers.HookTypes).Label("开场风格").Disabled(a.busy()).Changed() {
					if hookPref == providers.HookTypeAuto {
						delete(a.config, "hook_type")
					} else {
						a.config["hook_type"] = hookPref
					}
					a.dirty = true
				}
			})
			if label != "" && !locked {
				quietButton(c, iconSettings, label, false, func() { a.configureService(target) })
			} else {
				iconButton(c, iconSparkles, "生成候选文案", false, a.busy() || locked, func() { a.generate("text", false, false) })
			}
		})
		textRunning := a.store.Busy() && len(a.jobs) > 0 &&
			a.jobs[len(a.jobs)-1].Project == a.projectID &&
			a.jobs[len(a.jobs)-1].Stage == "text" &&
			(a.jobs[len(a.jobs)-1].Status == "queued" || a.jobs[len(a.jobs)-1].Status == "running")
		if textRunning {
			ui.Row(c.Key("text-running")).FillWidth().Padding(10).Gap(8).Radius(10).
				Background(colors.accentSoft).Border(1, colors.accentBorder).AlignItems(ui.Center).Children(func() {
				busyMark(c, 14, "正在生成文案")
				ui.Text(c, "正在调用 "+providers.VendorLabel(studio.Str(a.config["text_provider"]))+" 生成候选文案，请稍候…").
					FontSize(px(c, 12)).FontWeight(600).TextColor(colors.accent).Grow(1)
			})
		} else {
			textMsg := studio.Str(textRec["message"])
			if a.textError != "" || textStatus == "failed" || locked {
				errText := a.textError
				if errText == "" {
					errText = textMsg
				}
				if errText == "" {
					errText = "上次生成候选文案未完成，请检查网络或服务商配置"
				}
				ui.Row(c.Key("text-error")).FillWidth().Padding(10).Gap(10).Radius(10).
					Background(colors.dangerSoft).Border(1, colors.danger).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconAlert).FontSize(px(c, 16)).TextColor(colors.danger)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, "生成候选文案未完成："+errText).FontSize(px(c, 12)).FontWeight(600).TextColor(colors.danger)
						if locked {
							ui.Text(c, "请在服务商后台核实提交结果，避免重复计费。").TextColor(colors.warning)
							softButton(c, iconKey, "核实文案任务后解锁", a.busy(), func() { a.unlockProject("text") })
						} else if label == "" {
							ui.Text(c, "可直接点击上方「生成候选文案」重试").FontSize(px(c, 13)).TextColor(textMuted(c))
						}
					})
				})
			}
		}
		if len(a.candidates) > 0 {
			ui.Column(c.Key("candidate-pool")).FillWidth().Gap(12).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().FillWidth().Children(func() {
					ui.Text(c, fmt.Sprintf("%d 条候选文案", len(a.candidates))).FontSize(px(c, typeNote)).TextColor(textMuted(c)).Grow(1)
					quietButton(c, iconClose, "清空候选", a.busy(), a.clearCandidates)
				})
				for i, cand := range a.candidates {
					cid := studio.Str(cand["id"])
					cText := studio.Str(cand["t"])
					cChars, estimate := studio.EstimateSpeech(cText)
					cSec := studio.Num(cand["estimated_seconds"])
					if cSec <= 0 {
						cSec = estimate
					}
					cHookType := studio.Str(cand["hook_type"])
					cTitle := studio.Str(cand["title"])
					if cTitle == "" {
						cTitle = fmt.Sprintf("候选 %d", i+1)
					}
					ui.Box(c).Height(1).FillWidth().Background(hairline(c))
					ui.Column(c.Key("cand-" + cid)).FillWidth().Gap(spaceSM).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().FillWidth().Children(func() {
							ui.Text(c, cTitle).FontSize(px(c, 15)).FontWeight(600).Grow(1)
							if cHookType != "" {
								ui.Text(c, cHookType).FontSize(px(c, typeNote)).TextColor(textMuted(c))
							}
							ui.Text(c, fmt.Sprintf("约 %d 字 · %.1f 秒", cChars, cSec)).FontFeatures("tnum").FontSize(px(c, typeNote)).TextColor(textMuted(c))
						})
						ui.Text(c, cText).FontSize(px(c, 15)).LineHeight(1.6)
						if a.isBroll() {
							if sbSummary := studio.FormatStoryboard(a.project.ShotStoryboard(cand)); sbSummary != "" {
								ui.Text(c, sbSummary).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.4)
							}
							if sd := studio.Str(cand["sound_design"]); sd != "" {
								ui.Text(c, "声音设计："+sd).FontSize(px(c, 13)).TextColor(textMuted(c))
							}
						}
						ui.Row(c).Gap(8).Wrap().Children(func() {
							if a.shotID != "" {
								softButton(c, iconCheck, "用到当前这条", a.busy(), func() { a.applyCandidate(cid) })
							}
							quietButton(c, iconPlus, "加入视频列表", a.busy(), func() { a.addCandidateToList(cid) })
						})
					})
				}
			})
		}
	})
}

func (a *app) scriptEditor(c *ui.Context) {
	colors := palette(c)
	broll := a.isBroll()
	card(c).Children(func() {
		scriptTitle := "口播台词"
		if broll {
			scriptTitle = "旁白台词"
		}
		ui.Row(c).Gap(10).FillWidth().AlignItems(ui.Center).Wrap().Children(func() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Grow(1).Children(func() {
				ui.Icon(c, iconScript).FontSize(px(c, 19)).TextColor(colors.text)
				ui.Text(c, scriptTitle).Role(ui.RoleHeading).Level(2).FontSize(px(c, 18)).FontWeight(600)
			})
			if !a.showDrafts {
				quietButton(c, iconSparkles, "AI 帮我写", false, func() { a.showDrafts = true; a.revealStage = "text" })
			} else {
				quietButton(c, iconChevron, "收起候选", false, func() { a.showDrafts = false })
			}
		})
		a.field(c, a.shot, "title", "视频标题", false)
		a.field(c, a.shot, "t", "台词内容", true)
		chars, est := studio.EstimateSpeech(studio.Str(a.shot["t"]))
		if !a.scriptReady() || chars == 0 {
			ui.Text(c, "15 秒短片建议 48–56 字，给换气和收尾留点时间。").FontSize(px(c, 13)).TextColor(textMuted(c))
		} else {
			note := fmt.Sprintf("%d 字 · 预计 %.1f 秒", chars, est)
			fg := textMuted(c)
			if est > a.project.MaxSpeechSeconds() {
				fg = colors.warning
				note += fmt.Sprintf(" · 超过 %.0f 秒上限，建议精简", a.project.MaxSpeechSeconds())
			} else if est < 2 {
				fg = colors.warning
				note += " · 建议补充到 2 秒以上"
			}
			ui.Text(c, note).FontSize(px(c, 13)).TextColor(fg)
		}
		if broll {
			a.field(c, a.shot, "sound_design", "环境声与配乐", true)
		}
	})
}

func (a *app) reuseSceneControls(c *ui.Context) {
	var options []string
	sources := map[string]string{}
	for i, shot := range a.project.Script {
		id := studio.Str(shot["id"])
		if id == a.shotID || !a.shotAllImagesApproved(id) {
			continue
		}
		if a.isBroll() && len(a.project.ShotStoryboard(shot)) < len(a.ensureShotStoryboard()) {
			continue
		}
		label := fmt.Sprintf("%02d %s", i+1, truncateRunes(studio.Str(shot["title"]), 20))
		options = append(options, label)
		sources[label] = id
	}
	if len(options) == 0 {
		return
	}
	chosen := options[0]
	for _, label := range options {
		if sources[label] == a.reuseID {
			chosen = label
		}
	}
	ui.Column(c).Gap(6).FillWidth().Children(func() {
		ui.Text(c, "从其他视频复用已确认的画面").FontSize(px(c, 13)).TextColor(textMuted(c))
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
			if ui.Select(c, &chosen, options).Label("画面来源").Grow(1).Disabled(a.busy()).Changed() {
				a.reuseID = sources[chosen]
			}
			softButton(c, iconImage, "复用画面", a.busy(), func() {
				if !a.save() {
					return
				}
				if err := a.store.ReuseScene(a.projectID, a.shotID, sources[chosen]); err != nil {
					a.message = err.Error()
					return
				}
				a.selectScenePreview(0)
				a.refresh()
				a.message = "已复用「" + chosen + "」的画面"
			})
		})
	})
}

func (a *app) stepTalkingHeadSceneCard(c *ui.Context) {
	card(c).Children(func() {
		sectionHeader(c, iconImage, "出镜场景", "可上传本地图片，也可根据描述生成。")
		if a.naturalMode() {
			ui.Text(c, "可直接用主播原照。商品图会单独作为参考，不必先合成人物手持图。").TextColor(textMuted(c)).FontSize(px(c, typeNote)).LineHeight(1.5)
		}
		a.field(c, a.shot, "scene", "画面描述", true)
		a.field(c, a.shot, "motion", "人物动作要求", false)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			softButton(c, iconUpload, "上传本地场景图", a.busy(), func() { a.chooseAsset("scene") })
			if path := a.project.Local(a.config["avatar"]); studio.Exists(path) {
				quietButton(c, iconUser, "直接用主播原照", a.busy(), func() { a.usePortrait(path) })
			}
			if studio.Str(a.shot["image_override"]) != "" {
				quietButton(c, iconSparkles, "改用 AI 生成场景", a.busy(), func() {
					delete(a.shot, "image_override")
					a.dirty = true
					a.save()
				})
			}
		})
		a.reuseSceneControls(c)
		a.stageActionStrip(c, "image", "AI 生成场景图")
	})
}

func (a *app) stepBrollSceneEditor(c *ui.Context) {
	colors := palette(c)
	sb := a.ensureShotStoryboard()
	modelReady := studio.Exists(a.project.Local(a.config["avatar"]))
	card(c).Children(func() {
		sectionHeader(c, iconFrames, "分镜图", "为 3–4 个镜头准备不同画面，按顺序预览并确认。")
		cuts, err := a.cloudTiming()
		if err != nil {
			ui.Text(c, err.Error()).FontSize(px(c, typeNote)).TextColor(colors.warning).LineHeight(1.5)
		} else if len(cuts) > 1 {
			note := fmt.Sprintf("预计成片 %d 秒，按时间码比例分配，每镜至少 %d 秒。", cuts[len(cuts)-1], providers.MinShotSeconds)
			ui.Text(c, note).FontSize(px(c, typeNote)).TextColor(textMuted(c))
		}
		missing := 0
		blocker, _ := a.generationBlocker("image")
		for i := range sb {
			status := a.statuses[a.shotID][studio.ImageStageKey(i)]
			if stageLocked(status) {
				blocker = fmt.Sprintf("请先恢复镜 %d 的任务。", i+1)
				break
			}
			if status != "ready" {
				missing++
			}
		}
		if missing > 0 || len(sb) < studio.MaxStoryboardShots {
			ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).Wrap().Children(func() {
				if missing > 0 {
					quietButton(c, iconSparkles, "生成缺少的分镜图", a.busy() || blocker != "", func() { a.generate("storyboard_images", false, false) }).Description(blocker).Tooltip(blocker)
				}
				if len(sb) < studio.MaxStoryboardShots {
					softButton(c, iconPlus, "添加第 4 镜", a.busy(), a.addStoryboardSlot)
				}
			})
		}
		a.reuseSceneControls(c)
		if a.storyboardSlot < 0 || a.storyboardSlot >= len(sb) {
			a.storyboardSlot = 0
		}
		ui.Row(c).Role(ui.RoleNavigation).Label("选择分镜").Gap(8).FillWidth().Wrap().Children(func() {
			for i, slot := range sb {
				stage := studio.ImageStageKey(i)
				timing := studio.Str(slot["time"])
				if i+1 < len(cuts) {
					timing = fmt.Sprintf("%d-%ds", cuts[i], cuts[i+1])
				}
				label := fmt.Sprintf("镜 %d（%s）", i+1, timing)
				status := a.statuses[a.shotID][stage]
				approved := status == "ready" && studio.Bool(studio.Obj(a.project.Record(a.shotID, stage)["review"])["accepted"])
				b := ui.ButtonBase(c.Key("slot-tab-"+stage)).Label(label).MinHeight(32).Padding(8, 10).Gap(5).Radius(radiusControl).OnClick(func() { a.openPreview(stage) })
				bg, fg := colors.subCard, textMuted(c)
				if a.storyboardSlot == i {
					b.Current(ui.CurrentItem)
					bg, fg = colors.accentSoft, colors.accent
				}
				info := statusName(status)
				if approved {
					info = "已确认"
				}
				b.Description(info)
				controlFace(c, b, bg, colors.hover)
				b.Children(func() {
					if approved {
						ui.Icon(c, iconCheck).FontSize(px(c, 14)).TextColor(colors.success)
					} else if stageLocked(status) {
						ui.Icon(c, iconAlert).FontSize(px(c, 14)).TextColor(colors.warning)
					}
					ui.Text(c, label).FontSize(px(c, 13)).FontWeight(500).TextColor(fg).MaxLines(2)
				})
			}
		})
		i := a.storyboardSlot
		slot := sb[i]
		stageKey := studio.ImageStageKey(i)
		ui.Column(c.Key("broll-slot-" + stageKey)).FillWidth().Gap(12).Children(func() {
			row := ui.Row(c).FillWidth().Gap(10).AlignItems(ui.End)
			if compactSteps(c) {
				row.Column().AlignItems(ui.Stretch)
			}
			row.Children(func() {
				a.field(c, slot, "time", "节奏时间码", false)
				a.field(c, slot, "shot_type", "景别 / 运镜", false)
				if i > 0 {
					a.selectField(c, slot, "transition", "转场方式", providers.StoryboardTransitions)
				}
			})

			if modelReady || studio.Bool(slot["use_model"]) {
				useModel := studio.Bool(slot["use_model"])
				ui.Row(c).Padding(8, 10).Gap(10).Radius(8).Background(colors.card).Border(1, hairline(c)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "用于试戴或手部展示，模特不说话").FontSize(px(c, 13)).Grow(1)
					if ui.Switch(c.Key("use-model-"+stageKey), &useModel).Label("启用模特展示").Disabled(a.busy()).Changed() {
						slot["use_model"] = useModel
						a.dirty = true
					}
				})
			}

			a.field(c, slot, "scene", "画面描述", true)
			a.field(c, slot, "visual", "画面动作与运镜", false)
			a.field(c, slot, "sfx", "环境声与音效", false)

			ui.Row(c).Gap(8).Wrap().Children(func() {
				softButton(c.Key("up-"+stageKey), iconUpload, "上传图片", a.busy(), func() { a.chooseSceneSlot(i) })
				quietButton(c.Key("prod-"+stageKey), iconBag, "用商品原图", a.busy() || !studio.Exists(a.project.Local(a.config["product_image"])), func() { a.useProductAsScene(i) })
				if studio.Str(slot["image_override"]) != "" {
					quietButton(c.Key("ai-"+stageKey), iconSparkles, "改用 AI 生成", a.busy(), func() {
						delete(slot, "image_override")
						a.dirty = true
						a.save()
					})
				}
				if len(sb) > studio.MinStoryboardShots {
					ui.Spacer(c)
					dangerButton(c, "删除此镜", a.busy(), func() { a.removeStoryboardSlot(i) }).Description(fmt.Sprintf("镜 %d", i+1))
				}
			})

			a.stageActionStrip(c, stageKey, fmt.Sprintf("AI 生成镜 %d 图", i+1))
		})
	})
}

func (a *app) voiceCard(c *ui.Context) {
	card(c).Children(func() {
		sectionHeader(c, iconSound, "声音生成方式", "")
		reference := studio.UsesReference(a.shot)
		ui.RadioGroup(c.Key("voice-mode-"+a.shotID), func() {
			ui.Radio(c, &reference, false, "原生生成").Disabled(a.busy() || a.project.Unresolved())
			ui.Radio(c, &reference, true, "参考音频").Disabled(a.busy() || a.project.Unresolved())
		}).Row().Wrap().Gap(spaceLG).Label("声音生成方式")
		if reference != studio.UsesReference(a.shot) {
			a.shot["use_reference"] = reference
			a.dirty = true
			a.resetShoot()
			a.previewForStep()
		}
		locked := stageLocked(studio.Str(a.project.StageRecord("project", "enroll")["status"]))
		if !reference && !locked && !stageLocked(a.statuses[a.shotID]["audio"]) {
			hint := "视频模型按台词生成主播的人声、表情和动作。"
			if a.isBroll() {
				hint = "视频模型按台词生成画外旁白和环境声。"
			}
			ui.Text(c, hint).TextColor(textMuted(c)).FontSize(px(c, typeNote))
			return
		}
		ui.Text(c, "视频模型参考音色和节奏重新生成声音。请试听并确认本条参考音频。").TextColor(textMuted(c)).LineHeight(1.5)
		iconButton(c, iconUpload, "上传参考音频", false, a.busy() || a.project.Unresolved(), a.importRecording).AlignSelf(ui.Start)
		if label, target := a.missingService("audio"); label != "" && !locked {
			quietButton(c, iconSettings, label, false, func() { a.configureService(target) }).AlignSelf(ui.Start)
		} else {
			vp, cfg := setupStage(a.config, "voice")
			model := studio.Str(cfg["model"])
			id := a.project.SelectedVoice(a.shot)
			ui.Field(c, "已有音色 ID", func() {
				if inputFace(c, ui.TextInput(c.Key("voice-id-"+vp+"-"+model), &id).Placeholder("留空使用项目克隆音色").FillWidth()).Disabled(a.busy() || a.project.Unresolved()).Changed() {
					a.shot["voice_provider"], a.shot["voice_model"], a.shot["voice_id"] = vp, model, id
					a.dirty = true
				}
			}).FillWidth()
			if locked || a.revealStage == "enroll" {
				a.showClone = true
			}
			ui.Collapsible(c, "克隆音色", &a.showClone, func() { a.voiceReferenceBox(c) })
		}
		if r := a.project.Record(a.shotID, "audio"); r["seconds"] != nil {
			seconds := studio.Num(r["seconds"])
			label, kind := fmt.Sprintf("参考音频 %.1f 秒", seconds), "success"
			if seconds < 2 || seconds > a.project.MaxAudioSeconds() {
				label, kind = fmt.Sprintf("参考音频须为 2–%.0f 秒", a.project.MaxAudioSeconds()), "warning"
			}
			statusPill(c, label, kind).AlignSelf(ui.Start)
		}
		a.stageActionStrip(c, "audio", "生成参考音频")
	})
}

func (a *app) videoCard(c *ui.Context) {
	card(c).Children(func() {
		title := "演绎视频"
		if a.isBroll() {
			title = "旁白带货视频"
		}
		sectionHeader(c, iconVideo, title, "")
		if a.isBroll() && !a.project.SingleProduct(a.shot) {
			approved, total := a.shotApprovedImageCount(a.shotID)
			ui.Text(c, fmt.Sprintf("分镜图已通过 %d / %d 张", approved, total)).FontSize(px(c, typeNote)).TextColor(textMuted(c))
		}
		if a.isBroll() && a.audioStepReady() {
			timing := a.project.VideoTiming(a.shot)
			if timing.Provider != "" {
				seconds := providers.VideoDuration(timing)
				ui.Text(c, fmt.Sprintf("预计生成 %d 秒视频，包含画外旁白和环境声。", seconds)).FontSize(px(c, typeNote)).TextColor(textMuted(c))
			}
		}
		a.stageActionStrip(c, "video", "生成视频")
	})
}

func (a *app) stepExport(c *ui.Context) {
	card(c).Children(func() {
		sectionHeader(c, iconDownload, "导出成品 MP4", studio.Str(a.shot["title"]))
		hint := "核对主播形象、口型、台词和商品细节。"
		if a.isBroll() {
			hint = "核对商品包装、镜头衔接、旁白和尾句。"
		}
		ui.Text(c, hint+"确认后直接保存视频模型生成的画面和声音。").TextColor(textMuted(c)).LineHeight(1.5)
		if a.step3Done() {
			statusPill(c, "已导出", "success").AlignSelf(ui.Start)
		}
	})
}

func (a *app) ffmpegControls(c *ui.Context) {
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if a.ffCancel != nil {
			busyMark(c, 15, "正在下载")
			quietButton(c, iconClose, "取消下载", false, func() { a.ffCancel() })
			return
		}
		if !a.ffStatus.Available {
			iconButton(c, iconDownload, "下载 FFmpeg", false, a.busy(), a.downloadFFmpeg)
		}
		softButton(c, iconFolder, "选择本机文件", a.busy(), a.pickFFmpeg)
		quietButton(c, iconRefresh, "重新检测", a.busy(), func() {
			a.task(func() error { st := a.ff.Detect(); a.update(func() { a.setFFStatus(st) }); return nil }, nil)
		})
	})
}

func (a *app) cloudTiming() ([]int, error) {
	if !a.isBroll() || a.project.SingleProduct(a.shot) || !a.audioStepReady() {
		return nil, nil
	}
	timing := a.project.VideoTiming(a.shot)
	if timing.Provider == "" {
		return nil, nil
	}
	return providers.StoryboardTiming(timing, a.ensureShotStoryboard())
}

func (a *app) unsupportedProductImage() bool {
	v, cfg := setupStage(a.config, "image")
	return (a.isBroll() || studio.Str(a.config["product_image"]) != "") && !providers.Describe(v, "image", studio.Str(cfg["model"])).ProductReference
}

// Use the current form and the most recent verified media states for immediate
// feedback. Engine.Check still validates the saved inputs before any submit.
func (a *app) generationBlocker(stage string) (string, string) {
	if label, target := a.missingService(stage); label != "" {
		return label, target
	}
	switch studio.BaseProviderStage(stage) {
	case "image":
		if a.isBroll() && !studio.Exists(a.project.Local(a.config["product_image"])) {
			return "请在第 1 步上传商品图，或直接上传分镜图。", ""
		}
		if !a.isBroll() && !studio.Exists(a.project.Local(a.config["avatar"])) {
			return "请在第 1 步上传主播照片，或直接上传场景图。", ""
		}
		if a.unsupportedProductImage() {
			return "当前生图模型不能使用商品参考图。请上传实拍图，或切换到支持商品参考的模型。", ""
		}
	case "audio":
		if !a.scriptReady() {
			return "请在第 2 步填写台词或选用候选文案。", ""
		}
		if a.currentVoiceID() == "" {
			return "填写已有音色 ID、克隆音色或上传参考音频。", ""
		}
	case "video":
		if !a.imageStepReady() {
			return "请在第 3 步预览并确认全部画面。", ""
		}
		if !a.audioStepReady() {
			return "请先在第 2 步准备台词与声音。", ""
		}
		if _, err := a.cloudTiming(); err != nil {
			return err.Error(), ""
		}
	}
	return "", ""
}

func stageLocked(status string) bool {
	return status == "pending" || status == "submitting" || status == "uncertain" || status == "download_failed"
}

func (a *app) stageActionStrip(c *ui.Context, stage, genLabel string) {
	colors := palette(c)
	r := a.project.Record(a.shotID, stage)
	status := a.statuses[a.shotID][stage]
	accepted := studio.Bool(studio.Obj(r["review"])["accepted"])
	pillText := statusName(status)
	if status == "ready" && accepted {
		pillText = "已确认"
	}
	strip := ui.Column(c.Key("strip-" + stage)).FillWidth().Gap(10)
	a.revealJobStage(strip, stage)
	strip.Children(func() {
		if status != "empty" && status != "" && (a.previewStage != stage || status != "ready") {
			statusPill(c, pillText, statusKind(status, accepted)).AlignSelf(ui.Start)
		}
		if msg := studio.Str(r["message"]); msg != "" && status != "ready" {
			ui.Text(c, msg).FontSize(px(c, 12)).TextColor(textMuted(c))
		}
		if id := studio.Str(r["task_id"]); id != "" && (status == "pending" || status == "uncertain" || status == "download_failed") {
			ui.Text(c, "云端任务号："+id).FontSize(px(c, 13)).TextColor(textMuted(c))
		}
		locked := stageLocked(status)
		var blocker, target string
		if !locked {
			blocker, target = a.generationBlocker(stage)
		}
		if blocker != "" && status != "ready" {
			switch {
			case target != "":
				if stage != "audio" && !(stage == "video" && target == "video-model") {
					quietButton(c, iconSettings, blocker, false, func() { a.configureService(target) }).AlignSelf(ui.Start)
				}
			case studio.IsImageStage(stage) && a.unsupportedProductImage() && studio.Exists(a.project.Local(a.config["product_image"])):
				ui.Text(c, blocker).FontSize(px(c, typeNote)).TextColor(colors.warning)
				quietButton(c, iconSettings, "选择生图模型", a.busy(), func() {
					a.switchTab("账号设置")
					a.revealStage = "image-model"
				}).AlignSelf(ui.Start)
			case studio.IsImageStage(stage):
				asset, kind := "上传主播正面照", "avatar"
				if a.isBroll() {
					asset, kind = "上传商品图", "product_image"
				}
				quietButton(c, iconSparkles, asset+"以生成画面", a.busy(), func() { a.chooseAsset(kind) }).Description(blocker).AlignSelf(ui.Start)
			default:
				ui.Text(c, blocker).FontSize(px(c, 13)).TextColor(textMuted(c))
			}
		}
		canPreview := studio.Str(r["path"]) != "" && !a.isPreviewingRecord(stage, r)
		if blocker != "" && !canPreview {
			return
		}
		ui.Row(c).Gap(8).Wrap().Children(func() {
			name := genLabel
			force := false
			if status == "ready" || status == "stale" || status == "invalid" {
				name = "重新生成"
				force = true
			}
			if !locked && blocker == "" {
				primary := status != "ready" && (stage == "audio" || a.audioStepReady())
				iconButton(c, iconSparkles, name, primary, a.busy(), func() {
					if stage == "video" && a.naturalMode() {
						a.startPerformance()
						return
					}
					a.generate(stage, force, false)
				})
			}
			if canPreview {
				playBtn := "预览画面"
				if stage == "audio" {
					playBtn = "试听参考音频"
				} else if stage == "video" {
					playBtn = "预览视频"
				}
				quietButton(c, iconPlay, playBtn, false, func() {
					a.openPreview(stage)
					if a.sound != nil {
						a.sound.Play()
					}
					if a.player != nil {
						a.player.Play()
					}
				})
			}
			if status == "pending" || status == "download_failed" {
				iconButton(c, iconRefresh, "恢复查询／下载", true, a.busy(), func() {
					a.generate(stage, false, true)
				})
			}
		})
		if status == "uncertain" || (status == "submitting" && !a.store.Busy()) {
			ui.Text(c, "由于网络超时或中断，请先到服务商后台确认是否已经建单，不要直接重提：").FontSize(px(c, 13)).TextColor(colors.warning)
			inputFace(c, ui.TextInput(c, a.taskIDPtr(stage)).Label("原任务 ID").Placeholder("如果后台已建单，复制任务 ID 贴到这里").FillWidth().Disabled(a.busy()))
			ui.Row(c).Gap(8).Wrap().Children(func() {
				softButton(c, iconHistory, "关联原任务", a.busy() || strings.TrimSpace(*a.taskIDPtr(stage)) == "", func() {
					if e := a.store.Resolve(a.projectID, a.shotID, stage, strings.TrimSpace(*a.taskIDPtr(stage)), false); e != nil {
						a.message = e.Error()
						return
					}
					delete(a.taskIDs, stage)
					a.message = "已关联原任务，请点击「恢复查询／下载」继续"
					a.refresh()
				})
				quietButton(c, iconKey, "确认未建单，解锁重试", a.busy(), func() { a.unlock(stage) })
			})
		}
	})
}

func (a *app) pickFFmpeg() {
	a.task(func() error {
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择 FFmpeg 可执行文件"})
		if e != nil {
			return e
		}
		if len(paths) == 0 {
			return errDialogCanceled
		}
		st, e := a.ff.Select(paths[0])
		if e != nil {
			return e
		}
		if e = studio.Write(filepath.Join(a.store.Dir, "ffmpeg.json"), studio.M{"Path": a.ff.Configured}); e != nil {
			return e
		}
		a.update(func() { a.setFFStatus(st) })
		return nil
	}, nil)
}
