package main

import "github.com/egoist/mygo/ui"

func parseSVG(d string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round">` + d + `</svg>`))
}

var (
	iconChevron  = parseSVG(`<path d="m6 9 6 6 6-6"/>`)
	iconSearch   = parseSVG(`<circle cx="10.5" cy="10.5" r="6.8"/><path d="m16 16 5 5"/>`)
	iconEdit     = parseSVG(`<path d="M4 20l4.7-1L20 7.7a2.2 2.2 0 0 0 0-3.1l-.6-.6a2.2 2.2 0 0 0-3.1 0L5 15.3 4 20Zm10-13 4 4"/>`)
	iconClose    = parseSVG(`<path d="M6 6l12 12M18 6 6 18"/>`)
	iconSun      = parseSVG(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M4.93 19.07l1.42-1.42m11.3-11.3 1.42-1.42"/>`)
	iconMoon     = parseSVG(`<path d="M20.9 13.4A9 9 0 0 1 10.6 3.1 9 9 0 1 0 20.9 13.4Z"/>`)
	iconStudio   = parseSVG(`<rect x="3" y="4" width="18" height="16" rx="3"/><path d="M3 9h18M8 4l3 5m3-5 3 5M8 9v11"/>`)
	iconShield   = parseSVG(`<path d="M12 2 4 5v6c0 5 3 8 8 11 5-3 8-6 8-11V5Z"/><path d="m8.7 11.8 2.2 2.2 4.8-5"/>`)
	iconExpand   = parseSVG(`<path d="M9 4H4v5m11-5h5v5M9 20H4v-5m11 5h5v-5"/>`)
	iconHistory  = parseSVG(`<path d="M3 11a9 9 0 1 1 2 7M3 5v6h6m3-4v5l3 2"/>`)
	iconMore     = parseSVG(`<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>`)
	iconScript   = parseSVG(`<rect x="5" y="3" width="14" height="18" rx="2"/><path d="M9 8h6M9 12h6M9 16h3"/>`)
	iconFrames   = parseSVG(`<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M8 5v14M16 5v14"/>`)
	iconUpload   = parseSVG(`<path d="M12 15V3m-5 5 5-5 5 5M4 15v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4"/>`)
	iconArrow    = parseSVG(`<path d="M4 12h16m-6-6 6 6-6 6"/>`)
	iconBack     = parseSVG(`<path d="M20 12H4m6-6-6 6 6 6"/>`)
	iconSound    = parseSVG(`<path d="M3 10v4M7.5 6v12M12 3v18M16.5 7v10M21 10v4"/>`)
	iconVideo    = parseSVG(`<rect x="2" y="5" width="14" height="14" rx="2"/><path d="m16 10 6-3v10l-6-3z"/>`)
	iconKey      = parseSVG(`<circle cx="7.5" cy="15.5" r="4.5"/><path d="m21 2-9.6 9.6"/><path d="m15.5 7.5 3 3L22 7l-3-3"/>`)
	iconList     = parseSVG(`<path d="M8 6h13"/><path d="M8 12h13"/><path d="M8 18h13"/><circle cx="3.5" cy="6" r="1"/><circle cx="3.5" cy="12" r="1"/><circle cx="3.5" cy="18" r="1"/>`)
	iconUser     = parseSVG(`<circle cx="12" cy="8" r="4"/><path d="M4 20a8 8 0 0 1 16 0"/>`)
	iconMic      = parseSVG(`<rect x="9" y="2" width="6" height="11" rx="3"/><path d="M5 10a7 7 0 0 0 14 0"/><path d="M12 17v5"/><path d="M8 22h8"/>`)
	iconBag      = parseSVG(`<path d="M6 7h12l1 13H5L6 7z"/><path d="M9 7V5a3 3 0 0 1 6 0v2"/>`)
	iconImage    = parseSVG(`<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="8.5" cy="9.5" r="1.5"/><path d="m21 16-5-5-9 9"/>`)
	iconSparkles = parseSVG(`<path d="M10 4c1.3 6 2.7 7.4 8 9-5.3 1.6-6.7 3-8 9-1.3-6-2.7-7.4-8-9 5.3-1.6 6.7-3 8-9Z"/><path d="M19 2v6m-3-3h6"/>`)
	iconPlay     = parseSVG(`<path d="M6 5.7c0-1.4 1.2-2.1 2.4-1.4l11 6.3c1.1.6 1.1 2.2 0 2.8l-11 6.3C7.2 20.4 6 19.7 6 18.3Z"/>`)
	iconPause    = parseSVG(`<rect x="6" y="4" width="4" height="16"/><rect x="14" y="4" width="4" height="16"/>`)
	iconDownload = parseSVG(`<path d="M12 3v12"/><path d="m7 10 5 5 5-5"/><path d="M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2"/>`)
	iconCheck    = parseSVG(`<path d="M5 13l4 4L19 7"/>`)
	iconPlus     = parseSVG(`<path d="M12 5v14"/><path d="M5 12h14"/>`)
	iconFolder   = parseSVG(`<path d="M3 6a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
	iconAlert    = parseSVG(`<circle cx="12" cy="12" r="9"/><path d="M12 8v4"/><path d="M12 16h.01"/>`)
	iconSettings = parseSVG(`<path d="M3 7h3m5 0h10M3 17h10m5 0h3"/><circle cx="8.5" cy="7" r="2.5"/><circle cx="15.5" cy="17" r="2.5"/>`)
	iconRefresh  = parseSVG(`<path d="M21 12a9 9 0 1 1-2.6-6.3"/><path d="M21 3v6h-6"/>`)
)
