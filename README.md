<div align="center">

<img src="resources/icon.png" alt="数字人口播工作台" width="120">

# 数字人口播工作台

### 在自己电脑上，四步制作商品短视频

选择真人口播或不出镜旁白，为每条视频选择原生生成或参考音频。视频模型一次生成画面和声音，审片通过后直接导出 MP4。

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
| **按需连接账号** | 千问、MiniMax 各使用一把 Key，保存在 macOS 钥匙串或 Windows 凭据管理器，工程文件里不写明文密钥。 |
| **浅色与深色模式** | 点击右上角的太阳或月亮切换外观。工作台会在本机记住你的选择。 |
| **逐步确认** | 编辑台词，按需试听参考音频，确认画面和视频后再导出。 |
| **断点可恢复** | 云端任务 ID 立刻落盘。软件关掉之后，已知任务只查询和下载，不会重新创建。提交结果不确定时会锁住，避免重复扣费。 |
| **素材预览** | 右侧按原比例显示图片和视频。点击场景图或分镜图放大查看，按 Esc 返回。台词按约 4.5 字/秒估算，另计换气和停顿。 |
| **单条做完再导出** | 导出时校验文件内容，保留审核通过的视频画面和声音。 |

## 两种成片

| | 真人口播带货 | 不出镜旁白带货 |
| --- | --- | --- |
| 素材 | 主播正面照或出镜场景图，可附商品图 | 商品图或分镜图，可附静默展示商品的模特照 |
| 画面 | 主播按台词自然演绎，可指定动作 | 商品单图或 3–4 镜，整段交给视频模型生成 |
| 声音 | 主播说出台词，表情、口型与人声同步 | 画外旁白和环境声，入画人物保持静默 |

每条视频分别保存声音选择。

- **原生生成**。视频模型根据台词直接生成声音。只需视频服务即可搭配手写台词和自备画面使用。
- **参考音频**。可上传 WAV 或 MP3，也可用已配置的配音模型结合已有音色 ID 或克隆音色合成。试听并确认后，视频模型结合台词，参考音频的音色、语速和停顿重新生成声音。

## 四步流程

1. **准备素材**。创建项目后添加照片和商品卖点。工作台统一使用 9:16 竖屏。已有场景图或分镜图可在第 3 步上传。
2. **台词与声音**。手写台词或用「AI 帮我写」生成 1–5 条候选。选择声音方式。旁白可填写环境声与配乐要求。
3. **画面与视频 / 分镜与视频**。真人可用主播原照、自备或生成的场景图，选择时长和 1–3 条演绎样片。旁白可在单图和多分镜之间切换，多镜须逐张确认，每镜至少 2 秒。自动时长根据台词或参考音频实长规划，也可指定时长。确认提交后由外部服务生成视频。
4. **审片与导出**。核对台词、尾句、口型、包装和镜头衔接。确认选中的视频后点击「导出当前视频 (MP4)」。切换样片后需重新确认。

## 快速开始

安装 [Go 1.27.4](https://go.dev/dl/)（与 `go.mod` 一致），然后：

```sh
git clone https://github.com/Ma-benjiang/digital-human-workbench.git
cd digital-human-workbench
go test ./...
go tool mygo dev
```

在「账号设置」保存所用供应商的 API Key，分别为文案、生图、配音、视频选择供应商和模型。生图、配音和视频可直接从内置列表选择，文案模型支持查询或输入。所有功能初始留空，保存后供所有项目使用。只配置视频即可使用自备图片、台词和参考音频。

## 支持的模型

| 功能 | 千问 | MiniMax |
| --- | --- | --- |
| 文案 | 千问文本或视觉模型，有商品图时需支持看图 | MiniMax 文本模型 |
| 生图 | 支持商品参考图的千问生图模型 | image-01 支持人像参考 |
| 配音 | Qwen Audio 3.1 和 3.0，各有 Plus、Flash | Speech 2.8 HD、Turbo |
| 视频 | wan3.0-video、wan3.0-video-prime、happywan、happywan-prime | MiniMax-H3、MiniMax-H3-Highspeed、MiniMax-H3-Lite、MiniMax-H3-Max |

成片固定为 9:16 竖屏。MiniMax 指定首尾帧时请使用 9:16 竖图，HappyWan 修改和续拍时请提供 9:16 竖屏原片。多分镜自动时长按每镜至少 2 秒计算。更换全局型号后，可以继续导出已确认的视频。

万相 3.0 成片最长 30 秒，参考音频最长 15 秒。HappyWan 最长 45 秒，MiniMax H3 最长 15 秒。千问使用按量付费 API Key，应用已内置国内服务地址。[千问接入说明](https://platform.qianwenai.com/docs/developer-guides/getting-started/regions)

## 中断、数据与导出

- 提交前保存输入快照。拿到云端任务 ID 后立即写入磁盘。重启后对已知任务只查询、只下载。
- 提交超时、无法确认云端是否已创建任务时，标记为「待确认」并禁止再次提交。到供应商控制台核对后，可以填回原任务 ID，或手动解锁。
- 暂停只停止本机等待，云端任务仍可能继续。在「任务记录」中按状态筛选，搜索项目或视频名称，查看结果或返回对应步骤和分镜恢复任务。
- 改了文案、场景或模型后，受影响的下游结果会过期，旧文件仍留在工程目录里。
- 工程数据目录为 com.koubo.workbench。功能模型保存在 models.json，密钥由系统密钥库保管。
- FFmpeg 用于检查动作参考视频和辅助比较演绎样片。导出直接复制已审核的 MP4。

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
- [千问配音](https://platform.qianwenai.com/docs/models/model-list-speech-synthesis) / [音色复刻](https://platform.qianwenai.com/docs/developer-guides/speech/voice-cloning) / [万相 3.0](https://platform.qianwenai.com/docs/api-reference/video-generation/wan30-video/create-task) / [HappyWan](https://platform.qianwenai.com/docs/api-reference/video-generation/happywan-video/create-task)
- [MyGo](https://github.com/egoist/mygo) / [原生 UI 文档](https://mygo.run/zh/docs/ui)

<div align="center">

[![Star History](https://api.star-history.com/svg?repos=Ma-benjiang/digital-human-workbench&type=Date)](https://www.star-history.com/#Ma-benjiang/digital-human-workbench&Date)

</div>
