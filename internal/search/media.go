package search

import (
	"regexp"
	"strings"
)

var mediaTokenPattern = regexp.MustCompile(`(?i)(https?://[^\s<>"']+\.(?:png|jpe?g|gif|webp|mp4|mov|m4v|webm)(?:\?[^\s<>"']*)?|data:(?:image|video)/[a-z0-9.+-]+;base64,[A-Za-z0-9+/=_-]+)`)

func NormalizeMedia(items []MediaResult) []MediaResult {
	out := make([]MediaResult, 0, len(items))
	for _, item := range items {
		item.Title = strings.TrimSpace(item.Title)
		item.MediaURL = strings.TrimSpace(item.MediaURL)
		item.Base64Data = strings.TrimSpace(item.Base64Data)
		item.SourceURL = strings.TrimSpace(item.SourceURL)
		item.MIMEType = strings.TrimSpace(item.MIMEType)
		if item.Kind != MediaImage && item.Kind != MediaVideo {
			continue
		}
		if item.MediaURL == "" && item.Base64Data == "" {
			continue
		}
		if item.ID == "" {
			item.ID = stableID(string(item.Kind), item.Title, item.SourceURL, item.MediaURL, item.Base64Data)
		}
		if item.Title == "" {
			item.Title = string(item.Kind)
		}
		out = append(out, item)
	}
	return out
}

func ExtractMedia(text, title, sourceURL, citationID string) []MediaResult {
	matches := mediaTokenPattern.FindAllString(text, -1)
	items := make([]MediaResult, 0, len(matches))
	for _, raw := range matches {
		token := strings.TrimRight(strings.TrimSpace(raw), ".,;)")
		if token == "" {
			continue
		}
		kind := mediaKindForToken(token)
		if kind == "" {
			continue
		}
		item := MediaResult{
			Kind:       kind,
			Title:      title,
			SourceURL:  sourceURL,
			CitationID: citationID,
		}
		if strings.HasPrefix(strings.ToLower(token), "data:") {
			item.Base64Data = token
			item.MIMEType = mimeTypeForDataURL(token)
		} else {
			item.MediaURL = token
		}
		items = append(items, item)
	}
	return NormalizeMedia(items)
}

func mediaKindForToken(token string) MediaKind {
	lower := strings.ToLower(token)
	switch {
	case strings.HasPrefix(lower, "data:image/"):
		return MediaImage
	case strings.HasPrefix(lower, "data:video/"):
		return MediaVideo
	case strings.Contains(lower, ".png"), strings.Contains(lower, ".jpg"), strings.Contains(lower, ".jpeg"), strings.Contains(lower, ".gif"), strings.Contains(lower, ".webp"):
		return MediaImage
	case strings.Contains(lower, ".mp4"), strings.Contains(lower, ".mov"), strings.Contains(lower, ".m4v"), strings.Contains(lower, ".webm"):
		return MediaVideo
	default:
		return ""
	}
}

func mimeTypeForDataURL(token string) string {
	if !strings.HasPrefix(strings.ToLower(token), "data:") {
		return ""
	}
	header, _, ok := strings.Cut(token, ",")
	if !ok {
		return ""
	}
	mimeType := strings.TrimPrefix(header, "data:")
	mimeType, _, _ = strings.Cut(mimeType, ";")
	return mimeType
}
