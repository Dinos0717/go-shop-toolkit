package adapter

import (
	"testing"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
)

// TestDigValueChainSkipsZero 验证回退链会跳过零值。
//
// 真实场景：Shein 无折扣时 discountPrice.amount 是 "0.00"，
// 实际售价在 salePrice.amount。回退链必须跳过 "0.00" 取到后面的值。
func TestDigValueChainSkipsZero(t *testing.T) {
	m := map[string]interface{}{
		"discountPrice": map[string]interface{}{"amount": "0.00"},
		"salePrice":     map[string]interface{}{"amount": "92.65"},
		"retailPrice":   map[string]interface{}{"amount": "93.57"},
	}

	v, ok := digValueChain(m, "discountPrice.amount|salePrice.amount|retailPrice.amount")
	if !ok {
		t.Fatal("expected a value")
	}
	if v.(string) != "92.65" {
		t.Errorf("got %v, want 92.65", v)
	}

	// 非零时取第一个
	v, ok = digValueChain(m, "retailPrice.amount|salePrice.amount")
	if !ok || v.(string) != "93.57" {
		t.Errorf("got %v, want 93.57", v)
	}

	// 全部为零时视为取不到
	zero := map[string]interface{}{"a": map[string]interface{}{"b": "0.00"}}
	if _, ok := digValueChain(zero, "a.b"); ok {
		t.Error("expected zero value to be skipped")
	}
}

// TestIsZeroNumber 确认小数不会被误判为零值
func TestIsZeroNumber(t *testing.T) {
	cases := map[string]bool{
		"0":     true,
		"0.00":  true,
		"0,00":  true,
		"0.0":   true,
		"4.9":   false,
		"39.90": false,
		"92.65": false,
		"":      false,
		"abc":   false,
	}
	for in, want := range cases {
		if got := isZeroNumber(in); got != want {
			t.Errorf("isZeroNumber(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestExtractEmbeddedJSON 验证从 HTML 中提取内嵌 JSON
func TestExtractEmbeddedJSON(t *testing.T) {
	html := `<html><script>var gbRawData = {"results":{"items":[{"id":"1"},{"id":"2"}]}};</script></html>`
	raw, err := extractEmbeddedJSON(html, "var gbRawData = ")
	if err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	root, err := parseEmbeddedJSON(html, "var gbRawData = ")
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	items := digItems(root, "results.items")
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if len(raw) == 0 {
		t.Error("expected raw json")
	}
}

// TestExtractEmbeddedJSONHandlesBracesInStrings 验证字符串里的花括号不会破坏配对
func TestExtractEmbeddedJSONHandlesBracesInStrings(t *testing.T) {
	html := `<script>var gbRawData = {"a":"}{","b":{"c":1}};</script>`
	root, err := parseEmbeddedJSON(html, "var gbRawData = ")
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	m := root.(map[string]interface{})
	if m["a"] != "}{" {
		t.Errorf("string value corrupted: %v", m["a"])
	}
}

// TestExtractEmbeddedJSONNotFound 找不到标记时明确报错
func TestExtractEmbeddedJSONNotFound(t *testing.T) {
	if _, err := parseEmbeddedJSON("<html>nothing</html>", "var gbRawData = "); err == nil {
		t.Error("expected error when marker missing")
	}
}

// TestDeriveID 验证从 URL 派生商品 ID
func TestDeriveID(t *testing.T) {
	cases := map[string]string{
		// "-p-559080414" 里的数字才是商品 id（goods_id），
		// 它和列表页内嵌 JSON 里的 goods_id 是同一个值。
		// 用整段 slug 派生的话，站点改了商品标题、slug 跟着变，
		// 同一件商品在下次快照里就换了个 ID，打分引擎认不出来、增速算不了。
		"https://us.shein.com/Avenya-Dress-p-559080414.html?x=1": "559080414",
		"https://example.com/p/1001":                             "1001",
		"https://example.com/goods/abc.html":                     "abc",
		"":                                                       "",
	}
	for in, want := range cases {
		if got := deriveID(in); got != want {
			t.Errorf("deriveID(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestEndpoints 验证主入口 + 备用入口的顺序
func TestEndpoints(t *testing.T) {
	s := &config.Source{
		APIURL:       "https://a.example/x",
		FallbackURLs: []string{"https://b.example/x", "https://c.example/x"},
	}
	eps := s.Endpoints()
	if len(eps) != 3 || eps[0] != "https://a.example/x" || eps[2] != "https://c.example/x" {
		t.Errorf("unexpected endpoints: %v", eps)
	}
}
