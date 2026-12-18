package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SIWX.BaseURL != DefaultBaseURL || cfg.Report.Cron != DefaultCron {
		t.Fatalf("defaults = %+v", cfg)
	}
	if !cfg.Report.Participants || !cfg.Report.Compress || cfg.Report.Theme != "moments" {
		t.Fatalf("report defaults = %+v", cfg.Report)
	}
}

func TestLoadTOML(t *testing.T) {
	dir := t.TempDir()
	body := `
[siwx]
account = "wxid_test"
chat = "123@chatroom"
chat_name = "测试群"
base_url = "http://127.0.0.1:9999"
output_root = "/tmp/out"

[openai]
base_url = "https://example.com/v1"
api_key = "sk-test"
model = "test-model"

[report]
timezone = "Asia/Shanghai"
participants = false
compress = false
title = "自定义标题"
theme = "minimal"
chrome_path = "/usr/bin/chrome"

[avatar_fallbacks]
wxid_test = "data/avatar-fallbacks/wxid_test.jpg"
`
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SIWX.Account != "wxid_test" || cfg.SIWX.BaseURL != "http://127.0.0.1:9999" || cfg.SIWX.OutputRoot != "/tmp/out" {
		t.Fatalf("siwx = %+v", cfg.SIWX)
	}
	if cfg.OpenAI.APIKey != "sk-test" || cfg.OpenAI.Model != "test-model" {
		t.Fatalf("openai = %+v", cfg.OpenAI)
	}
	if cfg.Report.Timezone != "Asia/Shanghai" || cfg.Report.Participants || cfg.Report.Compress {
		t.Fatalf("report = %+v", cfg.Report)
	}
	if cfg.Report.Title != "自定义标题" || cfg.Report.Theme != "minimal" || cfg.Report.ChromePath != "/usr/bin/chrome" {
		t.Fatalf("report = %+v", cfg.Report)
	}
	if cfg.AvatarFallbacks["wxid_test"] != "data/avatar-fallbacks/wxid_test.jpg" {
		t.Fatalf("avatar fallbacks = %+v", cfg.AvatarFallbacks)
	}
}

func TestLoadInvalidTOML(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("not = [valid"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("expected error for invalid config.toml")
	}
}
