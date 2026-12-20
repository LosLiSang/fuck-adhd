package notify

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
)

func TestDingTalkSignAndAtMobiles(t *testing.T) {
	origDelay := dingtalkBurstDelay
	dingtalkBurstDelay = 0
	defer func() { dingtalkBurstDelay = origDelay }()

	var mu sync.Mutex
	var seenURLs []string
	var seenBodies []string
	errcode := 0
	errmsg := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		seenURLs = append(seenURLs, r.URL.String())
		seenBodies = append(seenBodies, string(raw))
		ec, em := errcode, errmsg
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"errcode": ec, "errmsg": em})
	}))
	defer srv.Close()

	cfg := store.DefaultChannelsConfig()
	cfg.Dingtalk = store.DingtalkConfig{
		Enabled:         true,
		WebhookURL:      srv.URL + "/robot/send?access_token=abc",
		Secret:          "SEC_test_secret",
		AtMobiles:       "13800138000, 13900139000",
		AtAll:           false,
		BombBurst:       3,
		BombIntervalSec: 1,
	}

	results := Dispatch(context.Background(), Params{
		Title:          "催办任务",
		Body:           "快去做",
		RemindCount:    2,
		ChannelsConfig: cfg,
	})

	var dtRes *ChannelResult
	for i := range results {
		if results[i].Channel == "dingtalk" {
			dtRes = &results[i]
		}
	}
	if dtRes == nil || !dtRes.Ok {
		t.Fatalf("dingtalk dispatch failed: %+v", results)
	}
	if len(seenBodies) != 3 {
		t.Fatalf("expected 3 dingtalk burst messages at Lv.2, got %d", len(seenBodies))
	}
	for i := range seenURLs {
		if !strings.Contains(seenURLs[i], "timestamp=") || !strings.Contains(seenURLs[i], "sign=") {
			t.Fatalf("missing dingtalk signature query params on burst %d: %s", i, seenURLs[i])
		}
	}
	var payload struct {
		MsgType string `json:"msgtype"`
		Text    struct {
			Content string `json:"content"`
		} `json:"text"`
		At struct {
			AtMobiles []string `json:"atMobiles"`
			IsAtAll   bool     `json:"isAtAll"`
		} `json:"at"`
	}
	if err := json.Unmarshal([]byte(seenBodies[0]), &payload); err != nil {
		t.Fatalf("unmarshal dingtalk body: %v", err)
	}
	if payload.MsgType != "text" || len(payload.At.AtMobiles) != 2 || !payload.At.IsAtAll {
		t.Fatalf("unexpected dingtalk payload: %+v", payload)
	}
	if !strings.Contains(seenBodies[0], "1/3") || !strings.Contains(seenBodies[2], "3/3") {
		t.Fatalf("expected burst numbering 1/3 and 3/3, got %v", seenBodies)
	}

	// Verify DingTalk non-zero errcode on HTTP 200 fails explicitly
	mu.Lock()
	errcode = 310000
	errmsg = "sign not match"
	mu.Unlock()
	failRes := TestSingleChannel(context.Background(), nil, cfg, "dingtalk", "")
	if failRes.Ok || !strings.Contains(failRes.Detail, "310000") {
		t.Fatalf("expected dingtalk errcode 310000 failure, got %+v", failRes)
	}
}

func TestPersonalWechatProviders(t *testing.T) {
	var mu sync.Mutex
	seen := make(map[string]string)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen[r.URL.Path] = string(raw)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"code":0}`))
	}))
	defer srv.Close()

	for _, tc := range []struct {
		provider string
		uid      string
		wantPath string
		wantKey  string
	}{
		{"serverchan", "", "/sct_tok.send", `"desp"`},
		{"pushplus", "topic1", "/send", `"topic":"topic1"`},
		{"wxpusher", "UID_123", "/api/send/message", `"appToken":"sct_tok"`},
	} {
		cfg := store.DefaultChannelsConfig()
		cfg.Wechat = store.WechatConfig{
			Enabled:  true,
			Provider: tc.provider,
			Token:    "sct_tok",
			UID:      tc.uid,
			APIBase:  srv.URL,
		}
		res := Dispatch(context.Background(), Params{
			Title:          "微信测试",
			Body:           "别刷手机了",
			RemindCount:    1,
			ChannelsConfig: cfg,
		})
		if len(res) < 2 || res[1].Channel != "wechat" || !res[1].Ok {
			t.Fatalf("wechat %s failed: %+v", tc.provider, res)
		}
		mu.Lock()
		got := seen[tc.wantPath]
		mu.Unlock()
		if !strings.Contains(got, tc.wantKey) {
			t.Fatalf("wechat %s body=%q missing %q", tc.provider, got, tc.wantKey)
		}
	}
}

func TestEmailBombBurstAndEscalationGating(t *testing.T) {
	origDeliver := smtpDeliverFn
	origDelay := emailBurstDelay
	emailBurstDelay = 0
	defer func() {
		smtpDeliverFn = origDeliver
		emailBurstDelay = origDelay
	}()

	var mu sync.Mutex
	var delivered []smtpPayload
	smtpDeliverFn = func(_ context.Context, msg smtpPayload) error {
		mu.Lock()
		delivered = append(delivered, msg)
		mu.Unlock()
		return nil
	}

	cfg := store.DefaultChannelsConfig()
	cfg.Email = store.EmailConfig{
		Enabled:   true,
		SMTPHost:  "smtp.qq.com",
		SMTPPort:  465,
		Username:  "me@qq.com",
		Password:  "authcode",
		From:      "me@qq.com",
		To:        "me@qq.com, backup@example.com",
		UseTLS:    true,
		BombBurst: 3,
	}
	cfg.Escalation = store.EscalationConfig{
		Enabled:             true,
		EmailBombStartLevel: 2,
		EmailBombBurst:      3,
	}

	// Lv.1 should be gated out when EmailBombStartLevel == 2
	Dispatch(context.Background(), Params{
		Title:          "普通提醒",
		Body:           "第一次",
		RemindCount:    1,
		ChannelsConfig: cfg,
	})
	if len(delivered) != 0 {
		t.Fatalf("expected 0 emails at Lv.1 when startLevel=2, got %d", len(delivered))
	}

	// Lv.3 should send 3 burst emails with unique subjects and X-Priority: 1
	res := Dispatch(context.Background(), Params{
		Title:          "救命要迟到了",
		Body:           "马上出门",
		RemindCount:    3,
		ChannelsConfig: cfg,
		AppURL:         "http://localhost:3456",
	})
	if len(delivered) != 3 {
		t.Fatalf("expected 3 burst emails at Lv.3, got %d (res=%+v)", len(delivered), res)
	}
	for i, d := range delivered {
		raw := string(d.RawMsg)
		if !strings.Contains(raw, "X-Priority: 1 (Highest)") || !strings.Contains(raw, "LV.3") {
			t.Fatalf("email %d missing priority/badge: %s", i, raw)
		}
		if i > 0 && d.Subject == delivered[i-1].Subject {
			t.Fatalf("burst emails must have distinct subjects to avoid threading")
		}
	}
}

func TestQuietHoursWrapMidnight(t *testing.T) {
	tNight := time.Date(2026, 12, 14, 23, 30, 0, 0, time.Local)
	tMorning := time.Date(2026, 12, 15, 7, 15, 0, 0, time.Local)
	tDay := time.Date(2026, 12, 15, 14, 0, 0, 0, time.Local)

	if !inQuietHours(tNight, "23:00", "08:00") {
		t.Fatal("expected 23:30 inside 23:00-08:00")
	}
	if !inQuietHours(tMorning, "23:00", "08:00") {
		t.Fatal("expected 07:15 inside 23:00-08:00")
	}
	if inQuietHours(tDay, "23:00", "08:00") {
		t.Fatal("expected 14:00 outside 23:00-08:00")
	}
}

func TestParseSMTPAddress(t *testing.T) {
	cases := map[string]string{
		"you@qq.com":                  "you@qq.com",
		"ADHD 提醒 <you@qq.com>":        "you@qq.com",
		"<backup@139.com>":            "backup@139.com",
		"  \"Me\" <me@example.com>  ": "me@example.com",
	}
	for in, want := range cases {
		if got := parseSMTPAddress(in); got != want {
			t.Fatalf("parseSMTPAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestQuadrantChannelAndQuietHoursPolicy(t *testing.T) {
	var mu sync.Mutex
	var dtCalls int
	var emailsSent int

	origSMTP := smtpDeliverFn
	origEmailDelay := emailBurstDelay
	origDTDelay := dingtalkBurstDelay
	emailBurstDelay = 0
	dingtalkBurstDelay = 0
	smtpDeliverFn = func(ctx context.Context, msg smtpPayload) error {
		mu.Lock()
		emailsSent++
		mu.Unlock()
		return nil
	}
	defer func() {
		smtpDeliverFn = origSMTP
		emailBurstDelay = origEmailDelay
		dingtalkBurstDelay = origDTDelay
	}()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		dtCalls++
		mu.Unlock()
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok"}`))
	}))
	defer srv.Close()

	cfg := store.DefaultChannelsConfig()
	cfg.Dingtalk = store.DingtalkConfig{Enabled: true, WebhookURL: srv.URL, BombBurst: 3}
	cfg.Email = store.EmailConfig{
		Enabled: true, SMTPHost: "smtp.qq.com", SMTPPort: 465,
		Username: "me@qq.com", Password: "pw", From: "me@qq.com", To: "me@qq.com", BombBurst: 3,
	}
	cfg.Escalation = store.EscalationConfig{
		Enabled: true, EmailBombStartLevel: 1, EmailBombBurst: 3,
		QuietStart: "00:00", QuietEnd: "23:59", QuietBypassQ1: true,
	}
	bFalse, bTrue := false, true

	// 1. Q4: external disabled, nothing sent even outside quiet hours
	cfgNoQuiet := cfg
	cfgNoQuiet.Escalation.QuietStart = ""
	cfgNoQuiet.Escalation.QuietEnd = ""
	Dispatch(context.Background(), Params{
		Title: "Q4", Body: "silent", RemindCount: 3, Quadrant: "q4",
		MaxLevel: 1, AllowExternal: &bFalse, ChannelsConfig: cfgNoQuiet,
	})
	if dtCalls != 0 || emailsSent != 0 {
		t.Fatalf("Q4 must not send external pushes, got dt=%d email=%d", dtCalls, emailsSent)
	}

	// 2. Q2 Lv.2: single email only, no dingtalk
	Dispatch(context.Background(), Params{
		Title: "Q2", Body: "gentle", RemindCount: 2, Quadrant: "q2",
		MaxLevel: 2, AllowExternal: &bTrue, AllowDingtalk: &bFalse, AllowWecom: &bFalse,
		AllowEmail: &bTrue, EmailSingleOnly: true, ChannelsConfig: cfgNoQuiet,
	})
	if dtCalls != 0 || emailsSent != 1 {
		t.Fatalf("Q2 Lv.2 expected dt=0 email=1, got dt=%d email=%d", dtCalls, emailsSent)
	}

	// 3. Q3 Lv.2: single dingtalk only, no email
	dtCalls, emailsSent = 0, 0
	Dispatch(context.Background(), Params{
		Title: "Q3", Body: "quick", RemindCount: 3, Quadrant: "q3",
		MaxLevel: 2, AllowExternal: &bTrue, AllowEmail: &bFalse,
		AllowDingtalk: &bTrue, DingSingleOnly: true, ChannelsConfig: cfgNoQuiet,
	})
	if dtCalls != 1 || emailsSent != 0 {
		t.Fatalf("Q3 expected dt=1 email=0, got dt=%d email=%d", dtCalls, emailsSent)
	}

	// 4. Quiet hours: Q3 blocked, Q1 bypasses when QuietBypassQ1=true
	dtCalls, emailsSent = 0, 0
	Dispatch(context.Background(), Params{
		Title: "Q3 quiet", Body: "blocked", RemindCount: 2, Quadrant: "q3",
		MaxLevel: 2, AllowExternal: &bTrue, AllowEmail: &bFalse,
		AllowDingtalk: &bTrue, DingSingleOnly: true, ChannelsConfig: cfg,
	})
	if dtCalls != 0 || emailsSent != 0 {
		t.Fatalf("Q3 should be blocked during quiet hours, got dt=%d email=%d", dtCalls, emailsSent)
	}

	Dispatch(context.Background(), Params{
		Title: "Q1 urgent", Body: "bypass", RemindCount: 3, Quadrant: "q1",
		MaxLevel: 3, ChannelsConfig: cfg,
	})
	if dtCalls != 3 || emailsSent != 3 {
		t.Fatalf("Q1 Lv.3 should bypass quiet hours with burst=3, got dt=%d email=%d", dtCalls, emailsSent)
	}
}
