package syndication

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
)

var xAPIBase = "https://api.twitter.com"
var xUploadBase = "https://upload.twitter.com"
var xWebAPIBase = "https://api.x.com"
var xWebUploadBase = "https://upload.x.com"

const (
	xWebBearer          = "Bearer AAAAAAAAAAAAAAAAAAAAANRILgAAAAAAnNwIzUejRCOuH5E6I8xnZz4puTs%3D1Zv7ttfk8LF81IUq16cHjhLTvJu4FA33AGWWjCpTnA"
	xWebUserAgent       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
	xAccountInfoQueryID = "5MpD7Ed0e3wA6nYcmF1OUw"
	xCreateTweetQueryID = "poHXzt5F8IDQiUpKL2R0QQ"
)

var xCreateTweetRelayVars = map[string]bool{
	"__relay_internal__pv__xclientsfeaturesappviewerisloggedinrelayprovider":                                 true,
	"__relay_internal__pv__replydownvoteenabledrelayprovider":                                                false,
	"__relay_internal__pv__xclientsfeaturestweetcomponentspostctapostctafetchenabledrelayprovider":           false,
	"__relay_internal__pv__xclientsfeaturestweetcomponentsgrokanalyzepostrelayprovider":                      false,
	"__relay_internal__pv__xclientsfeaturestranslationgroktranslatedpostenabledrelayprovider":                false,
	"__relay_internal__pv__xclientsfeaturestranslationnoteautotranslationenabledrelayprovider":               false,
	"__relay_internal__pv__brandpartnerlabelenabledrelayprovider":                                            false,
	"__relay_internal__pv__brandpartnerreviewenabledrelayprovider":                                           false,
	"__relay_internal__pv__xclientsfeaturestweetcomponentsmediavideochaptersfetchenabledrelayprovider":       false,
	"__relay_internal__pv__composerv2enabledrelayprovider":                                                   false,
	"__relay_internal__pv__xclientsfeaturestweetliveeventpostcontextliveeventpostcontextenabledrelayprovider": false,
	"__relay_internal__pv__xclientsfeaturestweetsportspostcontextenabledrelayprovider":                       false,
}

func resolveXWebAuth(cfg store.XSyndicationConfig) (cookieHeader string, authToken string, ct0 string) {
	cookies := parseCookieMap(cfg.Cookie)
	authToken = strings.TrimSpace(cfg.AuthToken)
	if authToken == "" {
		authToken = cookies["auth_token"]
	}
	ct0 = strings.TrimSpace(cfg.Ct0)
	if ct0 == "" {
		ct0 = cookies["ct0"]
	}
	if authToken != "" {
		cookies["auth_token"] = authToken
	}
	if ct0 != "" {
		cookies["ct0"] = ct0
	}
	if len(cookies) > 0 {
		keys := make([]string, 0, len(cookies))
		for k := range cookies {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+cookies[k])
		}
		cookieHeader = strings.Join(parts, "; ")
	}
	return cookieHeader, authToken, ct0
}

func hasXOAuthCredentials(cfg store.XSyndicationConfig) bool {
	return strings.TrimSpace(cfg.APIKey) != "" &&
		strings.TrimSpace(cfg.APISecret) != "" &&
		strings.TrimSpace(cfg.AccessToken) != "" &&
		strings.TrimSpace(cfg.AccessSecret) != ""
}

func hasXCookieCredentials(cfg store.XSyndicationConfig) bool {
	_, authToken, ct0 := resolveXWebAuth(cfg)
	return authToken != "" && ct0 != ""
}

func hasXCredentials(cfg store.XSyndicationConfig) bool {
	return hasXOAuthCredentials(cfg) || hasXCookieCredentials(cfg)
}

func applyXWebHeaders(req *http.Request, cookieHeader, ct0 string) {
	req.Header.Set("Authorization", xWebBearer)
	req.Header.Set("Cookie", cookieHeader)
	req.Header.Set("x-csrf-token", ct0)
	req.Header.Set("x-twitter-auth-type", "OAuth2Session")
	req.Header.Set("x-twitter-active-user", "yes")
	req.Header.Set("User-Agent", xWebUserAgent)
	req.Header.Set("Referer", "https://x.com/")
	req.Header.Set("Origin", "https://x.com")
}

func newXHTTPClient(proxyRaw string) (*http.Client, error) {
	tr := &http.Transport{}
	if p := strings.TrimSpace(proxyRaw); p != "" {
		u, err := url.Parse(p)
		if err != nil {
			return nil, fmt.Errorf("invalid proxyUrl: %w", err)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	return &http.Client{
		Timeout:   20 * time.Second,
		Transport: tr,
	}, nil
}

// oauthPercentEncode implements RFC 5849 percent encoding.
func oauthPercentEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') ||
			(c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') ||
			c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func randomOAuthNonce() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func signOAuth1Header(method, rawURL string, cfg store.XSyndicationConfig) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	params := map[string]string{
		"oauth_consumer_key":     strings.TrimSpace(cfg.APIKey),
		"oauth_nonce":            randomOAuthNonce(),
		"oauth_signature_method": "HMAC-SHA1",
		"oauth_timestamp":        strconv.FormatInt(time.Now().Unix(), 10),
		"oauth_token":            strings.TrimSpace(cfg.AccessToken),
		"oauth_version":          "1.0",
	}

	var pairs [][2]string
	for k, v := range params {
		pairs = append(pairs, [2]string{oauthPercentEncode(k), oauthPercentEncode(v)})
	}
	for k, vals := range parsed.Query() {
		for _, v := range vals {
			pairs = append(pairs, [2]string{oauthPercentEncode(k), oauthPercentEncode(v)})
		}
	}

	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i][0] == pairs[j][0] {
			return pairs[i][1] < pairs[j][1]
		}
		return pairs[i][0] < pairs[j][0]
	})

	paramParts := make([]string, len(pairs))
	for i, p := range pairs {
		paramParts[i] = p[0] + "=" + p[1]
	}

	baseURL := fmt.Sprintf("%s://%s%s", strings.ToLower(parsed.Scheme), strings.ToLower(parsed.Host), parsed.EscapedPath())
	baseString := strings.ToUpper(method) + "&" + oauthPercentEncode(baseURL) + "&" + oauthPercentEncode(strings.Join(paramParts, "&"))
	signingKey := oauthPercentEncode(strings.TrimSpace(cfg.APISecret)) + "&" + oauthPercentEncode(strings.TrimSpace(cfg.AccessSecret))

	mac := hmac.New(sha1.New, []byte(signingKey))
	_, _ = mac.Write([]byte(baseString))
	params["oauth_signature"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))

	headerKeys := make([]string, 0, len(params))
	for k := range params {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)

	headerParts := make([]string, len(headerKeys))
	for i, k := range headerKeys {
		headerParts[i] = fmt.Sprintf(`%s="%s"`, oauthPercentEncode(k), oauthPercentEncode(params[k]))
	}
	return "OAuth " + strings.Join(headerParts, ", "), nil
}

func VerifyX(ctx context.Context, cfg store.XSyndicationConfig) (string, error) {
	if hasXOAuthCredentials(cfg) {
		return verifyXOAuth(ctx, cfg)
	}
	if hasXCookieCredentials(cfg) {
		return verifyXWithCookie(ctx, cfg)
	}
	return "", fmt.Errorf("missing X credentials (Cookie auth_token/ct0 or OAuth 1.0a apiKey/apiSecret/accessToken/accessSecret)")
}

func verifyXOAuth(ctx context.Context, cfg store.XSyndicationConfig) (string, error) {
	client, err := newXHTTPClient(cfg.ProxyURL)
	if err != nil {
		return "", err
	}
	endpoint := strings.TrimRight(xAPIBase, "/") + "/2/users/me"
	authHeader, err := signOAuth1Header(http.MethodGet, endpoint, cfg)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", authHeader)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("x verify HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Data struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Username string `json:"username"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode x verify response: %w", err)
	}
	if parsed.Data.Username == "" && parsed.Data.ID == "" {
		return "", fmt.Errorf("unexpected x verify response: %s", strings.TrimSpace(string(body)))
	}
	return fmt.Sprintf("@%s (%s, id=%s)", parsed.Data.Username, parsed.Data.Name, parsed.Data.ID), nil
}

func verifyXWithCookie(ctx context.Context, cfg store.XSyndicationConfig) (string, error) {
	cookieHeader, authToken, ct0 := resolveXWebAuth(cfg)
	if authToken == "" || ct0 == "" {
		return "", fmt.Errorf("missing X web Cookie (auth_token / ct0)")
	}
	client, err := newXHTTPClient(cfg.ProxyURL)
	if err != nil {
		return "", err
	}
	endpoint := strings.TrimRight(xWebAPIBase, "/") + "/graphql/" + xAccountInfoQueryID + "/accountInformationQuery?variables=%7B%7D"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	applyXWebHeaders(req, cookieHeader, ct0)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("x cookie verify HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Data struct {
			Viewer struct {
				UserResults struct {
					Result struct {
						ID   string `json:"id"`
						Core struct {
							ScreenName string `json:"screen_name"`
						} `json:"core"`
					} `json:"result"`
				} `json:"user_results"`
			} `json:"viewer"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode x cookie verify response: %w", err)
	}
	if len(parsed.Errors) > 0 && parsed.Data.Viewer.UserResults.Result.Core.ScreenName == "" {
		return "", fmt.Errorf("x cookie verify failed: %s", parsed.Errors[0].Message)
	}
	screenName := strings.TrimSpace(parsed.Data.Viewer.UserResults.Result.Core.ScreenName)
	userID := strings.TrimSpace(parsed.Data.Viewer.UserResults.Result.ID)
	if screenName == "" {
		return "", fmt.Errorf("x cookie invalid or logged out (empty screen_name)")
	}
	if userID != "" {
		return fmt.Sprintf("@%s (%s)", screenName, userID), nil
	}
	return "@" + screenName, nil
}

func uploadXMedia(ctx context.Context, client *http.Client, cfg store.XSyndicationConfig, m LocalMedia) (string, error) {
	endpoint := strings.TrimRight(xUploadBase, "/") + "/1.1/media/upload.json"

	var bodyBuf bytes.Buffer
	mw := multipart.NewWriter(&bodyBuf)
	fw, err := mw.CreateFormFile("media", m.Filename)
	if err != nil {
		return "", err
	}
	if _, err := fw.Write(m.Data); err != nil {
		return "", err
	}
	if err := mw.Close(); err != nil {
		return "", err
	}

	authHeader, err := signOAuth1Header(http.MethodPost, endpoint, cfg)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &bodyBuf)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("x media upload HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed struct {
		MediaIDString string `json:"media_id_string"`
		MediaID       int64  `json:"media_id"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("decode x media upload response: %w", err)
	}
	if parsed.MediaIDString != "" {
		return parsed.MediaIDString, nil
	}
	if parsed.MediaID > 0 {
		return strconv.FormatInt(parsed.MediaID, 10), nil
	}
	return "", fmt.Errorf("x media upload missing media_id: %s", strings.TrimSpace(string(raw)))
}

// BuildXIntentURL builds an official X Web Intent URL with pre-filled tweet text.
func BuildXIntentURL(content string) string {
	text := strings.TrimSpace(content)
	if text == "" {
		return "https://x.com/intent/tweet"
	}
	q := url.Values{"text": {text}}.Encode()
	q = strings.ReplaceAll(q, "+", "%20")
	return "https://x.com/intent/tweet?" + q
}

// IsXAutomatedBlock reports whether X rejected a web-cookie publish with its
// anti-automation restriction (error code 226) or daily send limit (error code 344),
// where falling back to the official Web Intent composer is appropriate.
func IsXAutomatedBlock(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "(226)") ||
		strings.Contains(msg, "looks like it might be automated") ||
		strings.Contains(msg, "(344)") ||
		strings.Contains(msg, "daily limit for sending tweets")
}

func PublishX(ctx context.Context, cfg store.XSyndicationConfig, content string) (string, error) {
	return PublishXWithMedia(ctx, cfg, content, nil)
}

func PublishXWithMedia(ctx context.Context, cfg store.XSyndicationConfig, content string, media []LocalMedia) (string, error) {
	if hasXOAuthCredentials(cfg) {
		return publishXOAuthWithMedia(ctx, cfg, content, media)
	}
	if hasXCookieCredentials(cfg) {
		return publishXWithCookie(ctx, cfg, content, media)
	}
	return "", fmt.Errorf("missing X credentials (Cookie auth_token/ct0 or OAuth 1.0a)")
}

func publishXOAuthWithMedia(ctx context.Context, cfg store.XSyndicationConfig, content string, media []LocalMedia) (string, error) {
	client, err := newXHTTPClient(cfg.ProxyURL)
	if err != nil {
		return "", err
	}

	var mediaIDs []string
	for i, m := range media {
		if i >= 4 {
			break
		}
		mid, err := uploadXMedia(ctx, client, cfg, m)
		if err != nil {
			return "", err
		}
		mediaIDs = append(mediaIDs, mid)
	}

	endpoint := strings.TrimRight(xAPIBase, "/") + "/2/tweets"
	payloadObj := map[string]any{
		"text": strings.TrimSpace(content),
	}
	if len(mediaIDs) > 0 {
		payloadObj["media"] = map[string]any{
			"media_ids": mediaIDs,
		}
	}
	payload, _ := json.Marshal(payloadObj)
	authHeader, err := signOAuth1Header(http.MethodPost, endpoint, cfg)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("x publish HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode x publish response: %w", err)
	}
	if parsed.Data.ID == "" {
		return "", fmt.Errorf("x publish succeeded without tweet id: %s", strings.TrimSpace(string(body)))
	}
	return "https://x.com/i/web/status/" + parsed.Data.ID, nil
}

func uploadXWebMedia(ctx context.Context, client *http.Client, cookieHeader, ct0 string, m LocalMedia) (string, error) {
	baseUpload := strings.TrimRight(xWebUploadBase, "/") + "/i/media/upload.json"
	mediaType := strings.TrimSpace(m.ContentType)
	if mediaType == "" {
		mediaType = "image/png"
	}
	category := "tweet_image"
	if mediaType == "image/gif" {
		category = "tweet_gif"
	}

	// Step 1: INIT
	initURL := fmt.Sprintf(
		"%s?command=INIT&total_bytes=%d&media_type=%s&media_category=%s",
		baseUpload,
		len(m.Data),
		url.QueryEscape(mediaType),
		url.QueryEscape(category),
	)
	initReq, err := http.NewRequestWithContext(ctx, http.MethodPost, initURL, nil)
	if err != nil {
		return "", err
	}
	applyXWebHeaders(initReq, cookieHeader, ct0)
	initResp, err := client.Do(initReq)
	if err != nil {
		return "", err
	}
	initBody, _ := io.ReadAll(io.LimitReader(initResp.Body, 8192))
	_ = initResp.Body.Close()
	if initResp.StatusCode < 200 || initResp.StatusCode >= 300 {
		return "", fmt.Errorf("x web media INIT HTTP %d: %s", initResp.StatusCode, strings.TrimSpace(string(initBody)))
	}

	var initParsed struct {
		MediaIDString string `json:"media_id_string"`
		MediaID       int64  `json:"media_id"`
	}
	if err := json.Unmarshal(initBody, &initParsed); err != nil {
		return "", fmt.Errorf("decode x web media INIT: %w", err)
	}
	mediaID := initParsed.MediaIDString
	if mediaID == "" && initParsed.MediaID > 0 {
		mediaID = strconv.FormatInt(initParsed.MediaID, 10)
	}
	if mediaID == "" {
		return "", fmt.Errorf("x web media INIT missing media_id: %s", strings.TrimSpace(string(initBody)))
	}

	// Step 2: APPEND (chunked <= 2MB)
	const chunkSize = 2 * 1024 * 1024
	for segIdx, offset := 0, 0; offset < len(m.Data); segIdx, offset = segIdx+1, offset+chunkSize {
		end := offset + chunkSize
		if end > len(m.Data) {
			end = len(m.Data)
		}
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("command", "APPEND")
		_ = mw.WriteField("media_id", mediaID)
		_ = mw.WriteField("segment_index", strconv.Itoa(segIdx))
		fw, err := mw.CreateFormFile("media", m.Filename)
		if err != nil {
			return "", err
		}
		if _, err := fw.Write(m.Data[offset:end]); err != nil {
			return "", err
		}
		if err := mw.Close(); err != nil {
			return "", err
		}

		appReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseUpload, &buf)
		if err != nil {
			return "", err
		}
		applyXWebHeaders(appReq, cookieHeader, ct0)
		appReq.Header.Set("Content-Type", mw.FormDataContentType())
		appResp, err := client.Do(appReq)
		if err != nil {
			return "", err
		}
		appBody, _ := io.ReadAll(io.LimitReader(appResp.Body, 4096))
		_ = appResp.Body.Close()
		if appResp.StatusCode < 200 || appResp.StatusCode >= 300 {
			return "", fmt.Errorf("x web media APPEND HTTP %d: %s", appResp.StatusCode, strings.TrimSpace(string(appBody)))
		}
	}

	// Step 3: FINALIZE
	finURL := fmt.Sprintf("%s?command=FINALIZE&media_id=%s", baseUpload, url.QueryEscape(mediaID))
	finReq, err := http.NewRequestWithContext(ctx, http.MethodPost, finURL, nil)
	if err != nil {
		return "", err
	}
	applyXWebHeaders(finReq, cookieHeader, ct0)
	finResp, err := client.Do(finReq)
	if err != nil {
		return "", err
	}
	finBody, _ := io.ReadAll(io.LimitReader(finResp.Body, 8192))
	_ = finResp.Body.Close()
	if finResp.StatusCode < 200 || finResp.StatusCode >= 300 {
		return "", fmt.Errorf("x web media FINALIZE HTTP %d: %s", finResp.StatusCode, strings.TrimSpace(string(finBody)))
	}
	return mediaID, nil
}

func publishXWithCookie(ctx context.Context, cfg store.XSyndicationConfig, content string, media []LocalMedia) (string, error) {
	cookieHeader, authToken, ct0 := resolveXWebAuth(cfg)
	if authToken == "" || ct0 == "" {
		return "", fmt.Errorf("missing X web Cookie (auth_token / ct0)")
	}
	client, err := newXHTTPClient(cfg.ProxyURL)
	if err != nil {
		return "", err
	}

	mediaEntities := make([]map[string]any, 0, len(media))
	for i, m := range media {
		if i >= 4 {
			break
		}
		mid, err := uploadXWebMedia(ctx, client, cookieHeader, ct0, m)
		if err != nil {
			return "", err
		}
		mediaEntities = append(mediaEntities, map[string]any{
			"media_id":     mid,
			"tagged_users": []string{},
		})
	}

	vars := map[string]any{
		"tweet_text": strings.TrimSpace(content),
	}
	for k, v := range xCreateTweetRelayVars {
		vars[k] = v
	}
	if len(mediaEntities) > 0 {
		vars["media"] = map[string]any{
			"media_entities":     mediaEntities,
			"possibly_sensitive": false,
		}
	}

	endpoint := strings.TrimRight(xWebAPIBase, "/") + "/graphql/" + xCreateTweetQueryID + "/CreateTweet"
	payload, _ := json.Marshal(map[string]any{
		"operationName": "CreateTweet",
		"variables":     vars,
		"queryId":       xCreateTweetQueryID,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	applyXWebHeaders(req, cookieHeader, ct0)
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16384))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("x web publish HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Data struct {
			CreateTweet struct {
				TweetResults struct {
					RestID string `json:"rest_id"`
					Result struct {
						RestID string `json:"rest_id"`
						Tweet  struct {
							RestID string `json:"rest_id"`
						} `json:"tweet"`
					} `json:"result"`
				} `json:"tweet_results"`
			} `json:"create_tweet"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode x web publish response: %w", err)
	}
	restID := parsed.Data.CreateTweet.TweetResults.RestID
	if restID == "" {
		restID = parsed.Data.CreateTweet.TweetResults.Result.RestID
	}
	if restID == "" {
		restID = parsed.Data.CreateTweet.TweetResults.Result.Tweet.RestID
	}
	if restID == "" && len(parsed.Errors) > 0 {
		return "", fmt.Errorf("x web publish failed: %s", parsed.Errors[0].Message)
	}
	if restID == "" {
		return "", fmt.Errorf("x web publish succeeded without rest_id: %s", strings.TrimSpace(string(body)))
	}
	return "https://x.com/i/web/status/" + restID, nil
}
