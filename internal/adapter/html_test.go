package adapter

import (
	"testing"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
)

const sampleHTML = `<html><body>
<div class="product-card">
  <a class="link" href="/p/1001"><img class="img" src="/img/a.jpg"/></a>
  <h3 class="title">碎花连衣裙 夏季新款</h3>
  <span class="price">¥129.90</span>
  <span class="oprice">¥259.00</span>
  <span class="sales">已售 3.5万件</span>
  <span class="reviews">2.1万条评价</span>
  <span class="rating">4.8分</span>
  <span class="shop">优衣潮流店</span>
</div>
<div class="product-card">
  <a class="link" href="/p/1002"></a>
  <h3 class="title">男士休闲衬衫</h3>
  <span class="price">¥89</span>
  <span class="sales">已售 120件</span>
</div>
</body></html>`

func TestParseListPage(t *testing.T) {
	src := &config.Source{
		Name:         "demo",
		BaseURL:      "https://example.com",
		Category:     "连衣裙",
		ItemSelector: "div.product-card",
		Attrs:        map[string]string{"image": "src", "url": "href"},
		Fields: map[string]string{
			"title":          "h3.title",
			"price":          "span.price",
			"original_price": "span.oprice",
			"sales":          "span.sales",
			"reviews":        "span.reviews",
			"rating":         "span.rating",
			"shop":           "span.shop",
			"image":          "img.img",
			"url":            "a.link",
		},
	}

	items, err := parseListPage([]byte(sampleHTML), src)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}

	p := items[0]
	if p.Title != "碎花连衣裙 夏季新款" {
		t.Errorf("title = %q", p.Title)
	}
	if p.Price != 129.90 {
		t.Errorf("price = %v, want 129.90", p.Price)
	}
	if p.OriginalPrice != 259.00 {
		t.Errorf("original price = %v", p.OriginalPrice)
	}
	if p.Sales != 35000 {
		t.Errorf("sales = %v, want 35000", p.Sales)
	}
	if p.Reviews != 21000 {
		t.Errorf("reviews = %v, want 21000", p.Reviews)
	}
	if p.Rating != 4.8 {
		t.Errorf("rating = %v, want 4.8", p.Rating)
	}
	if p.Shop != "优衣潮流店" {
		t.Errorf("shop = %q", p.Shop)
	}
	if p.URL != "https://example.com/p/1001" {
		t.Errorf("url = %q, want absolute", p.URL)
	}
	if p.Image != "https://example.com/img/a.jpg" {
		t.Errorf("image = %q, want absolute", p.Image)
	}
	if p.Category != "连衣裙" {
		t.Errorf("category = %q", p.Category)
	}
	if got := p.DiscountRate(); got < 0.49 || got > 0.51 {
		t.Errorf("discount rate = %v, want ~0.5", got)
	}

	if items[1].Title != "男士休闲衬衫" {
		t.Errorf("second title = %q", items[1].Title)
	}
}

func TestDigItemsAndValue(t *testing.T) {
	data := map[string]interface{}{
		"data": map[string]interface{}{
			"items": []interface{}{
				map[string]interface{}{
					"goods_name": "T恤",
					"price_info": map[string]interface{}{
						"price":        39.9,
						"market_price": 79.9,
					},
					"sales_info": map[string]interface{}{"sold_num": "1.2万"},
				},
			},
		},
	}
	items := digItems(data, "data.items")
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	m := items[0].(map[string]interface{})
	if v := digValue(m, "goods_name"); v != "T恤" {
		t.Errorf("goods_name = %v", v)
	}
	if v := digValue(m, "price_info.price"); v != 39.9 {
		t.Errorf("price = %v", v)
	}
	if v := digValue(m, "price_info.market_price"); v != 79.9 {
		t.Errorf("market_price = %v", v)
	}
	if v := digValue(m, "missing.path"); v != nil {
		t.Errorf("missing path should be nil, got %v", v)
	}
}
