package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
)

// noDataHint 在一条数据都没抓到时，给出可操作的排查提示。
//
// 之前的版本只报一句「没有抓到任何数据」，用户看到空 data 目录
// 完全不知道发生了什么。这个函数把最可能的原因逐条说明。
func noDataHint(cfgPath, only string) string {
	var b strings.Builder

	b.WriteString("没有抓到任何数据。\n\n")
	b.WriteString("可能的原因（按常见程度排序）：\n")

	// 1. 用了示例配置 —— 这是最常见的
	if strings.Contains(cfgPath, "example.yaml") {
		b.WriteString("\n1. [最可能] 你用的是示例配置 example.yaml。\n")
		b.WriteString("   里面的域名是 example.com 占位地址，不指向任何真实站点，\n")
		b.WriteString("   所以必然抓不到数据。换用已配好的 Shein 配置即可：\n")
		b.WriteString("       spider crawl -c configs/shein.yaml\n")
	} else {
		b.WriteString("\n1. 配置里的域名/接口地址不正确，或该地址需要登录态。\n")
		b.WriteString("   检查配置里的 list_url / api_url 是否能在浏览器里直接打开。\n")
	}

	// 2. 选择器 / 字段路径不对
	b.WriteString("\n2. 选择器或 JSON 字段路径不对（站点改版了）。\n")
	b.WriteString("   验证方法：用浏览器打开配置里的 URL，")
	b.WriteString("按 F12 检查商品元素的 class / 接口字段名是否还对得上。\n")

	// 3. 被风控
	b.WriteString("\n3. 被目标站点风控拦截（验证码/挑战页）。\n")
	b.WriteString("   解决办法：调大配置里的 delay 和 delay_jitter，或更换代理 IP，\n")
	b.WriteString("   或在 fallback_urls 里多配几个入口。\n")

	// 4. 指定了不存在的数据源
	if only != "" {
		b.WriteString("\n4. 你用 -source 指定了数据源「")
		b.WriteString(only)
		b.WriteString("」，确认它在配置文件里的 name 字段与此一致。\n")
	}

	// 5. 输出目录
	b.WriteString("\n当前配置文件: ")
	b.WriteString(cfgPath)
	b.WriteString("\n")

	return b.String()
}

// checkConfigSanity 在开始抓取前检查配置里明显的问题，省得白等几分钟。
func checkConfigSanity(cfg *config.Config, cfgPath string) {
	if strings.Contains(cfgPath, "example.yaml") {
		fmt.Println("[警告] 当前用的是示例配置 example.yaml，里面的域名是占位地址（example.com），")
		fmt.Println("       抓不到真实数据。要抓真实站点请用：spider crawl -c configs/shein.yaml")
		fmt.Println()
	}

	// 检查数据源是否都缺关键字段
	for i := range cfg.Sources {
		src := &cfg.Sources[i]
		var missing []string
		if src.Adapter == "json_api" && src.APIURL == "" && len(src.FallbackURLs) == 0 {
			missing = append(missing, "api_url")
		}
		if src.Adapter == "html_list" && src.ListURL == "" {
			missing = append(missing, "list_url")
		}
		if src.EmbeddedJSON != "" && src.ItemsPath == "" {
			missing = append(missing, "items_path")
		}
		if src.BaseURL == "" {
			missing = append(missing, "base_url")
		}
		if len(missing) > 0 {
			fmt.Printf("[配置警告] 数据源 %s 缺少 %s\n", src.Name, strings.Join(missing, ", "))
		}
	}
}

// outputBase 计算相对输出路径的基准目录。
//
// 规则：配置文件在 <base>/configs/ 下时，基准是 <base>；
// 否则基准是配置文件所在目录。
// 这样 configs/shein.yaml 里的 "./data/shein" 解析成 <base>/data/shein。
//
// 从 .app bundle 内运行时，配置文件可能解析到 bundle 外面的目录，
// 此时基准自然就是那个目录，数据不会写进 bundle 里。
func outputBase(cfgPath string) string {
	dir := filepath.Dir(cfgPath)
	if filepath.Base(dir) == "configs" {
		return filepath.Dir(dir)
	}
	return dir
}

// fileExists 辅助判断
func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
