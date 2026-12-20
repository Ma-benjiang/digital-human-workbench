package providers

import (
	"context"
	"encoding/hex"
)

func (c *Client) speech(ctx context.Context, in Input) (Result, error) {
	model, text := str(in.Config["model"]), str(in.Shot["t"])
	if c.Provider == "aliyun" {
		body := M{
			"model": model,
			"input": M{"text": text, "voice": in.VoiceID, "format": "wav", "sample_rate": 24000},
		}
		d, err := c.json(ctx, "POST", "/services/audio/tts/SpeechSynthesizer", body, nil)
		if err != nil {
			return Result{}, err
		}
		u := str(obj(obj(d["output"])["audio"])["url"])
		if u == "" {
			return Result{}, &Error{Message: "千问未返回配音地址"}
		}
		return Result{Status: "succeeded", URL: u, Extension: ".wav", Usage: obj(d["usage"])}, nil
	}
	body := M{
		"model": model, "text": text, "stream": false,
		"voice_setting": M{"voice_id": in.VoiceID, "speed": 1, "vol": 1, "pitch": 0},
		"audio_setting": M{"sample_rate": 32000, "bitrate": 128000, "format": "mp3", "channel": 1},
	}
	d, err := c.json(ctx, "POST", c.v1Path("/t2a_v2"), body, nil)
	if err != nil {
		return Result{}, err
	}
	b, err := hex.DecodeString(str(obj(d["data"])["audio"]))
	if err != nil || len(b) == 0 {
		return Result{}, &Error{Message: "MiniMax 音频响应不完整"}
	}
	return Result{Status: "succeeded", Data: b, Extension: ".mp3", Usage: obj(d["extra_info"])}, nil
}

func (c *Client) enroll(ctx context.Context, in Input) (Result, error) {
	switch NormalizeVendor(in.Provider) {
	case "minimax":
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
		ref, e := DataURL(in.Reference, 10)
		if e != nil {
			return Result{}, e
		}
		if len(ref) >= 10<<20 {
			return Result{}, invalid("千问克隆录音编码后须小于 10 MB，请缩短录音")
		}
		d, e := c.json(ctx, "POST", "/services/audio/tts/customization", M{"model": "voice-enrollment", "input": M{"action": "create_voice", "target_model": in.Config["model"], "prefix": "koubo", "audio": ref}}, nil)
		if e != nil {
			return Result{}, e
		}
		id := str(obj(d["output"])["voice_id"])
		if id == "" {
			return Result{}, &Error{Message: "未返回千问音色 ID"}
		}
		return Result{TaskID: id, VoiceID: id, Status: "pending"}, nil
	}
	return Result{}, unsupportedVendor()
}

func (c *Client) pollVoice(ctx context.Context, id string) (Result, error) {
	v := NormalizeVendor(c.Provider)
	if v == "" {
		return Result{}, unsupportedVendor()
	}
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
		return Result{Status: "failed"}, invalid("千问音色状态：" + st)
	}
	return Result{}, invalid("此供应商的同步操作无法自动查询；请在控制台核实")
}
