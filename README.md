# 数字人口播工作台

使用 MyGo 原生 UI 和 Go 的本地桌面应用，支持 macOS（Apple Silicon / Intel）及 Windows x64。制作过程直接调用供应商 HTTP API，不依赖 Codex、MCP、Node 或 Python。

## 核心特点

- **只接三家主流服务，每家 1 个统一 API Key**：仅支持 **阿里百炼**（`DASHSCOPE_API_KEY`）、**MiniMax**（`MINIMAX_API_KEY`）与 **字节火山引擎**（`VOLCENGINE_API_KEY`，兼容读取旧 `ARK_API_KEY`），移除其他厂商；保存 Key 后自动在线查询可用模型并按能力归类，支持搜索选择或手动输入任意新型号与接入点 ID。
- **双创作模式**：支持「真人口播带货」（真人出镜对口型）与「不出镜旁白带货」（3–4 张不同场景分镜无缝切换 + 环境声/配乐轻混旁白），新建项目时选择并锁定模式。
- **4 步引导式口播工作台**：面向非技术主播，按「1. 准备素材 → 2. 写文案与选场景 → 3. 配音与做视频 → 4. 导出成品」清晰引导，带字数与预计语速提醒、右侧 9:16 竖屏实时预览。

## 使用流程

1. 打开 App，在「账号设置」填入要用到服务商的 API Key（每家仅 1 个，保存在 macOS Keychain / Windows Credential Manager），挑选快捷套餐或自由组合四项能力，可设为新项目默认配置。
2. 点击「新建项目」选择「真人口播带货」或「不出镜旁白带货」，上传主播正面照（或可选静默佩戴模特照）、10–20 秒参考录音（或填写已有音色 ID）与商品图片，填写商品真实卖点。
3. 在第 2 步撰写文案，或由 AI 一次生成 1–5 条候选口播文案进入候选池挑选（点「用到当前这条」或「加入视频列表」，建议 60–72 字，按实测约 5.0 字/秒对应 12–14.5 秒；已内置看图事实锚定 `observed_facts`、独立三拍字段 `hook`/`body`/`cta`/`spoken_text`/`visual_action`/`estimated_seconds`、6 种合规开场钩子库与跨次避重、`style_reference` 样稿仿写、防穿模安全动作与关闭推理模型冗余深度思考），可通过 AI 生成、从已有条目复用或本地上传场景图/分镜图。
4. 在第 3 步先生成并试听本人克隆配音（默认接受 2–15 秒；选用阿里 `wan2.2-s2v` 对口型可到 20 秒），再在当前条目生成视频并审核。
5. 在第 4 步选择导出文件夹。检测到 FFmpeg 时默认开启「自动防偏移」音轨策略：对口型模型（`wan2.2-s2v`）自动换回无损原配音并补齐尾段静音，生成式视频模型默认保留自带同步音轨以防口型漂移（也支持手动切换，可选整条文字字幕）；无 FFmpeg 时也可直接保存模型原片。

素材与产物复制到工程目录，工程文件不写入任何明文密钥。导入旧版配置时会自动将历史 `wan`／`doubao`／`seedance` 迁移为统一三家标识并清理已移除供应商配置。

人物保持主画面，商品辅助展示。当前字幕为整条文案展示，不包含逐字时间轴；口型必须人工验收，音轨替换不能修复口型错误。

## 支持厂商与模型

| 能力 | 阿里百炼 (`DASHSCOPE_API_KEY`) | MiniMax (`MINIMAX_API_KEY`) | 字节火山引擎 (`VOLCENGINE_API_KEY`) |
| --- | --- | --- | --- |
| 文案 | `qwen3.5-plus` / `qwen-vl-plus` / `qwen-plus` 等（支持看图写稿） | `MiniMax-M2.7` (`chatcompletion_v2`) | `doubao-seed-1-6` 等方舟对话接口 |
| 场景图 | `qwen-image-3.0-pro` | `image-01`（`subject_reference`） | `doubao-seedream-5-0-260128` |
| 声音复刻／配音 | `qwen-audio-3.1-tts-plus` | `speech-2.8-hd` | `seed-icl-2.0` |
| 口播视频 | `wan2.2-s2v`（音频驱动对口型）／`wan3.0-video` | `MiniMax-H3-Lite` / `H3` / `Highspeed` / `Max` | `doubao-seedance-2-0-260128` |

默认配置为：阿里文案 / 生图 / 配音 + **MiniMax H3 Lite**、768P、9:16。阿里与火山引擎生图均关闭中间产物水印以避免成片叠双水印，生图提示词会自动过滤原图杂物与电商卡片宣传字样。不同模型的分辨率会做本地校验：选用阿里 `wan2.2-s2v` 时直接以场景图和配音驱动口型，严格锁定画面与原声（支持 480P / 720P，比例与时长自动跟随素材）；使用音画同出模型（MiniMax H3 / Wan 3.0 / Seedance 2.0）时会自动将完整台词写入提示词并按配音时长匹配秒数。上传商品图后，支持识图的文案模型会自动看图写稿并关闭非必须的深度思考以提速（不支持识图或拒收关闭思考参数的模型会仅按需自动回退）。Seedance 真人场景需要填写供应商已授权的 `asset://` 肖像素材 ID；若火山控制台将语音技术与方舟分成两套密钥，建议配音改选阿里百炼或 MiniMax。

计费操作必须点击「生成」弹窗确认。单条预估价可在「账号设置 → 高级设置」选填，未填写时显示「费用未知」，实际以供应商账单为准。

## 中断与恢复

- 提交前保存输入快照；取得云端任务 ID 后立即落盘。
- 已知任务在重启后只查询并下载，下载失败可再次恢复，不重新创建任务。
- 如果提交超时且无法确定是否创建任务，标记「待确认」，阻止再次提交。核实控制台后关联原任务 ID，或明确解除锁定。
- 暂停仅停止本地等待，云端任务可能继续运行。未完成任务保留在「任务记录」中，可点击「继续未完成任务」。
- 修改文案、场景或模型会使受影响的下游产物过期，旧文件保留。

## 数据存储与升级保护

- **数据目录与界面显示名彻底解耦**：新装的数据与缓存目录永久固定为 `com.koubo.workbench`（与 `mygo.json` 中的 `identifier` 及系统密钥库服务名一致），以后即使更改应用显示名称，也不会新建空目录导致数据“消失”。
- **历史目录自动兼容与防分裂合并**：启动时依次兼容读取 `com.koubo.workbench`、`口播工作台`、`数字人口播工作台` 等历史目录，不移动已有工程文件（保护绝对路径与 SHA-256 校验），并自动合并分散目录中缺失的工程索引与全局默认配置。
- **跨版本升级前自动备份**：每次版本号或数据结构升级时，启动前自动将顶层配置与各工程 JSON 元数据备份到 `<数据目录>/backups/`（最多保留最近 10 份），同时记录 `storage-meta.json`。
- **开发约束**：后续迭代严禁修改 `mygo.json` 的 `identifier`（`com.koubo.workbench`）或系统密钥库服务名，也不得将数据目录重新绑定到可变的应用显示名称。

## FFmpeg

不随安装包附带，不在启动时下载。依次检测用户选择、系统 PATH、Mac 常见安装目录与应用缓存。

缺少时可由用户决定「一键下载合成组件」「选择本机文件」或只保存模型原片。点击下载后从固定版本的 [ffmpeg-static](https://github.com/eugeneware/ffmpeg-static/releases/tag/b6.1.1) 获取对应平台文件并校验 SHA-256，取消或校验失败不会覆盖已有文件。

## 开发与构建

需要 Go 1.27.4（见 `go.mod`）。

```sh
go test ./...
go test -race ./...
go vet ./...
go tool mygo dev
go tool mygo build -platform darwin/universal,windows/amd64
```

Mac 构建生成通用 `.app` 和 `.dmg`；Windows 构建生成可执行文件和 NSIS 安装程序（Mac 跨平台生成 Windows 安装程序需安装 `makensis`）。成品位于 `release/`。

默认构建为本地测试版本：Mac 使用 ad hoc 签名，尚未公证；Windows 未配置发布者签名。`.github/workflows/desktop.yml` 在 macOS 和 Windows 分别运行测试与打包。`KOUBO_DATA_DIR` 可指定隔离数据目录；`KOUBO_TEST_SCREENSHOT` 可输出界面测试截图（支持目录多页输出）。

## 接口参考

- [MiniMax 视频创建](https://platform.minimax.cn/docs/api-reference/video-generation-v2-create) / [查询](https://platform.minimax.cn/docs/api-reference/video-generation-v2-query) / [生图 image-01](https://platform.minimax.cn/docs/api-reference/image-generation-generate) / [配音](https://platform.minimax.cn/docs/api-reference/speech-t2a-http)
- [阿里配音](https://help.aliyun.com/zh/model-studio/qwen-audio-tts-http-api) / [音色复刻](https://help.aliyun.com/zh/model-studio/voice-clone-design-http-api) / [Wan 视频](https://help.aliyun.com/zh/model-studio/wan3-video-generation-api-reference)
- [火山方舟 Seedream / Seedance](https://docs.volcengine.com/docs/ark) / [豆包语音复刻](https://docs.volcengine.com/docs/doubao-voice/http-chunked-sse-unidirectional-streaming-v3?lang=zh)
- [MyGo 原生 UI](https://mygo.run/zh/docs/ui)
