package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

func openVideo(path string) (*ui.VideoPlayer, string) {
	p, e := video.Open(path)
	if e != nil {
		return nil, e.Error()
	}
	p.Pause()
	return p, ""
}
