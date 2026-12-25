// Package userguide is a business extension that serves the public user
// manual (docs center) from admin-editable configuration. It owns one
// single-row config table; content falls back to the embedded default
// manual whenever nothing has been saved yet.
package userguide

import (
	_ "embed"
	"net/url"
	"os"
	"strings"
	"time"
)

const ID = "user-guide"

const DefaultTitle = "麋鹿云接入指南"

//go:embed default.md
var defaultContent string

func DefaultContent() string { return defaultContent }

type Config struct {
	Title        string     `json:"title"`
	ContentMD    string     `json:"content_md"`
	UpdatedAt    *time.Time `json:"updated_at,omitempty"`
	IsDefault    bool       `json:"is_default"`
	ImageBaseURL string     `json:"image_base_url,omitempty"`
}

// GUIDE_IMAGE_BASE_URL is the public directory containing the screenshots.
// Only expose fixed HTTPS URLs, never credentials or signed query parameters.
func imageBaseURL() string {
	raw := strings.TrimSpace(os.Getenv("GUIDE_IMAGE_BASE_URL"))
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return ""
	}
	return strings.TrimRight(u.String(), "/")
}

// resolve applies the default-manual fallback: an untouched (or reset)
// config serves the embedded default title and content.
func resolve(title, content string, updatedAt *time.Time) Config {
	cfg := Config{Title: title, ContentMD: content, UpdatedAt: updatedAt, ImageBaseURL: imageBaseURL()}
	if title == "" && content == "" {
		cfg.UpdatedAt = nil
	}
	if cfg.Title == "" {
		cfg.Title = DefaultTitle
	}
	if cfg.ContentMD == "" {
		cfg.ContentMD = defaultContent
		cfg.IsDefault = true
	}
	return cfg
}
