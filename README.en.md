<div align="center">

<img src="resources/icon.png" alt="Digital Human Workbench" width="120">

# Digital Human Workbench

### Make a short product video on your computer in four steps

Choose a talking head or an off-screen narrator. The video model generates picture and sound together. Review the result and export the approved MP4.

[简体中文](README.md) | English

[![Release](https://img.shields.io/github/v/release/Ma-benjiang/digital-human-workbench?color=blue&label=release)](https://github.com/Ma-benjiang/digital-human-workbench/releases/latest)
[![Stars](https://img.shields.io/github/stars/Ma-benjiang/digital-human-workbench?style=flat&logo=github)](https://github.com/Ma-benjiang/digital-human-workbench/stargazers)
[![Go](https://img.shields.io/badge/Go-1.27.4-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows-lightgrey)](#download)

[Download](#download) · [Features](#features) · [Two formats](#two-formats) · [Four steps](#four-steps) · [Quick start](#quick-start) · [Models](#models) · [Build](#build-from-source)

</div>

---

## Download

Get the current version from [Releases](https://github.com/Ma-benjiang/digital-human-workbench/releases/latest). Installer names include the version, and each release includes `SHA256SUMS`.

| System | File |
| --- | --- |
| macOS (Apple silicon / Intel) | `koubo-workbench-<version>.dmg` |
| Windows x64 | `koubo-workbench-setup-<version>-amd64.exe` |

The macOS disk image is ad hoc signed. If macOS says the developer cannot be verified, or that the app is damaged, run this command once in Terminal and then open the app:

```sh
xattr -cr /Applications/数字人口播工作台.app
```

If Windows SmartScreen warns about the installer, choose Run anyway. See [CHANGELOG.md](CHANGELOG.md) for what changed.

## Features

The native desktop app supports macOS and Windows. Write scripts, import images and preview media on your computer. Generation uses your provider accounts. You can switch between light and dark themes and resume a project from its last step.

## Two formats

| | Talking head | Off-screen narration |
| --- | --- | --- |
| Materials | Host portrait or scene image, optional product photo | Product or storyboard images, optional photo of a silent model |
| Picture | Natural performance, with optional direction | One product image or 3–4 storyboard frames in one video request |
| Sound | The host speaks the script | The narrator speaks over ambient sound while people on screen stay silent |

Choose sound for each video. **Native speech** uses the script alone. For **reference audio**, upload a WAV or MP3, or synthesize a guide with a configured speech model and an existing or cloned voice. Listen and approve the guide before submission. The video model generates the final speech using the script and the guide’s voice, pace and pauses.

## Four steps

1. **Materials**. Add photos and enter product details. Both formats use 9:16 portrait framing. You can supply scene images in step 3.
2. **Script and sound**. Write the script or generate 1–5 candidates. Select a sound mode. For off-screen narration, describe the ambient sound.
3. **Visuals and video**. Approve the host portrait or scene and request 1–3 takes. For narration, approve a product image or each storyboard frame. Allow at least two seconds per scene. Use the script estimate or measured reference duration, or choose a target duration. Confirm the cloud request.
4. **Review and export**. Check the dialogue, timing, product details and ending. Approve the chosen take and export its original MP4. Selecting a different take requires another review.

## Quick start

Install [Go 1.27.4](https://go.dev/dl/) (the version in `go.mod`), then:

```sh
git clone https://github.com/Ma-benjiang/digital-human-workbench.git
cd digital-human-workbench
go test ./...
go tool mygo dev
```

In Account settings, save the API key for each provider you use. Assign a provider and a model to each feature you need. Select image, speech and video models from the built-in lists. Script models support lookup or manual entry. All choices start blank and are shared across projects. With your own script and images, you only need to configure video generation.

## Models

| Feature | Qwen | MiniMax |
| --- | --- | --- |
| Script | Qwen text or vision models. Product photos require vision support. | MiniMax text models |
| Image | Qwen image models with product references | image-01 with portrait references |
| Speech | Qwen Audio 3.1 and 3.0, each in Plus and Flash | Speech 2.8 HD and Turbo |
| Video | Wan 3.0, HappyWan | MiniMax H3 series |

Wan 3.0 supports up to 30 seconds of video and 15 seconds of reference audio. HappyWan supports up to 45 seconds and MiniMax H3 up to 15 seconds. Use a pay-as-you-go Qwen API key with the built-in domestic endpoints. [Qwen access guide](https://platform.qianwenai.com/docs/developer-guides/getting-started/regions)

## Interruptions, data, and export

- An input snapshot is saved before submit. The cloud task ID is written to disk as soon as it arrives. After a restart, a known task is only queried and downloaded.
- If a submit times out and it is unclear whether the provider created a task, the step is marked pending and cannot be submitted again. After you check the provider console, paste the original task ID back, or unlock the step yourself.
- Pause stops local waiting only. The cloud task may keep running. Search Task history by project or video, filter by status, and open a result or resume from the affected step and frame.
- Changing the script, scene, or model expires the downstream results that depend on it. The old files stay in the project folder.
- Project data lives in com.koubo.workbench. The system keychain holds API keys. Shared model selections are stored in models.json.
- FFmpeg supports motion reference checks and optional take scoring. Export copies the approved MP4 and verifies its contents.

## Build from source

```sh
go test ./...
go test -race ./...
go vet ./...
go tool mygo dev
go tool mygo build -platform darwin/universal,windows/amd64
```

The Mac build is a universal `.app` and a `.dmg`. The Windows build is an executable and an NSIS installer. Cross-building the Windows installer on a Mac needs `makensis`. Output goes to `release/`, which is not committed.

Pushes to `main` and pull requests run tests and a package build on macOS and Windows through `.github/workflows/desktop.yml`. Publishing is the next section.

## Publish a version

1. Set `version` in `mygo.json`, for example `0.2.0`.
2. Add `## [0.2.0] - YYYY-MM-DD` at the top of [CHANGELOG.md](CHANGELOG.md), with a Chinese section and an English section.
3. Commit, push `main`, then push a tag of the same version:

```sh
git tag v0.2.0
git push origin v0.2.0
```

The tag must be `v` plus the `version` in `mygo.json`. Otherwise the release workflow stops. `.github/workflows/release.yml` builds the macOS universal disk image and the Windows x64 installer, then publishes them with `SHA256SUMS` on that tag.

`KOUBO_DATA_DIR` points development at a separate data directory. `KOUBO_TEST_SCREENSHOT` writes UI test screenshots into a directory.

## APIs

- [MiniMax video create](https://platform.minimax.cn/docs/api-reference/video-generation-v2-create) / [query](https://platform.minimax.cn/docs/api-reference/video-generation-v2-query) / [image](https://platform.minimax.cn/docs/api-reference/image-generation-generate) / [speech](https://platform.minimax.cn/docs/api-reference/speech-t2a-http)
- [Qwen speech](https://platform.qianwenai.com/docs/models/model-list-speech-synthesis) / [voice cloning](https://platform.qianwenai.com/docs/developer-guides/speech/voice-cloning) / [Wan 3.0](https://platform.qianwenai.com/docs/api-reference/video-generation/wan30-video/create-task) / [HappyWan](https://platform.qianwenai.com/docs/api-reference/video-generation/happywan-video/create-task)
- [MyGo](https://github.com/egoist/mygo) / [native UI docs](https://mygo.run/zh/docs/ui)

<div align="center">

[![Star History](https://api.star-history.com/svg?repos=Ma-benjiang/digital-human-workbench&type=Date)](https://www.star-history.com/#Ma-benjiang/digital-human-workbench&Date)

</div>
