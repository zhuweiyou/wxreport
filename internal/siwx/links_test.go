package siwx

import "testing"

func TestResourceTitleFromText(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"【低收入情侣约会-哔哩哔哩】 https://bili2233.cn/VqNEf5m", "低收入情侣约会-哔哩哔哩"},
		{"7.61 复制打开抖音，看看【苍蝇搓手的作品】鹅不会做？ N@W.Mw :2pm u https://v.douyin.com/x/", "苍蝇搓手的作品"},
		{"[链接] 抖音视频解析成功 - A、武天赐", "抖音视频解析成功 - A、武天赐"},
		{"lb123zaihu:\n可以打开之后 右上角浏览器打开\n就可以在浏览器收藏起来了。\nhttps://t.hclhcl.com/external/store-search", "可以打开之后 右上角浏览器打开 就可以在浏览器收藏起来了。"},
		{"https://v.douyin.com/Sx28SC8mt2o/", "v.douyin.com"},
	}
	for _, tc := range cases {
		got := resourceTitle(chatMessage{Text: tc.text}, linkCard{})
		if got != tc.want {
			t.Errorf("resourceTitle(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestResourceTitlePrefersCardTitle(t *testing.T) {
	got := resourceTitle(chatMessage{Text: "随便一段\nhttps://example.com/a"}, linkCard{Title: "卡片标题"})
	if got != "卡片标题" {
		t.Errorf("got %q", got)
	}
}

func TestResourceTitleFallbackHost(t *testing.T) {
	got := resourceTitle(chatMessage{Text: "看 https://www.smzdm.com/p/1"}, linkCard{})
	// 文本里没有可用标题时退回 host
	if got == "" || got == "资源" {
		t.Errorf("got %q, want host fallback", got)
	}
}

func TestIsExcludedResourceURL(t *testing.T) {
	if !isExcludedResourceURL("https://wxapp.tenpay.com/mmpayhb/wxhb_personalreceive?sendid=1&sign=x") {
		t.Error("微信红包链接应该被排除")
	}
	if isExcludedResourceURL("https://mp.weixin.qq.com/s?__biz=1") {
		t.Error("普通文章链接不应被排除")
	}
}
