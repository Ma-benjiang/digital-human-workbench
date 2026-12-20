package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

func (a *app) submissionNotice(stage, vendor string) string {
	base := studio.BaseProviderStage(stage)
	_, cfg := setupStage(a.project.Config, studio.ModelStage(stage))
	summary := vendor + " · " + studio.Str(cfg["model"])
	materials := "台词与所选音色"
	switch base {
	case "text":
		materials = "商品资料、写作要求、已有文案开头和可用的商品图"
	case "image":
		materials = "画面描述和本次使用的人像或商品参考图"
		if stage == "storyboard_images" {
			var shots []string
			for i := range a.project.ShotStoryboard(a.shot) {
				if _, err := a.project.Require(a.shot, studio.ImageStageKey(i), false); err != nil {
					shots = append(shots, fmt.Sprint(i+1))
				}
			}
			summary += fmt.Sprintf("\n第 %s 镜 · 计划分别提交 %d 次", strings.Join(shots, "、"), len(shots))
		}
	case "enroll":
		materials = "克隆音色所需的授权录音"
	case "video":
		in := a.project.VideoTiming(a.shot)
		summary += fmt.Sprintf(" · %s · %s · %d 秒", a.config["ratio"], a.config["resolution"], providers.VideoDuration(in))
		materials = fmt.Sprintf("%d 张分镜图、镜头描述和旁白台词", len(a.project.ShotStoryboard(a.shot)))
		if a.project.SingleProduct(a.shot) {
			materials = "商品参考图、镜头要求和旁白台词"
		}
		if studio.UsesReference(a.shot) {
			materials += "、已确认的参考音频"
		}
	}
	return fmt.Sprintf("%s\n\n将向%s发送%s。服务商可能计费。请确认素材、声音和肖像已获授权。", summary, vendor, materials)
}

func (a *app) importRecording() {
	if !a.save() {
		return
	}
	project, id := a.projectID, a.shotID
	a.task(func() error {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择参考音频", Filters: []mygo.FileFilter{{Name: "参考音频", Extensions: []string{"wav", "mp3"}}}})
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return errDialogCanceled
		}
		return a.store.ImportRecording(project, id, files[0])
	}, func() {
		a.stopPreview()
		a.previewStage, a.previewTab = "audio", 1
		a.message = "参考音频已导入，请先试听并确认"
	})
}

func (a *app) usePortrait(path string) {
	if !a.save() {
		return
	}
	project, id := a.projectID, a.shotID
	a.task(func() error { return a.store.ImportSceneSlot(project, id, 0, path) }, func() {
		a.selectScenePreview(0)
		a.message = "已复用主播原照，请确认构图和嘴部清晰度"
	})
}

func (a *app) versionControls(c *ui.Context) {
	if studio.Str(a.project.Record(a.shotID, "previous_video")["path"]) == "" {
		return
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		quietButton(c, iconHistory, "查看上一版", false, func() { a.openPreview("previous_video") })
		quietButton(c, iconVideo, "查看当前版", a.statuses[a.shotID]["video"] != "ready", func() { a.openPreview("video") })
		softButton(c, iconRefresh, "恢复上一版", a.busy() || a.project.Unresolved(), func() {
			if !a.save() {
				return
			}
			project, id := a.projectID, a.shotID
			a.task(func() error { return a.store.RestoreVideo(project, id) }, func() {
				a.stopPreview()
				a.previewStage, a.previewTab = "video", 2
				a.message = "已切回上一版，请重新确认"
			})
		})
	})
}
