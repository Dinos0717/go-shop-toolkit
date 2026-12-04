package main

import (
	"fmt"
	"net/url"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
)

// warnCaliber 检查本次数据的口径是否与配置预期一致，不一致时明确提示。
//
// 典型场景：Shein 的美区入口提供销量，欧区入口不提供。
// 主入口被风控后自动切到欧区，榜单的口径就从「销量驱动」变成了「评论驱动」，
// 但排名的依据完全不同——用户如果不知道这一点，会误读整张榜单。
func warnCaliber(cfg *config.Config, all []models.Product, scored []models.Scored) {
	if len(all) == 0 {
		return
	}

	withSales := 0
	for _, p := range all {
		if p.Sales > 0 {
			withSales++
		}
	}
	ratio := float64(withSales) * 100 / float64(len(all))

	if withSales == 0 {
		fmt.Println("\n[口径提示] 本次数据不包含销量字段，榜单由「评论数深度 + 折扣 + 评分」排序，")
		fmt.Println("          与销量驱动的榜单不可直接比较。（Shein 欧区入口不提供销量）")
		if cfg.Hot.MinSales > 0 {
			fmt.Printf("          配置里的 min_sales=%d 已自动失效。\n", cfg.Hot.MinSales)
		}
		return
	}

	// 部分商品有销量：可能是多入口混合采集
	if ratio < 90 {
		fmt.Printf("\n[口径提示] 只有 %.0f%% 的商品有销量数据（%d/%d），", ratio, withSales, len(all))
		fmt.Println("可能是多区域入口混合采集，榜单排序依据不完全一致。")
	}

	// 封顶数据提示：站点展示值被截断时，头部商品的排序参考价值下降
	cappedSales := 0
	cappedReviews := 0
	for _, p := range all {
		if p.Sales >= 10000 {
			cappedSales++
		}
		if cfg.Hot.ReviewsCap > 0 && p.Reviews >= cfg.Hot.ReviewsCap {
			cappedReviews++
		}
	}
	if cappedSales > 0 {
		fmt.Printf("[数据说明] %d 件商品销量已封顶（显示 10k+），头部排序区分度受限。\n", cappedSales)
	}
	if cappedReviews > 0 {
		fmt.Printf("[数据说明] %d 件商品评论数已封顶，这些商品不参与转化率打分。\n", cappedReviews)
	}
}

// hostOf 从 URL 里取主机名，用于展示
func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return rawURL
	}
	return u.Host
}
