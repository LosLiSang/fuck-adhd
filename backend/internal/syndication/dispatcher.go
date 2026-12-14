package syndication

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/LosLiSang/focus-note/backend/internal/store"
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

func platformConfig(cfg store.SyndicationConfig, platform string) store.PlatformSyndicationConfig {
	switch platform {
	case "x":
		return cfg.X
	case "bilibili":
		return cfg.Bilibili
	case "netease":
		return cfg.Netease
	default:
		return store.PlatformSyndicationConfig{}
	}
}

func SyndicateMemo(ctx context.Context, st *store.Store, memo *store.Memo, platforms []string) ([]store.Syndication, error) {
	cfg, err := st.GetSyndicationConfig()
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	results := make([]store.Syndication, 0, len(platforms))

	for _, rawP := range platforms {
		p := strings.ToLower(strings.TrimSpace(rawP))
		if !ValidPlatforms[p] || seen[p] {
			continue
		}
		seen[p] = true

		pc := platformConfig(cfg, p)
		bridgeURL := strings.TrimSpace(pc.BridgeURL)

		if bridgeURL != "" {
			status, remoteURL, errMsg := callBridge(ctx, bridgeURL, pc.Token, p, memo)
			syn, err := st.UpsertSyndication(memo.ID, p, status, remoteURL, errMsg)
			if err != nil {
				return nil, err
			}
			results = append(results, *syn)
			continue
		}

		if pc.DryRun || !pc.Enabled {
			if pc.DryRun {
				mockURL := fmt.Sprintf("https://example.invalid/%s/mock/%d", p, memo.ID)
				log.Printf("[FocusNote][POSSE][DryRun] platform=%s memo=%d content=%q", p, memo.ID, memo.Content)
				syn, err := st.UpsertSyndication(memo.ID, p, "mock_published", mockURL, "")
				if err != nil {
					return nil, err
				}
				results = append(results, *syn)
			} else {
				syn, err := st.UpsertSyndication(memo.ID, p, "not_configured", "", "请先在 设置 -> 社交分发 中填写 Bridge URL 或开启本地模拟")
				if err != nil {
					return nil, err
				}
				results = append(results, *syn)
			}
		}
	}
	return results, nil
}

func callBridge(ctx context.Context, bridgeURL, token, platform string, memo *store.Memo) (string, string, string) {
	payload, _ := json.Marshal(map[string]any{
		"platform":  platform,
		"memoId":    memo.ID,
		"content":   memo.Content,
		"createdAt": memo.CreatedAt,
	})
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
