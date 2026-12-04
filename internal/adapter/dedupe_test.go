package adapter

import (
	"testing"

	"github.com/Dinos0717/go-shop-toolkit/internal/models"
)

// TestDedupe 验证重复商品被合并，且保留后来的（更新的）数据
func TestDedupe(t *testing.T) {
	items := []models.Product{
		{Source: "s", ProductID: "1", Title: "旧", Price: 10, Sales: 100},
		{Source: "s", ProductID: "2", Title: "另一个", Price: 20, Sales: 50},
		{Source: "s", ProductID: "1", Title: "新", Price: 12, Sales: 300},
	}
	out := dedupe(items)
	if len(out) != 2 {
		t.Fatalf("expected 2 after dedupe, got %d", len(out))
	}
	// 保留后来者
	if out[0].Title != "新" || out[0].Sales != 300 {
		t.Errorf("expected later record kept, got %+v", out[0])
	}
	// 顺序保持：先出现的 ID 位置不变
	if out[1].ProductID != "2" {
		t.Errorf("unexpected order: %v", out)
	}
}

// TestDedupeDistinctSources 验证不同数据源之间不会误去重
func TestDedupeDistinctSources(t *testing.T) {
	items := []models.Product{
		{Source: "a", ProductID: "1"},
		{Source: "b", ProductID: "1"},
	}
	if got := dedupe(items); len(got) != 2 {
		t.Errorf("expected 2, got %d", len(got))
	}
}

// TestDedupeFallsBackToURL 验证没有 ID 时用 URL 去重
func TestDedupeFallsBackToURL(t *testing.T) {
	items := []models.Product{
		{Source: "s", URL: "https://x.com/p/1", Title: "A"},
		{Source: "s", URL: "https://x.com/p/1", Title: "B"},
	}
	if got := dedupe(items); len(got) != 1 {
		t.Errorf("expected 1, got %d", len(got))
	}
}
