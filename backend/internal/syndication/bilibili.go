package syndication

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
)

var biliAPIBase = "https://api.bilibili.com"

const biliUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"

func parseCookieMap(raw string) map[string]string {
	m := make(map[string]string)
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(part[:eq])
		v := strings.TrimSpace(part[eq+1:])
		if k != "" {
			m[k] = v
		}
	}
	return m
}

func resolveBilibiliAuth(cfg store.BilibiliSyndicationConfig) (cookieHeader string, sessdata string, biliJct string) {
	cookies := parseCookieMap(cfg.Cookie)
	sessdata = strings.TrimSpace(cfg.Sessdata)
	if sessdata == "" {
		sessdata = cookies["SESSDATA"]
	}
	biliJct = strings.TrimSpace(cfg.BiliJct)
	if biliJct == "" {
		biliJct = cookies["bili_jct"]
	}
	if sessdata != "" {
		cookies["SESSDATA"] = sessdata
	}
	if biliJct != "" {
		cookies["bili_jct"] = biliJct
	}
	if strings.TrimSpace(cfg.Cookie) != "" {
		parts := make([]string, 0, len(cookies))
		for k, v := range cookies {
			parts = append(parts, k+"="+v)
		}
		cookieHeader = strings.Join(parts, "; ")
	} else {
		var parts []string
		if sessdata != "" {
			parts = append(parts, "SESSDATA="+sessdata)
		}
		if biliJct != "" {
			parts = append(parts, "bili_jct="+biliJct)
		}
		cookieHeader = strings.Join(parts, "; ")
	}
	return cookieHeader, sessdata, biliJct
}

func hasBilibiliCredentials(cfg store.BilibiliSyndicationConfig) bool {
	_, sessdata, biliJct := resolveBilibiliAuth(cfg)
	return sessdata != "" && biliJct != ""
}

func VerifyBilibili(ctx context.Context, cfg store.BilibiliSyndicationConfig) (string, error) {
	cookieHeader, sessdata, biliJct := resolveBilibiliAuth(cfg)
	if sessdata == "" || biliJct == "" {
		return "", fmt.Errorf("missing Bilibili SESSDATA or bili_jct")
	}

	endpoint := strings.TrimRight(biliAPIBase, "/") + "/x/web-interface/nav"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Cookie", cookieHeader)
	req.Header.Set("Referer", "https://www.bilibili.com/")
	req.Header.Set("User-Agent", biliUserAgent)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("bilibili nav HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			IsLogin bool   `json:"isLogin"`
			Mid     int64  `json:"mid"`
			Uname   string `json:"uname"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode bilibili nav response: %w", err)
	}
	if parsed.Code != 0 || !parsed.Data.IsLogin {
		return "", fmt.Errorf("bilibili not logged in (code=%d, msg=%s)", parsed.Code, parsed.Message)
	}
	return fmt.Sprintf("%s (mid=%d)", parsed.Data.Uname, parsed.Data.Mid), nil
}

func PublishBilibili(ctx context.Context, cfg store.BilibiliSyndicationConfig, content string) (string, error) {
	cookieHeader, sessdata, biliJct := resolveBilibiliAuth(cfg)
	if sessdata == "" || biliJct == "" {
		return "", fmt.Errorf("missing Bilibili SESSDATA or bili_jct")
	}

	endpoint := fmt.Sprintf("%s/x/dynamic/feed/create/dyn?csrf=%s", strings.TrimRight(biliAPIBase, "/"), url.QueryEscape(biliJct))
	payloadObj := map[string]any{
		"dyn_req": map[string]any{
			"content": map[string]any{
				"contents": []map[string]any{
					{
						"raw_text": strings.TrimSpace(content),
						"type":     1,
						"biz_id":   "",
					},
				},
			},
			"scene": 1,
			"meta": map[string]any{
				"app_meta": map[string]any{
					"from":     "create.dynamic.web",
					"mobi_app": "web",
				},
			},
		},
	}
	payload, err := json.Marshal(payloadObj)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Cookie", cookieHeader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Referer", "https://t.bilibili.com/")
	req.Header.Set("Origin", "https://t.bilibili.com")
	req.Header.Set("User-Agent", biliUserAgent)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("bilibili publish HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var parsed struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			DynIDStr     string `json:"dyn_id_str"`
			DynamicIDStr string `json:"dynamic_id_str"`
			DynID        int64  `json:"dyn_id"`
			DynamicID    int64  `json:"dynamic_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("decode bilibili publish response: %w", err)
	}
	if parsed.Code != 0 {
		return "", fmt.Errorf("bilibili error %d: %s", parsed.Code, parsed.Message)
	}

	dynID := parsed.Data.DynIDStr
	if dynID == "" {
		dynID = parsed.Data.DynamicIDStr
	}
	if dynID == "" && parsed.Data.DynID > 0 {
		dynID = fmt.Sprintf("%d", parsed.Data.DynID)
	}
	if dynID == "" && parsed.Data.DynamicID > 0 {
		dynID = fmt.Sprintf("%d", parsed.Data.DynamicID)
	}
	if dynID == "" {
		return "https://t.bilibili.com/", nil
	}
	return "https://t.bilibili.com/" + dynID, nil
}
