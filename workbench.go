package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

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

func countSpeechChars(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			continue
		}
		n++
	}
	return n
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
				ui.Scroll(c.Key(key)).Grow(1).MinHeight(0).FillWidth().Padding(20, 24).Gap(16).Children(func() {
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
						a.stepScriptAndScene(c)
					case 2:
						a.stepVoiceAndVideo(c)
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
	steps := []string{"准备素材", "写文案与选场景", "配音与做视频", "导出成品"}
	short := []string{"素材", "文案与画面", "配音与视频", "导出"}
	if a.isBroll() {
		steps[1] = "写旁白与配分镜"
		short[1] = "旁白与分镜"
	}
	done := [4]bool{a.step0Done(), a.step1Done(), a.step2Done(), a.step3Done()}
	ui.Row(c).Role(ui.RoleNavigation).Label("制作步骤").Padding(10, 24).Gap(6).FillWidth().AlignItems(ui.Center).Background(colors.rail).BorderWidth(0, 0, 1, 0).BorderColor(hairline(c)).Children(func() {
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
		bg, fg := colors.rail, textMuted(c)
		b := ui.ButtonBase(c.Key(fmt.Sprintf("step-%d", i))).Label(title).Basis(0).Grow(1).MinWidth(0).Padding(10, 2).Gap(8).Radius(10).OnClick(func() { a.goToStep(i) })
		if active {
			b.Current(ui.CurrentStep)
			bg, fg = colors.accentSoft, colors.accent
		}
		if done[i] {
			b.Description("已完成")
		}
		if c.Preferences().TextScale > 1.55 {
			label = []string{"素材", "画面", "配音", "导出"}[i]
		}
		controlFace(c, b, bg, colors.hover)
		b.Children(func() {
			size := px(c, 22)
			mark := ui.Box(c).Size(size, size).Radius(size / 2).Center().Shrink(0)
			switch {
			case done[i]:
				mark.Background(colors.successSoft).Children(func() { ui.Icon(c, iconCheck).FontSize(px(c, 15)).TextColor(colors.success) })
			case active:
				mark.Background(colors.primary).Children(func() { ui.Text(c, fmt.Sprint(i+1)).FontSize(px(c, 13)).FontWeight(600).TextColor(colors.onAccent) })
			default:
				mark.Background(colors.subCard).Children(func() { ui.Text(c, fmt.Sprint(i+1)).FontSize(px(c, 13)).FontWeight(500).TextColor(fg) })
			}
			ui.Text(c, label).FontSize(px(c, 14)).FontWeight(500).TextColor(fg).SingleLine()
		})
	}
}

func (a *app) step0Done() bool {
	if a.project == nil {
		return false
	}
	voiceOK := a.currentVoiceID() != ""
	if a.isBroll() {
		return (studio.Exists(a.project.Local(a.config["product_image"])) || a.imageStepReady()) && voiceOK
	}
	return (studio.Exists(a.project.Local(a.config["avatar"])) || a.imageStepReady()) && voiceOK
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
	if a.project == nil || a.shotID == "" {
		return false
	}
	return a.statuses[a.shotID]["audio"] == "ready" && studio.Bool(studio.Obj(a.project.Record(a.shotID, "audio")["review"])["accepted"])
}

func (a *app) step1Done() bool {
	return a.scriptReady() && a.imageStepReady()
}
func (a *app) step2Done() bool {
	return a.audioStepReady() && a.videoApproved(a.shotID)
}
func (a *app) videoApproved(id string) bool {
	return a.statuses[id]["video"] == "ready" && studio.Bool(studio.Obj(a.project.Record(id, "video")["review"])["accepted"])
}
func (a *app) step3Done() bool {
	return a.statuses[a.shotID]["export"] == "ready" || a.statuses[a.shotID]["raw_export"] == "ready"
}

func (a *app) stepGaps() []string {
	if a.project == nil {
		return nil
	}
	var gaps []string

	switch a.step {
	case 0:
		if !a.imageStepReady() {
			if a.isBroll() && !studio.Exists(a.project.Local(a.config["product_image"])) {
				gaps = append(gaps, "上传商品图或在下一步自备分镜图")
			} else if !a.isBroll() && !studio.Exists(a.project.Local(a.config["avatar"])) {
				gaps = append(gaps, "上传主播正面照或在下一步自备场景图")
			}
		}
		if a.currentVoiceID() == "" {
			if studio.Exists(a.project.Local(a.config["voice_reference"])) {
				gaps = append(gaps, "用录音克隆音色")
			} else {
				gaps = append(gaps, "准备参考录音或已有音色")
			}
		}
	case 1:
		if a.shot == nil {
			gaps = append(gaps, "在左侧新增一条视频")
		} else if !a.scriptReady() {
			gaps = append(gaps, "填写台词")
		}
		if a.shotID != "" && !a.imageStepReady() {
			if a.isBroll() {
				approved, total := a.shotApprovedImageCount(a.shotID)
				gaps = append(gaps, fmt.Sprintf("确认分镜图（%d/%d）", approved, total))
			} else {
				gaps = append(gaps, "准备并确认场景图")
			}
		}
	case 2:
		if a.shot == nil {
			break
		}
		switch {
		case !a.scriptReady():
			gaps = append(gaps, "填写台词")
		case !a.imageStepReady():
			gaps = append(gaps, "确认画面")
		case a.statuses[a.shotID]["audio"] != "ready":
			if a.currentVoiceID() == "" {
				gaps = append(gaps, "选择配音音色")
			} else {
				gaps = append(gaps, "生成配音")
			}
		case !a.audioStepReady():
			gaps = append(gaps, "试听并确认配音")
		case !a.videoApproved(a.shotID):
			gaps = append(gaps, "生成并确认视频")
		}
	case 3:
		if a.shot != nil && !a.videoApproved(a.shotID) {
			gaps = append(gaps, "在第 3 步生成并确认视频")
		} else if a.shot != nil && !a.audioStepReady() {
			gaps = append(gaps, "合成 MP4 前请在第 3 步确认配音")
		}
	}
	return gaps
}

func (a *app) currentVoiceID() string {
	if a.project == nil {
		return ""
	}
	vp := studio.Str(a.config["voice_provider"])
	vid := studio.Str(studio.Obj(studio.Obj(a.config["voices"])[vp])["voice_id"])
	if vid != "" {
		return vid
	}
	if vp != studio.Str(a.project.Config["voice_provider"]) {
		return ""
	}
	return a.enrolledVoice
}

func (a *app) voiceReferenceBox(c *ui.Context) {
	colors := palette(c)
	vp := studio.Str(a.config["voice_provider"])
	path := a.project.Local(a.config["voice_reference"])
	hasFile := studio.Exists(path)
	voice := a.currentVoiceID()
	box := ui.Column(c).Gap(10).FillWidth()
	a.revealJobStage(box, "enroll")
	box.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Icon(c, iconSound).FontSize(px(c, 18)).TextColor(colors.accent)
			ui.Text(c, "参考录音").FontWeight(500)
			if voice != "" {
				statusPill(c, providers.VendorLabel(vp)+"音色", "success")
			} else if hasFile {
				statusPill(c, "待克隆", "warning")
			}
		})
		if voice != "" {
			ui.Text(c, "音色 ID · "+voice).FontSize(px(c, 13)).TextColor(textMuted(c)).MaxLines(2).Tooltip(voice)
		} else if !hasFile {
			ui.Text(c, "上传 10–20 秒清晰人声，或使用已有音色 ID。").FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.45)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			upload := "上传录音"
			if hasFile {
				upload = "更换录音"
			}
			softButton(c, iconUpload, upload, a.busy(), func() { a.chooseAsset("voice_reference") })
			if hasFile {
				ui.Button(c, "试听原声").Tooltip(filepath.Base(path)).OnClick(func() {
					a.openAudioFile(path)
					if a.sound != nil {
						a.sound.Play()
					}
				})
			}
			if voice == "" && (!hasFile || vp == "aliyun") {
				ui.Button(c, "使用已有音色").OnClick(func() { a.switchTab("账号设置"); a.revealStage = "enroll" })
			}
			enroll := studio.Str(a.project.StageRecord("project", "enroll")["status"])
			if stageLocked(enroll) || hasFile && (voice == "" || vp == "minimax" && voice != a.enrolledVoice) {
				a.enrollmentAction(c)
			}
		})
	})
}

func (a *app) enrollmentAction(c *ui.Context) {
	rec := a.project.StageRecord("project", "enroll")
	switch rec["status"] {
	case "pending", "download_failed":
		iconButton(c, iconRefresh, "恢复音色查询", true, a.busy(), func() { a.generate("enroll", false, true) })
	case "uncertain", "submitting":
		ui.Button(c, "核实原音色").Disabled(a.busy()).OnClick(func() { a.switchTab("账号设置"); a.revealStage = "enroll" })
	default:
		vp := studio.Str(a.config["voice_provider"])
		voiceCfg := studio.Obj(studio.Obj(a.config["voices"])[vp])
		if vp == "minimax" && studio.Str(voiceCfg["voice_id"]) == "" || vp == "volcengine" && studio.Str(voiceCfg["speaker_id"]) == "" {
			ui.Button(c, "设置克隆音色 ID").OnClick(func() { a.switchTab("账号设置"); a.revealStage = "enroll" })
			return
		}
		iconButton(c, iconMic, "克隆音色", true, a.busy(), func() { a.generate("enroll", false, false) })
	}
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
	b := ui.ButtonBase(c.Key("asset-" + kind)).FillWidth().Label(pick).Description(guidance).Gap(14).Padding(14).Radius(10).Disabled(a.busy()).OnClick(func() { a.chooseAsset(kind) })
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
			ui.Box(c).Size(50, 50).Radius(13).Background(colors.accentSoft).Center().Children(func() { ui.Icon(c, icon).FontSize(24).TextColor(colors.accent) })
		}
		ui.Column(c).Basis(0).MinWidth(0).Grow(1).Gap(5).Children(func() {
			ui.Text(c, pick).FontWeight(500).FontSize(px(c, 15)).TextColor(colors.text)
			ui.Text(c, guidance).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.45).MaxLines(3)
		})
		ui.Icon(c, iconUpload).FontSize(px(c, 19)).TextColor(textMuted(c))
	})
}

func (a *app) productAssetsCard(c *ui.Context) {
	card(c).Children(func() {
		hint := "可选，用于 AI 写稿和生成商品场景。"
		if a.isBroll() {
			hint = "AI 生成分镜时需要商品图。也可在第 2 步逐镜上传。"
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
	broll := a.isBroll()
	if broll {
		a.productAssetsCard(c)
	}
	card(c).Children(func() {
		if broll {
			sectionHeader(c, iconMic, "旁白音色", "")
		} else {
			sectionHeader(c, iconUser, "主播形象与声音", "")
			a.pictureInput(c, "avatar", "主播正面照", "AI 生成场景时使用。已有场景图可直接到第 2 步上传。")
		}
		a.voiceReferenceBox(c)
	})
	if broll {
		card(c).Children(func() {
			sectionHeader(c, iconUser, "模特参考照（可选）", "仅在需要佩戴或手部展示的分镜中启用。模特不说话。")
			a.pictureInput(c, "avatar", "模特参考照", "例如耳环试戴、手持展示。")
			if studio.Exists(a.project.Local(a.config["avatar"])) {
				ui.Button(c, "移除模特照").Disabled(a.busy()).OnClick(a.clearOptionalModel)
			}
		})
	} else {
		a.productAssetsCard(c)
	}
}

func (a *app) stepNavigation(c *ui.Context) {
	colors := palette(c)
	gaps := a.stepGaps()
	ui.Column(c).FillWidth().Padding(12, 22).Gap(10).Background(colors.rail).BorderWidth(1, 0, 0, 0).BorderColor(hairline(c)).Children(func() {
		if len(gaps) > 0 && a.lockedStepStage() == "" {
			msg := "还需要：" + strings.Join(gaps, " · ")
			ui.Text(c, msg).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.4).MaxLines(2).Tooltip(msg)
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if a.step > 0 {
				iconButton(c, iconBack, "上一步", false, false, func() { a.goToStep(a.step - 1) })
			}
			ui.Spacer(c)
			if target := a.lockedStepStage(); target != "" {
				iconButton(c, iconRefresh, "处理未完成任务", false, a.busy(), func() {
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
				next := "写文案与选场景"
				if a.isBroll() {
					next = "写旁白与配分镜"
				}
				if c.Preferences().TextScale > 1.4 {
					next = "写台词"
				}
				iconButton(c, iconArrow, "下一步："+next, true, false, func() { a.goToStep(1) })
			case 1:
				if !a.scriptReady() {
					iconButton(c, iconEdit, "填写台词", true, a.busy(), func() { a.revealStage = "script" })
					return
				}
				if !a.imageStepReady() {
					a.reviewShortcut(c, "image")
					return
				}
				iconButton(c, iconArrow, "下一步：配音", true, false, func() { a.goToStep(2) })
			case 2:
				if !a.scriptReady() {
					iconButton(c, iconEdit, "填写台词", true, false, func() { a.goToStep(1); a.revealStage = "script" }).Description("配音需要先填写台词，前往第 2 步编辑。")
					return
				}
				if !a.imageStepReady() {
					iconButton(c, iconImage, "完善画面", true, false, func() {
						a.goToStep(1)
						if a.step == 1 {
							a.openPreview(a.nextImageStage())
						}
					})
					return
				}
				if a.currentVoiceID() == "" && a.statuses[a.shotID]["audio"] != "ready" {
					iconButton(c, iconMic, "准备音色", true, false, func() { a.goToStep(0); a.revealStage = "enroll" })
					return
				}
				if !a.audioStepReady() {
					a.reviewShortcut(c, "audio")
					return
				}
				if !a.videoApproved(a.shotID) {
					a.reviewShortcut(c, "video")
					return
				}
				iconButton(c, iconArrow, "下一步：导出", true, false, func() { a.goToStep(3) })
			case 3:
				if !a.videoApproved(a.shotID) {
					iconButton(c, iconVideo, "制作并确认视频", true, false, func() { a.goToStep(2) })
					return
				}
				if !a.audioStepReady() {
					iconButton(c, iconSound, "试听并确认配音", true, false, func() { a.goToStep(2); a.openPreview("audio") })
					return
				}
				if a.step3Done() {
					iconButton(c, iconFolder, "查看导出文件", false, false, func() {
						stage := "export"
						if a.statuses[a.shotID][stage] != "ready" || a.previewStage == "raw_export" && a.statuses[a.shotID]["raw_export"] == "ready" {
							stage = "raw_export"
						}
						mygo.Shell.ShowItemInFolder(studio.Str(a.project.Record(a.shotID, stage)["path"]))
					})
				}
			}
		})
	})
}

func (a *app) lockedStepStage() string {
	switch a.step {
	case 0:
		if stageLocked(studio.Str(a.project.StageRecord("project", "enroll")["status"])) {
			return "enroll"
		}
	case 1:
		if stageLocked(studio.Str(a.project.StageRecord("project", "text")["status"])) {
			return "text"
		}
		for _, stage := range studio.AllShotImageStages {
			if stageLocked(a.statuses[a.shotID][stage]) {
				return stage
			}
		}
	case 2:
		for _, stage := range []string{"audio", "video"} {
			if stageLocked(a.statuses[a.shotID][stage]) {
				return stage
			}
		}
	}
	return ""
}

func (a *app) nextImageStage() string {
	if a.isBroll() {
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
	if stage == "image" && a.isBroll() {
		stage = a.nextImageStage()
		i, _ := studio.ImageStageIndex(stage)
		label = fmt.Sprintf("准备第 %d 镜", i+1)
	} else if stage == "audio" {
		label = "前往配音"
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

func (a *app) stepScriptAndScene(c *ui.Context) {
	if a.revealStage == "text" {
		a.showDrafts = true
	}
	a.scriptEditor(c)
	if a.showDrafts {
		a.draftTools(c)
	}
	if a.isBroll() {
		a.stepBrollSceneEditor(c)
	} else {
		a.stepTalkingHeadSceneCard(c)
	}
}

func (a *app) draftTools(c *ui.Context) {
	colors := palette(c)
	drafts := card(c)
	a.revealJobStage(drafts, "text")
	drafts.Children(func() {
		textRec := a.project.StageRecord("project", "text")
		textStatus := studio.Str(textRec["status"])
		locked := stageLocked(textStatus)
		vendor := studio.Str(a.config["text_provider"])
		key := providers.KeyName(vendor)
		configured := a.store.HasKey(key)
		sectionHeader(c, iconSparkles, "AI 候选文案", "根据商品图片和卖点生成草稿，选择后再应用。")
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
			hint := providers.VendorLabel(vendor)
			if !configured {
				hint += " · 请先设置 API Key"
			}
			if locked {
				hint = "请先核实上次提交的结果"
			}
			iconButton(c, iconSparkles, "生成候选文案", false, a.busy() || locked || !configured, func() { a.generate("text", false, false) }).Description(hint).Tooltip(hint)
			if !configured && !locked {
				ui.Button(c, "设置"+providers.VendorLabel(vendor)+"密钥").OnClick(func() { a.switchTab("账号设置"); a.revealStage = key })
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
							ui.Button(c, "核实文案任务后解锁").Disabled(a.busy()).OnClick(func() { a.unlockProject("text") })
						} else if configured {
							ui.Text(c, "可直接点击上方「生成候选文案」重试").FontSize(px(c, 13)).TextColor(textMuted(c))
						}
					})
				})
			}
		}
		if len(a.candidates) > 0 {
			ui.Column(c.Key("candidate-pool")).FillWidth().Gap(12).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().FillWidth().Children(func() {
					ui.Text(c, fmt.Sprintf("%d 条候选文案", len(a.candidates))).FontSize(px(c, 13)).Bold().TextColor(colors.accent).Grow(1)
					ui.Button(c, "清空候选").Padding(4, 10).Disabled(a.busy()).OnClick(a.clearCandidates)
				})
				for i, cand := range a.candidates {
					cid := studio.Str(cand["id"])
					cText := studio.Str(cand["t"])
					cChars := countSpeechChars(cText)
					cSec := studio.Num(cand["estimated_seconds"])
					if cSec <= 0 {
						cSec = float64(cChars) / 5.0
					}
					cHookType := studio.Str(cand["hook_type"])
					cTitle := studio.Str(cand["title"])
					if cTitle == "" {
						cTitle = fmt.Sprintf("候选 %d", i+1)
					}
					softCard(c.Key("cand-" + cid)).Padding(16).Gap(12).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().FillWidth().Children(func() {
							ui.Text(c, cTitle).FontSize(px(c, 15)).FontWeight(600).Grow(1)
							if cHookType != "" {
								statusPill(c, cHookType, "accent")
							}
							statusPill(c, fmt.Sprintf("约 %d 字 · %.1f 秒", cChars, cSec), "muted")
						})
						ui.Text(c, cText).FontSize(px(c, 15)).LineHeight(1.6)
						if a.isBroll() {
							if sbSummary := studio.FormatStoryboard(cand["storyboard"]); sbSummary != "" {
								ui.Text(c, sbSummary).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.4)
							}
							if sd := studio.Str(cand["sound_design"]); sd != "" {
								ui.Text(c, "声音设计："+sd).FontSize(px(c, 13)).TextColor(textMuted(c))
							}
						}
						ui.Row(c).Gap(8).Wrap().Children(func() {
							if a.shotID != "" {
								iconButton(c, iconCheck, "用到当前这条", true, a.busy(), func() { a.applyCandidate(cid) })
							}
							ui.Button(c, "加入视频列表").Disabled(a.busy()).OnClick(func() { a.addCandidateToList(cid) })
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
				ui.Icon(c, iconScript).FontSize(px(c, 19)).TextColor(colors.accent)
				ui.Text(c, scriptTitle).Role(ui.RoleHeading).Level(2).FontSize(px(c, 18)).FontWeight(600)
			})
			if !a.showDrafts {
				iconButton(c, iconSparkles, "AI 帮我写", false, false, func() { a.showDrafts = true; a.revealStage = "text" }).Padding(7, 12)
			} else {
				ui.Button(c, "收起候选").OnClick(func() { a.showDrafts = false })
			}
		})
		a.field(c, a.shot, "title", "视频标题", false)
		a.field(c, a.shot, "t", "台词内容", true)
		chars := countSpeechChars(studio.Str(a.shot["t"]))
		if !a.scriptReady() || chars == 0 {
			ui.Text(c, "建议 60–72 字，约 12–14.5 秒。").FontSize(px(c, 13)).TextColor(textMuted(c))
		} else {
			est := float64(chars) / 5
			note := fmt.Sprintf("%d 字 · 预计 %.1f 秒", chars, est)
			fg := textMuted(c)
			if est > a.project.MaxAudioSeconds() {
				fg = colors.warning
				note += fmt.Sprintf(" · 超过 %.0f 秒上限，建议精简", a.project.MaxAudioSeconds())
			} else if est < 2 {
				fg = colors.warning
				note += " · 建议补充到 2 秒以上"
			}
			ui.Text(c, note).FontSize(px(c, 13)).TextColor(fg)
		}
		if broll {
			a.field(c, a.shot, "sound_design", "环境声与配乐", false)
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
			ui.Button(c, "复用画面").Disabled(a.busy()).OnClick(func() {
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
		a.field(c, a.shot, "scene", "画面描述", true)
		a.field(c, a.shot, "motion", "人物动作要求", false)
		if studio.Str(a.config["video_provider"]) == "volcengine" {
			a.field(c, a.shot, "seedance_asset", "火山引擎 Seedance 授权肖像 asset:// ID", false)
		}
		ui.Row(c).Gap(8).Wrap().Children(func() {
			ui.Button(c, "上传本地场景图").Disabled(a.busy()).OnClick(func() { a.chooseAsset("scene") })
			if studio.Str(a.shot["image_override"]) != "" {
				ui.Button(c, "改用 AI 生成场景").Disabled(a.busy()).OnClick(func() {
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
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if missing > 0 {
				iconButton(c, iconSparkles, "生成缺少的分镜图", true, a.busy() || blocker != "", func() { a.generate("storyboard_images", false, false) }).Description(blocker).Tooltip(blocker)
			}
			if len(sb) < studio.MaxStoryboardShots {
				softButton(c, iconPlus, "添加第 4 镜", a.busy(), a.addStoryboardSlot)
			}
		})
		a.reuseSceneControls(c)
		if a.storyboardSlot < 0 || a.storyboardSlot >= len(sb) {
			a.storyboardSlot = 0
		}
		ui.Row(c).Role(ui.RoleNavigation).Label("选择分镜").Gap(8).FillWidth().Wrap().Children(func() {
			for i, slot := range sb {
				stage := studio.ImageStageKey(i)
				label := fmt.Sprintf("镜 %d（%s）", i+1, studio.Str(slot["time"]))
				status := a.statuses[a.shotID][stage]
				approved := status == "ready" && studio.Bool(studio.Obj(a.project.Record(a.shotID, stage)["review"])["accepted"])
				b := ui.ButtonBase(c.Key("slot-tab-"+stage)).Label(label).Padding(8, 10).Gap(5).Radius(8).OnClick(func() { a.openPreview(stage) })
				bg, fg := colors.subCard, textMuted(c)
				if a.storyboardSlot == i {
					b.Current(ui.CurrentItem)
					fg = colors.accent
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
				a.field(c, slot, "time", "时间码", false)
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
				ui.Button(c.Key("up-"+stageKey), "上传图片").Disabled(a.busy()).OnClick(func() { a.chooseSceneSlot(i) })
				ui.Button(c.Key("prod-"+stageKey), "用商品原图").Disabled(a.busy() || !studio.Exists(a.project.Local(a.config["product_image"]))).OnClick(func() { a.useProductAsScene(i) })
				if studio.Str(slot["image_override"]) != "" {
					ui.Button(c.Key("ai-"+stageKey), "改用 AI 生成").Disabled(a.busy()).OnClick(func() {
						delete(slot, "image_override")
						if i == 0 {
							delete(a.shot, "image_override")
						}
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

func (a *app) stepVoiceAndVideo(c *ui.Context) {
	colors := palette(c)
	if a.shot == nil {
		return
	}
	broll := a.isBroll()
	card(c).Children(func() {
		voiceTitle, voiceGenLabel := "本人配音", "生成本人配音"
		if broll {
			voiceTitle, voiceGenLabel = "画外音旁白", "生成画外音旁白"
		}
		sectionHeader(c, iconSound, voiceTitle, "")
		if a.scriptReady() {
			ui.Text(c, studio.Str(a.shot["t"])).FontSize(px(c, 15)).LineHeight(1.55)
		}
		r := a.project.Record(a.shotID, "audio")
		maxSec := a.project.MaxAudioSeconds()
		if r["seconds"] != nil {
			sec := studio.Num(r["seconds"])
			kind := "success"
			msg := fmt.Sprintf("配音时长 %.1f 秒", sec)
			if sec < 2 || sec > maxSec {
				kind = "warning"
				msg = fmt.Sprintf("实际配音 %.2f 秒 · 须在 2–%.0f 秒内，请修改文案字数后重新配音", sec, maxSec)
			}
			statusPill(c, msg, kind)
		}
		a.stageActionStrip(c, "audio", voiceGenLabel)
	})

	card(c).Children(func() {
		videoTitle := "数字人视频"
		if broll {
			videoTitle = "旁白带货视频"
		}
		sectionHeader(c, iconVideo, videoTitle, "")
		vp := studio.Str(a.config["video_provider"])
		vModel := studio.Str(studio.Obj(studio.Obj(a.config["videos"])[vp])["model"])
		if broll {
			approved, total := a.shotApprovedImageCount(a.shotID)
			imgKind := "warning"
			if approved == total && total >= studio.MinStoryboardShots {
				imgKind = "success"
			}
			statusPill(c, fmt.Sprintf("分镜图已通过 %d / %d 张", approved, total), imgKind)
		}
		model := ui.Row(c).Gap(10).FillWidth().AlignItems(ui.Center)
		if compactSteps(c) {
			model.Column().AlignItems(ui.Start)
		}
		model.Children(func() {
			summary := fmt.Sprintf("%s · %s · %s", vModel, studio.Str(a.config["resolution"]), studio.Str(a.config["ratio"]))
			ui.Text(c, summary).TextColor(textMuted(c)).Grow(1).FontSize(px(c, 14)).LineHeight(1.45)
			ui.Button(c, "更换模型").OnClick(func() { a.switchTab("账号设置"); a.revealStage = "video-model" })
		})
		audSec := studio.Num(a.project.Record(a.shotID, "audio")["seconds"])
		if broll {
			const (
				voAudioMixLabel    = "独立旁白与环境声"
				voAudioNativeLabel = "模型生成旁白"
			)
			voMode := providers.NormalizeVoiceoverAudioMode(studio.Str(a.config["voiceover_audio_mode"]))
			voLabel := voAudioMixLabel
			if voMode == providers.VoiceoverAudioNative {
				voLabel = voAudioNativeLabel
			}
			softCard(c).Gap(6).Children(func() {
				ui.Text(c, "声音合成方式").FontSize(px(c, 13)).Bold()
				if ui.Select(c, &voLabel, []string{voAudioMixLabel, voAudioNativeLabel}).Label("声音合成方式").FillWidth().Disabled(a.busy()).Changed() {
					if voLabel == voAudioNativeLabel {
						a.config["voiceover_audio_mode"] = providers.VoiceoverAudioNative
					} else {
						a.config["voiceover_audio_mode"] = providers.VoiceoverAudioMix
					}
					a.dirty = true
				}
				if voLabel == voAudioNativeLabel {
					ui.Text(c, "视频模型直接生成旁白和环境声，导出时默认保留原音轨。").FontSize(px(c, 13)).TextColor(textMuted(c))
				} else {
					ui.Text(c, "视频模型生成环境声和轻配乐，导出时由 FFmpeg 混入已确认的旁白。").FontSize(px(c, 13)).TextColor(textMuted(c))
				}
			})
			if providers.IsAliyunS2V(vp, vModel) {
				ui.Column(c.Key("s2v-broll-warn")).FillWidth().Padding(12).Gap(8).Radius(10).
					Background(colors.dangerSoft).Border(1, colors.danger).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconAlert).FontSize(px(c, 16)).TextColor(colors.danger)
						ui.Text(c, "wan2.2-s2v 不支持不出镜多图旁白带货。请选择多图模型。").FontSize(px(c, 12)).FontWeight(600).TextColor(colors.danger).Grow(1)
					})
					ui.Row(c).Gap(8).Wrap().Children(func() {
						ui.Button(c, "切换 MiniMax H3-Lite").Disabled(a.busy()).OnClick(func() {
							a.config["video_provider"] = "minimax"
							a.config["resolution"] = "768P"
							studio.Obj(studio.Obj(a.config["videos"])["minimax"])["model"] = "MiniMax-H3-Lite"
							a.dirty = true
							a.save()
						})
						ui.Button(c, "切换阿里 Wan 3.0").Disabled(a.busy()).OnClick(func() {
							a.config["video_provider"] = "aliyun"
							studio.Obj(studio.Obj(a.config["videos"])["aliyun"])["model"] = "wan3.0-video"
							a.dirty = true
							a.save()
						})
					})
				})
			}
		}
		if audSec > 0 && !providers.IsAliyunS2V(vp, vModel) {
			duration := providers.VideoDuration(providers.Input{Provider: vp, Config: studio.Obj(studio.Obj(a.config["videos"])[vp]), Seconds: audSec})
			ui.Text(c, fmt.Sprintf("根据 %.1f 秒配音，预计生成 %d 秒视频。", audSec, duration)).TextColor(textMuted(c)).FontSize(px(c, 13))
		}
		a.stageActionStrip(c, "video", "生成视频")
	})

}

func (a *app) stepExport(c *ui.Context) {
	card(c).Children(func() {
		sectionHeader(c, iconDownload, "导出成品 MP4", "选择保存位置时可以修改文件名。")
		ui.Row(c).AlignItems(ui.Center).FillWidth().Gap(8).Wrap().Children(func() {
			title := studio.Str(a.shot["title"])
			if title == "" {
				title = a.shotID
			}
			ui.Text(c, title).FontWeight(500).Grow(1)
			if a.statuses[a.shotID]["export"] == "ready" {
				statusPill(c, "已导出", "success")
			}
			if a.statuses[a.shotID]["raw_export"] == "ready" {
				statusPill(c, "已保存原片", "success")
			}
		})
		output := studio.Obj(a.config["output"])
		const (
			audioTrackAutoLabel  = "自动匹配"
			audioTrackMixLabel   = "配音混合原片声音"
			audioTrackVoiceLabel = "仅使用配音"
			audioTrackVideoLabel = "仅使用原片声音"
		)
		audioTrackLabels := []string{audioTrackAutoLabel, audioTrackMixLabel, audioTrackVoiceLabel, audioTrackVideoLabel}
		audioTrackLabel := audioTrackAutoLabel
		switch studio.Str(output["audio_track"]) {
		case "mix":
			audioTrackLabel = audioTrackMixLabel
		case "voice":
			audioTrackLabel = audioTrackVoiceLabel
		case "video":
			audioTrackLabel = audioTrackVideoLabel
		}
		audioTrackDesc := "保留视频模型生成的声音。"
		if a.isBroll() && a.project.VoiceoverAudioMode() == providers.VoiceoverAudioMix {
			audioTrackDesc = "降低环境声和配乐的音量，混入已确认的旁白。"
		} else if !a.isBroll() && providers.IsAliyunS2V(studio.Str(a.config["video_provider"]), studio.Str(a.project.VideoConfig()["model"])) {
			audioTrackDesc = "使用已确认的原配音替换视频音轨。"
		}
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, "导出音轨策略").FontSize(px(c, 13)).Bold()
			if ui.Select(c, &audioTrackLabel, audioTrackLabels).Label("导出音轨策略").FillWidth().Disabled(a.busy()).Changed() {
				switch audioTrackLabel {
				case audioTrackMixLabel:
					output["audio_track"] = "mix"
				case audioTrackVoiceLabel:
					output["audio_track"] = "voice"
				case audioTrackVideoLabel:
					output["audio_track"] = "video"
				default:
					output["audio_track"] = "auto"
				}
				a.dirty = true
			}
			switch audioTrackLabel {
			case audioTrackMixLabel:
				audioTrackDesc = "保留低音量的原片声音，叠加已确认的配音。原片已有旁白时会出现两道人声。"
			case audioTrackVoiceLabel:
				audioTrackDesc = "已确认的配音会替换原片的全部声音，包括环境声和配乐。"
			case audioTrackVideoLabel:
				audioTrackDesc = "只使用原片的声音。原片只有环境声时，导出的成片也只有环境声。"
			}
			ui.Text(c, audioTrackDesc).FontSize(px(c, 13)).TextColor(textMuted(c))
		})
		ui.Row(c).Gap(8).Wrap().Children(func() {
			iconButton(c, iconDownload, "导出当前视频 (MP4)", true, a.busy() || !a.step2Done() || !a.ffStatus.Available, func() { a.export(false) })
			ui.Button(c, "直接保存模型原片").Disabled(a.busy() || !a.videoApproved(a.shotID)).OnClick(func() { a.export(true) })
		})
		rawHint := "原片保留模型音轨，跳过上方音轨设置。"
		if a.isBroll() && a.project.VoiceoverAudioMode() == providers.VoiceoverAudioMix {
			rawHint = "原片只有模型生成的声音。需要独立旁白时，请导出合成 MP4。"
		}
		ui.Text(c, rawHint).TextColor(textMuted(c)).FontSize(px(c, 13)).LineHeight(1.4)
	})

	if a.ffStatus.Available {
		ui.Collapsible(c, "视频合成组件（FFmpeg）已就绪", &a.showFFmpeg, func() {
			ui.Column(c).FillWidth().Gap(12).PaddingTop(10).Children(func() {
				ui.Text(c, a.ffStatus.Path).FontSize(px(c, 13)).TextColor(textMuted(c)).Tooltip(a.ffStatus.Path)
				a.ffmpegControls(c)
			})
		})
	} else {
		card(c).Children(func() {
			sectionHeader(c, iconSettings, "视频合成组件（FFmpeg）", "下载 FFmpeg 或选择本机文件，即可合成 MP4。")
			a.ffmpegControls(c)
		})
	}

}

func (a *app) ffmpegControls(c *ui.Context) {
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if a.ffCancel != nil {
			busyMark(c, 15, "正在下载")
			ui.Button(c, "取消下载").OnClick(func() { a.ffCancel() })
			return
		}
		if !a.ffStatus.Available {
			iconButton(c, iconDownload, "下载 FFmpeg", true, a.busy(), a.downloadFFmpeg)
		}
		ui.Button(c, "选择本机文件").Disabled(a.busy()).OnClick(a.pickFFmpeg)
		ui.Button(c, "重新检测").Disabled(a.busy()).OnClick(func() {
			a.task(func() error { st := a.ff.Detect(); a.update(func() { a.setFFStatus(st) }); return nil }, nil)
		})
	})
}

// Use the current form and the most recent verified media states for immediate
// feedback. Engine.Check still validates the saved inputs before any submit.
func (a *app) generationBlocker(stage string) (string, string) {
	providerKey := studio.BaseProviderStage(stage) + "_provider"
	switch studio.BaseProviderStage(stage) {
	case "image":
		if a.isBroll() && !studio.Exists(a.project.Local(a.config["product_image"])) {
			return "请在第 1 步上传商品图，或直接上传分镜图。", ""
		}
		if !a.isBroll() && !studio.Exists(a.project.Local(a.config["avatar"])) {
			return "请在第 1 步上传主播照片，或直接上传场景图。", ""
		}
	case "audio":
		providerKey = "voice_provider"
		if !a.scriptReady() {
			return "请在第 2 步填写台词或选用候选文案。", ""
		}
		if a.currentVoiceID() == "" {
			return "请在第 1 步克隆音色，或在「账号设置」填写已有音色 ID。", ""
		}
	case "video":
		if a.isBroll() && providers.IsAliyunS2V(studio.Str(a.config["video_provider"]), studio.Str(studio.Obj(studio.Obj(a.config["videos"])["aliyun"])["model"])) {
			return "请先切换到支持多张分镜图的视频模型。", ""
		}
		if !a.imageStepReady() {
			return "请在第 2 步预览并确认全部画面。", ""
		}
		if !a.audioStepReady() {
			return "请先试听并确认上方的配音。", ""
		}
	}
	vendor := studio.Str(a.config[providerKey])
	if !a.store.HasKey(providers.KeyName(vendor)) {
		return "请在「账号设置」保存" + providers.VendorLabel(vendor) + "的 API Key。", vendor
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
			statusPill(c, pillText, statusKind(status, accepted))
		}
		if msg := studio.Str(r["message"]); msg != "" && status != "ready" {
			ui.Text(c, msg).FontSize(px(c, 12)).TextColor(textMuted(c))
		}
		if id := studio.Str(r["task_id"]); id != "" && (status == "pending" || status == "uncertain" || status == "download_failed") {
			ui.Text(c, "云端任务号："+id).FontSize(px(c, 13)).TextColor(textMuted(c))
		}
		locked := stageLocked(status)
		var blocker, vendor string
		if !locked {
			blocker, vendor = a.generationBlocker(stage)
		}
		if blocker != "" && status != "ready" {
			switch {
			case vendor != "":
				iconButton(c, iconKey, "设置"+providers.VendorLabel(vendor)+"密钥", false, false, func() { a.switchTab("账号设置"); a.revealStage = providers.KeyName(vendor) }).Description(blocker)
			case studio.IsImageStage(stage):
				asset := "上传主播正面照"
				if a.isBroll() {
					asset = "上传商品图"
				}
				kind := "avatar"
				if a.isBroll() {
					kind = "product_image"
				}
				iconButton(c, iconUpload, asset+"以生成画面", false, a.busy(), func() { a.chooseAsset(kind) }).Description(blocker)
			case stage == "audio" && a.scriptReady() && a.currentVoiceID() == "" && !a.imageStepReady():
				iconButton(c, iconMic, "准备音色", false, false, func() { a.goToStep(0); a.revealStage = "enroll" }).Description(blocker)
			default:
				ui.Text(c, blocker).FontSize(px(c, 13)).TextColor(textMuted(c))
			}
		}
		ui.Row(c).Gap(8).Wrap().Children(func() {
			name := genLabel
			force := false
			if status == "ready" || status == "stale" || status == "invalid" {
				name = "重新生成"
				force = true
			}
			if !locked && blocker == "" {
				iconButton(c, iconSparkles, name, status != "ready", a.busy(), func() { a.generate(stage, force, false) })
			}
			if a.previewStage != stage && studio.Str(r["path"]) != "" {
				playBtn := "预览画面"
				if stage == "audio" {
					playBtn = "试听配音"
				} else if stage == "video" {
					playBtn = "预览视频"
				}
				iconButton(c, iconPlay, playBtn, status == "ready", false, func() {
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
			ui.TextInput(c, a.taskIDPtr(stage)).Label("原任务 ID").Placeholder("如果后台已建单，复制任务 ID 贴到这里").FillWidth().Disabled(a.busy())
			ui.Row(c).Gap(8).Wrap().Children(func() {
				ui.Button(c, "关联原任务").Disabled(a.busy() || strings.TrimSpace(*a.taskIDPtr(stage)) == "").OnClick(func() {
					if e := a.store.Resolve(a.projectID, a.shotID, stage, strings.TrimSpace(*a.taskIDPtr(stage)), false); e != nil {
						a.message = e.Error()
						return
					}
					delete(a.taskIDs, stage)
					a.message = "已关联原任务，请点击「恢复查询／下载」继续"
					a.refresh()
				})
				ui.Button(c, "确认未建单，解锁重试").Disabled(a.busy()).OnClick(func() { a.unlock(stage) })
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
