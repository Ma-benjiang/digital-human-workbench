package providers

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type performanceStyle struct {
	name, rhythm, opening, focus, ending, writing string
}

func styleFor(shot M) performanceStyle {
	switch strings.TrimSpace(str(shot["performance_style"])) {
	case "温柔分享":
		return performanceStyle{
			name: "温柔分享", rhythm: "起势轻，神情舒缓过渡",
			opening: "肩颈放松，目光柔和", focus: "眉眼随语气轻轻舒展", ending: "尾音落下，神情稍留",
			writing: "像把一处发现轻声说给熟人听，给对方留出理解的空隙，以平实的观察收口。",
		}
	case "利落讲解":
		return performanceStyle{
			name: "利落讲解", rhythm: "起收清楚，变化落在重音上",
			opening: "目光集中，直接入题", focus: "重音处眼神聚定，身形稳住", ending: "说到句末干净收势",
			writing: "短句直接入题，先给出能核实的要点，再说清辨认它的依据。句尾简洁，不喊口号。",
		}
	default:
		return performanceStyle{
			name: "自然交流", rhythm: "像在接话，表情随语气自然起伏",
			opening: "像接话一样看向镜头", focus: "随重音略抬眉，随即放松", ending: "说完仍看着对方，神情放松",
			writing: "像接着朋友的话说，长短句交替，从一个具体问题或观察说起，末句回应开头。",
		}
	}
}

func performanceMotion(shot M) string {
	return strings.TrimSpace(str(shot["motion"]))
}

type speechPhrase struct {
	end    float64 // Cumulative reading weight, then elapsed seconds.
	cue    string
	strong bool
}

func speechCue(text string, stop rune) string {
	if stop == '？' || stop == '?' || strings.HasSuffix(text, "吗") {
		return "问句"
	}
	for _, word := range []string{"你看", "看这里", "细节", "纹", "颜色", "配色", "边缘", "轮廓", "表面", "瓶", "盖子", "包装", "标签", "印花", "接缝", "开口", "拉链"} {
		if strings.Contains(text, word) {
			return "细节"
		}
	}
	for _, word := range []string{"不过", "但是", "反而", "其实", "关键", "注意", "记得", "别忘"} {
		if strings.Contains(text, word) {
			return "提醒"
		}
	}
	for _, word := range []string{"出门", "回家", "早上", "晚上", "平时", "每天", "通勤", "上班", "的时候"} {
		if strings.Contains(text, word) {
			return "情景"
		}
	}
	return ""
}

// There are no word timestamps. Estimate relative phrase lengths from the
// spoken characters and pauses, anchoring the last beat to the measured track.
func speechPhrases(line string, seconds float64) []speechPhrase {
	var phrases []speechPhrase
	var weight float64
	chars, start := 0, 0
	for i, r := range line + "。" {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			chars++
			continue
		}
		if !strings.ContainsRune("，,、：:；;。.!！?？…\n", r) {
			continue
		}
		if r == '.' && i+1 < len(line) && line[i+1] >= '0' && line[i+1] <= '9' {
			continue // Decimal point.
		}
		if chars > 0 {
			strong := strings.ContainsRune("。.!！?？…\n", r)
			weight += float64(chars) + 1
			if strong {
				weight++
			}
			phrases = append(phrases, speechPhrase{weight, speechCue(strings.TrimSpace(line[start:i]), r), strong})
		}
		chars, start = 0, i+len(string(r))
	}
	for i := range phrases {
		phrases[i].end = seconds * phrases[i].end / weight
	}
	return phrases
}

// Split at real pauses, favouring full sentences and changes of intent.
// Leave short interjections with their neighbours instead of acting every comma.
func performanceBeats(line string, seconds float64) []speechPhrase {
	phrases := speechPhrases(line, seconds)
	if len(phrases) == 0 {
		phrases = []speechPhrase{{end: seconds}}
	}
	if len(phrases) == 1 && seconds >= 6 {
		// A continuous take or uploaded voice without a transcript: no invented
		// mid-sentence pauses. Only ease out near the end of the recording.
		phrases[0].end = seconds - 2
		phrases = append(phrases, speechPhrase{end: seconds})
	}
	ends := []int{len(phrases)}
	for len(ends) < min(5, int(seconds/3)+1) && seconds >= 4 {
		best, split, slot := 0.0, 0, 0
		start, from := 0.0, 0
		for j, to := range ends {
			for i := from; i < to-1; i++ {
				p := phrases[i]
				score := min(p.end-start, phrases[to-1].end-p.end)
				if score < 1.6 {
					continue
				}
				if p.strong {
					score *= 1.5
				}
				if next := phrases[i+1].cue; next != "" && next != p.cue {
					score *= 1.5
				}
				if score > best {
					best, split, slot = score, i+1, j
				}
			}
			start, from = phrases[to-1].end, to
		}
		if split == 0 {
			break
		}
		ends = slices.Insert(ends, slot, split)
	}
	var beats []speechPhrase
	from := 0
	for _, to := range ends {
		beat := speechPhrase{end: phrases[to-1].end}
		for _, p := range phrases[from:to] {
			if p.cue != "" {
				beat.cue = p.cue
				break
			}
		}
		beats = append(beats, beat)
		from = to
	}
	return beats
}

func (style performanceStyle) direction(cue string, first, last, authored, product bool) string {
	// Authored direction owns the gaze, posture and gestures. Only suggest
	// timing in that case, including when the request is to stay still.
	if authored {
		style.opening = style.rhythm
		style.ending = "随尾句收势，说完自然闭口"
	}
	switch {
	case first && last:
		return style.opening + "，说完收稳"
	case last && cue == "问句":
		return "问完神情稍留，像在等回应"
	case last && cue == "细节" && product:
		return "让商品保持清晰，" + style.ending
	case last:
		return style.ending
	case first && cue == "问句":
		return "带着疑问开口，" + style.opening
	case first && cue == "情景":
		return "聊起日常小事，" + style.opening
	case first && cue == "细节" && product:
		return style.opening + "，让商品细节自然入画"
	case first:
		return style.opening
	case cue == "细节" && product:
		if authored {
			return "讲到细节时让商品保持清晰"
		}
		return "若商品清晰可见，短暂看一眼再回到镜头"
	case cue == "提醒":
		return "说到关键处，神情更专注"
	case cue == "情景":
		return "讲到日常情景时放松下来"
	case cue == "问句":
		return "随问句起伏，动作自然衔接"
	case authored:
		return "顺着说话的重音和停连延续姿态"
	default:
		return style.focus
	}
}

// Only bind short, explicitly scoped directions to a beat. Free-form or
// timecoded blocking stays intact in the prompt; never guess its order.
func scopedMotion(motion, cue string, first, last bool) string {
	if motion == "" || first && last || strings.ContainsAny(motion, "秒0123456789") {
		return ""
	}
	for _, part := range strings.FieldsFunc(motion, func(r rune) bool { return strings.ContainsRune("，,；;。\n", r) }) {
		part = strings.TrimSpace(part)
		if len([]rune(part)) > 22 {
			continue
		}
		switch {
		case first && (strings.HasPrefix(part, "开场") || strings.HasPrefix(part, "开头") || strings.HasPrefix(part, "起句")):
			return part
		case last && (strings.HasPrefix(part, "末句") || strings.HasPrefix(part, "尾句") || strings.HasPrefix(part, "说完") || strings.HasPrefix(part, "收尾")):
			return part
		case !first && !last && cue == "细节" && (strings.HasPrefix(part, "讲到细节") || strings.HasPrefix(part, "说到细节")):
			return part
		}
	}
	return ""
}

// PerformancePlan is the talking-head direction shown in the preview and
// included verbatim in the video prompt. Cloud padding is not speaking time.
func PerformancePlan(in Input) string {
	model := str(in.Config["model"])
	span := in.Seconds
	if in.TargetSeconds > 0 {
		span = float64(in.TargetSeconds)
	}
	limit := PerformanceLimit(in.Provider, model, true)
	if in.Mode == ModeVoiceoverBroll ||
		NormalizeVendor(in.Provider) == "" || !(span >= 2 && span <= float64(limit)) {
		return ""
	}
	style := styleFor(in.Shot)
	motion := performanceMotion(in.Shot)
	product := strings.TrimSpace(in.Product) != "" || (IsPerformanceModel(in.Provider, model) && len(in.Images) == 2)
	beats := performanceBeats(spokenLine(in.Shot), span)
	var plan []string
	start := "0"
	appendBeat := func(seconds float64, action string) {
		end := strconv.FormatFloat(math.Round(seconds*100)/100, 'f', -1, 64)
		plan = append(plan, fmt.Sprintf("%s–%s秒 %s", start, end, action))
		start = end
	}
	used := make(map[string]bool)
	var previous string
	for i, beat := range beats {
		first, last := i == 0, i == len(beats)-1
		action := scopedMotion(motion, beat.cue, first, last)
		if action == "" {
			action = style.direction(beat.cue, first, last, motion != "", product)
		} else if first {
			action += "，" + style.rhythm
		}
		if used[action] {
			continue // Sustain the current beat instead of repeating a gesture.
		}
		if i > 0 {
			appendBeat(beats[i-1].end, previous)
		}
		used[action] = true
		previous = action
	}
	appendBeat(in.Seconds, previous)
	return strings.Join(plan, "；")
}
