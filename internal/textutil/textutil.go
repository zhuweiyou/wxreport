// Package textutil 提供昵称文本的可见性判断。
//
// 微信昵称常被写成空白、零宽字符或填充符，siwx 解析昵称和 report
// 提取头像首字都需要识别这些字符，统一放在这里避免两份字符表漂移。
package textutil

import "unicode"

// IsBlankFiller 是昵称里常见的不可见占位字符（盲文空白、韩文填充符等）。
func IsBlankFiller(r rune) bool {
	switch r {
	case 0x2800, 0x3164, 0xFFA0, 0x115F, 0x1160:
		return true
	}
	return false
}

// IsCombining 判断组合标记，用于保持 emoji/字素簇不被截坏。
func IsCombining(r rune) bool {
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || unicode.Is(unicode.Mc, r)
}

// IsInvisible 判断单个字符是否不可见：
// 空白、控制符、零宽/格式字符、组合标记和常见空白填充字符。
func IsInvisible(r rune) bool {
	if unicode.IsSpace(r) || unicode.IsControl(r) {
		return true
	}
	if unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Mn, r) {
		return true
	}
	return IsBlankFiller(r)
}

// Meaningful 判断 s 是否至少包含一个可见字符。
func Meaningful(s string) bool {
	for _, r := range s {
		if !IsInvisible(r) {
			return true
		}
	}
	return false
}
