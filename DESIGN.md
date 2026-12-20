---
version: alpha
name: Digital Human Workbench
description: A native Chinese-language video editor with light and dark modes, violet accents and a persistent media preview.
colors:
  canvas: "#141517"
  rail: "#191A1D"
  surface: "#212225"
  inset: "#2B2D32"
  field: "#191A1D"
  hover: "#34363D"
  preview: "#0D0E10"
  divider: "#303236"
  control-border: "#81869C"
  primary: "#B6AEFF"
  primary-hover: "#C8C2FF"
  primary-pressed: "#A99EFF"
  on-primary: "#181635"
  accent-text: "#C4BCFF"
  selected: "#333051"
  focus: "#ADA4FF"
  text: "#F4F5F7"
  secondary: "#AFB3BC"
  success: "#84D9B7"
  warning: "#F1CA90"
  danger: "#FF969D"
---

# Digital Human Workbench

The editor adapts Linear’s surface hierarchy to a native video workflow. Give the footage, script and next action visual priority. [Source design by VoltAgent](https://github.com/VoltAgent/awesome-design-md/blob/main/design-md/linear.app/DESIGN.md)

## Appearance

The header offers a sun for light mode and a moon for dark mode. Tab focuses the selected option. The arrow keys change it. Workbench starts in dark mode on first use and remembers the choice on this device across projects and launches. The window background and native controls follow the selected mode.

The tokens above describe dark mode. Light mode uses a cool gray canvas (#F5F6F8), near-white rails (#FCFCFD), white panels, soft gray insets (#F0F1F4), fields (#FAFBFC), dark ink (#1C2031) and muted text (#565E74). Violet action fills (#5C4BD6) carry white text. Use the palette’s paired foregrounds and backgrounds for statuses in each mode. `TestStudioContrast` checks text and semantic pairs at 4.5:1 and controls and focus at 3:1.

## Layout

- Start with two photographic examples of the same product. The presenter and product-only compositions explain the choice. Include the format name and asset requirements in text. Make the whole card selectable and mark the selection with a check and border.
- Use a 236-point rail for the active project and its videos. Give the preview 28.5% of the window width, bounded to 328–456 points. Let the editor fill the center. Keep all four steps above the editor and preview. Pin the next action below the scrolling form.
- At the 1120 × 720 minimum, shorten step labels, preserve their full accessible names and stack detailed controls. Allow actions to wrap. Keep the save action in the status bar so entering text leaves the editor in place.
- Space on a 4-point grid: 4 between tightly related items, 8–12 between controls and 16 between groups. Panel padding is 24, reduced to 16 at compact widths or larger text scales. Corner radii are 14 for panels, 10 for inset groups and 7 for controls. Separate panels with tone and a low shadow (0, 2, 6, −2). Use flat insets and a dedicated media well. In high contrast mode replace shadows with strong edges.
- Use neutral backgrounds for active navigation, an underline for the current step and a narrow marker for the active video. Separate repeated tasks, script candidates and shots with hairlines instead of nested panels.

## Typography and visual states

Use the platform system sans with Chinese fallback and system text scaling. Body and action text use 14 points, secondary copy 13, compact status text 12, section headings 18 and page titles 24–32. Use weight 500 for actions and 600 for headings. Use tabular numerals for playback time. Keep images proportional throughout review.

Use the shared `action` styles in `theme.go`, with a separate ring for keyboard focus. Pair every status color with text or an icon. Use 24-unit line icons with a 1.8-unit rounded stroke, rendered at 16–20 points next to text. Give icon-only buttons a name, tooltip and at least a 32-point target.

- Primary: reserve the solid accent for the next actionable step, including approval beside the visible media. Use 600 weight and a minimum height of 36.
- Secondary: use a flat neutral fill for alternatives, 500 weight and a minimum height of 36. Avoid full-width buttons for inline actions.
- Quiet: use 13-point text with a 16-point icon, a transparent resting surface and a minimum height of 32. Keep file location beside format and timing. Expose the filename to assistive technology and hide the action when there is no preview file.
- Danger: use the quiet geometry with destructive text and a distinct hover surface. Keep it separate from the primary action.

Use the violet waveform and play mark from [resources/icon.png](resources/icon.png) for the application icon and header. The header pairs the mark with the product name.

## Interaction

- Start each project with one draft. Let people search and import from My projects. Adding a video opens a cancelable form for its title and optional script. Focus the script on creation and remember the project, video, step and storyboard frame between launches.
- Offer local writing, uploads and review before account setup. Keep AI writing tools behind an explicit action and surface candidates or errors when they arrive. Link a missing key to the provider that needs it. Keep voice cloning and optional shooting controls collapsed until needed.
- Label the sample and the user’s reference photo above the image. Show the reference as soon as it is available. Fit project media proportionally. Selecting a scene image opens a larger view. Escape or the close button returns to the same image and preserves its review state.
- Limit sample photography to setup. Name the current media and offer available alternatives. Pair numbered storyboard thumbnails with approval marks. Keep approval and undo with the visible media. Open files paused when switching steps or preview tabs. Start playback from an explicit play or listen action. Pause when leaving the editor.
- Show Qwen and MiniMax API keys and four feature-specific provider and model selectors. Start with empty selections. Use 9:16 portrait framing and store sound mode on each video.
- Let the video model generate speech directly from text or use an approved recording as a reference. Offer a portrait or scene for talking heads and one product image or 3–4 approved shots for off-screen narration.
- Review the selected video, then export those exact MP4 bytes using an editable filename based on the title.
- Name the action and provider before submission. Support search and status filters in history. Return a task to its project, video, affected step and interrupted frame. Offer recovery in place when the original result is uncertain. Keep entered text through recovery.
- Announce status changes, expose the current page and step, and support keyboard save with Command-S or Control-S. High contrast strengthens text and focus outlines. Standard control feedback uses a 110 ms color transition. Reduced motion uses immediate changes and a static progress indicator.

The runtime palette and shared controls live in [theme.go](theme.go). Review changes in both modes with both project formats, long Chinese labels, keyboard focus, 200% text, reduced motion and the minimum window size.
