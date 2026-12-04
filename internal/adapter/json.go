package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/fetch"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
	"github.com/Dinos0717/go-shop-toolkit/internal/normalize"
)

// JSONAdapter 调用站点的数据接口，或从 HTML 内嵌的 JS 变量里取 JSON。
//
// 两种来源：
//  1. 纯 JSON 接口 —— api_url 直接返回 JSON
//  2. HTML 内嵌 JSON —— 配置 embedded_json（如 "var gbRawData = "），
//     从页面初始数据里提取。SSR/SPA 站点普遍用这种方式，比解析 DOM 稳定。
type JSONAdapter struct {
	used endpointTracker
}

func (a *JSONAdapter) Name() string { return "json_api" }

// EndpointsUsed 返回本次实际用到的入口
func (a *JSONAdapter) EndpointsUsed() []string {
	return a.used.list()
}

// Fetch 抓取数据
func (a *JSONAdapter) Fetch(ctx context.Context, g *config.Config, src *config.Source) ([]models.Product, error) {
	client, err := fetch.New(g, fetch.WithTLSProfile(src.TLSProfile))
	if err != nil {
		return nil, err
	}
	endpoints := src.Endpoints()
	if len(endpoints) == 0 {
		return nil, fmt.Errorf("source %s 缺少 api_url", src.Name)
	}

	// 关键词维度：api_url 里可写 {keyword}
	keywords := src.Keywords
	if len(keywords) == 0 {
		keywords = []string{""}
	}

	var out []models.Product
	// working 记住当前可用的入口：一旦某个入口成功，后续页面优先用它，
	// 失败时再回退到候选列表。避免每页都重新试一遍被封的入口。
	working := endpoints[0]

	for _, kw := range keywords {
		for page := src.PageStart; page < src.PageStart+src.PageCount; page++ {
			items, used, err := a.fetchWithFailover(ctx, client, src, working, endpoints, kw, page)
			if err != nil {
				return out, fmt.Errorf("source %s 关键词 %q 第 %d 页失败: %w", src.Name, kw, page, err)
			}
			working = used
			a.used.mark(used)
			out = append(out, items...)
		}
	}
	out = dedupe(out)
	enrichWithDetail(ctx, client, src, out)
	return out, nil
}

// fetchWithFailover 依次尝试各入口，第一个成功的即采用
func (a *JSONAdapter) fetchWithFailover(ctx context.Context, client *fetch.Client, src *config.Source,
	working string, endpoints []string, kw string, page int) ([]models.Product, string, error) {

	// 先试当前可用入口
	candidates := []string{working}
	for _, e := range endpoints {
		if e != working {
			candidates = append(candidates, e)
		}
	}

	var lastErr error
	for _, ep := range candidates {
		target := buildTarget(src, ep, kw, page)
		// 用实际使用的入口推导 base，保证切区域后相对链接仍指向正确站点
		base := baseOf(ep, src.BaseURL)
		items, err := a.fetchPage(ctx, client, src, target, base)
		if err == nil {
			return items, ep, nil
		}
		lastErr = err
		// 只在风控/限流类错误时换入口；其它错误（如选择器写错）换了也没用
		if !errors.Is(err, fetch.ErrRiskControl) {
			return nil, ep, err
		}
	}
	return nil, working, lastErr
}

// baseOf 从入口地址推导站点根地址，用于把相对链接补全
func baseOf(endpoint, fallback string) string {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fallback
	}
	return u.Scheme + "://" + u.Host
}

// buildTarget 按模板与参数拼出请求地址
func buildTarget(src *config.Source, endpoint, kw string, page int) string {
	target := endpoint
	target = strings.ReplaceAll(target, "{keyword}", kw)
	target = strings.ReplaceAll(target, "{page}", strconv.Itoa(page))
	for k, v := range src.APIParams {
		target = appendQuery(target, k,
			strings.ReplaceAll(strings.ReplaceAll(v, "{keyword}", kw), "{page}", strconv.Itoa(page)))
	}
	if src.SortBy != "" {
		param := src.SortParam
		if param == "" {
			param = "sort_by"
		}
		target = appendQuery(target, param, src.SortBy)
	}
	return target
}

// fetchPage 抓取并解析一页
func (a *JSONAdapter) fetchPage(ctx context.Context, client *fetch.Client, src *config.Source, target, baseURL string) ([]models.Product, error) {
	resp, err := client.Get(ctx, target, src.APIHeaders)
	if err != nil {
		return nil, err
	}
	body := resp.Body

	var root interface{}
	if src.EmbeddedJSON != "" {
		root, err = parseEmbeddedJSON(string(body), src.EmbeddedJSON)
		if err != nil {
			// 没找到标记，可能是站点返回了风控挑战页（HTTP 200 但内容是验证码）。
			// 这种情况要让上层切到备用入口，所以包装成 ErrRiskControl。
			if looksLikeRiskPage(string(body)) {
				return nil, fmt.Errorf("%w: 页面无预期数据，疑似风控挑战页", fetch.ErrRiskControl)
			}
			// 页面里没有预期的内嵌 JSON，但可能有 schema.org JSON-LD
			if src.PreferJSONLD {
				if items := parseJSONLDList(body, src); len(items) > 0 {
					return items, nil
				}
			}
			return nil, err
		}
	} else {
		if err := json.Unmarshal(body, &root); err != nil {
			if looksLikeRiskPage(string(body)) {
				return nil, fmt.Errorf("%w: 页面无预期数据，疑似风控挑战页", fetch.ErrRiskControl)
			}
			return nil, fmt.Errorf("JSON 解析失败: %w", err)
		}
	}

	items := digItems(root, src.ItemsPath)
	if items == nil {
		return nil, fmt.Errorf("在 %q 路径下没找到商品数组", src.ItemsPath)
	}

	var out []models.Product
	for _, it := range items {
		m, ok := it.(map[string]interface{})
		if !ok {
			continue
		}
		p := models.Product{
			Source:      src.Name,
			Category:    src.Category,
			CollectedAt: nowFunc(),
		}
		if src.Category == "" && len(src.Keywords) > 0 {
			p.Category = ""
		}
		for field, pathSpec := range src.JSONFields {
			value, ok := digValueChain(m, pathSpec)
			if !ok {
				continue
			}
			applyJSONField(&p, field, value, baseURL, src.StockIsFlag)
		}
		// 根级字段：有些数据挂在整页 JSON 的顶层，不在单个商品里。
		// 例如 Shein 的币种 currency 和总命中数 sum。
		for field, pathSpec := range src.RootFields {
			value, ok := digRootValueChain(root, pathSpec)
			if !ok {
				continue
			}
			applyJSONField(&p, field, value, baseURL, src.StockIsFlag)
		}
		if p.ProductID == "" {
			p.ProductID = deriveID(p.URL)
		}
		if p.Title != "" {
			out = append(out, p)
		}
	}
	return out, nil
}

// applyJSONField 把取到的值映射到统一模型
func applyJSONField(p *models.Product, field string, raw interface{}, baseURL string, stockIsFlag bool) {
	value := stringify(raw)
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
	case "sales_30d":
		p.Sales30d = normalize.Sales(value)
	case "reviews":
		p.Reviews = normalize.Sales(value)
	case "rating":
		p.Rating = normalize.Rating(value)
	case "stock":
		p.Stock = normalize.Sales(value)
		p.StockKnown = true
		p.StockIsFlag = stockIsFlag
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

// digValueChain 按 "a.b|c.d" 形式的回退链取值：取第一个"有意义"的结果。
//
// 很多站点同一个语义值分散在多个位置（例如 Shein 无折扣时 discountPrice.amount
// 是 "0.00"，实际售价在 salePrice.amount），用回退链能避免写站点专用代码。
//
// "有意义" = 非空字符串、且不是零值（数值 0 或 "0" / "0.00" 这类字符串）。
func digValueChain(m map[string]interface{}, spec string) (interface{}, bool) {
	for _, path := range strings.Split(spec, "|") {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		v := digValue(m, path)
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok {
			s = strings.TrimSpace(s)
			if s == "" || isZeroNumber(s) {
				continue
			}
			return s, true
		}
		if f, ok := v.(float64); ok {
			if f == 0 {
				continue
			}
			return v, true
		}
		return v, true
	}
	return nil, false
}

// isZeroNumber 判断字符串是否是零值的数字写法（"0" "0.00" "0,00" 等）。
// 注意不能靠删掉小数点来判断——"4.9" 删掉点后是 "49"，会被误判为零值。
func isZeroNumber(s string) bool {
	t := strings.TrimSpace(s)
	t = strings.ReplaceAll(t, ",", "")
	t = strings.TrimSpace(t)
	if t == "" {
		return false
	}
	v, err := strconv.ParseFloat(t, 64)
	if err != nil {
		return false
	}
	return v == 0
}

// appendQuery 追加 URL 查询参数
func appendQuery(base, k, v string) string {
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return base + sep + k + "=" + urlEscape(v)
}

func urlEscape(s string) string {
	r := ""
	for _, ch := range []byte(s) {
		switch {
		case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9',
			ch == '-', ch == '_', ch == '.', ch == '~':
			r += string(ch)
		case ch == ' ':
			r += "%20"
		default:
			r += fmt.Sprintf("%%%02X", ch)
		}
	}
	return r
}

// digRootValueChain 从整页 JSON 的根对象里按回退链取值。
// 根对象是 interface{}（可能是数组），所以先断言成 map。
func digRootValueChain(root interface{}, spec string) (interface{}, bool) {
	m, ok := root.(map[string]interface{})
	if !ok {
		return nil, false
	}
	return digValueChain(m, spec)
}

// digItems 按点路径挖出商品数组，例如 "data.items" / "result.list"
func digItems(root interface{}, path string) []interface{} {
	if path == "" {
		return nil
	}
	cur := root
	for _, part := range strings.Split(path, ".") {
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil
		}
		cur = m[part]
	}
	arr, ok := cur.([]interface{})
	if !ok {
		return nil
	}
	return arr
}

// digValue 按点路径取值，也支持 "a.0.b" 形式
func digValue(root map[string]interface{}, path string) interface{} {
	if path == "" {
		return nil
	}
	cur := interface{}(root)
	for _, part := range strings.Split(path, ".") {
		switch node := cur.(type) {
		case map[string]interface{}:
			v, ok := node[part]
			if !ok {
				return nil
			}
			cur = v
		case []interface{}:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil
			}
			cur = node[idx]
		default:
			return nil
		}
	}
	return cur
}

// stringify 把任意 JSON 值转成字符串
func stringify(v interface{}) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	case nil:
		return ""
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return ""
		}
		return string(b)
	}
}
