package urlfilter

import "testing"

func TestExcludedResourceURL(t *testing.T) {
	cases := []struct {
		name string
		url  string
		want bool
	}{
		{
			name: "微信红包",
			url:  "https://wxapp.tenpay.com/mmpayhb/wxhb_personalreceive?sendid=1&sign=x",
			want: true,
		},
		{
			name: "视频号头像",
			url:  "https://wx.qlogo.cn/finderhead/ver_1/10vCETM5a5aDdNUaEC4okTgkMFZA1sRSTDJcekUnWJfwf8KI7fev5ibas4W9df721jy64CUAqcqib19y5b0DW8cXQzcNwOzmibs6clkkia24z5ticnlU5zdUVOqlMaS3TGiaCm/0",
			want: true,
		},
		{
			name: "视频号头像整个域名都排除",
			url:  "https://wx.qlogo.cn/mmhead/abc/132",
			want: true,
		},
		{
			name: "域名大小写不敏感",
			url:  "https://WX.QLOGO.CN/finderhead/ver_1/abc/0",
			want: true,
		},
		{
			name: "整域名规则覆盖所有路径",
			url:  "https://wxapp.tenpay.com/other/path",
			want: true,
		},
		{
			name: "小程序卡片的兜底网页按路径前缀排除",
			url:  "https://mp.weixin.qq.com/mp/waerrpage?appid=wx0000000000000000&type=upgrade&upgradetype=3#wechat_redirect",
			want: true,
		},
		{
			name: "小程序卡片的兜底网页路径大小写不敏感",
			url:  "https://mp.weixin.qq.com/MP/WAERRPAGE?appid=wx0000000000000000",
			want: true,
		},
		{
			name: "普通文章链接",
			url:  "https://mp.weixin.qq.com/s?__biz=1",
			want: false,
		},
		{
			name: "非法 URL",
			url:  "://bad",
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExcludedResourceURL(tc.url); got != tc.want {
				t.Errorf("ExcludedResourceURL(%q) = %v, want %v", tc.url, got, tc.want)
			}
		})
	}
}

// 验证按路径前缀排除的预留能力：列入前缀的路径排除，其余路径放行。
func TestExcludedResourceURLPathPrefix(t *testing.T) {
	excludedHosts["example.com"] = []string{"/blocked/"}
	defer delete(excludedHosts, "example.com")

	if !ExcludedResourceURL("https://example.com/blocked/page?x=1") {
		t.Error("命中前缀的路径应该被排除")
	}
	if ExcludedResourceURL("https://example.com/allowed/page") {
		t.Error("未命中前缀的路径不应被排除")
	}
}
