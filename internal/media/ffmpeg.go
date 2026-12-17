// Package media manages optional FFmpeg without installing anything at startup.
package media

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"koubo.workbench/internal/fsutil"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Status struct {
	Available                      bool
	Path, Source, Version, Message string
}
type Manager struct {
	CacheDir, Configured string
	Client               *http.Client
	ReleaseURL           string
	Probe                func(string) (string, error)
}

func New(cache string) *Manager {
	return &Manager{CacheDir: cache, Client: &http.Client{Timeout: 5 * time.Minute}, ReleaseURL: "https://api.github.com/repos/eugeneware/ffmpeg-static/releases/tags/b6.1.1"}
}
func executable() string {
	if runtime.GOOS == "windows" {
		return "ffmpeg.exe"
	}
	return "ffmpeg"
}
func Check(file string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, file, "-version").CombinedOutput()
	line := strings.SplitN(string(out), "\n", 2)[0]
	if err != nil || !strings.HasPrefix(line, "ffmpeg version") {
		return "", errors.New("所选文件不是可运行的FFmpeg")
	}
	return line, nil
}

// Detect only examines local files; it never performs a network request.
func (m *Manager) Detect() Status {
	candidates := [][2]string{}
	if m.Configured != "" {
		candidates = append(candidates, [2]string{m.Configured, "用户选择"})
	}
	if file, err := exec.LookPath(executable()); err == nil {
		candidates = append(candidates, [2]string{file, "系统安装"})
	}
	if runtime.GOOS == "darwin" {
		for _, p := range []string{"/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg", "/opt/local/bin/ffmpeg"} {
			candidates = append(candidates, [2]string{p, "系统安装"})
		}
	}
	candidates = append(candidates, [2]string{filepath.Join(m.CacheDir, executable()), "应用缓存"})
	for _, c := range candidates {
		if version, err := m.check(c[0]); err == nil {
			return Status{Available: true, Path: c[0], Source: c[1], Version: version}
		}
	}
	return Status{Message: "未找到FFmpeg。可以下载、选择本机文件，或暂不使用；不会自动下载。"}
}
func (m *Manager) Select(file string) (Status, error) {
	if _, err := m.check(file); err != nil {
		return Status{}, err
	}
	m.Configured = file
	return m.Detect(), nil
}

// Download is only invoked after a user explicitly chooses Download.
func (m *Manager) Download(ctx context.Context, consent bool, progress func(string)) (Status, error) {
	if !consent {
		return Status{}, errors.New("用户尚未同意下载")
	}
	if current := m.Detect(); current.Available {
		return current, nil
	}
	progress("正在读取下载版本和校验信息…")
	req, err := http.NewRequestWithContext(ctx, "GET", m.ReleaseURL, nil)
	if err != nil {
		return Status{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "KouboWorkbench/0.1")
	res, err := m.Client.Do(req)
	if err != nil {
		return Status{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return Status{}, fmt.Errorf("无法读取下载信息（HTTP %d），可手动选择本机文件", res.StatusCode)
	}
	var raw struct {
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&raw); err != nil {
		return Status{}, err
	}
	name := assetName(runtime.GOOS, runtime.GOARCH)
	url, digest := "", ""
	for _, a := range raw.Assets {
		if a.Name == name {
			url, digest = a.URL, strings.TrimPrefix(a.Digest, "sha256:")
			break
		}
	}
	if url == "" || len(digest) != 64 {
		return Status{}, errors.New("此平台没有可校验的下载文件，请手动下载并选择FFmpeg")
	}
	if err = os.MkdirAll(m.CacheDir, 0700); err != nil {
		return Status{}, err
	}
	tmp, err := os.MkdirTemp(m.CacheDir, ".download-")
	if err != nil {
		return Status{}, err
	}
	defer os.RemoveAll(tmp)
	progress("正在下载FFmpeg，不会修改系统安装…")
	req, err = http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return Status{}, err
	}
	download, err := m.Client.Do(req)
	if err != nil {
		return Status{}, err
	}
	defer download.Body.Close()
	if download.StatusCode != 200 {
		return Status{}, fmt.Errorf("下载失败（HTTP %d）", download.StatusCode)
	}
	archive := filepath.Join(tmp, "binary.gz")
	f, err := os.Create(archive)
	if err != nil {
		return Status{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h, &downloadProgress{report: progress}), io.LimitReader(download.Body, 160<<20))
	f.Close()
	if err != nil {
		return Status{}, err
	}
	if n >= 160<<20 {
		return Status{}, errors.New("下载文件超过限制")
	}
	if hex.EncodeToString(h.Sum(nil)) != digest {
		return Status{}, errors.New("下载校验失败，未安装此文件")
	}
	f, err = os.Open(archive)
	if err != nil {
		return Status{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return Status{}, err
	}
	defer gz.Close()
	target := filepath.Join(tmp, executable())
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY, 0700)
	if err != nil {
		return Status{}, err
	}
	n, err = io.Copy(out, io.LimitReader(gz, 250<<20))
	out.Close()
	if err != nil {
		return Status{}, err
	}
	if n >= 250<<20 {
		return Status{}, errors.New("解压文件超过限制")
	}
	if _, err = m.check(target); err != nil {
		return Status{}, err
	}
	destination := filepath.Join(m.CacheDir, executable())
	if err = fsutil.Replace(target, destination); err != nil {
		return Status{}, err
	}
	progress("FFmpeg已准备好")
	return m.Detect(), nil
}

func assetName(goos, arch string) string {
	if goos == "windows" {
		goos = "win32"
	}
	if arch == "amd64" {
		arch = "x64"
	}
	return "ffmpeg-" + goos + "-" + arch + ".gz"
}

func (m *Manager) check(file string) (string, error) {
	if m.Probe != nil {
		return m.Probe(file)
	}
	return Check(file)
}

type downloadProgress struct {
	n      int64
	last   time.Time
	report func(string)
}

func (p *downloadProgress) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if time.Since(p.last) > 500*time.Millisecond {
		p.report(fmt.Sprintf("正在下载 FFmpeg：%.1f MB", float64(p.n)/(1<<20)))
		p.last = time.Now()
	}
	return len(b), nil
}
