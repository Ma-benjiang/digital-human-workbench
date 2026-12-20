package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

type workspacePosition struct {
	Project, Video string
	Step, Slot     int
}

func (a *app) rememberWorkspace() {
	if a.project == nil {
		return
	}
	pos := workspacePosition{Project: a.projectID, Video: a.shotID, Step: a.step, Slot: a.storyboardSlot}
	if err := studio.Write(filepath.Join(a.store.Dir, "workspace.json"), pos); err != nil {
		a.message = "无法记录上次编辑位置"
	}
}

func (a *app) restoreWorkspace() {
	var pos workspacePosition
	if studio.Read(filepath.Join(a.store.Dir, "workspace.json"), &pos) != nil || pos.Step < 0 || pos.Step > 3 {
		return
	}
	a.projectID, a.shotID, a.step = pos.Project, pos.Video, pos.Step
	if pos.Slot > 0 && pos.Slot < studio.MaxStoryboardShots {
		a.storyboardSlot = pos.Slot
		a.previewStage = studio.ImageStageKey(pos.Slot)
	}
}

// Resume with the earliest unfinished decision for a video. Shared materials
// may be completed later when a creator starts with a script or a local image.
func (a *app) resumeStep() int {
	if a.shot == nil {
		return 1
	}
	for _, stage := range studio.AllShotCheckStages {
		if !stageLocked(a.statuses[a.shotID][stage]) {
			continue
		}
		if index, ok := studio.ImageStageIndex(stage); ok {
			a.storyboardSlot = index
			return 2
		}
		if stage == "audio" {
			return 1
		}
		return 2
	}
	if a.step3Done() || a.videoApproved(a.shotID) {
		return 3
	}
	if a.step1Done() {
		return 2
	}
	if !a.scriptReady() && !a.step0Done() && len(a.project.Script) == 1 && a.statuses[a.shotID]["image"] == "empty" {
		return 0
	}
	return 1
}

type projectSummary struct {
	ref     studio.ProjectRef
	mode    string
	count   int
	image   *ui.Bitmap
	problem string
}

func (a *app) showProjects() {
	a.projectQuery = ""
	a.switchTab("我的项目")
	a.projectLoad++
	loadID := a.projectLoad
	refs := a.refs
	a.projectList = make([]projectSummary, len(refs))
	for i, ref := range refs {
		a.projectList[len(refs)-1-i].ref = ref
	}
	// Show names immediately, even for projects on a slow external drive.
	load := func() {
		for i := range refs {
			if a.ctx.Err() != nil {
				return
			}
			ref := refs[len(refs)-1-i]
			item := projectSummary{ref: ref, mode: "真人口播"}
			p, err := a.store.Load(ref.ID)
			if err != nil {
				item.problem = "无法读取项目，请检查文件夹"
			} else {
				if p.IsVoiceoverBroll() {
					item.mode = "不出镜旁白"
				}
				item.count = len(p.Script)
				path := p.Local(p.Config["product_image"])
				if path == "" {
					path = p.Local(p.Config["avatar"])
				}
				item.image = decodeThumb(path, 160)
			}
			a.update(func() {
				if a.projectLoad == loadID && a.tab == "我的项目" {
					a.projectList[i] = item
				}
			})
		}
	}
	if a.win == nil {
		load()
		return
	}
	go load()
}

func (a *app) startProject() {
	a.modalName = ""
	a.modalMode = providers.ModeTalkingHead
	a.creationError = ""
	a.newModal = true
}

func (a *app) suggestProjectName() string {
	prefix := "口播项目"
	if a.modalMode == providers.ModeVoiceoverBroll {
		prefix = "旁白项目"
	}
	names := map[string]bool{}
	for _, ref := range a.refs {
		names[ref.Name] = true
	}
	return nextName(prefix, names)
}

func nextName(prefix string, used map[string]bool) string {
	for i := len(used) + 1; ; i++ {
		name := fmt.Sprintf("%s %02d", prefix, i)
		if !used[name] {
			return name
		}
	}
}

func (a *app) videoAction() string {
	if a.isBroll() {
		return "新增旁白"
	}
	return "新增口播"
}
func (a *app) startVideo() {
	if a.project == nil || a.busy() {
		return
	}
	a.videoName, a.videoScript, a.creationError = "", "", ""
	a.newVideo = true
}
func (a *app) suggestVideoName() string {
	prefix := "口播"
	if a.isBroll() {
		prefix = "旁白"
	}
	names := map[string]bool{}
	for _, shot := range a.project.Script {
		names[studio.Str(shot["title"])] = true
	}
	return nextName(prefix, names)
}

func (a *app) addShot() {
	if !a.newVideo || a.busy() || a.project == nil {
		return
	}
	if !a.save() {
		a.creationError = a.message
		return
	}
	title := strings.TrimSpace(a.videoName)
	if title == "" {
		title = a.suggestVideoName()
	}
	id := fmt.Sprintf("s%d", time.Now().UnixNano())
	shot := studio.DefaultTalkingHeadShot(id, title)
	if a.isBroll() {
		shot = studio.DefaultBrollShot(id, title)
	}
	if script := strings.TrimSpace(a.videoScript); script != "" {
		shot["t"] = script
	}
	if err := a.store.SaveScene(a.projectID, shot); err != nil {
		a.creationError = a.store.Redact(err)
		return
	}
	a.newVideo = false
	a.switchTab("开始创作")
	a.selectShot(id)
	a.step = 1
	a.previewForStep()
	a.revealStage = "new-draft"
	a.message = "已添加「" + title + "」，可以继续编辑台词和画面"
}

func (a *app) videoModal(c *ui.Context) {
	ui.Modal(c.Key("new-video"), &a.newVideo, func() {
		ui.Column(c).Width(550).Gap(16).Children(func() {
			sectionHeader(c, iconVideo, a.videoAction(), "沿用当前项目的素材和音色。")
			ui.Field(c, "视频名称", func() {
				inputFace(c, ui.TextInput(c, &a.videoName).Placeholder(a.suggestVideoName()).AutoFocus().OnSubmit(a.addShot).FillWidth())
			}).FillWidth()
			ui.Field(c, "台词（可选）", func() {
				inputFace(c, ui.TextArea(c, &a.videoScript).Placeholder("粘贴台词，或创建后再写").FillWidth().Height(px(c, 95)))
			}).FillWidth()
			a.creationFeedback(c)
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Spacer(c)
				quietButton(c, nil, "取消", false, func() { a.newVideo = false })
				iconButton(c, iconArrow, "创建并编辑", true, a.busy(), a.addShot)
			})
		})
	})
}

func (a *app) creationFeedback(c *ui.Context) {
	if a.creationError != "" {
		ui.Text(c, a.creationError).Role(ui.RoleStatus).TextColor(palette(c).danger).MaxLines(2).Tooltip(a.creationError)
	}
}

func (a *app) projectBrowser(c *ui.Context) {
	colors := palette(c)
	ui.Scroll(c.Key("projects")).Grow(1).FillHeight().Padding(34, 36).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Role(ui.RoleMain).FillWidth().MaxWidth(980).Gap(spaceMD).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Wrap().Children(func() {
				ui.Text(c, "我的项目").Role(ui.RoleHeading).Level(1).FontSize(px(c, 28)).FontWeight(600).Grow(1)
				softButton(c, iconFolder, "导入已有项目", a.busy(), a.importProject)
				iconButton(c, iconPlus, "新建项目", true, a.busy(), a.startProject)
			})
			searchField(c, &a.projectQuery, "搜索项目")
			matches := 0
			for _, item := range a.projectList {
				if !matchesQuery(a.projectQuery, item.ref.Name+" "+item.mode) {
					continue
				}
				matches++
				active := a.project != nil && a.projectID == item.ref.ID
				b := ui.ButtonBase(c.Key(item.ref.ID)).FillWidth().Label(item.ref.Name).Gap(spaceLG).Padding(spaceLG, 20).Radius(radiusPanel).AlignItems(ui.Center).Disabled(a.working).OnClick(func() {
					if active {
						a.switchTab("开始创作")
					} else {
						a.selectProject(item.ref.ID)
					}
				})
				if active {
					b.Current(ui.CurrentItem)
				}
				if c.Preferences().HighContrast {
					b.Border(1, colors.text)
				}
				controlFace(c, b, colors.card, colors.hover)
				b.Children(func() {
					if photo := item.image; photo != nil {
						ui.Image(c, photo).Size(76, 64).Fit(ui.Cover).Radius(10).Role(ui.RoleNone)
					} else {
						ui.Box(c).Size(76, 64).Radius(radiusInset).Center().Background(colors.subCard).Children(func() { ui.Icon(c, iconFolder).FontSize(26).TextColor(textMuted(c)) })
					}
					ui.Column(c).Grow(1).MinWidth(0).Basis(0).Gap(7).Children(func() {
						ui.Text(c, item.ref.Name).FontSize(px(c, 17)).FontWeight(600).MaxLines(2).Tooltip(item.ref.Name)
						meta := fmt.Sprintf("%s · %d 条视频", item.mode, item.count)
						if item.problem != "" {
							meta = item.problem
						} else if item.mode == "" {
							meta = "正在读取项目…"
						}
						ui.Text(c, meta).FontSize(px(c, 14)).TextColor(textMuted(c))
					})
					if active {
						statusPill(c, "继续编辑", "accent")
					}
					ui.Icon(c, iconArrow).FontSize(px(c, 18)).TextColor(textMuted(c))
				})
			}
			if matches == 0 {
				ui.Text(c, "没有匹配的项目").TextColor(textMuted(c)).AlignSelf(ui.Center)
			}
		})
	})
}
func matchesQuery(query, text string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(query)))
}
func searchField(c *ui.Context, query *string, label string) {
	colors := palette(c)
	ui.Row(c).Padding(5, 12).Gap(8).Radius(10).Border(1, inputEdge(c)).Background(colors.card).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Icon(c, iconSearch).FontSize(px(c, 18)).TextColor(textMuted(c))
		ui.TextInput(c, query).Background(colors.card).Border(0, ui.Transparent).Placeholder(label).Label(label).Grow(1).Padding(7, 6)
		if *query != "" {
			ui.ButtonBase(c).Size(32, 32).Center().Label("清空搜索").Tooltip("清空搜索").OnClick(func() { *query = "" }).Children(func() { ui.Icon(c, iconClose).FontSize(16) })
		}
	})
}
