package providers

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func requestID() string { var b [16]byte; _, _ = rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func (c *Client) volcengineVoiceHeaders(model string) map[string]string {
	h := map[string]string{"X-Api-Key": c.Key, "X-Api-Request-Id": requestID(), "Content-Type": "application/json"}
	if model != "" {
		h["X-Api-Resource-Id"] = model
	}
	return h
}
func (c *Client) speech(ctx context.Context, in Input) (Result, error) {
	model, text := str(in.Config["model"]), str(in.Shot["t"])
	switch NormalizeVendor(in.Provider) {
	case "minimax":
		d, e := c.json(ctx, "POST", "/v1/t2a_v2", M{"model": model, "text": text, "stream": false, "voice_setting": M{"voice_id": in.VoiceID, "speed": 1, "vol": 1, "pitch": 0}, "audio_setting": M{"sample_rate": 32000, "bitrate": 128000, "format": "mp3", "channel": 1}}, nil)
		if e != nil {
			return Result{}, e
		}
		b, e := hex.DecodeString(str(obj(d["data"])["audio"]))
		if e != nil || len(b) == 0 {
			return Result{}, &Error{Message: "MiniMax 音频响应不完整"}
		}
		return Result{Status: "succeeded", Data: b, Extension: ".mp3", Usage: obj(d["extra_info"])}, nil
	case "aliyun":
		d, e := c.json(ctx, "POST", "/services/audio/tts/SpeechSynthesizer", M{"model": model, "input": M{"text": text, "voice": in.VoiceID, "format": "wav", "sample_rate": 24000}}, nil)
		if e != nil {
			return Result{}, e
		}
		u := str(obj(obj(d["output"])["audio"])["url"])
		if u == "" {
			return Result{}, &Error{Message: "阿里未返回配音地址"}
		}
		return Result{Status: "succeeded", URL: u, Extension: ".wav", Usage: obj(d["usage"])}, nil
	case "volcengine":
		body, _ := json.Marshal(M{"user": M{"uid": "koubo"}, "req_params": M{"text": text, "speaker": in.VoiceID, "audio_params": M{"format": "mp3", "sample_rate": 24000}}})
		b, e := c.request(ctx, "POST", "/api/v3/tts/unidirectional", bytes.NewReader(body), c.volcengineVoiceHeaders(model))
		if e != nil {
			return Result{}, e
		}
		var audio []byte
		finished := false
		scanner := bufio.NewScanner(bytes.NewReader(b))
		scanner.Buffer(make([]byte, 4096), 32<<20)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "event:") || strings.HasPrefix(line, ":") {
				continue
			}
			line = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			var d M
			if e = json.Unmarshal([]byte(line), &d); e != nil {
				return Result{}, &Error{Message: "火山引擎音频流不完整"}
			}
			code := number(d["code"])
			if code != 0 && code != 20000000 {
				return Result{}, invalid("火山引擎配音失败：" + str(d["message"]))
			}
			if data := str(d["data"]); data != "" {
				chunk, e := decodeAudio(data)
				if e != nil {
					return Result{}, e
				}
				audio = append(audio, chunk...)
			}
			if code == 20000000 {
				finished = true
				break
			}
		}
		if scanner.Err() != nil || !finished || len(audio) == 0 {
			return Result{}, &Error{Message: "火山引擎未返回完整音频结束帧"}
		}
		return Result{Status: "succeeded", Data: audio, Extension: ".mp3"}, nil
	}
	return Result{}, invalid("仅支持阿里百炼、MiniMax、字节火山引擎")
}
func (c *Client) enroll(ctx context.Context, in Input) (Result, error) {
	switch NormalizeVendor(in.Provider) {
	case "minimax":
		if in.VoiceID == "" {
			return Result{}, invalid("请先填写新的自定义音色 ID")
		}
		d, e := c.upload(ctx, in.Reference, "/v1/files/upload", map[string]string{"purpose": "voice_clone"}, nil)
		if e != nil {
			return Result{}, e
		}
		id := obj(d["file"])["file_id"]
		if id == nil {
			return Result{}, &Error{Message: "上传未返回文件 ID"}
		}
		_, e = c.json(ctx, "POST", "/v1/voice_clone", M{"file_id": id, "voice_id": in.VoiceID, "model": in.Config["model"], "need_noise_reduction": false, "need_volume_normalization": false}, nil)
		if e != nil {
			return Result{}, e
		}
		return Result{Status: "succeeded", VoiceID: in.VoiceID}, nil
	case "aliyun":
		ref, e := DataURL(in.Reference, 20)
		if e != nil {
			return Result{}, e
		}
		d, e := c.json(ctx, "POST", "/services/audio/tts/customization", M{"model": "voice-enrollment", "input": M{"action": "create_voice", "target_model": in.Config["model"], "prefix": "koubo", "audio": ref}}, nil)
		if e != nil {
			return Result{}, e
		}
		id := str(obj(d["output"])["voice_id"])
		if id == "" {
			return Result{}, &Error{Message: "未返回阿里音色 ID"}
		}
		return Result{TaskID: id, VoiceID: id, Status: "pending"}, nil
	case "volcengine":
		b, e := os.ReadFile(in.Reference)
		if e != nil {
			return Result{}, invalid("无法读取参考录音")
		}
		body := M{"speaker_id": in.Config["speaker_id"], "audio": M{"data": base64.StdEncoding.EncodeToString(b), "format": strings.TrimPrefix(filepath.Ext(in.Reference), ".")}, "language": 0}
		id := str(in.Config["speaker_id"])
		if id == "custom_speaker_id" {
			id = str(in.Config["custom_speaker_id"])
			if id == "" {
				return Result{}, invalid("请填写后付费自定义音色名")
			}
			body["custom_speaker_id"] = id
		}
		d, e := c.json(ctx, "POST", "/api/v3/tts/voice_clone", body, c.volcengineVoiceHeaders(""))
		if e != nil {
			return Result{}, e
		}
		return volcengineVoiceResult(d, id)
	}
	return Result{}, invalid("仅支持阿里百炼、MiniMax、字节火山引擎")
}
func volcengineVoiceResult(d M, id string) (Result, error) {
	if v := str(d["speaker_id"]); v != "" {
		id = v
	}
	st := number(d["status"])
	if st == 0 || st == 3 {
		return Result{Status: "failed"}, invalid(fmt.Sprintf("火山引擎音色状态：%.0f", st))
	}
	if st == 2 || st == 4 {
		return Result{Status: "succeeded", VoiceID: id}, nil
	}
	return Result{TaskID: id, VoiceID: id, Status: "pending"}, nil
}
func (c *Client) pollVoice(ctx context.Context, id string) (Result, error) {
	v := NormalizeVendor(c.Provider)
	if v == "aliyun" {
		d, e := c.json(ctx, "POST", "/services/audio/tts/customization", M{"model": "voice-enrollment", "input": M{"action": "query_voice", "voice_id": id}}, nil)
		if e != nil {
			return Result{}, e
		}
		out := obj(d["output"])
		if bound := str(out["target_model"]); bound != "" && c.Model != "" && bound != c.Model {
			return Result{Status: "failed"}, invalid("音色绑定了其他 TTS 模型，请使用匹配的音色与模型")
		}
		st := str(out["status"])
		if st == "OK" {
			return Result{Status: "succeeded", VoiceID: id}, nil
		}
		if st == "DEPLOYING" {
			return Result{Status: "pending", VoiceID: id, TaskID: id}, nil
		}
		return Result{Status: "failed"}, invalid("阿里音色状态：" + st)
	}
	if v == "volcengine" {
		d, e := c.json(ctx, "POST", "/api/v3/tts/get_voice", M{"speaker_id": id}, c.volcengineVoiceHeaders(""))
		if e != nil {
			return Result{}, e
		}
		return volcengineVoiceResult(d, id)
	}
	return Result{}, invalid("此供应商的同步操作无法自动查询；请在控制台核实")
}
