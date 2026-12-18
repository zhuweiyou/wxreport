package summarize

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	reportstate "wxreport/internal/state"
)

func TestConfigFromValues(t *testing.T) {
	cfg, err := ConfigFromValues("https://example.com/v1", "key", "model")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BaseURL != "https://example.com/v1" || cfg.APIKey != "key" || cfg.Model != "model" {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	if _, err := ConfigFromValues("", "", ""); err == nil {
		t.Fatal("expected error for missing config")
	}
}

func TestSummarizeRetriesInvalidJSON(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		content := "这不是 JSON"
		if calls > 1 {
			content = "```json\n{\"assignments\":[],\"updates\":[],\"new_topics\":[],\"drop\":[]}\n```"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":      "chatcmpl-test",
			"object":  "chat.completion",
			"created": 0,
			"model":   "test",
			"choices": []map[string]any{{
				"index":         0,
				"message":       map[string]any{"role": "assistant", "content": content},
				"finish_reason": "stop",
			}},
		})
	}))
	defer server.Close()

	client := New(Config{BaseURL: server.URL + "/v1", APIKey: "test", Model: "test"})
	update, err := client.Summarize(context.Background(), &reportstate.Plan{})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
	if update == nil || len(update.NewTopics) != 0 {
		t.Fatalf("unexpected update: %+v", update)
	}
}

func TestNormalizeMissingResourceRefs(t *testing.T) {
	update := &reportstate.Update{
		Updates: []reportstate.TopicUpdate{{
			ID:      "t1",
			Summary: "摘要正文",
		}},
		NewTopics: []reportstate.NewTopic{{
			TempID:    "n1",
			Summary:   "已有引用 [[res:1]]",
			Resources: []reportstate.Resource{{Title: "资源一", URL: "https://example.com/a"}},
		}},
	}
	plan := &reportstate.Plan{Topics: []reportstate.PlanTopic{{
		ID:        "t1",
		Resources: []reportstate.Resource{{Title: "资源一", URL: "https://example.com/a"}},
	}}}
	normalizeMissingResourceRefs(plan, update)
	if len(update.Updates[0].Resources) != 1 {
		t.Errorf("resources should fall back from plan: %+v", update.Updates[0].Resources)
	}
	if !strings.Contains(update.Updates[0].Summary, "[[res:1]]") {
		t.Errorf("summary = %q, want appended ref", update.Updates[0].Summary)
	}
	if update.NewTopics[0].Summary != "已有引用 [[res:1]]" {
		t.Errorf("existing ref should not change: %q", update.NewTopics[0].Summary)
	}
}
