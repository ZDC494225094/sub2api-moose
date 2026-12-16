package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

const sidebarLayoutKey = "sidebar_layout_v1"

type SidebarLayouts struct {
	Admin *SidebarLayout `json:"admin,omitempty"`
	User  *SidebarLayout `json:"user,omitempty"`
}

type SidebarLayout struct {
	Groups []SidebarGroup `json:"groups"`
	Items  []SidebarItem  `json:"items"`
}

type SidebarGroup struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type SidebarItem struct {
	Path   string `json:"path"`
	Group  string `json:"group"`
	Hidden bool   `json:"hidden"`
}

var ErrInvalidSidebarLayout = errors.New("invalid sidebar layout")

func (s *SettingService) SidebarLayouts(ctx context.Context) (SidebarLayouts, error) {
	raw, err := s.settingRepo.GetValue(ctx, sidebarLayoutKey)
	if errors.Is(err, ErrSettingNotFound) {
		return SidebarLayouts{}, nil
	}
	if err != nil {
		return SidebarLayouts{}, err
	}
	var layouts SidebarLayouts
	if err := json.Unmarshal([]byte(raw), &layouts); err != nil {
		return SidebarLayouts{}, err
	}
	return layouts, nil
}

func (s *SettingService) SaveSidebarLayouts(ctx context.Context, layouts SidebarLayouts) error {
	for _, layout := range []*SidebarLayout{layouts.Admin, layouts.User} {
		if layout == nil {
			continue
		}
		if len(layout.Groups) > 64 || len(layout.Items) > 512 {
			return ErrInvalidSidebarLayout
		}
		groups := map[string]bool{"": true}
		for _, group := range layout.Groups {
			if groups[group.ID] || len(group.ID) > 128 || strings.TrimSpace(group.Title) == "" || utf8.RuneCountInString(group.Title) > 40 {
				return ErrInvalidSidebarLayout
			}
			groups[group.ID] = true
		}
		paths := make(map[string]bool)
		for _, item := range layout.Items {
			if !strings.HasPrefix(item.Path, "/") || len(item.Path) > 256 || paths[item.Path] || !groups[item.Group] {
				return ErrInvalidSidebarLayout
			}
			paths[item.Path] = true
		}
	}
	data, err := json.Marshal(layouts)
	if err != nil {
		return err
	}
	if len(data) > 128<<10 {
		return ErrInvalidSidebarLayout
	}
	return s.settingRepo.Set(ctx, sidebarLayoutKey, string(data))
}
