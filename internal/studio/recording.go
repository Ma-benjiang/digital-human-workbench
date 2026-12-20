package studio

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"koubo.workbench/internal/media"
)

func recordingFingerprint(shot M, hash string) string {
	// Changing the provider or voice ID must not invalidate a user-supplied performance.
	return Digest(M{"recording": hash, "text": shot["t"]})
}

func (s *Store) ImportRecording(project, id, file string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待当前任务结束")
	}
	p, err := s.Load(project)
	if err != nil {
		return err
	}
	if p.Unresolved() {
		return errors.New("请先核实或恢复未完成的云端任务")
	}
	shot, err := p.Find(id)
	if err != nil {
		return err
	}
	ext := strings.ToLower(filepath.Ext(file))
	if ext != ".wav" && ext != ".mp3" {
		return errors.New("参考音频只支持 WAV 或 MP3")
	}
	seconds, err := media.AudioSeconds(file)
	if err != nil {
		return err
	}
	if seconds < 2 || seconds > p.MaxAudioSeconds() {
		return fmt.Errorf("录音 %.2f 秒，当前制作方式需要 2–%.0f 秒，请先剪辑录音", seconds, p.MaxAudioSeconds())
	}
	dst, hash, err := p.copyLocalInput(file)
	if err != nil {
		return err
	}
	r := M{"path": dst, "sha256": hash, "seconds": seconds, "provider": "local",
		"status": "ready", "review": M{"accepted": false}, "fingerprint": recordingFingerprint(shot, hash),
		"previous": archive(p.Record(id, "audio"))}
	p.Put(id, "audio", r)
	return p.Invalidate()
}

func (p *Project) copyLocalInput(file string) (string, string, error) {
	h := Hash(file)
	if h == "" {
		return "", "", errors.New("无法读取素材")
	}
	target := filepath.Join(p.Ref.Root, "inputs", h+strings.ToLower(filepath.Ext(file)))
	if err := Copy(file, target); err != nil {
		return "", "", err
	}
	if Hash(target) != h {
		return "", "", errors.New("素材在导入时发生变化，请重新选择")
	}
	return target, h, nil
}

func (p *Project) keepPreviousVideo(id string) {
	r := p.Record(id, "video")
	// Prefer the last approved take over a succession of failed attempts.
	if Str(r["path"]) == "" || !Bool(Obj(r["review"])["accepted"]) && Str(p.Record(id, "previous_video")["path"]) != "" {
		return
	}
	old := Clone(r)
	delete(old, "previous")
	p.Put(id, "previous_video", old)
}

func (s *Store) RestoreVideo(project, id string) error {
	s.action.Lock()
	defer s.action.Unlock()
	if s.Busy() {
		return errors.New("请等待当前操作结束")
	}
	p, err := s.Load(project)
	if err != nil {
		return err
	}
	if p.Unresolved() {
		return errors.New("请先处理未完成任务")
	}
	shot, err := p.Find(id)
	if err != nil {
		return err
	}
	old := p.Record(id, "previous_video")
	if Str(old["sha256"]) == "" || Hash(Str(old["path"])) != Str(old["sha256"]) {
		return errors.New("上一版文件已变化或不存在")
	}
	if !p.videoMatches(shot, old) {
		return errors.New("声音、画面或制作配置已变，上一版仅可对比，请先恢复对应输入")
	}
	current := p.Record(id, "video")
	p.Put(id, "previous_video", current)
	old["status"], old["review"] = "ready", M{"accepted": false}
	p.Put(id, "video", old)
	return p.Invalidate()
}
