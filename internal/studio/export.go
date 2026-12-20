package studio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"koubo.workbench/internal/fsutil"
)

func (s *Store) beginExport() error {
	s.action.Lock()
	defer s.action.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy {
		return errors.New("请等待任务结束")
	}
	s.busy = true
	return nil
}

func (s *Store) endExport() {
	s.mu.Lock()
	s.busy = false
	s.mu.Unlock()
	s.Notify()
}

func (s *Store) ExportFile(ctx context.Context, project, shotID, destination string, overwrite bool, progress func(string)) error {
	if !strings.EqualFold(filepath.Ext(destination), ".mp4") {
		return errors.New("请使用 .mp4 文件名")
	}
	if err := s.beginExport(); err != nil {
		return err
	}
	defer s.endExport()
	if err := ctx.Err(); err != nil {
		return err
	}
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
	source, e := p.Require(shot, "video", true)
	if e != nil {
		return e
	}
	if info, err := os.Stat(destination); err == nil {
		for _, key := range []string{"video", "audio", "previous_video"} {
			if original, err := os.Stat(Str(p.Record(shotID, key)["path"])); err == nil && os.SameFile(original, info) {
				return errors.New("请选择其他文件名，避免覆盖视频或参考音频")
			}
		}
		if !overwrite {
			return fmt.Errorf("文件 %s 已存在，请选择其他名称或确认替换", filepath.Base(destination))
		}
	}
	if e = os.MkdirAll(filepath.Dir(destination), 0700); e != nil {
		return fmt.Errorf("无法创建导出目录，请更换保存位置：%w", e)
	}
	if progress != nil {
		progress("正在导出 " + filepath.Base(destination))
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if err := copyVerifiedExport(ctx, source, destination); err != nil {
		return err
	}
	p.Put(shotID, "export", M{"status": "ready", "path": destination, "sha256": source["sha256"],
		"fingerprint": p.Fingerprint(shot, "export"), "review": M{"accepted": true}})
	if err := p.Save(); err != nil {
		return fmt.Errorf("文件已导出，但未能保存导出记录，请检查工程目录：%w", err)
	}
	return nil
}

// Check the bytes written to the destination volume against the reviewed file
// before replacing a previous export. No FFmpeg installation is needed here.
func copyVerifiedExport(ctx context.Context, source M, destination string) error {
	dir, err := os.MkdirTemp(filepath.Dir(destination), ".export-*")
	if err != nil {
		return fmt.Errorf("无法创建临时文件，请检查保存位置：%w", err)
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "output.mp4")
	if err := Copy(Str(source["path"]), tmp); err != nil {
		return fmt.Errorf("复制失败，请检查源文件和目标磁盘空间：%w", err)
	}
	if want := Str(source["sha256"]); want == "" || Hash(tmp) != want {
		return errors.New("导出文件与审核版本不符，请检查源文件并重新审核")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := fsutil.Replace(tmp, destination); err != nil {
		return fmt.Errorf("无法保存成片，请关闭占用文件的播放器或更换目录：%w", err)
	}
	return nil
}
