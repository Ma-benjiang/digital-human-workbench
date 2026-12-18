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

func (a *app) workbench(c *ui.Context) {
	if a.project == nil {
		a.welcomeScreen(c)
		return
	}
	ui.Column(c.Key("workbench-root")).Grow(1).FillHeight().Children(func() {
		a.stepGuideBar(c)
		ui.Scroll(c.Key(fmt.Sprintf("%s-step-%d", a.projectID, a.step))).Grow(1).FillWidth().Padding(20).Gap(14).Children(func() {
			switch a.step {
			case 0:
				a.stepAssets(c)
			case 1:
				a.stepScriptAndScene(c)
			case 2:
				a.stepVoiceAndVideo(c)
			default:
				a.stepExport(c)
			}
		})
	})
}

func (a *app) welcomeScreen(c *ui.Context) {
	ui.Scroll(c.Key("welcome")).Grow(1).FillHeight().Padding(48, 32).Children(func() {
		ui.Column(c).FillWidth().Center().Children(func() {
			ui.Column(c).MaxWidth(560).FillWidth().Gap(22).AlignItems(ui.Center).Children(func() {
				if logo := a.appLogo(); logo != nil {
					ui.Image(c, logo).Size(64, 64).Fit(ui.Contain).Radius(16).Label("数字人口播工作台Logo")
				}
				ui.Column(c).Gap(8).AlignItems(ui.Center).Width(520).Children(func() {
					ui.Text(c, "欢迎使用数字人口播工作台").FontSize(px(c, 32)).FontWeight(600).LineHeight(1.15).TextAlign(ui.Center).FillWidth()
					ui.Text(c, "上传照片和商品，四步做成一条 15 秒视频。").FontSize(px(c, 17)).FontWeight(400).TextColor(textMuted(c)).LineHeight(1.47).TextAlign(ui.Center).FillWidth()
					if !a.anyKeyConfigured() {
						ui.Text(c, "开始前，先到右上角「账号设置」保存要用的 API Key。密钥只留在系统钥匙串里。").FontSize(px(c, 14)).TextColor(textMuted(c)).LineHeight(1.45).TextAlign(ui.Center).FillWidth().MaxLines(3)
					}
				})
				ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
					iconButton(c, iconPlus, "新建真人口播项目", true, a.busy(), func() {
						a.modalName = ""
						a.modalMode = providers.ModeTalkingHead
						a.newModal = true
					})
					iconButton(c, iconPlus, "新建不出镜旁白带货", false, a.busy(), func() {
						a.modalName = ""
						a.modalMode = providers.ModeVoiceoverBroll
						a.newModal = true
					})
				})
				ui.Button(c, "导入已有项目").Disabled(a.busy()).OnClick(a.importProject)
			})
		})
	})
}

func (a *app) stepGuideBar(c *ui.Context) {
	steps := []string{"准备素材", "写文案与选场景", "配音与做视频", "导出成品"}
	if a.isBroll() {
		steps = []string{"准备素材", "写旁白与配分镜", "配音与做视频", "导出成品"}
	}
	done := [4]bool{a.step0Done(), a.step1Done(), a.step2Done(), a.step3Done()}
	short := []string{"素材", "文案", "配音", "导出"}
	if a.isBroll() {
		short[1] = "旁白"
	}
	compact := compactSteps(c)
	gaps := a.stepGaps()
	ui.Column(c).FillWidth().Background(colorCard).BorderWidth(0, 0, 1, 0).BorderColor(hairline(c)).Children(func() {
		ui.Row(c).Padding(12, 20).Gap(8).FillWidth().AlignItems(ui.Center).Children(func() {
			a.stepButtons(c, steps, short, done, compact)
		})
		if compact || len(gaps) > 0 {
			ui.Column(c).Padding(0, 20, 12, 20).Gap(2).FillWidth().Children(func() {
				if compact && a.step >= 0 && a.step < len(steps) {
					ui.Text(c, steps[a.step]).FontSize(px(c, 13)).FontWeight(600).SingleLine()
				}
				if len(gaps) > 0 {
					ui.Text(c, "还需要："+strings.Join(gaps, " · ")).FontSize(px(c, 13)).TextColor(colorAccent).MaxLines(2)
				}
			})
		}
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
	for i, title := range steps {
		active := a.step == i
		bg := colorSubCard
		fg := textMuted(c)
		numBg := ui.Hex("#E8E8ED")
		numFg := textMuted(c)
		weight := 400
		if done[i] && !active {
			bg = colorSuccessSoft
			fg = colorSuccess
			numBg = colorSuccess
			numFg = colorOnAccent
		}
		if active {
			bg = colorAccentSoft
			fg = colorAccent
			numBg = colorAccent
			numFg = colorOnAccent
			weight = 600
		}
		b := ui.ButtonBase(c.Key(fmt.Sprintf("step-%d", i))).Label(title).Grow(1).Padding(8, 10).
			Radius(8).Background(bg).Cursor(ui.CursorPointer).
			OnClick(func() {
				if a.save() {
					a.step = i
				}
			})
		if b.Hovered() && !active {
			if done[i] {
				b.Background(ui.Hex("#D9F2E1"))
			} else {
				b.Background(ui.Hex("#E8E8ED"))
			}
		}
		b.Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).FillWidth().Children(func() {
				n := px(c, 22)
				ui.Box(c).Size(n, n).Radius(n / 2).Background(numBg).Center().Shrink(0).Children(func() {
					if done[i] {
						ui.Icon(c, iconCheck).FontSize(px(c, 12)).TextColor(numFg)
					} else {
						ui.Text(c, fmt.Sprint(i+1)).FontSize(px(c, 13)).Bold().TextColor(numFg)
					}
				})
				shown := title
				if compact {
					shown = short[i]
				}
				label := ui.Text(c, shown).FontSize(px(c, 14)).FontWeight(weight).TextColor(fg)
				if compact {
					label.SingleLine()
				} else {
					label.Grow(1).MaxLines(2)
				}
			})
		})
	}
}

func (a *app) step0Done() bool {
	if a.project == nil {
		return false
	}
	voiceOK := studio.Exists(a.project.Local(a.config["voice_reference"])) || a.currentVoiceID() != ""
	if a.isBroll() {
		return studio.Exists(a.project.Local(a.config["product_image"])) && voiceOK
	}
	return studio.Exists(a.project.Local(a.config["avatar"])) && voiceOK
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
	if a.project == nil || a.shotID == "" {
		return false
	}
	vdOK := a.statuses[a.shotID]["video"] == "ready" && studio.Bool(studio.Obj(a.project.Record(a.shotID, "video")["review"])["accepted"])
	return a.audioStepReady() && vdOK
}
func (a *app) step3Done() bool {
	if a.project == nil || a.shotID == "" {
		return false
	}
	return a.statuses[a.shotID]["export"] == "ready" || a.project.Record(a.shotID, "raw_export")["status"] == "ready"
}

func (a *app) stepGaps() []string {
	if a.project == nil {
		return nil
	}
	var gaps []string
	if !a.anyKeyConfigured() {
		gaps = append(gaps, "到「账号设置」保存 API Key")
	}
	switch a.step {
	case 0:
		if a.isBroll() {
			if !studio.Exists(a.project.Local(a.config["product_image"])) {
				gaps = append(gaps, "上传商品图")
			}
		} else if !studio.Exists(a.project.Local(a.config["avatar"])) {
			gaps = append(gaps, "上传主播正面照")
		}
		if a.currentVoiceID() == "" && !studio.Exists(a.project.Local(a.config["voice_reference"])) {
			gaps = append(gaps, "准备参考录音或已有音色")
		}
	case 1:
		if a.shot == nil {
			gaps = append(gaps, "在左侧新增一条视频")
		} else if !a.scriptReady() {
			gaps = append(gaps, "把台词写成要说的话")
		}
		if a.shotID != "" && !a.imageStepReady() {
			if a.isBroll() {
				approved, total := a.shotApprovedImageCount(a.shotID)
				gaps = append(gaps, fmt.Sprintf("确认分镜图（%d/%d）", approved, total))
			} else {
				gaps = append(gaps, "生成场景图并在右侧确认")
			}
		}
	case 2:
		if a.shotID != "" && !a.imageStepReady() {
			gaps = append(gaps, "先确认画面")
		}
		if a.shotID != "" && !a.audioStepReady() {
			gaps = append(gaps, "生成配音，试听后确认")
		}
	case 3:
		if a.shotID == "" || a.statuses[a.shotID]["video"] != "ready" || !studio.Bool(studio.Obj(a.project.Record(a.shotID, "video")["review"])["accepted"]) {
			gaps = append(gaps, "先看完视频并确认通过")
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
	return studio.Str(studio.Obj(studio.Obj(a.project.State["voices"])[a.project.VoiceKey()])["voice_id"])
}

func (a *app) voiceReferenceBox(c *ui.Context, voicePath, vp, vid string) {
	softCard(c).Padding(10).Gap(6).Children(func() {
		voiceLabel := "尚未上传参考录音"
		if studio.Exists(voicePath) {
			voiceLabel = "参考录音：" + filepath.Base(voicePath)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Icon(c, iconMic).FontSize(px(c, 14)).TextColor(textMuted(c))
			ui.Text(c, voiceLabel).FontSize(px(c, 12)).TextColor(textMuted(c)).Grow(1).SingleLine().Ellipsis("…")
			if studio.Exists(voicePath) {
				ui.Button(c, "试听原声").Padding(4, 10).OnClick(func() { a.playAudioFile(voicePath) })
			}
			ui.Button(c, "上传录音").Disabled(a.busy()).Padding(4, 10).OnClick(func() { a.chooseAsset("voice_reference") })
		})
		if vid != "" {
			ui.Text(c, "当前可直接用 "+providers.VendorLabel(vp)+" 音色配音（"+truncateRunes(vid, 24)+"）").FontSize(px(c, 13)).TextColor(colorSuccess)
		} else {
			enrollRec := a.project.StageRecord("project", "enroll")
			enrollStatus := studio.Str(enrollRec["status"])
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				iconButton(c, iconMic, "一键克隆我的声音", true, a.busy() || !studio.Exists(voicePath) || enrollStatus == "pending" || enrollStatus == "uncertain", func() {
					a.generate("enroll", false, false)
				})
				if enrollStatus == "pending" {
					ui.Button(c, "查询克隆进度").Disabled(a.busy()).OnClick(func() { a.generate("enroll", false, true) })
				}
			})
			if enrollStatus == "uncertain" {
				ui.Text(c, "上次声音克隆提交待确认，请先到「账号设置」或控制台核实后关联音色 ID。").FontSize(px(c, 13)).TextColor(colorWarning)
			}
		}
	})
}

func (a *app) uploadWell(c *ui.Context, w, h float32, label, kind string) {
	b := ui.ButtonBase(c).Label(label).Size(w, h).Radius(10).
		Background(colorSubCard).Border(1, hairline(c)).
		AlignItems(ui.Center).Justify(ui.Center).
		Cursor(ui.CursorPointer).Disabled(a.busy())
	if !a.busy() && b.Hovered() {
		b.Background(colorAccentSoft).Border(1, colorAccentBorder)
	}
	b.OnClick(func() { a.chooseAsset(kind) }).Children(func() {
		ui.Column(c).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Icon(c, iconPlus).FontSize(px(c, 16)).TextColor(colorAccent)
			ui.Text(c, label).FontSize(px(c, 12)).TextColor(textMuted(c))
		})
	})
}

func (a *app) productAssetsCard(c *ui.Context, title, subtitle, productPath string) {
	card(c).Children(func() {
		sectionHeader(c, iconBag, title, subtitle)
		ui.Row(c).Gap(14).AlignItems(ui.Start).FillWidth().Children(func() {
			if bm := a.fileThumb(productPath); bm != nil {
				ui.Image(c, bm).Size(84, 84).Fit(ui.Contain).Radius(10).Background(colorSubCard).Label("商品图片")
			} else {
				a.uploadWell(c, 84, 84, "上传图片", "product_image")
			}
			ui.Column(c).Grow(1).Gap(8).Children(func() {
				if a.isBroll() {
					ui.Row(c).Gap(6).Wrap().Children(func() {
						if studio.Exists(productPath) {
							statusPill(c, "✓ 商品图已就绪", "success")
						} else {
							statusPill(c, "待上传商品图", "warning")
						}
					})
				}
				ui.Row(c).Gap(8).Wrap().Children(func() {
					iconButton(c, iconBag, "上传商品图", false, a.busy(), func() { a.chooseAsset("product_image") })
				})
				if studio.Exists(productPath) {
					ui.Text(c, "已选商品图："+filepath.Base(productPath)).FontSize(px(c, 13)).TextColor(textMuted(c))
				}
			})
		})
		a.field(c, a.config, "brief", "商品核心卖点（只写真实卖点、规格，AI 写稿会用到）", true)
		ui.Text(c, "用单件商品的清晰大图，避免带大片文字的电商列表截图。写稿时会一起看图和卖点。").FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.45)
		styleLabel := "主播参考样稿（可选 · 贴 1–2 条你喜欢的真实口播，只学口癖与停顿节奏，不抄内容）"
		if a.isBroll() {
			styleLabel = "旁白参考样稿（可选 · 贴 1–2 条你喜欢的真实带货旁白，只学口癖与停顿节奏，不抄内容）"
		}
		a.field(c, a.config, "style_reference", styleLabel, true)
	})
}

func (a *app) stepBrollAssets(c *ui.Context) {
	avatarPath := a.project.Local(a.config["avatar"])
	voicePath := a.project.Local(a.config["voice_reference"])
	productPath := a.project.Local(a.config["product_image"])
	vp := studio.Str(a.config["voice_provider"])
	vid := a.currentVoiceID()

	a.productAssetsCard(c, "商品图片与卖点（必填）", "上传商品实拍大图并填写卖点；将作为 3–4 张不同场景分镜的核心商品参考", productPath)

	card(c).Children(func() {
		sectionHeader(c, iconMic, "画外音声音准备（必填）", "上传 10~20 秒清晰录音并克隆音色（或直接填写已有音色 ID），用于生成画外音旁白")
		ui.Row(c).Gap(6).Wrap().Children(func() {
			if vid != "" {
				statusPill(c, "✓ "+providers.VendorLabel(vp)+"音色已就绪", "success")
			} else if studio.Exists(voicePath) {
				statusPill(c, "已传录音 · 待克隆音色", "accent")
			} else {
				statusPill(c, "待准备旁白声音", "warning")
			}
		})
		a.voiceReferenceBox(c, voicePath, vp, vid)
	})

	card(c).Children(func() {
		sectionHeader(c, iconUser, "佩戴 / 手部展示模特参考照（可选 · 不开口说话）", "不传也可正常生图；如需展示耳环、项链、护肤上脸或手持佩戴，可上传一张模特参考照，画面中人物保持嘴唇闭合、严禁对着镜头说话")
		ui.Row(c).Gap(14).AlignItems(ui.Start).FillWidth().Children(func() {
			if bm := a.fileThumb(avatarPath); bm != nil {
				ui.Image(c, bm).Size(72, 96).Fit(ui.Cover).Radius(10).Label("可选模特照")
			} else {
				a.uploadWell(c, 72, 96, "上传照片", "avatar")
			}
			ui.Column(c).Grow(1).Gap(8).Children(func() {
				ui.Row(c).Gap(6).Wrap().Children(func() {
					if studio.Exists(avatarPath) {
						statusPill(c, "✓ 已传可选模特照（局部/佩戴分镜可选启用）", "success")
					} else {
						statusPill(c, "未上传（纯商品空镜模式）", "muted")
					}
				})
				ui.Row(c).Gap(8).Wrap().Children(func() {
					iconButton(c, iconUser, "上传模特参考照", false, a.busy(), func() { a.chooseAsset("avatar") })
					if studio.Exists(avatarPath) {
						ui.Button(c, "移除模特照").Disabled(a.busy()).OnClick(a.clearOptionalModel)
					}
				})
				ui.Text(c, "勾选单个分镜「启用模特展示」时才会引用此照片；即使有模特出现，所有提示词均严格禁止对镜头开口说话。").FontSize(px(c, 13)).TextColor(textMuted(c))
			})
		})
	})

	ui.Row(c).Justify(ui.End).FillWidth().Children(func() {
		iconButton(c, nil, "下一步：写旁白与配分镜 →", true, false, func() {
			if a.save() {
				a.step = 1
			}
		})
	})
}

func (a *app) stepAssets(c *ui.Context) {
	if a.isBroll() {
		a.stepBrollAssets(c)
		return
	}
	avatarPath := a.project.Local(a.config["avatar"])
	voicePath := a.project.Local(a.config["voice_reference"])
	productPath := a.project.Local(a.config["product_image"])
	vp := studio.Str(a.config["voice_provider"])
	vid := a.currentVoiceID()

	card(c).Children(func() {
		sectionHeader(c, iconUser, "主播形象与声音", "上传主播正面照和 10~20 秒清晰说话录音并克隆音色（或直接填写已有音色 ID）")
		ui.Row(c).Gap(14).AlignItems(ui.Start).FillWidth().Children(func() {
			if bm := a.fileThumb(avatarPath); bm != nil {
				ui.Image(c, bm).Size(84, 112).Fit(ui.Cover).Radius(10).Label("主播照片")
			} else {
				a.uploadWell(c, 84, 112, "上传照片", "avatar")
			}
			ui.Column(c).Grow(1).Gap(8).Children(func() {
				ui.Row(c).Gap(6).Wrap().Children(func() {
					if studio.Exists(avatarPath) {
						statusPill(c, "✓ 照片已就绪", "success")
					} else {
						statusPill(c, "待上传主播照", "warning")
					}
					if vid != "" {
						statusPill(c, "✓ "+providers.VendorLabel(vp)+"音色已就绪", "success")
					} else if studio.Exists(voicePath) {
						statusPill(c, "已传录音 · 待克隆音色", "accent")
					} else {
						statusPill(c, "待准备声音", "warning")
					}
				})
				ui.Row(c).Gap(8).Wrap().Children(func() {
					iconButton(c, iconUser, "上传主播照片", false, a.busy(), func() { a.chooseAsset("avatar") })
				})
				a.voiceReferenceBox(c, voicePath, vp, vid)
			})
		})
	})

	a.productAssetsCard(c, "商品图片与卖点", "上传想卖的商品图片；口播时人物始终为主角，商品放在身旁展示", productPath)

	ui.Row(c).Justify(ui.End).FillWidth().Children(func() {
		iconButton(c, nil, "下一步：写文案与选场景 →", true, false, func() {
			if a.save() {
				a.step = 1
			}
		})
	})
}

func (a *app) stepScriptAndScene(c *ui.Context) {
	card(c).Children(func() {
		sectionHeader(c, iconSparkles, "AI 帮我写文案", "一次出 1–5 条不同开头，挑一条用在当前视频")
		softCard(c).Padding(10).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Text(c, "候选数").FontSize(px(c, 13)).TextColor(textMuted(c))
				if !containsCount(a.count) {
					a.count = "3"
				}
				ui.Select(c, &a.count, []string{"1", "2", "3", "4", "5"}).Width(72).Label("生成条数").Disabled(a.busy())
				hookPref := studio.Str(a.config["hook_type"])
				if hookPref == "" {
					hookPref = providers.HookTypeAuto
				}
				ui.Text(c, "钩子").FontSize(px(c, 12)).TextColor(textMuted(c))
				if ui.Select(c, &hookPref, providers.HookTypes).Label("开场钩子风格").Disabled(a.busy()).Changed() {
					if hookPref == providers.HookTypeAuto {
						delete(a.config, "hook_type")
					} else {
						a.config["hook_type"] = hookPref
					}
					a.dirty = true
				}
				softButton(c, iconSparkles, "生成候选文案", a.busy(), func() { a.generate("text", false, false) })
				ui.Text(c, "当前使用 "+providers.VendorLabel(studio.Str(a.config["text_provider"]))).FontSize(px(c, 13)).TextColor(textMuted(c))
			})
		})
		textRunning := a.store.Busy() && len(a.jobs) > 0 &&
			a.jobs[len(a.jobs)-1].Project == a.projectID &&
			a.jobs[len(a.jobs)-1].Stage == "text" &&
			(a.jobs[len(a.jobs)-1].Status == "queued" || a.jobs[len(a.jobs)-1].Status == "running")
		if textRunning {
			ui.Row(c.Key("text-running")).FillWidth().Padding(10).Gap(8).Radius(10).
				Background(colorAccentSoft).Border(1, colorAccentBorder).AlignItems(ui.Center).Children(func() {
				busyMark(c, 14, "正在生成文案")
				ui.Text(c, "正在调用 "+providers.VendorLabel(studio.Str(a.config["text_provider"]))+" 生成候选文案，请稍候…").
					FontSize(12).FontWeight(600).TextColor(colorAccent).Grow(1)
			})
		} else {
			textRec := a.project.StageRecord("project", "text")
			textStatus := studio.Str(textRec["status"])
			textMsg := studio.Str(textRec["message"])
			if a.textError != "" || textStatus == "failed" || textStatus == "uncertain" || textStatus == "submitting" {
				errText := a.textError
				if errText == "" {
					errText = textMsg
				}
				if errText == "" {
					errText = "上次生成候选文案未完成，请检查网络或服务商配置"
				}
				ui.Row(c.Key("text-error")).FillWidth().Padding(10).Gap(10).Radius(10).
					Background(colorDangerSoft).Border(1, ui.Hex("#FECACA")).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, iconAlert).FontSize(px(c, 16)).TextColor(colorDanger)
					ui.Column(c).Grow(1).Gap(2).Children(func() {
						ui.Text(c, "生成候选文案未完成："+errText).FontSize(px(c, 12)).FontWeight(600).TextColor(colorDanger)
						ui.Text(c, "可直接点击上方「生成候选文案」重试").FontSize(px(c, 13)).TextColor(textMuted(c))
					})
				})
			}
		}
		if len(a.candidates) > 0 {
			ui.Column(c.Key("candidate-pool")).FillWidth().Padding(12).Gap(10).Radius(12).
				Background(colorAccentSoft).Border(1, colorAccentBorder).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().FillWidth().Children(func() {
					ui.Text(c, fmt.Sprintf("AI 候选文案（共 %d 条，请挑选采纳）", len(a.candidates))).FontSize(px(c, 13)).Bold().TextColor(colorAccent).Grow(1)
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
					card(c.Key("cand-" + cid)).Padding(12).Gap(8).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().FillWidth().Children(func() {
							ui.Text(c, fmt.Sprintf("%02d %s", i+1, cTitle)).FontSize(px(c, 13)).Bold().Grow(1)
							if cHookType != "" {
								statusPill(c, cHookType, "accent")
							}
							statusPill(c, fmt.Sprintf("约 %d 字 · %.1f 秒", cChars, cSec), "muted")
						})
						ui.Text(c, cText).FontSize(px(c, 13)).LineHeight(1.45)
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
	if a.shot == nil {
		card(c).Children(func() {
			ui.Text(c, "请从上方候选池挑一条「加入视频列表」，或在左侧「视频列表」新增").FontSize(px(c, 14)).TextColor(textMuted(c))
		})
		return
	}
	broll := a.isBroll()
	card(c).Children(func() {
		scriptTitle := "口播台词"
		scriptSub := "每条建议 60~72 字（约 12~14.5 秒），已内置三拍结构、6 种钩子轮换、去 AI 味与防穿模动作规范"
		scriptFieldLabel := "口播台词"
		fitSuffix := "很适合 15 秒口播 ✓"
		if broll {
			scriptTitle = "画外音旁白台词"
			scriptSub = "每条建议 60~72 字（约 12~14.5 秒），用于画外音配音并按时间码驱动 3–4 个不同场景镜头"
			scriptFieldLabel = "旁白台词"
			fitSuffix = "很适合 15 秒旁白 ✓"
		}
		sectionHeader(c, iconList, scriptTitle, scriptSub)
		a.field(c, a.shot, "title", "本条标题", false)
		a.field(c, a.shot, "t", scriptFieldLabel, true)
		chars := countSpeechChars(studio.Str(a.shot["t"]))
		est := float64(chars) / 5.0
		maxSec := a.project.MaxAudioSeconds()
		switch {
		case studio.IsPlaceholderScript(studio.Str(a.shot["t"])):
			statusPill(c, "这是占位说明，请改成真正要说的话", "warning")
		case chars == 0:
			statusPill(c, "请输入要说的话，建议 60~72 字（约 12~14.5 秒）", "muted")
		case chars < 28:
			statusPill(c, fmt.Sprintf("约 %d 字 · 预计 %.1f 秒 · 偏短，建议补到 60~72 字", chars, est), "muted")
		case est <= maxSec:
			statusPill(c, fmt.Sprintf("约 %d 字 · 预计 %.1f 秒 · "+fitSuffix, chars, est), "success")
		default:
			statusPill(c, fmt.Sprintf("约 %d 字 · 预计 %.1f 秒 · 字数偏多，可能超过 %.0f 秒上限，建议精简", chars, est, maxSec), "warning")
		}
		if broll {
			a.field(c, a.shot, "sound_design", "整体声音与氛围要求（仅环境声 + 极轻器乐配乐，严禁镜头内人声）", false)
		}
		hookType := studio.Str(a.shot["hook_type"])
		hookBeat := studio.Str(a.shot["hook"])
		bodyBeat := studio.Str(a.shot["body"])
		ctaBeat := studio.Str(a.shot["cta"])
		observed := studio.Str(a.shot["observed_facts"])
		estSec := studio.Num(a.shot["estimated_seconds"])
		if hookType != "" || hookBeat != "" || bodyBeat != "" || ctaBeat != "" || observed != "" {
			softCard(c.Key("beat-breakdown")).Padding(10).Gap(6).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Text(c, "三拍结构拆解").FontSize(px(c, 12)).Bold()
					if hookType != "" {
						statusPill(c, "钩子："+hookType, "accent")
					}
					if estSec > 0 {
						statusPill(c, fmt.Sprintf("模型预估 %.1f 秒", estSec), "muted")
					}
				})
				if hookBeat != "" {
					ui.Text(c, "0–3s 钩子："+hookBeat).FontSize(px(c, 13)).TextColor(textMuted(c))
				}
				if bodyBeat != "" {
					ui.Text(c, "3–11s 卖点："+bodyBeat).FontSize(px(c, 13)).TextColor(textMuted(c))
				}
				if ctaBeat != "" {
					ui.Text(c, "11–14s 收口："+ctaBeat).FontSize(px(c, 13)).TextColor(textMuted(c))
				}
				if observed != "" {
					ui.Text(c, "视觉事实："+truncateRunes(observed, 68)).FontSize(px(c, 13)).TextColor(textMuted(c))
				}
			})
		}
	})

	if broll {
		a.stepBrollSceneEditor(c)
	} else {
		a.stepTalkingHeadSceneCard(c)
	}

	ui.Row(c).FillWidth().Children(func() {
		ui.Button(c, "← 上一步").OnClick(func() {
			if a.save() {
				a.step = 0
			}
		})
		ui.Spacer(c)
		iconButton(c, nil, "下一步：配音与做视频 →", true, false, func() {
			if a.save() {
				a.step = 2
			}
		})
	})
}

func (a *app) reuseSceneControls(c *ui.Context, isReadyFn func(id string) bool, applyOneLabel, selectLabel, chooseBtnLabel, oneOKPrefix, assetNoun string) {
	if len(a.project.Script) <= 1 {
		return
	}
	curApproved := isReadyFn(a.shotID)
	approvedID := ""
	options := []string{}
	labelToID := map[string]string{}
	selectedLabel := ""
	for i, s := range a.project.Script {
		id := studio.Str(s["id"])
		if id == a.shotID {
			continue
		}
		if isReadyFn(id) && approvedID == "" {
			approvedID = id
		}
		title := studio.Str(s["title"])
		if title == "" {
			title = fmt.Sprintf("第%d条", i+1)
		}
		label := fmt.Sprintf("%02d %s", i+1, truncateRunes(title, 18))
		if _, dup := labelToID[label]; dup {
			label = fmt.Sprintf("%02d %s (%s)", i+1, truncateRunes(title, 14), id)
		}
		options = append(options, label)
		labelToID[label] = id
		if id == a.reuseID {
			selectedLabel = label
		}
	}
	if !curApproved && approvedID != "" {
		ui.Row(c).Gap(8).Wrap().Children(func() {
			softButton(c, iconSparkles, applyOneLabel, a.busy(), func() {
				if !a.save() {
					return
				}
				if e := a.store.ReuseScene(a.projectID, a.shotID, approvedID); e != nil {
					a.message = e.Error()
				} else {
					a.message = oneOKPrefix + "（已自动审核通过）"
				}
				a.stopPreview()
				a.refresh()
			})
		})
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
		if ui.Select(c, &selectedLabel, options).Label(selectLabel).Grow(1).Disabled(a.busy()).Changed() {
			a.reuseID = labelToID[selectedLabel]
		}
		ui.Button(c, chooseBtnLabel).Disabled(a.busy() || a.reuseID == "").OnClick(func() {
			if !a.save() {
				return
			}
			if e := a.store.ReuseScene(a.projectID, a.shotID, a.reuseID); e != nil {
				a.message = e.Error()
			} else {
				a.message = "已复用选定条目的" + assetNoun + "（已自动审核通过）"
			}
			a.stopPreview()
			a.refresh()
		})
	})
}

func (a *app) stepTalkingHeadSceneCard(c *ui.Context) {
	card(c).Children(func() {
		sectionHeader(c, iconImage, "出镜场景（选 1 张背景画面）", "通过 AI 根据画面描述生成出镜场景图，或上传本地实拍场景图")
		a.field(c, a.shot, "scene", "画面描述（描述相同的条目会自动复用同一张图）", true)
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
		a.reuseSceneControls(
			c,
			func(id string) bool {
				return a.statuses[id]["image"] == "ready" && studio.Bool(studio.Obj(a.project.Record(id, "image")["review"])["accepted"])
			},
			"一键复用已通过场景图（0等待0费用）",
			"从其他条目复用场景",
			"复用该条场景",
			"已复用已有场景图",
			"场景图",
		)
		a.stageActionStrip(c, "image", "AI 生成场景图", "满意，使用这张 ✓")
	})
}

func (a *app) stepBrollSceneEditor(c *ui.Context) {
	sb := a.ensureShotStoryboard()
	modelReady := studio.Exists(a.project.Local(a.config["avatar"]))
	card(c).Children(func() {
		sectionHeader(c, iconImage, "分镜图，必须 3–4 张，不能只用一张", "每张都要单独确认。点缩略图可在右侧放大看，做视频时按镜 1 到最后一镜的顺序使用。")
		approved, total := a.shotApprovedImageCount(a.shotID)
		kind := "warning"
		if approved == total && total >= studio.MinStoryboardShots {
			kind = "success"
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			statusPill(c, fmt.Sprintf("已确认 %d / %d 张分镜图", approved, total), kind)
			iconButton(c, iconSparkles, "一键生成全部分镜图", true, a.busy(), func() {
				a.generate("storyboard_images", false, false)
			})
			if len(sb) < studio.MaxStoryboardShots {
				softButton(c, iconPlus, "+ 添加第 4 镜", a.busy(), a.addStoryboardSlot)
			}
		})
		a.reuseSceneControls(
			c,
			a.shotAllImagesApproved,
			"一键复用已通过全套分镜图（0等待0费用）",
			"从其他条目复用全套分镜",
			"复用该条全套分镜图",
			"已复用已有全套分镜图",
			"全套分镜图",
		)
		if a.storyboardSlot < 0 || a.storyboardSlot >= len(sb) {
			a.storyboardSlot = 0
		}
		ui.Row(c).Gap(8).FillWidth().Wrap().Children(func() {
			for i := range sb {
				slot := sb[i]
				stageKey := studio.ImageStageKey(i)
				label := fmt.Sprintf("镜 %d（%s）", i+1, studio.Str(slot["time"]))
				selected := i == a.storyboardSlot
				b := ui.ButtonBase(c.Key("slot-tab-"+stageKey)).Label(label).Padding(6, 10).Radius(8).
					Cursor(ui.CursorPointer).OnClick(func() {
					a.storyboardSlot = i
					a.openPreview(stageKey)
				})
				if selected {
					b.Background(colorAccentSoft)
				} else {
					b.Background(colorSubCard).Border(1, hairline(c))
				}
				b.Children(func() {
					weight := 400
					color := colorText
					if selected {
						weight = 600
						color = colorAccent
					}
					ui.Text(c, label).FontSize(px(c, 13)).FontWeight(weight).TextColor(color).SingleLine()
				})
			}
		})
		i := a.storyboardSlot
		slot := sb[i]
		stageKey := studio.ImageStageKey(i)
		rec := a.project.Record(a.shotID, stageKey)
		slotStatus := a.statuses[a.shotID][stageKey]
		slotAccepted := studio.Bool(studio.Obj(rec["review"])["accepted"])
		imgPath := studio.Str(rec["path"])

		softCard(c.Key("broll-slot-" + stageKey)).Padding(12).Gap(8).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
				tb := ui.ButtonBase(c.Key("thumb-" + stageKey)).Label(fmt.Sprintf("预览镜 %d", i+1)).Radius(8).
					Cursor(ui.CursorPointer).OnClick(func() { a.openPreview(stageKey) })
				tb.Children(func() {
					if bm := a.fileThumb(imgPath); bm != nil {
						ui.Image(c, bm).Size(56, 84).Fit(ui.Cover).Radius(8).Label(fmt.Sprintf("镜 %d 缩略图", i+1))
					} else {
						ui.Box(c).Size(56, 84).Radius(8).Background(colorCard).Border(1, colorBorderStrong).Center().Children(func() {
							ui.Text(c, fmt.Sprintf("镜 %d", i+1)).FontSize(px(c, 13)).TextColor(textMuted(c))
						})
					}
				})
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Text(c, fmt.Sprintf("镜 %d（%s）", i+1, studio.Str(slot["time"]))).FontSize(px(c, 14)).Bold()
						pillText := statusName(slotStatus)
						if slotStatus == "ready" && slotAccepted {
							pillText = "✓ 已确认"
						}
						statusPill(c, pillText, statusKind(slotStatus, slotAccepted))
					})
				})
				if len(sb) > studio.MinStoryboardShots {
					ui.Button(c.Key("del-"+stageKey), "删除此镜").Disabled(a.busy()).OnClick(func() {
						a.removeStoryboardSlot(i)
					})
				}
			})

			ui.Row(c).Gap(8).FillWidth().AlignItems(ui.End).Children(func() {
				ui.Column(c).Width(104).Children(func() {
					a.field(c, slot, "time", "时间码", false)
				})
				ui.Column(c).Grow(1).Children(func() {
					a.field(c, slot, "shot_type", "景别 / 运镜", false)
				})
				if i > 0 {
					ui.Column(c).Width(164).Children(func() {
						tr := providers.NormalizeTransition(studio.Str(slot["transition"]))
						ui.Field(c.Key(fmt.Sprintf("%p:tr:%s", slot, stageKey)), "转场方式", func() {
							if ui.Select(c.Key("tr-"+stageKey), &tr, providers.StoryboardTransitions).FillWidth().Disabled(a.busy()).Changed() {
								slot["transition"] = tr
								a.dirty = true
							}
						}).FillWidth()
					})
				}
			})

			if modelReady || studio.Bool(slot["use_model"]) {
				useModel := studio.Bool(slot["use_model"])
				ui.Row(c).Padding(8, 10).Gap(10).Radius(8).Background(colorCard).Border(1, hairline(c)).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "本镜启用模特佩戴/手部展示（闭唇不说话）").FontSize(px(c, 13)).Grow(1)
					if ui.Switch(c.Key("use-model-"+stageKey), &useModel).Label("启用模特展示").Disabled(a.busy()).Changed() {
						slot["use_model"] = useModel
						a.dirty = true
					}
				})
			}

			a.field(c, slot, "scene", "场景生图描述（不同镜头请保持场景差异）", true)
			a.field(c, slot, "visual", "画面动作 / 运镜细节（人物必须闭唇不说话）", false)
			a.field(c, slot, "sfx", "本镜环境声 / 物理音效", false)

			ui.Row(c).Gap(8).Wrap().Children(func() {
				ui.Button(c.Key("up-"+stageKey), "上传图片").Disabled(a.busy()).OnClick(func() { a.chooseSceneSlot(i) })
				ui.Button(c.Key("prod-"+stageKey), "用商品原图").Disabled(a.busy()).OnClick(func() { a.useProductAsScene(i) })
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
			})

			a.stageActionStrip(c, stageKey, fmt.Sprintf("AI 生成镜 %d 图", i+1), fmt.Sprintf("满意，通过镜 %d ✓", i+1))
		})
	})
}

func (a *app) stepVoiceAndVideo(c *ui.Context) {
	if a.shot == nil {
		return
	}
	broll := a.isBroll()
	card(c).Children(func() {
		voiceTitle := "第 1 步 · 生成本人配音"
		voiceSub := "先生成并试听配音，确认声音像本人、无错读后，再用配音去驱动口播视频"
		voiceGenLabel := "生成本人配音"
		voiceApproveLabel := "声音满意，确认通过 ✓"
		if broll {
			voiceTitle = "第 1 步 · 生成画外音旁白"
			voiceSub = "先生成并试听画外音旁白，确认吐字清晰、时长在 2–15 秒内后，再生成多场景带货视频"
			voiceGenLabel = "生成画外音旁白"
			voiceApproveLabel = "旁白满意，确认通过 ✓"
		}
		sectionHeader(c, iconMic, voiceTitle, voiceSub)
		r := a.project.Record(a.shotID, "audio")
		maxSec := a.project.MaxAudioSeconds()
		if r["seconds"] != nil {
			sec := studio.Num(r["seconds"])
			kind := "success"
			msg := fmt.Sprintf("实际配音 %.2f 秒（符合 2–%.0f 秒要求）", sec, maxSec)
			if sec < 2 || sec > maxSec {
				kind = "warning"
				msg = fmt.Sprintf("实际配音 %.2f 秒 · 须在 2–%.0f 秒内，请修改文案字数后重新配音", sec, maxSec)
			}
			statusPill(c, msg, kind)
		}
		a.stageActionStrip(c, "audio", voiceGenLabel, voiceApproveLabel)
	})

	card(c).Children(func() {
		videoTitle := "第 2 步 · 生成 15 秒数字人视频"
		videoSub := "场景图与配音都确认后，即可生成固定机位普通口播视频"
		videoGenLabel := "生成 15 秒视频"
		videoApproveLabel := "口型自然，通过 ✓"
		if broll {
			videoTitle = "第 2 步 · 生成 15 秒旁白带货视频"
			videoSub = "需 3–4 张分镜图与旁白配音全部确认通过，系统将一次性打包全部场景图并写入转场与声音设计"
			videoGenLabel = "生成 15 秒旁白视频"
			videoApproveLabel = "画面与声音自然，通过 ✓"
		}
		sectionHeader(c, iconVideo, videoTitle, videoSub)
		vp := studio.Str(a.config["video_provider"])
		vModel := studio.Str(studio.Obj(studio.Obj(a.config["videos"])[vp])["model"])
		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if broll {
				approved, total := a.shotApprovedImageCount(a.shotID)
				imgKind := "warning"
				if approved == total && total >= studio.MinStoryboardShots {
					imgKind = "success"
				}
				statusPill(c, fmt.Sprintf("分镜图已通过 %d / %d 张", approved, total), imgKind)
			}
			statusPill(c, fmt.Sprintf("当前视频引擎：%s · %s · %s · %s", providers.VendorLabel(vp), vModel, studio.Str(a.config["resolution"]), studio.Str(a.config["ratio"])), "accent")
			ui.Button(c, "更换模型").Padding(4, 10).OnClick(func() { a.tab = "账号设置" })
		})
		audSec := studio.Num(a.project.Record(a.shotID, "audio")["seconds"])
		if broll {
			const (
				voAudioMixLabel    = "轻混环境声 + 独立清晰旁白（推荐）"
				voAudioNativeLabel = "模型原生画外音（单步出声）"
			)
			voMode := a.project.VoiceoverAudioMode()
			voLabel := voAudioMixLabel
			if voMode == providers.VoiceoverAudioNative {
				voLabel = voAudioNativeLabel
			}
			ui.Row(c).Padding(12).Gap(12).Radius(10).Background(colorSubCard).Border(1, hairline(c)).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Text(c, "声音合成方式").FontSize(px(c, 13)).Bold()
					ui.Text(c, "默认让视频模型只生成物理环境声与极轻配乐，再混入清晰旁白配音（字字清晰不抢音）").FontSize(px(c, 13)).TextColor(textMuted(c))
				})
				if ui.Select(c, &voLabel, []string{voAudioMixLabel, voAudioNativeLabel}).Label("声音合成方式").Width(280).Disabled(a.busy()).Changed() {
					if voLabel == voAudioNativeLabel {
						a.config["voiceover_audio_mode"] = providers.VoiceoverAudioNative
					} else {
						a.config["voiceover_audio_mode"] = providers.VoiceoverAudioMix
					}
					a.dirty = true
				}
			})
			if providers.IsAliyunS2V(vp, vModel) {
				ui.Column(c.Key("s2v-broll-warn")).FillWidth().Padding(12).Gap(8).Radius(10).
					Background(colorDangerSoft).Border(1, ui.Hex("#FECACA")).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, iconAlert).FontSize(px(c, 16)).TextColor(colorDanger)
						ui.Text(c, "阿里 wan2.2-s2v 仅支持单图真人口型，不支持不出镜多图旁白带货，请切换支持多图参考的视频模型：").FontSize(px(c, 12)).FontWeight(600).TextColor(colorDanger).Grow(1)
					})
					ui.Row(c).Gap(8).Wrap().Children(func() {
						ui.Button(c, "切换 MiniMax H3-Lite").Disabled(a.busy()).OnClick(func() {
							a.config["video_provider"] = "minimax"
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
			} else if audSec > 0 {
				targetDur := providers.VideoDuration(providers.Input{Provider: vp, Config: studio.Obj(studio.Obj(a.config["videos"])[vp]), Seconds: audSec})
				_, totalImgs := a.shotApprovedImageCount(a.shotID)
				statusPill(c, fmt.Sprintf("预计生成 %d 秒视频（将严格按时间码 1:1 绑定全部 %d 张分镜图，随旁白 %.1f 秒自适应）", targetDur, totalImgs, audSec), "muted")
			}
		} else {
			if providers.IsAliyunS2V(vp, vModel) {
				statusPill(c, "对口型模式：100% 锁定场景图与原配音（时长和画幅自动跟随素材）", "success")
			} else {
				if audSec > 0 {
					targetDur := providers.VideoDuration(providers.Input{Provider: vp, Config: studio.Obj(studio.Obj(a.config["videos"])[vp]), Seconds: audSec})
					statusPill(c, fmt.Sprintf("预计生成 %d 秒视频（随配音 %.1f 秒自适应，并写入完整台词）", targetDur, audSec), "muted")
				}
				ui.Text(c, "若希望 100% 锁定场景图和原声、零重合成偏移，可点击上方「更换模型」选用阿里 wan2.2-s2v。").FontSize(px(c, 13)).TextColor(textMuted(c))
			}
		}
		a.stageActionStrip(c, "video", videoGenLabel, videoApproveLabel)
	})

	ui.Row(c).FillWidth().Children(func() {
		ui.Button(c, "← 上一步").OnClick(func() {
			if a.save() {
				a.step = 1
			}
		})
		ui.Spacer(c)
		iconButton(c, nil, "下一步：导出成品 MP4 →", true, false, func() {
			if a.save() {
				a.step = 3
			}
		})
	})
}

func (a *app) stepExport(c *ui.Context) {
	readyCount := 0
	for _, s := range a.project.Script {
		id := studio.Str(s["id"])
		if a.statuses[id]["video"] == "ready" && studio.Bool(studio.Obj(a.project.Record(id, "video")["review"])["accepted"]) {
			readyCount++
		}
	}

	card(c).Children(func() {
		exportSub := "把通过审核的数字人视频和你的清晰原声合成为最终可发布的 MP4"
		if a.isBroll() {
			exportSub = "把多场景带货视频与清晰旁白配音合成为最终可发布的 MP4（默认轻混环境声/配乐，避免纯哑音）"
		}
		sectionHeader(c, iconDownload, "导出成品 MP4", exportSub)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			statusPill(c, fmt.Sprintf("全项目 %d / %d 条视频已通过验收", readyCount, len(a.project.Script)), "accent")
			if a.shotID != "" && a.statuses[a.shotID]["export"] == "ready" {
				statusPill(c, "✓ 当前条目已导出", "success")
			}
		})
		output := studio.Obj(a.config["output"])
		const (
			audioTrackAutoLabel  = "自动防偏移（对口型用原配音 / 生成视频保原轨）"
			audioTrackMixLabel   = "旁白 + 轻混原片环境声/配乐（旁白带货推荐）"
			audioTrackVoiceLabel = "强制换回清晰原配音（仅推荐对口型模型）"
			audioTrackVideoLabel = "强制保留视频模型原音轨"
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
		audioTrackDesc := "默认对 MiniMax 等生成式视频保留原轨防口型偏移，对阿里 wan2.2-s2v 自动换回无损原配音"
		if a.isBroll() {
			audioTrackDesc = "旁白带货在「轻混环境声 + 独立旁白」下默认混音输出，原生画外音模式默认保原轨"
		}
		ui.Row(c).Padding(12).Gap(12).Radius(10).Background(colorSubCard).Border(1, hairline(c)).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "导出音轨策略").FontSize(px(c, 13)).Bold()
				ui.Text(c, audioTrackDesc).FontSize(px(c, 13)).TextColor(textMuted(c))
			})
			if ui.Select(c, &audioTrackLabel, audioTrackLabels).Label("导出音轨策略").Width(280).Disabled(a.busy()).Changed() {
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
		})
		ui.Row(c).Gap(8).Wrap().Children(func() {
			iconButton(c, iconDownload, "导出当前视频 (MP4)", true, a.busy() || a.shotID == "", func() { a.export(false) })
			ui.Button(c, "直接保存模型原片").Disabled(a.busy() || a.shotID == "").OnClick(func() { a.export(true) })
		})
	})

	card(c).Children(func() {
		sectionHeader(c, iconSettings, "视频合成组件（FFmpeg）", "用于把清晰克隆配音换回成片中；不随安装包附带，可按需检测或下载")
		if a.ffStatus.Available {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
				statusPill(c, "✓ 已就绪（"+a.ffStatus.Source+"）", "success")
				ui.Text(c, a.ffStatus.Path).FontSize(px(c, 13)).TextColor(textMuted(c)).Grow(1).SingleLine().Ellipsis("…")
				ui.Button(c, "重新检测").Disabled(a.busy()).OnClick(func() {
					a.task(func() error { st := a.ff.Detect(); a.update(func() { a.setFFStatus(st) }); return nil }, nil)
				})
			})
		} else {
			ui.Row(c).FillWidth().Padding(10).Gap(10).Radius(10).Background(colorWarningSoft).Border(1, ui.Hex("#FDE68A")).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconAlert).FontSize(px(c, 16)).TextColor(colorWarning)
				ui.Text(c, "本机未找到 FFmpeg：仍可直接保存模型原片；如需换回你的原声，可点下方按钮下载或选择文件。").FontSize(px(c, 12)).Grow(1)
			})
			ui.Row(c).Gap(8).Wrap().Children(func() {
				iconButton(c, iconDownload, "一键下载合成组件", true, a.busy(), a.downloadFFmpeg)
				ui.Button(c, "选择本机文件").Disabled(a.busy()).OnClick(a.pickFFmpeg)
				ui.Button(c, "重新检测").Disabled(a.busy()).OnClick(func() {
					a.task(func() error { st := a.ff.Detect(); a.update(func() { a.setFFStatus(st) }); return nil }, nil)
				})
				if a.ffCancel != nil {
					ui.Button(c, "取消下载").OnClick(func() { a.ffCancel() })
				}
			})
		}
	})

	ui.Row(c).FillWidth().Children(func() {
		ui.Button(c, "← 上一步").OnClick(func() {
			if a.save() {
				a.step = 2
			}
		})
	})
}

func (a *app) stageActionStrip(c *ui.Context, stage, genLabel, approveLabel string) {
	r := a.project.Record(a.shotID, stage)
	status := a.statuses[a.shotID][stage]
	accepted := studio.Bool(studio.Obj(r["review"])["accepted"])
	pillText := statusName(status)
	if status == "ready" && accepted {
		pillText = "✓ 已确认通过"
	}
	softCard(c.Key("strip-" + stage)).Padding(12).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
			stageTitle := stageNames[stage]
			if a.isBroll() && stage == "image" {
				stageTitle = "分镜图 1"
			}
			ui.Text(c, stageTitle+"状态").FontSize(px(c, 13)).Bold().Grow(1)
			statusPill(c, pillText, statusKind(status, accepted))
		})
		if msg := studio.Str(r["message"]); msg != "" {
			ui.Text(c, msg).FontSize(px(c, 12)).TextColor(textMuted(c))
		}
		if id := studio.Str(r["task_id"]); id != "" && (status == "pending" || status == "uncertain" || status == "download_failed") {
			ui.Text(c, "云端任务号："+id).FontSize(px(c, 13)).TextColor(textMuted(c))
		}
		seen := status == "ready" && a.previewReady(stage, r)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			name := genLabel
			force := false
			if status == "ready" || status == "stale" || status == "invalid" {
				name = "重新生成"
				force = true
			}
			locked := a.busy() || status == "pending" || status == "submitting" || status == "uncertain" || status == "download_failed"
			iconButton(c, iconSparkles, name, status != "ready", locked, func() {
				a.generate(stage, force, false)
			})
			playBtn := "预览"
			if stage == "audio" {
				playBtn = "▶ 试听配音"
			} else if stage == "video" {
				playBtn = "▶ 看视频效果"
			}
			ui.Button(c, playBtn).Disabled(!studio.Exists(studio.Str(r["path"]))).OnClick(func() { a.openPreview(stage) })
			if status == "ready" {
				successButton(c, iconCheck, approveLabel, a.busy() || !seen, func() { a.review(stage, true) })
				ui.Button(c, "先不通过").Disabled(a.busy()).OnClick(func() { a.review(stage, false) })
			}
			if status == "pending" || status == "download_failed" {
				iconButton(c, iconRefresh, "恢复查询／下载", true, a.busy(), func() {
					a.generate(stage, false, true)
				})
			}
		})
		if status == "ready" && !seen {
			ui.Text(c, "先在右侧看清或听清，确认按钮才会亮起。").FontSize(px(c, 13)).TextColor(textMuted(c))
		}
		if status == "uncertain" || status == "submitting" {
			ui.Text(c, "由于网络超时或中断，请先到服务商后台确认是否已经建单，不要直接重提：").FontSize(px(c, 13)).TextColor(colorWarning)
			ui.TextInput(c, a.taskIDPtr(stage)).Label("原任务 ID").Placeholder("如果后台已建单，复制任务 ID 贴到这里").FillWidth().Disabled(a.busy())
			ui.Row(c).Gap(8).Children(func() {
				ui.Button(c, "关联原任务").Disabled(a.busy()).OnClick(func() {
					if e := a.store.Resolve(a.projectID, a.shotID, stage, strings.TrimSpace(*a.taskIDPtr(stage)), false); e != nil {
						a.message = e.Error()
					}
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
		if e != nil || len(paths) == 0 {
			return e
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
