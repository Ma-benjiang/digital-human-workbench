package main

import (
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/studio"
)

const (
	darkCanvas       = "#111116"
	lightCanvas      = "#F5F5F9"
	windowBackground = "light-dark(" + lightCanvas + ", " + darkCanvas + ")"
)

type studioPalette struct {
	canvas, rail, card, subCard, hover, pressed, previewBg         ui.Color
	line, border, borderStrong, scrollbar                          ui.Color
	text, textMuted, highContrastMuted, selection                  ui.Color
	primary, primaryHover, primaryPressed, onAccent                ui.Color
	accent, accentSoft, accentBorder, mutedSoft                    ui.Color
	success, successSoft, warning, warningSoft, danger, dangerSoft ui.Color
}

var darkPalette = studioPalette{
	canvas: ui.Hex(darkCanvas), rail: ui.Hex("#16161C"), card: ui.Hex("#1C1C24"),
	subCard: ui.Hex("#25252F"), hover: ui.Hex("#2D2D3A"), pressed: ui.Hex("#373A46"),
	previewBg: ui.Hex("#0B0B10"), line: ui.Hex("#32323E"), border: ui.Hex("#444451"),
	borderStrong: ui.Hex("#797989"), scrollbar: ui.Hex("#747682"),
	text: ui.Hex("#F5F4FA"), textMuted: ui.Hex("#ADADBD"), highContrastMuted: ui.Hex("#E7E8ED"),
	selection: ui.Hex("#4D457E"), primary: ui.Hex("#B6AEFF"), primaryHover: ui.Hex("#C8C2FF"),
	primaryPressed: ui.Hex("#A99EFF"), onAccent: ui.Hex("#181635"),
	accent: ui.Hex("#C1BAFF"), accentSoft: ui.Hex("#312D4B"), accentBorder: ui.Hex("#ADA4FF"),
	mutedSoft: ui.Hex("#2B2B35"), success: ui.Hex("#84D9B7"), successSoft: ui.Hex("#17372F"),
	warning: ui.Hex("#F1CA90"), warningSoft: ui.Hex("#3B2E21"),
	danger: ui.Hex("#FF969D"), dangerSoft: ui.Hex("#40242B"),
}

var lightPalette = studioPalette{
	canvas: ui.Hex(lightCanvas), rail: ui.Hex("#FCFCFE"), card: ui.Hex("#FFFFFF"),
	subCard: ui.Hex("#F2F2F8"), hover: ui.Hex("#E9E9F3"), pressed: ui.Hex("#DEDEEC"),
	previewBg: ui.Hex("#EEEEF5"), line: ui.Hex("#DEDEE8"), border: ui.Hex("#C9CAD9"),
	borderStrong: ui.Hex("#828397"), scrollbar: ui.Hex("#797B91"),
	text: ui.Hex("#1D1D2B"), textMuted: ui.Hex("#56576B"), highContrastMuted: ui.Hex("#333446"),
	selection: ui.Hex("#D6D1FF"), primary: ui.Hex("#5C4BD6"), primaryHover: ui.Hex("#4F3FC0"),
	primaryPressed: ui.Hex("#4233AC"), onAccent: ui.Hex("#FFFFFF"),
	accent: ui.Hex("#5040BC"), accentSoft: ui.Hex("#EBE8FF"), accentBorder: ui.Hex("#6654DA"),
	mutedSoft: ui.Hex("#EDEDF4"), success: ui.Hex("#14664E"), successSoft: ui.Hex("#DCF5EA"),
	warning: ui.Hex("#864604"), warningSoft: ui.Hex("#FFF0D6"),
	danger: ui.Hex("#AA2541"), dangerSoft: ui.Hex("#FFEBEF"),
}

func palette(c *ui.Context) *studioPalette {
	if c.Theme().Dark {
		return &darkPalette
	}
	return &lightPalette
}

func applyStudioTheme(c *ui.Context, mode mygo.ThemeSource) {
	t, colors := ui.DarkTheme(), &darkPalette
	if mode == mygo.ThemeLight {
		t, colors = ui.LightTheme(), &lightPalette
	}
	t.Background = colors.canvas
	t.Surface = colors.subCard
	t.SurfaceHover = colors.hover
	t.SurfacePressed = colors.pressed
	t.Border = colors.border
	t.Text = colors.text
	t.TextMuted = colors.textMuted
	t.Accent = colors.primary
	t.AccentHover = colors.primaryHover
	t.AccentPressed = colors.primaryPressed
	t.AccentText = colors.onAccent
	t.Focus = colors.accentBorder
	t.Selection = colors.selection
	t.Success = colors.success
	t.Warning = colors.warning
	t.Danger = colors.danger
	t.InactiveAccent = colors.primary
	t.Inverse = colors.text
	t.InverseText = colors.canvas
	t.Radius = 8
	t.Spacing = 5
	t.FontSize = px(c, 14)
	t.Scrollbar = colors.scrollbar
	if c.Preferences().HighContrast {
		t.TextMuted = colors.highContrastMuted
		t.Border = colors.text
		t.Focus = colors.text
		t.FocusRingWidth = 3
	}
	if c.Preferences().ReduceMotion {
		c.DisableAnimations()
	}
	c.SetTheme(t)
}

func (a *app) setAppearance(mode mygo.ThemeSource) {
	if mode == a.appearance {
		return
	}
	a.appearance = mode
	if a.win != nil {
		mygo.Theme.SetSource(mode)
	}
	const saveError = "外观已切换，但无法保存。请检查本机存储空间和写入权限后再切换。"
	if err := studio.Write(filepath.Join(a.store.Dir, "appearance.json"), mode); err != nil {
		a.message = saveError
	} else if a.message == saveError {
		a.message = ""
	}
}

func (a *app) appearanceSwitch(c *ui.Context) {
	colors := palette(c)
	selected := a.appearance
	ui.RadioGroup(c.Key("appearance"), func() {
		for _, option := range []struct {
			mode  mygo.ThemeSource
			label string
			icon  *ui.SVG
		}{
			{mygo.ThemeLight, "浅色模式", iconSun},
			{mygo.ThemeDark, "深色模式", iconMoon},
		} {
			b := ui.RadioBase(c, &selected, option.mode).Label(option.label).Tooltip(option.label).
				Size(38, 32).Center().Radius(8).OnChange(func() { a.setAppearance(option.mode) })
			fg := textMuted(c)
			if selected == option.mode {
				b.Background(colors.primary)
				fg = colors.onAccent
			} else {
				controlFace(c, b, colors.subCard, colors.hover)
			}
			b.Children(func() { ui.Icon(c, option.icon).FontSize(18).TextColor(fg) })
		}
	}).Row().Label("外观").Gap(3).Padding(3).Radius(11).Background(colors.subCard).Border(1, hairline(c))
}

func px(c *ui.Context, n float32) float32 {
	return n * max(1, c.Preferences().TextScale)
}

func textMuted(c *ui.Context) ui.Color { return c.Theme().TextMuted }

func hairline(c *ui.Context) ui.Color {
	colors := palette(c)
	if c.Preferences().HighContrast {
		return colors.text
	}
	return colors.line
}

// Interpolate within the active palette so switching modes never leaves
// dark text on a fading dark surface, or light text on a light one.
func controlFace(c *ui.Context, b ui.Element, normal, hover ui.Color) {
	var amount float32
	if !b.IsDisabled() && (b.Hovered() || b.Pressed()) {
		amount = 1
	}
	if b.Pressed() {
		hover = hover.Mix(c.Theme().Text, 0.08)
	}
	b.Background(normal.Mix(hover, b.Animate("hover", amount, 110*time.Millisecond)))
}

func busyMark(c *ui.Context, size float32, label string) {
	colors := palette(c)
	d := px(c, size)
	if c.Preferences().ReduceMotion {
		ui.Box(c).Size(d, d).Radius(d / 2).Background(colors.accent).Role(ui.RoleProgress).Label(label)
		return
	}
	ui.Spinner(c).Size(d, d).Label(label)
}

func inputEdge(c *ui.Context) ui.Color {
	colors := palette(c)
	if c.Preferences().HighContrast {
		return colors.text
	}
	return colors.borderStrong
}

func card(c *ui.Context) ui.Element {
	colors := palette(c)
	e := ui.Column(c).FillWidth().Padding(22).Gap(16).Radius(16).Background(colors.card)
	if c.Preferences().HighContrast {
		e.Border(1, colors.text)
	}
	return e
}

func softCard(c *ui.Context) ui.Element {
	colors := palette(c)
	return ui.Column(c).FillWidth().Padding(14).Gap(10).Radius(10).Background(colors.subCard)
}

func pillColors(c *ui.Context, kind string) (bg, fg ui.Color) {
	colors := palette(c)
	switch kind {
	case "success":
		return colors.successSoft, colors.success
	case "accent":
		return colors.accentSoft, colors.accent
	case "warning":
		return colors.warningSoft, colors.warning
	case "danger":
		return colors.dangerSoft, colors.danger
	default:
		return colors.mutedSoft, textMuted(c)
	}
}

func statusPill(c *ui.Context, label, kind string) {
	bg, fg := pillColors(c, kind)
	ui.Row(c).Padding(4, 9).Gap(6).Radius(12).Background(bg).AlignItems(ui.Center).AlignSelf(ui.Start).Children(func() {
		ui.Text(c, label).FontSize(px(c, 12)).FontWeight(500).TextColor(fg).LineHeight(1.35)
	})
}

func sectionHeader(c *ui.Context, icon *ui.SVG, title, subtitle string) {
	colors := palette(c)
	ui.Column(c).Gap(6).FillWidth().Children(func() {
		ui.Row(c).Gap(9).AlignItems(ui.Center).FillWidth().Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(px(c, 19)).TextColor(colors.accent)
			}
			ui.Text(c, title).Role(ui.RoleHeading).Level(2).Grow(1).FontSize(px(c, 18)).FontWeight(600).LineHeight(1.35)
		})
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(px(c, 14)).TextColor(textMuted(c)).LineHeight(1.5)
		}
	})
}

func navPill(c *ui.Context, icon *ui.SVG, label string, active, spinning bool, onClick func()) {
	colors := palette(c)
	b := ui.ButtonBase(c.Key("nav-"+label)).Padding(10, 14).Gap(8).Radius(10).Label(label).OnClick(onClick)
	if c.Preferences().TextScale > 1.45 {
		b.Padding(10, 8)
	}
	bg, fg := colors.rail, textMuted(c)
	if active {
		b.Current(ui.CurrentPage)
		bg, fg = colors.hover, colors.text
	} else if b.Hovered() {
		fg = colors.text
	}
	controlFace(c, b, bg, colors.hover)
	b.Children(func() {
		if spinning {
			busyMark(c, 17, "正在制作")
		} else if c.Preferences().TextScale <= 1.45 {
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
	colors := palette(c)
	return ui.Button(c, label).TextColor(colors.danger).Disabled(disabled).OnClick(onClick)
}
