package main

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

func (a *app) resetShoot() {
	a.shoot = studio.ShootOptions{}
	a.takeCount, a.showDirection, a.showShoot = 1, false, false
}

func shootLabel(mode string) string {
	switch mode {
	case "edit":
		return "修改原片"
	case "extend":
		return "向后续拍"
	case "frames":
		return "指定开场和结尾"
	case "regenerate":
		return "提升至 2K"
	default:
		return "自然演绎"
	}
}

func (a *app) chooseShootFile(frame bool) {
	project, id, mode := a.projectID, a.shotID, a.shoot.Mode
	title := "选择动作示范"
	if a.shoot.SourceOnly() {
		title = "选择原片"
	}
	ext := []string{"mp4"}
	if v, _ := setupVideo(a.config); v == "aliyun" {
		ext = append(ext, "mov")
	}
	if frame {
		title, ext = "选择结尾图片", []string{"jpg", "jpeg", "png", "webp"}
	}
	var selected string
	a.task(func() error {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: title, Filters: []mygo.FileFilter{{Name: title, Extensions: ext}}})
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return errDialogCanceled
		}
		selected = files[0]
		return nil
	}, func() {
		if a.projectID != project || a.shotID != id || a.shoot.Mode != mode {
			return
		}
		if frame {
			a.shoot.LastFrame = selected
		} else {
			a.shoot.Video = selected
		}
	})
}

func (a *app) shootOptions(c *ui.Context) {
	v, m := setupVideo(a.config)
	o := &a.shoot
	title := "拍摄选项"
	if o.Mode != "" {
		title += " · " + shootLabel(o.Mode)
	} else if o.Video != "" {
		title += " · 已选动作示范"
	}
	if o.Seconds > 0 {
		title += fmt.Sprintf(" · %d 秒", o.Seconds)
	} else if o.Seconds < 0 && o.Mode != "edit" {
		title += " · 智能时长"
	}
	ui.Collapsible(c.Key("shoot-options"), title, &a.showShoot, func() {
		modes := []string{"", "frames"}
		if v == "aliyun" {
			modes = append(modes, "edit", "extend")
		}
		if studio.UsesReference(a.shot) {
			modes = []string{""}
		}
		labels := make([]string, len(modes))
		for i, mode := range modes {
			labels[i] = shootLabel(mode)
		}
		selected := shootLabel(o.Mode)
		if ui.Select(c, &selected, labels).Label("拍摄方式").FillWidth().Disabled(a.busy()).Changed() {
			for i, label := range labels {
				if selected == label {
					*o = studio.ShootOptions{Mode: modes[i]}
					switch o.Mode {
					case "edit":
						o.Seconds = -1
					case "extend":
						o.Seconds = 5
					}
					a.takeCount = 1
				}
			}
		}
		note := func(s string) {
			ui.Text(c, s).FontSize(px(c, typeNote)).TextColor(textMuted(c)).LineHeight(1.5)
		}
		if o.Mode != "edit" {
			low, high := providers.ShootRange(v, m, 0)
			if o.Mode == "extend" && providers.IsWan3(v, m) {
				high--
			}
			var labels []string
			var values []int
			current := ""
			add := func(label string, seconds int) {
				labels, values = append(labels, label), append(values, seconds)
				if seconds == o.Seconds {
					current = label
				}
			}
			if o.Mode != "extend" {
				add("跟随台词或参考音频", 0)
				if v == "aliyun" {
					add("智能时长 · 按生成结果计费", -1)
				}
			}
			for i := low; i <= high; i++ {
				add(fmt.Sprintf("%d 秒", i), i)
			}
			if ui.Select(c.Key("duration"), &current, labels).Label("成片时长").FillWidth().Disabled(a.busy()).Changed() {
				for i, label := range labels {
					if label == current {
						o.Seconds = values[i]
					}
				}
			}
			if studio.UsesReference(a.shot) && o.Seconds != 0 {
				note("视频模型按台词重新演绎，参考音色、语速和停顿。")
			}
		}
		frame := o.Mode == "frames"
		file, label := &o.Video, "选择动作示范（可选）"
		switch {
		case frame:
			file, label = &o.LastFrame, "选择结尾图片（可选）"
			if v == "minimax" {
				note("首尾帧请用 9:16 竖图，主播按台词原生发声。")
			} else {
				note("以已确认的场景图或主播照开场，主播按台词原生发声。")
			}
		case o.SourceOnly():
			label = "选择原片"
			if providers.IsHappyWan(v, m) {
				note("请用已授权的 9:16 竖屏原片。提交内容含原声和本次要求。")
			} else {
				note("请用已授权的原片。提交内容含原声和本次要求。")
			}
			hint := "例如：保留人物和对白，把背景改成自然采光的客厅"
			if o.Mode == "extend" {
				hint = "例如：主播放下商品，面向镜头微笑收尾"
			}
			inputFace(c, ui.TextArea(c, &o.Instruction).Placeholder(hint).FillWidth().Height(px(c, 78))).Disabled(a.busy())
		default:
			note("用已授权的短片示范动作与表情。确认后上传整段视频，包含原声。")
		}
		ui.Row(c).Wrap().AlignItems(ui.Center).Gap(spaceSM).Children(func() {
			softButton(c, iconUpload, label, a.busy(), func() { a.chooseShootFile(frame) })
			if *file != "" {
				ui.Text(c, filepath.Base(*file)).FontSize(px(c, typeNote)).MaxLines(1)
				dangerButton(c, "移除", a.busy(), func() { *file = "" })
			}
		})
		if !frame && (*file != "" || o.SourceOnly()) && !a.ffStatus.Available {
			a.ffmpegControls(c)
		}
	})
}
