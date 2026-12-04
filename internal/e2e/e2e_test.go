package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Dinos0717/go-shop-toolkit/internal/adapter"
	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/hot"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
	"github.com/Dinos0717/go-shop-toolkit/internal/store"
)

// fakeMall 起一个本地假商城：列表页 + JSON 接口
func fakeMall() *httptest.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("/dresses", func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><body>
<div class="card">
  <a class="lk" href="/p/%s-1"><img class="im" src="/i/%s-1.jpg"/></a>
  <div class="ti">碎花连衣裙 夏季爆款 %s</div>
  <div class="pr">¥129.90</div>
  <div class="op">¥259.00</div>
  <div class="sl">已售 3.5万件</div>
  <div class="rv">2.1万条评价</div>
  <div class="rt">4.8分</div>
  <div class="sh">潮流女装店</div>
</div>
<div class="card">
  <a class="lk" href="/p/%s-2"></a>
  <div class="ti">男士衬衫 %s</div>
  <div class="pr">¥89</div>
  <div class="sl">已售 120件</div>
</div>
</body></html>`, page, page, page, page, page)
	})

	mux.HandleFunc("/api/products", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"code": 0,
			"data": map[string]interface{}{
				"items": []interface{}{
					map[string]interface{}{
						"goods_name":   "针织开衫 爆款",
						"goods_id":     "api-1",
						"price_info":   map[string]interface{}{"price": 89.0, "market_price": 178.0},
						"sales_info":   map[string]interface{}{"sold_num": "1.2万"},
						"comment_info": map[string]interface{}{"count": "8600", "score": "4.9"},
					},
				},
			},
		})
	})

	return httptest.NewServer(mux)
}

func TestEndToEnd(t *testing.T) {
	srv := fakeMall()
	defer srv.Close()

	cfg := &config.Config{
		Concurrency: 2,
		Delay:       time.Millisecond,
		DelayJitter: time.Millisecond,
		Timeout:     10 * time.Second,
		OutputDir:   t.TempDir(),
		Hot: config.HotConfig{
			WindowDays: 7,
			TopN:       50,
			MinScore:   0,
			MinSales:   1,
			Weights: config.HotWeights{
				Sales: 0.35, Velocity: 0.25, GMV: 0.2,
				Conversion: 0.1, Discount: 0.05, Rating: 0.03, Freshness: 0.02,
			},
		},
	}

	htmlSrc := &config.Source{
		Name: "fake_html", Adapter: "html_list", BaseURL: srv.URL,
		ListURL: srv.URL + "/dresses?page={page}", PageStart: 1, PageCount: 2,
		ItemSelector: "div.card",
		Attrs:        map[string]string{"image": "src", "url": "href"},
		Fields: map[string]string{
			"title": "div.ti", "price": "div.pr", "original_price": "div.op",
			"sales": "div.sl", "reviews": "div.rv", "rating": "div.rt",
			"shop": "div.sh", "image": "img.im", "url": "a.lk",
		},
	}
	jsonSrc := &config.Source{
		Name: "fake_json", Adapter: "json_api", BaseURL: srv.URL,
		APIURL: srv.URL + "/api/products?page={page}", PageStart: 1, PageCount: 1,
		ItemsPath: "data.items",
		JSONFields: map[string]string{
			"title": "goods_name", "product_id": "goods_id",
			"price": "price_info.price", "original_price": "price_info.market_price",
			"sales": "sales_info.sold_num", "reviews": "comment_info.count",
			"rating": "comment_info.score",
		},
	}

	var all []models.Product
	for _, src := range []*config.Source{htmlSrc, jsonSrc} {
		ad, err := adapter.New(src)
		if err != nil {
			t.Fatalf("adapter: %v", err)
		}
		items, err := ad.Fetch(context.Background(), cfg, src)
		if err != nil {
			t.Fatalf("fetch %s: %v", src.Name, err)
		}
		if len(items) == 0 {
			t.Fatalf("no items from %s", src.Name)
		}
		all = append(all, items...)
	}

	if len(all) != 5 { // HTML 2页x2条 + JSON 1条
		t.Fatalf("expected 5 items, got %d", len(all))
	}

	// 校验 HTML 解析结果
	var dress *models.Product
	for i := range all {
		if all[i].ProductID == "1-1" {
			dress = &all[i]
		}
	}
	if dress == nil {
		t.Fatal("dress item not found")
	}
	if dress.Sales != 35000 {
		t.Errorf("sales = %d, want 35000", dress.Sales)
	}
	if dress.Price != 129.90 {
		t.Errorf("price = %v", dress.Price)
	}
	if dress.Reviews != 21000 {
		t.Errorf("reviews = %d, want 21000", dress.Reviews)
	}

	// 校验 JSON 解析结果
	var knit *models.Product
	for i := range all {
		if all[i].ProductID == "api-1" {
			knit = &all[i]
		}
	}
	if knit == nil {
		t.Fatal("json item not found")
	}
	if knit.Sales != 12000 {
		t.Errorf("json sales = %d, want 12000", knit.Sales)
	}
	if knit.Rating != 4.9 {
		t.Errorf("json rating = %v, want 4.9", knit.Rating)
	}
	if knit.OriginalPrice != 178 {
		t.Errorf("json original price = %v", knit.OriginalPrice)
	}

	// 打分
	scored := hot.New(cfg.Hot).Score(all, nil)
	if len(scored) == 0 {
		t.Fatal("no scored items")
	}
	if scored[0].ProductID != "1-1" {
		t.Errorf("top item = %s, want 1-1 (highest sales)", scored[0].ProductID)
	}

	// 落盘
	st, err := store.New(cfg.OutputDir)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	if _, err := st.SaveJSONL("products", all); err != nil {
		t.Fatalf("jsonl: %v", err)
	}
	csvPath, err := st.SaveCSV("products", all)
	if err != nil {
		t.Fatalf("csv: %v", err)
	}
	hotPath, err := st.SaveScoredCSV("hot", scored)
	if err != nil {
		t.Fatalf("hot csv: %v", err)
	}
	for _, p := range []string{csvPath, hotPath} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing %s: %v", p, err)
		}
	}

	// 历史快照：第二轮应算出增速
	prev := []models.Product{
		{Source: "fake_html", ProductID: "1-1", Sales: 1000, Price: 129.9, CollectedAt: time.Now().Add(-7 * 24 * time.Hour)},
	}
	scored2 := hot.New(cfg.Hot).Score(all, prev)
	found := false
	for _, s := range scored2 {
		if s.ProductID == "1-1" {
			for _, f := range s.Flags {
				if strings.HasPrefix(f, "日增") {
					found = true
				}
			}
		}
	}
	if !found {
		t.Errorf("expected velocity flag on 2nd run")
	}
}

// TestJSONLDDetail 验证详情页 JSON-LD 能补全列表页缺的字段。
//
// 列表页只给标题和链接，价格/品牌/评分/评论数/库存全靠详情页的
// schema.org JSON-LD 补——这也是真实站点最常见的分工。
func TestJSONLDDetail(t *testing.T) {
	mux := http.NewServeMux()

	mux.HandleFunc("/list", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><body>
<div class="card"><a class="lk" href="/p/1001"></a><div class="ti">碎花连衣裙</div></div>
<div class="card"><a class="lk" href="/p/1002"></a><div class="ti">男士衬衫</div></div>
</body></html>`)
	})

	mux.HandleFunc("/p/1001", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><head>
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"ProductGroup","name":"碎花连衣裙",
 "url":"%s/p/1001.html","brand":{"@type":"Brand","name":"SHEIN"},
 "image":["https://img.example.com/1001.jpg"],
 "aggregateRating":{"ratingValue":"4.7","reviewCount":"321"},
 "hasVariant":[
  {"@type":"Product","offers":{"@type":"Offer","price":"20.71","priceCurrency":"USD","availability":"https://schema.org/InStock"}},
  {"@type":"Product","offers":{"@type":"Offer","price":"16.99","priceCurrency":"USD","availability":"https://schema.org/InStock"}}]}
</script></head><body></body></html>`, srvURL(r))
	})

	// 第二个商品没有 JSON-LD：详情页补全失败不该影响其它商品
	mux.HandleFunc("/p/1002", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<html><body>没有结构化数据</body></html>`)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg := &config.Config{
		Delay: time.Millisecond, DelayJitter: time.Millisecond,
		Timeout: 10 * time.Second, UserAgent: "test",
	}
	src := &config.Source{
		Name: "fake_ld", Adapter: "html_list", BaseURL: srv.URL,
		ListURL: srv.URL + "/list?page={page}", PageStart: 1, PageCount: 1,
		ItemSelector: "div.card",
		Attrs:        map[string]string{"url": "href"},
		Fields:       map[string]string{"title": "div.ti", "url": "a.lk"},
		DetailJSONLD: true,
		DetailLimit:  5,
	}

	ad, err := adapter.New(src)
	if err != nil {
		t.Fatalf("adapter: %v", err)
	}
	items, err := ad.Fetch(context.Background(), cfg, src)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("商品数 = %d, want 2", len(items))
	}

	var dress *models.Product
	for i := range items {
		if items[i].ProductID == "1001" {
			dress = &items[i]
		}
	}
	if dress == nil {
		t.Fatalf("没找到商品 1001，实际: %+v", items)
	}
	if dress.Brand != "SHEIN" {
		t.Errorf("brand = %q, want SHEIN（应来自详情页 JSON-LD）", dress.Brand)
	}
	if dress.Currency != "USD" {
		t.Errorf("currency = %q, want USD", dress.Currency)
	}
	// 价格取变体最低价（16.99），不是第一个变体的 20.71
	if dress.Price != 16.99 {
		t.Errorf("price = %v, want 16.99（变体最低价）", dress.Price)
	}
	if dress.Rating != 4.7 {
		t.Errorf("rating = %v, want 4.7", dress.Rating)
	}
	if dress.Reviews != 321 {
		t.Errorf("reviews = %v, want 321", dress.Reviews)
	}
	if !dress.StockKnown || dress.Stock != 1 {
		t.Errorf("stock = %v known = %v, want 1/true", dress.Stock, dress.StockKnown)
	}
	if dress.Image != "https://img.example.com/1001.jpg" {
		t.Errorf("image = %q", dress.Image)
	}
}

// srvURL 从请求里取站点根地址
func srvURL(r *http.Request) string {
	return "http://" + r.Host
}
