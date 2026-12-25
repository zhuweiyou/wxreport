// Package urlfilter 维护「不应进入资源列表」的 URL 黑名单。
//
// 资源链接会被展示给群成员点击，无法直接访问的地址（微信红包、视频号头像、小程序卡片的兜底网页等）
// 只会在报告里制造死链，统一在这里按域名过滤。
package urlfilter

import (
	"net/url"
	"strings"
)

// excludedHosts 是排除域名注册表：host（小写、精确匹配）→ 需要排除的路径前缀列表。
//
//   - 列表为空（nil）：整个域名的所有 URL 都排除
//   - 列表非空：只排除路径以其中任一前缀开头的 URL，其余路径保留
//
// 新增规则只需在这里加一行。
var excludedHosts = map[string][]string{
	"wxapp.tenpay.com": nil,               // 微信红包：必须在微信内打开，外部访问是死链
	"wx.qlogo.cn":      nil,               // 视频号头像 CDN：带防盗链，直接打开无法访问
	"mp.weixin.qq.com": {"/mp/waerrpage"}, // 小程序卡片的兜底网页：只在微信内有效，外部访问是死链
	// 按路径前缀排除时，给对应的 host 填前缀列表，例如：
	// "example.com": {"/blocked/", "/private/"},
}

// ExcludedResourceURL 判断 raw 是否命中黑名单注册表。
func ExcludedResourceURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	prefixes, ok := excludedHosts[strings.ToLower(parsed.Hostname())]
	if !ok {
		return false
	}
	if len(prefixes) == 0 {
		return true
	}
	path := strings.ToLower(parsed.Path)
	for _, prefix := range prefixes {
		if strings.HasPrefix(path, strings.ToLower(prefix)) {
			return true
		}
	}
	return false
}
