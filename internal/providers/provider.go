// Package providers owns wire protocols. It never retries paid POST requests.
package providers

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type M = map[string]any

func obj(v any) M {
	m, _ := v.(map[string]any)
	if m == nil {
		return M{}
	}
	return m
}
func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func number(v any) float64 { n, _ := strconv.ParseFloat(str(v), 64); return n }

type Input struct {
	Provider, Stage, Mode                             string
	Config, Shot                                      M
	Image, Audio, Avatar, Product, Reference, VoiceID string
	Images                                            []string
	NativeSpeech                                      bool
	Seconds                                           float64
	Count                                             int
	// One confirmed shoot only; these are never read from provider settings.
	Cinema, ReferenceVideo, LastFrame, Instruction, SourceTaskID string
	ReferenceSeconds                                             float64
	TargetSeconds                                                int
}
type Result struct {
	TaskID, Status, URL, Extension, VoiceID, Text string
	Data                                          []byte
	Usage                                         M
}
type Adapter interface {
	Validate(Input) error
	Submit(context.Context, Input) (Result, error)
	Poll(context.Context, string, string) (Result, error)
}
type Error struct {
	Message    string
	Definitive bool
	Status     int
}

func (e *Error) Error() string     { return e.Message }
func Definitive(err error) bool    { var e *Error; return errors.As(err, &e) && e.Definitive }
func invalid(message string) error { return &Error{Message: message, Definitive: true} }
func unsupportedVendor() error     { return invalid("仅支持千问和 MiniMax") }

func isParamRejected(err error) bool {
	var pe *Error
	if !errors.As(err, &pe) || !pe.Definitive {
		return false
	}
	return pe.Status == 400 || pe.Status == 422 || strings.HasPrefix(pe.Message, "供应商拒绝请求：")
}

type Client struct {
	Provider, Base, Key string
	Model               string
	HTTP                *http.Client
}

func New(provider string, c M, key string) *Client {
	return &Client{Provider: NormalizeVendor(provider), Base: strings.TrimRight(str(c["base_url"]), "/"), Key: key, Model: str(c["model"]), HTTP: &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}}
}
func KeyName(provider string) string {
	return map[string]string{
		"aliyun":  "DASHSCOPE_API_KEY",
		"minimax": "MINIMAX_API_KEY",
	}[NormalizeVendor(provider)]
}
func validateReference(path string, maxMB int) error {
	f, e := os.Stat(path)
	if e != nil || !f.Mode().IsRegular() || f.Size() == 0 {
		return invalid("无法读取参考素材，请重新选择非空文件")
	}
	if f.Size() > int64(maxMB)<<20 {
		return invalid(fmt.Sprintf("参考素材过大，请使用不超过 %d MB 的文件", maxMB))
	}
	return nil
}

func DataURL(path string, maxMB int) (string, error) {
	if err := validateReference(path, maxMB); err != nil {
		return "", err
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return "", invalid("无法读取参考素材，请检查文件权限")
	}
	t := map[string]string{".wav": "audio/wav", ".mp3": "audio/mpeg", ".m4a": "audio/mp4"}[strings.ToLower(filepath.Ext(path))]
	if t == "" {
		t = mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	}
	if t == "" {
		t = http.DetectContentType(b)
	}
	if i := strings.Index(t, ";"); i >= 0 {
		t = t[:i]
	}
	return "data:" + t + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

var miniMaxVoiceID = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_-]{6,254}[a-zA-Z0-9]$")

func (c *Client) Validate(in Input) error {
	v := NormalizeVendor(in.Provider)
	if v == "" || NormalizeVendor(c.Provider) == "" {
		return unsupportedVendor()
	}
	if v != c.Provider {
		return invalid("请求供应商与客户端不匹配")
	}
	cap := Describe(v, in.Stage, str(in.Config["model"]))
	if !cap.Ready {
		return invalid("所选模型与当前生成步骤的接口不兼容，请切换到该步骤支持的模型")
	}
	if in.Stage == "video" && !member(cap.Resolutions, str(in.Config["resolution"])) {
		return invalid("所选视频供应商或模型不支持此分辨率")
	}
	if strings.Contains(str(in.Config["model"]), "请填写") {
		return invalid("请填写已开通的模型型号")
	}
	if in.Stage == "video" || in.Stage == "text" || in.Stage == "image" {
		ratio := str(in.Config["ratio"])
		if _, ok := frames[ratio]; !ok {
			return invalid("不支持的项目画幅，请选择 9:16、16:9、1:1、3:4 或 4:3")
		}
	}
	if c.Key == "" {
		return invalid("请先配置供应商 API Key")
	}
	if c.Base == "" {
		return invalid("当前模型尚未接通，请在账号设置中选择可用模型")
	}
	switch in.Stage {
	case "text":
		if in.Count < 1 || in.Count > 30 {
			return invalid("每次生成 1–30 条文案")
		}
		if in.Product != "" {
			if !cap.ProductReference {
				return invalid("当前文案模型未确认支持商品图，请改用支持看图的模型（如 qwen-vl-max），或移除商品图并填写真实卖点")
			}
			return validateReference(in.Product, 20)
		}
	case "image":
		if (in.Product != "" || in.Mode == ModeVoiceoverBroll) && !cap.ProductReference {
			return invalid("MiniMax 生图仅支持人物参考，不能传入商品图。请直接上传实拍场景图，或改用千问的参考图生图模型")
		}
		if in.Mode == ModeVoiceoverBroll {
			if in.Product == "" {
				return invalid("请先上传商品图片")
			}
		} else if in.Avatar == "" {
			return invalid("请上传主播照片")
		}
		if _, err := ImageSize(in); err != nil {
			return err
		}
		for _, path := range []string{in.Product, in.Avatar} {
			if path != "" {
				if err := validateReference(path, 30); err != nil {
					return err
				}
			}
		}
	case "audio":
		if strings.TrimSpace(str(in.Shot["t"])) == "" {
			return invalid("文案不能为空")
		}
		if in.VoiceID == "" {
			return invalid("请填写已有音色 ID，或先创建音色")
		}
	case "enroll":
		if v == "minimax" && !miniMaxVoiceID.MatchString(in.VoiceID) {
			return invalid("新音色 ID 需为 8–256 位英文字母、数字、连字符或下划线，以字母开头，以字母或数字结尾")
		}
		if in.Reference == "" {
			return invalid("请上传参考录音")
		}
		return validateReference(in.Reference, 20)
	case "video":
		broll := in.Mode == ModeVoiceoverBroll
		if in.SourceTaskID != "" {
			return c.validateRegeneration(in)
		}
		if err := validateShootOptions(in); err != nil {
			return err
		}
		if in.Cinema != "" {
			return validateCinema(in)
		}
		if !broll {
			if in.Image == "" {
				return invalid("请先确认主播照片或场景图")
			}
			return validatePerformance(in)
		}
		if spokenLine(in.Shot) == "" {
			return invalid("请先填写旁白台词")
		}
		if math.IsNaN(in.Seconds) || math.IsInf(in.Seconds, 0) || in.Seconds < 2 || in.Seconds > float64(cap.Duration) {
			return invalid(fmt.Sprintf("旁白视频须为 2–%d 秒，请调整台词或时长", cap.Duration))
		}
		if in.NativeSpeech {
			if in.Audio != "" {
				return invalid("原生生成仅使用旁白台词")
			}
		} else {
			limit := ReferenceAudioLimit(v, str(in.Config["model"]))
			if in.Seconds > float64(limit) {
				return invalid(fmt.Sprintf("参考音频最长 %d 秒", limit))
			}
			if err := validateReference(in.Audio, 15); err != nil {
				return err
			}
		}
		if singleProduct(in) {
			if len(in.Images) != 1 {
				return invalid("商品单图需要一张已确认的图片")
			}
		} else if _, err := storyboardPlan(in, len(in.Images)); err != nil {
			return err
		}
		for _, path := range in.Images {
			if strings.TrimSpace(path) == "" {
				return invalid("请为每个镜头提供已确认的图片")
			}
		}
		if IsHappyWan(v, c.Model) {
			return validateHappyWanBroll(in)
		}
	default:
		return invalid("不支持此生成阶段")
	}
	return nil
}
