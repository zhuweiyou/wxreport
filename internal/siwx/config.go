package siwx

import "strings"

var (
	configuredBaseURL    string
	configuredOutputRoot string
)

// Configure 设置 SIWX 接口地址与解密输出目录兜底（来自 config.toml）。
func Configure(baseURL, outputRoot string) {
	configuredBaseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	configuredOutputRoot = strings.TrimSpace(outputRoot)
}

// BaseURL 返回 SIWX 本地接口地址，未配置时使用默认地址。
func BaseURL() string {
	if configuredBaseURL != "" {
		return configuredBaseURL
	}
	return defaultBaseURL
}
