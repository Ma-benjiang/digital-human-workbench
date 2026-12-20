<div align="center">

<img src="resources/icon.png" alt="Digital Human Workbench" width="112" />

# Digital Human Workbench

**A native, four-step desktop workbench for short product videos**

Choose a talking head or off-screen narration, connect Qwen or MiniMax only for the stages you need, generate picture and sound in one pass, and export the approved MP4.

[简体中文](README.md) · English

[![Release](https://img.shields.io/github/v/release/Ma-benjiang/digital-human-workbench?style=flat-square&color=5c4bd6&label=release)](https://github.com/Ma-benjiang/digital-human-workbench/releases/latest)
[![Build](https://img.shields.io/github/actions/workflow/status/Ma-benjiang/digital-human-workbench/desktop.yml?branch=main&style=flat-square&label=build)](https://github.com/Ma-benjiang/digital-human-workbench/actions/workflows/desktop.yml)
[![Go](https://img.shields.io/badge/Go-1.27.4-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows-6e7681?style=flat-square)](#download)
[![Stars](https://img.shields.io/github/stars/Ma-benjiang/digital-human-workbench?style=flat-square&color=5c4bd6)](https://github.com/Ma-benjiang/digital-human-workbench/stargazers)

[Download](#download) · [Features](#features) · [Two Formats](#two-formats) · [Four Steps](#four-steps) · [Models](#models) · [Quick Start](#quick-start) · [Build from Source](#build-from-source)

<br />

<img src="docs/screenshots/welcome.png" alt="Digital Human Workbench welcome screen" width="900" />

</div>

---

## Features

| Feature | Details |
| --- | --- |
| **Native desktop app** | macOS (Apple silicon / Intel) and Windows x64, built natively with [MyGo](https://github.com/egoist/mygo). Calls official provider HTTP APIs directly while keeping projects and media on your computer. |
| **Connect what you need** | One API key each for Qwen and MiniMax, stored in macOS Keychain or Windows Credential Manager—never written in plaintext to project files. Configure script, image, speech, and video independently. |
| **Flexible shooting & take comparison** | Talking-head shoots support natural performance (optional motion-reference video, 1–3 style takes with technical scoring), first/last frames, source video edits and extensions, and 7-day `2K` regeneration for `MiniMax-H3` `768P` takes. |
| **Single-image & storyboard narration** | Off-screen narration supports either one product image or 3–4 storyboard frames (≥ 2 s per shot), with clean cuts plus five in-camera transitions and cross-video frame reuse. |
| **Focused review & rollback** | Right-hand proportional preview with click-to-zoom (`Esc` to close), **±1 s loop inspection**, and **previous-version compare/restore**. Real-time speech estimate at ~4.5 Chinese chars/s including breathing pauses. |
| **Resumable & charge-safe** | Input snapshots are saved before submit and task IDs are persisted immediately. Restarts only query and download known tasks; uncertain timeouts lock the step to prevent duplicate billing. |
| **Light & dark themes** | One-click toggle in the header persisted locally, with keyboard navigation, high-contrast support, and system text scaling. Reopens directly to your last project, video, and step. |
| **Verified MP4 export** | Copies the approved MP4 verbatim with SHA-256 verification—no re-encoding and no FFmpeg required for export. |

<details>
<summary>View more screenshots</summary>

<br />

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/workbench.png" alt="Four-step workbench with media preview" width="440" />
      <br />
      <sub>Four-step workbench with persistent right-hand preview</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/storyboard.png" alt="3-4 frame storyboard editor" width="440" />
      <br />
      <sub>Per-shot editing and transitions for 3–4 frame storyboards</sub>
    </td>
  </tr>
  <tr>
    <td align="center" colspan="2">
      <img src="docs/screenshots/settings.png" alt="Provider keys and per-stage model settings" width="720" />
      <br />
      <sub>Qwen / MiniMax key storage and independent per-stage model selection</sub>
    </td>
  </tr>
</table>

</details>

## Two Formats

<table>
  <tr>
    <th align="center" width="50%">Talking Head</th>
    <th align="center" width="50%">Off-Screen Narration</th>
  </tr>
  <tr>
    <td align="center">
      <img src="resources/talking-head.jpg" alt="Talking-head format example" width="420" />
    </td>
    <td align="center">
      <img src="resources/voiceover.jpg" alt="Off-screen narration format example" width="420" />
    </td>
  </tr>
  <tr>
    <td>
      <strong>Materials</strong>: Host portrait or scene image, optional product photo<br />
      <strong>Picture & shooting</strong>: Natural performance (optional motion reference), first/last frames, source edit, or extension<br />
      <strong>Sound</strong>: The host speaks the full script with synchronized expression and lips
    </td>
    <td>
      <strong>Materials</strong>: Product or storyboard images, optional photo of a silent model<br />
      <strong>Picture & shooting</strong>: One product image or 3–4 storyboard frames sent in a single video request<br />
      <strong>Sound</strong>: Off-screen narrator over ambient sound while people on screen stay silent
    </td>
  </tr>
</table>

Sound mode is saved separately per video:

- **Native speech**: The video model generates speech directly from the script. With your own script and images, you only need a video provider.
- **Reference audio**: Upload a WAV or MP3, or synthesize a guide using a configured speech model with an existing or cloned voice ID. Listen and approve the guide before submission; the video model generates the final speech using the script plus the guide’s voice, pace, and pauses.

## Four Steps

```mermaid
flowchart LR
    A["01 Materials"] --> B["02 Script & Sound"]
    B --> C["03 Visuals & Video / Storyboard"]
    C --> D["04 Review & Export MP4"]
```

1. **Materials**: Create a project, upload photos, and add product selling points (optional style sample; silent model photo for narration). Both formats use 9:16 portrait framing, and ready scene or storyboard images can be uploaded in step 3.
2. **Script & sound**: Write the script or generate 1–5 candidates (with optional hook style), with live character count and duration estimates. Pick native speech or reference audio per video; for narration, describe ambient sound and music.
3. **Visuals & video / Storyboard & video**:
   - **Talking head**: Use the host portrait, a local image, or an AI-generated scene. Choose from four shooting modes: **Natural performance** (optional authorized motion-reference clip, 1–3 style takes with FFmpeg technical scoring and recommendation—switching takes reads locally without re-billing), **First and last frames** (native speech), plus Qwen-only **Edit source video** and **Extend video**. Eligible `MiniMax-H3` `768P` takes can also be regenerated to `2K` within 7 days.
   - **Off-screen narration**: Switch between a **single product image** and a **3–4 frame storyboard** (every frame approved, ≥ 2 s per shot). Includes clean cuts plus five in-camera transitions (match cut on motion, rack focus / light leak, whip pan, seamless zoom push-through, natural occlusion wipe) and cross-video frame reuse. Use automatic duration based on script or guide length, or pick a target duration.
4. **Review & export**: Verify dialogue, lip sync, packaging, ending, and cut continuity in the preview pane using **±1 s loop inspection** and **previous-version compare/restore**. Approve the chosen take and click Export MP4; selecting a different take requires another review.

## Models

### Feature Matrix

| Stage | Qwen | MiniMax |
| --- | --- | --- |
| **Script** | Qwen text or vision models (vision required with product photos; lookup or manual entry) | MiniMax text models (lookup or manual entry) |
| **Image** | `qwen-image-3.0-pro` / `3.0` / `2.1` / `2.0` series (supports product references) | `image-01` (supports portrait references) |
| **Speech** | `qwen-audio-3.1-tts-plus` / `flash`, `qwen-audio-3.0-tts-plus` / `flash` | `speech-2.8-hd`, `speech-2.8-turbo` |
| **Video** | `wan3.0-video`, `wan3.0-video-prime`, `happywan`, `happywan-prime` | `MiniMax-H3`, `MiniMax-H3-Highspeed`, `MiniMax-H3-Lite`, `MiniMax-H3-Max` |

### Video Model Specs & Capabilities

| Video model | Resolutions | Output duration | Reference audio | Shooting & extra capabilities |
| --- | --- | --- | --- | --- |
| `wan3.0-video` / `wan3.0-video-prime` | `480P` / `720P` / `1080P` | `2–30s` | `2–15s` | Natural performance, motion reference, first/last frames, edit/extend (`1–15s` source, source + output `≤ 30s`), smart duration |
| `happywan` / `happywan-prime` | `480P` / `720P` / `1080P` (`prime` adds `4K`, except frames mode) | `2–45s` | `2–45s` | Natural performance, motion reference, first/last frames, edit/extend (9:16 source `2–45s`), smart duration |
| `MiniMax-H3` | `768P` / `2K` | `4–15s` | `2–15s` | Natural performance, motion reference, 9:16 first/last frames, 7-day `2K` regeneration from `768P` takes |
| `MiniMax-H3-Highspeed` / `MiniMax-H3-Lite` / `MiniMax-H3-Max` | `480P` / `768P` | `4–15s` (`5–15s` for `Max`) | `2–15s` | Natural performance, motion reference, 9:16 first/last frames |

> [!NOTE]
> - Output framing is fixed at **9:16 portrait**. MiniMax first/last frames must be 9:16 vertical images, and HappyWan edits/extensions require a 9:16 vertical source video.
> - Multi-shot automatic timing reserves at least `2s` per shot. Already-approved videos remain exportable after you change global model selections.
> - Qwen uses a pay-as-you-go API key with the built-in domestic endpoints. See the [Qwen access guide](https://platform.qianwenai.com/docs/developer-guides/getting-started/regions).

## Download

Get the latest installers from [Releases](https://github.com/Ma-benjiang/digital-human-workbench/releases/latest). Every release includes `SHA256SUMS`. See [CHANGELOG.md](CHANGELOG.md) for release notes.

| System | Installer |
| --- | --- |
| macOS (Apple silicon / Intel) | `koubo-workbench-<version>.dmg` |
| Windows x64 | `koubo-workbench-setup-<version>-amd64.exe` |

> [!TIP]
> The macOS disk image is ad hoc signed. If macOS reports that the developer cannot be verified or the app is damaged, run this once in Terminal:
>
> ```sh
> xattr -cr /Applications/数字人口播工作台.app
> ```
>
> If Windows SmartScreen prompts on launch, choose Run anyway.

## Quick Start

Install [Go 1.27.4](https://go.dev/dl/) (matching `go.mod`), then run:

```sh
git clone https://github.com/Ma-benjiang/digital-human-workbench.git
cd digital-human-workbench
go test ./...
go tool mygo dev
```

Open Account settings:

1. Save API keys for the providers you use (Qwen and/or MiniMax).
2. Assign a provider and model to each stage you need. Image, speech, and video models come from built-in lists; script models support lookup or manual entry.
3. All stages start blank and are shared across projects. If you bring your own script, images, and reference audio, you only need to configure a video model.

## Reliability & Local Data

- **Snapshots & crash recovery**: An input snapshot is written before submission, and cloud task IDs hit disk as soon as returned. After a restart, known tasks are only queried and downloaded—never re-created.
- **Duplicate-charge protection**: If a submit times out and creation is uncertain, the step locks as pending confirmation. After checking the provider console, paste back the original task ID or unlock it manually.
- **Pause & task history**: Pause stops local waiting only; the cloud job may continue. Filter Task history by status or search by project/video name to view results or jump back to the exact step and frame.
- **Scoped staleness**: Editing the script, scene, or model marks only dependent downstream outputs stale while keeping old files in the project folder.
- **Local storage**: Project data lives in `com.koubo.workbench`. API keys stay in the system keychain. Shared model choices live in `models.json`, theme preference in `appearance.json`, and FFmpeg selection in `ffmpeg.json`.
- **FFmpeg role**: Used to inspect motion-reference/source videos and score multi-take performances (supports in-app download or picking a local binary). MP4 export copies and verifies the approved file directly without FFmpeg.

## Build from Source

```sh
go test ./...
go test -race ./...
go vet ./...
go tool mygo dev
go tool mygo build -platform darwin/universal,windows/amd64
```

- **macOS**: Produces a universal `.app` and `.dmg`.
- **Windows**: Produces an executable and NSIS installer (cross-building from macOS requires `makensis`).
- **Output**: Artifacts are written to `release/`, which is gitignored.
- **CI**: Pushes to `main` and pull requests run tests and builds on macOS and Windows via `.github/workflows/desktop.yml`.

| Dev env var | Purpose |
| --- | --- |
| `KOUBO_DATA_DIR` | Point development runs at an isolated data and cache directory |
| `KOUBO_TEST_SCREENSHOT` | Write UI test screenshots to a target directory |

<details>
<summary>Publishing a release (maintainer guide)</summary>

<br />

1. Update `version` in `mygo.json`, for example `0.2.0`.
2. Add `## [0.2.0] - YYYY-MM-DD` at the top of [CHANGELOG.md](CHANGELOG.md) with Chinese and English sections.
3. Commit and push to `main`, then push the matching tag:

```sh
git tag v0.2.0
git push origin v0.2.0
```

The tag must equal `v` plus the `version` in `mygo.json`, or the workflow exits early. `.github/workflows/release.yml` builds the macOS universal disk image and Windows x64 installer, verifies them, and publishes them with `SHA256SUMS`.

</details>

## References & APIs

- **MiniMax**: [Video create](https://platform.minimax.cn/docs/api-reference/video-generation-v2-create) · [Video query](https://platform.minimax.cn/docs/api-reference/video-generation-v2-query) · [Image](https://platform.minimax.cn/docs/api-reference/image-generation-generate) · [Speech](https://platform.minimax.cn/docs/api-reference/speech-t2a-http)
- **Qwen / Wan**: [Access guide](https://platform.qianwenai.com/docs/developer-guides/getting-started/regions) · [Speech synthesis](https://platform.qianwenai.com/docs/models/model-list-speech-synthesis) · [Voice cloning](https://platform.qianwenai.com/docs/developer-guides/speech/voice-cloning) · [Wan 3.0](https://platform.qianwenai.com/docs/api-reference/video-generation/wan30-video/create-task) · [HappyWan](https://platform.qianwenai.com/docs/api-reference/video-generation/happywan-video/create-task)
- **Project docs & framework**: [DESIGN.md](DESIGN.md) · [CHANGELOG.md](CHANGELOG.md) · [MyGo](https://github.com/egoist/mygo) · [Native UI docs](https://mygo.run/zh/docs/ui)

---

<div align="center">

[![Star History](https://api.star-history.com/svg?repos=Ma-benjiang/digital-human-workbench&type=Date)](https://www.star-history.com/#Ma-benjiang/digital-human-workbench&Date)

</div>
