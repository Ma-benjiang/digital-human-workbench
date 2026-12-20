package providers

import (
	"fmt"
	"math"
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

const scriptFields = "`hook_type`（从 6 种钩子库中选 1 个）、`title`（短标题）、`hook`（自然开场）、`body`（一个具体细节或真实情景）、`cta`（自然收口）、`spoken_text`（把前三段顺口连成供 TTS 朗读的纯台词，不含动作或镜头指令）、`estimated_seconds`（包含停顿的估计朗读秒数，数字）"
const observedFactsField = "`observed_facts`（仅记录能从商品图确认的本体与包装细节，不确定的材质、规格和小字留空）、"

func scriptSeconds(n int) int {
	if n > 0 {
		return n
	}
	return 15
}

func scriptPace(seconds int) (chars, timing string) {
	seconds = scriptSeconds(seconds)
	if seconds == 15 {
		return "建议 48–56 个汉字", "总计目标 12–14.5 秒"
	}
	low := int(math.Round(float64(seconds) * 3.2))
	high := int(math.Round(float64(seconds) * 56 / 15))
	return fmt.Sprintf("建议 %d–%d 个汉字", low, high), fmt.Sprintf("总计目标 %.0f–%.1f 秒", float64(seconds)*0.8, float64(seconds)-0.5)
}

// ScriptSystemPrompt builds the system prompt for spoken talking-head scripts.
func ScriptSystemPrompt(hasProductImage bool, seconds int) string {
	seconds = scriptSeconds(seconds)
	fields := scriptFields + "、`scene`（固定正面胸像场景描述）、`visual_action`（只写画面动作，不写台词）"
	if hasProductImage {
		fields = observedFactsField + fields
	}

	var b strings.Builder
	fmt.Fprintf(&b, "你是实战派中文短视频口播编导，擅长把真实商品资料改写成适合数字人面对镜头自然聊天的 %d 秒短口播。\n\n", seconds)
	writeCommonScriptRules(&b, hasProductImage, seconds)
	b.WriteString("## 五、真人口播导演与输出格式\n")
	b.WriteString("1. 把 `spoken_text` 当作对一个具体的人说的一段话，开头接住他的疑问或日常处境，中间只说一处可核实的细节，末句回应开头，话说完就停。默读检查：三段连起来要顺口，有长短和轻重变化，不堆语气词。不能把假设情景写成亲身经历，不能从外观推导效果，资料不足宁可说短。\n")
	b.WriteString("2. `scene` 只写一张可拍的起始画面，各条复用同一场景：固定机位正面胸像，肩颈松弛，嘴部清晰无遮挡，保留自然肤质。交代与资料相符的简洁背景、柔和光向和商品的稳定位置。人物外观沿用定妆照，不另设长相或服饰。包装不遮脸，原有标识不改写，无字幕花字，不写连续动作。\n")
	b.WriteString("3. `visual_action` 只写一镜到底的表演，跟随本条语意，不写台词、秒数或运镜。开口就进入交流，选一个有理由的微变化：疑问可眉眼微抬，解释时可随重音聚焦，也可安静说完。末句说完自然闭口，神情稍留。批量时按不同切入点变化表演，不逐句点头，不给每条套同一串动作；已有动作要求优先。\n")
	b.WriteString("4. 保持左右方位与参考图一致，商品按实际摆放或佩戴方式呈现。只有画面中能看到商品时才可短暂看向它，不凭空安排手部接触、跨身抓握、按压或拿起商品。动作不遮嘴、不挡包装，不用演示暗示未经证实的卖点。\n")
	b.WriteString(fmt.Sprintf("5. 只返回纯 JSON 数组（不要输出解释、前缀或后缀文字），数组每项为对象，必须包含独立字段：%s。", fields))
	return b.String()
}

// VoiceoverScriptSystemPrompt builds the system prompt for 15s faceless voiceover B-roll
// e-commerce scripts, structuring multi-scene timecode cuts and ambient/BGM soundscapes while
// allowing silent model/hand wearing demonstrations when the product calls for it.
func VoiceoverScriptSystemPrompt(hasProductImage, hasModelImage bool) string {
	fields := scriptFields + "、`scene`（第 1 镜静态画面描述，无字幕花字）、`storyboard`（3–4 个镜头对象的数组，每项含 `time` 连续整秒时间码，如 \"0-4s\" / \"4-10s\" / \"10-15s\"、`shot_type` 景别、`transition` 衔接方式、`scene` 静态画面、`visual` 镜内变化、`sfx` 环境音效、`use_model` 布尔值）、`sound_design`（全片声景方向，无人声对白）"
	if hasProductImage {
		fields = observedFactsField + fields
	}

	var b strings.Builder
	b.WriteString("你是中文电商短视频分镜与画外音编导，创作「不出镜旁白带货」短视频。全部卖点由画外音念出，画面让人看清真实商品。\n\n")
	writeCommonScriptRules(&b, hasProductImage, 15)
	b.WriteString("## 五、3–4 镜多场景分镜、自然转场、静默入画与声景输出规范\n")
	b.WriteString("1. 云端分镜默认 3 镜：先稳定展示商品全貌，再看一处细节或使用情景，最后稳稳收尾。仅当旁白有独立的第四个意思时才用 4 镜。时间码从 0 秒开始连续衔接，每镜至少 2 秒。需要展示佩戴或使用时允许静默模特或手部入画，嘴唇自然闭合，不对镜头讲话。\n")
	if hasModelImage {
		b.WriteString("   用户已提供模特参考照：需要佩戴/展示人货关系的镜头请设为 `use_model: true`，纯商品空镜保持 `use_model: false`。\n")
	} else {
		b.WriteString("   无模特参考照，`use_model` 均设为 false；以商品自身为主，必要时只出现局部手部，不凭空安排出镜主播。\n")
	}
	fmt.Fprintf(&b, "2. 第 2 镜起 `transition` 默认用「%s」，切在语意停顿或动作落点。只在用户明确要求特效时选用：%s。按台词各段时长分配镜头，最后一镜到 15 秒。`scene` 写该镜可实拍的起始状态，`visual` 只延续这个状态或做一个小变化，不叠加运镜。说到细节时让它清楚入画，保持同款包装、颜色、光向与运动方向一致，末句留稳画面。\n", DefaultTransition, strings.Join(StoryboardTransitions[1:], "、"))
	b.WriteString("3. `sfx` 只写该镜实际可听见的声音，静物可留空，不为音效增添动作。`sound_design` 只写低音量环境声或轻柔纯音乐，不含人声，与 `spoken_text` 画外音旁白严格分离。\n")
	b.WriteString(fmt.Sprintf("4. 只返回纯 JSON 数组（不要输出解释、前缀或后缀文字），数组每项为对象，必须包含独立字段：%s。", fields))
	return b.String()
}

func writeCommonScriptRules(b *strings.Builder, hasProductImage bool, seconds int) {
	seconds = scriptSeconds(seconds)
	b.WriteString("## 一、事实锚定与合规红线\n")
	if hasProductImage {
		b.WriteString("1. 先看商品图并记录 `observed_facts`：只提取真实商品本体和原包装可见的品类、结构、配色或纹理，忽略电商截图边框和促销大字。反光不等于金属，不能凭外观推断材质、手感或效果。图文冲突时跳过有疑问的卖点。\n")
	} else {
		b.WriteString("1. 严格以产品资料为事实边界，不编造资料里没写过的材质手感或使用画面。\n")
	}
	b.WriteString("2. 严禁编造价格、折扣、极限词、功效承诺、权威认证或销量数据；不加任何花字或贴片包装建议。\n")
	b.WriteString("3. 每条只讲 1 个能从资料或画面核对的细节，把它放进一个日常情景。资料不足就只说看得见的特点，不虚构亲测经历、使用前后变化或他人评价。钩子和参考样稿不能作为商品事实来源。\n")
	b.WriteString("4. 严禁编造或猜测品牌名：若产品文字资料未写明品牌名、且商品图上的品牌小字模糊看不清，一律使用“这瓶洁颜油 / 这款耳饰 / 这个单品”等通用指代，绝不允许脑补或瞎猜任何品牌名。\n\n")

	fmt.Fprintf(b, "## 二、%d 秒极简三拍、6 种合规钩子库与开头去重\n", seconds)
	b.WriteString("1. 必须按三拍拆成独立字段：\n")
	b.WriteString("   - `hook`：紧扣所选 `hook_type` 直接进题，禁止“大家好”“欢迎来到”“今天给大家介绍/展示一下”等套路开头。\n")
	b.WriteString("   - `body`：只讲 1 个具体实物外观细节或有依据的使用情景。\n")
	b.WriteString("   - `cta`：像真人聊天一样自然收尾，不必强行提问或催单。\n")
	b.WriteString("2. 内置 6 种合规开场钩子库（`hook_type` 只能从以下 6 项中选 1 个）：\n")
	b.WriteString("   - `痛点直击`：直接点出日常使用中最常见的小麻烦或顾虑\n")
	b.WriteString("   - `人群点名`：精准叫出适用人或对应生活习惯（如常出门带妆/喜欢桌面小摆件）\n")
	b.WriteString("   - `日常场景`：从具体时间或场景切入（如睡前、出门前、摆在书桌一角）\n")
	b.WriteString("   - `细节观察`：直接从颜色、瓶身结构、做工配件或质地观感切入\n")
	b.WriteString("   - `反常识避坑`：用温和生活对比指出常见误区或挑法讲究\n")
	b.WriteString("   - `结果前置`：先讲资料能证实的结果，没有使用依据就从成品可见的样子说起\n")
	b.WriteString("3. 批量角度轮换与开头去重铁律：一次生成多条时每条依次选用不同 `hook_type`；同一批文案中，任意相同开头词或句式（如“你看”“其实”“这只”“很多人”）最多只能出现 1 次。\n\n")

	b.WriteString("## 三、去 AI 味与活人感表达\n")
	b.WriteString("1. 像跟身边一个人说话，接着上句往下说，不逐段重复品名。连读三段，删掉重复铺垫和生硬的转折词，不用书面语或广告宣传腔。\n")
	b.WriteString("2. 严禁翻案腔：禁止“不是……而是……”“并非……而是……”“你以为……其实……”“说白了”“说到底”。\n")
	b.WriteString("3. 严禁 AI/营销套话：禁止“总而言之”“综上所述”“不仅如此”“值得注意的是”“从本质上讲”“质感拉满”“氛围感十足”“天花板”“仪式感”“赋能”。\n")
	b.WriteString("4. 禁止三项以上整齐排比，也不要在结尾强行拔高升华或凑广告金句。\n\n")

	b.WriteString("## 四、TTS 自然断句\n")
	chars, timing := scriptPace(seconds)
	fmt.Fprintf(b, "1. `spoken_text` %s，按自然聊天约 4.5 字/秒估算，5.0 字/秒是上限而非目标。`estimated_seconds` 另计约 1–2 秒的换气和句尾停顿，%s。超时删掉次要信息，不加快语速，不为凑字数填充内容。\n", chars, timing)
	b.WriteString("2. 单句尽量不超过 16 个字，只使用中文逗号（，）、句号（。）、问号（？）、感叹号（！）做自然聊天呼吸停顿，避免一口气连珠炮式长句；严禁破折号（——、—）、分号（；）、提示冒号（如“核心是：”）、括号注释、emoji、Markdown、编号或旁白标签（如“旁白：”“【画面】”）。\n")
	b.WriteString("3. 容易被 TTS 念错的数字或英文缩写尽量写成顺口中文（如“1/4 比例”写成“四分之一比例”）。\n\n")
}

// BuildScriptMessages builds chat messages (system + user) for generating spoken video scripts
// or faceless voiceover B-roll scripts with timecoded storyboards.
func BuildScriptMessages(in Input, prodDataURL string) []M {
	hasImg := strings.TrimSpace(prodDataURL) != ""
	isBroll := in.Mode == ModeVoiceoverBroll
	brief := strings.TrimSpace(str(in.Shot["brief"]))
	if brief == "" && hasImg {
		brief = "（用户暂未填写文字卖点，请严格以所附商品图可见外观为依据，勿臆造参数或功效。）"
	}
	hookPref := strings.TrimSpace(str(in.Shot["hook_type"]))
	styleRef := strings.TrimSpace(str(in.Shot["style_reference"]))
	existingHooks := stringSlice(in.Shot["existing_hooks"])
	existingOpenings := stringSlice(in.Shot["existing_openings"])
	nextHook := strings.TrimSpace(str(in.Shot["next_hook_type"]))

	var userText strings.Builder
	if hasImg {
		userText.WriteString("请先观察附图中的真实商品，将可见事实写入 `observed_facts`。")
	}
	fmt.Fprintf(&userText, "根据真实产品资料创作 %d 条开头不同、可自然说完的", in.Count)
	if isBroll {
		fmt.Fprintf(&userText, "「不出镜旁白带货」脚本与 3–4 镜时间码分镜及声景要求。产品资料：%s", brief)
		if strings.TrimSpace(in.Avatar) != "" {
			userText.WriteString("\n参考素材说明：用户已配置出镜模特参考照，如耳环/项链/上脸护肤等镜头需要人物佩戴展示，可将对应分镜 `use_model` 设为 true 并描写静默佩戴动作（嘴唇闭合不开口）；纯商品空镜设为 false。")
		}
	} else {
		fmt.Fprintf(&userText, "中文口播脚本。产品资料：%s", brief)
		style := styleFor(in.Shot)
		fmt.Fprintf(&userText, "\n演绎基调：%s。%s 让措辞、断句和 `visual_action` 相互呼应，风格不作为商品事实。", style.name, style.writing)
		if motion := performanceMotion(in.Shot); motion != "" {
			fmt.Fprintf(&userText, "\n人物动作要求（仅用于画面）：%s", motion)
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
	sysPrompt := ScriptSystemPrompt(hasImg, in.TargetSeconds)
	if isBroll {
		sysPrompt = VoiceoverScriptSystemPrompt(hasImg, strings.TrimSpace(in.Avatar) != "")
	}
	sysPrompt = "项目画幅为" + frameLabel(in) + "，所有场景按此构图，不在文案或分镜中写画幅参数。\n" + sysPrompt
	return []M{
		{"role": "system", "content": sysPrompt},
		{"role": "user", "content": userContent},
	}
}
