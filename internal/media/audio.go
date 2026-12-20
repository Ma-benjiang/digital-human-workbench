package media

import (
	"fmt"
	"io"
	"os"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
)

// AudioSeconds measures decoded frames; no FFmpeg or estimated text length.
func AudioSeconds(path string) (float64, error) {
	f, e := os.Open(path)
	if e != nil {
		return 0, e
	}
	defer f.Close()
	d, _, e := audio.NewDecoder(f)
	if e != nil {
		return 0, fmt.Errorf("无法解码配音，请使用 WAV 或 MP3：%w", e)
	}
	if d.SampleRate() <= 0 || d.Channels() <= 0 {
		return 0, fmt.Errorf("配音采样率无效")
	}
	var samples int64
	buf := make([]float32, 8192)
	for {
		n, e := d.Read(buf)
		samples += int64(n)
		if e == io.EOF {
			break
		}
		if e != nil {
			return 0, e
		}
		if n == 0 {
			return 0, fmt.Errorf("配音解码未完成")
		}
		if samples > int64(d.SampleRate()*d.Channels()*600) {
			return 0, fmt.Errorf("录音超过十分钟")
		}
	}
	return float64(samples) / float64(d.Channels()*d.SampleRate()), nil
}
