package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
)

func (a *app) accountPanel(c *ui.Context, vendor string) {
	key, label := providers.KeyName(vendor), providers.VendorLabel(vendor)
	saved, loading := a.store.HasKey(key), a.modelLoading[vendor]
	box := ui.Column(c.Key("account-" + vendor)).Gap(spaceSM).FillWidth()
	a.revealJobStage(box, key)
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Wrap().Gap(spaceSM).Children(func() {
			ui.Text(c, label).FontWeight(600).FontSize(px(c, 16))
			if saved {
				statusPill(c, "密钥已保存", "success")
				vm := a.modelCache[vendor]
				status := ""
				switch {
				case loading:
					status = "正在查询文案模型…"
				case vm.Error != "":
					status = "查询失败，可手动输入文案型号"
				case !vm.FetchedAt.IsZero():
					status = fmt.Sprintf("文案模型 %d 个", len(a.store.ModelOptions(a.modelCache, vendor, "text")))
				}
				if status != "" {
					ui.Text(c, status).FontSize(px(c, typeNote)).TextColor(textMuted(c))
				}
				ui.Spacer(c)
				quietButton(c, iconRefresh, "刷新文案模型", a.busy() || loading, func() { a.refreshVendorModels(vendor) }).Description(label)
				dangerButton(c, "清空", a.busy() || loading, func() { a.removeSetupKey(vendor) }).Description(label + " API Key")
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(spaceSM).Wrap().Children(func() {
			value, placeholder := a.keys[key], "粘贴 "+label+" API Key"
			if vendor == "aliyun" {
				placeholder = "粘贴千问按量付费 API Key"
			}
			if saved {
				placeholder = "粘贴新密钥可替换"
			}
			if inputFace(c, ui.TextInput(c.Key(key), &value).Password().Grow(1).MinWidth(180)).Placeholder(placeholder).Label(label + " API Key").Disabled(a.busy() || loading).Changed() {
				a.keys[key] = value
			}
			iconButton(c, iconCheck, "保存密钥", false, a.busy() || loading || strings.TrimSpace(value) == "", func() {
				a.task(func() error { return a.store.SaveKey(key, value) }, func() {
					delete(a.keys, key)
					delete(a.modelCache, vendor)
					a.message = label + " 密钥已保存"
					a.refreshVendorModels(vendor)
				})
			}).Description(label)
		})
	})
}

func (a *app) removeSetupKey(vendor string) {
	key, label := providers.KeyName(vendor), providers.VendorLabel(vendor)
	a.task(func() error {
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: a.win, Type: mygo.MessageWarning, Message: "清空" + label + "的 API Key？",
			Detail:  "所有项目都需要重新连接这家服务，已制作的文件会保留。",
			Buttons: []string{"取消", "清空密钥"}, CancelButton: 0,
		})
		if err != nil {
			return err
		}
		if r.Button != 1 {
			return errDialogCanceled
		}
		return a.store.DeleteKey(key)
	}, func() {
		delete(a.keys, key)
		delete(a.modelCache, vendor)
		a.message = "已删除 " + label + " API Key"
	})
}
