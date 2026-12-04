package adapter

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/fetch"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
	"github.com/Dinos0717/go-shop-toolkit/internal/normalize"
)

// HTMLAdapter 通过 CSS 选择器解析列表页 HTML。
// 换站点时通常只需要改配置里的选择器，不用改代码。
type HTMLAdapter struct {
	used endpointTracker
}

func (a *HTMLAdapter) Name() string { return "html_list" }

// EndpointsUsed 返回本次实际用到的入口
func (a *HTMLAdapter) EndpointsUsed() []string {
	return a.used.list()
}

// Fetch 抓取列表页
func (a *HTMLAdapter) Fetch(ctx context.Context, g *config.Config, src *config.Source) ([]models.Product, error) {
	client, err := fetch.New(g, fetch.WithTLSProfile(src.TLSProfile))
	if err != nil {
		return nil, err
	}
	if src.ListURL == "" {
		return nil, fmt.Errorf("source %s 缺少 list_url", src.Name)
	}

	var out []models.Product
	for page := src.PageStart; page < src.PageStart+src.PageCount; page++ {
		target := strings.ReplaceAll(src.ListURL, "{page}", strconv.Itoa(page))
		a.used.mark(target)
		resp, err := client.Get(ctx, target, nil)
		if err != nil {
			return out, fmt.Errorf("source %s 第 %d 页失败: %w", src.Name, page, err)
		}
		items, err := parseListPage(resp.Body, src)
		if err != nil {
			return out, fmt.Errorf("source %s 第 %d 页解析失败: %w", src.Name, page, err)
		}
		out = append(out, items...)
	}
	out = dedupe(out)
	enrichWithDetail(ctx, client, src, out)
	return out, nil
}

// parseListPage 解析单页 HTML
func parseListPage(body []byte, src *config.Source) ([]models.Product, error) {
	// 优先读 JSON-LD：结构化数据比 CSS 选择器稳，站点改版时也不容易失效。
	// 读不到再回退到 CSS 选择器。
	if src.PreferJSONLD {
		if items := parseJSONLDList(body, src); len(items) > 0 {
			return items, nil
		}
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	var out []models.Product
	sel := src.ItemSelector
	if sel == "" {
		sel = "body"
	}
	doc.Find(sel).Each(func(_ int, item *goquery.Selection) {
		p := models.Product{
			Source:      src.Name,
			Category:    src.Category,
			CollectedAt: time.Now(),
		}
		for field, selector := range src.Fields {
			el := item.Find(selector).First()
			if el.Length() == 0 {
				continue
			}
			value := extractValue(el, src.ValueMode, src.Attrs[field])
			switch field {
			case "title":
				p.Title = value
			case "product_id":
				p.ProductID = value
			case "price":
				p.Price = normalize.Price(value)
			case "original_price":
				p.OriginalPrice = normalize.Price(value)
			case "sales":
				p.Sales = normalize.Sales(value)
			case "sales_30d":
				p.Sales30d = normalize.Sales(value)
			case "reviews":
				p.Reviews = normalize.Sales(value)
			case "rating":
				p.Rating = normalize.Rating(value)
			case "stock":
				p.Stock = normalize.Sales(value)
				p.StockKnown = true
			case "brand":
				p.Brand = value
			case "shop":
				p.Shop = value
			case "category":
				p.Category = value
			case "image":
				p.Image = absolutize(src.BaseURL, value)
			case "url":
				p.URL = absolutize(src.BaseURL, value)
			case "tag":
				p.Tags = append(p.Tags, value)
			default:
				if p.Extra == nil {
					p.Extra = map[string]string{}
				}
				p.Extra[field] = value
			}
		}
		if p.ProductID == "" {
			p.ProductID = deriveID(p.URL)
		}
		if p.Title != "" {
			out = append(out, p)
		}
	})
	return out, nil
}

// extractValue 按模式取值
func extractValue(el *goquery.Selection, mode, attr string) string {
	switch {
	case attr != "":
		if v, ok := el.Attr(attr); ok {
			return strings.TrimSpace(v)
		}
		return ""
	case mode == "html":
		h, _ := el.Html()
		return strings.TrimSpace(h)
	default:
		return strings.TrimSpace(el.Text())
	}
}

// absolutize 把相对地址转成绝对地址
func absolutize(base, ref string) string {
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "http://") || strings.HasPrefix(ref, "https://") {
		return ref
	}
	b, err := url.Parse(base)
	if err != nil {
		return ref
	}
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return b.ResolveReference(r).String()
}
