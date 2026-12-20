package studio

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"koubo.workbench/internal/media"
	"koubo.workbench/internal/providers"
)

// ShootOptions is a one-off selection. Never save a reference video path as
// a project default: a later shoot requires its own upload consent.
type ShootOptions struct {
	Mode, Video, LastFrame, Instruction string
	Seconds                             int
}

func (o ShootOptions) SourceOnly() bool {
	return o.Mode == "edit" || o.Mode == "extend" || o.Mode == "regenerate"
}

func CanRegenerate(r M) bool {
	c := Obj(r["config"])
	at, err := time.Parse(time.RFC3339Nano, Str(r["started"]))
	age := time.Since(at)
	return err == nil && age >= 0 && age < 7*24*time.Hour &&
		r["status"] == "ready" && r["provider"] == "minimax" &&
		c["model"] == "MiniMax-H3" && c["resolution"] == "768P" &&
		Str(r["task_id"]) != "" && Str(Obj(r["take"])["batch"]) != "" &&
		Obj(r["take"])["mode"] != "regenerate"
}

func (q *Performance) checkSources(p *Project, shot M) error {
	o := q.options
	v, cfg := stageConfig(p, "video")
	m := Str(cfg["model"])
	if o.Mode != "" && o.Mode != "regenerate" && UsesReference(shot) {
		return errors.New("此方式不单独上传配音，请使用原片声音或直接发声")
	}
	if o.SourceOnly() && q.Count != 1 {
		return errors.New("一次只能处理一条原片")
	}
	if o.Mode != "frames" && o.LastFrame != "" || o.Mode != "edit" && o.Mode != "extend" && o.Instruction != "" {
		return errors.New("拍摄方式已改变，请重新选择素材")
	}
	switch o.Mode {
	case "regenerate":
		if o.Video != "" || o.Seconds != 0 {
			return errors.New("高清再生成只使用当前样片")
		}
		r, err := p.Require(shot, "video", false)
		if err != nil {
			return err
		}
		if !CanRegenerate(r) {
			return errors.New("请选择最近七天内可提升清晰度的原始样片")
		}
		q.sourceTask = Str(r["task_id"])
		return nil
	case "edit", "extend":
		if v != "aliyun" || o.Video == "" || strings.TrimSpace(o.Instruction) == "" {
			return errors.New("请选择支持处理原片的制作方式，添加视频并说明要求")
		}
	case "frames":
		if o.Video != "" {
			return errors.New("指定开场画面不能同时参考动作视频")
		}
		if o.LastFrame != "" {
			q.lastHash = Hash(o.LastFrame)
			if q.lastHash == "" {
				return errors.New("无法读取结尾图片")
			}
		}
	case "":
	default:
		return errors.New("请重新选择拍摄方式")
	}
	if o.Video == "" {
		return nil
	}
	if q.FFmpeg == "" {
		return errors.New("使用视频前，请先配置本机视频工具")
	}
	requirePortrait := o.SourceOnly() && providers.IsHappyWan(v, m)
	seconds, err := media.InspectReferenceVideo(context.Background(), q.FFmpeg, o.Video, v, m, requirePortrait)
	if err != nil {
		return err
	}
	q.referenceSeconds, q.referenceHash = seconds, Hash(o.Video)
	if q.referenceHash == "" {
		return errors.New("无法读取视频，请重新选择")
	}
	return nil
}

func (q Performance) verifyFiles() error {
	if q.referenceHash != "" && Hash(q.options.Video) != q.referenceHash ||
		q.lastHash != "" && Hash(q.options.LastFrame) != q.lastHash {
		return errors.New("所选素材已变化，请重新确认上传范围")
	}
	return nil
}

func (q Performance) direct(in *providers.Input) {
	o := q.options
	in.TargetSeconds = o.Seconds
	in.ReferenceVideo, in.ReferenceSeconds = o.Video, q.referenceSeconds
	if o.Mode == "frames" {
		in.Cinema, in.LastFrame = o.Mode, o.LastFrame
		in.Images, in.Product = nil, ""
	}
}

func (q Performance) sourceInput(p *Project, shot M) providers.Input {
	v, cfg := stageConfig(p, "video")
	o := q.options
	in := providers.Input{Provider: v, Config: cfg, Mode: p.Mode(), Stage: "video", NativeSpeech: true, Shot: M{"id": q.ID}}
	if o.Mode == "regenerate" {
		in.SourceTaskID = q.sourceTask
		in.NativeSpeech = Bool(Obj(p.Record(q.ID, "video")["take"])["native"])
		in.Shot["performance_style"] = "高清再生成 · 2K"
		return in
	}
	in.Cinema, in.ReferenceVideo, in.ReferenceSeconds = o.Mode, o.Video, q.referenceSeconds
	in.TargetSeconds, in.Instruction = o.Seconds, strings.TrimSpace(o.Instruction)
	in.Shot["performance_style"] = "修改原片"
	if o.Mode == "extend" {
		in.Shot["performance_style"] = "续拍片段"
	}
	return in
}

func (q Performance) sourceNotice(in providers.Input) string {
	if q.sourceTask != "" {
		return "高清再生成 1 次 · MiniMax · 2K\n仅提交当前样片的云端任务编号，不重新上传素材。需要同一账号已开通此服务，可能另行计费。生成后请重新审看声音和画面。"
	}
	result := "修改原片，时长由模型决定"
	if in.Cinema == "extend" {
		result = fmt.Sprintf("向后续拍 %d 秒，请审看生成片段，工作台不会自动拼接", in.TargetSeconds)
	}
	return fmt.Sprintf("视频 1 次 · 千问 · %s\n%s。发送 %.1f 秒原片（含原声）和本次要求，不发送其他项目素材。输入视频与输出均可能计费，请确认素材已获授权。", in.Config["resolution"], result, q.referenceSeconds)
}
