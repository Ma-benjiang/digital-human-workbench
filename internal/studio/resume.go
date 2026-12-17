package studio

import "errors"

// Remaining preserves queued work across restarts without silently creating tasks.
// The UI shows an estimate and asks for the same explicit Generate click.
func (s *Store) Remaining(j Job) ([]string, error) {
	p, e := s.Load(j.Project)
	if e != nil {
		return nil, e
	}
	ids := []string{}
	for _, id := range j.IDs {
		if j.Stage == "storyboard_images" {
			shot, e := p.Find(id)
			if e != nil {
				return nil, e
			}
			need := false
			for i := range p.ShotStoryboard(shot) {
				stKey := ImageStageKey(i)
				r := p.StageRecord(id, stKey)
				if contains([]string{"pending", "download_failed", "submitting", "uncertain"}, Str(r["status"])) {
					return nil, errors.New("请先在产物卡中恢复或确认原云端任务，再继续剩余条目")
				}
				if _, er := p.Require(shot, stKey, false); er != nil {
					need = true
				}
			}
			if need {
				ids = append(ids, id)
			}
			continue
		}
		r := p.StageRecord(id, j.Stage)
		if j.Stage != "text" && contains([]string{"pending", "download_failed", "submitting", "uncertain"}, Str(r["status"])) {
			return nil, errors.New("请先在产物卡中恢复或确认原云端任务，再继续剩余条目")
		}
		if j.Stage == "text" || j.Stage == "enroll" {
			if r["status"] != "ready" {
				ids = append(ids, id)
			}
			continue
		}
		shot, e := p.Find(id)
		if e != nil {
			return nil, e
		}
		if _, e = p.Require(shot, j.Stage, false); e != nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("该任务产物已完成，无需继续生成")
	}
	return ids, nil
}
