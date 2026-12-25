package textutil

import "testing"

func TestMeaningful(t *testing.T) {
	cases := []struct {
		name string
		text string
		want bool
	}{
		{"空字符串", "", false},
		{"空白", "   \n\t", false},
		{"零宽字符", "\u200B\u200C\u200D", false},
		{"组合标记", "\u0301\u0302", false},
		{"韩文填充符", "\u115F\u1160\u3164\uFFA0", false},
		{"盲文空白", "\u2800", false},
		{"正常昵称", "张三", true},
		{"夹在填充符中的昵称", "\u2800张三\u2800", true},
		{"emoji", "🐟", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Meaningful(tc.text); got != tc.want {
				t.Errorf("Meaningful(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

func TestIsBlankFiller(t *testing.T) {
	for _, r := range []rune{0x2800, 0x3164, 0xFFA0, 0x115F, 0x1160} {
		if !IsBlankFiller(r) {
			t.Errorf("IsBlankFiller(%U) = false, want true", r)
		}
	}
	if IsBlankFiller('张') || IsBlankFiller(' ') {
		t.Error("普通字符不应算填充符")
	}
}

func TestIsCombining(t *testing.T) {
	if !IsCombining('\u0301') {
		t.Error("组合重音应算组合标记")
	}
	if IsCombining('张') {
		t.Error("汉字不应算组合标记")
	}
}
