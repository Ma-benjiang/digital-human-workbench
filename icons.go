package main

import "github.com/egoist/mygo/ui"

func parseSVG(d string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + d + `</svg>`))
}

var (
	iconVideo    = parseSVG(`<rect x="2" y="5" width="14" height="14" rx="2"/><path d="m16 10 6-3v10l-6-3z"/>`)
	iconKey      = parseSVG(`<circle cx="7.5" cy="15.5" r="4.5"/><path d="m21 2-9.6 9.6"/><path d="m15.5 7.5 3 3L22 7l-3-3"/>`)
	iconList     = parseSVG(`<path d="M8 6h13"/><path d="M8 12h13"/><path d="M8 18h13"/><circle cx="3.5" cy="6" r="1"/><circle cx="3.5" cy="12" r="1"/><circle cx="3.5" cy="18" r="1"/>`)
	iconUser     = parseSVG(`<circle cx="12" cy="8" r="4"/><path d="M4 20a8 8 0 0 1 16 0"/>`)
	iconMic      = parseSVG(`<rect x="9" y="2" width="6" height="11" rx="3"/><path d="M5 10a7 7 0 0 0 14 0"/><path d="M12 17v5"/><path d="M8 22h8"/>`)
	iconBag      = parseSVG(`<path d="M6 7h12l1 13H5L6 7z"/><path d="M9 7V5a3 3 0 0 1 6 0v2"/>`)
	iconImage    = parseSVG(`<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="8.5" cy="9.5" r="1.5"/><path d="m21 16-5-5-9 9"/>`)
	iconSparkles = parseSVG(`<path d="m12 3 1.8 4.2L18 9l-4.2 1.8L12 15l-1.8-4.2L6 9l4.2-1.8z"/><path d="M5 17v4"/><path d="M3 19h4"/><path d="M19 3v4"/><path d="M17 5h4"/>`)
	iconPlay     = parseSVG(`<polygon points="6 4 20 12 6 20 6 4"/>`)
	iconPause    = parseSVG(`<rect x="6" y="4" width="4" height="16"/><rect x="14" y="4" width="4" height="16"/>`)
	iconDownload = parseSVG(`<path d="M12 3v12"/><path d="m7 10 5 5 5-5"/><path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/>`)
	iconCheck    = parseSVG(`<path d="M5 13l4 4L19 7"/>`)
	iconPlus     = parseSVG(`<path d="M12 5v14"/><path d="M5 12h14"/>`)
	iconFolder   = parseSVG(`<path d="M3 6a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
	iconAlert    = parseSVG(`<circle cx="12" cy="12" r="9"/><path d="M12 8v4"/><path d="M12 16h.01"/>`)
	iconSettings = parseSVG(`<path d="M4 7h16"/><path d="M4 17h16"/><circle cx="9" cy="7" r="2"/><circle cx="15" cy="17" r="2"/>`)
	iconRefresh  = parseSVG(`<path d="M21 12a9 9 0 1 1-2.6-6.3"/><path d="M21 3v6h-6"/>`)
)
