package studio

import (
	"context"
	"errors"
	"fmt"
	"koubo.workbench/internal/media"
	"koubo.workbench/internal/providers"
	"os"
	"path/filepath"
	"strings"
)

func resolveExportAudioMode(p *Project, video M) media.AudioMode {
	switch Str(Obj(p.Config["output"])["audio_track"]) {
	case "voice":
		return media.AudioModeReplaceVoice
	case "video":
		return media.AudioModeKeepVideo
	case "mix":
		return media.AudioModeMix
	default:
		if p != nil && p.IsVoiceoverBroll() {
			videoAudioMode := Str(Obj(video["snapshot"])["AudioMode"])
			if videoAudioMode == "" {
				videoAudioMode = p.VoiceoverAudioMode()
			}
			if providers.NormalizeVoiceoverAudioMode(videoAudioMode) == providers.VoiceoverAudioNative {
				return media.AudioModeKeepVideo
			}
			return media.AudioModeMix
		}
		provider := Str(video["provider"])
		model := Str(Obj(video["config"])["model"])
		if providers.IsAliyunS2V(provider, model) {
			return media.AudioModeReplaceVoice
		}
		return media.AudioModeKeepVideo
	}
}

func shouldKeepVideoAudio(p *Project, video M) bool {
	return resolveExportAudioMode(p, video) == media.AudioModeKeepVideo
}

func (s *Store) Export(ctx context.Context, project, shotID, folder, ffmpeg string, raw, overwrite bool, progress func(string)) error {
	destination := filepath.Join(folder, strings.TrimSpace(shotID)+".mp4")
	return s.ExportFile(ctx, project, shotID, destination, ffmpeg, raw, overwrite, progress)
}

func (s *Store) ExportFile(ctx context.Context, project, shotID, destination, ffmpeg string, raw, overwrite bool, progress func(string)) error {
	if !strings.EqualFold(filepath.Ext(destination), ".mp4") {
		return errors.New("请使用 .mp4 文件名")
	}
	folder := filepath.Dir(destination)
	s.action.Lock()
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		s.action.Unlock()
		return errors.New("请等待任务结束")
	}
	s.busy = true
	s.mu.Unlock()
	s.action.Unlock()
	defer func() { s.mu.Lock(); s.busy = false; s.mu.Unlock(); s.Notify() }()
	p, e := s.Load(project)
	if e != nil {
		return e
	}
	shotID = strings.TrimSpace(shotID)
	if shotID == "" {
		return errors.New("请选择要导出的条目")
	}
	shot, e := p.Find(shotID)
	if e != nil {
		return e
	}
	if _, e = p.Require(shot, "video", true); e != nil {
		return e
	}
	if !raw {
		if _, e = p.Require(shot, "audio", true); e != nil {
			return e
		}
	}
	video := p.Record(shotID, "video")
	if info, err := os.Stat(destination); err == nil {
		if source, err := os.Stat(Str(video["path"])); err == nil && os.SameFile(source, info) {
			return errors.New("请选择其他文件名，保留生成视频供后续编辑")
		}
	}
	if Exists(destination) && !overwrite {
		return fmt.Errorf("文件 %s 已存在，请选择其他名称或确认替换", filepath.Base(destination))
	}
	if e = os.MkdirAll(folder, 0700); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	progress("正在导出 " + filepath.Base(destination))
	if raw {
		e = Copy(Str(video["path"]), destination)
	} else {
		audio := p.Record(shotID, "audio")
		e = media.ExportWithMode(ctx, ffmpeg, Str(video["path"]), Str(audio["path"]), destination, resolveExportAudioMode(p, video))
	}
	if e != nil {
		return e
	}
	stage := "export"
	if raw {
		stage = "raw_export"
	}
	p.Put(shotID, stage, M{"status": "ready", "path": destination, "sha256": Hash(destination), "fingerprint": p.Fingerprint(shot, "export"), "raw": raw, "review": M{"accepted": true}})
	return p.Save()
}
