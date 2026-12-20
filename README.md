<div align="center">

<img src="resources/icon.png" alt="数字人口播工作台" width="112" />

# 数字人口播工作台

**本地原生、四步可控的商品短视频桌面工作台**

选择真人口播或不出镜旁白，按需连接千问或 MiniMax，视频模型一次生成画面与声音，审片通过后直接导出 MP4。

简体中文 · [English](README.en.md)

[![Release](https://img.shields.io/github/v/release/Ma-benjiang/digital-human-workbench?style=flat-square&color=5c4bd6&label=release)](https://github.com/Ma-benjiang/digital-human-workbench/releases/latest)
[![Build](https://img.shields.io/github/actions/workflow/status/Ma-benjiang/digital-human-workbench/desktop.yml?branch=main&style=flat-square&label=build)](https://github.com/Ma-benjiang/digital-human-workbench/actions/workflows/desktop.yml)
[![Go](https://img.shields.io/badge/Go-1.27.4-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows-6e7681?style=flat-square)](#下载安装)
[![Stars](https://img.shields.io/github/stars/Ma-benjiang/digital-human-workbench?style=flat-square&color=5c4bd6)](https://github.com/Ma-benjiang/digital-human-workbench/stargazers)

[下载安装](#下载安装) · [核心特性](#核心特性) · [两种成片](#两种成片) · [四步流程](#四步流程) · [模型支持](#模型支持) · [快速开始](#快速开始) · [从源码构建](#从源码构建)

<br />

<img src="docs/screenshots/welcome.png" alt="数字人口播工作台主界面" width="900" />

</div>

---

## 核心特性

| 特性 | 说明 |
| --- | --- |
| **本机原生桌面** | 支持 macOS（Apple 芯片 / Intel）与 Windows x64，基于 [MyGo](https://github.com/egoist/mygo) 原生绘制，直连供应商官方 HTTP API，工程与素材留在本机。 |
| **按需连接账号** | 千问与 MiniMax 各保存一把 Key 于 macOS 钥匙串或 Windows 凭据管理器，工程目录不写明文密钥；文案、生图、配音、视频四个环节按需独立配置。 |
| **多样拍摄与样片对比** | 真人口播支持自然演绎（可附动作示范视频，一次生成 1–3 条风格样片并给出技术分推荐）、首尾帧、修改原片、向后续拍，以及 `MiniMax-H3` 768P 样片 7 天内提升至 2K。 |
| **单图与多分镜旁白** | 不出镜旁白支持商品单图或 3–4 镜多分镜（每镜 ≥ 2 秒），内置自然直切与 5 种机内转场，支持跨视频复用已确认画面。 |
| **精准审片与版本回退** | 右侧等比预览支持点击放大（`Esc` 返回）、**循环检查前后 1 秒**、**上一版对比与一键恢复**；台词按约 4.5 字/秒实时估算（含换气停顿）。 |
| **断点恢复与防重扣费** | 提交前落盘快照，拿到云端任务 ID 即刻保存；重启后只查只下不重提；提交超时进入「待确认」锁定，避免重复扣费。 |
| **浅色与深色模式** | 右上角一键切换并本机持久化，支持键盘导航、高对比度与系统字号缩放；下次打开自动回到上次项目、视频与步骤。 |
| **校验直出 MP4** | 审片通过后直接复制并做 SHA-256 校验导出原片，不二次压制，导出过程不依赖 FFmpeg。 |

<details>
<summary>查看更多界面截图</summary>

<br />

<table>
  <tr>
    <td align="center" width="50%">
      <img src="docs/screenshots/workbench.png" alt="四步工作台与素材预览" width="440" />
      <br />
      <sub>四步工作台与右侧实时素材预览</sub>
    </td>
    <td align="center" width="50%">
      <img src="docs/screenshots/storyboard.png" alt="3–4 镜多分镜编辑" width="440" />
      <br />
      <sub>3–4 镜多分镜逐镜编辑与转场配置</sub>
    </td>
  </tr>
  <tr>
    <td align="center" colspan="2">
      <img src="docs/screenshots/settings.png" alt="账号与功能模型设置" width="720" />
      <br />
      <sub>千问 / MiniMax 密钥管理与按需独立配置功能模型</sub>
    </td>
  </tr>
</table>

</details>

## 两种成片

<table>
  <tr>
    <th align="center" width="50%">真人口播带货</th>
    <th align="center" width="50%">不出镜旁白带货</th>
  </tr>
  <tr>
    <td align="center">
      <img src="resources/talking-head.jpg" alt="真人口播带货示例" width="420" />
    </td>
    <td align="center">
      <img src="resources/voiceover.jpg" alt="不出镜旁白带货示例" width="420" />
    </td>
  </tr>
  <tr>
    <td>
      <strong>素材</strong>：主播正面照或出镜场景图，可附商品图<br />
      <strong>拍摄与画面</strong>：自然演绎（可附动作示范视频）、指定首尾帧、修改原片或向后续拍<br />
      <strong>声音表现</strong>：主播本人说出完整台词，表情、口型与人声同步
    </td>
    <td>
      <strong>素材</strong>：商品图或分镜图，可附静默展示商品的模特照<br />
      <strong>拍摄与画面</strong>：商品单图或 3–4 镜多分镜，整段交给视频模型一次生成<br />
      <strong>声音表现</strong>：画外旁白搭配环境声，入画人物保持静默
    </td>
  </tr>
</table>

每条视频可独立选择声音生成方式：

- **原生生成**：视频模型根据台词直接生成声音。只需配置视频服务，即可搭配手写台词和自备画面使用。
- **参考音频**：上传 WAV / MP3，或用已配置的配音模型结合已有音色 ID / 克隆音色合成。试听并确认后，视频模型结合台词，参考音频的音色、语速和停顿重新生成声音。

## 四步流程

```mermaid
flowchart LR
    A["01 准备素材"] --> B["02 台词与声音"]
    B --> C["03 画面与视频 / 分镜"]
    C --> D["04 审片与导出 MP4"]
```

1. **准备素材**：创建项目后上传照片与真实卖点（可选参考样稿；旁白可选静默模特照）。工作台统一使用 9:16 竖屏，已有场景图或分镜图可直接到第 3 步上传。
2. **台词与声音**：手写台词，或用「AI 帮我写」一次生成 1–5 条候选（可选开场风格），实时显示字数与时长估算。逐条选择原生生成或参考音频，旁白可填写环境声与配乐要求。
3. **画面与视频 / 分镜与视频**：
   - **真人口播**：可用主播原照、自备图或 AI 场景图，支持 4 种拍摄方式——**自然演绎**（可附已授权动作示范视频，一次生成 1–3 条「自然交流 / 温柔分享 / 利落讲解」样片，附 FFmpeg 技术分与推荐，切换仅读本机不重计费）、**指定开场和结尾**（首尾帧，原生发声），以及千问专属的**修改原片**与**向后续拍**；`MiniMax-H3` 768P 样片 7 天内可发起「提升至 2K」再生成。
   - **不出镜旁白**：可在「商品单图」与「3–4 镜多分镜」间切换；多镜须逐张确认、每镜 ≥ 2 秒，支持自然直切与 5 种机内转场（动势匹配、移焦柔光、快速甩镜、推拉无缝变焦、前景遮挡），并可跨视频复用已确认画面。时长可跟随台词或参考音频自动规划，也可手动指定。
4. **审片与导出**：在右侧核对台词、口型、包装、尾句与镜头衔接，可用「循环检查前后 1 秒」与「查看 / 恢复上一版」辅助验收。确认后点击「导出当前视频 (MP4)」，切换样片后需重新确认。

## 模型支持

### 功能模型总览

| 功能 | 千问 | MiniMax |
| --- | --- | --- |
| **文案** | 千问文本或视觉模型（有商品图时需支持看图，支持查询或手填） | MiniMax 文本模型（支持查询或手填） |
| **生图** | `qwen-image-3.0-pro` / `3.0` / `2.1` / `2.0` 系列（支持商品参考图） | `image-01`（支持人像参考） |
| **配音** | `qwen-audio-3.1-tts-plus` / `flash`、`qwen-audio-3.0-tts-plus` / `flash` | `speech-2.8-hd`、`speech-2.8-turbo` |
| **视频** | `wan3.0-video`、`wan3.0-video-prime`、`happywan`、`happywan-prime` | `MiniMax-H3`、`MiniMax-H3-Highspeed`、`MiniMax-H3-Lite`、`MiniMax-H3-Max` |

### 视频模型规格与能力

| 视频模型 | 分辨率 | 输出时长 | 参考音频 | 拍摄与扩展能力 |
| --- | --- | --- | --- | --- |
| `wan3.0-video` / `wan3.0-video-prime` | `480P` / `720P` / `1080P` | `2–30s` | `2–15s` | 自然演绎、动作示范、首尾帧、修改/续拍（原片 `1–15s`，原片与输出合计 `≤ 30s`）、智能时长 |
| `happywan` / `happywan-prime` | `480P` / `720P` / `1080P`（`prime` 另支持 `4K`，首尾帧除外） | `2–45s` | `2–45s` | 自然演绎、动作示范、首尾帧、修改/续拍（9:16 原片 `2–45s`）、智能时长 |
| `MiniMax-H3` | `768P` / `2K` | `4–15s` | `2–15s` | 自然演绎、动作示范、9:16 首尾帧、768P 样片 7 天内提升至 `2K` |
| `MiniMax-H3-Highspeed` / `MiniMax-H3-Lite` / `MiniMax-H3-Max` | `480P` / `768P` | `4–15s`（`Max` 为 `5–15s`） | `2–15s` | 自然演绎、动作示范、9:16 首尾帧 |

> [!NOTE]
> - 成片固定为 **9:16 竖屏**；MiniMax 指定首尾帧须使用 9:16 竖图，HappyWan 修改原片与向后续拍须提供 9:16 竖屏原片。
> - 多分镜自动时长按每镜至少 `2s` 计算；更换全局模型后，仍可继续导出已确认的视频。
> - 千问使用按量付费 API Key，应用已内置国内服务地址，详见 [千问接入说明](https://platform.qianwenai.com/docs/developer-guides/getting-started/regions)。

## 下载安装

到 [Releases](https://github.com/Ma-benjiang/digital-human-workbench/releases/latest) 下载最新版本，每个版本均附带 `SHA256SUMS` 校验文件。更新记录见 [CHANGELOG.md](CHANGELOG.md)。

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片 / Intel） | `koubo-workbench-<版本>.dmg` |
| Windows x64 | `koubo-workbench-setup-<版本>-amd64.exe` |

> [!TIP]
> macOS 安装包为 ad hoc 签名。若系统提示“无法验证开发者”或“已损坏”，在终端执行一次以下命令即可正常打开：
>
> ```sh
> xattr -cr /Applications/数字人口播工作台.app
> ```
>
> Windows 安装时若出现 SmartScreen 提示，选择「仍要运行」。

## 快速开始

安装 [Go 1.27.4](https://go.dev/dl/)（与 `go.mod` 一致），然后克隆并启动：

```sh
git clone https://github.com/Ma-benjiang/digital-human-workbench.git
cd digital-human-workbench
go test ./...
go tool mygo dev
```

打开后进入「账号设置」：

1. 在「模型供应商」中保存所用供应商（千问 / MiniMax）的 API Key。
2. 在「功能模型」中按需为文案、生图、配音、视频选择供应商与模型。生图、配音、视频可直接从内置列表选择，文案模型支持查询或手动输入。
3. 所有功能初始留空，保存后供所有项目共用。若自备图片、台词和参考音频，只需配置视频模型即可开始制作。

## 可靠性与本地数据

- **提交快照与断点恢复**：提交前保存输入快照，拿到云端任务 ID 后立即写入磁盘；重启后对已知任务只查询、只下载，不重新创建。
- **防重复扣费**：提交超时、无法确认云端是否已建单时，该步骤标记为「待确认」并锁定。到供应商控制台核对后，可填回原任务 ID 或手动解锁。
- **暂停与记录检索**：暂停只停止本机等待，云端任务可能继续执行。在「任务记录」中按状态筛选或搜索项目 / 视频名称，可查看结果或直接回到对应步骤与分镜恢复。
- **局部过期不删旧档**：改动文案、场景或模型后，仅受影响的下游结果会标为过期，历史文件仍保留在工程目录中。
- **本地存储路径**：工程数据目录为 `com.koubo.workbench`，密钥保存在系统密钥库；共享模型配置位于 `models.json`，界面外观与 FFmpeg 路径分别保存在 `appearance.json` 与 `ffmpeg.json`。
- **FFmpeg 职责**：用于检查动作示范和修改/续拍原片，以及辅助评定多条演绎样片的技术分（支持应用内一键下载或手动选择本机文件）。导出 MP4 直接复制并校验已审核原片，不依赖 FFmpeg。

## 从源码构建

```sh
go test ./...
go test -race ./...
go vet ./...
go tool mygo dev
go tool mygo build -platform darwin/universal,windows/amd64
```

- **macOS**：输出通用 `.app` 与 `.dmg`。
- **Windows**：输出可执行文件与 NSIS 安装包；在 macOS 上交叉构建 Windows 安装包需要安装 `makensis`。
- **输出目录**：产物位于 `release/`（不纳入 Git）。
- **持续集成**：推送到 `main` 或打开 Pull Request 时，`.github/workflows/desktop.yml` 会在 macOS 和 Windows 上运行测试并打包。

| 开发环境变量 | 用途 |
| --- | --- |
| `KOUBO_DATA_DIR` | 指定独立的数据与缓存目录，避免影响本机日常工程 |
| `KOUBO_TEST_SCREENSHOT` | 运行界面测试时将截图输出到指定目录 |

<details>
<summary>发布新版本（维护者指南）</summary>

<br />

1. 修改 `mygo.json` 中的 `version`，例如 `0.2.0`。
2. 在 [CHANGELOG.md](CHANGELOG.md) 顶部新增 `## [0.2.0] - YYYY-MM-DD`，分别补全中英文说明。
3. 提交并推送至 `main`，再推送同名标签：

```sh
git tag v0.2.0
git push origin v0.2.0
```

标签名必须等于 `v` 加上 `mygo.json` 中的 `version`，否则发布工作流会终止。`.github/workflows/release.yml` 会构建 macOS 通用包和 Windows x64 安装包，校验通过后连同 `SHA256SUMS` 发布到对应标签的 Release。

</details>

## 参考与接口

- **MiniMax**：[视频创建](https://platform.minimax.cn/docs/api-reference/video-generation-v2-create) · [视频查询](https://platform.minimax.cn/docs/api-reference/video-generation-v2-query) · [生图](https://platform.minimax.cn/docs/api-reference/image-generation-generate) · [配音](https://platform.minimax.cn/docs/api-reference/speech-t2a-http)
- **千问 / 万相**：[接入说明](https://platform.qianwenai.com/docs/developer-guides/getting-started/regions) · [语音合成](https://platform.qianwenai.com/docs/models/model-list-speech-synthesis) · [音色复刻](https://platform.qianwenai.com/docs/developer-guides/speech/voice-cloning) · [万相 3.0](https://platform.qianwenai.com/docs/api-reference/video-generation/wan30-video/create-task) · [HappyWan](https://platform.qianwenai.com/docs/api-reference/video-generation/happywan-video/create-task)
- **项目文档与框架**：[DESIGN.md](DESIGN.md) · [CHANGELOG.md](CHANGELOG.md) · [MyGo](https://github.com/egoist/mygo) · [原生 UI 文档](https://mygo.run/zh/docs/ui)

---

<div align="center">

[![Star History](https://api.star-history.com/svg?repos=Ma-benjiang/digital-human-workbench&type=Date)](https://www.star-history.com/#Ma-benjiang/digital-human-workbench&Date)

</div>
