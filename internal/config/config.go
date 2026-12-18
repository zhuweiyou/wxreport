// Package config 读取项目根目录的 config.toml。
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	DefaultBaseURL = "http://127.0.0.1:8787"
	DefaultCron    = "0 0 0,4,8,12,16,20 * * *"
)

type Config struct {
	SIWX            SIWXConfig        `toml:"siwx"`
	OpenAI          OpenAIConfig      `toml:"openai"`
	Report          ReportConfig      `toml:"report"`
	AvatarFallbacks map[string]string `toml:"avatar_fallbacks"`
}

type SIWXConfig struct {
	Account    string `toml:"account"`
	Chat       string `toml:"chat"`
	ChatName   string `toml:"chat_name"`
	BaseURL    string `toml:"base_url"`
	OutputRoot string `toml:"output_root"`
}

type OpenAIConfig struct {
	BaseURL string `toml:"base_url"`
	APIKey  string `toml:"api_key"`
	Model   string `toml:"model"`
}

type ReportConfig struct {
	Timezone     string `toml:"timezone"`
	Cron         string `toml:"cron"`
	Title        string `toml:"title"`
	Theme        string `toml:"theme"`
	Participants bool   `toml:"participants"`
	Compress     bool   `toml:"compress"`
	ChromePath   string `toml:"chrome_path"`
}

func Default() Config {
	return Config{
		SIWX:   SIWXConfig{BaseURL: DefaultBaseURL},
		Report: ReportConfig{Cron: DefaultCron, Theme: "moments", Participants: true, Compress: true},
	}
}

// Load 读取 root/config.toml；没有该文件时返回默认配置。
func Load(root string) (Config, error) {
	cfg := Default()
	path := filepath.Join(root, "config.toml")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	} else if err != nil {
		return Config{}, err
	}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return Config{}, fmt.Errorf("解析 config.toml: %w", err)
	}
	if strings.TrimSpace(cfg.SIWX.BaseURL) == "" {
		cfg.SIWX.BaseURL = DefaultBaseURL
	}
	if strings.TrimSpace(cfg.Report.Cron) == "" {
		cfg.Report.Cron = DefaultCron
	}
	if strings.TrimSpace(cfg.Report.Theme) == "" {
		cfg.Report.Theme = "moments"
	}
	return cfg, nil
}
