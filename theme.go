package main

import "github.com/egoist/mygo/ui"

var (
	colorCanvas       = ui.Hex("#F3F5FA")
	colorCard         = ui.Hex("#FFFFFF")
	colorSubCard      = ui.Hex("#F8FAFC")
	colorBorder       = ui.Hex("#E2E8F0")
	colorBorderStrong = ui.Hex("#CBD5E1")
	colorAccent       = ui.Hex("#4F46E5")
	colorAccentSoft   = ui.Hex("#EEF2FF")
	colorAccentBorder = ui.Hex("#C7D2FE")
	colorSuccess      = ui.Hex("#059669")
	colorSuccessSoft  = ui.Hex("#ECFDF5")
	colorWarning      = ui.Hex("#D97706")
	colorWarningSoft  = ui.Hex("#FFFBEB")
	colorDanger       = ui.Hex("#DC2626")
	colorDangerSoft   = ui.Hex("#FEF2F2")
	colorMutedSoft    = ui.Hex("#F1F5F9")
	colorText         = ui.Hex("#0F172A")
	colorTextMuted    = ui.Hex("#64748B")
	colorPreviewBg    = ui.Hex("#111827")
)

func applyStudioTheme(c *ui.Context) {
	t := *ui.LightTheme().WithAccent(colorAccent)
	t.Background = colorCanvas
	t.Surface = colorSubCard
	t.SurfaceHover = ui.Hex("#EFF2F7")
	t.SurfacePressed = ui.Hex("#E2E8F0")
	t.Border = colorBorder
	t.Text = colorText
	t.TextMuted = colorTextMuted
	t.Success = colorSuccess
	t.Warning = colorWarning
	t.Danger = colorDanger
	t.InactiveAccent = colorAccent
	t.Radius = 10
	t.Spacing = 4
	c.SetTheme(&t)
}

func card(c *ui.Context) ui.Element {
	return ui.Column(c).FillWidth().Padding(18).Gap(12).Radius(14).
		Background(colorCard).Border(1, colorBorder).
		Shadow(0, 2, 10, 0, ui.RGBA(15, 23, 42, 0.05))
}

func softCard(c *ui.Context) ui.Element {
	return ui.Column(c).FillWidth().Padding(14).Gap(10).Radius(12).
		Background(colorSubCard).Border(1, colorBorder)
}

func pillColors(kind string) (bg, fg ui.Color) {
	switch kind {
	case "success":
		return colorSuccessSoft, colorSuccess
	case "accent":
		return colorAccentSoft, colorAccent
	case "warning":
		return colorWarningSoft, colorWarning
	case "danger":
		return colorDangerSoft, colorDanger
	default:
		return colorMutedSoft, colorTextMuted
	}
}

func statusPill(c *ui.Context, text, kind string) {
	bg, fg := pillColors(kind)
	ui.Row(c).Padding(3, 10).Radius(999).Background(bg).AlignItems(ui.Center).Children(func() {
		ui.Text(c, text).FontSize(11).FontWeight(600).TextColor(fg).SingleLine()
	})
}

func sectionHeader(c *ui.Context, icon *ui.SVG, title, subtitle string) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
		ui.Box(c).Size(34, 34).Radius(10).Background(colorAccentSoft).Center().Children(func() {
			ui.Icon(c, icon).FontSize(17).TextColor(colorAccent)
		})
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(16).Bold()
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12).TextColor(colorTextMuted)
			}
		})
	})
}

func navPill(c *ui.Context, icon *ui.SVG, label string, active, dot, spinning bool, onClick func()) {
	bg := colorCard
	fg := colorTextMuted
	var border ui.Color
	if active {
		bg = colorAccent
		fg = ui.RGB(255, 255, 255)
	}
	b := ui.ButtonBase(c.Key("nav-"+label)).Label(label).Padding(8, 14).Gap(7).Radius(10).
		Background(bg).TextColor(fg).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if !active && b.Hovered() {
		b.Background(colorMutedSoft)
		b.TextColor(colorText)
	}
	if border.A > 0 {
		b.Border(1, border)
	}
	b.Children(func() {
		if spinning {
			ui.Spinner(c).Size(14, 14)
		} else if icon != nil {
			ui.Icon(c, icon).FontSize(15).TextColor(fg)
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).SingleLine().TextColor(fg)
		if dot {
			ui.Box(c).Size(7, 7).Radius(4).Background(colorWarning)
		}
	}).OnClick(onClick)
}

func softButton(c *ui.Context, icon *ui.SVG, label string, disabled bool, onClick func()) {
	b := ui.ButtonBase(c).Label(label).Padding(7, 13).Gap(6).Radius(10).
		Background(colorAccentSoft).Border(1, colorAccentBorder).TextColor(colorAccent).
		AlignItems(ui.Center).Disabled(disabled).Cursor(ui.CursorPointer)
	if !disabled && b.Hovered() {
		b.Background(ui.Hex("#E0E7FF"))
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(14).TextColor(colorAccent)
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).SingleLine().TextColor(colorAccent)
	}).OnClick(onClick)
}

func successButton(c *ui.Context, icon *ui.SVG, label string, disabled bool, onClick func()) {
	b := ui.ButtonBase(c).Label(label).Padding(8, 15).Gap(6).Radius(10).
		Background(colorSuccess).TextColor(ui.RGB(255, 255, 255)).
		AlignItems(ui.Center).Disabled(disabled).Cursor(ui.CursorPointer)
	if !disabled && b.Hovered() {
		b.Background(ui.Hex("#047857"))
	}
	b.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(14).TextColor(ui.RGB(255, 255, 255))
		}
		ui.Text(c, label).FontSize(13).FontWeight(600).SingleLine().TextColor(ui.RGB(255, 255, 255))
	}).OnClick(onClick)
}

func iconButton(c *ui.Context, icon *ui.SVG, label string, primary, disabled bool, onClick func()) ui.Element {
	var b ui.Element
	if primary {
		b = ui.PrimaryButton(c, "")
	} else {
		b = ui.Button(c, "")
	}
	b.Label(label).Disabled(disabled).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(14)
		}
		ui.Text(c, label).SingleLine()
	}).OnClick(onClick)
	return b
}
