package syndication

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/LosLiSang/fuck-adhd/backend/internal/store"
)

var ValidPlatforms = map[string]bool{
	"x":        true,
	"bilibili": true,
	"netease":  true,
}

var bridgeClient = &http.Client{Timeout: 15 * time.Second}

type bridgeResponse struct {
	Ok    bool   `json:"ok"`
	URL   string `json:"url"`
	Error string `json:"error"`
}

type platformMeta struct {
	Enabled   bool
	DryRun    bool
	BridgeURL string
	Token     string
}

func getPlatformMeta(cfg store.SyndicationConfig, platform string) platformMeta {
	switch platform {
	case "x":
		return platformMeta{
			Enabled:   cfg.X.Enabled,
			DryRun:    cfg.X.DryRun,
			BridgeURL: cfg.X.BridgeURL,
			Token:     cfg.X.Token,
		}
	case "bilibili":
		return platformMeta{
			Enabled:   cfg.Bilibili.Enabled,
			DryRun:    cfg.Bilibili.DryRun,
			BridgeURL: cfg.Bilibili.BridgeURL,
			Token:     cfg.Bilibili.Token,
		}
	case "netease":
		return platformMeta{
			Enabled:   cfg.Netease.Enabled,
			DryRun:    cfg.Netease.DryRun,
			BridgeURL: cfg.Netease.BridgeURL,
			Token:     cfg.Netease.Token,
		}
	default:
		return platformMeta{}
	}
}

func VerifyPlatform(ctx context.Context, cfg store.SyndicationConfig, platform string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "x":
		return VerifyX(ctx, cfg.X)
	case "bilibili":
		return VerifyBilibili(ctx, cfg.Bilibili)
	case "netease":
		return VerifyNetease(ctx, cfg.Netease)
	default:
		return "", fmt.Errorf("unsupported platform: %s", platform)
	}
}

func TestPublishPlatform(ctx context.Context, cfg store.SyndicationConfig, platform, text string) (string, string, string) {
	p := strings.ToLower(strings.TrimSpace(platform))
	if !ValidPlatforms[p] {
		return "failed", "", fmt.Sprintf("unsupported platform: %s", platform)
	}
	return dispatchContentWithMedia(ctx, cfg, p, time.Now().UnixMilli(), text, nil)
}

func SyndicateMemo(ctx context.Context, st *store.Store, memo *store.Memo, platforms []string) ([]store.Syndication, error) {
	cfg, err := st.GetSyndicationConfig()
	if err != nil {
		return nil, err
	}

	uploadsDir := filepath.Join(filepath.Dir(st.DBPath()), "uploads")
	cleanText, media := extractMemoMedia(memo.Content, uploadsDir)

	seen := make(map[string]bool)
	results := make([]store.Syndication, 0, len(platforms))

	for _, rawP := range platforms {
		p := strings.ToLower(strings.TrimSpace(rawP))
		if !ValidPlatforms[p] || seen[p] {
			continue
		}
		seen[p] = true

		status, remoteURL, errMsg := dispatchContentWithMedia(ctx, cfg, p, memo.ID, cleanText, media)
		syn, err := st.UpsertSyndication(memo.ID, p, status, remoteURL, errMsg)
		if err != nil {
			return nil, err
		}
		results = append(results, *syn)
	}
	return results, nil
}

func dispatchContentWithMedia(ctx context.Context, cfg store.SyndicationConfig, p string, memoID int64, content string, media []LocalMedia) (string, string, string) {
	meta := getPlatformMeta(cfg, p)
	bridgeURL := strings.TrimSpace(meta.BridgeURL)

	if bridgeURL != "" {
		return callBridge(ctx, bridgeURL, meta.Token, p, memoID, content, media)
	}

	if meta.DryRun {
		mockURL := fmt.Sprintf("https://example.invalid/%s/mock/%d", p, memoID)
		if len(media) > 0 {
			log.Printf("[fuck-adhd][POSSE][DryRun] platform=%s memo=%d images=%d content=%q", p, memoID, len(media), content)
		} else {
			log.Printf("[fuck-adhd][POSSE][DryRun] platform=%s memo=%d content=%q", p, memoID, content)
		}
		return "mock_published", mockURL, ""
	}

	if !meta.Enabled {
		return "not_configured", "", "请先在 /admin 管理后台启用平台并配置凭据，或开启 DryRun 模拟"
	}

	var (
		remoteURL string
		err       error
	)
	switch p {
	case "x":
		if !hasXCredentials(cfg.X) {
			return "not_configured", "", "缺少 X 凭据 (Cookie auth_token/ct0 或 OAuth 1.0a 四件套)"
		}
		remoteURL, err = PublishXWithMedia(ctx, cfg.X, content, media)
	case "bilibili":
		if !hasBilibiliCredentials(cfg.Bilibili) {
			return "not_configured", "", "缺少 Bilibili Cookie (SESSDATA / bili_jct)"
		}
		remoteURL, err = PublishBilibiliWithMedia(ctx, cfg.Bilibili, content, media)
	case "netease":
		if !hasNeteaseCredentials(cfg.Netease) {
			return "not_configured", "", "缺少网易云音乐 Cookie (MUSIC_U / __csrf)"
		}
		remoteURL, err = PublishNetease(ctx, cfg.Netease, content)
	default:
		return "failed", "", fmt.Sprintf("unsupported platform: %s", p)
	}

	if err != nil {
		if p == "x" && IsXAutomatedBlock(err) {
			intentURL := BuildXIntentURL(content)
			reason := "X 触发反自动化限制 (226)"
			if strings.Contains(err.Error(), "(344)") || strings.Contains(strings.ToLower(err.Error()), "daily limit") {
				reason = "X 提示今日发推频率受限 (344)"
			}
			hint := reason + "，已生成官方预填链接，可点开手动发布"
			if len(media) > 0 {
				hint += "（含图片请手动粘贴或选图）"
			}
			log.Printf("[fuck-adhd][POSSE][Intent] platform=x memo=%d images=%d reason=%q fallback=web_intent", memoID, len(media), reason)
			return "manual_intent", intentURL, hint
		}
		log.Printf("[fuck-adhd][POSSE][Error] platform=%s memo=%d err=%v", p, memoID, err)
		return "failed", "", err.Error()
	}
	log.Printf("[fuck-adhd][POSSE][Published] platform=%s memo=%d url=%s", p, memoID, remoteURL)
	return "published", remoteURL, ""
}

func callBridge(ctx context.Context, bridgeURL, token, platform string, memoID int64, content string, media []LocalMedia) (string, string, string) {
	bodyObj := map[string]any{
		"platform":  platform,
		"memoId":    memoID,
		"content":   content,
		"createdAt": time.Now().UnixMilli(),
	}
	if len(media) > 0 {
		imgs := make([]map[string]any, 0, len(media))
		for _, m := range media {
			imgs = append(imgs, map[string]any{
				"filename":    m.Filename,
				"contentType": m.ContentType,
				"base64":      base64.StdEncoding.EncodeToString(m.Data),
			})
		}
		bodyObj["images"] = imgs
	}
	payload, _ := json.Marshal(bodyObj)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bridgeURL, bytes.NewReader(payload))
	if err != nil {
		return "failed", "", err.Error()
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if tok := strings.TrimSpace(token); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := bridgeClient.Do(req)
	if err != nil {
		return "failed", "", err.Error()
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var parsed bridgeResponse
	_ = json.Unmarshal(body, &parsed)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 || (len(body) > 0 && !parsed.Ok && parsed.Error != "") {
		errMsg := parsed.Error
		if errMsg == "" {
			errMsg = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		}
		return "failed", "", errMsg
	}
	return "published", parsed.URL, ""
}
