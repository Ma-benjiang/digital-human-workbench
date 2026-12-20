package studio

import (
	"context"
	"errors"
	"github.com/zalando/go-keyring"
	"koubo.workbench/internal/providers"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type memoryVault struct {
	values map[string]string
	fail   bool
}

func (v *memoryVault) Get(k string) (string, error) {
	if s := v.values[k]; s != "" {
		return s, nil
	}
	return "", keyring.ErrNotFound
}
func (v *memoryVault) Set(k, s string) error {
	if v.fail {
		return errors.New("vault unavailable")
	}
	v.values[k] = s
	return nil
}
func (v *memoryVault) Delete(k string) error { delete(v.values, k); return nil }

type fakeAdapter struct {
	submit func(providers.Input) (providers.Result, error)
	poll   func(string, string) (providers.Result, error)
}

func (f fakeAdapter) Validate(in providers.Input) error { return nil }
func (f fakeAdapter) Submit(ctx context.Context, in providers.Input) (providers.Result, error) {
	return f.submit(in)
}
func (f fakeAdapter) Poll(ctx context.Context, stage, id string) (providers.Result, error) {
	return f.poll(stage, id)
}
func configureTestModels(t *testing.T, s *Store) {
	t.Helper()
	c := DefaultConfig()
	for stage, model := range map[string]string{"text": "qwen-plus", "image": "qwen-image-3.0-pro", "voice": "qwen-audio-3.1-tts-plus", "video": "MiniMax-H3-Lite"} {
		vendor := "aliyun"
		if stage == "video" {
			vendor = "minimax"
		}
		c[stage+"_provider"] = vendor
		Obj(Obj(c[stage+"s"])[vendor])["model"] = model
	}
	if err := s.SaveModels(c); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (*Store, *Engine, ProjectRef) {
	t.Helper()
	s, e := New(t.TempDir(), &memoryVault{values: map[string]string{}})
	if e != nil {
		t.Fatal(e)
	}
	for _, k := range KeyNames {
		if e = s.SaveKey(k, "secret-for-"+k); e != nil {
			t.Fatal(e)
		}
	}
	r, e := s.CreateProject("中文产品", providers.ModeTalkingHead)
	if e != nil {
		t.Fatal(e)
	}
	configureTestModels(t, s)
	engine := NewEngine(s)
	engine.PollInterval = time.Millisecond
	engine.Measure = func(string) (float64, error) { return 12, nil }
	engine.Download = func(ctx context.Context, remote, path string) error { return WriteFile(path, []byte(remote)) }
	return s, engine, r
}
func WriteFile(path string, b []byte) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	return os.WriteFile(path, b, 0600)
}
func waitJob(t *testing.T, e *Engine) {
	t.Helper()
	done := make(chan struct{})
	go func() { e.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		e.Pause()
		<-done
		t.Fatal("task did not finish")
	}
}
func lastStatus(t *testing.T, s *Store, want string) {
	t.Helper()
	jobs := s.JobList()
	if len(jobs) == 0 || jobs[len(jobs)-1].Status != want {
		t.Fatalf("jobs %+v", jobs)
	}
}
func TestFullFlowReuseReviewAndInvalidation(t *testing.T) {
	s, e, ref := fixture(t)
	p, _ := s.Load(ref.ID)
	shot := Clone(p.Script[0])
	shot["t"], shot["use_reference"], shot["voice_provider"], shot["voice_id"] = "第一条卖点", true, "aliyun", "existing-voice"
	shot["voice_model"] = p.VoiceConfig()["model"]
	if err := s.SaveScene(ref.ID, shot); err != nil {
		t.Fatal(err)
	}
	shot["id"] = "s02"
	shot["t"] = "第二条卖点"
	if err := s.SaveScene(ref.ID, shot); err != nil {
		t.Fatal(err)
	}
	calls := map[string]int{}
	e.Factory = func(_ string, _ M, _ string) providers.Adapter {
		return fakeAdapter{submit: func(in providers.Input) (providers.Result, error) {
			calls[in.Stage]++
			p, _ := s.Load(ref.ID)
			if p.StageRecord(Str(in.Shot["id"]), in.Stage)["status"] != "submitting" {
				t.Error("POST before durable submitting record")
			}
			if in.Stage == "audio" {
				return providers.Result{Status: "succeeded", Data: []byte("voice"), Extension: ".wav"}, nil
			}
			return providers.Result{Status: "pending", TaskID: in.Stage + "-remote"}, nil
		}, poll: func(stage, id string) (providers.Result, error) {
			p, _ := s.Load(ref.ID)
			found := false
			for _, shot := range p.Script {
				if p.Record(Str(shot["id"]), stage)["task_id"] == id {
					found = true
				}
			}
			if !found {
				t.Error("task ID was not durable before polling")
			}
			ext := ".png"
			if stage == "video" {
				ext = ".mp4"
			}
			return providers.Result{Status: "succeeded", URL: "https://cdn.example/" + stage, Extension: ext}, nil
		}}
	}
	for _, stage := range []string{"image", "audio"} {
		for _, id := range []string{"s01", "s02"} {
			if err := e.Start(ref.ID, stage, []string{id}, 0, false, false); err != nil {
				t.Fatal(err)
			}
			waitJob(t, e)
			lastStatus(t, s, "completed")
			if err := s.Review(ref.ID, id, stage, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	if calls["image"] != 1 || calls["audio"] != 2 {
		t.Fatalf("calls %v", calls)
	}
	// Batch submissions are rejected; single-shot runs directly without a sample gate.
	if err := e.Start(ref.ID, "video", []string{"s01", "s02"}, 0, false, false); err == nil {
		t.Fatal("batch submission should be rejected")
	}
	for _, id := range []string{"s02", "s01"} {
		if err := e.Start(ref.ID, "video", []string{id}, 0, false, false); err != nil {
			t.Fatalf("single video shot %s failed: %v", id, err)
		}
		waitJob(t, e)
		lastStatus(t, s, "completed")
		if err := s.Review(ref.ID, id, "video", true); err != nil {
			t.Fatal(err)
		}
	}
	if calls["video"] != 2 {
		t.Fatal(calls)
	}
	dest := t.TempDir()
	if err := s.ExportFile(context.Background(), ref.ID, "s01", filepath.Join(dest, "s01.mp4"), false, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ExportFile(context.Background(), ref.ID, "s01", filepath.Join(dest, "s01.mp4"), false, nil); err == nil {
		t.Fatal("silently overwrote export")
	}
	p, _ = s.Load(ref.ID)
	if p.DisplayStatus(p.Script[0], "export") != "ready" {
		t.Fatal("saved original is missing from the export status")
	}
	if err := os.Remove(filepath.Join(dest, "s01.mp4")); err != nil {
		t.Fatal(err)
	}
	if p.DisplayStatus(p.Script[0], "export") == "ready" {
		t.Fatal("deleted original is still marked as exported")
	}
	source := Str(p.Record("s01", "video")["path"])
	if err := s.ExportFile(context.Background(), ref.ID, "s01", source, true, nil); err == nil {
		t.Fatal("export overwrote the editable source")
	}
	named := filepath.Join(dest, "春季新品-原片.mp4")
	if err := s.ExportFile(context.Background(), ref.ID, "s01", named, false, nil); err != nil {
		t.Fatal(err)
	}
	p, err := s.Load(ref.ID)
	if err != nil || Str(p.Record("s01", "export")["path"]) != named || Hash(named) != Hash(source) {
		t.Fatal("named export did not preserve source and recorded location")
	}
	second, _ := p.Find("s02")
	old := Str(p.Record("s02", "audio")["path"])
	second["t"] = "修改台词"
	if err := s.SaveScene(ref.ID, second); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)
	if p.Record("s02", "audio")["status"] != "stale" || p.Record("s02", "video")["status"] != "stale" || !Exists(old) {
		t.Fatal("stale propagation or artifact retention failed")
	}
	if p.Record("s02", "image")["status"] != "ready" {
		t.Fatal("text change invalidated scene")
	}
}
func TestUncertainSubmitNeverAutomaticallyRetries(t *testing.T) {
	s, e, ref := fixture(t)
	submits, polls := 0, 0
	e.Factory = func(_ string, _ M, _ string) providers.Adapter {
		return fakeAdapter{submit: func(in providers.Input) (providers.Result, error) {
			submits++
			return providers.Result{}, &providers.Error{Message: "timeout secret-for-DASHSCOPE_API_KEY", Definitive: false}
		}, poll: func(stage, id string) (providers.Result, error) {
			polls++
			return providers.Result{Status: "succeeded", URL: "https://cdn.example/result", Extension: ".png"}, nil
		}}
	}
	if err := e.Start(ref.ID, "image", []string{"s01"}, 0, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	p, _ := s.Load(ref.ID)
	r := p.Record("s01", "image")
	if r["status"] != "uncertain" || strings.Contains(Str(r["message"]), "secret-for-") {
		t.Fatal(r)
	}
	if err := e.Start(ref.ID, "image", []string{"s01"}, 0, true, false); err == nil {
		t.Fatal("force bypassed uncertainty lock")
	}
	e.Recover()
	if submits != 1 {
		t.Fatal("recovery repeated POST")
	}
	if err := s.Resolve(ref.ID, "s01", "image", "existing-id", false); err != nil {
		t.Fatal(err)
	}
	e.Recover()
	if submits != 1 || polls != 1 {
		t.Fatal(submits, polls)
	}
	p, _ = s.Load(ref.ID)
	if p.Record("s01", "image")["status"] != "ready" {
		t.Fatal(p.State)
	}
}
func TestDownloadRetryQueriesOriginalID(t *testing.T) {
	s, e, ref := fixture(t)
	posts, gets, downloads := 0, 0, 0
	e.Factory = func(_ string, _ M, _ string) providers.Adapter {
		return fakeAdapter{submit: func(in providers.Input) (providers.Result, error) {
			posts++
			return providers.Result{TaskID: "original", Status: "pending"}, nil
		}, poll: func(stage, id string) (providers.Result, error) {
			gets++
			if id != "original" {
				t.Error(id)
			}
			return providers.Result{Status: "succeeded", URL: "https://cdn.example/refreshed", Extension: ".png"}, nil
		}}
	}
	e.Download = func(ctx context.Context, remote, path string) error {
		downloads++
		if downloads == 1 {
			return errors.New("download disconnected")
		}
		return WriteFile(path, []byte("image"))
	}
	if err := e.Start(ref.ID, "image", []string{"s01"}, 0, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	p, _ := s.Load(ref.ID)
	if p.Record("s01", "image")["status"] != "download_failed" {
		t.Fatal(p.State)
	}
	if err := e.Start(ref.ID, "image", []string{"s01"}, 0, false, true); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	if posts != 1 || gets != 2 || downloads != 2 {
		t.Fatal(posts, gets, downloads)
	}
	lastStatus(t, s, "completed")
}
func TestPendingTaskSurvivesRestartAndCancellation(t *testing.T) {
	s, e, ref := fixture(t)
	called := make(chan struct{}, 1)
	posts := 0
	ready := false
	factory := func(_ string, c M, _ string) providers.Adapter {
		return fakeAdapter{submit: func(in providers.Input) (providers.Result, error) {
			posts++
			return providers.Result{TaskID: "saved-id", Status: "pending"}, nil
		}, poll: func(stage, id string) (providers.Result, error) {
			if id != "saved-id" {
				t.Error(id)
			}
			if ready {
				return providers.Result{Status: "succeeded", URL: "https://cdn.example/file", Extension: ".png"}, nil
			}
			select {
			case called <- struct{}{}:
			default:
			}
			return providers.Result{Status: "pending"}, nil
		}}
	}
	e.Factory = factory
	if err := e.Start(ref.ID, "image", []string{"s01"}, 0, false, false); err != nil {
		t.Fatal(err)
	}
	select {
	case <-called:
	case <-time.After(30 * time.Second):
		e.Pause()
		e.Wait()
		t.Fatal("no poll")
	}
	e.Pause()
	waitJob(t, e)
	s2, err := New(s.Dir, s.Vault)
	if err != nil {
		t.Fatal(err)
	}
	e2 := NewEngine(s2)
	e2.Factory = factory
	e2.Download = e.Download
	ready = true
	e2.Recover()
	if posts != 1 {
		t.Fatal("restart submitted again")
	}
	p, _ := s2.Load(ref.ID)
	if p.Record("s01", "image")["status"] != "ready" {
		t.Fatal(p.State)
	}
}
func TestVaultFailureAndSecretIsolation(t *testing.T) {
	v := &memoryVault{values: map[string]string{}, fail: true}
	s, err := New(t.TempDir(), v)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveKey("MINIMAX_API_KEY", "private"); err == nil {
		t.Fatal("expected vault failure")
	}
	if s.HasKey("MINIMAX_API_KEY") {
		t.Fatal("secret cached despite vault failure")
	}
	c := DefaultConfig()
	c["api_key"] = "do-not-save"
	if err = s.SaveModels(c); err == nil {
		t.Fatal("accepted plaintext secret")
	}
	if Exists(filepath.Join(s.Dir, "models.json")) {
		t.Fatal("secret was written")
	}
}
func TestDraftValidationDoesNotOverwriteScripts(t *testing.T) {
	s, _, ref := fixture(t)
	p, _ := s.Load(ref.ID)
	if err := p.SaveDraftCandidates(`[{"title":"test","spoken_text":""}]`, 1); err == nil {
		t.Fatal("accepted empty draft")
	}
	p, _ = s.Load(ref.ID)
	if len(p.Script) != 1 || Str(p.Script[0]["id"]) != "s01" {
		t.Fatal(p.Script)
	}
}

func TestMalformedManifestBlocksGeneration(t *testing.T) {
	s, e, ref := fixture(t)
	p, _ := s.Load(ref.ID)
	if err := Write(filepath.Join(p.Work, "manifest.json"), M{"shots": "broken"}); err != nil {
		t.Fatal(err)
	}
	if err := e.Start(ref.ID, "image", []string{"s01"}, 0, false, false); err == nil {
		t.Fatal("accepted corrupted manifest")
	}
	if s.Busy() {
		t.Fatal("store remained locked after validation failure")
	}
}
func TestRemainingWorkRequiresCloudResolution(t *testing.T) {
	s, _, ref := fixture(t)
	job := Job{Project: ref.ID, Stage: "image", IDs: []string{"s01"}}
	ids, err := s.Remaining(job)
	if err != nil || len(ids) != 1 {
		t.Fatal(ids, err)
	}
	p, _ := s.Load(ref.ID)
	p.Put("s01", "image", M{"status": "pending", "task_id": "original"})
	if err = p.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Remaining(job); err == nil {
		t.Fatal("remaining work would repeat unresolved task")
	}
}
func TestNoKeysInProjectOrSnapshots(t *testing.T) {
	s, _, ref := fixture(t)
	p, _ := s.Load(ref.ID)
	config := Clone(p.Config)
	Obj(Obj(config["texts"])["aliyun"])["apiKey"] = "embedded-key"
	if err := s.SaveConfig(ref.ID, config); err == nil {
		t.Fatal("nested key accepted")
	}
	if err := filepath.WalkDir(s.Dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(path)
		if strings.Contains(string(b), "secret-for-") || strings.Contains(string(b), "embedded-key") {
			t.Errorf("secret persisted in %s", path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRejectIncompleteProjectWithoutRewriting(t *testing.T) {
	s, _, ref := fixture(t)
	config := filepath.Join(ref.Root, "project.json")
	script := filepath.Join(ref.Root, "script.json")
	for _, field := range []string{"mode", "ratio", "resolution"} {
		cfg := projectFields(DefaultConfig())
		delete(cfg, field)
		if err := Write(config, cfg); err != nil {
			t.Fatal(err)
		}
		before := Hash(config)
		if _, err := s.Load(ref.ID); err == nil || Hash(config) != before {
			t.Fatalf("silently filled or rewrote %s", field)
		}
	}
	if err := Write(config, projectFields(DefaultConfig())); err != nil {
		t.Fatal(err)
	}
	if err := Write(script, []M{{"id": "s01", "spoken_text": "不应自动填入"}}); err != nil {
		t.Fatal(err)
	}
	before := Hash(script)
	if _, err := s.Import(ref.Root); err == nil || Hash(script) != before {
		t.Fatal("accepted or rewrote an invalid script on re-import")
	}
}

func TestRejectUnsupportedProviders(t *testing.T) {
	s, _, ref := fixture(t)
	if err := s.SaveKey("UNKNOWN_API_KEY", "x"); err == nil {
		t.Fatal("accepted unsupported API key")
	}
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"text_provider", "image_provider", "voice_provider", "video_provider"} {
		cfg := Clone(p.Config)
		cfg[field] = "unknown"
		if err := s.SaveModels(cfg); err == nil {
			t.Fatalf("SaveModels accepted unknown %s", field)
		}
	}
	cfg := Clone(p.Config)
	cfg["image_provider"] = "unknown"
	if err := Write(filepath.Join(s.Dir, "models.json"), ModelSettings(cfg)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Defaults(); err == nil {
		t.Fatal("accepted invalid defaults")
	}
	if _, err := s.Load(ref.ID); err == nil {
		t.Fatal("loaded project with an unsupported provider")
	}
}

func TestModelCacheAndOptions(t *testing.T) {
	s, err := New(t.TempDir(), &memoryVault{values: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveKey("DASHSCOPE_API_KEY", "secret-dash-token"); err != nil {
		t.Fatal(err)
	}

	cache := map[string]VendorModels{
		"aliyun": {
			Vendor:    "aliyun",
			FetchedAt: time.Now(),
			Models: []providers.ModelInfo{
				{ID: "qwen3-max-latest", Category: "text"},
				{ID: "qwen-image-3.0-pro", Category: "image"},
				{ID: "qwen3-tts-flash", Category: "voice"},
				{ID: "wan2.6-i2v", Category: "video"},
				{ID: "text-embedding-v3", Category: ""},
			},
		},
	}
	if err := s.SaveModelCache(cache); err != nil {
		t.Fatal(err)
	}
	loaded := s.LoadModelCache()
	if len(loaded["aliyun"].Models) != 5 {
		t.Fatalf("cache load mismatch: %+v", loaded)
	}

	if opts := s.ModelOptions(loaded, "aliyun", "text"); len(opts) != 1 || opts[0] != "qwen3-max-latest" {
		t.Fatalf("unexpected choices: %v", opts)
	}
	if opts := s.ModelOptions(nil, "aliyun", "text"); len(opts) != 0 {
		t.Fatalf("model prefill: %v", opts)
	}
	// Cache file never leaks API key
	b, err := os.ReadFile(filepath.Join(s.Dir, "models-cache.json"))
	if err != nil || strings.Contains(string(b), "secret-dash-token") {
		t.Fatalf("cache file missing or leaked key: %v", err)
	}
}

func TestDraftCandidatesCleanTTSArtifactsAndExtractArray(t *testing.T) {
	s, _, ref := fixture(t)
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Extracts JSON array wrapped in extra prose/fences, parses structured 3-beat contract, and syncs t/motion
	raw := "分析完毕[备注]，以下是口播脚本：\n```json\n[\n" +
		`  {"observed_facts":"四分之一树脂关节男娃","hook_type":"细节观察","title":"树脂手感","hook":"主播：你看这个关节【微笑】，","body":"转动很稳——表面哑光细腻，","cta":"放桌面耐看极了；要近看细节吗？","spoken_text":"主播：你看这个关节【微笑】，转动很稳——表面哑光细腻，放桌面耐看极了；要近看细节吗？","scene":"正面半身固定机位","visual_action":"主播面对镜头自然说话，轻微点头","estimated_seconds":12.6}` +
		"\n]\n```\n以上。"
	if err := p.SaveDraftCandidates(raw, 1); err != nil {
		t.Fatal(err)
	}
	reloaded, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot1 := reloaded.Candidates()[0]
	want := "你看这个关节，转动很稳，表面哑光细腻，放桌面耐看极了，要近看细节吗？"
	if Str(shot1["t"]) != want || shot1["spoken_text"] != nil {
		t.Fatalf("cleaned t=%q spoken_text=%q want %q", shot1["t"], shot1["spoken_text"], want)
	}
	if Str(shot1["motion"]) != "主播面对镜头自然说话，轻微点头" || shot1["visual_action"] != nil {
		t.Fatalf("unexpected project motion fields: %+v", shot1)
	}
	if Str(shot1["hook_type"]) != "细节观察" || Num(shot1["estimated_seconds"]) != 12.6 {
		t.Fatalf("structured fields mismatch: %+v", shot1)
	}
	if Str(shot1["observed_facts"]) != "四分之一树脂关节男娃" {
		t.Fatalf("observed_facts lost: %+v", shot1)
	}

	// Do not invent dialogue from partial responses.
	beatsRaw := `[{"hook_type":"痛点直击","title":"三拍拼接","hook":"出门带妆老担心眼唇卸不干净？","body":"这瓶水感洁颜油上脸一揉就乳化，冲完脸蛋水润润的。","cta":"习惯用卸妆油的姐妹可以试试看。","scene":"室内梳妆台前"}]`
	if err := reloaded.SaveDraftCandidates(beatsRaw, 1); err == nil || reloaded.Candidates()[0]["t"] != want {
		t.Fatal("missing spoken_text replaced valid candidate")
	}

	// 3. Recovers truncated JSON array missing trailing ']' (e.g. model stopped before closing bracket)
	missingBracketRaw := "```json\n[\n  {\"hook_type\":\"痛点直击\",\"title\":\"缺右括号\",\"spoken_text\":\"测试漏括号容错解析是否正常。\",\"scene\":\"室内梳妆台\"}\n\n```"
	if err := reloaded.SaveDraftCandidates(missingBracketRaw, 1); err != nil {
		t.Fatal(err)
	}
	reloaded, _ = s.Load(ref.ID)
	if got := Str(reloaded.Candidates()[0]["t"]); got != "测试漏括号容错解析是否正常。" {
		t.Fatalf("missing-bracket script=%q", got)
	}

	// 4. Wraps a lone JSON object into a 1-item array
	loneObjRaw := `{"title":"单对象","spoken_text":"单对象也能解析出来。","scene":"正面半身"}`
	if err := reloaded.SaveDraftCandidates(loneObjRaw, 1); err != nil {
		t.Fatal(err)
	}

	// 5. Rejects script that becomes empty after stripping narrator/stage cues
	if err := reloaded.SaveDraftCandidates(`[{"title":"empty","spoken_text":"主播：【微笑】"}]`, 1); err == nil {
		t.Fatal("expected empty cleaned script to be rejected")
	}
}

func TestReuseScene(t *testing.T) {
	s, _, ref := fixture(t)
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	sh := Clone(p.Script[0])
	sh["id"] = "s02"
	sh["t"] = "文案 s02"
	if err := s.SaveScene(ref.ID, sh); err != nil {
		t.Fatal(err)
	}

	img1 := filepath.Join(t.TempDir(), "scene1.png")
	_ = os.WriteFile(img1, []byte("scene-one-bytes"), 0600)

	if err := s.ImportSceneSlot(ref.ID, "s01", 0, img1); err != nil {
		t.Fatal(err)
	}
	if err := s.Review(ref.ID, "s01", "image", true); err != nil {
		t.Fatal(err)
	}

	// Single ReuseScene auto-approves target and marks source="reused"
	if err := s.ReuseScene(ref.ID, "s02", "s01"); err != nil {
		t.Fatalf("ReuseScene failed: %v", err)
	}
	p, _ = s.Load(ref.ID)
	s2Shot, _ := p.Find("s02")
	r2, err := p.Require(s2Shot, "image", true)
	if err != nil || Str(r2["source"]) != "reused" || Str(r2["reused_from"]) != "s01" {
		t.Fatalf("expected s02 auto-approved reused record: rec=%+v err=%v", r2, err)
	}
}

func TestImagePromptStripsCardAndClutter(t *testing.T) {
	s, _, ref := fixture(t)
	prod := filepath.Join(t.TempDir(), "card.png")
	_ = os.WriteFile(prod, []byte("png"), 0600)
	if err := s.ImportAsset(ref.ID, "product_image", prod); err != nil {
		t.Fatal(err)
	}
	p, _ := s.Load(ref.ID)
	prompt := p.ImagePrompt(M{"scene": "室内梳妆台前。"})
	for _, want := range []string{"去除图1原本手持物品", "彻底忽略图2中的电商白底卡片边框", "严禁编造乱码汉字", "室内梳妆台前。"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("ImagePrompt missing %q in %s", want, prompt)
		}
	}
}

func TestTextInputPassesExistingHistoryForRotation(t *testing.T) {
	s, _, ref := fixture(t)
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	sh := Clone(p.Script[0])
	sh["hook_type"] = "痛点直击"
	sh["hook"] = "每次卸完妆脸上都感觉油乎乎？"
	sh["t"] = "每次卸完妆脸上都感觉油乎乎？试试这款水感洁颜油。"
	if err := s.SaveScene(ref.ID, sh); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)
	in, err := p.Input("project", "text", 1)
	if err != nil {
		t.Fatal(err)
	}
	if Str(in.Shot["next_hook_type"]) != "人群点名" {
		t.Fatalf("next_hook_type=%v want 人群点名", in.Shot["next_hook_type"])
	}
	hooks, _ := in.Shot["existing_hooks"].([]string)
	openings, _ := in.Shot["existing_openings"].([]string)
	if len(hooks) != 1 || hooks[0] != "痛点直击" {
		t.Fatalf("existing_hooks=%v", in.Shot["existing_hooks"])
	}
	if len(openings) != 1 || openings[0] != "每次卸完妆脸上都感觉油乎乎？" {
		t.Fatalf("existing_openings=%v", in.Shot["existing_openings"])
	}
}

func TestPerformanceFingerprintTracksProductWithUploadedScene(t *testing.T) {
	dir := t.TempDir()
	product := filepath.Join(dir, "product.png")
	shot := DefaultTalkingHeadShot("s01", "商品演绎")
	shot["image_override"] = filepath.Join(dir, "portrait.png")
	if err := WriteFile(Str(shot["image_override"]), []byte("portrait")); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		vendor, model string
	}{
		{"aliyun", "happywan"},
		{"aliyun", "wan3.0-video"},
		{"minimax", "MiniMax-H3-Lite"},
	} {
		p := &Project{Config: DefaultConfig()}
		p.Config["video_provider"], p.Config["product_image"] = tc.vendor, product
		Obj(Obj(p.Config["videos"])[tc.vendor])["model"] = tc.model
		if err := WriteFile(product, []byte("one")); err != nil {
			t.Fatal(err)
		}
		fp := p.Fingerprint(shot, "video")
		if err := WriteFile(product, []byte("two")); err != nil {
			t.Fatal(err)
		}
		if fp == p.Fingerprint(shot, "video") {
			t.Errorf("%s: product change ignored", tc.model)
		}
	}
}

func TestImageFingerprintInvalidatesOnSceneEdit(t *testing.T) {
	s, _, ref := fixture(t)
	prod := filepath.Join(t.TempDir(), "prod.png")
	_ = os.WriteFile(prod, []byte("prod-bytes"), 0600)
	if err := s.ImportAsset(ref.ID, "product_image", prod); err != nil {
		t.Fatal(err)
	}
	p, _ := s.Load(ref.ID)
	shot := Clone(p.Script[0])
	shot["scene"] = "室内梳妆台前"
	shot["motion"] = "轻微点头"
	if err := s.SaveScene(ref.ID, shot); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)
	shot, _ = p.Find(Str(shot["id"]))

	imgFile := filepath.Join(p.Work, "assets", "scene.png")
	audFile := filepath.Join(p.Work, "assets", "voice.wav")
	vidFile := filepath.Join(p.Work, "assets", "video.mp4")
	for _, path := range []string{imgFile, audFile, vidFile} {
		if err := WriteFile(path, []byte(filepath.Base(path))); err != nil {
			t.Fatal(err)
		}
	}

	currentFP := p.Fingerprint(shot, "image")
	p.Put(Str(shot["id"]), "image", M{
		"status":      "ready",
		"path":        imgFile,
		"sha256":      Hash(imgFile),
		"fingerprint": currentFP,
		"review":      M{"accepted": true},
	})
	p.Put(Str(shot["id"]), "audio", M{
		"status":      "ready",
		"path":        audFile,
		"sha256":      Hash(audFile),
		"seconds":     12.0,
		"fingerprint": p.Fingerprint(shot, "audio"),
		"review":      M{"accepted": true},
	})
	p.Put(Str(shot["id"]), "video", M{
		"status":      "ready",
		"path":        vidFile,
		"sha256":      Hash(vidFile),
		"fingerprint": p.Fingerprint(shot, "video"),
		"review":      M{"accepted": false},
	})
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}

	reloaded, _ := s.Load(ref.ID)
	rShot, _ := reloaded.Find(Str(shot["id"]))
	if reloaded.DisplayStatus(rShot, "image") != "ready" || reloaded.DisplayStatus(rShot, "video") != "ready" {
		t.Fatalf("current fingerprints invalidated: image=%s video=%s", reloaded.DisplayStatus(rShot, "image"), reloaded.DisplayStatus(rShot, "video"))
	}

	// Global defaults govern new requests. A different model and its preferred
	// resolution must not revoke a previous review or force a paid rerun.
	if err := s.Review(ref.ID, Str(shot["id"]), "video", true); err != nil {
		t.Fatal(err)
	}
	cfg := reloaded.Config
	cfg["video_provider"] = "aliyun"
	Obj(Obj(cfg["videos"])["aliyun"])["model"] = "happywan-prime"
	Obj(Obj(cfg["images"])["aliyun"])["model"] = "qwen-image-3.0"
	Obj(Obj(cfg["voices"])["aliyun"])["model"] = "qwen-audio-3.0-tts-flash"
	if err := s.SaveModels(cfg); err != nil {
		t.Fatal(err)
	}
	reloaded = loadProject(t, s, ref.ID)
	if reloaded.DisplayStatus(rShot, "audio") != "ready" || reloaded.DisplayStatus(rShot, "image") != "ready" {
		t.Fatal("model switch discarded prepared media")
	}
	if err := s.ExportFile(context.Background(), ref.ID, Str(shot["id"]), filepath.Join(t.TempDir(), "已确认.mp4"), false, nil); err != nil {
		t.Fatalf("model switch blocked export: %v", err)
	}

	// Genuine scene edit must still invalidate downstream stages.
	rShot["scene"] = "换到户外阳台"
	if err := s.SaveScene(ref.ID, rShot); err != nil {
		t.Fatal(err)
	}
	reloaded, _ = s.Load(ref.ID)
	rShot, _ = reloaded.Find(Str(shot["id"]))
	if reloaded.DisplayStatus(rShot, "image") != "stale" || reloaded.DisplayStatus(rShot, "video") != "stale" {
		t.Fatalf("edited scene should invalidate image and video: image=%s video=%s", reloaded.DisplayStatus(rShot, "image"), reloaded.DisplayStatus(rShot, "video"))
	}
}

func TestDeleteSceneAndUnresolvedGuard(t *testing.T) {
	s, _, ref := fixture(t)
	p, _ := s.Load(ref.ID)
	s02 := Clone(p.Script[0])
	s02["id"] = "s02"
	s02["t"] = "待删除口播"
	if err := s.SaveScene(ref.ID, s02); err != nil {
		t.Fatal(err)
	}
	img := filepath.Join(t.TempDir(), "s02.png")
	_ = os.WriteFile(img, []byte("keep-file-on-disk"), 0600)
	if err := s.ImportSceneSlot(ref.ID, "s02", 0, img); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)
	localScene := Str(p.Record("s02", "image")["path"])

	if err := s.DeleteScene(ref.ID, "s02"); err != nil {
		t.Fatalf("DeleteScene failed: %v", err)
	}
	p, _ = s.Load(ref.ID)
	if _, err := p.Find("s02"); err == nil {
		t.Fatal("s02 still present in script after DeleteScene")
	}
	if _, ok := Obj(p.State["shots"])["s02"]; ok {
		t.Fatal("s02 manifest entry still present after DeleteScene")
	}
	if !Exists(localScene) {
		t.Fatal("DeleteScene removed local asset file on disk")
	}

	// Reject deleting a shot with unresolved pending cloud task
	p.Put("s01", "video", M{"status": "pending", "task_id": "t-1"})
	if err := p.Save(); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteScene(ref.ID, "s01"); err == nil {
		t.Fatal("expected DeleteScene to block unresolved pending task")
	}
}

func TestDeleteProjectManagedAndImportedSafety(t *testing.T) {
	storeDir := t.TempDir()
	s, err := New(storeDir, &memoryVault{values: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Managed project: DeleteProject(id, false) unregisters without deleting files
	m1, err := s.CreateProject("托管保留文件", providers.ModeTalkingHead)
	if err != nil {
		t.Fatal(err)
	}
	if !s.IsManagedProject(m1.ID) {
		t.Fatalf("expected created project to be managed: %+v", m1)
	}
	if err := s.DeleteProject(m1.ID, false); err != nil {
		t.Fatalf("DeleteProject(false) failed: %v", err)
	}
	for _, r := range s.References() {
		if r.ID == m1.ID {
			t.Fatal("m1 still in registry after DeleteProject")
		}
	}
	if !Exists(filepath.Join(m1.Root, "project.json")) {
		t.Fatal("DeleteProject(false) removed managed directory")
	}

	// 2. Managed project: DeleteProject(id, true) removes directory on disk
	m2, err := s.CreateProject("托管清理文件", providers.ModeTalkingHead)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProject(m2.ID, true); err != nil {
		t.Fatalf("DeleteProject(true) failed: %v", err)
	}
	if _, err := os.Stat(m2.Root); !os.IsNotExist(err) {
		t.Fatalf("expected managed directory removed, stat err=%v", err)
	}

	// 3. External imported project: NEVER deletes external files even when deleteFiles=true
	extDir := filepath.Join(t.TempDir(), "external-proj")
	if err := Write(filepath.Join(extDir, "project.json"), DefaultConfig()); err != nil {
		t.Fatal(err)
	}
	if err := Write(filepath.Join(extDir, "script.json"), []M{{"id": "s01", "t": "外部台词"}}); err != nil {
		t.Fatal(err)
	}
	extRef, err := s.Import(extDir)
	if err != nil || extRef.ID == "" {
		t.Fatalf("Import failed: %+v %v", extRef, err)
	}
	if s.IsManagedProject(extRef.ID) {
		t.Fatal("external imported project wrongly marked managed")
	}
	if err := s.DeleteProject(extRef.ID, true); err != nil {
		t.Fatalf("DeleteProject(external) failed: %v", err)
	}
	if !Exists(filepath.Join(extDir, "project.json")) {
		t.Fatal("DeleteProject deleted external imported files!")
	}

	reimported, err := s.Import(extDir)
	if err != nil || reimported.ID != extRef.ID {
		t.Fatalf("explicit re-Import failed: %+v %v", reimported, err)
	}

	// 5. Blocks deleting a project with unresolved cloud task
	m3, err := s.CreateProject("进行中项目", providers.ModeTalkingHead)
	if err != nil {
		t.Fatal(err)
	}
	p3, _ := s.Load(m3.ID)
	p3.Put("s01", "video", M{"status": "uncertain", "message": "提交待核实"})
	if err := p3.Save(); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProject(m3.ID, true); err == nil {
		t.Fatal("expected DeleteProject to reject unresolved cloud task")
	}
}

func TestDraftCandidatesWorkflow(t *testing.T) {
	s, _, ref := fixture(t)
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot := Clone(p.Script[0])
	shot["scene"] = "保留的已审核场景"
	if err := s.SaveScene(ref.ID, shot); err != nil {
		t.Fatal(err)
	}
	img := filepath.Join(t.TempDir(), "keep.png")
	_ = os.WriteFile(img, []byte("approved-scene"), 0600)
	if err := s.ImportSceneSlot(ref.ID, Str(shot["id"]), 0, img); err != nil {
		t.Fatal(err)
	}
	if err := s.Review(ref.ID, Str(shot["id"]), "image", true); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)

	raw2 := `[
		{"hook_type":"痛点直击","title":"候选一","hook":"总是卸不干净眼妆？","body":"试试这款水感洁颜油，一揉就乳化。","cta":"习惯温和卸妆的可以看看。","spoken_text":"总是卸不干净眼妆？试试这款水感洁颜油，一揉就乳化。习惯温和卸妆的可以看看。","scene":"候选新场景描述","visual_action":"自然说话轻微点头","estimated_seconds":12.5},
		{"hook_type":"人群点名","title":"候选二","hook":"爱化全妆的姐妹看过来。","body":"上脸不糊眼睛，冲完也很清爽。","cta":"你平时最怕油腻还是糊眼？","spoken_text":"爱化全妆的姐妹看过来。上脸不糊眼睛，冲完也很清爽。你平时最怕油腻还是糊眼？","scene":"候选新场景描述","visual_action":"眼神看向桌面商品","estimated_seconds":13.0}
	]`
	if err := p.SaveDraftCandidates(raw2, 2); err != nil {
		t.Fatalf("SaveDraftCandidates failed: %v", err)
	}
	p, _ = s.Load(ref.ID)
	cands := p.Candidates()
	if len(cands) != 2 || len(p.Script) != 1 {
		t.Fatalf("expected 2 candidates without altering script: cands=%d script=%d", len(cands), len(p.Script))
	}

	// Text Input includes candidates' hooks and openings in cross-run dedup
	in, err := p.Input("project", "text", 1)
	if err != nil {
		t.Fatal(err)
	}
	if Str(in.Shot["next_hook_type"]) != "日常场景" {
		t.Fatalf("next_hook_type=%v want 日常场景", in.Shot["next_hook_type"])
	}

	// Apply candidate 1 to s01: replaces script while preserving approved scene image & scene description
	c1ID, c2ID := Str(cands[0]["id"]), Str(cands[1]["id"])
	if err := s.ApplyCandidateToShot(ref.ID, Str(shot["id"]), c1ID); err != nil {
		t.Fatalf("ApplyCandidateToShot failed: %v", err)
	}
	p, _ = s.Load(ref.ID)
	s01, _ := p.Find(Str(shot["id"]))
	if Str(s01["title"]) != "候选一" || Str(s01["scene"]) != "保留的已审核场景" {
		t.Fatalf("ApplyCandidateToShot lost title or overwrote scene: %+v", s01)
	}
	if _, err := p.Require(s01, "image", true); err != nil {
		t.Fatalf("ApplyCandidateToShot invalidated approved scene image: %v", err)
	}
	if len(p.Candidates()) != 1 {
		t.Fatalf("expected 1 remaining candidate, got %d", len(p.Candidates()))
	}

	// Promote candidate 2 as new shot in video list
	newID, err := s.AddCandidateToScript(ref.ID, c2ID)
	if err != nil || newID == "" {
		t.Fatalf("AddCandidateToScript failed: id=%q err=%v", newID, err)
	}
	p, _ = s.Load(ref.ID)
	if len(p.Script) != 2 || len(p.Candidates()) != 0 {
		t.Fatalf("expected 2 shots and 0 candidates, got script=%d cands=%d", len(p.Script), len(p.Candidates()))
	}

	// Save again, then clear
	if err := p.SaveDraftCandidates(raw2, 2); err != nil {
		t.Fatal(err)
	}
	if err := s.ClearCandidates(ref.ID); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)
	if len(p.Candidates()) != 0 {
		t.Fatalf("ClearCandidates did not empty candidates: %+v", p.Candidates())
	}
}

func TestTextFailureNeverDeadlocksOrBlocksConfig(t *testing.T) {
	s, e, ref := fixture(t)
	failNext := true
	rawTwo := `[
		{"hook_type":"痛点直击","title":"候选一","hook":"总是卸不干净眼妆？","body":"试试这款水感洁颜油，一揉就乳化。","cta":"习惯温和卸妆的可以看看。","spoken_text":"总是卸不干净眼妆？试试这款水感洁颜油，一揉就乳化。习惯温和卸妆的可以看看。","scene":"固定机位","visual_action":"自然说话","estimated_seconds":12.5},
		{"hook_type":"人群点名","title":"候选二","hook":"爱化全妆的姐妹看过来。","body":"上脸不糊眼睛，冲完也很清爽。","cta":"你平时最怕油腻还是糊眼？","spoken_text":"爱化全妆的姐妹看过来。上脸不糊眼睛，冲完也很清爽。你平时最怕油腻还是糊眼？","scene":"固定机位","visual_action":"轻微点头","estimated_seconds":13.0}
	]`
	reply := rawTwo
	e.Factory = func(_ string, _ M, _ string) providers.Adapter {
		return fakeAdapter{submit: func(in providers.Input) (providers.Result, error) {
			if failNext {
				return providers.Result{}, &providers.Error{Message: "网络请求未完成（连接被拒绝）", Definitive: false}
			}
			return providers.Result{Status: "succeeded", Text: reply}, nil
		}}
	}

	// 1. Even a non-definitive error on text never puts p.State["text"] into "uncertain".
	if err := e.Start(ref.ID, "text", []string{"project"}, 3, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	lastStatus(t, s, "failed")
	p, _ := s.Load(ref.ID)
	if Str(p.StageRecord("project", "text")["status"]) != "failed" {
		t.Fatalf("text status=%v want failed", p.StageRecord("project", "text"))
	}
	if p.Unresolved() {
		t.Fatal("failed text stage should not mark project Unresolved")
	}
	p.Config["hook_type"] = "日常场景"
	if err := s.SaveConfig(ref.ID, p.Config); err != nil {
		t.Fatalf("SaveConfig blocked after text failure: %v", err)
	}

	// 2. Retrying text generation immediately works and tolerates returning 2 valid items when 3 requested.
	failNext = false
	if err := e.Start(ref.ID, "text", []string{"project"}, 3, false, false); err != nil {
		t.Fatalf("retry text Start failed: %v", err)
	}
	waitJob(t, e)
	lastStatus(t, s, "completed")
	p, _ = s.Load(ref.ID)
	if len(p.Candidates()) != 2 {
		t.Fatalf("expected 2 candidates even when count=3, got %d", len(p.Candidates()))
	}

	if Str(p.StageRecord("project", "text")["status"]) != "ready" {
		t.Fatalf("expected text status ready after retry, got %v", p.StageRecord("project", "text"))
	}

	// 3. Malformed JSON marks text failed with error message and keeps raw draft file.
	reply = "not valid json"
	if err := e.Start(ref.ID, "text", []string{"project"}, 1, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	lastStatus(t, s, "failed")
	p, _ = s.Load(ref.ID)
	rec := p.StageRecord("project", "text")
	if Str(rec["status"]) != "failed" || Str(rec["message"]) == "" || !Exists(Str(rec["path"])) {
		t.Fatalf("malformed text draft did not record failed status/message/path cleanly: %+v", rec)
	}

	// 4. SaveDraftCandidates trims 4 items to requested count=3.
	fourRaw := `[
		{"title":"1","spoken_text":"第一条候选口播文案。"},
		{"title":"2","spoken_text":"第二条候选口播文案。"},
		{"title":"3","spoken_text":"第三条候选口播文案。"},
		{"title":"4","spoken_text":"第四条候选口播文案。"}
	]`
	if err := p.SaveDraftCandidates(fourRaw, 3); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)
	if len(p.Candidates()) != 3 {
		t.Fatalf("expected 3 trimmed candidates, got %d", len(p.Candidates()))
	}
}

func TestStoryboardRemovalKeepsPicturesWithTheirShots(t *testing.T) {
	s, _, _ := fixture(t)
	ref, err := s.CreateProject("分镜位置", providers.ModeVoiceoverBroll)
	if err != nil {
		t.Fatal(err)
	}
	incomplete := DefaultBrollShot("s01", "未完成")
	delete(incomplete, "storyboard")
	if err := s.SaveScene(ref.ID, incomplete); !errors.Is(err, errInvalidStoryboard) {
		t.Fatalf("missing storyboard: %v", err)
	}
	picture := filepath.Join(t.TempDir(), "detail.jpg")
	if err = os.WriteFile(picture, []byte("detail"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.ImportSceneSlot(ref.ID, "s01", 1, picture); err != nil {
		t.Fatal(err)
	}
	if err = s.Review(ref.ID, "s01", "image_2", true); err != nil {
		t.Fatal(err)
	}
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.Put("s01", "image_4", M{"status": "pending", "task_id": "existing"})
	if err = p.Save(); err != nil {
		t.Fatal(err)
	}
	if err = s.RemoveStoryboardSlot(ref.ID, "s01", 0); err == nil {
		t.Fatal("removal would move a pending job")
	}
	p.Put("s01", "image_4", M{"status": "ready", "path": picture, "sha256": Hash(picture), "fingerprint": p.Fingerprint(p.Script[0], "image_4")})
	if err = p.Save(); err != nil {
		t.Fatal(err)
	}
	if err = s.RemoveStoryboardSlot(ref.ID, "s01", 0); err != nil {
		t.Fatal(err)
	}
	p, err = s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot := p.Script[0]
	slots := p.ShotStoryboard(shot)
	if len(slots) != 3 || Str(slots[0]["image_override"]) == "" || len(p.Record("s01", "image_4")) > 0 {
		t.Fatal("shifted storyboard has stale media references")
	}
	if _, err = p.Require(shot, "image", true); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Require(shot, "image_3", false); err != nil {
		t.Fatal(err)
	}
	if _, err = p.Require(shot, "image_3", true); err == nil {
		t.Fatal("moved generated picture was automatically approved")
	}
}

func TestShortReferenceFitsStoryboardWithoutChangingAudio(t *testing.T) {
	s, _, _ := fixture(t)
	ref, err := s.CreateProject("短参考音频", providers.ModeVoiceoverBroll)
	if err != nil {
		t.Fatal(err)
	}
	p := loadProject(t, s, ref.ID)
	shot := p.Script[0]
	shot["use_reference"] = true
	p.Put(Str(shot["id"]), "audio", M{"seconds": 5})
	for _, count := range []int{4, 3} {
		shot["storyboard"] = p.ShotStoryboard(shot)[:count]
		timing := p.VideoTiming(shot)
		cuts, err := providers.StoryboardTiming(timing, p.ShotStoryboard(shot))
		if err != nil || len(cuts) != count+1 || cuts[count] != 2*count || timing.Seconds != 5 || providers.VideoDuration(timing) != cuts[count] {
			t.Fatalf("invalid timing for %d shots: %v, %v", count, cuts, err)
		}
	}
	shot["target_seconds"] = 5
	if _, err := providers.StoryboardTiming(p.VideoTiming(shot), p.ShotStoryboard(shot)); err == nil {
		t.Fatal("explicit short duration silently changed")
	}
	delete(shot, "target_seconds")
	shot["single_product"] = true
	if got := providers.VideoDuration(p.VideoTiming(shot)); got != 5 {
		t.Fatalf("single image unexpectedly required %d seconds", got)
	}
}

func TestVoiceoverBrollEndToEndWorkflow(t *testing.T) {
	s, e := New(t.TempDir(), &memoryVault{values: map[string]string{}})
	if e != nil {
		t.Fatal(e)
	}
	for _, k := range KeyNames {
		if e = s.SaveKey(k, "secret-for-"+k); e != nil {
			t.Fatal(e)
		}
	}

	configureTestModels(t, s)
	ref, e := s.CreateProject("耳环旁白带货", providers.ModeVoiceoverBroll)
	if e != nil {
		t.Fatal(e)
	}
	p, _ := s.Load(ref.ID)
	if !p.IsVoiceoverBroll() || UsesReference(p.Script[0]) {
		t.Fatal("expected native narration")
	}
	if len(p.ShotStoryboard(p.Script[0])) != MaxStoryboardShots {
		t.Fatalf("expected default 4-slot storyboard, got %d", len(p.ShotStoryboard(p.Script[0])))
	}

	// Mode is locked after creation.
	lockedCfg := Clone(p.Config)
	lockedCfg["mode"] = providers.ModeTalkingHead
	if err := s.SaveConfig(ref.ID, lockedCfg); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)
	if !p.IsVoiceoverBroll() {
		t.Fatal("mode should stay locked to voiceover_broll after creation")
	}

	// Product image + voice config work without avatar.
	tmpProd := filepath.Join(t.TempDir(), "product.png")
	tmpWav := filepath.Join(t.TempDir(), "voice.wav")
	if err := os.WriteFile(tmpProd, []byte("fake-png-bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmpWav, []byte("RIFF0000WAVEfmt "), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportAsset(ref.ID, "product_image", tmpProd); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportAsset(ref.ID, "voice_reference", tmpWav); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)
	shot := p.Script[0]
	shot["t"], shot["use_reference"], shot["voice_id"], shot["voice_provider"] = "这款耳环是珍珠色。", true, "test-voice", "aliyun"
	shot["voice_model"] = p.VoiceConfig()["model"]
	if err := s.SaveScene(ref.ID, shot); err != nil {
		t.Fatal(err)
	}
	if err := s.UseProductAsScene(ref.ID, "s01", 0); err != nil {
		t.Fatal(err)
	}
	p, _ = s.Load(ref.ID)
	if Str(p.Record("s01", "image")["status"]) != "ready" || !Bool(Obj(p.Record("s01", "image")["review"])["accepted"]) {
		t.Fatalf("UseProductAsScene did not approve slot 0: %+v", p.Record("s01", "image"))
	}

	// ParseDraftsForMode rejects <3 shots and normalizes valid 3-4 shot drafts.
	if _, err := ParseDraftsForMode(`[{"title":"太少","spoken_text":"文案","storyboard":[{"time":"0-5s","scene":"s1"},{"time":"5-15s","scene":"s2"}]}]`, 1, providers.ModeVoiceoverBroll); err == nil {
		t.Fatal("expected <3 storyboard shots draft to be rejected")
	}
	validDraft, err := ParseDraftsForMode(`[{
		"title":"三镜精选",
		"spoken_text":"这款陶瓷摆件放桌上真的很耐看，线条细节都很干净细腻。",
		"sound_design":"轻柔木桌环境音配极轻弦乐",
		"storyboard":[
			{"time":"0-5s","shot_type":"特写","scene":"桌面特写","visual":"推近","sfx":"轻响"},
			{"time":"5-10s","shot_type":"中景","transition":"硬切转场","scene":"窗台自然光","visual":"环绕","sfx":"风声"},
			{"time":"10-15s","shot_type":"定格","transition":"移焦柔光过渡","scene":"书架氛围","visual":"拉远","sfx":"尾音"}
		]
	}]`, 1, providers.ModeVoiceoverBroll)
	if err != nil {
		t.Fatalf("valid 3-shot broll draft rejected: %v", err)
	}
	sbDraft := validDraft[0]["storyboard"].([]M)
	if Str(sbDraft[1]["transition"]) != providers.DefaultTransition {
		t.Fatalf("expected invalid transition normalized to default %q, got %q", providers.DefaultTransition, Str(sbDraft[1]["transition"]))
	}

	// End-to-end engine run: storyboard_images completes missing slots 2..4, audio, and video receives 4 images!
	eng := NewEngine(s)
	eng.PollInterval = time.Millisecond
	eng.Measure = func(string) (float64, error) { return 12, nil }
	eng.Download = func(ctx context.Context, remote, path string) error { return WriteFile(path, []byte(remote)) }

	var seenImagesSubmitted int
	var videos []providers.Input
	eng.Factory = func(_ string, _ M, _ string) providers.Adapter {
		return fakeAdapter{
			submit: func(in providers.Input) (providers.Result, error) {
				if in.Stage == "image" {
					seenImagesSubmitted++
					return providers.Result{Status: "succeeded", Data: []byte("img-" + in.Shot["scene"].(string)), Extension: ".png"}, nil
				}
				if in.Stage == "audio" {
					return providers.Result{Status: "succeeded", Data: []byte("wav"), Extension: ".wav"}, nil
				}
				if in.Stage == "video" {
					videos = append(videos, in)
					return providers.Result{Status: "succeeded", URL: "https://cdn.example/broll.mp4", Extension: ".mp4"}, nil
				}
				return providers.Result{}, errors.New("unexpected stage " + in.Stage)
			},
			poll: func(stage, id string) (providers.Result, error) {
				return providers.Result{Status: "succeeded"}, nil
			},
		}
	}

	// Slot 0 already approved by UseProductAsScene -> storyboard_images generates only remaining 3 slots!
	if err := eng.Start(ref.ID, "storyboard_images", []string{"s01"}, 0, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, eng)
	lastStatus(t, s, "completed")
	if seenImagesSubmitted != 3 {
		t.Fatalf("expected 3 missing slots generated (slot 0 already ready), got %d", seenImagesSubmitted)
	}

	// Trying video before approving slots 2..4 must fail!
	if err := eng.Start(ref.ID, "audio", []string{"s01"}, 0, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, eng)
	if err := s.Review(ref.ID, "s01", "audio", true); err != nil {
		t.Fatal(err)
	}
	if err := eng.Start(ref.ID, "video", []string{"s01"}, 0, false, false); err == nil {
		t.Fatal("expected video before approving image_2..image_4 to be rejected")
	}

	for _, key := range []string{"image_2", "image_3", "image_4"} {
		if err := s.Review(ref.ID, "s01", key, true); err != nil {
			t.Fatalf("review %s: %v", key, err)
		}
	}

	// Reuse full scene set to a second shot.
	p, _ = s.Load(ref.ID)
	s02 := DefaultBrollShot("s02", "第二条旁白")
	if err := s.SaveScene(ref.ID, s02); err != nil {
		t.Fatal(err)
	}
	if err := s.ReuseScene(ref.ID, "s02", "s01"); err != nil {
		t.Fatalf("ReuseScene full broll set failed: %v", err)
	}
	p, _ = s.Load(ref.ID)
	for _, key := range AllShotImageStages {
		if Str(p.Record("s02", key)["status"]) != "ready" || !Bool(Obj(p.Record("s02", key)["review"])["accepted"]) {
			t.Fatalf("ReuseScene did not propagate approved %s to s02: %+v", key, p.Record("s02", key))
		}
	}

	// Generate video for s01 -> Input receives all 4 storyboard images!
	if err := eng.Start(ref.ID, "video", []string{"s01"}, 0, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, eng)
	lastStatus(t, s, "completed")
	if len(videos) != 1 || len(videos[0].Images) != 4 || videos[0].Audio == "" || videos[0].NativeSpeech || videos[0].Seconds != 12 {
		t.Fatal("missing reference or storyboard")
	}
	shot = loadProject(t, s, ref.ID).Script[0]
	shot["use_reference"] = false
	if err := s.SaveScene(ref.ID, shot); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteKey("DASHSCOPE_API_KEY"); err != nil {
		t.Fatal(err)
	}
	if err := eng.Start(ref.ID, "video", []string{"s01"}, 0, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, eng)
	lastStatus(t, s, "completed")
	if len(videos) != 2 || !videos[1].NativeSpeech || videos[1].Audio != "" || videos[1].Seconds != 8 || videos[1].Shot["t"] != shot["t"] {
		t.Fatalf("native narration reused reference: %+v", videos)
	}
}

func TestRequireAndKeyTellTheUserWhatToDo(t *testing.T) {
	s, e := New(t.TempDir(), &memoryVault{values: map[string]string{}})
	if e != nil {
		t.Fatal(e)
	}
	_, err := s.Key("DASHSCOPE_API_KEY")
	if err == nil || !strings.Contains(err.Error(), "千问") || strings.Contains(err.Error(), "DASHSCOPE_API_KEY") {
		t.Fatalf("key error should name the vendor: %v", err)
	}
	ref, err := s.CreateProject("说明测试", providers.ModeTalkingHead)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Load(ref.ID)
	if err != nil {
		t.Fatal(err)
	}
	shot := p.Script[0]
	_, err = p.Require(shot, "audio", true)
	if err == nil || !strings.Contains(err.Error(), "参考音频还没准备好") || strings.Contains(err.Error(), "audio") {
		t.Fatalf("require error should explain the missing step: %v", err)
	}
	path := filepath.Join(t.TempDir(), "voice.wav")
	if err = os.WriteFile(path, []byte("wav"), 0600); err != nil {
		t.Fatal(err)
	}
	p.Put(Str(shot["id"]), "audio", M{
		"status": "ready", "path": path, "sha256": Hash(path), "fingerprint": p.Fingerprint(shot, "audio"),
	})
	_, err = p.Require(shot, "audio", true)
	if err == nil || !strings.Contains(err.Error(), "请先在右侧预览参考音频") {
		t.Fatalf("unreviewed audio should say to preview it: %v", err)
	}
	if _, err = p.Require(shot, "audio", false); err != nil {
		t.Fatal(err)
	}
}

func loadProject(t *testing.T, s *Store, id string) *Project {
	t.Helper()
	p, err := s.Load(id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRecoverEnrollmentUsesSubmittedVoiceModel(t *testing.T) {
	s, e, ref := fixture(t)
	path := filepath.Join(t.TempDir(), "voice.wav")
	if err := WriteFile(path, []byte("sample")); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportAsset(ref.ID, "voice_reference", path); err != nil {
		t.Fatal(err)
	}
	original := loadProject(t, s, ref.ID)
	polls := 0
	e.Factory = func(provider string, cfg M, key string) providers.Adapter {
		if provider != "aliyun" || cfg["model"] != original.VoiceConfig()["model"] {
			t.Error("used wrong account for clone")
		}
		return fakeAdapter{submit: func(in providers.Input) (providers.Result, error) {
			return providers.Result{Status: "pending", TaskID: "voice-task"}, nil
		}, poll: func(stage, task string) (providers.Result, error) {
			polls++
			if polls == 1 {
				return providers.Result{}, errors.New("connection lost")
			}
			return providers.Result{Status: "succeeded", VoiceID: "project-voice"}, nil
		}}
	}
	if err := e.Start(ref.ID, "enroll", nil, 0, false, false); err != nil {
		t.Fatal(err)
	}
	waitJob(t, e)
	lastStatus(t, s, "interrupted")
	switched := Clone(original.Config)
	switched["voice_provider"] = "minimax"
	Obj(Obj(switched["voices"])["minimax"])["model"] = "speech-2.8-hd"
	if err := s.SaveModels(switched); err != nil {
		t.Fatal(err)
	}
	e.Recover()
	waitJob(t, e)
	p := loadProject(t, s, ref.ID)
	if polls != 2 || p.Unresolved() || p.VoiceID(p.Script[0]) != "" {
		t.Fatal("recovered voice leaked to another provider")
	}
	if err := s.SaveModels(original.Config); err != nil {
		t.Fatal(err)
	}
	p = loadProject(t, s, ref.ID)
	if p.VoiceID(p.Script[0]) != "project-voice" {
		t.Fatal("original provider lost the recovered clone")
	}
}

func TestPortraitAndBuiltInEndpointsForExistingProject(t *testing.T) {
	s, _, ref := fixture(t)
	file := filepath.Join(ref.Root, "project.json")
	var saved M
	if err := Read(file, &saved); err != nil {
		t.Fatal(err)
	}
	saved["ratio"] = "16:9"
	if err := Write(file, saved); err != nil {
		t.Fatal(err)
	}
	p := loadProject(t, s, ref.ID)
	if p.TextConfig()["base_url"] != providers.QwenChatAPI || p.ImageConfig()["base_url"] != providers.QwenAPI || p.VoiceConfig()["base_url"] != providers.QwenAPI || p.VideoConfig()["base_url"] != providers.MiniMaxAPI {
		t.Fatal("wrong service endpoints")
	}
	for _, stage := range []string{"text", "image"} {
		in, err := p.Input("s01", stage, 1)
		if err != nil || in.Config["ratio"] != "9:16" {
			t.Fatalf("%s: %v %v", stage, in.Config, err)
		}
	}
	if p.VideoConfig()["ratio"] != "9:16" {
		t.Fatal("landscape video config")
	}
	p.Config["ratio"] = "16:9"
	if err := s.SaveConfig(ref.ID, p.Config); err != nil {
		t.Fatal(err)
	}
	if err := Read(file, &saved); err != nil || saved["ratio"] != "9:16" {
		t.Fatalf("persisted ratio %v %v", saved["ratio"], err)
	}
}
