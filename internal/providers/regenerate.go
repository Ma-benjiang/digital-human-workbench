package providers

import (
	"context"
	"errors"
	"net/http"
	"strings"
)

// Config describes the source generation, not the requested 2K output.
func (c *Client) validateRegeneration(in Input) error {
	const base = MiniMaxAPI
	if in.Stage != "video" || c.Provider != "minimax" || c.Base != base || strings.TrimRight(str(in.Config["base_url"]), "/") != base {
		return invalid("视频再生成仅支持 MiniMax 国内官方接口的源任务")
	}
	if c.Model != "MiniMax-H3" || in.Config["model"] != "MiniMax-H3" || in.Config["resolution"] != "768P" {
		return invalid("再生成 2K 视频需要 MiniMax-H3 的 768P 源任务")
	}
	if strings.TrimSpace(in.SourceTaskID) == "" {
		return invalid("请选择已成功生成的源任务")
	}
	return nil
}

func (c *Client) regenerate(ctx context.Context, in Input) (Result, error) {
	// VideoRegenerationSourceTaskReq excludes content. Omit generate_audio
	// to inherit the source task's audio setting.
	sourceID := strings.TrimSpace(in.SourceTaskID)
	data, err := c.json(ctx, http.MethodPost, "/v2/video_regeneration", M{
		"model":          "MiniMax-H3",
		"source_task_id": sourceID,
		"resolution":     "2K",
		"aigc_watermark": false,
	}, nil)
	if err != nil {
		// Preserve submission certainty without exposing provider or network details.
		safe := &Error{Message: "再生成提交结果待确认，请先检查 MiniMax 控制台，勿重复提交"}
		var pe *Error
		if errors.As(err, &pe) {
			safe.Status, safe.Definitive = pe.Status, pe.Definitive
		}
		if safe.Definitive {
			safe.Message = "MiniMax 拒绝再生成，请在控制台检查账号和白名单，确认源任务是同一账号近 7 天内成功生成的 768P 视频"
		}
		return Result{}, safe
	}
	id, _ := data["task_id"].(string)
	id = strings.TrimSpace(id)
	if id == "" || id == sourceID {
		return Result{}, &Error{Message: "未取得新的再生成任务 ID，请先检查 MiniMax 控制台，勿重复提交"}
	}
	return Result{TaskID: id, Status: "pending", Extension: ".mp4"}, nil
}
