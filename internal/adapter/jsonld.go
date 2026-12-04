package adapter

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
	"github.com/Dinos0717/go-shop-toolkit/internal/normalize"
)

// JSON-LD（schema.org）解析。
//
// 为什么优先读 JSON-LD，而不是死磕 CSS 选择器：
//  1. 站点改版时 CSS 选择器经常先失效，而 JSON-LD 是给搜索引擎用的标准字段，
//     商家为了 SEO 不太会随便改；
//  2. JSON-LD 的字段带类型——价格是数字、评分是 0~5 的数值，
//     不用再从 "¥129.90"、"4.8分" 这种展示文本里猜；
//  3. 一个商品一条结构化数据，不用逐个节点去分辨哪个是标题哪个是价格。
//
// 页面里 JSON-LD 的位置不固定：可能在 <head>，可能在 <body> 末尾，
// 也可能被包在 @graph 里，或者以 ItemList 的形式给出商品数组，
// 所以下面先把所有节点摊平，再从中挑出商品。
//
// 详情页的商品节点有两个形态，都要认：
//   - ProductGroup：一个商品下挂若干变体（尺码/颜色），价格分散在变体上
//   - Product：单个商品
// 列表页则是 ItemList，商品在 elementList 数组里。

// defaultJSONLDFields 是 JSON-LD 到统一字段的默认映射。
//
// 值的写法是路径，支持 "a.b|c.d" 回退链：取第一个有意义的值。
// 多个候选是因为同一个概念在不同站点的 JSON-LD 里位置不统一。
//
// 注意这里故意不含 price / currency / stock：这三个要跨变体聚合，
// 由 jsonldOfferInfo 单独算，见 productFromJSONLD 的说明。
var defaultJSONLDFields = map[string]string{
	"title":       "name",
	"product_id":  "productID|mpn",
	"brand":       "brand.name|brand",
	"reviews":     "aggregateRating.reviewCount|aggregateRating.ratingCount",
	"rating":      "aggregateRating.ratingValue",
	"image":       "image",
	"url":         "url|@id",
	"description": "description",
	"sku":         "sku",
	"category":    "category",
}

// extractJSONLD 取出页面里所有 application/ld+json 块，摊平成节点列表
func extractJSONLD(html string) []map[string]interface{} {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		return nil
	}
	var out []map[string]interface{}
	doc.Find(`script[type="application/ld+json"]`).Each(func(_ int, s *goquery.Selection) {
		text := strings.TrimSpace(s.Text())
		if text == "" {
			return
		}
		out = append(out, parseJSONLDText(text)...)
	})
	return out
}

// parseJSONLDText 解析一段 ld+json 内容。
//
// 内容可能是单个对象、数组，或用 @graph 包起来，都摊平成节点列表。
// 单个标签解析失败只跳过这个标签，不影响其它标签——
// 页面上常有多个 ld+json 块（面包屑、商品、组织信息），一个坏了不算事。
func parseJSONLDText(text string) []map[string]interface{} {
	var raw interface{}
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		// 有些站点的 ld+json 末尾带分号，容忍一下
		trimmed := strings.TrimRight(strings.TrimSpace(text), ";\n\r\t ")
		if err2 := json.Unmarshal([]byte(trimmed), &raw); err2 != nil {
			return nil
		}
	}
	return flattenJSONLD(raw)
}

// flattenJSONLD 把解析结果摊平成节点列表，展开 @graph 与数组
func flattenJSONLD(raw interface{}) []map[string]interface{} {
	switch v := raw.(type) {
	case map[string]interface{}:
		if graph, ok := v["@graph"]; ok {
			// @graph 里装的是节点数组，外层通常只有 @context，没有业务信息
			return flattenJSONLD(graph)
		}
		return []map[string]interface{}{v}
	case []interface{}:
		var out []map[string]interface{}
		for _, item := range v {
			out = append(out, flattenJSONLD(item)...)
		}
		return out
	}
	return nil
}

// findJSONLDProducts 从节点里挑出商品节点
//
// 两种位置：
//   - 节点本身是 ProductGroup / Product（详情页的典型形态）
//   - ItemList 的 elementList 数组里装着 Product（列表页的典型形态）
//
// 注意别把 BreadcrumbList 当商品——列表页上通常只有面包屑这一种 JSON-LD。
func findJSONLDProducts(nodes []map[string]interface{}) []map[string]interface{} {
	var out []map[string]interface{}
	for _, n := range nodes {
		if isJSONLDType(n, "ProductGroup") || isJSONLDType(n, "Product") {
			out = append(out, n)
			continue
		}
		list, ok := n["elementList"].([]interface{})
		if !ok {
			continue
		}
		for _, item := range list {
			if m, ok := item.(map[string]interface{}); ok &&
				(isJSONLDType(m, "Product") || isJSONLDType(m, "ProductGroup")) {
				out = append(out, m)
			}
		}
	}
	return out
}

// findJSONLDProduct 找出页面的主体商品。
//
// 商品组优先于单个商品：商品组才是页面要表达的主体，
// 单个 Product 可能只是它的一个变体被单独列了出来。
func findJSONLDProduct(nodes []map[string]interface{}) map[string]interface{} {
	for _, want := range []string{"ProductGroup", "Product"} {
		for _, n := range nodes {
			if isJSONLDType(n, want) {
				return n
			}
		}
	}
	return nil
}

// isJSONLDType 判断节点的 @type 是否是目标类型（@type 可能是字符串或数组）
func isJSONLDType(node map[string]interface{}, want string) bool {
	switch t := node["@type"].(type) {
	case string:
		return strings.EqualFold(t, want)
	case []interface{}:
		for _, v := range t {
			if s, ok := v.(string); ok && strings.EqualFold(s, want) {
				return true
			}
		}
	}
	return false
}

// jsonldVariants 取节点的变体列表。
//
// 商品组用 hasVariant[]（各尺码/颜色一个变体），普通商品没有变体，就用自己。
func jsonldVariants(node map[string]interface{}) []map[string]interface{} {
	variants, ok := node["hasVariant"].([]interface{})
	if !ok {
		return []map[string]interface{}{node}
	}
	out := make([]map[string]interface{}, 0, len(variants))
	for _, v := range variants {
		if m, ok := v.(map[string]interface{}); ok {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return []map[string]interface{}{node}
	}
	return out
}

// jsonldOffers 取节点里的所有 Offer。
//
// offers 的写法不统一：可能是 null、单个对象、数组，
// 也可能是 AggregateOffer（只有 lowPrice，没有 price）。
func jsonldOffers(node map[string]interface{}) []map[string]interface{} {
	switch raw := node["offers"].(type) {
	case nil:
		return nil
	case []interface{}:
		out := make([]map[string]interface{}, 0, len(raw))
		for _, o := range raw {
			if m, ok := o.(map[string]interface{}); ok {
				out = append(out, m)
			}
		}
		return out
	case map[string]interface{}:
		return []map[string]interface{}{raw}
	}
	return nil
}

// jsonldOfferPrice 取一个 Offer 的价格：优先 price，其次 lowPrice（AggregateOffer）
func jsonldOfferPrice(offer map[string]interface{}) (float64, bool) {
	for _, key := range []string{"price", "lowPrice"} {
		v := offer[key]
		if v == nil {
			continue
		}
		if f, ok := toFloat(v); ok && f > 0 {
			return f, true
		}
	}
	return 0, false
}

// jsonldOfferInfo 汇总节点（含所有变体）的价格信息，返回最低价、币种、库存状态。
//
// 为什么取最低价而不是第一个：商品组的各变体（尺码/颜色）价格不同，
// 变体在页面上的顺序不是价格——按顺序取会让同一件商品的价格随页面排序变来变去。
func jsonldOfferInfo(node map[string]interface{}) (price float64, currency string, availability string) {
	for _, v := range jsonldVariants(node) {
		for _, offer := range jsonldOffers(v) {
			p, ok := jsonldOfferPrice(offer)
			if !ok {
				continue
			}
			if price == 0 || p < price {
				price = p
				currency = jsonldString(offer["priceCurrency"])
				availability = jsonldString(offer["availability"])
			}
		}
	}
	if availability == "" {
		// 有些站点把 availability 放在商品/变体上，而不是 offer 里
		for _, v := range jsonldVariants(node) {
			if a := jsonldString(v["availability"]); a != "" {
				availability = a
				break
			}
		}
	}
	return price, currency, availability
}

// productFromJSONLD 把一个 JSON-LD 的商品节点转成统一商品模型
func productFromJSONLD(node map[string]interface{}, src *config.Source, baseURL string) models.Product {
	p := models.Product{
		Source:      src.Name,
		Category:    src.Category,
		CollectedAt: time.Now(),
	}
	fields := src.JSONLDFields
	if len(fields) == 0 {
		fields = defaultJSONLDFields
	}

	price, currency, availability := jsonldOfferInfo(node)

	for field, spec := range fields {
		raw, ok := digValueChain(node, spec)
		if !ok {
			continue
		}
		applyJSONLDField(&p, field, raw, baseURL)
	}

	// 价格/币种/库存按变体聚合的结果填。
	// 用户在 jsonld_fields 里显式配了这几个字段时，以用户的为准。
	if _, ok := fields["price"]; !ok && price > 0 {
		p.Price = price
	}
	if _, ok := fields["currency"]; !ok && currency != "" {
		p.Currency = currency
	}
	if _, ok := fields["stock"]; !ok && availability != "" {
		applyJSONLDField(&p, "stock", availability, baseURL)
	}

	// 商品组把评分/评论数放在变体上，或只在某个变体上有
	if p.Rating == 0 || p.Reviews == 0 {
		for _, v := range jsonldVariants(node) {
			if p.Reviews == 0 {
				if raw, ok := digValueChain(v, "aggregateRating.reviewCount|aggregateRating.ratingCount"); ok {
					p.Reviews = normalize.Sales(jsonldString(raw))
				}
			}
			if p.Rating == 0 {
				if raw, ok := digValueChain(v, "aggregateRating.ratingValue"); ok {
					p.Rating = normalize.Rating(jsonldString(raw))
				}
			}
		}
	}

	// 商品组没给主图时，退回第一个有图的变体
	if p.Image == "" {
		for _, v := range jsonldVariants(node) {
			if raw, ok := digValueChain(v, "image"); ok {
				if img := jsonldString(raw); img != "" {
					p.Image = absolutize(baseURL, img)
					break
				}
			}
		}
	}
	return p
}

// applyJSONLDField 把 JSON-LD 的一个字段映射到统一模型
func applyJSONLDField(p *models.Product, field string, raw interface{}, baseURL string) {
	value := jsonldString(raw)
	if value == "" {
		return
	}
	switch field {
	case "title":
		p.Title = value
	case "product_id":
		p.ProductID = value
	case "price":
		p.Price = normalize.Price(value)
	case "original_price":
		p.OriginalPrice = normalize.Price(value)
	case "currency":
		p.Currency = value
	case "sales":
		p.Sales = normalize.Sales(value)
	case "reviews":
		p.Reviews = normalize.Sales(value)
	case "rating":
		p.Rating = normalize.Rating(value)
	case "stock":
		// availability 是 schema.org 的状态词表（InStock / OutOfStock），不是数量
		stock, known := jsonldAvailability(value)
		if known {
			p.Stock = stock
			p.StockKnown = true
			p.StockIsFlag = true
		}
	case "brand":
		p.Brand = value
	case "shop":
		p.Shop = value
	case "category":
		p.Category = value
	case "image":
		p.Image = absolutize(baseURL, value)
	case "url":
		p.URL = absolutize(baseURL, value)
	case "tag":
		p.Tags = append(p.Tags, value)
	default:
		if p.Extra == nil {
			p.Extra = map[string]string{}
		}
		p.Extra[field] = value
	}
}

// jsonldString 把 JSON-LD 里的任意值转成字符串。
//
// 同一个概念在不同站点的写法差别很大：image 可能是字符串、字符串数组、
// 或 ImageObject 对象；brand 可能是字符串或 {"name": "..."}。
// 这里统一按「取第一个能用的标量」处理。
func jsonldString(raw interface{}) string {
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	case []interface{}:
		for _, item := range v {
			if s := jsonldString(item); s != "" {
				return s
			}
		}
		return ""
	case map[string]interface{}:
		for _, key := range []string{"url", "contentUrl", "@id", "name", "value"} {
			if s := jsonldString(v[key]); s != "" {
				return s
			}
		}
		return ""
	}
	return ""
}

// toFloat 把 JSON 里的数字或数字字符串转成 float。
// JSON-LD 里 price 常写成字符串 "20.71"，也有写成数字的，两种都要认。
func toFloat(raw interface{}) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		return v, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// jsonldAvailability 把 schema.org 的库存状态词表翻译成库存标志
//
// 返回 (库存数, 是否已知)。schema.org 只表达"有没有货"，不表达数量，
// 所以这里按标志处理：1 = 有货，0 = 缺货。
func jsonldAvailability(value string) (int, bool) {
	v := strings.ToLower(value)
	switch {
	case strings.Contains(v, "instock"), strings.Contains(v, "limitedavailability"),
		strings.Contains(v, "preorder"), strings.Contains(v, "onlineonly"):
		return 1, true
	case strings.Contains(v, "outofstock"), strings.Contains(v, "soldout"),
		strings.Contains(v, "discontinued"), strings.Contains(v, "backorder"):
		return 0, true
	}
	return 0, false
}

// mergeJSONLD 把详情页解析出的数据合并进列表页已有的商品。
//
// overwrite=false 时只补空缺：列表页的销量等字段更新更快，
// 详情页的评分和描述更全，各取所长。
// overwrite=true 时详情页的值优先。
func mergeJSONLD(dst *models.Product, detail models.Product, overwrite bool) {
	setString := func(target *string, value string) {
		if value == "" {
			return
		}
		if overwrite || *target == "" {
			*target = value
		}
	}
	setFloat := func(target *float64, value float64) {
		if value == 0 {
			return
		}
		if overwrite || *target == 0 {
			*target = value
		}
	}
	setInt := func(target *int, value int) {
		if value == 0 {
			return
		}
		if overwrite || *target == 0 {
			*target = value
		}
	}

	setString(&dst.Title, detail.Title)
	setString(&dst.Brand, detail.Brand)
	setString(&dst.Shop, detail.Shop)
	setString(&dst.Category, detail.Category)
	setString(&dst.Image, detail.Image)
	setString(&dst.URL, detail.URL)
	setString(&dst.Currency, detail.Currency)
	setFloat(&dst.Price, detail.Price)
	setFloat(&dst.OriginalPrice, detail.OriginalPrice)
	setFloat(&dst.Rating, detail.Rating)
	setInt(&dst.Sales, detail.Sales)
	setInt(&dst.Reviews, detail.Reviews)

	if detail.StockKnown && (overwrite || !dst.StockKnown) {
		dst.Stock = detail.Stock
		dst.StockKnown = true
		dst.StockIsFlag = detail.StockIsFlag
	}
	if len(detail.Tags) > 0 && (overwrite || len(dst.Tags) == 0) {
		dst.Tags = detail.Tags
	}
	for k, v := range detail.Extra {
		if v == "" {
			continue
		}
		if dst.Extra == nil {
			dst.Extra = map[string]string{}
		}
		if overwrite || dst.Extra[k] == "" {
			dst.Extra[k] = v
		}
	}
}
