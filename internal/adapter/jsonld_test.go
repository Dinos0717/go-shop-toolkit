package adapter

import (
	"testing"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
)

// sheinProductPageHTML 是 SHEIN 商品详情页 JSON-LD 的真实形状
// （取自 2scraper/shein-scraper 里标注为 confirmed-real 的样本）。
// 商品是 ProductGroup，价格分散在各变体上。
const sheinProductPageHTML = `<html><head>
<script type="application/ld+json">
{"@context":"https://schema.org","@type":"BreadcrumbList","itemListElement":[]}
</script>
<script type="application/ld+json">
{"@context":"https://schema.org/","@type":"ProductGroup",
 "name":"SHEIN ICON Women Embroidered Bowknot Washed Denim Jeans",
 "url":"https://us.shein.com/dsbayvkj-p-33704388.html",
 "brand":{"@type":"Brand","name":"SHEIN"},
 "productGroupID":"z24022812625",
 "image":["https://img.ltwebstatic.com/example.jpg"],
 "color":"Light Wash",
 "hasVariant":[
   {"@type":"Product","sku":"I93s3po0gvt5","name":"Jeans - Size 28",
    "image":["https://img.ltwebstatic.com/example_405x552.jpg"],
    "offers":{"@type":"Offer","priceCurrency":"USD","price":"20.71",
              "availability":"https://schema.org/InStock"},"size":"28"},
   {"@type":"Product","sku":"I93s3po0gvt6","name":"Jeans - Size 30",
    "offers":{"@type":"Offer","priceCurrency":"USD","price":"24.99",
              "availability":"https://schema.org/InStock"},"size":"30"}]}
</script>
</head><body></body></html>`

func TestJSONLDProductGroup(t *testing.T) {
	nodes := extractJSONLD(sheinProductPageHTML)
	node := findJSONLDProduct(nodes)
	if node == nil {
		t.Fatal("没找到商品节点")
	}
	if !isJSONLDType(node, "ProductGroup") {
		t.Errorf("节点类型不对: %v", node["@type"])
	}

	src := &config.Source{Name: "shein", BaseURL: "https://us.shein.com"}
	p := productFromJSONLD(node, src, "https://us.shein.com")

	if p.Title != "SHEIN ICON Women Embroidered Bowknot Washed Denim Jeans" {
		t.Errorf("title = %q", p.Title)
	}
	if p.Brand != "SHEIN" {
		t.Errorf("brand = %q", p.Brand)
	}
	// 价格取所有变体的最低价，不是第一个变体的价格
	if p.Price != 20.71 {
		t.Errorf("price = %v, want 20.71（变体最低价）", p.Price)
	}
	if p.Currency != "USD" {
		t.Errorf("currency = %q", p.Currency)
	}
	if !p.StockKnown || p.Stock != 1 {
		t.Errorf("stock = %v known = %v, want 1/true", p.Stock, p.StockKnown)
	}
	if p.Image != "https://img.ltwebstatic.com/example.jpg" {
		t.Errorf("image = %q", p.Image)
	}
	if p.URL != "https://us.shein.com/dsbayvkj-p-33704388.html" {
		t.Errorf("url = %q", p.URL)
	}
}

func TestJSONLDBreadcrumbNotProduct(t *testing.T) {
	// 搜索页上只有面包屑这一种 JSON-LD，不能被当成商品
	html := `<html><head><script type="application/ld+json">
{"@context":"https://schema.org","@type":"BreadcrumbList","itemListElement":[]}
</script></head><body></body></html>`
	nodes := extractJSONLD(html)
	if len(nodes) != 1 {
		t.Fatalf("节点数 = %d, want 1", len(nodes))
	}
	if findJSONLDProduct(nodes) != nil {
		t.Error("面包屑被当成了商品")
	}
	if len(findJSONLDProducts(nodes)) != 0 {
		t.Error("面包屑被当成了商品列表")
	}
}

func TestJSONLDShapes(t *testing.T) {
	// 各种合法但少见的写法都不该崩，且要取到正确的值
	cases := []struct {
		name  string
		ld    string
		price float64
		brand string
		image string
		title string
	}{
		{
			name:  "offers 是数组",
			ld:    `{"@type":"Product","name":"A","offers":[null,{"price":"5","priceCurrency":"USD"}]}`,
			price: 5, brand: "", image: "", title: "A",
		},
		{
			name:  "offers 是 null",
			ld:    `{"@type":"Product","name":"A","brand":"SHEIN","offers":null}`,
			price: 0, brand: "SHEIN", image: "", title: "A",
		},
		{
			name:  "AggregateOffer 只有 lowPrice",
			ld:    `{"@type":"Product","name":"A","offers":{"@type":"AggregateOffer","lowPrice":"3.5"}}`,
			price: 3.5, brand: "", image: "", title: "A",
		},
		{
			name:  "@graph 里包着 Product",
			ld:    `{"@graph":[{"@type":"BreadcrumbList"},{"@type":"Product","name":"G","offers":{"price":"7"}}]}`,
			price: 7, brand: "", image: "", title: "G",
		},
		{
			name:  "@type 是数组",
			ld:    `{"@type":["Product"],"name":"A","image":[{"@type":"ImageObject","contentUrl":"https://i/x.jpg"}],"offers":{"price":"9"}}`,
			price: 9, brand: "", image: "https://i/x.jpg", title: "A",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			html := `<html><head><script type="application/ld+json">` + c.ld + `</script></head></html>`
			nodes := extractJSONLD(html)
			node := findJSONLDProduct(nodes)
			if node == nil {
				t.Fatal("没找到商品节点")
			}
			src := &config.Source{Name: "t", BaseURL: "https://example.com"}
			p := productFromJSONLD(node, src, "https://example.com")
			if p.Price != c.price {
				t.Errorf("price = %v, want %v", p.Price, c.price)
			}
			if p.Brand != c.brand {
				t.Errorf("brand = %q, want %q", p.Brand, c.brand)
			}
			if p.Image != c.image {
				t.Errorf("image = %q, want %q", p.Image, c.image)
			}
			if p.Title != c.title {
				t.Errorf("title = %q, want %q", p.Title, c.title)
			}
		})
	}
}

func TestJSONLDItemList(t *testing.T) {
	// 列表页形态：ItemList 的 elementList 里装着商品
	html := `<html><head><script type="application/ld+json">
{"@context":"https://schema.org","@type":"ItemList","elementList":[
 {"@type":"Product","name":"裙1","offers":{"price":"12.5","priceCurrency":"USD"}},
 {"@type":"Product","name":"裙2","offers":{"price":"15","priceCurrency":"USD"}}]}
</script></head></html>`
	src := &config.Source{Name: "demo", BaseURL: "https://example.com"}
	items := parseJSONLDList([]byte(html), src)
	if len(items) != 2 {
		t.Fatalf("商品数 = %d, want 2", len(items))
	}
	if items[0].Title != "裙1" || items[1].Title != "裙2" {
		t.Errorf("标题不对: %q / %q", items[0].Title, items[1].Title)
	}
	if items[0].Price != 12.5 {
		t.Errorf("price = %v", items[0].Price)
	}
}

func TestMergeJSONLD(t *testing.T) {
	list := models_product("列表页商品", 9.9, 100)
	detail := models_product("详情页商品", 7.9, 0)
	detail.Brand = "SHEIN"
	detail.Currency = "USD"

	// 默认只补空缺：价格保留列表页的，品牌/币种补上
	mergeJSONLD(&list, detail, false)
	if list.Title != "列表页商品" {
		t.Errorf("title = %q, 覆盖了列表页的值", list.Title)
	}
	if list.Price != 9.9 {
		t.Errorf("price = %v, 应保留列表页的值", list.Price)
	}
	if list.Brand != "SHEIN" || list.Currency != "USD" {
		t.Errorf("空缺没补上: brand=%q currency=%q", list.Brand, list.Currency)
	}

	// 覆盖模式：详情页的值优先
	list2 := models_product("列表页商品", 9.9, 100)
	mergeJSONLD(&list2, detail, true)
	if list2.Title != "详情页商品" || list2.Price != 7.9 {
		t.Errorf("覆盖模式没生效: title=%q price=%v", list2.Title, list2.Price)
	}
}

// models_product 造一个测试用的商品
func models_product(title string, price float64, sales int) models.Product {
	return models.Product{
		Title: title,
		Price: price,
		Sales: sales,
	}
}
