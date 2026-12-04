package siwx

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

// FetchChatName 从解密后的 contact 库读取群名。
// 群名与配置解耦：群改名后这里能拿到最新值。
func FetchChatName(account, chat string) (string, error) {
	if account == "" || chat == "" {
		return "", errors.New("账号或群为空")
	}
	// 群 ID 由微信生成，正常只含字母数字和 @；挡住引号避免拼接出坏 SQL。
	if strings.ContainsAny(chat, "'\"\\") {
		return "", fmt.Errorf("非法群 ID: %s", chat)
	}

	baseURL := strings.TrimRight(envOr("SIWX_BASE_URL", defaultBaseURL), "/")
	client := &http.Client{Timeout: 15 * time.Second}
	var overview overviewResponse
	if err := getJSON(client, baseURL+"/api/settings/overview", &overview); err != nil {
		return "", fmt.Errorf("读取解密输出目录失败: %w", err)
	}
	outputRoot, err := resolveOutputRoot(overview.OutputRoot)
	if err != nil {
		return "", err
	}

	dbPath := filepath.Join(outputRoot, account, "contact", "contact.db")
	output, err := querySQLite(dbPath, "", fmt.Sprintf(
		"SELECT nick_name FROM contact WHERE username = '%s' LIMIT 1;", chat,
	))
	if err != nil {
		return "", fmt.Errorf("读取群名: %w", err)
	}
	name := strings.TrimSpace(output)
	if name == "" || !meaningfulName(name) {
		return "", nil
	}
	return name, nil
}
