package main

import "github.com/egoist/mygo/ui"

// Palette from DESIGN.md, applied through MyGo's own theme so Button,
// PrimaryButton, Field and Select keep native hover, press, focus and
// disabled behavior.
var (
	colorCanvas       = ui.Hex("#F5F5F7")
	colorCard         = ui.Hex("#FFFFFF")
	colorSubCard      = ui.Hex("#FAFAFC")
	colorBorderStrong = ui.Hex("#86868B")
	colorAccent       = ui.Hex("#0066CC")
	colorAccentHover  = ui.Hex("#0071E3")
	colorAccentSoft   = ui.Hex("#E8F2FC")
	colorAccentBorder = ui.Hex("#B3D4F5")
	colorSuccess      = ui.Hex("#248A3D")
	colorSuccessSoft  = ui.Hex("#E8F6EC")
	colorWarning      = ui.Hex("#B25000")
	colorWarningSoft  = ui.Hex("#FFF4E8")
	colorDanger       = ui.Hex("#D70015")
	colorDangerSoft   = ui.Hex("#FFF2F2")
	colorMutedSoft    = ui.Hex("#F5F5F7")
	colorText         = ui.Hex("#1D1D1F")
	colorTextMuted    = ui.Hex("#6E6E73")
	colorPreviewBg    = ui.Hex("#1D1D1F")
	colorOnAccent     = ui.RGB(255, 255, 255)
)

func applyStudioTheme(c *ui.Context) {
	t := *ui.LightTheme().WithAccent(colorAccent)
	t.Background = colorCanvas
	t.Surface = colorCard
	t.SurfaceHover = ui.Hex("#E8E8ED")
	t.SurfacePressed = ui.Hex("#D2D2D7")
	// #86868B is about 3.6:1 on white, so fields, buttons and dividers stay visible.
	t.Border = colorBorderStrong
	t.Text = colorText
	t.TextMuted = textMuted(c)
	t.Accent = colorAccent
	t.AccentHover = colorAccentHover
	t.AccentPressed = ui.Hex("#004F99")
	t.AccentText = colorOnAccent
	t.Focus = colorAccent
	t.Selection = ui.Hex("#B3D7FF")
	t.Success = colorSuccess
	t.Warning = colorWarning
	t.Danger = colorDanger
	t.InactiveAccent = colorAccent
	t.Inverse = colorPreviewBg
	t.InverseText = colorOnAccent
	t.Radius = 8
	p := c.Preferences()
	if p.HighContrast {
		t.Border = colorText
		t.TextMuted = colorText
		t.Focus = colorText
	}
	if s := p.TextScale; s > 1 {
		t.FontSize *= s
	}
	c.SetTheme(&t)
}

// px follows the desktop text size. Explicit sizes otherwise ignore it.
func px(c *ui.Context, n float32) float32 {
	s := c.Preferences().TextScale
	if s <= 0 {
		s = 1
	}
	return n * s
}

// textMuted keeps secondary copy at least 4.5:1, and near the body color when contrast is increased.
func textMuted(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return ui.Hex("#3A3A3C")
	}
	return colorTextMuted
}

func hairline(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return colorText
	}
	// #86868B is about 3.6:1 on white, so a card edge is visible without a heavy stroke.
	return colorBorderStrong
}

func busyMark(c *ui.Context, size float32, label string) {
	d := px(c, size)
	if c.Preferences().ReduceMotion {
		ui.Box(c).Size(d, d).Radius(d / 2).Background(colorAccent).Label(label)
		return
	}
	ui.Spinner(c).Size(d, d).Label(label)
}

func card(c *ui.Context) ui.Element {
	return ui.Column(c).FillWidth().Padding(20).Gap(14).Radius(18).
		Background(colorCard).Border(1, hairline(c))
}

func softCard(c *ui.Context) ui.Element {
	return ui.Column(c).FillWidth().Padding(14).Gap(10).Radius(8).
		Background(colorSubCard).Border(1, hairline(c))
}

func pillColors(c *ui.Context, kind string) (bg, fg ui.Color) {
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
		return colorMutedSoft, textMuted(c)
	}
}

func statusPill(c *ui.Context, text, kind string) {
	bg, fg := pillColors(c, kind)
	ui.Row(c).Padding(2, 8).Radius(999).Background(bg).AlignItems(ui.Center).Children(func() {
		ui.Text(c, text).FontSize(px(c, 12)).FontWeight(600).TextColor(fg).SingleLine()
	})
}

func sectionHeader(c *ui.Context, icon *ui.SVG, title, subtitle string) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).FillWidth().Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(px(c, 18)).TextColor(colorAccent)
		}
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(px(c, 17)).FontWeight(600).LineHeight(1.24)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(px(c, 13)).TextColor(textMuted(c)).LineHeight(1.4)
			}
		})
	})
}

func navPill(c *ui.Context, icon *ui.SVG, label string, active bool, badge string, spinning bool, onClick func()) {
	var b ui.Element
	if active {
		b = ui.PrimaryButton(c.Key("nav-"+label), "")
	} else {
		b = ui.Button(c.Key("nav-"+label), "")
	}
	fg := colorText
	if active {
		fg = colorOnAccent
	}
	acc := label
	if badge != "" {
		acc = label + "，" + badge
	}
	b.Label(acc).OnClick(onClick).Children(func() {
		if spinning {
			busyMark(c, 14, "正在制作")
		} else if icon != nil {
			ui.Icon(c, icon).FontSize(px(c, 15)).TextColor(fg)
		}
		ui.Text(c, label).FontSize(px(c, 13)).FontWeight(600).SingleLine().TextColor(fg)
		if badge != "" {
			badgeColor := colorWarning
			if active {
				badgeColor = colorOnAccent
			}
			ui.Text(c, badge).FontSize(px(c, 12)).FontWeight(600).SingleLine().TextColor(badgeColor)
		}
	})
}

func labeledButton(c *ui.Context, icon *ui.SVG, label string, primary, disabled bool, onClick func()) ui.Element {
	var b ui.Element
	if primary {
		b = ui.PrimaryButton(c, "")
	} else {
		b = ui.Button(c, "")
	}
	fg := colorText
	if primary {
		fg = colorOnAccent
	}
	b.Label(label).Disabled(disabled).OnClick(onClick).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).FontSize(px(c, 14)).TextColor(fg)
		}
		ui.Text(c, label).SingleLine().TextColor(fg)
	})
	return b
}

func softButton(c *ui.Context, icon *ui.SVG, label string, disabled bool, onClick func()) {
	labeledButton(c, icon, label, false, disabled, onClick)
}

func successButton(c *ui.Context, icon *ui.SVG, label string, disabled bool, onClick func()) {
	labeledButton(c, icon, label, true, disabled, onClick)
}

func iconButton(c *ui.Context, icon *ui.SVG, label string, primary, disabled bool, onClick func()) ui.Element {
	return labeledButton(c, icon, label, primary, disabled, onClick)
}

func dangerButton(c *ui.Context, label string, disabled bool, onClick func()) ui.Element {
	return ui.Button(c, label).TextColor(colorDanger).Disabled(disabled).OnClick(onClick)
}
