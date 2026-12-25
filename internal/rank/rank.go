// Package rank orders report topics by a deterministic engagement score.
//
// 话轮：同一人在同一话题内连续消息算一个话轮；同一人两条消息间隔 >20 分钟、
// 或中间切到别的话题，则拆开；换人立即新话轮。
//
//	N_eff = 1 / Σ(p_i²)              p_i 是第 i 个参与者的话轮占比
//	θ     = 带文字话轮 / 总话轮
//	μ     = 密集话轮 / 总话轮（相邻话轮间隔 ≤ 5 分钟）
//	分数  = 0.45 × (N_eff / ΣN_eff) + 0.40 × θ × (话轮数 / Σ话轮数) + 0.15 × μ
package rank

import (
	"sort"
	"strings"

	"wxreport/internal/exportdata"
)

const (
	turnGapSeconds  = 20 * 60 // 同一人连续消息超过 20 分钟算新话轮
	denseGapSeconds = 5 * 60  // 相邻话轮间隔不超过 5 分钟算密集讨论
)

// Message 是导出文件里的一条消息（契约定义见 exportdata）。
type Message = exportdata.Message

// Export 是 wxreport export 的完整 JSON（契约定义见 exportdata）。
type Export = exportdata.Export

// Participant 是「参与者：」行里的一个昵称。
type Participant struct {
	Name  string
	Count int // 消息数（用于展示）
	Turns int // 话轮数（用于计算有效参与人数）
}

type metrics struct {
	participants []Participant
	turns        int
	textTurns    int
	denseTurns   int
	effective    float64
}

// computeTopicMetrics 用消息明细为每个话题计算话轮指标。
func computeTopicMetrics(topics [][]Message) []metrics {
	type item struct {
		message Message
		topic   int
	}
	type turn struct {
		topic   int
		sender  string
		startTS int64
		endTS   int64
		hasText bool
	}

	var all []item
	for topic, messages := range topics {
		for _, message := range messages {
			all = append(all, item{message: message, topic: topic})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].message.TS == all[j].message.TS {
			return all[i].message.Index < all[j].message.Index
		}
		return all[i].message.TS < all[j].message.TS
	})

	turns := make([]turn, 0, len(all))
	for _, entry := range all {
		hasText := strings.TrimSpace(entry.message.Text) != "" || strings.TrimSpace(entry.message.LinkTitle) != ""
		last := len(turns) - 1
		if last >= 0 &&
			turns[last].topic == entry.topic &&
			turns[last].sender == entry.message.Sender &&
			entry.message.TS-turns[last].endTS <= turnGapSeconds {
			turns[last].endTS = entry.message.TS
			turns[last].hasText = turns[last].hasText || hasText
			continue
		}
		turns = append(turns, turn{
			topic:   entry.topic,
			sender:  entry.message.Sender,
			startTS: entry.message.TS,
			endTS:   entry.message.TS,
			hasText: hasText,
		})
	}

	messageCounts := make([]map[string]int, len(topics))
	turnCounts := make([]map[string]int, len(topics))
	textTurns := make([]int, len(topics))
	denseTurns := make([]int, len(topics))
	lastTurnEnd := make([]int64, len(topics))
	hasTurn := make([]bool, len(topics))
	for i := range topics {
		messageCounts[i] = make(map[string]int)
		turnCounts[i] = make(map[string]int)
		for _, message := range topics[i] {
			messageCounts[i][message.Sender]++
		}
	}
	for _, item := range turns {
		turnCounts[item.topic][item.sender]++
		if item.hasText {
			textTurns[item.topic]++
		}
		if hasTurn[item.topic] && item.startTS-lastTurnEnd[item.topic] <= denseGapSeconds {
			denseTurns[item.topic]++
		}
		lastTurnEnd[item.topic] = item.endTS
		hasTurn[item.topic] = true
	}

	result := make([]metrics, len(topics))
	for i := range topics {
		participants := make([]Participant, 0, len(messageCounts[i]))
		for name, count := range messageCounts[i] {
			participants = append(participants, Participant{Name: name, Count: count, Turns: turnCounts[i][name]})
		}
		sort.Slice(participants, func(a, b int) bool {
			if participants[a].Count != participants[b].Count {
				return participants[a].Count > participants[b].Count
			}
			return participants[a].Name < participants[b].Name
		})

		totalTurns := 0
		for _, count := range turnCounts[i] {
			totalTurns += count
		}
		effective := 0.0
		if totalTurns > 0 {
			sumSquares := 0.0
			for _, count := range turnCounts[i] {
				share := float64(count) / float64(totalTurns)
				sumSquares += share * share
			}
			if sumSquares > 0 {
				effective = 1 / sumSquares
			}
		}

		result[i] = metrics{
			participants: participants,
			turns:        totalTurns,
			textTurns:    textTurns[i],
			denseTurns:   denseTurns[i],
			effective:    effective,
		}
	}
	return result
}
