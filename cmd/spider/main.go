package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Dinos0717/go-shop-toolkit/internal/adapter"
	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/fetch"
	"github.com/Dinos0717/go-shop-toolkit/internal/hot"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
	"github.com/Dinos0717/go-shop-toolkit/internal/store"
)

// 版本信息由构建时通过 -ldflags 注入
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	// 支持两种调用方式：
	//   spider crawl -c config.yaml     （子命令形式）
	//   spider -c config.yaml           （兼容旧的无子命令形式）
	args := os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		switch args[0] {
		case "crawl":
			os.Args = append([]string{os.Args[0]}, args[1:]...)
		case "version":
			printVersion()
			return
		case "help":
			usage()
			return
		default:
			fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", args[0])
			usage()
			os.Exit(2)
		}
	}

	var (
		cfgPath = flag.String("c", "", "配置文件路径（默认自动查找 shein.yaml / example.yaml）")
		outDir  = flag.String("o", "", "输出目录（覆盖配置）")
		only    = flag.String("source", "", "只跑指定的数据源 name")
		noScore = flag.Bool("no-score", false, "只采集，不做爆款打分")
		showVer = flag.Bool("version", false, "显示版本信息")
	)
	flag.Usage = usage
	flag.Parse()

	if *showVer {
		printVersion()
		return
	}

	// 配置文件定位：优先用 -c 指定的；否则在几个候选位置里找。
	// 候选顺序考虑的是「双击 exe 运行」这个场景——
	// 此时工作目录是 exe 所在目录，而不是用户预期的位置。
	resolved, err := resolveConfig(*cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}

	if err := run(resolved, *outDir, *only, *noScore); err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}

// configCandidates 是配置文件的查找顺序。
// 优先 shein.yaml（已配好真实站点），再退回 example.yaml（模板）。
var configCandidates = []string{
	"configs/shein.yaml",
	"configs/example.yaml",
	"shein.yaml",
	"example.yaml",
}

// resolveConfig 定位配置文件。
//
// 查找基准按顺序尝试：
//  1. 用户 -c 指定的路径（相对当前目录或绝对路径）
//  2. 当前工作目录下的 configs/
//  3. 可执行文件所在目录下的 configs/（双击运行时的工作目录不一定是这里）
//  4. 可执行文件所在目录本身
func resolveConfig(specified string) (string, error) {
	if specified != "" {
		if _, err := os.Stat(specified); err == nil {
			return specified, nil
		}
		return "", fmt.Errorf("找不到配置文件: %s", specified)
	}

	// 候选基准目录
	bases := []string{"."}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		bases = append(bases, exeDir)

		// 从 .app bundle 内部运行时（双击 .app），可执行文件在
		// <xxx>.app/Contents/MacOS/ 下，配置在 bundle 外面。
		// 所以额外把 bundle 的上一级目录加入候选。
		if bundleRoot := appBundleRoot(exe); bundleRoot != "" {
			bases = append(bases, bundleRoot)
		}
	}

	for _, base := range bases {
		for _, c := range configCandidates {
			p := filepath.Join(base, c)
			if _, err := os.Stat(p); err == nil {
				if base != "." {
					fmt.Printf("[配置] 使用 %s\n", p)
				}
				return p, nil
			}
		}
	}

	return "", fmt.Errorf(
		"找不到配置文件。请用 -c 指定，或在以下任一位置放置配置文件：\n"+
			"  %s\n"+
			"  <程序所在目录>/configs/\n\n"+
			"示例: %s -c configs/shein.yaml",
		strings.Join(configCandidates, "\n  "),
		filepath.Base(os.Args[0]))
}

// appBundleRoot 从可执行文件路径里找出 .app bundle 的根目录。
//
// 形如 /path/Foo.app/Contents/MacOS/Foo -> /path
// 不在 bundle 内时返回空串。
func appBundleRoot(exePath string) string {
	dir := filepath.Dir(exePath) // .../Foo.app/Contents/MacOS
	if filepath.Base(dir) != "MacOS" {
		return ""
	}
	contents := filepath.Dir(dir) // .../Foo.app/Contents
	if filepath.Base(contents) != "Contents" {
		return ""
	}
	bundle := filepath.Dir(contents) // .../Foo.app
	if filepath.Ext(bundle) != ".app" {
		return ""
	}
	return filepath.Dir(bundle)
}

func printVersion() {
	fmt.Printf("服装商城爆款工具包\n")
	fmt.Printf("  版本: %s\n", version)
	fmt.Printf("  提交: %s\n", commit)
	fmt.Printf("  构建: %s\n", date)
	fmt.Printf("  Go:   %s\n", runtimeVersion())
}

func usage() {
	fmt.Fprintf(os.Stderr, `服装商城信息流采集 + 爆款检测工具包

用法:
  spider crawl -c <配置文件> [选项]     采集并生成爆款榜
  spider version                       显示版本信息
  spider help                          显示本帮助

选项:
  -c <路径>       配置文件路径（默认自动找 configs/shein.yaml，其次 configs/example.yaml）
  -o <目录>       输出目录，覆盖配置文件里的 output_dir
  -source <名称>  只跑指定的数据源
  -no-score       只采集，不做爆款打分
  -version        显示版本信息

示例:
  spider crawl -c configs/shein.yaml
  spider crawl -c configs/shein.yaml -source shein_dresses
  spider crawl -c configs/shein.yaml -o ./out

合规提示：请确认你对目标站点有采集授权，并遵守其 robots.txt 与服务条款。
`)
}

func run(cfgPath, outDir, only string, noScore bool) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return err
	}
	if outDir != "" {
		cfg.OutputDir = outDir
	} else if !filepath.IsAbs(cfg.OutputDir) {
		// 相对路径的基准：配置文件所在目录的上一级（也就是项目根目录）。
		// 这样 configs/shein.yaml 里的 "./data/shein" 会解析成 <根目录>/data/shein，
		// 而不是 <根目录>/configs/data/shein。
		// 无论从哪个工作目录运行，结果都落在同一处。
		base := outputBase(cfgPath)
		cfg.OutputDir = filepath.Join(base, cfg.OutputDir)
	}
	if !cfg.Authorized {
		fmt.Println("[提示] 配置 authorized: false —— 请确认你对目标站点有采集授权，并遵守其 robots.txt 与服务条款。")
	}
	checkConfigSanity(cfg, cfgPath)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	var all []models.Product
	for i := range cfg.Sources {
		src := &cfg.Sources[i]
		if only != "" && src.Name != only {
			continue
		}
		if src.BaseURL == "" {
			fmt.Printf("[跳过] %s 未配置 base_url\n", src.Name)
			continue
		}

		ad, err := adapter.New(src)
		if err != nil {
			return fmt.Errorf("数据源 %s: %w", src.Name, err)
		}

		fmt.Printf("[抓取] %s (%s) ...\n", src.Name, ad.Name())
		start := time.Now()
		items, err := ad.Fetch(ctx, cfg, src)
		if err != nil {
			if errors.Is(err, fetch.ErrRiskControl) {
				fmt.Printf("[风控] %s 被目标站点拦截: %v\n", src.Name, err)
				fmt.Printf("        建议: 调大 delay/delay_jitter、更换代理 IP、或换用其它区域入口(如 de./fr.)\n")
			} else {
				fmt.Printf("[警告] %s 抓取出错: %v\n", src.Name, err)
			}
		}
		fmt.Printf("[完成] %s 抓到 %d 条，耗时 %s\n", src.Name, len(items), time.Since(start).Round(time.Second))

		// 报告实际用到的入口。多入口容错时用户需要知道数据来自哪个区域，
		// 因为不同区域的数据字段可能不同（销量有无、货币单位等）。
		if eps := ad.EndpointsUsed(); len(eps) > 0 {
			hosts := make([]string, 0, len(eps))
			for _, e := range eps {
				hosts = append(hosts, hostOf(e))
			}
			if len(hosts) > 1 {
				fmt.Printf("[入口] %s 使用了多个入口: %s\n", src.Name, strings.Join(hosts, ", "))
			} else if len(hosts) == 1 {
				fmt.Printf("[入口] %s: %s\n", src.Name, hosts[0])
			}
		}
		all = append(all, items...)
	}

	if len(all) == 0 {
		return fmt.Errorf("%s", noDataHint(cfgPath, only))
	}

	// 确认有数据后再创建输出目录，避免留下空目录让人误以为跑过了
	st, err := store.New(cfg.OutputDir)
	if err != nil {
		return err
	}

	// 落盘原始数据
	rawPath, err := st.SaveJSONL("products", all)
	if err != nil {
		return err
	}
	csvPath, err := st.SaveCSV("products", all)
	if err != nil {
		return err
	}
	fmt.Printf("\n[原始数据] %s\n[原始数据] %s\n", rawPath, csvPath)

	if noScore {
		return nil
	}

	// 爆款打分：用同源历史快照算增速。
	// 只取足够早的快照，否则一天内反复运行会把增量误当成日增。
	gap := cfg.Hot.MinVelocityGapHours
	if gap <= 0 {
		gap = 6
	}
	history, _ := st.LoadHistoryBefore("products", gap)
	if len(history) == 0 {
		fmt.Printf("\n[提示] 没有 %d 小时前的历史快照，本次不含增速维度（首次运行属正常情况）\n", gap)
	}
	engine := hot.New(cfg.Hot)
	scored := engine.Score(all, history)

	// 数据口径提示：不同区域入口拿到的字段可能不同。
	// 切到不提供销量的入口时，榜单从「销量驱动」变成「评论驱动」，
	// 排序结果的口径变了，必须明确告知用户，否则会误读榜单。
	warnCaliber(cfg, all, scored)

	hotPath, err := st.SaveScoredCSV("hot", scored)
	if err != nil {
		return err
	}
	hotJSON, err := st.SaveScoredJSON("hot", scored)
	if err != nil {
		return err
	}

	printTop(scored)

	fmt.Printf("\n[爆款榜] %s\n[爆款榜] %s\n", hotPath, hotJSON)

	// 追加历史供下次算增速
	if err := st.AppendHistory("products", all); err != nil {
		return err
	}
	fmt.Println("\n[已追加历史快照] 下次运行将计算销量增速")
	return nil
}

// printTop 终端打印榜单
func printTop(scored []models.Scored) {
	if len(scored) == 0 {
		fmt.Println("\n没有商品达到爆款门槛")
		return
	}
	fmt.Printf("\n%-4s %-6s %-38s %-9s %-7s %-8s %s\n", "排名", "爆款分", "标题", "价格", "销量", "标签", "建议")
	fmt.Println(strings.Repeat("-", 140))
	for i, s := range scored {
		if i >= 30 {
			fmt.Printf("... 其余 %d 条见 CSV\n", len(scored)-i)
			break
		}
		title := s.Title
		if len([]rune(title)) > 36 {
			title = string([]rune(title)[:36]) + "…"
		}
		fmt.Printf("%-4d %-6.1f %-38s %-9.2f %-7d %-8s %s\n",
			i+1, s.Score, title, s.Price, s.Sales,
			truncate(strings.Join(s.Flags, "/"), 16), s.Advice)
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
