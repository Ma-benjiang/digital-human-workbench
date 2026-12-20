package main

import (
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"koubo.workbench/internal/studio"
)

const (
	darkCanvas       = "#141517"
	lightCanvas      = "#F5F6F8"
	windowBackground = "light-dark(" + lightCanvas + ", " + darkCanvas + ")"

	// Logical points. Type follows system scaling; gaps stay on a 4 pt grid.
	typeCaption   = 12
	typeNote      = 13
	typeBody      = 14
	typeLabel     = 15
	typeTitle     = 18
	typePage      = 26
	spaceXS       = 4
	spaceSM       = 8
	spaceMD       = 12
	spaceLG       = 16
	spaceXL       = 24
	radiusControl = 7
	radiusInset   = 10
	radiusPanel   = 14
	railWidth     = 236
)

type studioPalette struct {
	canvas, rail, card, subCard, hover, pressed, previewBg         ui.Color
	line, border, borderStrong, scrollbar                          ui.Color
	text, textMuted, highContrastMuted, selection                  ui.Color
	primary, primaryHover, primaryPressed, onAccent                ui.Color
	accent, accentSoft, accentBorder, mutedSoft                    ui.Color
	success, successSoft, warning, warningSoft, danger, dangerSoft ui.Color
	field, shadow, mediaInk, mediaOverlay                          ui.Color
}

var darkPalette = studioPalette{
	canvas: ui.Hex(darkCanvas), rail: ui.Hex("#191A1D"), card: ui.Hex("#212225"),
	subCard: ui.Hex("#2B2D32"), hover: ui.Hex("#34363D"), pressed: ui.Hex("#3F424B"),
	previewBg: ui.Hex("#0D0E10"), line: ui.Hex("#303236"), border: ui.Hex("#464950"),
	borderStrong: ui.Hex("#81869C"), scrollbar: ui.Hex("#797E89"),
	text: ui.Hex("#F4F5F7"), textMuted: ui.Hex("#AFB3BC"), highContrastMuted: ui.Hex("#E7E8ED"),
	field: ui.Hex("#191A1D"), shadow: ui.RGBA(0, 0, 0, .14), mediaInk: ui.Hex("#FFFFFF"), mediaOverlay: ui.RGBA(10, 10, 20, .78),
	selection: ui.Hex("#4D457E"), primary: ui.Hex("#B6AEFF"), primaryHover: ui.Hex("#C8C2FF"),
	primaryPressed: ui.Hex("#A99EFF"), onAccent: ui.Hex("#181635"),
	accent: ui.Hex("#C4BCFF"), accentSoft: ui.Hex("#333051"), accentBorder: ui.Hex("#ADA4FF"),
	mutedSoft: ui.Hex("#2B2B35"), success: ui.Hex("#84D9B7"), successSoft: ui.Hex("#17372F"),
	warning: ui.Hex("#F1CA90"), warningSoft: ui.Hex("#3B2E21"),
	danger: ui.Hex("#FF969D"), dangerSoft: ui.Hex("#40242B"),
}

var lightPalette = studioPalette{
	canvas: ui.Hex(lightCanvas), rail: ui.Hex("#FCFCFD"), card: ui.Hex("#FFFFFF"),
	subCard: ui.Hex("#F0F1F4"), hover: ui.Hex("#E7E9EE"), pressed: ui.Hex("#DCDFE6"),
	previewBg: ui.Hex("#EDEFF2"), line: ui.Hex("#E4E6EA"), border: ui.Hex("#C9CED7"),
	borderStrong: ui.Hex("#808599"), scrollbar: ui.Hex("#737990"),
	text: ui.Hex("#1C2031"), textMuted: ui.Hex("#565E74"), highContrastMuted: ui.Hex("#303449"),
	field: ui.Hex("#FAFBFC"), shadow: ui.RGBA(24, 30, 50, .08), mediaInk: ui.Hex("#FFFFFF"), mediaOverlay: ui.RGBA(10, 10, 20, .78),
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
	t.Radius = radiusControl
	t.Spacing = spaceXS
	t.FontSize = px(c, typeBody)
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
				Size(36, 32).Center().Radius(radiusControl).OnChange(func() { a.setAppearance(option.mode) })
			fg := textMuted(c)
			if selected == option.mode {
				b.Background(colors.card)
				fg = colors.text
				if c.Preferences().HighContrast {
					b.Border(1, colors.text)
				}
			} else {
				controlFace(c, b, colors.subCard, colors.hover)
			}
			b.Children(func() { ui.Icon(c, option.icon).FontSize(18).TextColor(fg) })
		}
	}).Row().Label("外观").Gap(2).Padding(3).Radius(radiusInset).Background(colors.subCard)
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
	pad := float32(spaceXL)
	if compactSteps(c) {
		pad = spaceLG
	}
	e := ui.Column(c).FillWidth().Padding(pad).Gap(spaceLG).Radius(radiusPanel).Background(colors.card)
	if c.Preferences().HighContrast {
		e.Border(1, colors.text)
	} else {
		e.Shadow(0, 2, 6, -2, colors.shadow)
	}
	return e
}

func softCard(c *ui.Context) ui.Element {
	colors := palette(c)
	return ui.Column(c).FillWidth().Padding(spaceLG).Gap(spaceSM).Radius(radiusInset).Background(colors.subCard)
}

func inputFace(c *ui.Context, el ui.Element) ui.Element {
	colors := palette(c)
	return el.Background(colors.field).Border(1, inputEdge(c)).Radius(radiusControl).Padding(10, spaceMD)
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

func statusPill(c *ui.Context, label, kind string) ui.Element {
	bg, fg := pillColors(c, kind)
	b := ui.Row(c).Padding(4, 8).Gap(6).Radius(radiusControl).Background(bg).AlignItems(ui.Center)
	if c.Preferences().HighContrast {
		b.Border(1, fg)
	}
	b.Children(func() {
		if kind == "success" {
			ui.Icon(c, iconCheck).FontSize(px(c, typeCaption)).TextColor(fg)
		} else if kind == "warning" || kind == "danger" {
			ui.Icon(c, iconAlert).FontSize(px(c, typeCaption)).TextColor(fg)
		}
		ui.Text(c, label).FontSize(px(c, typeCaption)).FontWeight(500).TextColor(fg).LineHeight(1.35)
	})
	return b
}

func sectionHeader(c *ui.Context, icon *ui.SVG, title, subtitle string) {
	colors := palette(c)
	ui.Column(c).Gap(spaceSM).FillWidth().Children(func() {
		ui.Row(c).Gap(spaceSM).AlignItems(ui.Center).FillWidth().Children(func() {
			if icon != nil {
				ui.Icon(c, icon).FontSize(px(c, 20)).TextColor(colors.text)
			}
			ui.Text(c, title).Role(ui.RoleHeading).Level(2).Grow(1).FontSize(px(c, typeTitle)).FontWeight(600).LineHeight(1.35)
		})
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(px(c, typeBody)).TextColor(textMuted(c)).LineHeight(1.55)
		}
	})
}

func navPill(c *ui.Context, icon *ui.SVG, label string, active, spinning bool, onClick func()) {
	colors := palette(c)
	b := ui.ButtonBase(c.Key("nav-"+label)).Padding(10, spaceLG).Gap(spaceSM).Radius(radiusControl).Label(label).OnClick(onClick)
	if c.Preferences().TextScale > 1.45 {
		b.Padding(10, 8)
	}
	bg, fg := colors.rail, textMuted(c)
	if active {
		b.Current(ui.CurrentPage)
		bg, fg = colors.subCard, colors.text
		if c.Preferences().HighContrast {
			b.Border(1, colors.text)
		}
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

type actionStyle uint8

const (
	actionPrimary actionStyle = iota
	actionSecondary
	actionQuiet
	actionDanger
)

// ButtonBase retains the native keyboard, pointer and accessibility behavior.
// The visual treatment depends on the action, not the presence of an icon.
func action(c *ui.Context, style actionStyle, icon *ui.SVG, label string, disabled bool) ui.Element {
	p := palette(c)
	b := ui.ButtonBase(c).Label(label).Disabled(disabled).Radius(radiusControl).Gap(6).Center().MinHeight(36).Padding(8, spaceMD)
	bg, hover, fg := p.subCard, p.hover, p.text
	size := float32(typeBody)
	weight := 500
	switch style {
	case actionPrimary:
		b.Padding(9, spaceLG)
		if !disabled {
			bg, hover, fg = p.primary, p.primaryHover, p.onAccent
			weight = 600
		}
	case actionQuiet, actionDanger:
		size, weight = typeNote, 400
		b.MinHeight(32).Padding(6, spaceSM)
		// Fade from the hover color at zero alpha, not from opaque black.
		bg = hover
		bg.A = 0
		if !b.Hovered() && !b.FocusVisible() {
			fg = textMuted(c)
		}
		if style == actionDanger {
			fg, hover = p.danger, p.dangerSoft
		}
	}
	if disabled {
		fg = textMuted(c)
	}
	if c.Preferences().HighContrast {
		b.Border(1, p.text)
	}
	controlFace(c, b, bg, hover)
	if b.Pressed() && !disabled {
		if style == actionPrimary {
			b.Background(p.primaryPressed)
		} else if style != actionDanger {
			b.Background(p.pressed)
		}
	}
	b.TextColor(fg)
	b.Children(func() {
		if icon != nil && icon != iconArrow {
			ui.Icon(c, icon).FontSize(px(c, 16)).Role(ui.RoleNone)
		}
		ui.Text(c, label).FontSize(px(c, size)).FontWeight(weight).SingleLine()
		if icon == iconArrow {
			ui.Icon(c, icon).FontSize(px(c, 16)).Role(ui.RoleNone)
		}
	})
	return b
}

func iconButton(c *ui.Context, icon *ui.SVG, label string, primary, disabled bool, onClick func()) ui.Element {
	style := actionSecondary
	if primary {
		style = actionPrimary
	}
	return action(c, style, icon, label, disabled).OnClick(onClick)
}

func quietButton(c *ui.Context, icon *ui.SVG, label string, disabled bool, onClick func()) ui.Element {
	return action(c, actionQuiet, icon, label, disabled).OnClick(onClick)
}

func locateFile(c *ui.Context, path string) {
	quietButton(c, iconFolder, "定位文件", false, func() { mygo.Shell.ShowItemInFolder(path) }).
		Description("在所在文件夹中显示 " + filepath.Base(path)).Tooltip("打开所在文件夹并选中文件")
}

func softButton(c *ui.Context, icon *ui.SVG, label string, disabled bool, onClick func()) {
	iconButton(c, icon, label, false, disabled, onClick)
}

func dangerButton(c *ui.Context, label string, disabled bool, onClick func()) ui.Element {
	return action(c, actionDanger, nil, label, disabled).OnClick(onClick)
}
