package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestStudioContrast(t *testing.T) {
	linear := func(channel uint8) float64 {
		x := float64(channel) / 255
		if x <= .04045 {
			return x / 12.92
		}
		return math.Pow((x+.055)/1.055, 2.4)
	}
	luminance := func(c ui.Color) float64 {
		return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
	}
	for name, p := range map[string]studioPalette{"light": lightPalette, "dark": darkPalette} {
		check := func(role string, fg, bg ui.Color, minRatio float64) {
			t.Helper()
			a, b := luminance(fg), luminance(bg)
			if ratio := (max(a, b) + .05) / (min(a, b) + .05); ratio < minRatio {
				t.Errorf("%s %s contrast %.2f:1, need %.1f:1", name, role, ratio, minRatio)
			}
		}
		for _, bg := range []ui.Color{p.canvas, p.rail, p.card, p.subCard, p.field, p.accentSoft} {
			check("text", p.text, bg, 4.5)
			check("secondary", p.textMuted, bg, 4.5)
			check("focus", p.accentBorder, bg, 3)
		}
		for _, bg := range []ui.Color{p.primary, p.primaryHover, p.primaryPressed} {
			check("action", p.onAccent, bg, 4.5)
		}
		check("selection", p.accent, p.accentSoft, 4.5)
		check("input border", p.borderStrong, p.field, 3)
		check("success", p.success, p.successSoft, 4.5)
		check("warning", p.warning, p.warningSoft, 4.5)
		check("danger", p.danger, p.dangerSoft, 4.5)
	}
}
