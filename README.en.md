<div align="center">

<img src="resources/icon.png" alt="Digital Human Workbench" width="120">

# Digital Human Workbench

### A 15-second product video, made on your own computer in four steps

Talking-head, or voiceover over product scenes. Scripts, scene images, cloned voice, and video all use your own API keys. Keys stay in the system keychain. You can read the script, hear the voice, and review the picture before a video is generated.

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

| | |
| --- | --- |
| **Local desktop app** | macOS (Apple silicon / Intel) and Windows x64. The UI is native [MyGo](https://github.com/egoist/mygo). Generation calls provider HTTP APIs directly. |
| **Light and dark modes** | Choose the sun or moon in the upper right. Workbench remembers your choice on this device. |
| **Three providers, one key each** | Alibaba Model Studio, MiniMax, and Volcengine. Each key is stored in the macOS Keychain or Windows Credential Manager. Project files never contain a plaintext key. |
| **Review each step** | Edit the script, check each scene, listen to the voice and review the video before export. |
| **Resume after a restart** | The cloud task ID is saved as soon as it exists. After the app closes, a known task is only queried and downloaded. It is not created again. If a submit result is uncertain, the step stays locked so it cannot be billed twice. |
| **Media preview** | The right pane preserves the proportions of your images and videos. Click a scene image to enlarge it and press Esc to return. Script timing assumes about five Chinese characters per second. |
| **Finish one video, then export** | After the current video is approved, export an MP4 with local FFmpeg, or save the provider's original file. |

## Two formats

Choose one when you create a project. The choice stays with that project.

| | Talking-head | Voiceover product video |
| --- | --- | --- |
| Picture | The host is on camera, camera locked, product beside them | 3–4 different scenes, sent together to one 15-second video model |
| Assets | Front-facing photo, 10–20 seconds of reference audio, product image, and selling points | Product image, selling points, and a voice. Jewelry, makeup, or try-on shots can add one silent model reference |
| Sound | A clone of the host's voice drives lip sync | By default the video model makes ambience and a very light bed, then FFmpeg mixes in a clear voiceover. The model can also speak the voiceover itself |
| Transition | One scene | Match cut, rack focus, whip pan, push-through zoom, or occlusion wipe, chosen per shot and written into that shot's prompt |
| Video model | Alibaba `wan2.2-s2v` for lip sync, or Wan 3.0 / MiniMax H3 / Seedance 2.0 | Wan 3.0, MiniMax H3, or Seedance 2.0. The lip-sync model `wan2.2-s2v` cannot be used here |

A person may wear or hold the product in silence. Prompts keep the lips closed and keep anyone in frame from speaking to the camera.

## Four steps

Choose a format and name the project to start with one draft. Use **My projects** to search, switch or import. Add a video from the sidebar with an optional name and script. The editor restores the last project, video, step and selected frame when you reopen it.

1. **Prepare assets.** Choose an existing voice or upload a reference recording. Add a presenter photo or product image for generated scenes. You can write and upload local scenes before setting up provider keys.
2. **Write the script.** Write it yourself, or open **AI 帮我写** for 1–5 candidates from the product image and selling points. Apply one candidate to the current video. Voiceover mode also returns 3–4 shots: time, shot size, scene, action, sound, and a transition from shot 2 onward. Generate scene images, upload them or reuse them from a video in the same project. Select a numbered thumbnail to inspect the frame, enlarge it, approve it or undo approval.
3. **Voice, then video.** Generate the cloned voice and listen to it first. Talking-head audio defaults to 2–15 seconds. Alibaba `wan2.2-s2v` allows up to 20 seconds. Submit the video after the duration and the picture are approved.
4. **Export.** Choose a location and edit the suggested MP4 filename. The preview distinguishes the finished video from the provider original. With FFmpeg, a lip-sync video can be returned to the original voice, with silence padded at the end. Generative video keeps the model's own soundtrack by default. Voiceover mode mixes the clear narration with the attenuated ambience. You can also save the provider file as-is.

Exports do not burn in subtitles. Lip sync needs a person to check it. Replacing the audio track does not repair a wrong mouth.

## Quick start

Install [Go 1.27.4](https://go.dev/dl/) (the version in `go.mod`), then:

```sh
git clone https://github.com/Ma-benjiang/digital-human-workbench.git
cd digital-human-workbench
go test ./...
go tool mygo dev
```

Open Account settings and paste the keys you need:

| Name | Service |
| --- | --- |
| `DASHSCOPE_API_KEY` | Alibaba Model Studio: script, scene image, voice clone, Wan video |
| `MINIMAX_API_KEY` | MiniMax: script, image, speech, H3 video |
| `VOLCENGINE_API_KEY` | Volcengine: Ark chat / image / Seedance |

After you save a key, the app lists the models that key can call. Pick one from the list, or type a new model or endpoint ID. Script, image, voice, and video can each use a different provider, and that mix can be the default for new projects.

Review the task and provider in the confirmation dialog before submitting your materials.

## Models

The default mix is Alibaba for script, image, and voice, plus **MiniMax H3 Lite**, 768P, 9:16.

| Capability | Alibaba Model Studio | MiniMax | Volcengine |
| --- | --- | --- | --- |
| Script | `qwen3.5-plus` / `qwen-vl-plus` / `qwen-plus`, including image-aware drafts | `MiniMax-M2.7` | `doubao-seed-1-6` and other Ark chat models |
| Scene image | `qwen-image-3.0-pro` | `image-01` | `doubao-seedream-5-0-260128` |
| Voice | `qwen-audio-3.1-tts-plus` | `speech-2.8-hd` | `seed-icl-2.0` |
| Video | `wan2.2-s2v` lip sync, `wan3.0-video` | `MiniMax-H3-Lite` / `H3` / `Highspeed` / `Max` | `doubao-seedance-2-0-260128` |

Alibaba and Volcengine image calls turn off intermediate watermarks, so a finished video does not stack two marks. `wan2.2-s2v` locks lip sync and the original voice to the scene image and the recording. It supports 480P / 720P, and follows the asset's aspect and duration. Wan 3.0, H3, and Seedance put the full spoken line into the prompt and match the recorded length. A real person in Seedance needs an authorized `asset://` portrait ID from the provider. If Volcengine speech and Ark use two different keys, choose Alibaba or MiniMax for the voice.

## Interruptions, data, and export

- An input snapshot is saved before submit. The cloud task ID is written to disk as soon as it arrives. After a restart, a known task is only queried and downloaded.
- If a submit times out and it is unclear whether the provider created a task, the step is marked pending and cannot be submitted again. After you check the provider console, paste the original task ID back, or unlock the step yourself.
- Pause stops local waiting only. The cloud task may keep running. Search Task history by project or video, filter by status, and open a result or resume from the affected step and frame.
- Changing the script, scene, or model expires the downstream results that depend on it. The old files stay in the project folder.
- Project data lives in `com.koubo.workbench`, separate from the window title. Before an upgrade, config and project metadata are copied into `backups/` there, keeping the latest 10 copies.

FFmpeg is not bundled, and it is not downloaded at launch. Export looks at the path you chose, the system PATH, common Mac install locations, and the app cache. If FFmpeg is missing, you can download the pinned [ffmpeg-static b6.1.1](https://github.com/eugeneware/ffmpeg-static/releases/tag/b6.1.1) build (SHA-256 checked), pick a local binary, or save the provider file only.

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
- [Alibaba speech](https://help.aliyun.com/zh/model-studio/qwen-audio-tts-http-api) / [voice clone](https://help.aliyun.com/zh/model-studio/voice-clone-design-http-api) / [Wan video](https://help.aliyun.com/zh/model-studio/wan3-video-generation-api-reference)
- [Volcengine Ark](https://docs.volcengine.com/docs/ark) / [Doubao voice clone](https://docs.volcengine.com/docs/doubao-voice/http-chunked-sse-unidirectional-streaming-v3?lang=zh)
- [MyGo](https://github.com/egoist/mygo) / [native UI docs](https://mygo.run/zh/docs/ui)

<div align="center">

[![Star History](https://api.star-history.com/svg?repos=Ma-benjiang/digital-human-workbench&type=Date)](https://www.star-history.com/#Ma-benjiang/digital-human-workbench&Date)

</div>
