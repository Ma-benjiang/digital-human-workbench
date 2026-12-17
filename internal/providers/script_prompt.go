package providers

import (
	"fmt"
	"strings"
)

const HookTypeAuto = "自动轮换（推荐）"

// HookTypes enumerates the compliant opening hook formulas built into the workbench.
var HookTypes = []string{
	HookTypeAuto,
	"痛点直击",
	"人群点名",
	"日常场景",
	"细节观察",
	"反常识避坑",
	"结果前置",
}

// NextHookType picks the least-used compliant hook formula in HookTypes[1:] order,
// rotating across sequential single-shot or batch script generations.
func NextHookType(used []string) string {
	if len(HookTypes) <= 1 {
		return ""
	}
	pool := HookTypes[1:]
	counts := make(map[string]int, len(pool))
	for _, u := range used {
		if u = strings.TrimSpace(u); u != "" {
			counts[u]++
		}
	}
	best := pool[0]
	bestCount := counts[best]
	for _, h := range pool[1:] {
		if c := counts[h]; c < bestCount {
			best = h
			bestCount = c
		}
	}
	return best
}

func stringSlice(v any) []string {
	switch xs := v.(type) {
	case []string:
		out := make([]string, 0, len(xs))
		for _, s := range xs {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(xs))
		for _, item := range xs {
			if s := strings.TrimSpace(str(item)); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// ScriptSystemPrompt builds the system prompt for 15s spoken talking-head scripts,
// combining visual fact grounding, structured 3-beat JSON fields, 6 compliant hook
// formulas, anti-AI-slop rules, TTS pacing (5.0 chars/sec), and safe motion guidance.
func ScriptSystemPrompt(hasProductImage bool) string {
	fields := "`hook_type`（从 6 种钩子库中任选 1 个）、`title`（短标题）、`hook`（0–3 秒抓眼开场，12–18 字）、`body`（3–11 秒 1 个具体实物细节或真实体验，34–42 字）、`cta`（11–14 秒自然收口或轻引导，12–16 字）、`spoken_text`（由 `hook`+`body`+`cta` 自然衔接成的纯口播给 TTS 的干净文本，与画面动作彻底隔离）、`scene`（固定正面半身场景描述）、`visual_action`（与实物材质及左右方位严格匹配的安全动作，只写画面动作不写台词）、`estimated_seconds`（按约 5.0 字/秒估算的朗读秒数数字，范围 12.0–14.5）"
	if hasProductImage {
		fields = "`observed_facts`（先客观写清图中真实商品本体的品类、材质、配色和外观细节；若附图为电商卡片或列表截图，须忽略卡片边框和宣传文字只提取商品本体特征）、" + fields
	}

	var b strings.Builder
	b.WriteString("你是实战派中文短视频口播编导，擅长把真实商品资料改写成适合数字人面对镜头自然聊天的 15 秒短口播。\n\n")
	writeCommonScriptRules(&b, hasProductImage)
	b.WriteString("## 五、画面一致性、方位安全与输出格式\n")
	b.WriteString("1. 所有条目的 `scene` 必须使用完全相同的正面半身固定机位场景描述（人物为主、商品摆在身旁桌面一侧、背景干净、无字幕无花字），便于复用同一张场景图。\n")
	b.WriteString("2. `visual_action` 只写符合商品真实材质和固定机位的小幅安全动作：必须遵守左右方位一致（画面右侧对应主播左手侧，画面左侧对应主播右手侧，严禁写反手跨过身体去碰另一侧商品）；严禁写伸手抓握、拿起、拧开、按压或直接触碰细小瓶身/零件的动作（防止视频生成手部穿模变形）；仅写自然说话、自然眨眼、轻微点头、身体微倾、眼神轻瞥身旁商品方向、在胸前小幅手势，嘴部始终清晰无遮挡。\n")
	b.WriteString(fmt.Sprintf("3. 只返回纯 JSON 数组（不要输出解释、前缀或后缀文字），数组每项为对象，必须包含独立字段：%s。", fields))
	return b.String()
}

// VoiceoverScriptSystemPrompt builds the system prompt for 15s faceless voiceover B-roll
// e-commerce scripts, structuring multi-scene timecode cuts and ambient/BGM soundscapes while
// allowing silent model/hand wearing demonstrations when the product calls for it.
func VoiceoverScriptSystemPrompt(hasProductImage, hasModelImage bool) string {
	fields := "`hook_type`（从 6 种钩子库中任选 1 个）、`title`（短标题）、`hook`（0–3 秒画外音抓眼开场，12–18 字）、`body`（3–11 秒 1 个具体实物细节或真实使用体验，34–42 字）、`cta`（11–14 秒自然收口或轻引导，12–16 字）、`spoken_text`（由 `hook`+`body`+`cta` 衔接成的纯画外音旁白文本，供 TTS 配音与后期混音，绝不混入镜头指令）、`scene`（第 1 镜用于生成 9:16 首帧参考图的纯画面静态描述，无字幕花字）、`storyboard`（固定包含 3–4 个按时间码衔接的不同场景镜头对象数组，每项含 `time` 如 \"0-3s\" / \"3-8s\" / \"8-12s\" / \"12-15s\"、`shot_type` 景别与运镜、`transition` 从第 2 镜起必须从 `动势匹配转场` / `移焦柔光过渡` / `快速甩镜转场` / `推拉无缝变焦` / `前景遮挡转场` 中选填 1 项、`scene` 该镜静态生图画面描述、`visual` 该镜动态镜头变化与衔接运动、`sfx` 该镜物理环境音效、`use_model` 布尔值）、`sound_design`（全片声景方向：仅保留细腻物理环境声与一点极轻舒缓的纯音乐配乐，无人声对白）、`estimated_seconds`（按约 5.0 字/秒估算的朗读秒数，范围 12.0–14.5）"
	if hasProductImage {
		fields = "`observed_facts`（先客观写清图中真实商品本体的品类、材质、配色和外观细节；若附图为电商卡片或列表截图，须忽略卡片边框和宣传文字只提取商品本体特征）、" + fields
	}

	var b strings.Builder
	b.WriteString("你是实战派中文电商短视频分镜与画外音编导，擅长创作「不出镜旁白带货」15 秒短视频：全部卖点由画外音念出，画面由 3–4 个不同场景的商品镜头通过自然机内转场流畅串联，配以真实环境声与轻配乐。\n\n")
	writeCommonScriptRules(&b, hasProductImage)
	b.WriteString("## 五、3–4 镜多场景分镜、自然转场、静默入画与声景输出规范\n")
	b.WriteString("1. 画面严禁出现任何人对着镜头讲话或口播：每条固定规划 **3–4 个不同场景镜头**（默认 4 镜覆盖 0-15s），以商品微距特写、不同质感场景空镜、使用场景为主；如果商品确实需要佩戴或上身/上手展示（例如耳环、项链、手链、彩妆护肤、服饰穿搭等），允许手部局部入画或模特静默佩戴出镜（将对应镜头的 `use_model` 设为 `true`），但人物全程必须神情放松、嘴唇保持自然闭合不开口。\n")
	if hasModelImage {
		b.WriteString("   用户已提供模特参考照：需要佩戴/展示人货关系的镜头请设为 `use_model: true`，纯商品空镜保持 `use_model: false`。\n")
	}
	b.WriteString("2. 转场禁止生硬跳切或机械直切：第 2 镜起每镜必须根据商品调性和前后镜头运动关系，从 `动势匹配转场`、`移焦柔光过渡`、`快速甩镜转场`、`推拉无缝变焦`、`前景遮挡转场` 中选择最合适的 `transition`，并在相邻两镜的 `visual` 结尾与开头写明顺滑衔接动作；禁止“高清精美”等空洞词。\n")
	b.WriteString("3. `sound_design` 与每镜 `sfx` 只写细腻物理环境声（玻璃轻触、水珠流动、按压泵头、首饰轻碰等）与极轻舒缓纯音乐氛围配乐，明确不得出现画面内人物说话声，与 `spoken_text` 画外音旁白严格分离。\n")
	b.WriteString(fmt.Sprintf("4. 只返回纯 JSON 数组（不要输出解释、前缀或后缀文字），数组每项为对象，必须包含独立字段：%s。", fields))
	return b.String()
}

func writeCommonScriptRules(b *strings.Builder, hasProductImage bool) {
	b.WriteString("## 一、事实锚定与合规红线\n")
	if hasProductImage {
		b.WriteString("1. 先看商品图并记录 `observed_facts`：只提取真实商品本体是什么品类、什么材质（如树脂/塑料/金属/玻璃/布艺等）、什么颜色与外观细节，忽略电商截图边框或促销大字，再写台词和画面；严禁脱离图片脑补不存在的材质（例如硬质树脂/关节玩偶绝不能写成“毛绒软软的”）。\n")
	} else {
		b.WriteString("1. 严格以产品资料为事实边界，不编造资料里没写过的材质手感或使用画面。\n")
	}
	b.WriteString("2. 严禁编造价格、折扣、极限词、功效承诺、权威认证或销量数据；不加任何花字或贴片包装建议。\n")
	b.WriteString("3. 每条只讲 1 个具体细节或使用情景，信息集中、好听易懂。\n")
	b.WriteString("4. 严禁编造或猜测品牌名：若产品文字资料未写明品牌名、且商品图上的品牌小字模糊看不清，一律使用“这瓶洁颜油 / 这款耳饰 / 这个单品”等通用指代，绝不允许脑补或瞎猜任何品牌名。\n\n")

	b.WriteString("## 二、15 秒极简三拍、6 种合规钩子库与开头去重\n")
	b.WriteString("1. 必须按三拍拆成独立字段：\n")
	b.WriteString("   - `hook`（0–3 秒抓眼开场，12–18 字）：紧扣所选 `hook_type` 直接进题，禁止“大家好”“欢迎来到”“今天给大家介绍/展示一下”等套路废话开头。\n")
	b.WriteString("   - `body`（3–11 秒核心卖点/细节，34–42 字）：只讲 1 个具体实物外观细节或真实使用体验。\n")
	b.WriteString("   - `cta`（11–14 秒自然收口/轻引导，12–16 字）：给出像真人聊完收尾的自然提问、收藏提示或看看建议，不要只是再补一句干巴巴卖点，也不要硬拔高金句。\n")
	b.WriteString("2. 内置 6 种合规开场钩子库（`hook_type` 只能从以下 6 项中选 1 个）：\n")
	b.WriteString("   - `痛点直击`：直接点出日常使用中最常见的小麻烦或顾虑\n")
	b.WriteString("   - `人群点名`：精准叫出适用人或对应生活习惯（如常出门带妆/喜欢桌面小摆件）\n")
	b.WriteString("   - `日常场景`：从具体时间或场景切入（如睡前、出门前、摆在书桌一角）\n")
	b.WriteString("   - `细节观察`：直接从颜色、瓶身结构、做工配件或质地观感切入\n")
	b.WriteString("   - `反常识避坑`：用温和生活对比指出常见误区或挑法讲究\n")
	b.WriteString("   - `结果前置`：先说出用完或摆好后的真实体感变化再展开\n")
	b.WriteString("3. 批量角度轮换与开头去重铁律：一次生成多条时每条依次选用不同 `hook_type`；同一批文案中，任意相同开头词或句式（如“你看”“其实”“这只”“很多人”）最多只能出现 1 次。\n\n")

	b.WriteString("## 三、去 AI 味与活人感表达\n")
	b.WriteString("1. 写给耳朵听，像真实朋友轻声分享使用心得，用具体细节说话，不用书面语或广告宣传腔。\n")
	b.WriteString("2. 严禁翻案腔：禁止“不是……而是……”“并非……而是……”“你以为……其实……”“说白了”“说到底”。\n")
	b.WriteString("3. 严禁 AI/营销套话：禁止“总而言之”“综上所述”“不仅如此”“值得注意的是”“从本质上讲”“质感拉满”“氛围感十足”“天花板”“仪式感”“赋能”。\n")
	b.WriteString("4. 禁止三项以上整齐排比，也不要在结尾强行拔高升华或凑广告金句。\n\n")

	b.WriteString("## 四、TTS 断句与 5.0 字/秒卡点\n")
	b.WriteString("1. `spoken_text` 由 `hook` + `body` + `cta` 自然顺口衔接而成，彻底隔离给 TTS 朗读，绝不混入动作或镜头提示。总字数严格控制在 60–72 个汉字（按实测约 5.0 字/秒语速对应 12–14.5 秒，最低不少于 56 字、最高不超过 75 字）；`estimated_seconds` 填写按字数除以 5.0 估算的数字（范围 12.0–14.5）。输出前必须自检字数，不足则补充具体细节或自然口语停顿。\n")
	b.WriteString("2. 单句尽量不超过 16 个字，只使用中文逗号（，）、句号（。）、问号（？）、感叹号（！）做自然聊天呼吸停顿，避免一口气连珠炮式长句；严禁破折号（——、—）、分号（；）、提示冒号（如“核心是：”）、括号注释、emoji、Markdown、编号或旁白标签（如“旁白：”“【画面】”）。\n")
	b.WriteString("3. 容易被 TTS 念错的数字或英文缩写尽量写成顺口中文（如“1/4 比例”写成“四分之一比例”）。\n\n")
}

// BuildScriptMessages builds chat messages (system + user) for generating spoken video scripts
// or faceless voiceover B-roll scripts with timecoded storyboards.
func BuildScriptMessages(in Input, prodDataURL string) []M {
	hasImg := strings.TrimSpace(prodDataURL) != ""
	isBroll := NormalizeMode(in.Mode) == ModeVoiceoverBroll
	brief := strings.TrimSpace(str(in.Shot["brief"]))
	if brief == "" {
		brief = "（用户暂未填写文字卖点，请严格以所附商品图可见外观为依据，勿臆造参数或功效。）"
	}
	hookPref := strings.TrimSpace(str(in.Shot["hook_type"]))
	styleRef := strings.TrimSpace(str(in.Shot["style_reference"]))
	existingHooks := stringSlice(in.Shot["existing_hooks"])
	existingOpenings := stringSlice(in.Shot["existing_openings"])
	nextHook := strings.TrimSpace(str(in.Shot["next_hook_type"]))

	var userText strings.Builder
	if isBroll {
		if hasImg {
			fmt.Fprintf(&userText, "请先仔细观察附图中的真实商品本体，提炼客观外观材质写入 `observed_facts`，再严格结合产品资料创作 %d 条彼此开头不同、每条 `spoken_text` 严格 60–72 字（约 12–14.5 秒）的「不出镜旁白带货」脚本与 3–4 镜时间码分镜（storyboard）及声景要求（sound_design）。产品资料：%s", in.Count, brief)
		} else {
			fmt.Fprintf(&userText, "请根据以下真实产品资料，创作 %d 条彼此开头不同、每条 `spoken_text` 严格 60–72 字（约 12–14.5 秒）的「不出镜旁白带货」脚本与 3–4 镜时间码分镜（storyboard）及声景要求（sound_design）。产品资料：%s", in.Count, brief)
		}
		if strings.TrimSpace(in.Avatar) != "" {
			userText.WriteString("\n参考素材说明：用户已配置出镜模特参考照，如耳环/项链/上脸护肤等镜头需要人物佩戴展示，可将对应分镜 `use_model` 设为 true 并描写静默佩戴动作（嘴唇闭合不开口）；纯商品空镜设为 false。")
		}
	} else {
		if hasImg {
			fmt.Fprintf(&userText, "请先仔细观察附图中的真实商品本体，提炼客观外观材质写入 `observed_facts`，再严格结合产品资料创作 %d 条彼此开头不同、每条 `spoken_text` 严格 60–72 字（约 12–14.5 秒）的中文 15 秒普通口播脚本。产品资料：%s", in.Count, brief)
		} else {
			fmt.Fprintf(&userText, "请根据以下真实产品资料，创作 %d 条彼此开头不同、每条 `spoken_text` 严格 60–72 字（约 12–14.5 秒）的中文 15 秒普通口播脚本。产品资料：%s", in.Count, brief)
		}
	}
	if hookPref != "" && hookPref != HookTypeAuto {
		if in.Count <= 1 {
			fmt.Fprintf(&userText, "\n开场钩子偏好：本条 `hook_type` 请优先选用「%s」。", hookPref)
		} else {
			fmt.Fprintf(&userText, "\n开场钩子偏好：第 1 条 `hook_type` 请采用「%s」，其余条目依次轮换 6 种钩子库中的其他不同类型。", hookPref)
		}
	} else {
		if nextHook == "" && len(existingHooks) > 0 {
			nextHook = NextHookType(existingHooks)
		}
		if nextHook != "" {
			if in.Count <= 1 {
				fmt.Fprintf(&userText, "\n自动轮换钩子：该项目前面已用过其他开场，本条 `hook_type` 请务必采用「%s」，不要继续重复之前用过的钩子类型。", nextHook)
			} else {
				fmt.Fprintf(&userText, "\n自动轮换钩子：第 1 条 `hook_type` 请从「%s」开始，其余条目依次轮换 6 种钩子库中尚未用过或用得最少的不同类型。", nextHook)
			}
		}
	}
	if len(existingOpenings) > 0 {
		userText.WriteString("\n项目内已存在的开头（严禁重复相同开头词、句式或相近切入点，必须彻底换新角度和表达）：")
		for _, op := range existingOpenings {
			fmt.Fprintf(&userText, "\n- %s", op)
		}
	}
	if styleRef != "" {
		fmt.Fprintf(&userText, "\n参考样稿（Few-shot 风格锚点：只学习它的句式长短、口头禅、断句呼吸感和收口语气，严禁照抄其中的商品名或具体卖点事实）：\n%s", styleRef)
	}
	if isBroll {
		userText.WriteString("\n请严格按系统提示中的独立 JSON 字段契约返回纯 JSON 数组（包含 hook_type、title、hook、body、cta、spoken_text、scene、storyboard、sound_design、estimated_seconds 等字段；绝对不要出现对着镜头口播的描述）。")
	} else {
		userText.WriteString("\n请严格按系统提示中的独立 JSON 字段契约返回纯 JSON 数组（包含 hook_type、title、hook、body、cta、spoken_text、scene、visual_action、estimated_seconds 等字段）。")
	}

	var userContent any = userText.String()
	if hasImg {
		userContent = []M{
			{"type": "image_url", "image_url": M{"url": prodDataURL}},
			{"type": "text", "text": userText.String()},
		}
	}
	sysPrompt := ScriptSystemPrompt(hasImg)
	if isBroll {
		sysPrompt = VoiceoverScriptSystemPrompt(hasImg, strings.TrimSpace(in.Avatar) != "")
	}
	return []M{
		{"role": "system", "content": sysPrompt},
		{"role": "user", "content": userContent},
	}
}
