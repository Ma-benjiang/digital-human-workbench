# 更新日志 / Changelog

## [0.2.0] - 2026-12-20

### 中文

重构供应商与模型配置，引入原生声画演绎流程、多样拍摄方式与浅/深色外观。

- **千问与 MiniMax 按需配置**：账号按千问和 MiniMax 分组，文案、生图、配音、视频四个环节由用户独立选择供应商与模型，移除旧厂商及兼容代码。
- **原生生成与参考音频**：真人口播和不出镜旁白均支持逐条选择原生发声或参考音频（本地 WAV/MP3 或配音模型合成），视频模型一次生成完整声画，审片后直接校验导出 MP4（不烧录字幕、不二次压制）。
- **多样拍摄与样片对比**：真人口播新增自然演绎（支持动作示范参考视频、1–3 条风格样片与 FFmpeg 技术分推荐）、指定首尾帧、千问原片修改与向后续拍，以及 `MiniMax-H3` 768P 样片 7 天内提升至 2K；旁白支持单图与 3–4 镜逐镜编辑。
- **审片与工作台体验**：新增预览前后 1 秒循环检查、上一版视频对比与一键恢复、浅色/深色主题切换并记忆、自动恢复上次项目/视频/步骤，以及可搜索的项目列表与任务记录；提升高对比度、大字号与键盘无障碍支持。

### English

Streamlined provider setup around Qwen and MiniMax, with native audiovisual generation, expanded shooting modes, and light/dark appearance.

- **Independent Qwen & MiniMax setup**: Accounts are grouped under Qwen and MiniMax with per-stage model selection for script, image, speech, and video, removing legacy vendor compatibility code.
- **Native speech & reference audio**: Both talking-head and off-screen narration videos support per-video native speech or reference audio (local WAV/MP3 or synthesized guide). Cloud video models generate picture and sound together, and export copies the approved MP4 with SHA-256 verification (no burned-in subtitles or re-encoding).
- **Expanded shooting & take review**: Talking-head videos add natural performance (optional motion-reference clip, 1–3 style takes with FFmpeg technical scoring), first/last frames, Qwen source-video edit/extend, and 7-day `2K` regeneration for `MiniMax-H3` `768P` takes; off-screen narration supports single-image mode and per-shot 3–4 frame storyboard editing.
- **Review & workspace UX**: Added ±1 s loop inspection, previous-version compare/restore, remembered light/dark themes, auto-resume of the last project/video/step, searchable projects and task history, and improved keyboard accessibility, high contrast, and large-text readability.

## [0.1.0] - 2026-12-17

### 中文

首次发布本地桌面应用，支持 macOS 通用包和 Windows x64。

- 真人口播带货：主播出镜、克隆声音、对口型或生成式视频。
- 不出镜旁白带货：3–4 个场景一次生成，五种机内转场，旁白与环境声混音。
- 阿里百炼、MiniMax 各一把 API Key，密钥留在系统钥匙串。
- 文案、图片、配音、视频分步审核，云端任务可在重启后继续查询和下载。

### English

First desktop release, with a macOS universal disk image and a Windows x64 installer.

- Talking-head product videos: on-camera host, cloned voice, lip sync or generative video.
- Voiceover product videos: 3–4 scenes in one generation, five in-camera transitions, narration mixed with ambience.
- One API key each for Alibaba Model Studio and MiniMax, stored in the system keychain.
- Script, image, voice, and video are reviewed as separate steps. A cloud task can be queried and downloaded again after a restart.
