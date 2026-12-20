package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/studio"
)

// Resolve video names once on entry or when an engine update arrives. Search
// and scrolling should not reopen the same project for each history row.
func (a *app) loadHistoryProjects() {
	projects := make(map[string]*studio.Project)
	for _, job := range a.jobs {
		if _, ok := projects[job.Project]; ok {
			continue
		}
		if a.project != nil && job.Project == a.projectID {
			projects[job.Project] = a.project
			continue
		}
		p, _ := a.store.Load(job.Project)
		projects[job.Project] = p
	}
	a.historyRows = make(map[string]historyItem, len(a.jobs))
	for _, job := range a.jobs {
		a.historyRows[job.ID] = describeJob(job, projects[job.Project], a.refs)
	}
}

func (row historyItem) group(status string) string {
	if row.resolved {
		return "已完成"
	}
	switch status {
	case "queued", "running", "pending", "submitting":
		return "进行中"
	case "completed", "ready":
		return "已完成"
	default:
		return "需处理"
	}
}

func (a *app) taskView(c *ui.Context) {
	colors := palette(c)
	ui.Column(c).Grow(1).Basis(0).FillHeight().Padding(28, 32, 0, 32).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Role(ui.RoleMain).FillWidth().FillHeight().MaxWidth(1040).Gap(18).Children(func() {
			ui.Row(c).Gap(14).AlignItems(ui.Center).FillWidth().Wrap().Children(func() {
				ui.Text(c, "任务记录").Role(ui.RoleHeading).Level(1).FontSize(px(c, 28)).FontWeight(600).Grow(1)
				if a.store.Busy() && !a.working {
					iconButton(c, iconPause, "暂停本机等待", false, false, a.engine.Pause)
				}
			})
			if a.store.Busy() {
				ui.Text(c, "暂停后，服务商可能仍在处理并计费。可在对应步骤恢复查询。").TextColor(colors.warning)
			}
			if len(a.jobs) == 0 {
				ui.Column(c).FillWidth().Grow(1).Center().Gap(14).Children(func() {
					ui.Box(c).Size(66, 66).Radius(21).Center().Background(colors.accentSoft).Children(func() { ui.Icon(c, iconHistory).FontSize(30).TextColor(colors.accent) })
					ui.Text(c, "还没有任务记录").FontSize(px(c, 19)).Bold()
					ui.Text(c, "开始生成后，可在这里查看进度、恢复中断的任务。").TextAlign(ui.Center).TextColor(textMuted(c))
					iconButton(c, iconStudio, "前往创作", true, false, func() { a.switchTab("开始创作") }).MarginTop(6)
				})
				return
			}
			counts := map[string]int{"全部": len(a.jobs)}
			for _, job := range a.jobs {
				counts[a.historyRows[job.ID].group(job.Status)]++
			}
			filter := a.taskFilter
			if filter == "" {
				filter = "全部"
			}
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
				ui.RadioGroup(c, func() {
					for _, group := range []string{"全部", "进行中", "需处理", "已完成"} {
						name := fmt.Sprintf("%s %d", group, counts[group])
						b := ui.RadioBase(c, &filter, group).Label(group).Description(name).Gap(6).Padding(10, 13).Center().Radius(9).OnChange(func() { a.taskFilter = group })
						bg, fg := colors.canvas, textMuted(c)
						if group == filter {
							bg, fg = colors.accentSoft, colors.accent
						}
						controlFace(c, b, bg, colors.hover)
						b.Children(func() { ui.Text(c, name).FontSize(px(c, 14)).FontWeight(500).TextColor(fg).SingleLine() })
					}
				}).Row().Wrap().Gap(5).Label("任务状态")
				ui.Spacer(c)
				ui.Column(c).Width(px(c, 285)).Children(func() { searchField(c, &a.taskQuery, "搜索项目、视频或任务") })
			})
			ui.Scroll(c.Key("history-"+filter+"-"+a.taskQuery)).Grow(1).FillWidth().MinHeight(0).Gap(0).Padding(3, 4, 22, 3).Children(func() {
				matched := 0
				for i := len(a.jobs) - 1; i >= 0; i-- {
					job := a.jobs[i]
					row := a.historyRows[job.ID]
					if filter != "全部" && row.group(job.Status) != filter {
						continue
					}
					if !matchesQuery(a.taskQuery, row.name+" "+row.title+" "+job.Message+" "+statusName(job.Status)) {
						continue
					}
					matched++
					a.historyRow(c.Key(job.ID), job, row)
				}
				if matched == 0 {
					ui.Column(c).FillWidth().Center().Padding(36, 10).Gap(14).Children(func() {
						ui.Text(c, "没有匹配的任务").Role(ui.RoleStatus).TextColor(textMuted(c))
						quietButton(c, iconList, "显示全部任务", false, func() { a.taskFilter = ""; a.taskQuery = "" })
					})
				}
			})
		})
	})
}

type historyItem struct {
	title, name, problem string
	icon                 *ui.SVG
	locked, resolved     bool
}

func performanceStage(p *studio.Project, id string) string {
	if stageLocked(studio.Str(p.Record(id, "audio")["status"])) {
		return "audio"
	}
	return "video"
}

func describeJob(job studio.Job, p *studio.Project, refs []studio.ProjectRef) historyItem {
	row := historyItem{title: stageNames[job.Stage], icon: iconVideo}
	if row.title == "" {
		row.title = job.Stage
	}
	switch studio.BaseProviderStage(job.Stage) {
	case "image":
		row.icon = iconImage
	case "text":
		row.icon = iconScript
	case "audio", "enroll":
		row.icon = iconSound
	case "export":
		row.icon = iconDownload
	}
	if p == nil {
		row.name = "项目已移除"
		for _, ref := range refs {
			if ref.ID == job.Project {
				row.name = ref.Name
				row.problem = "项目文件暂时无法读取"
				return row
			}
		}
		row.problem = row.name
		return row
	}
	row.name = p.Ref.Name
	if job.Stage == "text" || job.Stage == "enroll" {
		status := studio.Str(p.StageRecord("project", job.Stage)["status"])
		row.locked = stageLocked(status)
		row.resolved = (job.Status == "interrupted" || job.Status == "failed") && status == "ready"
		return row
	}
	if len(job.IDs) == 0 {
		row.problem = "找不到对应视频"
		return row
	}
	shot, err := p.Find(job.IDs[0])
	if err != nil {
		row.problem = "视频已移除"
		return row
	}
	title := strings.TrimSpace(studio.Str(shot["title"]))
	if title == "" {
		title = job.IDs[0]
	}
	row.name += " · " + title
	if len(job.IDs) > 1 {
		row.name += fmt.Sprintf(" 等 %d 条视频", len(job.IDs))
	}
	if p.IsVoiceoverBroll() {
		if index, ok := studio.ImageStageIndex(job.Stage); ok {
			row.title = fmt.Sprintf("分镜图 %d", index+1)
			if index >= len(p.ShotStoryboard(shot)) {
				row.problem = "分镜已移除"
				return row
			}
		}
	}
	stages := []string{job.Stage}
	if job.Stage == "performance" {
		stages[0] = performanceStage(p, job.IDs[0])
	}
	if job.Stage == "storyboard_images" {
		stages = studio.AllShotImageStages[:len(p.ShotStoryboard(shot))]
	}
	row.resolved = job.Status == "interrupted" || job.Status == "failed"
	for _, stage := range stages {
		status := studio.Str(p.Record(job.IDs[0], stage)["status"])
		row.locked = row.locked || stageLocked(status)
		row.resolved = row.resolved && status == "ready"
	}
	return row
}

func (a *app) historyRow(c *ui.Context, job studio.Job, item historyItem) {
	ui.Column(c).FillWidth().Padding(spaceLG, spaceSM).Gap(spaceSM).BorderWidth(0, 0, 1, 0).BorderColor(hairline(c)).Children(func() {
		row := ui.Row(c).FillWidth().Gap(18).AlignItems(ui.Center)
		if c.Preferences().TextScale > 1.35 {
			row.Column().Gap(12).AlignItems(ui.Stretch)
		}
		row.Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(14).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, item.icon).FontSize(22).TextColor(textMuted(c))
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Children(func() {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Wrap().Children(func() {
						ui.Text(c, item.title).FontSize(px(c, 16)).FontWeight(600)
						if item.resolved {
							statusPill(c, "已处理", "success")
						} else {
							statusPill(c, statusName(job.Status), statusKind(job.Status, false))
						}
						if !job.Started.IsZero() {
							ui.Text(c, job.Started.Local().Format("2006-01-02 15:04")).FontSize(px(c, 13)).FontFeatures("tnum").TextColor(textMuted(c))
						}
					})
					ui.Text(c, item.name).FontSize(px(c, 14)).TextColor(textMuted(c)).SingleLine().Ellipsis("…").Tooltip(item.name)
				})
			})
			ui.Row(c).Gap(9).Wrap().AlignItems(ui.Center).Children(func() {
				if item.problem != "" {
					if item.problem != item.name {
						ui.Text(c, item.problem).TextColor(textMuted(c))
					}
					return
				}
				label := "回到对应项目"
				if job.Status == "completed" || item.resolved {
					label = "查看结果"
				} else if item.locked && !a.store.Busy() {
					label = "前往恢复"
				} else if job.Status == "failed" {
					label = "查看问题"
				}
				iconButton(c, iconArrow, label, false, a.working, func() { a.openJob(job) }).Description(item.name + " · " + item.title)
				if job.Stage != "performance" && !item.resolved && !item.locked && len(job.IDs) == 1 && (job.Status == "interrupted" || job.Status == "queued" && !a.store.Busy()) {
					iconButton(c, iconRefresh, "继续未完成任务", false, a.busy(), func() { a.continueJob(job) })
				}
			})
		})
		if !item.resolved && job.Message != "" && job.Message != statusName(job.Status) {
			ui.Text(c, job.Message).FontSize(px(c, 13)).LineHeight(1.45).TextColor(messageColor(c, job.Message)).MaxLines(3).Tooltip(job.Message)
		}
	})
}
