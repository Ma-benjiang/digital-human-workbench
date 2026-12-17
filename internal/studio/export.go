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
	destination := filepath.Join(folder, shotID+".mp4")
	if Exists(destination) && !overwrite {
		return fmt.Errorf("导出文件已存在：%s.mp4，请选择覆盖或另一个文件夹", shotID)
	}
	if e = os.MkdirAll(folder, 0700); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	video := p.Record(shotID, "video")
	progress("正在导出 " + shotID)
	if raw {
		e = Copy(Str(video["path"]), destination)
	} else {
		audio := p.Record(shotID, "audio")
		e = media.ExportWithMode(ctx, ffmpeg, Str(video["path"]), Str(audio["path"]), destination, Str(shot["t"]), Bool(Obj(p.Config["output"])["subtitles"]), resolveExportAudioMode(p, video))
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
