package core

// 儿童绘本模式（Android / TV 内核）
// ---------------------------------------------------------------------------
// 与桌面端 internal/app 的 kidmode.go 对应：孩子只能看家长"关注"或"收藏"的
// 视频。内核这一层负责：按设置裁剪频道、提供收藏频道、过滤搜索结果、校验 PIN。
// UI 层（tv/android）读同样的设置来收拢界面并弹 PIN。

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"douyin/internal/dy"
)

func normalizeKidPIN(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	v := b.String()
	if len(v) > 6 {
		v = v[:6]
	}
	return v
}

func validKidPIN(pin string) bool {
	return len(pin) >= 4 && len(pin) <= 6 && normalizeKidPIN(pin) == pin
}

func hashKidPIN(pin string) string {
	if pin == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(pin))
	return hex.EncodeToString(sum[:])
}

// kidOn 报告儿童模式是否生效（必须有 PIN 才生效）。
func kidOn(s Settings) bool { return s.KidMode && s.KidPIN != "" }

// kidCheckPIN 校验 PIN。
func kidCheckPIN(s Settings, pin string) bool {
	return s.KidPIN != "" && hashKidPIN(normalizeKidPIN(pin)) == s.KidPIN
}

// kidChannels 按儿童模式裁剪频道：只留 关注 + 收藏 + 历史 + 本地，
// 去掉 推荐 和 直播。
func kidChannels(all []ChannelTab, s Settings) []ChannelTab {
	if !kidOn(s) {
		return all
	}
	var out []ChannelTab
	for _, c := range all {
		switch c.ID {
		case "follow", "collect", "history", "local":
			out = append(out, c)
		}
	}
	return out
}

// kidFilterAuthors 包装一个视频列表：只放行白名单作者的非直播/非广告视频，
// 整页都被过滤掉时继续读下一页，避免空页被当成列表结束。
// 搜索用它过滤结果；抖音"关注"流也用它——抖音的关注流会混进推荐视频，
// 只有作者仍在家长关注/收藏里的才放行。
func kidFilterAuthors(src dy.Pager[dy.Video], allowed map[string]bool) dy.Pager[dy.Video] {
	return func() ([]dy.Video, error) {
		for {
			vs, err := src()
			if err != nil || len(vs) == 0 {
				return nil, err
			}
			out := make([]dy.Video, 0, len(vs))
			for _, v := range vs {
				if v.Live != nil || v.Ad {
					continue
				}
				if allowed[v.AuthorID] || allowed[v.AuthorUID] {
					out = append(out, v)
				}
			}
			if len(out) > 0 {
				return out, nil
			}
		}
	}
}
