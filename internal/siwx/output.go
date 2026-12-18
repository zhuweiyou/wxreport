package siwx

import (
	"errors"
	"strings"
)

// resolveOutputRoot 优先使用 SIWX API 返回的目录，其次 config.toml 的 [siwx].output_root。
func resolveOutputRoot(apiValue string) (string, error) {
	if root := strings.TrimSpace(apiValue); root != "" {
		return root, nil
	}
	if root := strings.TrimSpace(configuredOutputRoot); root != "" {
		return root, nil
	}
	return "", errors.New("SIWX 未返回解密输出目录，请在 config.toml 的 [siwx].output_root 中设置")
}
