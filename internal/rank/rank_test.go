package rank

import (
	"math"
	"testing"
)

// testExport 构造 3 个话题共 30 条消息：
//  1. 刷屏话题（1-12）：甲连发 10 条，乙接 2 条
//  2. 广泛话题（13-27）：5 个人各连发 3 条
//  3. 小话题（28-30）：3 个人各 1 条
func testExport() *Export {
	var messages []Message
	add := func(sender string, startTS int64, count int, gap int64) {
		for i := 0; i < count; i++ {
			messages = append(messages, Message{
				Index:  len(messages) + 1,
				TS:     startTS + int64(i)*gap,
				Sender: sender,
				Kind:   "text",
				Text:   "内容",
			})
		}
	}

	// 刷屏话题：甲连发 10 条，乙接 2 条。
	add("甲", 0, 10, 60)
	add("乙", 600, 2, 60)

	// 广泛话题：5 个人各连发 3 条。
	ts := int64(1000)
	for _, name := range []string{"甲", "乙", "丙", "丁", "戊"} {
		add(name, ts, 3, 60)
		ts += 180
	}

	// 小话题：3 个人各 1 条。
	ts = 3000
	for _, name := range []string{"甲", "乙", "丙"} {
		add(name, ts, 1, 0)
		ts += 60
	}

	return &Export{
		Chat:         "test@chatroom",
		Start:        0,
		End:          4000,
		Total:        len(messages),
		Participants: 5,
		Messages:     messages,
	}
}

func TestScoreOrdersTopicsByTurns(t *testing.T) {
	inputs := []InputTopic{
		{ID: "spam", Title: "刷屏话题", MessageIndices: []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}},
		{ID: "broad", Title: "广泛话题", MessageIndices: []int{13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27}},
		{ID: "small", Title: "小话题", MessageIndices: []int{28, 29, 30}},
	}
	scored, warnings, err := Score(inputs, testExport())
	if err != nil {
		t.Fatalf("Score: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v, want none", warnings)
	}

	wantOrder := []string{"广泛话题", "小话题", "刷屏话题"}
	for i, want := range wantOrder {
		if scored[i].Title != want {
			t.Errorf("scored[%d] = %q, want %q (score %.4f)", i, scored[i].Title, want, scored[i].Score)
		}
	}
	if !(scored[0].Score > scored[1].Score && scored[1].Score > scored[2].Score) {
		t.Errorf("scores not descending: %.4f %.4f %.4f", scored[0].Score, scored[1].Score, scored[2].Score)
	}

	broad := scored[0]
	if broad.Turns != 5 || math.Abs(broad.Effective-5) > 1e-9 || broad.Messages != 15 {
		t.Errorf("broad metrics = turns %d effective %.4f messages %d, want 5/5/15",
			broad.Turns, broad.Effective, broad.Messages)
	}
	// 消息数相同按昵称字典序：丁、丙、乙、戊、甲。
	if len(broad.Participants) != 5 || broad.Participants[0].Name != "丁" ||
		broad.Participants[0].Count != 3 || broad.Participants[0].Turns != 1 {
		t.Errorf("broad participants = %+v", broad.Participants)
	}

	spam := scored[2]
	if spam.Turns != 2 || math.Abs(spam.Effective-2) > 1e-9 {
		t.Errorf("spam metrics = turns %d effective %.4f, want 2/2", spam.Turns, spam.Effective)
	}
	if len(spam.Participants) != 2 || spam.Participants[0].Name != "甲" ||
		spam.Participants[0].Count != 10 || spam.Participants[1].Name != "乙" {
		t.Errorf("spam participants = %+v", spam.Participants)
	}
}

func TestScoreWarnsOnDuplicateAndUnknownRefs(t *testing.T) {
	export := &Export{
		Total:        2,
		Participants: 2,
		Messages: []Message{
			{Index: 1, TS: 0, Sender: "甲", Text: "a"},
			{Index: 2, TS: 60, Sender: "乙", Text: "b"},
		},
	}
	scored, warnings, err := Score([]InputTopic{
		{ID: "t1", Title: "话题一", MessageIndices: []int{1}},
		{ID: "t2", Title: "话题二", MessageIndices: []int{1, 2, 99}},
	}, export)
	if err != nil {
		t.Fatalf("Score: %v", err)
	}
	if len(warnings) != 2 {
		t.Errorf("warnings = %v, want 2", warnings)
	}
	if scored[1].Messages != 1 {
		t.Errorf("话题二 messages = %d, want 1", scored[1].Messages)
	}
}

func TestScoreRequiresMessages(t *testing.T) {
	if _, _, err := Score([]InputTopic{{ID: "t", Title: "话题", MessageIndices: []int{1}}}, nil); err == nil {
		t.Fatal("expected error for nil export")
	}
	if _, _, err := Score([]InputTopic{{ID: "t", Title: "话题", MessageIndices: []int{1}}}, &Export{}); err == nil {
		t.Fatal("expected error for empty export")
	}
}

func TestScoreRejectsTopicWithoutMessages(t *testing.T) {
	export := &Export{
		Total:    1,
		Messages: []Message{{Index: 1, TS: 0, Sender: "甲", Text: "a"}},
	}
	if _, _, err := Score([]InputTopic{{ID: "t", Title: "空话题"}}, export); err == nil {
		t.Fatal("expected error for topic without messages")
	}
}

func TestComputeMetricsTurns(t *testing.T) {
	messages := []Message{
		{Index: 1, TS: 0, Sender: "甲", Text: "a"},
		{Index: 2, TS: 1200, Sender: "甲", Text: "b"}, // 恰好 20 分钟，仍算同一话轮
		{Index: 3, TS: 2401, Sender: "甲", Text: ""},  // 间隔 1201 秒，新话轮，无文字
		{Index: 4, TS: 2500, Sender: "乙", Text: "c"}, // 新话轮，距上一话轮 99 秒
	}
	m := computeTopicMetrics([][]Message{messages})[0]
	if m.turns != 3 {
		t.Errorf("turns = %d, want 3", m.turns)
	}
	if m.textTurns != 2 {
		t.Errorf("textTurns = %d, want 2", m.textTurns)
	}
	if m.denseTurns != 1 {
		t.Errorf("denseTurns = %d, want 1", m.denseTurns)
	}
	if math.Abs(m.effective-1.8) > 1e-9 {
		t.Errorf("effective = %.4f, want 1.8", m.effective)
	}
	if len(m.participants) != 2 || m.participants[0].Name != "甲" || m.participants[0].Count != 3 {
		t.Errorf("participants = %+v", m.participants)
	}
}

func TestComputeTopicMetricsBreaksTurnsAcrossTopics(t *testing.T) {
	topicA := []Message{
		{Index: 1, TS: 0, Sender: "甲", Text: "a1"},
		{Index: 3, TS: 120, Sender: "甲", Text: "a2"},
	}
	topicB := []Message{
		{Index: 2, TS: 60, Sender: "乙", Text: "b1"},
	}
	metrics := computeTopicMetrics([][]Message{topicA, topicB})
	if metrics[0].turns != 2 {
		t.Errorf("topic A turns = %d, want 2 (topic B interrupted)", metrics[0].turns)
	}
	if metrics[1].turns != 1 {
		t.Errorf("topic B turns = %d, want 1", metrics[1].turns)
	}
}
