// Package providers owns wire protocols. It never retries paid POST requests.
package providers

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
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
	Provider, Stage, Mode, AudioMode                  string
	Config, Shot                                      M
	Image, Audio, Avatar, Product, Reference, VoiceID string
	Images                                            []string
	Seconds                                           float64
	Count                                             int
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

func isParamRejected(err error) bool {
	var pe *Error
	if !errors.As(err, &pe) || !pe.Definitive {
		return false
	}
	return pe.Status == 400 || pe.Status == 422 || strings.HasPrefix(pe.Message, "供应商拒绝请求：")
}

func isMultimodalRejected(err error) bool {
	return isParamRejected(err)
}

type Client struct {
	Provider, Base, Key string
	Model               string
	HTTP                *http.Client
}

func New(provider string, c M, key string) *Client {
	if n := NormalizeVendor(provider); n != "" {
		provider = n
	}
	return &Client{Provider: provider, Base: strings.TrimRight(str(c["base_url"]), "/"), Key: key, Model: str(c["model"]), HTTP: &http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}}
}
func KeyName(provider string) string {
	return map[string]string{
		"aliyun":     "DASHSCOPE_API_KEY",
		"minimax":    "MINIMAX_API_KEY",
		"volcengine": "VOLCENGINE_API_KEY",
	}[NormalizeVendor(provider)]
}
func KeyFor(stage, provider string) string {
	return KeyName(provider)
}
func DataURL(path string, maxMB int) (string, error) {
	f, e := os.Stat(path)
	if e != nil {
		return "", invalid("无法读取参考素材")
	}
	if f.Size() > int64(maxMB)<<20 {
		return "", invalid("参考素材过大")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return "", e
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
func (c *Client) Validate(in Input) error {
	v := NormalizeVendor(in.Provider)
	if v == "" {
		return invalid("仅支持阿里百炼、MiniMax、字节火山引擎")
	}
	cap := Describe(v, in.Stage, str(in.Config["model"]))
	if !cap.Ready {
		return invalid("此供应商能力待接入，不能提交")
	}
	if in.Stage == "video" && !member(cap.Resolutions, str(in.Config["resolution"])) {
		return invalid("所选视频供应商或模型不支持此分辨率")
	}
	if strings.Contains(str(in.Config["model"]), "请填写") {
		return invalid("请填写已开通的模型型号")
	}
	if in.Stage == "video" && !IsAliyunS2V(v, str(in.Config["model"])) && !member([]string{"9:16", "16:9", "1:1", "3:4", "4:3"}, str(in.Config["ratio"])) {
		return invalid("不支持的画幅比例")
	}
	if c.Key == "" {
		return invalid("请先配置供应商 API Key")
	}
	if c.Base == "" || str(in.Config["model"]) == "" {
		return invalid("请填写接口地址和模型")
	}
	switch in.Stage {
	case "text":
		if in.Count < 1 || in.Count > 30 {
			return invalid("每次生成 1–30 条文案")
		}
	case "image":
		if NormalizeMode(in.Mode) == ModeVoiceoverBroll {
			if in.Product == "" {
				return invalid("请先上传商品图片")
			}
		} else if in.Avatar == "" {
			return invalid("请上传主播照片")
		}
	case "audio":
		if strings.TrimSpace(str(in.Shot["t"])) == "" {
			return invalid("文案不能为空")
		}
		if in.VoiceID == "" {
			return invalid("请填写已有音色 ID，或先创建音色")
		}
	case "enroll":
		if in.Reference == "" {
			return invalid("请上传参考录音")
		}
		if v == "volcengine" && str(in.Config["speaker_id"]) == "" {
			return invalid("火山引擎需要填写已开通的 speaker_id")
		}
	case "video":
		if NormalizeMode(in.Mode) == ModeVoiceoverBroll {
			if len(in.Images) < MinStoryboardShots || len(in.Images) > MaxStoryboardShots {
				return invalid("不出镜旁白带货须提供 3–4 张已确认的分镜场景图")
			}
		} else if in.Image == "" {
			return invalid("场景图和配音未就绪")
		}
		if in.Audio == "" {
			return invalid("场景图和配音未就绪")
		}
		model := str(in.Config["model"])
		if NormalizeMode(in.Mode) == ModeVoiceoverBroll && IsAliyunS2V(v, model) {
			return invalid("不出镜旁白带货不支持纯对口型模型 wan2.2-s2v，请改用 MiniMax H3、阿里 Wan 3.0 或火山 Seedance")
		}
		if IsAliyunS2V(v, model) {
			if in.Seconds < 2 || in.Seconds > 20 {
				return invalid("wan2.2-s2v 配音须为 2–20 秒；请修改文案或重新配音")
			}
			return nil
		}
		if in.Seconds < 2 || in.Seconds > 15 {
			return invalid("配音须为 2–15 秒；请修改文案或重新配音")
		}
		if dur := number(in.Config["duration"]); dur != 0 && (dur < 4 || dur > 15) {
			return invalid("普通口播视频时长须在 4–15 秒之间")
		}
		if v == "minimax" {
			if str(in.Config["ratio"]) == "adaptive" && model == "MiniMax-H3-Lite" {
				return invalid("H3 Lite 必须指定画幅比例")
			}
		}
		if v == "volcengine" && NormalizeMode(in.Mode) != ModeVoiceoverBroll && !strings.HasPrefix(str(in.Shot["seedance_asset"]), "asset://") {
			return invalid("火山引擎 Seedance 真人场景需要已授权的 asset:// 素材 ID")
		}
	default:
		return invalid("不支持此生成阶段")
	}
	return nil
}
