package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type regenerationTransport func(*http.Request) (*http.Response, error)

func (f regenerationTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func regenerationInput() Input {
	return Input{
		Provider: "minimax", Stage: "video", SourceTaskID: "424010985738629",
		Config: M{"base_url": "https://api.minimax.cn/", "model": "MiniMax-H3", "resolution": "768P", "ratio": "9:16"},
	}
}

func TestMiniMaxRegenerationSubmitAndPoll(t *testing.T) {
	in := regenerationInput()
	in.Image, in.Audio = "never-read.png", "never-read.wav"
	in.Shot = M{"prompt": "never send this"}
	c := New(in.Provider, in.Config, "fixture")
	calls := 0
	c.HTTP.Transport = regenerationTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("Content-Type") != "application/json" {
			t.Fatal("missing MiniMax headers")
		}
		var response string
		switch r.Method + " " + r.URL.String() {
		case "POST https://api.minimax.cn/v2/video_regeneration":
			var body M
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			want := M{"model": "MiniMax-H3", "source_task_id": in.SourceTaskID, "resolution": "2K", "aigc_watermark": false}
			if !reflect.DeepEqual(body, want) {
				t.Fatalf("unexpected regeneration body: %v", body)
			}
			response = `{"task_id":"424010985738631"}`
		case "GET https://api.minimax.cn/v2/query/video_generation/424010985738631":
			response = `{"task":{"status":"succeeded","task_type":"regeneration","resolution":"2K","content":{"url":"https://example.org/2k.mp4"}}}`
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
	})
	ctx := context.Background()
	task, err := c.Submit(ctx, in)
	if err != nil || calls != 1 || task.TaskID != "424010985738631" || task.Status != "pending" || task.Extension != ".mp4" {
		t.Fatalf("submit: %+v %v (%d calls)", task, err, calls)
	}
	done, err := c.Poll(ctx, "video", task.TaskID)
	if err != nil || calls != 2 || done.Status != "succeeded" || done.URL != "https://example.org/2k.mp4" {
		t.Fatalf("poll: %+v %v (%d calls)", done, err, calls)
	}
}

func TestMiniMaxRegenerationRejectsInvalidSource(t *testing.T) {
	check := func(in Input, c *Client) {
		t.Helper()
		c.HTTP.Transport = regenerationTransport(func(*http.Request) (*http.Response, error) {
			t.Fatal("invalid source reached the network")
			return nil, nil
		})
		if _, err := c.Submit(context.Background(), in); !Definitive(err) {
			t.Fatalf("expected local rejection of %v (client %s, %s), got %v", in, c.Model, c.Base, err)
		}
	}
	for _, base := range []string{"https://api.minimax.io", "http://api.minimax.cn", "https://api.minimax.cn.example.org", "https://api.minimax.cn@other.example.org", "https://api.minimax.cn/v1", "https://api.minimax.cn?x=1"} {
		in := regenerationInput()
		c := New(in.Provider, in.Config, "fixture")
		in.Config["base_url"] = base
		check(in, c)
		check(in, New(in.Provider, in.Config, "fixture"))
	}
	for _, model := range []string{"MiniMax-H3-Lite", "MiniMax-H3-Highspeed", "MiniMax-H3-Max", "MiniMax-H3-Max-Turbo", "MiniMax-H3-New"} {
		in := regenerationInput()
		in.Config["model"] = model
		check(in, New(in.Provider, in.Config, "fixture"))
	}
	in := regenerationInput()
	c := New(in.Provider, in.Config, "fixture")
	c.Base = "https://api.minimax.io"
	check(in, c)
	c = New(in.Provider, in.Config, "fixture")
	c.Model = "MiniMax-H3-Lite"
	check(in, c)
	in.Config["resolution"] = "2K"
	check(in, New(in.Provider, in.Config, "fixture"))
	in = regenerationInput()
	in.SourceTaskID = " \t"
	check(in, New(in.Provider, in.Config, "fixture"))
}

func TestMiniMaxRegenerationFailureNeverRetries(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		body       string
		definitive bool
	}{
		{"permission", 403, `{"message":"private detail"}`, true},
		{"provider", 200, `{"error":{"message":"private detail"}}`, true},
		{"server", 500, `private detail`, false},
		{"network", 0, "", false},
		{"malformed", 200, `{"task_id":`, false},
		{"missing", 200, `{}`, false},
		{"invalid", 200, `{"task_id":{"message":"private detail"}}`, false},
		{"source echoed", 200, `{"task_id":"424010985738629"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := regenerationInput()
			c := New(in.Provider, in.Config, "fixture")
			calls := 0
			c.HTTP.Transport = regenerationTransport(func(*http.Request) (*http.Response, error) {
				calls++
				if tc.status == 0 {
					return nil, errors.New("private detail")
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})
			task, err := c.Submit(context.Background(), in)
			if calls != 1 || err == nil || task.TaskID != "" || Definitive(err) != tc.definitive || strings.Contains(err.Error(), "private detail") {
				t.Fatalf("submit: %+v %v (%d calls)", task, err, calls)
			}
		})
	}
}
