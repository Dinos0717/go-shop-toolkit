package adapter

import (
	"context"
	"fmt"
	"strings"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
)

// Adapter 站点适配器接口。新增站点只需实现这个接口，无需改动上层。
type Adapter interface {
	// Fetch 抓取一个数据源，返回归一化后的商品列表
	Fetch(ctx context.Context, g *config.Config, src *config.Source) ([]models.Product, error)
	// Name 适配器名称
	Name() string
	// EndpointsUsed 返回本次实际用到的入口。
	//
	// 多入口容错时，不同页面可能来自不同区域入口，而不同区域的数据字段
	// 未必一致（如 Shein 美区有销量、欧区没有）。调用方需要知道实际用了哪个，
	// 才能判断榜单的数据口径。
	EndpointsUsed() []string
}

// New 按配置创建适配器
func New(src *config.Source) (Adapter, error) {
	switch strings.ToLower(src.Adapter) {
	case "html_list", "html":
		return &HTMLAdapter{}, nil
	case "json_api", "json":
		return &JSONAdapter{}, nil
	default:
		return nil, fmt.Errorf("未知适配器类型: %q", src.Adapter)
	}
}

// endpointTracker 记录实际用过的入口（去重，保持顺序）
type endpointTracker struct {
	seen map[string]bool
	urls []string
}

func (t *endpointTracker) mark(endpoint string) {
	if endpoint == "" {
		return
	}
	if t.seen == nil {
		t.seen = map[string]bool{}
	}
	if t.seen[endpoint] {
		return
	}
	t.seen[endpoint] = true
	t.urls = append(t.urls, endpoint)
}

func (t *endpointTracker) list() []string {
	if t == nil {
		return nil
	}
	return t.urls
}

// dedupe 按商品唯一标识去重。
//
// 多个关键词、多个页码会返回相同商品（Shein 实测 780 条里只有 743 个唯一商品），
// 不去重会让同一款衣服在爆款榜上占据多个席位，把真实榜单挤下去。
//
// 保留策略：同一个 ID 保留后来者。站点的商品数据会更新（价格变动、销量增长），
// 后抓到的通常是更新的数据。
func dedupe(items []models.Product) []models.Product {
	seen := make(map[string]int, len(items))
	out := make([]models.Product, 0, len(items))
	for _, p := range items {
		key := p.Source + "|" + p.ProductID
		if p.ProductID == "" {
			key = p.Source + "|" + p.URL
		}
		if key == p.Source+"|" {
			// 既无 ID 也无 URL，无法去重，原样保留
			out = append(out, p)
			continue
		}
		if idx, ok := seen[key]; ok {
			out[idx] = p
			continue
		}
		seen[key] = len(out)
		out = append(out, p)
	}
	return out
}
