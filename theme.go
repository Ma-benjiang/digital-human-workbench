package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const canvasHex = "#111116"

// Linear's surface ladder keeps the footage brighter than the editor. Action
// fills and foreground accents need different luminance on a dark background.
var (
	colorCanvas       = ui.Hex(canvasHex)
	colorRail         = ui.Hex("#16161C")
	colorCard         = ui.Hex("#1C1C24")
	colorSubCard      = ui.Hex("#25252F")
	colorHover        = ui.Hex("#2D2D3A")
	colorLine         = ui.Hex("#32323E")
	colorBorderStrong = ui.Hex("#797989")
	colorPrimary      = ui.Hex("#B6AEFF")
	colorAccent       = ui.Hex("#C1BAFF")
	colorAccentSoft   = ui.Hex("#312D4B")
	colorAccentBorder = ui.Hex("#ADA4FF")
	colorSuccess      = ui.Hex("#84D9B7")
	colorSuccessSoft  = ui.Hex("#17372F")
	colorWarning      = ui.Hex("#F1CA90")
	colorWarningSoft  = ui.Hex("#3B2E21")
	colorDanger       = ui.Hex("#FF969D")
	colorDangerSoft   = ui.Hex("#40242B")
	colorMutedSoft    = ui.Hex("#2B2B35")
	colorText         = ui.Hex("#F5F4FA")
	colorTextMuted    = ui.Hex("#ADADBD")
	colorPreviewBg    = ui.Hex("#0B0B10")
	colorOnAccent     = ui.Hex("#181635")
)

func applyStudioTheme(c *ui.Context) {
	t := *ui.DarkTheme().WithAccent(colorPrimary)
	t.Background = colorCanvas
	t.Surface = colorSubCard
	t.SurfaceHover = colorHover
	t.SurfacePressed = ui.Hex("#373A46")
	t.Border = ui.Hex("#444451")
	t.Text = colorText
	t.TextMuted = textMuted(c)
	t.Accent = colorPrimary
	t.AccentHover = ui.Hex("#C8C2FF")
	t.AccentPressed = ui.Hex("#A99EFF")
	t.AccentText = colorOnAccent
	t.Focus = colorAccentBorder
	t.Selection = ui.Hex("#4D457E")
	t.Success = colorSuccess
	t.Warning = colorWarning
	t.Danger = colorDanger
	t.InactiveAccent = colorPrimary
	t.Inverse = colorText
	t.InverseText = colorCanvas
	t.Radius = 8
	t.Spacing = 5
	t.FontSize = px(c, 14)
	t.Scrollbar = ui.Hex("#747682")
	if c.Preferences().HighContrast {
		t.Border = colorText
		t.Focus = colorText
		t.FocusRingWidth = 3
	}
	if c.Preferences().ReduceMotion {
		c.DisableAnimations()
	}
	c.SetTheme(&t)
}

func px(c *ui.Context, n float32) float32 {
	return n * max(1, c.Preferences().TextScale)
}

func textMuted(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return ui.Hex("#E7E8ED")
	}
	return colorTextMuted
}

func hairline(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return colorText
	}
	return colorLine
}

// Animate only the face of the control. The target and its focus ring stay put.
func controlFace(b ui.Element, normal, hover ui.Color) {
	bg := normal
	if !b.IsDisabled() {
		if b.Pressed() {
			bg = hover.Mix(colorText, 0.08)
		} else if b.Hovered() {
			bg = hover
		}
	}
	b.Background(b.AnimateColor("face", bg, ui.Animation{Duration: 110 * time.Millisecond}))
}

func busyMark(c *ui.Context, size float32, label string) {
	d := px(c, size)
	if c.Preferences().ReduceMotion {
		ui.Box(c).Size(d, d).Radius(d / 2).Background(colorAccent).Role(ui.RoleProgress).Label(label)
		return
	}
	ui.Spinner(c).Size(d, d).Label(label)
}

func inputEdge(c *ui.Context) ui.Color {
	if c.Preferences().HighContrast {
		return colorText
	}
	return colorBorderStrong
}

func card(c *ui.Context) ui.Element {
	e := ui.Column(c).FillWidth().Padding(22).Gap(16).Radius(16).Background(colorCard)
	if c.Preferences().HighContrast {
		e.Border(1, colorText)
	}
	return e
}

func softCard(c *ui.Context) ui.Element {
	return ui.Column(c).FillWidth().Padding(14).Gap(10).Radius(10).Background(colorSubCard)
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

func statusPill(c *ui.Context, label, kind string) {
	bg, fg := pillColors(c, kind)
	ui.Row(c).Padding(4, 9).Gap(6).Radius(12).Background(bg).AlignItems(ui.Center).AlignSelf(ui.Start).Children(func() {
		ui.Text(c, label).FontSize(px(c, 12)).FontWeight(500).TextColor(fg).LineHeight(1.35)
	})
}

func sectionHeader(c *ui.Context, icon *ui.SVG, title, subtitle string) {
	ui.Column(c).Gap(6).FillWidth().Children(func() {
		ui.Row(c).Gap(9).AlignItems(ui.Center).FillWidth().Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(px(c, 19)).TextColor(colorAccent)
			}
			ui.Text(c, title).Role(ui.RoleHeading).Level(2).Grow(1).FontSize(px(c, 18)).FontWeight(600).LineHeight(1.35)
		})
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(px(c, 14)).TextColor(textMuted(c)).LineHeight(1.5)
		}
	})
}

func navPill(c *ui.Context, icon *ui.SVG, label string, active, spinning bool, onClick func()) {
	b := ui.ButtonBase(c.Key("nav-"+label)).Padding(10, 14).Gap(8).Radius(10).Label(label).OnClick(onClick)
	bg, fg := colorRail, textMuted(c)
	if active {
		b.Current(ui.CurrentPage)
		bg, fg = colorHover, colorText
	} else if b.Hovered() {
		fg = colorText
	}
	controlFace(b, bg, colorHover)
	b.Children(func() {
		if spinning {
			busyMark(c, 17, "正在制作")
		} else {
			ui.Icon(c, icon).FontSize(px(c, 17)).TextColor(fg)
		}
		ui.Text(c, label).FontSize(px(c, 14)).FontWeight(500).SingleLine().TextColor(fg)
	})
}

func iconButton(c *ui.Context, icon *ui.SVG, label string, primary, disabled bool, onClick func()) ui.Element {
	var b ui.Element
	if primary {
		b = ui.PrimaryButton(c, "")
	} else {
		b = ui.Button(c, "")
	}
	b.Label(label).Disabled(disabled).OnClick(onClick).Padding(10, 15).Gap(8).Radius(9)
	if primary {
		b.Padding(11, 16)
	}
	b.Children(func() {
		if icon != nil && icon != iconArrow {
			ui.Icon(c, icon).FontSize(px(c, 16))
		}
		ui.Text(c, label).FontSize(px(c, 14)).FontWeight(500).SingleLine()
		if icon == iconArrow {
			ui.Icon(c, icon).FontSize(px(c, 16))
		}
	})
	return b
}

func softButton(c *ui.Context, icon *ui.SVG, label string, disabled bool, onClick func()) {
	iconButton(c, icon, label, false, disabled, onClick)
}

func dangerButton(c *ui.Context, label string, disabled bool, onClick func()) ui.Element {
	return ui.Button(c, label).TextColor(colorDanger).Disabled(disabled).OnClick(onClick)
}
