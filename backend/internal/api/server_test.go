package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/api"
	"github.com/LosLiSang/fuck-adhd/backend/internal/config"
	"github.com/LosLiSang/fuck-adhd/backend/internal/scheduler"
	"github.com/LosLiSang/fuck-adhd/backend/internal/sse"
	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
)

func setupTestServer(t *testing.T, authToken string) (*api.Server, *httptest.Server) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	hub := sse.NewHub()
	sched := scheduler.Start(st, hub, 10000, "", false)
	fakeDist := fstest.MapFS{
		"dist/index.html":    {Data: []byte("<html><body>ok</body></html>")},
		"dist/sw.js":         {Data: []byte("// sw")},
		"dist/manifest.json": {Data: []byte(`{"short_name":"fuck-adhd"}`)},
	}
	cfg := config.Config{
		Port:            "0",
		Host:            "127.0.0.1",
		DBPath:          dbPath,
		AuthToken:       authToken,
		EnableScheduler: false,
	}
	srv := api.NewServer(cfg, st, hub, sched, fakeDist)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		sched.Stop()
		_ = st.Close()
	})
	return srv, ts
}

func doJSON(t *testing.T, method, url string, body any) *http.Response {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestCoreWorkflowsAndPOSSE(t *testing.T) {
	srv, ts := setupTestServer(t, "")

	// Mock external webhook & POSSE bridge server
	var mu sync.Mutex
	hooks := make(map[string]string)
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		hooks[r.URL.Path] = string(raw)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/bridge") {
			_, _ = w.Write([]byte(`{"ok":true,"url":"https://x.com/user/status/12345"}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer mockServer.Close()

	// 1. Health & static assets
	resp, err := http.Get(ts.URL + "/api/health")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("health check failed: %v status=%v", err, resp)
	}
	resp.Body.Close()

	swResp, err := http.Get(ts.URL + "/sw.js")
	if err != nil || swResp.StatusCode != 200 || swResp.Header.Get("Service-Worker-Allowed") != "/" {
		t.Fatalf("sw.js check failed: %v", err)
	}
	swResp.Body.Close()

	// 2. Memo CRUD + Search + Markdown export
	mRes := doJSON(t, http.MethodPost, ts.URL+"/api/memos", map[string]string{
		"content": "灵感记录 #adhd Go重构",
	})
	if mRes.StatusCode != 201 {
		t.Fatalf("expected 201, got %d", mRes.StatusCode)
	}
	var mWrap struct {
		Memo store.Memo `json:"memo"`
	}
	_ = json.NewDecoder(mRes.Body).Decode(&mWrap)
	mRes.Body.Close()

	// Configure POSSE: x uses real mock bridge, bilibili uses dry-run
	synCfgRes := doJSON(t, http.MethodPut, ts.URL+"/api/settings/syndication", map[string]any{
		"syndication": map[string]any{
			"x":        map[string]any{"enabled": true, "bridgeUrl": mockServer.URL + "/bridge", "token": "tok_x", "dryRun": false},
			"bilibili": map[string]any{"enabled": false, "bridgeUrl": "", "dryRun": true},
			"netease":  map[string]any{"enabled": false, "bridgeUrl": "", "dryRun": true},
		},
	})
	if synCfgRes.StatusCode != 200 {
		t.Fatalf("save syndication config failed: %d", synCfgRes.StatusCode)
	}
	synCfgRes.Body.Close()

	synRes := doJSON(t, http.MethodPost, ts.URL+"/api/memos/"+strconvInt(mWrap.Memo.ID)+"/syndicate", map[string]any{
		"platforms": []string{"x", "bilibili"},
	})
	if synRes.StatusCode != 200 {
		t.Fatalf("syndicate failed: %d", synRes.StatusCode)
	}
	var synOut struct {
		Ok           bool                `json:"ok"`
		Syndications []store.Syndication `json:"syndications"`
		Memo         store.Memo          `json:"memo"`
	}
	_ = json.NewDecoder(synRes.Body).Decode(&synOut)
	synRes.Body.Close()
	if len(synOut.Syndications) != 2 || len(synOut.Memo.Syndications) != 2 {
		t.Fatalf("expected 2 syndications, got %+v", synOut)
	}
	if synOut.Syndications[0].Status != "published" || synOut.Syndications[0].RemoteURL != "https://x.com/user/status/12345" {
		t.Fatalf("unexpected x syndication: %+v", synOut.Syndications[0])
	}
	if synOut.Syndications[1].Status != "mock_published" {
		t.Fatalf("unexpected bilibili dry-run syndication: %+v", synOut.Syndications[1])
	}

	// Export Markdown
	mdResp, err := http.Get(ts.URL + "/api/memos/export.md")
	if err != nil || mdResp.StatusCode != 200 {
		t.Fatalf("export.md failed: %v", err)
	}
	mdBytes, _ := io.ReadAll(mdResp.Body)
	mdResp.Body.Close()
	if !strings.Contains(string(mdBytes), "灵感记录 #adhd Go重构") {
		t.Fatalf("markdown export missing memo: %s", string(mdBytes))
	}

	// 3. Configure external channels (ntfy, feishu, wecom)
	chRes := doJSON(t, http.MethodPut, ts.URL+"/api/settings/channels", map[string]any{
		"channels": map[string]any{
			"ntfy":   map[string]any{"enabled": true, "url": mockServer.URL + "/ntfy", "token": "tk"},
			"feishu": map[string]any{"enabled": true, "webhookUrl": mockServer.URL + "/feishu"},
			"wecom":  map[string]any{"enabled": true, "webhookUrl": mockServer.URL + "/wecom"},
		},
	})
	if chRes.StatusCode != 200 {
		t.Fatalf("save channels failed: %d", chRes.StatusCode)
	}
	chRes.Body.Close()

	// 4. Open SSE stream and verify live reminder + no double-fire
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sseReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil || sseResp.StatusCode != 200 {
		t.Fatalf("SSE connect failed: %v", err)
	}
	defer sseResp.Body.Close()

	eventsCh := make(chan string, 10)
	go func() {
		scanner := bufio.NewScanner(sseResp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				eventsCh <- strings.TrimPrefix(line, "data: ")
			}
		}
	}()

	select {
	case first := <-eventsCh:
		if !strings.Contains(first, `"type":"connected"`) {
			t.Fatalf("expected connected event, got %s", first)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SSE connected event")
	}

	past := time.Now().UnixMilli() - 1000
	tRes := doJSON(t, http.MethodPost, ts.URL+"/api/todos", map[string]any{
		"title":             "喝水吃药",
		"remindIntervalMin": 15,
		"nextRemindAt":      past,
	})
	if tRes.StatusCode != 201 {
		t.Fatalf("create todo failed: %d", tRes.StatusCode)
	}
	var tWrap struct {
		Todo store.Todo `json:"todo"`
	}
	_ = json.NewDecoder(tRes.Body).Decode(&tWrap)
	tRes.Body.Close()

	dispatched, err := srv.Scheduler().Tick(context.Background(), time.Now().UnixMilli())
	if err != nil || len(dispatched) != 1 {
		t.Fatalf("expected 1 dispatched todo, got %d err=%v", len(dispatched), err)
	}
	// Second immediate tick must not double-fire
	dispatched2, err := srv.Scheduler().Tick(context.Background(), time.Now().UnixMilli())
	if err != nil || len(dispatched2) != 0 {
		t.Fatalf("expected 0 dispatched on second tick, got %d err=%v", len(dispatched2), err)
	}

	select {
	case evt := <-eventsCh:
		if !strings.Contains(evt, `"type":"reminder"`) || !strings.Contains(evt, "喝水吃药") {
			t.Fatalf("unexpected reminder SSE event: %s", evt)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for SSE reminder event")
	}

	mu.Lock()
	wecomBody := hooks["/wecom"]
	feishuBody := hooks["/feishu"]
	mu.Unlock()
	if !strings.Contains(wecomBody, `"msgtype":"text"`) {
		t.Fatalf("wecom payload invalid: %s", wecomBody)
	}
	if !strings.Contains(feishuBody, `"msg_type":"text"`) {
		t.Fatalf("feishu payload invalid: %s", feishuBody)
	}

	// Done -> Reopen -> Snooze -> Delete
	dRes := doJSON(t, http.MethodPost, ts.URL+"/api/todos/"+strconvInt(tWrap.Todo.ID)+"/done", nil)
	if dRes.StatusCode != 200 {
		t.Fatalf("done failed: %d", dRes.StatusCode)
	}
	dRes.Body.Close()
}

func TestAuthTokenProtection(t *testing.T) {
	_, ts := setupTestServer(t, "my-secret-pass")

	unauthResp, err := http.Get(ts.URL + "/api/memos")
	if err != nil || unauthResp.StatusCode != 401 {
		t.Fatalf("expected 401 unauthenticated, got %v %v", err, unauthResp.StatusCode)
	}
	unauthResp.Body.Close()

	loginResp := doJSON(t, http.MethodPost, ts.URL+"/api/auth/login", map[string]string{
		"token": "my-secret-pass",
	})
	if loginResp.StatusCode != 200 {
		t.Fatalf("login failed: %d", loginResp.StatusCode)
	}
	cookies := loginResp.Cookies()
	loginResp.Body.Close()

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/memos", nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	authedResp, err := http.DefaultClient.Do(req)
	if err != nil || authedResp.StatusCode != 200 {
		t.Fatalf("expected 200 with cookie, got %v %v", err, authedResp.StatusCode)
	}
	authedResp.Body.Close()
}

func TestAdminEndpoints(t *testing.T) {
	_, ts := setupTestServer(t, "")

	// 1. /admin HTML page
	adminResp, err := http.Get(ts.URL + "/admin")
	if err != nil || adminResp.StatusCode != 200 {
		t.Fatalf("GET /admin failed: %v %v", err, adminResp)
	}
	adminBytes, _ := io.ReadAll(adminResp.Body)
	adminResp.Body.Close()
	if !strings.Contains(string(adminBytes), "FUCK-ADHD // GO 后端管理台") {
		t.Fatalf("unexpected /admin body")
	}

	// 2. Create a memo & syndicate dryRun to populate history
	mResp := doJSON(t, http.MethodPost, ts.URL+"/api/memos", map[string]string{"content": "Admin test memo"})
	var mWrap struct {
		Memo store.Memo `json:"memo"`
	}
	_ = json.NewDecoder(mResp.Body).Decode(&mWrap)
	mResp.Body.Close()

	sResp := doJSON(t, http.MethodPost, ts.URL+"/api/memos/"+strconvInt(mWrap.Memo.ID)+"/syndicate", map[string]any{
		"platforms": []string{"bilibili", "netease"},
	})
	if sResp.StatusCode != 200 {
		t.Fatalf("syndicate failed: %d", sResp.StatusCode)
	}
	sResp.Body.Close()

	// 3. Overview
	ovResp, err := http.Get(ts.URL + "/api/admin/overview")
	if err != nil || ovResp.StatusCode != 200 {
		t.Fatalf("overview failed: %v", err)
	}
	var ov struct {
		Ok    bool             `json:"ok"`
		Stats store.AdminStats `json:"stats"`
	}
	_ = json.NewDecoder(ovResp.Body).Decode(&ov)
	ovResp.Body.Close()
	if !ov.Ok || ov.Stats.MemosCount != 1 || ov.Stats.SyndicationsCount != 2 {
		t.Fatalf("unexpected overview stats: %+v", ov)
	}

	// 4. Syndication list & retry
	listResp, err := http.Get(ts.URL + "/api/admin/syndications")
	if err != nil || listResp.StatusCode != 200 {
		t.Fatalf("list syndications failed: %v", err)
	}
	var list []store.SyndicationWithMemo
	_ = json.NewDecoder(listResp.Body).Decode(&list)
	listResp.Body.Close()
	if len(list) != 2 {
		t.Fatalf("expected 2 syndications, got %d", len(list))
	}

	retryResp := doJSON(t, http.MethodPost, ts.URL+"/api/admin/syndications/"+strconvInt(list[0].ID)+"/retry", map[string]any{})
	if retryResp.StatusCode != 200 {
		t.Fatalf("retry failed: %d", retryResp.StatusCode)
	}
	retryResp.Body.Close()

	// 5. Verify without creds -> 400; test publish in dryRun -> 200 mock_published
	verResp := doJSON(t, http.MethodPost, ts.URL+"/api/admin/syndication/x/verify", map[string]any{})
	if verResp.StatusCode != 400 {
		t.Fatalf("expected 400 for missing x credentials, got %d", verResp.StatusCode)
	}
	verResp.Body.Close()

	testResp := doJSON(t, http.MethodPost, ts.URL+"/api/admin/syndication/bilibili/test", map[string]string{
		"text": "Admin dry run test",
	})
	if testResp.StatusCode != 200 {
		t.Fatalf("test publish failed: %d", testResp.StatusCode)
	}
	var testOut struct {
		Ok     bool   `json:"ok"`
		Status string `json:"status"`
	}
	_ = json.NewDecoder(testResp.Body).Decode(&testOut)
	testResp.Body.Close()
	if !testOut.Ok || testOut.Status != "mock_published" {
		t.Fatalf("unexpected test publish output: %+v", testOut)
	}

	// 6. SQLite backup download (SQLite magic header)
	bakResp, err := http.Get(ts.URL + "/api/admin/backup.db")
	if err != nil || bakResp.StatusCode != 200 {
		t.Fatalf("backup.db failed: %v", err)
	}
	bakBytes, _ := io.ReadAll(bakResp.Body)
	bakResp.Body.Close()
	if !strings.HasPrefix(string(bakBytes), "SQLite format 3") {
		t.Fatalf("backup.db missing SQLite header")
	}
}

func TestTodoNextRoundFlow(t *testing.T) {
	_, ts := setupTestServer(t, "")

	cResp := doJSON(t, http.MethodPost, ts.URL+"/api/todos", map[string]any{
		"title":             "找同事对接报销流程",
		"remindIntervalMin": 60,
	})
	if cResp.StatusCode != 201 {
		t.Fatalf("create todo failed: %d", cResp.StatusCode)
	}
	var cWrap struct {
		Todo store.Todo `json:"todo"`
	}
	_ = json.NewDecoder(cResp.Body).Decode(&cWrap)
	cResp.Body.Close()
	if cWrap.Todo.Round != 1 {
		t.Fatalf("expected initial round=1, got %d", cWrap.Todo.Round)
	}

	nrResp := doJSON(t, http.MethodPost, ts.URL+"/api/todos/"+strconvInt(cWrap.Todo.ID)+"/next-round", map[string]any{
		"note":       "已发消息给同事，等回复",
		"afterHours": 6,
	})
	if nrResp.StatusCode != 200 {
		t.Fatalf("next-round failed: %d", nrResp.StatusCode)
	}
	var nrWrap struct {
		Todo store.Todo `json:"todo"`
	}
	_ = json.NewDecoder(nrResp.Body).Decode(&nrWrap)
	nrResp.Body.Close()

	got := nrWrap.Todo
	if got.Round != 2 || got.StageNote != "已发消息给同事，等回复" || got.Status != "open" || got.RemindCount != 0 {
		t.Fatalf("unexpected next-round todo: %+v", got)
	}
	if got.NextRemindAt == nil {
		t.Fatal("expected next_remind_at to be scheduled")
	}
	diffMs := *got.NextRemindAt - time.Now().UnixMilli()
	if diffMs < 5*3600*1000 || diffMs > 7*3600*1000 {
		t.Fatalf("expected ~6h next_remind_at, got diffMs=%d", diffMs)
	}
}

func TestTodoBackoffAndPerTaskIntervalFlow(t *testing.T) {
	srv, ts := setupTestServer(t, "")

	cfgRes := doJSON(t, http.MethodPut, ts.URL+"/api/settings/channels", map[string]any{
		"channels": map[string]any{
			"escalation": map[string]any{
				"enabled":            true,
				"accelerateOnIgnore": true,
			},
		},
	})
	if cfgRes.StatusCode != 200 {
		t.Fatalf("save escalation failed: %d", cfgRes.StatusCode)
	}
	cfgRes.Body.Close()

	cResp := doJSON(t, http.MethodPost, ts.URL+"/api/todos", map[string]any{
		"title":             "有空再整理桌面文件",
		"remindIntervalMin": 15,
		"backoffEnabled":    true,
	})
	if cResp.StatusCode != 201 {
		t.Fatalf("create todo failed: %d", cResp.StatusCode)
	}
	var cWrap struct {
		Todo store.Todo `json:"todo"`
	}
	_ = json.NewDecoder(cResp.Body).Decode(&cWrap)
	cResp.Body.Close()

	if !cWrap.Todo.BackoffEnabled || cWrap.Todo.RemindIntervalMin != 15 || cWrap.Todo.NextRemindAt == nil {
		t.Fatalf("unexpected initial backoff todo: %+v", cWrap.Todo)
	}

	expectedMins := []int64{30, 60, 120}
	now := *cWrap.Todo.NextRemindAt
	for i, wantMin := range expectedMins {
		due, err := srv.Scheduler().Tick(context.Background(), now)
		if err != nil {
			t.Fatalf("scheduler tick %d failed: %v", i+1, err)
		}
		if len(due) != 1 || due[0].Todo.ID != cWrap.Todo.ID {
			t.Fatalf("expected todo dispatched on tick %d, got %+v", i+1, due)
		}
		if due[0].Todo.NextRemindAt == nil {
			t.Fatalf("expected next_remind_at on tick %d", i+1)
		}
		gotDiffMin := (*due[0].Todo.NextRemindAt - now) / 60000
		if gotDiffMin != wantMin {
			t.Fatalf("tick %d: expected backoff %dm, got %dm", i+1, wantMin, gotDiffMin)
		}
		now = *due[0].Todo.NextRemindAt
	}

	pResp := doJSON(t, http.MethodPatch, ts.URL+"/api/todos/"+strconvInt(cWrap.Todo.ID), map[string]any{
		"remindIntervalMin": 60,
		"backoffEnabled":    false,
	})
	if pResp.StatusCode != 200 {
		t.Fatalf("patch todo failed: %d", pResp.StatusCode)
	}
	var pWrap struct {
		Todo store.Todo `json:"todo"`
	}
	_ = json.NewDecoder(pResp.Body).Decode(&pWrap)
	pResp.Body.Close()

	if pWrap.Todo.RemindIntervalMin != 60 || pWrap.Todo.BackoffEnabled || pWrap.Todo.RemindCount != 0 {
		t.Fatalf("unexpected patched todo: %+v", pWrap.Todo)
	}
}

func TestImageUploadAndMemoPOSSEMedia(t *testing.T) {
	_, ts := setupTestServer(t, "")

	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
	}

	var bodyBuf bytes.Buffer
	mw := multipart.NewWriter(&bodyBuf)
	fw, err := mw.CreateFormFile("file", "clip.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = fw.Write(pngBytes)
	_ = mw.Close()

	upReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/uploads", &bodyBuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upRes, err := http.DefaultClient.Do(upReq)
	if err != nil {
		t.Fatalf("upload request failed: %v", err)
	}
	defer upRes.Body.Close()
	if upRes.StatusCode != 201 {
		raw, _ := io.ReadAll(upRes.Body)
		t.Fatalf("expected 201 upload, got %d: %s", upRes.StatusCode, string(raw))
	}
	var upOut struct {
		URL         string `json:"url"`
		Filename    string `json:"filename"`
		ContentType string `json:"contentType"`
		Size        int    `json:"size"`
	}
	_ = json.NewDecoder(upRes.Body).Decode(&upOut)
	if !strings.HasPrefix(upOut.URL, "/api/uploads/") || upOut.ContentType != "image/png" || upOut.Size != len(pngBytes) {
		t.Fatalf("unexpected upload response: %+v", upOut)
	}

	getRes, err := http.Get(ts.URL + upOut.URL)
	if err != nil {
		t.Fatalf("fetch upload failed: %v", err)
	}
	fetched, _ := io.ReadAll(getRes.Body)
	getRes.Body.Close()
	if getRes.StatusCode != 200 || !bytes.Equal(fetched, pngBytes) {
		t.Fatalf("unexpected fetched upload status=%d len=%d", getRes.StatusCode, len(fetched))
	}

	badRes, err := http.Get(ts.URL + "/api/uploads/bad..name.png")
	if err != nil {
		t.Fatalf("bad upload request failed: %v", err)
	}
	badRes.Body.Close()
	if badRes.StatusCode != 400 {
		t.Fatalf("expected 400 for invalid filename, got %d", badRes.StatusCode)
	}

	var bridgePayload string
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bridgePayload = string(raw)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":  true,
			"url": "https://x.com/user/status/9001",
		})
	}))
	defer bridge.Close()

	cfgRes := doJSON(t, http.MethodPut, ts.URL+"/api/settings/syndication", map[string]any{
		"syndication": map[string]any{
			"x": map[string]any{"enabled": true, "bridgeUrl": bridge.URL, "dryRun": false},
		},
	})
	cfgRes.Body.Close()

	memoRes := doJSON(t, http.MethodPost, ts.URL+"/api/memos", map[string]string{
		"content": "随手贴一张图\n\n![图片](" + upOut.URL + ")\n\n#测试",
	})
	if memoRes.StatusCode != 201 {
		t.Fatalf("create memo failed: %d", memoRes.StatusCode)
	}
	var mWrap struct {
		Memo store.Memo `json:"memo"`
	}
	_ = json.NewDecoder(memoRes.Body).Decode(&mWrap)
	memoRes.Body.Close()

	synRes := doJSON(t, http.MethodPost, ts.URL+"/api/memos/"+strconvInt(mWrap.Memo.ID)+"/syndicate", map[string]any{
		"platforms": []string{"x"},
	})
	synRes.Body.Close()
	if synRes.StatusCode != 200 {
		t.Fatalf("syndicate memo failed: %d", synRes.StatusCode)
	}
	if !strings.Contains(bridgePayload, `"images"`) ||
		strings.Contains(bridgePayload, upOut.URL) ||
		!strings.Contains(bridgePayload, "随手贴一张图") {
		t.Fatalf("unexpected bridge media payload: %s", bridgePayload)
	}
}

func strconvInt(v int64) string {
	return json.Number(strings.TrimSpace(
		func() string {
			b, _ := json.Marshal(v)
			return string(b)
		}(),
	)).String()
}
