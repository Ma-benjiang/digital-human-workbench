---
version: alpha
name: Digital Human Workbench
description: A native Chinese-language video editor with light and dark modes, violet accents and a persistent media preview.
colors:
  canvas: "#111116"
  rail: "#16161C"
  surface: "#1C1C24"
  inset: "#25252F"
  hover: "#2D2D3A"
  preview: "#0B0B10"
  divider: "#32323E"
  control-border: "#797989"
  primary: "#B6AEFF"
  primary-hover: "#C8C2FF"
  primary-pressed: "#A99EFF"
  on-primary: "#181635"
  accent-text: "#C1BAFF"
  selected: "#312D4B"
  focus: "#ADA4FF"
  text: "#F5F4FA"
  secondary: "#ADADBD"
  success: "#84D9B7"
  warning: "#F1CA90"
  danger: "#FF969D"
---

# Digital Human Workbench

The editor adapts Linear’s surface hierarchy to a native video workflow. Give the footage, script and next action visual priority. [Source design by VoltAgent](https://github.com/VoltAgent/awesome-design-md/blob/main/design-md/linear.app/DESIGN.md)

## Appearance

The header offers a sun for light mode and a moon for dark mode. Tab focuses the selected option. The arrow keys change it. Workbench starts in dark mode on first use and remembers the choice on this device across projects and launches. The window background and native controls follow the selected mode.

The tokens above describe dark mode. Light mode uses a cool gray canvas (#F5F5F9), near-white rails (#FCFCFE), white panels, soft gray insets (#F2F2F8), dark ink (#1D1D2B) and muted text (#56576B). Violet action fills (#5C4BD6) carry white text. Primary text contrast is 6.12∶1 at rest, 7.49∶1 on hover and 9.13∶1 when pressed. Strong input borders (#828397) provide 3.34∶1 against insets. Use the palette’s paired foregrounds and backgrounds for statuses in each mode.

## Layout

- Start with two photographic examples of the same product. The presenter and product-only compositions explain the choice. Include the format name and asset requirements in text. Make the whole card selectable and mark the selection with a check and border.
- Use a 244-point rail for the active project and its videos. Give the preview 27.5% of the window width, bounded to 328–440 points. Let the editor fill the center. Keep all four steps above the editor and preview. Pin the next action below the scrolling form.
- At the 1120 × 720 minimum, shorten step labels, preserve their full accessible names and stack detailed controls. Allow actions to wrap. Keep the save action in the status bar so entering text leaves the editor in place.
- Use 22 points of padding and 16 points between groups in a standard panel. Use 8–10 points between related controls. Corner radii are 16 for panels, 10 for inset groups and 8–10 for controls. Separate panes with one-point dividers. In high contrast mode, outline the panels and strengthen the control borders.

## Typography and visual states

Use the platform system sans with Chinese fallback and system text scaling. Body and action text use 14 points, secondary copy 13, compact status text 12, section headings 18 and page titles 24–32. Use weight 500 for actions and 600 for headings. Use tabular numerals for playback time. Keep images proportional throughout review.

Use the primary fill for the next action, accent text on selected surfaces and a separate ring for keyboard focus. In dark mode, dark indigo text on the primary fill provides 8.70∶1 contrast at rest, 10.47∶1 on hover and 7.49∶1 when pressed. Input borders have 3.55∶1 contrast against inset surfaces. Keep button dimensions stable when availability changes. Pair every status color with text or an icon. Use 24-unit line icons with a 1.8-unit rounded stroke, rendered at 16–19 points next to text. Give icon-only buttons a name, tooltip and at least a 32-point target.

Use the violet waveform and play mark from [resources/icon.png](resources/icon.png) for the application icon and header. The header pairs the mark with the product name.

## Interaction

- Start each project with one draft. Let people search and import from My projects. Adding a video opens a cancelable form for its title and optional script. Focus the script on creation and remember the project, video, step and storyboard frame between launches.
- Offer local writing, uploads and review before account setup. Keep AI writing tools behind an explicit action and surface candidates or errors when they arrive. Link a missing key to the provider that needs it. Keep optional samples and advanced settings collapsed until needed.
- Label the sample and the user’s reference photo above the image. Show the reference as soon as it is available. Fit project media proportionally. Selecting a scene image opens a larger view. Escape or the close button returns to the same image and preserves its review state.
- Limit sample photography to setup. Name the current media and offer available alternatives. Pair numbered storyboard thumbnails with approval marks. Keep approval and undo with the visible media. Open files paused when switching steps or preview tabs. Start playback from an explicit play or listen action. Pause when leaving the editor.
- Suggest editable MP4 filenames based on the video title and distinguish the finished video from the original in preview.
- Name the action and provider before submission. Support search and status filters in history. Return a task to its project, video, affected step and interrupted frame. Offer recovery in place when the original result is uncertain. Keep entered text through recovery.
- Announce status changes, expose the current page and step, and support keyboard save with Command-S or Control-S. High contrast strengthens text and focus outlines. Standard control feedback uses a 110 ms color transition. Reduced motion uses immediate changes and a static progress indicator.

The runtime palette and shared controls live in [theme.go](theme.go). Review changes in both modes with both project formats, long Chinese labels, keyboard focus, 200% text, reduced motion and the minimum window size.
