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

var vendorDescs = map[string]string{
	"DASHSCOPE_API_KEY":  "统一管通义千问文案、Qwen 场景生图、阿里声音复刻和 wan2.2-s2v 对口型 / Wan 3.0 视频",
	"MINIMAX_API_KEY":    "统一管 MiniMax 文案、image-01 生图、语音复刻和 H3 Lite / H3 视频",
	"VOLCENGINE_API_KEY": "统一管豆包文案、Seedream 生图、火山语音复刻和 Seedance 视频",
}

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

func (a *app) comboLine() string {
	if a.config == nil {
		return "还没有模型组合"
	}
	pair := func(label, key string) string {
		return label + " " + providers.VendorLabel(studio.Str(a.config[key]))
	}
	return pair("文案", "text_provider") + " · " + pair("生图", "image_provider") + " · " + pair("配音", "voice_provider") + " · " + pair("视频", "video_provider")
}

func (a *app) modelComboField(c *ui.Context, m studio.M, key, label, vendor, stage string) {
	v := studio.Str(m[key])
	options := a.store.ModelOptions(a.modelCache, vendor, stage, v, a.showAllModels)
	ui.Field(c.Key(fmt.Sprintf("model-%p-%s-%s", m, vendor, stage)), label, func() {
		cb := ui.ComboboxBase(c, &v)
		cb.Input.FillWidth().Padding(6, 10).Radius(10).Background(colorSubCard).Border(1, colorBorderStrong).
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
			panel.Padding(4).Radius(10).Background(colorCard).Border(1, hairline(c)).
				Shadow(0, 6, 20, 0, ui.RGBA(15, 23, 42, 0.14))
			ui.Scroll(c).MaxHeight(240).FillWidth().Children(func() {
				for _, opt := range shown {
					item := cb.Item(opt).FillWidth().Padding(7, 10).Radius(8)
					if item.Highlighted() {
						item.Background(colorAccentSoft).TextColor(colorAccent)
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
	ui.Field(c.Key(fmt.Sprintf("vendor-%p-%s", m, key)), label, func() {
		changed = ui.Select(c, &selectedLabel, labels).FillWidth().Disabled(a.busy()).Changed()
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
	case "budget":
		a.config["text_provider"] = "aliyun"
		a.config["image_provider"] = "aliyun"
		a.config["voice_provider"] = "aliyun"
		a.config["video_provider"] = "minimax"
		a.config["ratio"] = "9:16"
		a.config["resolution"] = "768P"
		studio.Obj(studio.Obj(a.config["videos"])["minimax"])["model"] = "MiniMax-H3-Lite"
		a.message = "已选「高性价比套餐」：阿里文案/生图/配音 + MiniMax H3 Lite 768P 视频"
	case "aliyun":
		a.config["text_provider"] = "aliyun"
		a.config["image_provider"] = "aliyun"
		a.config["voice_provider"] = "aliyun"
		a.config["video_provider"] = "aliyun"
		a.config["ratio"] = "9:16"
		a.config["resolution"] = "720P"
		studio.Obj(studio.Obj(a.config["videos"])["aliyun"])["model"] = "wan2.2-s2v"
		a.message = "已选「只用阿里一个 Key」：阿里文案/生图/配音 + wan2.2-s2v 音频驱动对口型（720P，锁定原图原声）"
	case "minimax":
		a.config["text_provider"] = "minimax"
		a.config["image_provider"] = "minimax"
		a.config["voice_provider"] = "minimax"
		a.config["video_provider"] = "minimax"
		a.config["ratio"] = "9:16"
		a.config["resolution"] = "768P"
		studio.Obj(studio.Obj(a.config["videos"])["minimax"])["model"] = "MiniMax-H3-Lite"
		a.message = "已选「全套 MiniMax」：全部 4 步均使用 MiniMax"
	}
	a.dirty = true
}

func (a *app) settings(c *ui.Context) {
	ui.Scroll(c.Key("settings-view")).Grow(1).FillHeight().Padding(24).Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, "账号设置").FontSize(px(c, 28)).FontWeight(600).LineHeight(1.15)
			ui.Text(c, "三家就够了：阿里百炼、MiniMax、字节火山引擎。每家一个 Key，保存后会自己查出能用的模型。").FontSize(px(c, 15)).FontWeight(400).TextColor(textMuted(c)).LineHeight(1.47)
		})

		card(c).Children(func() {
			sectionHeader(c, iconKey, "第 1 步 · 填写服务商 API Key", "用哪家的模型就填哪家的 Key；每家只需要填 1 个")
			for i, key := range studio.KeyNames {
				configured := a.store.HasKey(key)
				vendor := keyVendorMap[key]
				vm, hasCache := a.modelCache[vendor]
				loading := a.modelLoading[vendor]
				softCard(c.Key("key-card-" + key)).Padding(12).Gap(8).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
						ui.Text(c, studio.KeyLabels[i]).FontSize(px(c, 14)).Bold()
						if configured {
							statusPill(c, "已配置 ✓", "success")
						} else {
							statusPill(c, "未配置", "muted")
						}
						if loading {
							statusPill(c, "查询模型中…", "accent")
						} else if hasCache && len(vm.Models) > 0 {
							statusPill(c, fmt.Sprintf("已查到 %d 个模型", len(vm.Models)), "success")
						} else if hasCache && vm.Error != "" {
							statusPill(c, "模型查询失败", "warning")
						}
						ui.Spacer(c)
						ui.Text(c, key).FontSize(px(c, 13)).TextColor(textMuted(c))
					})
					ui.Text(c, vendorDescs[key]).FontSize(px(c, 12)).TextColor(textMuted(c))
					ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
						value := a.keys[key]
						if ui.TextInput(c, &value).Password().Placeholder("粘贴 " + studio.KeyLabels[i] + " 的 API Key").Label(studio.KeyLabels[i] + " API Key").Grow(1).Disabled(a.busy()).Changed() {
							a.keys[key] = value
						}
						iconButton(c, iconCheck, "保存密钥", true, a.busy() || value == "", func() {
							v := a.keys[key]
							a.task(func() error { return a.store.SaveKey(key, v) }, func() {
								a.keys[key] = ""
								a.message = studio.KeyLabels[i] + " API Key 已保存，正在查询可用模型…"
								a.refreshVendorModels(vendor, false)
							})
						})
						ui.Button(c, "刷新模型").Disabled(a.busy() || !configured || loading).OnClick(func() {
							a.refreshVendorModels(vendor, false)
						})
						dangerButton(c, "清空", a.busy() || !configured, func() {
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
								a.message = "已删除 " + label + " API Key"
							})
						})
					})
				})
			}
		})

		card(c).Children(func() {
			sectionHeader(c, iconSparkles, "第 2 步 · 模型组合", "点套餐一次换好四项。下面也可以单独改，输入框里能直接搜模型名。")
			ui.Text(c, "当前："+a.comboLine()).FontSize(px(c, 13)).FontWeight(600).MaxLines(2)
			ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).FillWidth().Children(func() {
				softButton(c, iconSparkles, "高性价比套餐（推荐）", a.busy(), func() { a.applyBundlePreset("budget") })
				ui.Button(c, "只用阿里一个 Key").Disabled(a.busy()).OnClick(func() { a.applyBundlePreset("aliyun") })
				ui.Button(c, "全套 MiniMax").Disabled(a.busy()).OnClick(func() { a.applyBundlePreset("minimax") })
				ui.Spacer(c)
				softButton(c, iconRefresh, "刷新可用模型", a.busy(), a.refreshAllConfiguredModels)
			})
			ui.Checkbox(c, &a.showAllModels, "显示全部模型（不过滤类型，包含账号下查到的全部型号）")
			ui.Divider(c)

			// Row 1: 文案
			ui.Row(c).Gap(10).FillWidth().Children(func() {
				ui.Column(c).Grow(1).Children(func() {
					a.vendorSelect(c, a.config, "text_provider", "写文案厂商")
				})
				tp := studio.Str(a.config["text_provider"])
				textCfg := studio.Obj(studio.Obj(a.config["texts"])[tp])
				ui.Column(c).Grow(1).Children(func() {
					a.modelComboField(c, textCfg, "model", "文案模型", tp, "text")
				})
			})

			// Row 2: 场景图
			ui.Row(c).Gap(10).FillWidth().Children(func() {
				ui.Column(c).Grow(1).Children(func() {
					a.vendorSelect(c, a.config, "image_provider", "生场景图厂商")
				})
				ip := studio.Str(a.config["image_provider"])
				imgCfg := studio.Obj(studio.Obj(a.config["images"])[ip])
				ui.Column(c).Grow(1).Children(func() {
					a.modelComboField(c, imgCfg, "model", "生图模型", ip, "image")
				})
			})

			// Row 3: 克隆配音
			ui.Row(c).Gap(10).FillWidth().Children(func() {
				ui.Column(c).Grow(1).Children(func() {
					a.vendorSelect(c, a.config, "voice_provider", "克隆配音厂商")
				})
				vp := studio.Str(a.config["voice_provider"])
				voiceCfg := studio.Obj(studio.Obj(a.config["voices"])[vp])
				ui.Column(c).Grow(1).Children(func() {
					a.modelComboField(c, voiceCfg, "model", "配音模型", vp, "voice")
				})
			})

			vp := studio.Str(a.config["voice_provider"])
			voiceCfg := studio.Obj(studio.Obj(a.config["voices"])[vp])
			softCard(c.Key("voice-id-box")).Padding(12).Gap(8).Children(func() {
				if vp == "volcengine" {
					a.field(c, voiceCfg, "speaker_id", "火山声音复刻 speaker_id（或填 custom_speaker_id）", false)
					a.field(c, voiceCfg, "custom_speaker_id", "后付费自定义音色名（可选）", false)
					ui.Text(c, "提示：如果火山控制台将语音技术与方舟分成两套密钥，可改用阿里百炼或 MiniMax 配音。").FontSize(px(c, 13)).TextColor(textMuted(c))
				} else {
					a.field(c, voiceCfg, "voice_id", "已有音色 ID（若没有，上传参考录音后点下方按钮创建）", false)
				}
				if a.project != nil {
					v := studio.Obj(studio.Obj(a.project.State["voices"])[a.project.VoiceKey()])
					if studio.Str(v["voice_id"]) != "" {
						statusPill(c, "本工程已记录音色："+studio.Str(v["voice_id"]), "success")
					}
					r := a.project.StageRecord("project", "enroll")
					ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Text(c, "音色克隆状态："+statusName(studio.Str(r["status"]))).FontSize(px(c, 12)).TextColor(textMuted(c))
						ui.Button(c, "用参考录音创建音色").Disabled(a.busy() || r["status"] == "uncertain" || r["status"] == "pending").OnClick(func() { a.generate("enroll", false, false) })
						if r["status"] == "pending" {
							ui.Button(c, "恢复音色查询").Disabled(a.busy()).OnClick(func() { a.generate("enroll", false, true) })
						}
					})
					if r["status"] == "uncertain" {
						ui.Text(c, "音色提交结果待确认：请在控制台核实，填写音色 ID 后关联或解除锁定。").FontSize(px(c, 12)).TextColor(colorWarning)
						ui.TextInput(c, a.taskIDPtr("enroll")).Label("原音色 ID").FillWidth()
						ui.Row(c).Gap(8).Children(func() {
							ui.Button(c, "关联原音色 ID").Disabled(a.busy()).OnClick(func() {
								if e := a.store.Resolve(a.projectID, "project", "enroll", strings.TrimSpace(*a.taskIDPtr("enroll")), false); e != nil {
									a.message = e.Error()
								}
								a.refresh()
							})
							ui.Button(c, "已核实后解锁").Disabled(a.busy()).OnClick(func() { a.unlockProject("enroll") })
						})
					}
				}
			})

			// Row 4: 15秒视频
			ui.Row(c).Gap(10).FillWidth().Children(func() {
				ui.Column(c).Grow(1).Children(func() {
					if _, changed := a.vendorSelect(c, a.config, "video_provider", "15秒视频厂商"); changed {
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
			if vdp == "minimax" {
				ui.Text(c, "MiniMax H3 为音画同出模型：已自动将完整台词写入提示词并按配音时长匹配秒数（4–15 秒）；若需 100% 锁定原图原声，建议改用阿里 wan2.2-s2v。").FontSize(px(c, 13)).TextColor(textMuted(c))
			} else if providers.IsAliyunS2V(vdp, curModel) {
				ui.Text(c, "阿里百炼 wan2.2-s2v 为音频驱动数字人口型模型：100% 锁定场景图并保留原配音，画幅与时长自动跟随素材（支持 480P / 720P，配音须 2–20 秒）。").FontSize(px(c, 13)).TextColor(textMuted(c))
			} else if vdp == "aliyun" {
				ui.Text(c, "Wan 3.0 为音画同出模型（已写入完整台词并随配音自适应时长）；如需 100% 锁定场景图和原配音不改词，建议改选 wan2.2-s2v。").FontSize(px(c, 13)).TextColor(textMuted(c))
			}
		})

		card(c).Children(func() {
			ui.Collapsible(c, "高级设置（接口地址、自定义模型名、费用估算、本地工具）", &a.showAdvanced, func() {
				ui.Column(c).Padding(12, 0, 0, 0).Gap(12).FillWidth().Children(func() {
					tp := studio.Str(a.config["text_provider"])
					textCfg := studio.Obj(studio.Obj(a.config["texts"])[tp])
					ip := studio.Str(a.config["image_provider"])
					imgCfg := studio.Obj(studio.Obj(a.config["images"])[ip])
					vp := studio.Str(a.config["voice_provider"])
					voiceCfg := studio.Obj(studio.Obj(a.config["voices"])[vp])
					vdp := studio.Str(a.config["video_provider"])
					videoCfg := studio.Obj(studio.Obj(a.config["videos"])[vdp])

					ui.Text(c, "接口地址与自定义模型名（如火山方舟推理接入点 ep-xxxx）").Bold()
					a.profileFields(c, textCfg, "文案")
					a.profileFields(c, imgCfg, "场景图")
					if ip == "minimax" {
						a.field(c, imgCfg, "aspect_ratio", "MiniMax 生图比例（如 9:16）", false)
					} else {
						a.field(c, imgCfg, "size", "生图像素尺寸（如 720*1280 或 1440x2560）", false)
					}
					a.profileFields(c, voiceCfg, "配音")
					a.profileFields(c, videoCfg, "视频")

					ui.Divider(c)
					ui.Text(c, "费用估算（可选，留空生成前提示「费用未知」）").Bold()
					rates := studio.Obj(a.config["rates"])
					for _, stage := range []string{"text", "image", "audio", "video"} {
						a.field(c.Key("rate-"+stage), rates, stage, stageNames[stage]+"单条预估价格（元）", false)
					}

					if a.project != nil {
						r := a.project.StageRecord("project", "text")
						if studio.Str(r["path"]) != "" || r["status"] == "uncertain" {
							ui.Divider(c)
							ui.Row(c).Gap(8).Wrap().Children(func() {
								if studio.Str(r["path"]) != "" {
									ui.Button(c, "查看模型生成文案原文").OnClick(func() { _ = mygo.Shell.OpenPath(studio.Str(r["path"])) })
								}
								if r["status"] == "uncertain" {
									ui.Button(c, "核实文案任务后解锁").Disabled(a.busy()).OnClick(func() { a.unlockProject("text") })
								}
							})
						}
					}

					ui.Divider(c)
					ui.Text(c, "本地工具与工程库").Bold()
					if a.ffStatus.Available {
						ui.Text(c, "FFmpeg 已就绪（"+a.ffStatus.Source+"）："+a.ffStatus.Path).FontSize(px(c, 12)).TextColor(colorSuccess)
					} else {
						ui.Text(c, "未找到可运行的 FFmpeg（用于把清晰配音合成进成片）").FontSize(px(c, 12)).TextColor(textMuted(c))
					}
					ui.Row(c).Gap(8).Wrap().Children(func() {
						ui.Button(c, "重新检测 FFmpeg").Disabled(a.busy()).OnClick(func() {
							a.task(func() error { st := a.ff.Detect(); a.update(func() { a.setFFStatus(st) }); return nil }, nil)
						})
						ui.Button(c, "下载 FFmpeg").Disabled(a.busy() || a.ffStatus.Available).OnClick(a.downloadFFmpeg)
						ui.Button(c, "选择本机 FFmpeg").Disabled(a.busy()).OnClick(a.pickFFmpeg)
						if a.ffCancel != nil {
							ui.Button(c, "取消下载").OnClick(func() { a.ffCancel() })
						}
						ui.Button(c, "打开本地工程文件夹").OnClick(func() { _ = mygo.Shell.OpenPath(a.store.Dir) })
					})
					ui.Text(c, "工程库位置："+a.store.Dir).FontSize(px(c, 13)).TextColor(textMuted(c))
					ui.Text(c, "升级保护：数据目录与系统密钥均固定绑定应用标识，后续改名或升级会自动保留工程并先备份配置。").FontSize(px(c, 13)).TextColor(textMuted(c))
				})
			})
		})

		ui.Row(c).Gap(12).Children(func() {
			iconButton(c, iconCheck, "保存到当前项目", true, a.busy() || a.project == nil, func() { a.save() })
			ui.Button(c, "设为以后新项目的默认配置").Disabled(a.busy()).OnClick(func() {
				if e := a.store.SaveDefaults(studio.Clone(a.config)); e != nil {
					a.message = e.Error()
				} else {
					a.message = "以后新建项目都会默认使用这套组合"
				}
			})
		})
	})
}

func (a *app) profileFields(c *ui.Context, m studio.M, prefix string) {
	a.field(c, m, "base_url", prefix+"接口地址 (Base URL)", false)
	a.field(c, m, "model", prefix+"模型型号 (Model ID)", false)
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

func (a *app) taskView(c *ui.Context) {
	ui.Scroll(c.Key("tasks-view")).Grow(1).FillHeight().Padding(24).Gap(14).Children(func() {
		ui.Row(c).Gap(16).AlignItems(ui.Center).FillWidth().Children(func() {
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Text(c, "任务记录").FontSize(px(c, 28)).FontWeight(600).LineHeight(1.15)
				ui.Text(c, "这里只记已经提交过的任务。重新打开软件会接着查，不会再扣一次费。").FontSize(px(c, 15)).FontWeight(400).TextColor(textMuted(c)).LineHeight(1.47)
				ui.Text(c, "暂停只停下这台电脑上的等待。云端任务可能仍在进行，费用以供应商账单为准。").FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.45)
			})
			ui.Button(c, "暂停本机等待").Disabled(!a.store.Busy()).OnClick(a.engine.Pause)
		})
		for i := len(a.jobs) - 1; i >= 0; i-- {
			job := a.jobs[i]
			card(c.Key(job.ID)).Padding(16).Gap(8).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).FillWidth().Children(func() {
					ui.Text(c, stageNames[job.Stage]).FontSize(px(c, 15)).Bold()
					statusPill(c, statusName(job.Status), statusKind(job.Status, job.Status == "completed"))
					ui.Spacer(c)
					ui.Text(c, job.Started.Local().Format("01-02 15:04:05")).FontSize(px(c, 12)).TextColor(textMuted(c))
				})
				if job.Message != "" {
					ui.Text(c, job.Message).FontSize(px(c, 13)).TextColor(textMuted(c))
				}
				ui.Row(c).Gap(8).Children(func() {
					ui.Button(c, "回到对应项目").Disabled(a.working).OnClick(func() { a.selectProject(job.Project); a.tab = "开始创作" })
					if job.Status == "queued" || job.Status == "interrupted" {
						iconButton(c, iconRefresh, "继续未完成任务", true, a.busy(), func() { a.continueJob(job) })
					}
				})
			})
		}
		if len(a.jobs) == 0 {
			card(c).Center().Padding(36).Gap(8).Children(func() {
				ui.Icon(c, iconList).FontSize(px(c, 26)).TextColor(textMuted(c))
				ui.Text(c, "还没有任务记录").FontSize(px(c, 15)).Bold()
				ui.Text(c, "在「开始创作」生成文案、场景图、配音或视频后，进度和记录会显示在这里。").FontSize(px(c, 13)).TextColor(textMuted(c))
			})
		}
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
	p, err := a.store.Load(job.Project)
	if err != nil {
		a.message = err.Error()
		return
	}
	estStage := job.Stage
	estIDs := ids
	if estStage == "storyboard_images" {
		estStage = "image"
		n := 0
		for _, id := range ids {
			if sh, err := p.Find(id); err == nil {
				for i := range p.ShotStoryboard(sh) {
					if p.DisplayStatus(sh, studio.ImageStageKey(i)) != "ready" {
						n++
					}
				}
			}
		}
		if n > 0 {
			estIDs = make([]string, n)
		}
	}
	estimate := p.Estimate(estStage, estIDs)
	started := false
	a.task(func() error {
		r, e := mygo.Dialog.Message(mygo.MessageOptions{Parent: a.win, Type: mygo.MessageQuestion, Message: "继续未完成任务？", Detail: estimate + "。使用工程当前配置，已完成的产物将跳过。", Buttons: []string{"取消", "生成"}, CancelButton: 0})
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
