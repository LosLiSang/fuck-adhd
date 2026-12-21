package syndication

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
)

func TestXVerifyAndPublish(t *testing.T) {
	var seenAuthVerify, seenAuthPost, seenBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/2/users/me":
			seenAuthVerify = r.Header.Get("Authorization")
			_, _ = w.Write([]byte(`{"data":{"id":"42","name":"ADHD User","username":"adhd_user"}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/2/tweets":
			seenAuthPost = r.Header.Get("Authorization")
			raw, _ := io.ReadAll(r.Body)
			seenBody = string(raw)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"data":{"id":"1888888888"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	orig := xAPIBase
	xAPIBase = srv.URL
	defer func() { xAPIBase = orig }()

	cfg := store.XSyndicationConfig{
		Enabled:      true,
		APIKey:       "ck",
		APISecret:    "cs",
		AccessToken:  "at",
		AccessSecret: "as",
	}

	who, err := VerifyX(context.Background(), cfg)
	if err != nil {
		t.Fatalf("VerifyX error: %v", err)
	}
	if !strings.Contains(who, "@adhd_user") {
		t.Fatalf("unexpected VerifyX result: %s", who)
	}
	if !strings.HasPrefix(seenAuthVerify, "OAuth ") || !strings.Contains(seenAuthVerify, "oauth_signature=") {
		t.Fatalf("missing OAuth header on verify: %s", seenAuthVerify)
	}

	remoteURL, err := PublishX(context.Background(), cfg, "Hello POSSE!")
	if err != nil {
		t.Fatalf("PublishX error: %v", err)
	}
	if remoteURL != "https://x.com/i/web/status/1888888888" {
		t.Fatalf("unexpected remoteURL: %s", remoteURL)
	}
	if !strings.HasPrefix(seenAuthPost, "OAuth ") || !strings.Contains(seenBody, `"Hello POSSE!"`) {
		t.Fatalf("unexpected post auth=%q body=%q", seenAuthPost, seenBody)
	}
}

func TestBilibiliVerifyAndPublish(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie := r.Header.Get("Cookie")
		if !strings.Contains(cookie, "SESSDATA=sess123") || !strings.Contains(cookie, "bili_jct=jct456") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/x/web-interface/nav":
			_, _ = w.Write([]byte(`{"code":0,"message":"0","data":{"isLogin":true,"mid":10086,"uname":"B站测试号"}}`))
		case "/x/dynamic/feed/create/dyn":
			if r.URL.Query().Get("csrf") != "jct456" {
				t.Fatalf("missing csrf query: %s", r.URL.RawQuery)
			}
			if r.Header.Get("Referer") != "https://t.bilibili.com/" {
				t.Fatalf("unexpected Referer: %s", r.Header.Get("Referer"))
			}
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), "测试动态内容") {
				t.Fatalf("missing content in body: %s", string(raw))
			}
			_, _ = w.Write([]byte(`{"code":0,"message":"0","data":{"dyn_id_str":"9988776655"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	orig := biliAPIBase
	biliAPIBase = srv.URL
	defer func() { biliAPIBase = orig }()

	cfg := store.BilibiliSyndicationConfig{
		Enabled: true,
		Cookie:  "buvid3=abc; SESSDATA=sess123; bili_jct=jct456",
	}

	who, err := VerifyBilibili(context.Background(), cfg)
	if err != nil {
		t.Fatalf("VerifyBilibili error: %v", err)
	}
	if !strings.Contains(who, "B站测试号") {
		t.Fatalf("unexpected VerifyBilibili: %s", who)
	}

	remoteURL, err := PublishBilibili(context.Background(), cfg, "测试动态内容")
	if err != nil {
		t.Fatalf("PublishBilibili error: %v", err)
	}
	if remoteURL != "https://t.bilibili.com/9988776655" {
		t.Fatalf("unexpected Bilibili URL: %s", remoteURL)
	}
}

func TestNeteaseWeapiAndPublish(t *testing.T) {
	// Verify weapiEncrypt produces 256-hex-char encSecKey and valid AES-CBC base64 params.
	params, encSecKey, err := weapiEncrypt(map[string]any{"msg": "hello", "csrf_token": "csrf99"})
	if err != nil {
		t.Fatalf("weapiEncrypt error: %v", err)
	}
	if len(encSecKey) != 256 {
		t.Fatalf("expected 256-char encSecKey, got %d", len(encSecKey))
	}
	if _, err := base64.StdEncoding.DecodeString(params); err != nil {
		t.Fatalf("params is not valid base64: %v", err)
	}

	// Sanity check PKCS7/AES single pass helper symmetry.
	sampleKey := []byte(neteasePresetKey)
	iv := []byte(neteaseAESIV)
	b64, err := aesCBCEncryptBase64([]byte(`{"ok":1}`), sampleKey, iv)
	if err != nil {
		t.Fatalf("aesCBCEncryptBase64 error: %v", err)
	}
	rawEnc, _ := base64.StdEncoding.DecodeString(b64)
	blk, _ := aes.NewCipher(sampleKey)
	dec := make([]byte, len(rawEnc))
	cipher.NewCBCDecrypter(blk, iv).CryptBlocks(dec, rawEnc)
	pad := int(dec[len(dec)-1])
	if string(dec[:len(dec)-pad]) != `{"ok":1}` {
		t.Fatalf("AES decrypt mismatch: %q", string(dec))
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie := r.Header.Get("Cookie")
		if !strings.Contains(cookie, "MUSIC_U=mu123") || !strings.Contains(cookie, "__csrf=csrf99") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		vals, err := url.ParseQuery(string(raw))
		if err != nil || vals.Get("params") == "" || len(vals.Get("encSecKey")) != 256 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch r.URL.Path {
		case "/weapi/w/nuser/account/get":
			_, _ = w.Write([]byte(`{"code":200,"account":{"id":777},"profile":{"userId":777,"nickname":"云音乐用户"}}`))
		case "/weapi/share/friends/resource":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"id":   "24681357",
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	orig := neteaseAPIBase
	neteaseAPIBase = srv.URL
	defer func() { neteaseAPIBase = orig }()

	cfg := store.NeteaseSyndicationConfig{
		Enabled: true,
		Cookie:  "MUSIC_U=mu123; __csrf=csrf99",
	}

	who, err := VerifyNetease(context.Background(), cfg)
	if err != nil {
		t.Fatalf("VerifyNetease error: %v", err)
	}
	if !strings.Contains(who, "云音乐用户") {
		t.Fatalf("unexpected VerifyNetease: %s", who)
	}

	remoteURL, err := PublishNetease(context.Background(), cfg, "网易云动态测试")
	if err != nil {
		t.Fatalf("PublishNetease error: %v", err)
	}
	if remoteURL != "https://music.163.com/#/event?id=24681357" {
		t.Fatalf("unexpected NetEase URL: %s", remoteURL)
	}
}

func TestXAndBilibiliPublishWithMedia(t *testing.T) {
	pngSample := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
	}
	media := []LocalMedia{{
		Filename:    "shot.png",
		ContentType: "image/png",
		Data:        pngSample,
		Width:       1,
		Height:      1,
	}}

	var seenXMediaIDs, seenBiliScene string
	xSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/1.1/media/upload.json":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("x media multipart error: %v", err)
			}
			if _, _, err := r.FormFile("media"); err != nil {
				t.Fatalf("x media form file missing: %v", err)
			}
			_, _ = w.Write([]byte(`{"media_id_string":"777001"}`))
		case "/2/tweets":
			raw, _ := io.ReadAll(r.Body)
			seenXMediaIDs = string(raw)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"data":{"id":"1999999"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer xSrv.Close()

	origXAPI, origXUp := xAPIBase, xUploadBase
	xAPIBase, xUploadBase = xSrv.URL, xSrv.URL
	defer func() {
		xAPIBase = origXAPI
		xUploadBase = origXUp
	}()

	xURL, err := PublishXWithMedia(context.Background(), store.XSyndicationConfig{
		Enabled: true, APIKey: "ck", APISecret: "cs", AccessToken: "at", AccessSecret: "as",
	}, "图文测试", media)
	if err != nil {
		t.Fatalf("PublishXWithMedia error: %v", err)
	}
	if xURL != "https://x.com/i/web/status/1999999" || !strings.Contains(seenXMediaIDs, `"777001"`) {
		t.Fatalf("unexpected X media publish: url=%s body=%s", xURL, seenXMediaIDs)
	}

	biliSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/dynamic/feed/draw/upload_bfs":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("bili upload multipart error: %v", err)
			}
			if _, _, err := r.FormFile("file_up"); err != nil {
				t.Fatalf("bili file_up missing: %v", err)
			}
			_, _ = w.Write([]byte(`{"code":0,"message":"0","data":{"image_url":"https://i0.hdslb.com/bfs/new_dyn/demo.png","image_width":1,"image_height":1,"img_size":0.1}}`))
		case "/x/dynamic/feed/create/dyn":
			raw, _ := io.ReadAll(r.Body)
			seenBiliScene = string(raw)
			_, _ = w.Write([]byte(`{"code":0,"message":"0","data":{"dyn_id_str":"555666777"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer biliSrv.Close()

	origBili := biliAPIBase
	biliAPIBase = biliSrv.URL
	defer func() { biliAPIBase = origBili }()

	biliURL, err := PublishBilibiliWithMedia(context.Background(), store.BilibiliSyndicationConfig{
		Enabled: true, Cookie: "SESSDATA=s; bili_jct=j",
	}, "B站图动态", media)
	if err != nil {
		t.Fatalf("PublishBilibiliWithMedia error: %v", err)
	}
	if biliURL != "https://t.bilibili.com/555666777" ||
		!strings.Contains(seenBiliScene, `"scene":2`) ||
		!strings.Contains(seenBiliScene, `https://i0.hdslb.com/bfs/new_dyn/demo.png`) {
		t.Fatalf("unexpected Bilibili media publish: url=%s body=%s", biliURL, seenBiliScene)
	}
}

func TestXCookieVerifyAndPublishWithMedia(t *testing.T) {
	pngSample := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
		0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
	}
	media := []LocalMedia{{
		Filename:    "shot.png",
		ContentType: "image/png",
		Data:        pngSample,
		Width:       1,
		Height:      1,
	}}

	var seenInit, seenAppend, seenFinalize bool
	var seenCreateBody string
	returnTopLevelRestID := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-csrf-token") != "ct0_xyz" ||
			!strings.Contains(r.Header.Get("Cookie"), "auth_token=tok_abc") ||
			!strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/accountInformationQuery"):
			_, _ = w.Write([]byte(`{"data":{"viewer":{"user_results":{"result":{"id":"VXNlcjo0Mg==","core":{"screen_name":"cookie_tester"}}}}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/i/media/upload.json":
			cmd := r.URL.Query().Get("command")
			if cmd == "" {
				_ = r.ParseMultipartForm(1 << 20)
				cmd = r.FormValue("command")
			}
			switch cmd {
			case "INIT":
				seenInit = true
				_, _ = w.Write([]byte(`{"media_id_string":"99001122"}`))
			case "APPEND":
				if _, _, err := r.FormFile("media"); err != nil {
					t.Fatalf("missing append media part: %v", err)
				}
				seenAppend = true
				w.WriteHeader(http.StatusNoContent)
			case "FINALIZE":
				seenFinalize = true
				_, _ = w.Write([]byte(`{"media_id_string":"99001122"}`))
			default:
				w.WriteHeader(http.StatusBadRequest)
			}
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/CreateTweet"):
			raw, _ := io.ReadAll(r.Body)
			seenCreateBody = string(raw)
			if returnTopLevelRestID {
				_, _ = w.Write([]byte(`{"data":{"create_tweet":{"tweet_results":{"rest_id":"200999888"}}}}`))
			} else {
				_, _ = w.Write([]byte(`{"data":{"create_tweet":{"tweet_results":{"result":{"rest_id":"200123456"}}}}}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	origAPI, origUp := xWebAPIBase, xWebUploadBase
	xWebAPIBase, xWebUploadBase = srv.URL, srv.URL
	defer func() {
		xWebAPIBase = origAPI
		xWebUploadBase = origUp
	}()

	cfg := store.XSyndicationConfig{
		Enabled: true,
		Cookie:  "auth_token=tok_abc; ct0=ct0_xyz; twid=u%3D42",
	}

	who, err := VerifyX(context.Background(), cfg)
	if err != nil {
		t.Fatalf("VerifyX cookie error: %v", err)
	}
	if !strings.Contains(who, "@cookie_tester") {
		t.Fatalf("unexpected VerifyX cookie result: %s", who)
	}

	remoteURL, err := PublishXWithMedia(context.Background(), cfg, "X Cookie 发推测试", media)
	if err != nil {
		t.Fatalf("PublishXWithMedia cookie error: %v", err)
	}
	if remoteURL != "https://x.com/i/web/status/200123456" {
		t.Fatalf("unexpected X cookie URL: %s", remoteURL)
	}
	if !seenInit || !seenAppend || !seenFinalize {
		t.Fatalf("expected INIT/APPEND/FINALIZE sequence, got init=%v append=%v finalize=%v", seenInit, seenAppend, seenFinalize)
	}
	if !strings.Contains(seenCreateBody, `"99001122"`) || !strings.Contains(seenCreateBody, "X Cookie 发推测试") {
		t.Fatalf("unexpected CreateTweet payload: %s", seenCreateBody)
	}
	if strings.Contains(seenCreateBody, `"dark_request"`) {
		t.Fatalf("CreateTweet payload should not include dark_request: %s", seenCreateBody)
	}
	var createPayload struct {
		OperationName string         `json:"operationName"`
		QueryID       string         `json:"queryId"`
		Variables     map[string]any `json:"variables"`
	}
	if err := json.Unmarshal([]byte(seenCreateBody), &createPayload); err != nil {
		t.Fatalf("decode CreateTweet payload: %v", err)
	}
	if createPayload.OperationName != "CreateTweet" || createPayload.QueryID != xCreateTweetQueryID {
		t.Fatalf("unexpected CreateTweet envelope: %+v", createPayload)
	}
	for k, want := range xCreateTweetRelayVars {
		got, ok := createPayload.Variables[k]
		if !ok {
			t.Fatalf("missing Relay variable %s in CreateTweet payload", k)
		}
		if b, isBool := got.(bool); !isBool || b != want {
			t.Fatalf("Relay variable %s = %#v, want %v", k, got, want)
		}
	}

	returnTopLevelRestID = true
	directURL, err := PublishXWithMedia(context.Background(), cfg, "Direct rest_id", nil)
	if err != nil {
		t.Fatalf("PublishXWithMedia top-level rest_id error: %v", err)
	}
	if directURL != "https://x.com/i/web/status/200999888" {
		t.Fatalf("unexpected direct rest_id URL: %s", directURL)
	}
}

func TestXIntentFallbackOn226(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/CreateTweet") {
			_, _ = w.Write([]byte(`{"errors":[{"message":"Authorization: This request looks like it might be automated. To protect our users from spam and other malicious activity, we can't complete this action right now. Please try again later. (226)"}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	origAPI := xWebAPIBase
	xWebAPIBase = srv.URL
	defer func() { xWebAPIBase = origAPI }()

	cfg := store.SyndicationConfig{
		X: store.XSyndicationConfig{
			Enabled:   true,
			DryRun:    false,
			AuthToken: "tok_abc",
			Ct0:       "ct0_xyz",
		},
	}

	status, remoteURL, errMsg := dispatchContentWithMedia(
		context.Background(),
		cfg,
		"x",
		42,
		"今天 随手记\n第二行",
		nil,
	)
	if status != "manual_intent" {
		t.Fatalf("status = %q, want manual_intent (err=%q)", status, errMsg)
	}
	wantPrefix := "https://x.com/intent/tweet?text="
	if !strings.HasPrefix(remoteURL, wantPrefix) {
		t.Fatalf("remoteURL = %q, want prefix %q", remoteURL, wantPrefix)
	}
	parsed, err := url.Parse(remoteURL)
	if err != nil {
		t.Fatalf("parse intent url: %v", err)
	}
	if got := parsed.Query().Get("text"); got != "今天 随手记\n第二行" {
		t.Fatalf("intent text = %q, want %q", got, "今天 随手记\n第二行")
	}
	if strings.Contains(remoteURL, "+") {
		t.Fatalf("expected %%20 spaces instead of '+': %s", remoteURL)
	}

	// Verify 344 daily limit also falls back cleanly with accurate reason.
	srv344 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/CreateTweet") {
			_, _ = w.Write([]byte(`{"errors":[{"message":"Authorization: You have reached your daily limit for sending Tweets and messages. Please try again later. (344)"}]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv344.Close()
	xWebAPIBase = srv344.URL

	status344, url344, hint344 := dispatchContentWithMedia(context.Background(), cfg, "x", 43, "测试344", nil)
	if status344 != "manual_intent" || !strings.HasPrefix(url344, wantPrefix) || !strings.Contains(hint344, "344") {
		t.Fatalf("unexpected 344 fallback: status=%q url=%q hint=%q", status344, url344, hint344)
	}
}
