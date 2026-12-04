package adapter

import (
	"context"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/fetch"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
)

// enrichWithDetail 抓商品详情页，用页面里的 schema.org JSON-LD 补全列表页缺的字段。
//
// 列表页给的是「上架信息」：标题、价格、销量、图片；
// 详情页给的是「成交信息」：评分、评论数、描述、库存状态。
// 两边各取所长——默认只补空缺，不覆盖列表页已有的值。
//
// 详情页的请求量是列表页的 N 倍，所以默认限制条数（detail_limit）。
// 详情页抓取失败不影响列表数据，直接跳过。
func enrichWithDetail(ctx context.Context, client *fetch.Client, src *config.Source, products []models.Product) {
	if !src.DetailJSONLD || len(products) == 0 {
		return
	}
	limit := src.DetailLimit
	for i := range products {
		if limit > 0 && i >= limit {
			break
		}
		p := &products[i]
		if p.URL == "" {
			continue
		}
		resp, err := client.Get(ctx, p.URL, nil)
		if err != nil {
			// 风控或网络错误都不该让整批数据失败
			continue
		}
		node := findJSONLDProduct(extractJSONLD(string(resp.Body)))
		if node == nil {
			continue
		}
		detail := productFromJSONLD(node, src, baseOf(p.URL, src.BaseURL))
		mergeJSONLD(p, detail, src.DetailOverwrite)
	}
}

// parseJSONLDList 从列表页的 JSON-LD 里取商品。
//
// 列表页的 JSON-LD 有两种形态：
//   - 每个商品一个 Product 节点（多个 script 块）
//   - 一个 ItemList，商品在 elementList 数组里
//
// findJSONLDProducts 两种都覆盖。
func parseJSONLDList(body []byte, src *config.Source) []models.Product {
	nodes := findJSONLDProducts(extractJSONLD(string(body)))
	if len(nodes) == 0 {
		return nil
	}
	out := make([]models.Product, 0, len(nodes))
	for _, node := range nodes {
		p := productFromJSONLD(node, src, src.BaseURL)
		if p.ProductID == "" {
			p.ProductID = deriveID(p.URL)
		}
		if p.Title != "" {
			out = append(out, p)
		}
	}
	return out
}
