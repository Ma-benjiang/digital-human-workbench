package providers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"koubo.workbench/internal/fsutil"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var urlQueryRe = regexp.MustCompile(`\?[^\s"']*`)

func requestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func describeNetError(err error) string {
	if err == nil {
		return "未知网络错误"
	}
	if errors.Is(err, context.Canceled) {
		return "请求已取消"
	}
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		return "连接或响应超时"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "域名解析失败，请检查网络或代理"
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		err = ue.Err
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "connection refused"):
		return "连接被拒绝，请检查本机代理或接口地址"
	case errors.Is(err, io.EOF) || strings.Contains(low, "eof") || strings.Contains(low, "connection reset") || strings.Contains(low, "broken pipe"):
		return "网络连接中途断开"
	case strings.Contains(low, "tls") || strings.Contains(low, "x509"):
		return "TLS/HTTPS 握手失败，请检查系统时间或网络代理"
	}
	clean := strings.TrimSpace(urlQueryRe.ReplaceAllString(msg, ""))
	if clean == "" {
		return "网络请求异常"
	}
	r := []rune(clean)
	if len(r) > 100 {
		return string(r[:100]) + "…"
	}
	return clean
}

func (c *Client) headers() map[string]string {
	return map[string]string{"Authorization": "Bearer " + c.Key, "Content-Type": "application/json"}
}
func (c *Client) request(ctx context.Context, method, path string, body io.Reader, headers map[string]string) ([]byte, error) {
	if NormalizeVendor(c.Provider) == "" {
		return nil, unsupportedVendor()
	}
	u := path
	if !strings.HasPrefix(u, "http") {
		u = c.Base + path
	}
	req, e := http.NewRequestWithContext(ctx, method, u, body)
	if e != nil {
		return nil, invalid("接口地址无效")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, e := c.HTTP.Do(req)
	if e != nil {
		return nil, &Error{Message: fmt.Sprintf("网络请求未完成（%s）；请恢复已有任务或检查控制台，不要直接重新提交", describeNetError(e))}
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if e != nil {
		return nil, &Error{Message: "服务响应中断，提交结果可能未知"}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		message := map[int]string{401: "密钥无效或没有权限", 403: "账号无访问权限", 402: "余额不足", 429: "请求限流，请稍后再试"}[res.StatusCode]
		if message == "" && res.StatusCode == http.StatusBadRequest {
			var data M
			if json.Unmarshal(b, &data) == nil {
				message = requestRejection(data)
			}
		}
		if message == "" {
			message = "请检查供应商控制台中的请求日志"
		}
		return nil, &Error{
			Message:    fmt.Sprintf("HTTP %d：%s", res.StatusCode, message),
			Definitive: res.StatusCode >= 400 && res.StatusCode < 500 && res.StatusCode != 408,
			Status:     res.StatusCode,
		}
	}
	return b, nil
}
func (c *Client) json(ctx context.Context, method, path string, body any, headers map[string]string) (M, error) {
	var buf io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			return nil, invalid("请求参数无效")
		}
		buf = bytes.NewReader(b)
	}
	if headers == nil {
		headers = c.headers()
	}
	b, e := c.request(ctx, method, path, buf, headers)
	if e != nil {
		return nil, e
	}
	var data M
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e = d.Decode(&data); e != nil {
		return nil, &Error{Message: "服务返回的 JSON 不完整，提交结果可能未知"}
	}
	if er := obj(data["error"]); len(er) > 0 {
		return nil, invalid("供应商拒绝请求：" + str(er["message"]))
	}
	if code := str(data["code"]); code != "" && code != "0" {
		return nil, invalid("供应商拒绝请求：" + str(data["message"]))
	}
	if err := miniMaxError(data); err != nil {
		return nil, err
	}
	return data, nil
}

// Map known rejections without copying submitted data from an HTTP error body.
func requestRejection(data M) string {
	base := obj(data["base_resp"])
	switch str(base["status_code"]) {
	case "1008":
		return "MiniMax 余额不足，请检查账户余额"
	case "1004":
		return "MiniMax 鉴权失败，请在账号设置检查 API Key"
	}
	code := str(data["code"])
	if code == "" {
		code = str(obj(data["error"])["code"])
	}
	switch code {
	case "InvalidApiKey", "invalid_api_key":
		return "请在账号设置检查 API Key"
	case "ModelNotFound", "model_not_found":
		return "模型不存在或账号无访问权限，请在账号设置检查型号"
	case "InvalidParameter", "invalid_parameter":
		return "请求参数无效，请核对模型和素材要求"
	}
	return ""
}

func miniMaxError(data M) error {
	if r := obj(data["base_resp"]); str(r["status_code"]) != "" && number(r["status_code"]) != 0 {
		return invalid("供应商拒绝请求：" + str(r["status_msg"]))
	}
	return nil
}
func (c *Client) upload(ctx context.Context, path, route string, fields map[string]string, headers map[string]string) (M, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			return nil, err
		}
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, invalid("无法读取上传文件")
	}
	defer f.Close()
	part, e := w.CreateFormFile("file", filepath.Base(path))
	if e != nil {
		return nil, e
	}
	if _, e = io.Copy(part, io.LimitReader(f, 51<<20)); e != nil {
		return nil, e
	}
	if e = w.Close(); e != nil {
		return nil, e
	}
	if headers == nil {
		headers = c.headers()
	}
	headers["Content-Type"] = w.FormDataContentType()
	b, e := c.request(ctx, "POST", route, &buf, headers)
	if e != nil {
		return nil, e
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return M{}, nil
	}
	var data M
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if e = d.Decode(&data); e != nil {
		return nil, &Error{Message: "上传响应不完整"}
	}
	return data, miniMaxError(data)
}

// Download intentionally uses a separate client and never sends provider credentials.
func Download(ctx context.Context, remote, target string) error {
	u, e := url.Parse(remote)
	if e != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return fmt.Errorf("产物下载地址无效")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", remote, nil)
	if e != nil {
		return e
	}
	res, e := (&http.Client{Timeout: 5 * time.Minute}).Do(req)
	if e != nil {
		return fmt.Errorf("产物下载失败；可重试下载已有任务")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("产物下载失败（HTTP %d）；请查询已有任务刷新地址", res.StatusCode)
	}
	if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(target), ".download-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	n, e := io.Copy(f, io.LimitReader(res.Body, 1<<30))
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if n == 0 || n >= 1<<30 {
		return fmt.Errorf("下载结果为空或超过大小限制")
	}
	return fsutil.Replace(f.Name(), target)
}

func (c *Client) uploadOSS(ctx context.Context, file, route string, fields map[string]string) (M, error) {
	return c.upload(ctx, file, route, fields, map[string]string{})
}
