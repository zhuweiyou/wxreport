// wxreport 生成微信群 24h 话题报告。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/robfig/cron/v3"

	"wxreport/internal/config"
	"wxreport/internal/pipeline"
	"wxreport/internal/shot"
	"wxreport/internal/siwx"
	reportstate "wxreport/internal/state"
	"wxreport/internal/summarize"
)

const usageText = `wxreport

用法:
  wxreport                       常驻运行，按 config.toml 的 cron 定时执行
  wxreport --once                立即执行一次后退出
  wxreport --from-report <json>  用已存档的报告 JSON 重建 HTML/长图，跳过刷新、导出与总结

配置:
  当前目录的 config.toml`

func main() {
	os.Exit(runMain(os.Args[1:], os.Stdout, os.Stderr))
}

func runMain(args []string, stdout, stderr io.Writer) int {
	root, err := os.Getwd()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "错误:", err)
		return 1
	}
	cfg, err := config.Load(root)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "错误:", err)
		return 1
	}
	siwx.Configure(cfg.SIWX.BaseURL, cfg.SIWX.OutputRoot)

	flags := flag.NewFlagSet("wxreport", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stdout, usageText)
	}
	once := flags.Bool("once", false, "立即执行一次后退出")
	fromReport := flags.String("from-report", "", "用已存档的报告 JSON 重建 HTML/长图，跳过刷新、导出与总结")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 0 {
		_, _ = fmt.Fprintf(stderr, "未知参数：%s\n", strings.Join(flags.Args(), " "))
		return 2
	}

	ctx := context.Background()
	if *fromReport != "" {
		if err := runFromReport(ctx, root, *fromReport, cfg, stdout); err != nil {
			_, _ = fmt.Fprintln(stderr, "错误:", err)
			return 1
		}
		return 0
	}
	if *once {
		if err := runOnce(ctx, root, cfg, stdout); err != nil {
			_, _ = fmt.Fprintln(stderr, "错误:", err)
			return 1
		}
		return 0
	}
	if err := runDaemon(ctx, root, cfg, stdout, stderr); err != nil {
		_, _ = fmt.Fprintln(stderr, "错误:", err)
		return 1
	}
	return 0
}

// runOnce 从配置读取全部参数，执行一次完整流程。
func runOnce(ctx context.Context, root string, cfg config.Config, stdout io.Writer) error {
	summarizeCfg, err := summarize.ConfigFromValues(cfg.OpenAI.BaseURL, cfg.OpenAI.APIKey, cfg.OpenAI.Model)
	if err != nil {
		return err
	}
	_, loc, err := loadLocation(cfg.Report.Timezone)
	if err != nil {
		return err
	}

	result, err := pipeline.Run(ctx, optionsFromConfig(root, cfg, loc), liveSteps{summarizer: summarize.New(summarizeCfg)}, stdout)
	if err != nil {
		return err
	}
	if result.Skipped {
		return nil
	}
	_, _ = fmt.Fprintf(stdout, "完成：%s\n", result.ReportPath)
	return nil
}

// runFromReport 读取已存档的报告 JSON，重建 HTML/长图，跳过总结。
func runFromReport(ctx context.Context, root, path string, cfg config.Config, stdout io.Writer) error {
	_, loc, err := loadLocation(cfg.Report.Timezone)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	result, err := pipeline.RenderFromReport(ctx, optionsFromConfig(root, cfg, loc), path, liveSteps{}, stdout)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "完成：%s\n", result.ImagePath)
	return nil
}

// runDaemon 常驻运行，按 config.toml 的 [report].cron 定时执行 runOnce。
func runDaemon(ctx context.Context, root string, cfg config.Config, stdout, stderr io.Writer) error {
	schedule := strings.TrimSpace(cfg.Report.Cron)
	if schedule == "" {
		schedule = config.DefaultCron
	}
	timezone, loc, err := loadLocation(cfg.Report.Timezone)
	if err != nil {
		return err
	}

	logger := cron.PrintfLogger(log.New(stderr, "", log.LstdFlags))
	scheduler := newScheduler(loc, logger)
	if _, err := scheduler.AddFunc(schedule, func() {
		runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if err := runOnce(runCtx, root, cfg, stdout); err != nil {
			_, _ = fmt.Fprintf(stderr, "执行失败：%v\n", err)
		}
	}); err != nil {
		return fmt.Errorf("cron 表达式: %w", err)
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	scheduler.Start()
	_, _ = fmt.Fprintf(stdout, "daemon 已启动：时区 %s，计划 %s\n", timezone, schedule)

	<-ctx.Done()
	scheduler.Stop()
	_, _ = fmt.Fprintln(stdout, "daemon 已停止。")
	return nil
}

func optionsFromConfig(root string, cfg config.Config, loc *time.Location) pipeline.Options {
	return pipeline.Options{
		Root:            root,
		Account:         cfg.SIWX.Account,
		Chat:            cfg.SIWX.Chat,
		ChatName:        cfg.SIWX.ChatName,
		NoParticipants:  !cfg.Report.Participants,
		Compress:        cfg.Report.Compress,
		Title:           cfg.Report.Title,
		Theme:           cfg.Report.Theme,
		Location:        loc,
		AvatarBaseURL:   siwx.BaseURL(),
		AvatarFallbacks: cfg.AvatarFallbacks,
		ChromePath:      cfg.Report.ChromePath,
	}
}

// newScheduler 使用含秒的 6 段 cron 表达式（秒 分 时 日 月 周）。
func newScheduler(loc *time.Location, logger cron.Logger) *cron.Cron {
	return cron.New(
		cron.WithSeconds(),
		cron.WithLocation(loc),
		cron.WithChain(cron.SkipIfStillRunning(logger)),
		cron.WithLogger(logger),
	)
}

func loadLocation(name string) (string, *time.Location, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "UTC+8", time.FixedZone("UTC+8", 8*3600), nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return "UTC+8", time.FixedZone("UTC+8", 8*3600), nil
	}
	return name, loc, nil
}

// liveSteps 是 pipeline.Steps 的生产实现。
type liveSteps struct {
	summarizer summarize.Summarizer
}

func (s liveSteps) Refresh(ctx context.Context, account string) error {
	return siwx.Refresh(account)
}

func (s liveSteps) Export(ctx context.Context, account, chat string, start, end int64, out string) (siwx.ExportStats, error) {
	return siwx.Export(account, chat, start, end, out)
}

func (s liveSteps) ChatName(ctx context.Context, account, chat string) (string, error) {
	return siwx.FetchChatName(account, chat)
}

func (s liveSteps) Summarize(ctx context.Context, plan *reportstate.Plan) (*reportstate.Update, error) {
	return s.summarizer.Summarize(ctx, plan)
}

func (s liveSteps) Shot(ctx context.Context, opts shot.Options) (shot.Result, error) {
	return shot.Capture(ctx, opts)
}
