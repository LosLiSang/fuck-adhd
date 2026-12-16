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

func hasXCredentials(cfg store.XSyndicationConfig) bool {
	return strings.TrimSpace(cfg.APIKey) != "" &&
		strings.TrimSpace(cfg.APISecret) != "" &&
		strings.TrimSpace(cfg.AccessToken) != "" &&
		strings.TrimSpace(cfg.AccessSecret) != ""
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
	if !hasXCredentials(cfg) {
		return "", fmt.Errorf("missing X OAuth 1.0a credentials (apiKey/apiSecret/accessToken/accessSecret)")
	}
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

func PublishX(ctx context.Context, cfg store.XSyndicationConfig, content string) (string, error) {
	return PublishXWithMedia(ctx, cfg, content, nil)
}

func PublishXWithMedia(ctx context.Context, cfg store.XSyndicationConfig, content string, media []LocalMedia) (string, error) {
	if !hasXCredentials(cfg) {
		return "", fmt.Errorf("missing X OAuth 1.0a credentials")
	}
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
