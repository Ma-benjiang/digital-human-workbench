package main

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/providers"
	"koubo.workbench/internal/studio"
)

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

func (a *app) modelComboField(c *ui.Context, m studio.M, label, vendor, stage string) {
	colors := palette(c)
	v := studio.Str(m["model"])
	options := a.store.ModelOptions(a.modelCache, vendor, stage)
	ui.Field(c.Key("model-"+a.projectID+"-"+vendor+"-"+stage), label, func() {
		if stage != "text" {
			if v == "" {
				v = "选择" + label
			}
			selectModel := ui.Select(c.Key(stage+"-"+vendor), &v, options).Label(label).FillWidth()
			if inputFace(c, selectModel).Disabled(a.busy() || vendor == "").Changed() {
				m["model"] = v
			}
			return
		}
		cb := ui.ComboboxBase(c, &v)
		inputFace(c, cb.Input.FillWidth()).
			Placeholder("选择或输入模型名").Label(label).Disabled(a.busy() || vendor == "")
		changed := cb.Input.Changed()
		shown := options
		if cb.Filtering() {
			shown = filterModelOptions(options, v)
		}
		cb.Popup(func(panel ui.Element) {
			panel.Padding(spaceXS).Radius(radiusInset).Background(colors.card).Border(1, hairline(c))
			if !c.Preferences().HighContrast {
				panel.Shadow(0, 6, 20, 0, colors.shadow)
			}
			ui.Scroll(c).MaxHeight(240).FillWidth().Children(func() {
				for _, opt := range shown {
					item := cb.Item(opt).FillWidth().MinHeight(32).Padding(7, 10).Radius(radiusControl)
					if item.Highlighted() {
						item.Background(colors.accentSoft).TextColor(colors.accent)
					}
					item.Children(func() {
						ui.Text(c, opt).FontSize(px(c, 13)).SingleLine().Ellipsis("…")
					})
				}
				if len(shown) == 0 {
					ui.Text(c, "可直接输入模型名").FontSize(px(c, 12)).TextColor(textMuted(c)).Padding(8, 10)
				}
			})
		})
		if chosen, ok := cb.Chosen(); ok {
			v, changed = chosen, true
		}
		if changed {
			m["model"] = v
		}
	}).FillWidth()
}

func (a *app) modelRow(c *ui.Context, cfg studio.M, stage, label, modelLabel string) {
	row := ui.Row(c.Key("model-row-" + stage)).FillWidth().AlignItems(ui.End).Gap(spaceMD)
	if c.Preferences().TextScale > 1.4 {
		row.Column().AlignItems(ui.Stretch)
	}
	a.revealJobStage(row, stage+"-model")
	row.Children(func() {
		vendor, params := setupStage(cfg, stage)
		labels := []string{"选择供应商"}
		selected := labels[0]
		for _, v := range providers.SupportedVendors {
			labels = append(labels, providers.VendorLabel(v))
			if v == vendor {
				selected = providers.VendorLabel(v)
			}
		}
		ui.Column(c).Grow(1).Basis(0).MinWidth(170).Children(func() {
			ui.Field(c, label+"供应商", func() {
				if inputFace(c, ui.Select(c.Key("vendor-"+stage), &selected, labels).Label(label+"供应商").FillWidth()).Disabled(a.busy()).Changed() {
					vendor = ""
					for _, v := range providers.SupportedVendors {
						if providers.VendorLabel(v) == selected {
							vendor = v
						}
					}
					cfg[stage+"_provider"] = vendor
					_, params = setupStage(cfg, stage)
				}
			})
		})
		ui.Column(c).Grow(2).Basis(0).MinWidth(180).Children(func() {
			a.modelComboField(c, params, modelLabel, vendor, stage)
		})
	})
}
