package siwx

import (
	"encoding/json"
	"html"
	"net/url"
	"regexp"
	"strings"
)

var urlPattern = regexp.MustCompile(`https?://[^\s<>"']+`)

type linkCard struct {
	Title string `json:"title"`
	Desc  string `json:"desc"`
	URL   string `json:"url"`
}

func decodeLink(raw json.RawMessage) linkCard {
	var card linkCard
	if len(raw) > 0 && string(raw) != "null" {
		_ = json.Unmarshal(raw, &card)
	}
	return card
}

var senderPrefixPattern = regexp.MustCompile(`^[^\s:：]{1,40}[:：]\s*`)
var bracketTitlePattern = regexp.MustCompile(`【([^】]{1,80})】`)

// cleanTitleText 去掉发送者前缀、[链接] 标记和 URL，压缩空白并限长。
func cleanTitleText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if !strings.HasPrefix(strings.ToLower(text), "http") {
		if loc := senderPrefixPattern.FindStringIndex(text); loc != nil && loc[0] == 0 && loc[1] < len(text) {
			text = strings.TrimSpace(text[loc[1]:])
		}
	}
	text = strings.TrimSpace(strings.TrimPrefix(text, "[链接]"))
	// 分享文案常见「…看看【标题】…」，优先取书名号内标题
	if match := bracketTitlePattern.FindStringSubmatch(text); len(match) == 2 {
		if inner := strings.TrimSpace(match[1]); inner != "" {
			text = inner
		}
	}
	text = urlPattern.ReplaceAllString(text, " ")
	text = strings.Join(strings.Fields(text), " ")
	text = strings.Trim(text, " -—|:：")
	const maxRunes = 60
	if runes := []rune(text); len(runes) > maxRunes {
		text = string(runes[:maxRunes])
	}
	return strings.TrimSpace(text)
}

func resourceTitle(message chatMessage, card linkCard) string {
	title := strings.TrimSpace(card.Title)
	if title == "" {
		title = cleanTitleText(message.Text)
	}
	if title == "" {
		title = cleanTitleText(card.Desc)
	}
	if title == "" && len(message.Channels) > 0 && string(message.Channels) != "null" {
		var value any
		if json.Unmarshal(message.Channels, &value) == nil {
			title = firstString(value, "title", "desc", "nickname")
		}
	}
	if title == "" {
		for _, raw := range messageURLs(message, card) {
			if host := urlHost(raw); host != "" {
				title = host
				break
			}
		}
	}
	if title == "" {
		title = "资源"
	}
	return strings.Join(strings.Fields(title), " ")
}

func messageURLs(message chatMessage, card linkCard) []string {
	candidates := make([]string, 0)
	if card.URL != "" {
		candidates = append(candidates, card.URL)
	} else if card.Desc != "" {
		candidates = append(candidates, extractURLs(card.Desc)...)
	}
	candidates = append(candidates, extractURLs(message.Text)...)
	if len(message.Channels) > 0 && string(message.Channels) != "null" {
		var value any
		if json.Unmarshal(message.Channels, &value) == nil {
			candidates = append(candidates, collectURLs(value)...)
		}
	}
	return candidates
}

func extractURLs(text string) []string {
	return urlPattern.FindAllString(html.UnescapeString(text), -1)
}

func collectURLs(value any) []string {
	switch typed := value.(type) {
	case string:
		return extractURLs(typed)
	case []any:
		var urls []string
		for _, item := range typed {
			urls = append(urls, collectURLs(item)...)
		}
		return urls
	case map[string]any:
		var urls []string
		for _, item := range typed {
			urls = append(urls, collectURLs(item)...)
		}
		return urls
	default:
		return nil
	}
}

func firstString(value any, keys ...string) string {
	switch typed := value.(type) {
	case map[string]any:
		for _, key := range keys {
			if text, ok := typed[key].(string); ok && strings.TrimSpace(text) != "" {
				return text
			}
		}
		for _, item := range typed {
			if text := firstString(item, keys...); text != "" {
				return text
			}
		}
	case []any:
		for _, item := range typed {
			if text := firstString(item, keys...); text != "" {
				return text
			}
		}
	}
	return ""
}

func cleanURL(raw string) string {
	value := strings.TrimSpace(html.UnescapeString(raw))
	value = strings.TrimRight(value, ".,;，。、）)]}】》\"'")
	if !strings.HasPrefix(value, "http") {
		return ""
	}
	return value
}

func urlHost(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return parsed.Host
}

// isExcludedResourceURL 判断 URL 是否属于不应进入资源列表的系统消息（当前：微信红包）。
func isExcludedResourceURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	path := strings.ToLower(parsed.Path)
	return host == "wxapp.tenpay.com" && strings.HasPrefix(path, "/mmpayhb/wxhb_personalreceive")
}
