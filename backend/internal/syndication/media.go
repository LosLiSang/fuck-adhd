package syndication

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type LocalMedia struct {
	Filename    string
	ContentType string
	Data        []byte
	Width       int
	Height      int
}

var uploadImgRe = regexp.MustCompile(`!\[[^\]]*\]\(/api/uploads/([a-zA-Z0-9._-]+)\)`)
var multiBlankLinesRe = regexp.MustCompile(`\n{3,}`)

func extractMemoMedia(content, uploadsDir string) (string, []LocalMedia) {
	matches := uploadImgRe.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return strings.TrimSpace(content), nil
	}

	var media []LocalMedia
	seen := make(map[string]bool)
	for _, m := range matches {
		if len(media) >= 4 {
			break
		}
		if len(m) < 2 {
			continue
		}
		filename := m[1]
		if filename == "" || strings.Contains(filename, "..") || filepath.Base(filename) != filename {
			continue
		}
		if seen[filename] {
			continue
		}
		seen[filename] = true

		if strings.TrimSpace(uploadsDir) == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(uploadsDir, filename))
		if err != nil || len(data) == 0 {
			continue
		}
		mimeType := http.DetectContentType(data)
		w, h := 0, 0
		if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
			w, h = cfg.Width, cfg.Height
		}
		media = append(media, LocalMedia{
			Filename:    filename,
			ContentType: mimeType,
			Data:        data,
			Width:       w,
			Height:      h,
		})
	}

	cleaned := uploadImgRe.ReplaceAllString(content, "")
	cleaned = multiBlankLinesRe.ReplaceAllString(cleaned, "\n\n")
	cleaned = strings.TrimSpace(cleaned)
	return cleaned, media
}
