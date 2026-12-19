<div align="center">

<img src="resources/icon.png" alt="数字人口播工作台" width="120">

# 数字人口播工作台

### 在自己电脑上，四步做出一条 15 秒带货短视频

真人口播，或不出镜旁白带货。文案、场景图、克隆声音和视频都走你自己的 API Key，密钥留在系统钥匙串里。生成视频之前，可以先看文案、听配音、审画面。

简体中文 | [English](README.en.md)

[![Release](https://img.shields.io/github/v/release/Ma-benjiang/digital-human-workbench?color=blue&label=release)](https://github.com/Ma-benjiang/digital-human-workbench/releases/latest)
[![Stars](https://img.shields.io/github/stars/Ma-benjiang/digital-human-workbench?style=flat&logo=github)](https://github.com/Ma-benjiang/digital-human-workbench/stargazers)
[![Go](https://img.shields.io/badge/Go-1.27.4-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Windows-lightgrey)](#下载)

[下载](#下载) · [功能](#功能) · [两种成片](#两种成片) · [四步流程](#四步流程) · [快速开始](#快速开始) · [模型](#支持的模型) · [构建](#从源码运行)

</div>

---

## 下载

到 [Releases](https://github.com/Ma-benjiang/digital-human-workbench/releases/latest) 下载当前版本。安装包文件名里带版本号，并附有 `SHA256SUMS`。

| 系统 | 文件 |
| --- | --- |
| macOS（Apple 芯片 / Intel） | `koubo-workbench-<版本>.dmg` |
| Windows x64 | `koubo-workbench-setup-<版本>-amd64.exe` |

macOS 安装包是 ad hoc 签名。若系统提示“无法验证开发者”或“已损坏”，在终端运行一次下方命令后即可正常打开：

```sh
xattr -cr /Applications/数字人口播工作台.app
```

Windows 安装包打开时若出现 SmartScreen 提示，选择仍要运行。更新记录见 [CHANGELOG.md](CHANGELOG.md)。

## 功能

| | |
| --- | --- |
| **本机桌面应用** | macOS（Apple 芯片 / Intel）和 Windows x64。界面用 [MyGo](https://github.com/egoist/mygo) 原生绘制，制作过程直接请求供应商 HTTP API。 |
| **三家服务，各一把 Key** | 阿里百炼、MiniMax、字节火山引擎。每家只保存 1 个 Key，放在 macOS 钥匙串或 Windows 凭据管理器，工程文件里不写明文密钥。 |
| **浅色与深色模式** | 点击右上角的太阳或月亮切换外观。工作台会在本机记住你的选择。 |
| **逐步确认** | 编辑台词、检查画面、试听配音，确认视频后再导出。 |
| **断点可恢复** | 云端任务 ID 立刻落盘。软件关掉之后，已知任务只查询和下载，不会重新创建。提交结果不确定时会锁住，避免重复扣费。 |
| **素材预览** | 右侧按原比例显示图片和视频。点击场景图或分镜图放大查看，按 Esc 返回。台词按约 5 字/秒估算时长。 |
| **单条做完再导出** | 当前一条视频走完审核后，用本机 FFmpeg 导出 MP4，或直接保存模型原片。 |

## 两种成片

新建项目时选定，之后不再切换。

| | 真人口播带货 | 不出镜旁白带货 |
| --- | --- | --- |
| 画面 | 主播出镜，固定机位，商品在身旁展示 | 3–4 个不同场景，一次交给同一个 15 秒视频模型 |
| 素材 | 主播正面照、10–20 秒参考录音、商品图和卖点 | 商品图和卖点、旁白声音；饰品佩戴、上脸展示可以另附一张静默模特参考照 |
| 声音 | 克隆本人声音，驱动对口型 | 默认由视频模型出环境声和很轻的配乐，再用 FFmpeg 混入清晰旁白；也可以改成模型直接出画外音 |
| 转场 | 单场景，不切镜 | 动势匹配、移焦柔光、快速甩镜、推拉变焦、前景遮挡，五选一，写进该镜提示词 |
| 视频模型 | 阿里 `wan2.2-s2v` 对口型，或 Wan 3.0 / MiniMax H3 / Seedance 2.0 | Wan 3.0、MiniMax H3、Seedance 2.0。对口型模型 `wan2.2-s2v` 不能用于这一模式 |

人物可以对着商品静默佩戴或用手展示。提示词要求嘴唇自然闭合，画面里的人不对镜头讲话。

## 四步流程

选定形式并创建项目后，工作台会建立第一条视频草稿。在「我的项目」中搜索、切换或导入项目。在侧栏点「新增口播」或「新增旁白」时，可填写视频名称和台词。再次打开工作台会回到上次的项目、视频、步骤和分镜。

1. **准备素材。** 选择已有音色或上传参考录音，按需添加主播照片、商品图和真实卖点。可以先写台词、上传本地画面，生成时再配置 API Key。
2. **写文案。** 自己写，或使用「AI 帮我写」按商品图和卖点一次给出 1–5 条候选。选中一条用到当前视频。旁白带货会同时给出 3–4 个分镜：时间、景别、场景、动作、音效，以及从第 2 镜开始的转场。场景图可以生成、上传，或从本项目另一条里复用。点击右侧编号缩略图可逐镜预览、放大、确认或撤销确认。
3. **配音并做视频。** 先生成并试听克隆声音。口播默认 2–15 秒，阿里 `wan2.2-s2v` 最长 20 秒。时长合适、画面审核通过后，再提交视频。
4. **导出。** 选择保存位置，可修改自动建议的 MP4 文件名。成片和模型原片可以分别预览。装了 FFmpeg 时，对口型成片可以换回原配音并补上尾部静音；生成式视频默认保留模型自带音轨。旁白带货默认把清晰旁白和衰减后的环境声混在一起。也可以只保存模型原片。

成片不烧录字幕。口型需要人眼验收；换音轨不能修正口型。

## 快速开始

安装 [Go 1.27.4](https://go.dev/dl/)（与 `go.mod` 一致），然后：

```sh
git clone https://github.com/Ma-benjiang/digital-human-workbench.git
cd digital-human-workbench
go test ./...
go tool mygo dev
```

打开后进入「账号设置」，填入要用到的 Key：

| 环境变量名 | 服务 |
| --- | --- |
| `DASHSCOPE_API_KEY` | 阿里百炼：文案、场景图、声音复刻、Wan 视频 |
| `MINIMAX_API_KEY` | MiniMax：文案、生图、语音、H3 视频 |
| `VOLCENGINE_API_KEY` | 火山引擎：方舟对话 / 生图 / Seedance |

保存后会在线拉取该 Key 下可用的模型，可以搜索选择，也可以手动填写新型号或接入点 ID。四项能力（文案、生图、配音、视频）可以各自选不同厂商，并设成新项目的默认配置。

生成前会显示任务和服务商，确认后才会提交所需素材。

## 支持的模型

默认组合是阿里文案、生图、配音，加上 **MiniMax H3 Lite**、768P、9:16。

| 能力 | 阿里百炼 | MiniMax | 字节火山引擎 |
| --- | --- | --- | --- |
| 文案 | `qwen3.5-plus` / `qwen-vl-plus` / `qwen-plus`，可看图写稿 | `MiniMax-M2.7` | `doubao-seed-1-6` 等方舟对话模型 |
| 场景图 | `qwen-image-3.0-pro` | `image-01` | `doubao-seedream-5-0-260128` |
| 声音 | `qwen-audio-3.1-tts-plus` | `speech-2.8-hd` | `seed-icl-2.0` |
| 视频 | `wan2.2-s2v` 对口型，`wan3.0-video` | `MiniMax-H3-Lite` / `H3` / `Highspeed` / `Max` | `doubao-seedance-2-0-260128` |

阿里和火山的生图会关掉中间水印，避免成片叠两层水印。`wan2.2-s2v` 用场景图加配音锁住口型和原声，支持 480P / 720P，比例和时长跟随素材。Wan 3.0、H3、Seedance 会把完整台词写进提示词，并按配音秒数对齐。Seedance 的真人出镜需要供应商已授权的 `asset://` 肖像素材 ID。火山语音和方舟如果是两套 Key，配音可以改选阿里或 MiniMax。

## 中断、数据与导出

- 提交前保存输入快照。拿到云端任务 ID 后立即写入磁盘。重启后对已知任务只查询、只下载。
- 提交超时、无法确认云端是否已创建任务时，标记为「待确认」并禁止再次提交。到供应商控制台核对后，可以填回原任务 ID，或手动解锁。
- 暂停只停止本机等待，云端任务仍可能继续。在「任务记录」中按状态筛选，搜索项目或视频名称，查看结果或返回对应步骤和分镜恢复任务。
- 改了文案、场景或模型后，受影响的下游结果会过期，旧文件仍留在工程目录里。
- 工程数据目录固定为 `com.koubo.workbench`，和窗口标题分开。升级前会把配置和工程元数据备份到该目录的 `backups/`，最多保留 10 份。

FFmpeg 不打包进应用，启动时也不下载。导出时会依次查找你指定的路径、系统 PATH、Mac 常见安装位置和应用缓存。没有 FFmpeg 时，可以选择下载固定版本的 [ffmpeg-static b6.1.1](https://github.com/eugeneware/ffmpeg-static/releases/tag/b6.1.1)（校验 SHA-256）、自己选一个本机文件，或只保存模型原片。

## 从源码运行

```sh
go test ./...
go test -race ./...
go vet ./...
go tool mygo dev
go tool mygo build -platform darwin/universal,windows/amd64
```

Mac 构建产物是通用 `.app` 和 `.dmg`。Windows 构建产物是可执行文件和 NSIS 安装包；在 Mac 上交叉制作 Windows 安装包需要 `makensis`。输出在 `release/`，该目录不进入 Git。

往 `main` 推送或打开 Pull Request 时，`.github/workflows/desktop.yml` 会在 macOS 和 Windows 上跑测试并打包。发布见下一节。

开发时可以用 `KOUBO_DATA_DIR` 指定单独的数据目录，用 `KOUBO_TEST_SCREENSHOT` 把界面测试截到一个目录。

## 发布新版本

1. 把 `mygo.json` 的 `version` 改成新版本，例如 `0.2.0`。
2. 在 [CHANGELOG.md](CHANGELOG.md) 顶部加上 `## [0.2.0] - YYYY-MM-DD`，中英文各写一段。
3. 提交并推到 `main`，再推送同名标签：

```sh
git tag v0.2.0
git push origin v0.2.0
```

标签必须等于 `v` 加上 `mygo.json` 里的版本，否则发布工作流会直接停下。`.github/workflows/release.yml` 会分别构建 macOS 通用包和 Windows x64 安装包，校验通过后连同 `SHA256SUMS` 发布到该标签的 Release。

## 接口

- [MiniMax 视频创建](https://platform.minimax.cn/docs/api-reference/video-generation-v2-create) / [查询](https://platform.minimax.cn/docs/api-reference/video-generation-v2-query) / [生图](https://platform.minimax.cn/docs/api-reference/image-generation-generate) / [配音](https://platform.minimax.cn/docs/api-reference/speech-t2a-http)
- [阿里配音](https://help.aliyun.com/zh/model-studio/qwen-audio-tts-http-api) / [音色复刻](https://help.aliyun.com/zh/model-studio/voice-clone-design-http-api) / [Wan 视频](https://help.aliyun.com/zh/model-studio/wan3-video-generation-api-reference)
- [火山方舟](https://docs.volcengine.com/docs/ark) / [豆包语音复刻](https://docs.volcengine.com/docs/doubao-voice/http-chunked-sse-unidirectional-streaming-v3?lang=zh)
- [MyGo](https://github.com/egoist/mygo) / [原生 UI 文档](https://mygo.run/zh/docs/ui)

<div align="center">

[![Star History](https://api.star-history.com/svg?repos=Ma-benjiang/digital-human-workbench&type=Date)](https://www.star-history.com/#Ma-benjiang/digital-human-workbench&Date)

</div>
