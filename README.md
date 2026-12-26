# wxreport

读取微信群最近 24 小时的消息，调用 OpenAI 兼容接口归纳成 **TOP10 话题**，生成 JSON 报告存档和手机长图。

## 运行时依赖

- **SIWX**：<https://github.com/ImUpXuu/SIWX>。负责微信 4.x 本地数据库的发现和解密，本机运行并提供 HTTP API。
  - 下载：从 [SIWX Releases](https://github.com/ImUpXuu/SIWX/releases) 获取对应平台版本：
    - Windows：`stories-in-wx-v*-windows-x64.exe`
    - macOS：`stories-in-wx-v*-macos.dmg`
  - 启动后按 Web 控制台引导完成：选择账号 → 提取密钥并解密；运行期间保持微信登录。
  - 本项目通过本机 HTTP API 访问 SIWX，默认 `http://127.0.0.1:8787`（可用 `config.toml` 的 `[siwx].base_url` 修改）。消息内容会发送到你在 `config.toml` 中配置的模型接口用于总结。
- **Chrome/Chromium**：生成长图用，未安装时长图步骤会报错（JSON 报告仍会生成）。可用 `config.toml` 的 `[report].chrome_path` 指定路径。
- **SQLite**：已内置纯 Go 驱动，无需安装 `sqlite3` 命令。

## 快速开始

1. 从 [Releases](https://github.com/zhuweiyou/wxreport/releases) 下载对应平台的 `wxreport_<version>_<os>_<arch>` 可执行文件（Windows 带 `.exe` 后缀），以及单独的 `config.example.toml`，放到独立目录。
2. 把 `config.example.toml` 复制为 `config.toml` 并编辑，至少填写：

```toml
[siwx]
account = "wxid_xxxxxxxxxxxx"
chat = "12345678901@chatroom"
chat_name = "群名"

[openai]
base_url = "https://api.openai.com/v1"
api_key = "sk-xxxxxxxx"
model = "gpt-6"
```

3. 启动 SIWX，保持微信登录，并确认解密缓存可读。
4. 在该目录运行：

```bash
./wxreport          # 常驻，按 config.toml 的 [report].cron 定时执行
./wxreport --once   # 立即执行一次后退出
```

5. 结果：

```
data/reports/<YYYYMMDDHHMMSS>.json 每轮报告存档（结构化 JSON）
data/latest-report.png             最近一次长图
```

程序在哪个目录启动，就读取该目录的 `config.toml`，并把 `data/` 写在该目录。从源码运行时，复制 `config.example.toml` 为 `config.toml` 即可。

## 配置

所有配置都在**启动目录**的 `config.toml`（参考 `config.example.toml`）。

| 配置项 | 说明 |
| --- | --- |
| `[siwx].account` | 微信账号 wxid，必填 |
| `[siwx].chat` | 群 username（`xxx@chatroom`），必填 |
| `[siwx].chat_name` | 群名，用于报告标题 |
| `[siwx].base_url` | SIWX API 地址，默认 `http://127.0.0.1:8787` |
| `[siwx].output_root` | SIWX 未返回解密输出目录时的兜底路径 |
| `[openai].base_url` | OpenAI 兼容接口地址；留空使用 OpenAI 官方地址 |
| `[openai].api_key` | 接口密钥，必填 |
| `[openai].model` | 模型名，必填 |
| `[report].cron` | 定时计划，默认 `0 0 0,4,8,12,16,20 * * *`（6 段，含秒） |
| `[report].timezone` | 时区（daemon 计划与报告时间）；未配置或读取失败时使用 UTC+8 |
| `[report].participants` | 是否输出每话题参与者名单，默认 `true` |
| `[report].compress` | 是否压缩长图，默认 `true`；失败或压不小则保留原图 |
| `[report].title` | 长图顶部标题；默认使用报告标题（即「群名」24 小时话题 TOP10） |
| `[report].theme` | 报告主题，默认 `moments`（朋友圈风格）；可选 `minimal`（简约风格） |
| `[report].chrome_path` | Chrome/Chromium 路径，不设则自动查找 |
| `[avatar_fallbacks]` | wxid → 本地头像图片路径的对象映射；SIWX 头像接口失败时兜底（相对路径按 config.toml 所在目录解析） |

## 行为说明

- 每轮处理当前时间往前 24 小时的滚动窗口；0 条消息则跳过本轮，不写状态、不生成报告。
- 严格 24 小时窗口：报告中的话题、摘要、统计、资源都只来自当前 24 小时；`data/topics.json` 也只保留窗口内数据，窗口外内容每轮淘汰。
- 报告保留 TOP10 话题，包含摘要、点评、参与者、资源链接。
- 长图默认做 256 色本地压缩，纯 Go、无网络、无 native 依赖；压缩失败或没有收益时使用原图。
- 任一步失败都会立即停止本轮，不删除 `data/topics.json` 或已生成的报告；常驻模式下一轮 cron 会照常执行。
- 常驻模式同一时间只运行一轮，每轮最长 10 分钟。

## 后台运行

### macOS（launchd）

把下面的 plist 保存到 `~/Library/LaunchAgents/com.example.wxreport.plist`，把路径换成实际目录（label 可自定义）：

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.example.wxreport</string>
    <key>ProgramArguments</key>
    <array>
        <string>/path/to/wxreport</string>
    </array>
    <key>WorkingDirectory</key>
    <string>/path/to</string>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>ProcessType</key>
    <string>Background</string>
    <key>StandardOutPath</key>
    <string>/path/to/logs/launchd.out.log</string>
    <key>StandardErrorPath</key>
    <string>/path/to/logs/launchd.err.log</string>
</dict>
</plist>
```

```bash
mkdir -p logs
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.example.wxreport.plist   # 首次加载
launchctl kickstart -k gui/$(id -u)/com.example.wxreport                               # 重启（改完 config.toml 后执行）
```

配置只在启动时读取，**修改 `config.toml` 后需要重启后台进程**（`launchctl kickstart -k ...`）才会生效。

### 通用 / 临时运行（nohup）

```bash
mkdir -p logs
nohup ./wxreport >> logs/wxreport.log 2>&1 &
```

### Windows（cmd）

```cmd
start /b "" cmd /c ".\wxreport.exe >> logs\wxreport.log 2>&1"
```

## 开发

项目结构、内部流程、增量状态、排序模型、测试和发布流程见 [AGENTS.md](AGENTS.md)。
