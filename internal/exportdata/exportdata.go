// Package exportdata 定义 data/wxmsgs.json 的数据契约。
//
// siwx 导出时写入、rank 读取并计算话轮，两边共用同一份结构，
// 避免字段漂移（加字段时只改一边导致静默丢数据）。
package exportdata

// Message 是导出文件里的一条消息。Index 从 1 开始，供话题聚类引用。
type Message struct {
	Index     int    `json:"i"`
	MID       string `json:"mid"`
	TS        int64  `json:"ts"`
	Sender    string `json:"sender"`
	Wxid      string `json:"wxid,omitempty"`
	Kind      string `json:"kind"`
	Text      string `json:"text,omitempty"`
	Link      string `json:"link,omitempty"`
	LinkTitle string `json:"link_title,omitempty"`
}

// Export 是 data/wxmsgs.json 的顶层结构。
type Export struct {
	Chat         string    `json:"chat"`
	Start        int64     `json:"start"`
	End          int64     `json:"end"`
	Total        int       `json:"total"`
	Participants int       `json:"participants"`
	Messages     []Message `json:"messages"`
}
