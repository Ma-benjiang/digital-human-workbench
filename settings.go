package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

var keyVendorMap = map[string]string{
	"DASHSCOPE_API_KEY":  "aliyun",
	"MINIMAX_API_KEY":    "minimax",
	"VOLCENGINE_API_KEY": "volcengine",
}

func filterModelOptions(options []string, query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return options
	}
	var starts, contains []string
	for _, o := range options {
		l := strings.ToLower(o)
		if strings.HasPrefix(l, q) {
			starts = append(starts, o)
		} else if strings.Contains(l, q) {
			contains = append(contains, o)
		}
	}
	return append(starts, contains...)
}

func (a *app) modelComboField(c *ui.Context, m studio.M, key, label, vendor, stage string) {
	colors := palette(c)
	v := studio.Str(m[key])
	options := a.store.ModelOptions(a.modelCache, vendor, stage, v, a.showAllModels)
	ui.Field(c.Key("model-"+a.projectID+"-"+vendor+"-"+stage), label, func() {
		cb := ui.ComboboxBase(c, &v)
		cb.Input.FillWidth().Padding(9, 12).Radius(9).Background(colors.rail).Border(1, inputEdge(c)).
			Placeholder("点此选择或直接输入模型名").Label(label).Disabled(a.busy())
		if cb.Input.Changed() {
			m[key] = v
			a.dirty = true
		}
		shown := options
		if cb.Filtering() {
			shown = filterModelOptions(options, v)
		}
		cb.Popup(func(panel ui.Element) {
			panel.Padding(4).Radius(10).Background(colors.card).Border(1, hairline(c)).
				Shadow(0, 6, 20, 0, ui.RGBA(15, 23, 42, 0.14))
			ui.Scroll(c).MaxHeight(240).FillWidth().Children(func() {
				for _, opt := range shown {
					item := cb.Item(opt).FillWidth().Padding(7, 10).Radius(8)
					if item.Highlighted() {
						item.Background(colors.accentSoft).TextColor(colors.accent)
					}
					item.Children(func() {
						ui.Text(c, opt).FontSize(px(c, 13)).SingleLine().Ellipsis("…")
					})
				}
				if len(shown) == 0 {
					ui.Text(c, "无匹配预置模型，可直接保留你输入的名称").FontSize(px(c, 12)).TextColor(textMuted(c)).Padding(8, 10)
				}
			})
		})
		if chosen, ok := cb.Chosen(); ok {
			m[key] = chosen
			a.dirty = true
		}
	}).FillWidth()
}

func (a *app) vendorSelect(c *ui.Context, m studio.M, key, label string) (string, bool) {
	labels := make([]string, len(providers.SupportedVendors))
	for i, v := range providers.SupportedVendors {
		labels[i] = providers.VendorLabel(v)
	}
	currentCode := studio.Str(m[key])
	selectedLabel := providers.VendorLabel(currentCode)
	changed := false
	ui.Field(c.Key("vendor-"+a.projectID+"-"+key), label, func() {
		changed = ui.Select(c, &selectedLabel, labels).FillWidth().Border(1, inputEdge(c)).Padding(9, 12).Disabled(a.busy()).Changed()
		if changed {
			for _, v := range providers.SupportedVendors {
				if providers.VendorLabel(v) == selectedLabel {
					m[key] = v
					currentCode = v
					a.dirty = true
					break
				}
			}
		}
	}).FillWidth()
	return currentCode, changed
}

func (a *app) applyBundlePreset(name string) {
	if a.config == nil {
		a.config = studio.DefaultConfig()
	}
	switch name {
	case "mixed":
		a.config["text_provider"] = "aliyun"
		a.config["image_provider"] = "aliyun"
		a.config["voice_provider"] = "aliyun"
		a.config["video_provider"] = "minimax"
		a.config["ratio"] = "9:16"
		a.config["resolution"] = "768P"
		studio.Obj(studio.Obj(a.config["videos"])["minimax"])["model"] = "MiniMax-H3-Lite"
		a.message = "已选阿里百炼制作素材，MiniMax 生成视频"
	case "aliyun":
		a.config["text_provider"] = "aliyun"
		a.config["image_provider"] = "aliyun"
		a.config["voice_provider"] = "aliyun"
		a.config["video_provider"] = "aliyun"
		a.config["ratio"] = "9:16"
		a.config["resolution"] = "720P"
		model := "wan2.2-s2v"
		if a.isBroll() {
			model = "wan3.0-video"
		}
		studio.Obj(studio.Obj(a.config["videos"])["aliyun"])["model"] = model
		a.message = "已选阿里百炼，视频模型为 " + model
	case "minimax":
		a.config["text_provider"] = "minimax"
		a.config["image_provider"] = "minimax"
		a.config["voice_provider"] = "minimax"
		a.config["video_provider"] = "minimax"
		a.config["ratio"] = "9:16"
		a.config["resolution"] = "768P"
		studio.Obj(studio.Obj(a.config["videos"])["minimax"])["model"] = "MiniMax-H3-Lite"
		a.message = "文案、场景图、声音和视频均使用 MiniMax"
	}
	a.dirty = true
}

func (a *app) settings(c *ui.Context) {
	colors := palette(c)
	ui.Scroll(c.Key("settings-view")).Grow(1).FillHeight().Padding(28, 32).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Role(ui.RoleMain).FillWidth().MaxWidth(990).Gap(20).Children(func() {
			ui.Column(c).Gap(7).Children(func() {
				ui.Text(c, "账号设置").Role(ui.RoleHeading).Level(1).FontSize(px(c, 28)).FontWeight(600).LineHeight(1.15)
				scope := "此处的模型设置用于新项目。"
				if a.project != nil {
					scope = "模型设置用于「" + a.project.Ref.Name + "」。"
				}
				ui.Text(c, scope+"所有项目共用的密钥保存在系统密钥库。").FontSize(px(c, 15)).TextColor(textMuted(c)).LineHeight(1.47)
			})

			card(c).Children(func() {
				sectionHeader(c, iconKey, "服务商 API Key", "仅需配置所选服务商。保存后自动查询模型。")
				for i, key := range studio.KeyNames {
					configured := a.store.HasKey(key)
					vendor := keyVendorMap[key]
					vm, hasCache := a.modelCache[vendor]
					loading := a.modelLoading[vendor]
					if i > 0 {
						ui.Box(c).Height(1).FillWidth().Background(hairline(c))
					}
					keyCard := ui.Column(c.Key("key-card-" + key)).FillWidth().Gap(9)
					a.revealJobStage(keyCard, key)
					keyCard.Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Wrap().Children(func() {
							ui.Text(c, studio.KeyLabels[i]).FontSize(px(c, 14)).Bold()
							if configured {
								statusPill(c, "已配置", "success")
							}
							if loading {
								statusPill(c, "查询模型中…", "accent")
							} else if configured && hasCache && len(vm.Models) > 0 {
								statusPill(c, fmt.Sprintf("已查到 %d 个模型", len(vm.Models)), "success")
							} else if configured && hasCache && vm.Error != "" {
								statusPill(c, "模型查询失败", "warning")
							}
							var uses []string
							for _, use := range []struct{ key, label string }{{"text_provider", "文案"}, {"image_provider", "场景图"}, {"voice_provider", "配音"}, {"video_provider", "视频"}} {
								if a.config[use.key] == vendor {
									uses = append(uses, use.label)
								}
							}
							if len(uses) > 0 {
								ui.Text(c, strings.Join(uses, " · ")).FontSize(px(c, 13)).TextColor(colors.accent)
							}
						})
						row := ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth()
						if c.Preferences().TextScale > 1.4 {
							row.Column().AlignItems(ui.Stretch)
						}
						row.Children(func() {
							value := a.keys[key]
							placeholder := "粘贴 " + studio.KeyLabels[i] + " 的 API Key"
							if configured {
								placeholder = "已保存，粘贴新密钥可替换"
							}
							field := ui.TextInput(c, &value).Password().Padding(10, 12).Radius(9).Border(1, inputEdge(c)).Background(colors.rail).Placeholder(placeholder).Label(studio.KeyLabels[i] + " API Key").Disabled(a.busy() || loading)
							if c.Preferences().TextScale <= 1.4 {
								field.Grow(1)
							} else {
								field.FillWidth()
							}
							if field.Changed() {
								a.keys[key] = value
							}
							ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
								hasValue := strings.TrimSpace(value) != ""
								iconButton(c, iconCheck, "保存密钥", hasValue, a.busy() || loading || !hasValue, func() {
									v := a.keys[key]
									a.task(func() error { return a.store.SaveKey(key, v) }, func() {
										a.keys[key] = ""
										a.message = studio.KeyLabels[i] + " API Key 已保存，正在查询可用模型…"
										a.refreshVendorModels(vendor)
									})
								}).Description(studio.KeyLabels[i])
								if !configured {
									return
								}
								ui.Button(c, "刷新模型").Description(studio.KeyLabels[i]).Disabled(a.busy() || loading).OnClick(func() { a.refreshVendorModels(vendor) })
								dangerButton(c, "清空", a.busy() || loading, func() {
									label := studio.KeyLabels[i]
									keyName := key
									deleted := false
									a.task(func() error {
										r, e := mygo.Dialog.Message(mygo.MessageOptions{
											Parent:       a.win,
											Type:         mygo.MessageWarning,
											Message:      "清空" + label + "的 API Key？",
											Detail:       "清空后要重新粘贴才能继续用这家服务。已经做好的工程不会被删除。",
											Buttons:      []string{"取消", "清空密钥"},
											CancelButton: 0,
										})
										if e != nil || r.Button != 1 {
											return e
										}
										if e = a.store.DeleteKey(keyName); e != nil {
											return e
										}
										deleted = true
										return nil
									}, func() {
										if !deleted {
											a.message = "已取消"
											return
										}
										a.keys[keyName] = ""
										a.message = "已删除 " + label + " API Key"
									})
								}).Description(studio.KeyLabels[i] + " API Key")
							})
						})
					})
				}
			})

			card(c).Children(func() {
				sectionHeader(c, iconSettings, "模型组合", "可直接输入模型名或接入点 ID。")
				ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Button(c, "阿里百炼 + MiniMax").Disabled(a.busy()).OnClick(func() { a.applyBundlePreset("mixed") })
					ui.Button(c, "仅阿里百炼").Disabled(a.busy()).OnClick(func() { a.applyBundlePreset("aliyun") })
					ui.Button(c, "仅 MiniMax").Disabled(a.busy()).OnClick(func() { a.applyBundlePreset("minimax") })
				})

				ui.Divider(c)

				ui.Row(c).Gap(10).FillWidth().Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						a.vendorSelect(c, a.config, "text_provider", "文案服务商")
					})
					tp := studio.Str(a.config["text_provider"])
					textCfg := studio.Obj(studio.Obj(a.config["texts"])[tp])
					ui.Column(c).Grow(1).Children(func() {
						a.modelComboField(c, textCfg, "model", "文案模型", tp, "text")
					})
				})

				ui.Row(c).Gap(10).FillWidth().Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						a.vendorSelect(c, a.config, "image_provider", "场景图服务商")
					})
					ip := studio.Str(a.config["image_provider"])
					imgCfg := studio.Obj(studio.Obj(a.config["images"])[ip])
					ui.Column(c).Grow(1).Children(func() {
						a.modelComboField(c, imgCfg, "model", "生图模型", ip, "image")
					})
				})

				ui.Row(c).Gap(10).FillWidth().Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						a.vendorSelect(c, a.config, "voice_provider", "配音服务商")
					})
					vp := studio.Str(a.config["voice_provider"])
					voiceCfg := studio.Obj(studio.Obj(a.config["voices"])[vp])
					ui.Column(c).Grow(1).Children(func() {
						a.modelComboField(c, voiceCfg, "model", "配音模型", vp, "voice")
					})
				})

				vp := studio.Str(a.config["voice_provider"])
				voiceCfg := studio.Obj(studio.Obj(a.config["voices"])[vp])
				voiceBox := softCard(c.Key("voice-id-box")).Padding(12).Gap(8)
				a.revealJobStage(voiceBox, "enroll")
				voiceBox.Children(func() {
					label := "已有音色 ID（可选）"
					if vp == "minimax" {
						label = "音色 ID（复用已有音色，或为克隆设置新 ID）"
					}
					a.field(c, voiceCfg, "voice_id", label, false)
					if vp == "volcengine" {
						a.field(c, voiceCfg, "speaker_id", "克隆用 speaker_id（自定义时填 custom_speaker_id）", false)
						if voiceCfg["speaker_id"] == "custom_speaker_id" {
							a.field(c, voiceCfg, "custom_speaker_id", "自定义音色名", false)
						}
					}
					if a.project == nil {
						return
					}
					if a.enrolledVoice != "" && a.project.Config["voice_provider"] == vp {
						ui.Text(c, "项目音色 · "+a.enrolledVoice).TextColor(colors.success).FontSize(px(c, 13))
					}
					r := a.project.StageRecord("project", "enroll")
					switch r["status"] {
					case "pending", "download_failed":
						ui.Button(c, "恢复音色查询").Disabled(a.busy()).OnClick(func() { a.generate("enroll", false, true) })
					case "uncertain", "submitting":
						ui.Text(c, "请先到服务商后台核实。已创建音色时，填写原音色 ID 进行关联。").FontSize(px(c, 13)).TextColor(colors.warning)
						id := a.taskIDPtr("enroll")
						ui.TextInput(c, id).Placeholder("原音色 ID").Label("原音色 ID").Disabled(a.busy()).FillWidth()
						ui.Row(c).Gap(8).Wrap().Children(func() {
							ui.Button(c, "关联原音色 ID").Disabled(a.busy() || strings.TrimSpace(*id) == "").OnClick(func() {
								if e := a.store.Resolve(a.projectID, "project", "enroll", strings.TrimSpace(*id), false); e != nil {
									a.message = e.Error()
									return
								}
								delete(a.taskIDs, "enroll")
								a.refresh()
								a.message = "已关联原音色"
							})
							ui.Button(c, "已核实后解锁").Disabled(a.busy()).OnClick(func() { a.unlockProject("enroll") })
						})
					}
				})

				videoRow := ui.Row(c).Gap(10).FillWidth()
				a.revealJobStage(videoRow, "video-model")
				videoRow.Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						if _, changed := a.vendorSelect(c, a.config, "video_provider", "视频服务商"); changed {
							if studio.Str(a.config["video_provider"]) == "minimax" {
								a.config["resolution"] = "768P"
							} else {
								a.config["resolution"] = "720P"
							}
						}
					})
					vdp := studio.Str(a.config["video_provider"])
					videoCfg := studio.Obj(studio.Obj(a.config["videos"])[vdp])
					ui.Column(c).Grow(1).Children(func() {
						a.modelComboField(c, videoCfg, "model", "视频模型", vdp, "video")
					})
				})
				vdp := studio.Str(a.config["video_provider"])
				videoCfg := studio.Obj(studio.Obj(a.config["videos"])[vdp])
				curModel := studio.Str(videoCfg["model"])
				cap := providers.Describe(vdp, "video", curModel)
				curRes := studio.Str(a.config["resolution"])
				validRes := false
				for _, opt := range cap.Resolutions {
					if opt == curRes {
						validRes = true
						break
					}
				}
				if !validRes && len(cap.Resolutions) > 0 {
					preferred := cap.Resolutions[0]
					target := "720P"
					if vdp == "minimax" {
						target = "768P"
					}
					for _, opt := range cap.Resolutions {
						if opt == target {
							preferred = target
							break
						}
					}
					a.config["resolution"] = preferred
				}
				ui.Row(c).Gap(10).FillWidth().Children(func() {
					ui.Column(c).Grow(1).Children(func() {
						a.selectField(c, a.config, "ratio", "画面比例", []string{"9:16", "16:9", "1:1", "3:4", "4:3"})
					})
					ui.Column(c).Grow(1).Children(func() {
						a.selectField(c, a.config, "resolution", "清晰度", cap.Resolutions)
					})
				})
				if providers.IsAliyunS2V(vdp, curModel) {
					if a.isBroll() {
						ui.Text(c, "分镜视频需要多图模型，请选 Wan 3.0、MiniMax H3 或 Seedance。").TextColor(colors.warning)
					} else {
						ui.Text(c, "口型由 2–20 秒配音驱动，画幅跟随场景图。").TextColor(textMuted(c))
					}
				}
			})

			card(c).Children(func() {
				ui.Collapsible(c, "高级设置", &a.showAdvanced, func() {
					ui.Column(c).Padding(12, 0, 0, 0).Gap(12).FillWidth().Children(func() {
						tp := studio.Str(a.config["text_provider"])
						textCfg := studio.Obj(studio.Obj(a.config["texts"])[tp])
						ip := studio.Str(a.config["image_provider"])
						imgCfg := studio.Obj(studio.Obj(a.config["images"])[ip])
						vp := studio.Str(a.config["voice_provider"])
						voiceCfg := studio.Obj(studio.Obj(a.config["voices"])[vp])
						vdp := studio.Str(a.config["video_provider"])
						videoCfg := studio.Obj(studio.Obj(a.config["videos"])[vdp])

						ui.Checkbox(c, &a.showAllModels, "显示所有类型的模型")
						ui.Text(c, "服务商接口地址").FontWeight(600)
						a.field(c, textCfg, "base_url", "文案接口地址", false)
						a.field(c, imgCfg, "base_url", "场景图接口地址", false)
						if ip == "minimax" {
							a.field(c, imgCfg, "aspect_ratio", "MiniMax 生图比例（如 9:16）", false)
						} else {
							a.field(c, imgCfg, "size", "生图像素尺寸（如 720*1280 或 1440x2560）", false)
						}
						a.field(c, voiceCfg, "base_url", "配音接口地址", false)
						a.field(c, videoCfg, "base_url", "视频接口地址", false)

						if a.project != nil {
							r := a.project.StageRecord("project", "text")
							if path := studio.Str(r["path"]); path != "" {
								ui.Button(c, "查看模型生成文案原文").OnClick(func() {
									if err := mygo.Shell.OpenPath(path); err != nil {
										a.message = "无法打开文案：" + err.Error()
									}
								})
							}
						}

						ui.Divider(c)
						ui.Button(c, "打开本地工程文件夹").OnClick(func() {
							if err := mygo.Shell.OpenPath(a.store.Dir); err != nil {
								a.message = "无法打开项目文件夹：" + err.Error()
							}
						})
						ui.Text(c, "工程库位置："+a.store.Dir).FontSize(px(c, 13)).TextColor(textMuted(c))
					})
				})
			})

			if a.project != nil {
				ui.Button(c, "设为新项目的默认配置").Disabled(a.busy()).OnClick(func() { a.saveDefaults() })
			}
		})
	})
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
	a.revealStage = job.Stage
	switch job.Stage {
	case "enroll":
		a.step = 0
		if st := a.project.StageRecord("project", "enroll")["status"]; st == "uncertain" || st == "submitting" {
			a.tab = "账号设置"
		}
	case "audio", "video":
		a.step = 2
		a.openPreview(job.Stage)
	case "export":
		a.step = 3
		a.openPreview("export")
	default:
		a.step = 1
		stage := job.Stage
		if stage == "storyboard_images" {
			stage = "image"
			for i := range a.ensureShotStoryboard() {
				key := studio.ImageStageKey(i)
				if a.statuses[a.shotID][key] != "ready" {
					stage = key
					break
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

func (a *app) taskView(c *ui.Context) {
	colors := palette(c)
	projects := make(map[string]string, len(a.refs))
	for _, ref := range a.refs {
		projects[ref.ID] = ref.Name
	}
	ui.Scroll(c.Key("tasks-view")).Grow(1).FillHeight().Padding(28, 32).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Role(ui.RoleMain).FillWidth().MaxWidth(990).Gap(16).Children(func() {
			ui.Row(c).Gap(16).AlignItems(ui.Center).FillWidth().Children(func() {
				ui.Column(c).Grow(1).Gap(6).Children(func() {
					ui.Text(c, "任务记录").Role(ui.RoleHeading).Level(1).FontSize(px(c, 28)).FontWeight(600).LineHeight(1.15)
					if a.store.Busy() {
						ui.Text(c, "暂停只停止本机等待，云端任务可能仍在进行并计费。").TextColor(colors.warning)
					}
				})
				if a.store.Busy() && !a.working {
					iconButton(c, iconPause, "暂停本机等待", false, false, a.engine.Pause)
				}
			})
			for i := len(a.jobs) - 1; i >= 0; i-- {
				job := a.jobs[i]
				name, available := projects[job.Project]
				if !available {
					name = "项目已移除"
				} else if len(job.IDs) > 0 && job.Stage != "text" && job.Stage != "enroll" {
					id := job.IDs[0]
					if job.Project == a.projectID && a.project != nil {
						if sh, err := a.project.Find(id); err == nil && studio.Str(sh["title"]) != "" {
							id = studio.Str(sh["title"])
						}
					}
					name += " · " + id
				}
				card(c.Key(job.ID)).Padding(16).Gap(8).Children(func() {
					ui.Text(c, name).FontSize(px(c, 14)).FontWeight(600)
					ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).FillWidth().Children(func() {
						ui.Text(c, stageNames[job.Stage]).FontSize(px(c, 15)).Bold()
						statusPill(c, statusName(job.Status), statusKind(job.Status, job.Status == "completed"))
						ui.Spacer(c)
						if !job.Started.IsZero() {
							ui.Text(c, job.Started.Local().Format("2006-01-02 15:04")).FontFeatures("tnum").FontSize(px(c, 13)).TextColor(textMuted(c))
						}
					})
					if job.Message != "" && job.Message != statusName(job.Status) {
						ui.Text(c, job.Message).FontSize(px(c, 13)).TextColor(textMuted(c))
					}
					ui.Row(c).Gap(8).Wrap().Children(func() {
						ui.Button(c, "回到对应项目").Description(name + " · " + stageNames[job.Stage]).Disabled(a.working || !available).OnClick(func() { a.openJob(job) })
						if available && (job.Status == "queued" || job.Status == "interrupted") {
							iconButton(c, iconRefresh, "继续未完成任务", true, a.busy(), func() { a.continueJob(job) })
						}
					})
				})
			}
			if len(a.jobs) == 0 {
				ui.Column(c).FillWidth().Center().Padding(60, 32).Gap(14).Children(func() {
					ui.Box(c).Size(66, 66).Radius(21).Center().Background(colors.accentSoft).Children(func() { ui.Icon(c, iconHistory).FontSize(30).TextColor(colors.accent) })
					ui.Text(c, "还没有任务记录").FontSize(px(c, 19)).Bold()
					ui.Text(c, "开始生成后，可在这里查看进度、恢复中断的任务。").TextAlign(ui.Center).LineHeight(1.5).FontSize(px(c, 14)).TextColor(textMuted(c))
					iconButton(c, iconStudio, "前往创作", true, false, func() { a.switchTab("开始创作") }).MarginTop(6)
				})
			}
		})
	})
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
