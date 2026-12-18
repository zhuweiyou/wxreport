// Package pipeline 用固定顺序编排一次完整运行：刷新、导出、总结、合并、报告、长图。
package pipeline

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wxreport/internal/compress"
	"wxreport/internal/fsutil"
	"wxreport/internal/rank"
	"wxreport/internal/report"
	"wxreport/internal/shot"
	"wxreport/internal/siwx"
	reportstate "wxreport/internal/state"
)

// Options 是一次运行的输入。
type Options struct {
	Root           string
	Account        string
	Chat           string
	ChatName       string
	Start          int64
	End            int64
	NoParticipants bool
	Compress       bool
	Title          string
	Theme          string
	Location       *time.Location
	// AvatarBaseURL 非空时为每个话题生成并内嵌消息最多者的头像。
	AvatarBaseURL string
	// AvatarFallbacks 是 wxid -> 本地头像路径的兜底映射（来自 config.toml）。
	AvatarFallbacks map[string]string
	// ChromePath 是 Chrome/Chromium 可执行文件路径；空则自动查找。
	ChromePath string
}

// Result 是一次运行的产物摘要。
type Result struct {
	ReportPath   string
	ImagePath    string
	MessageTotal int
	Participants int
	Topics       int
	Skipped      bool
}

// Steps 是需要外部副作用的步骤：SIWX 刷新/导出、群名、模型总结、截图。
type Steps interface {
	Refresh(ctx context.Context, account string) error
	Export(ctx context.Context, account, chat string, start, end int64, out string) (siwx.ExportStats, error)
	ChatName(ctx context.Context, account, chat string) (string, error)
	Summarize(ctx context.Context, plan *reportstate.Plan) (*reportstate.Update, error)
	Shot(ctx context.Context, opts shot.Options) (shot.Result, error)
}

// Run 按固定顺序执行完整流程；任一步失败立即返回。
func Run(ctx context.Context, opts Options, steps Steps, stdout io.Writer) (Result, error) {
	if opts.Root == "" {
		return Result{}, errors.New("root 不能为空")
	}
	if opts.Account == "" {
		return Result{}, errors.New("缺少账号：请在 config.toml 的 [siwx].account 中设置")
	}
	if opts.Chat == "" {
		return Result{}, errors.New("缺少群：请在 config.toml 的 [siwx].chat 中设置")
	}
	if steps == nil {
		return Result{}, errors.New("steps 不能为空")
	}

	end := opts.End
	if end == 0 {
		end = time.Now().Unix()
	}
	start := opts.Start
	if start == 0 {
		start = end - 24*3600
	}

	dataDir := filepath.Join(opts.Root, "data")
	exportPath := filepath.Join(dataDir, "wxmsgs.json")
	planPath := filepath.Join(dataDir, "wxstate-plan.json")
	updatePath := filepath.Join(dataDir, "wxstate-update.json")
	statePath := filepath.Join(dataDir, "topics.json")
	reportsDir := filepath.Join(dataDir, "reports")

	_, _ = fmt.Fprintln(stdout, "== 刷新 DB 缓存 ==")
	if err := steps.Refresh(ctx, opts.Account); err != nil {
		return Result{}, fmt.Errorf("refresh-db: %w", err)
	}
	// 没显式配置群名时尝试从 contact 库读最新群名；读不到就保持空，
	// 由 report.Build 回退到 state 里的旧名或群 ID，不影响主流程。
	if opts.ChatName == "" {
		if name, err := steps.ChatName(ctx, opts.Account, opts.Chat); err == nil && name != "" {
			opts.ChatName = name
		}
	}

	_, _ = fmt.Fprintln(stdout, "== 导出消息 ==")
	stats, err := steps.Export(ctx, opts.Account, opts.Chat, start, end, exportPath)
	if err != nil {
		return Result{}, fmt.Errorf("export: %w", err)
	}
	if stats.Total == 0 {
		_, _ = fmt.Fprintln(stdout, "过去 24 小时无消息，跳过本次报告。")
		return Result{Skipped: true}, nil
	}

	export, err := loadExport(exportPath)
	if err != nil {
		return Result{}, err
	}

	_, _ = fmt.Fprintln(stdout, "== 生成增量计划 ==")
	st, err := reportstate.Load(statePath)
	if err != nil {
		return Result{}, err
	}
	plan, err := reportstate.BuildPlan(st, export, 6, opts.ChatName)
	if err != nil {
		return Result{}, fmt.Errorf("state-plan: %w", err)
	}
	if err := reportstate.WritePlan(planPath, plan); err != nil {
		return Result{}, fmt.Errorf("写计划: %w", err)
	}

	_, _ = fmt.Fprintln(stdout, "== 模型总结 ==")
	update, err := steps.Summarize(ctx, plan)
	if err != nil {
		return Result{}, fmt.Errorf("总结: %w", err)
	}
	if err := fsutil.WriteJSONAtomic(updatePath, update); err != nil {
		return Result{}, fmt.Errorf("写入模型输出: %w", err)
	}

	_, _ = fmt.Fprintln(stdout, "== 合并状态 ==")
	next, warnings, err := reportstate.Apply(st, plan, update, export)
	if err != nil {
		return Result{}, fmt.Errorf("state-apply: %w", err)
	}
	for _, warning := range warnings {
		_, _ = fmt.Fprintln(stdout, "警告:", warning)
	}

	_, _ = fmt.Fprintln(stdout, "== 生成报告 ==")
	rep, warnings, err := report.Build(next, export, report.Options{
		ChatName:       opts.ChatName,
		Top:            10,
		NoParticipants: opts.NoParticipants,
		Location:       opts.Location,
		AvatarBaseURL:  opts.AvatarBaseURL,
		Account:        opts.Account,
	})
	if err != nil {
		return Result{}, fmt.Errorf("report: %w", err)
	}
	for _, warning := range warnings {
		_, _ = fmt.Fprintln(stdout, "警告:", warning)
	}
	// 报告构建成功后才提交状态，避免 report.Build 失败时把坏状态写进 topics.json。
	if err := reportstate.Save(statePath, next); err != nil {
		return Result{}, fmt.Errorf("保存状态: %w", err)
	}
	endTime := time.Unix(end, 0)
	if opts.Location != nil {
		endTime = endTime.In(opts.Location)
	}
	slug := endTime.Format("20060102150405")
	reportPath := filepath.Join(reportsDir, slug+".json")
	if err := fsutil.WriteJSONAtomic(reportPath, rep); err != nil {
		return Result{}, fmt.Errorf("写报告: %w", err)
	}
	printRanking(stdout, rep)

	return render(ctx, opts, &rep, slug, reportPath, export.Total, export.Participants, steps, stdout)
}

// RenderFromReport 读取已存档的报告 JSON，重新渲染 HTML/长图；
// 跳过刷新、导出、总结与状态合并，用于修复历史报告或重发生成长图。
func RenderFromReport(ctx context.Context, opts Options, reportPath string, steps Steps, stdout io.Writer) (Result, error) {
	if opts.Root == "" {
		return Result{}, errors.New("root 不能为空")
	}
	if steps == nil {
		return Result{}, errors.New("steps 不能为空")
	}
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		return Result{}, fmt.Errorf("读取报告: %w", err)
	}
	var rep report.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		return Result{}, fmt.Errorf("解析报告 %s: %w", filepath.Base(reportPath), err)
	}
	slug := strings.TrimSuffix(filepath.Base(reportPath), filepath.Ext(reportPath))
	_, _ = fmt.Fprintf(stdout, "== 从存档重建：%s ==\n", slug)
	return render(ctx, opts, &rep, slug, reportPath, rep.MessageTotal, rep.ParticipantTotal, steps, stdout)
}

// render 是报告之后的公共链路：补头像、渲染 HTML、截图、压缩，输出本地长图。
func render(
	ctx context.Context, opts Options, rep *report.Report,
	slug, reportPath string, messageTotal, participants int,
	steps Steps, stdout io.Writer,
) (Result, error) {
	dataDir := filepath.Join(opts.Root, "data")
	reportsDir := filepath.Join(dataDir, "reports")

	_, _ = fmt.Fprintln(stdout, "== 生成长图 ==")
	fillAvatars(rep, opts)

	htmlResult, err := report.HTML(*rep, report.HTMLOptions{
		Title: opts.Title,
		Theme: opts.Theme,
	})
	if err != nil {
		return Result{}, fmt.Errorf("report html: %w", err)
	}
	// HTML 与报告 JSON 同级落盘：既避开 data URL 的约 2MB 上限，也保留失败现场。
	htmlPath := filepath.Join(reportsDir, slug+".html")
	if err := fsutil.WriteFileAtomic(htmlPath, htmlResult.HTML, 0o644); err != nil {
		return Result{}, fmt.Errorf("写报告 HTML: %w", err)
	}
	shotResult, err := steps.Shot(ctx, shot.Options{
		HTMLPath:   htmlPath,
		Slug:       slug,
		Width:      htmlResult.Width,
		Scale:      shot.DefaultScale,
		ChromePath: opts.ChromePath,
	})
	if err != nil {
		return Result{}, fmt.Errorf("shot: %w", err)
	}
	pngData := shotResult.PNG
	if opts.Compress {
		compressed, err := compress.PNG(pngData)
		switch {
		case err != nil:
			_, _ = fmt.Fprintf(stdout, "压缩失败，使用原图：%v\n", err)
		case len(compressed) >= len(pngData):
			_, _ = fmt.Fprintf(stdout, "压缩无收益（%d -> %d 字节），使用原图\n", len(pngData), len(compressed))
		default:
			_, _ = fmt.Fprintf(stdout, "压缩：%d -> %d 字节（-%.1f%%）\n",
				len(pngData), len(compressed), (1-float64(len(compressed))/float64(len(pngData)))*100)
			pngData = compressed
		}
	}

	imagePath := filepath.Join(dataDir, "latest-report.png")
	if err := fsutil.WriteFileAtomic(imagePath, pngData, 0o644); err != nil {
		return Result{}, fmt.Errorf("写入 PNG: %w", err)
	}
	_, _ = fmt.Fprintf(stdout, "已生成 %s（%d×%d，报告 %s，%d KB）\n",
		imagePath, shotResult.Width, shotResult.Height, shotResult.Slug, len(pngData)/1024)

	return Result{
		ReportPath:   reportPath,
		ImagePath:    imagePath,
		MessageTotal: messageTotal,
		Participants: participants,
		Topics:       len(rep.Topics),
	}, nil
}

// fillAvatars 把头像内嵌成 data URI。wxid 直接来自报告 JSON 的 avatar_wxid 字段。
func fillAvatars(rep *report.Report, opts Options) {
	if opts.AvatarBaseURL == "" {
		return
	}
	fallbacks := opts.AvatarFallbacks
	cache := make(map[string]string)
	fetch := func(wxid string) string {
		if wxid == "" {
			return ""
		}
		if uri, ok := cache[wxid]; ok {
			return uri
		}
		data, err := siwx.FetchAvatar(opts.Account, wxid)
		if err != nil {
			if fallback, ok := loadAvatarFallback(fallbacks, opts.Root, wxid); ok {
				data = fallback
			} else {
				cache[wxid] = ""
				return ""
			}
		}
		uri := "data:" + imageMIME(data) + ";base64," + base64.StdEncoding.EncodeToString(data)
		cache[wxid] = uri
		return uri
	}
	for i := range rep.Topics {
		topic := &rep.Topics[i]
		topic.AvatarData = fetch(topic.AvatarWxid)
		for j := range topic.Participants {
			participant := &topic.Participants[j]
			participant.AvatarData = fetch(participant.AvatarWxid)
		}
	}
}

func loadAvatarFallback(mapping map[string]string, baseDir, wxid string) ([]byte, bool) {
	path := strings.TrimSpace(mapping[wxid])
	if path == "" {
		return nil, false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	return data, true
}

func loadExport(path string) (*rank.Export, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取消息导出: %w", err)
	}
	var export rank.Export
	if err := json.Unmarshal(raw, &export); err != nil {
		return nil, fmt.Errorf("解析消息导出 %s: %w", filepath.Base(path), err)
	}
	return &export, nil
}

// imageMIME 按文件头判断图片类型。SIWX 返回的 Content-Type 不可靠
// （透明 PNG 常被标成 image/jpeg），data URI 必须用真实类型。
func imageMIME(data []byte) string {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "image/jpeg"
	case bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")):
		return "image/gif"
	case len(data) >= 12 && bytes.HasPrefix(data, []byte("RIFF")) && string(data[8:12]) == "WEBP":
		return "image/webp"
	default:
		return "image/jpeg"
	}
}

func printRanking(w io.Writer, rep report.Report) {
	_, _ = fmt.Fprintln(w, "话题排序（话轮模型：0.45×有效参与人数 + 0.40×文字话轮 + 0.15×密集度）：")
	for _, topic := range rep.Topics {
		_, _ = fmt.Fprintf(w, "%2d. %.4f  消息 %4d  人数 %3d  %s\n",
			topic.Rank, topic.Score, topic.MessageCount, len(topic.Participants), topic.Title)
	}
	_, _ = fmt.Fprintf(w, "共 %d 个话题，保留 %d 个。\n", rep.TopicTotal, rep.TopicTotal)
}
