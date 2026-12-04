package hot

import (
	"strings"
	"testing"
	"time"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
)

func TestScoreRanksHotItemsHigher(t *testing.T) {
	cfg := config.HotConfig{
		WindowDays: 7,
		TopN:       10,
		Weights: config.HotWeights{
			Sales: 0.35, Velocity: 0.25, GMV: 0.2,
			Conversion: 0.1, Discount: 0.05, Rating: 0.03, Freshness: 0.02,
		},
	}
	now := time.Now()
	products := []models.Product{
		{
			Source: "demo", ProductID: "hot1", Title: "爆款连衣裙",
			Price: 129.9, OriginalPrice: 259.0, Sales: 35000, Reviews: 21000,
			Rating: 4.8, CollectedAt: now,
		},
		{
			Source: "demo", ProductID: "cold", Title: "滞销衬衫",
			Price: 39.9, Sales: 12, Reviews: 3, Rating: 3.9, CollectedAt: now,
		},
	}
	// 上次快照：爆款款当时只有 1000 销量，冷款 12
	history := []models.Product{
		{Source: "demo", ProductID: "hot1", Sales: 1000, Price: 129.9, CollectedAt: now.Add(-7 * 24 * time.Hour)},
		{Source: "demo", ProductID: "cold", Sales: 12, Price: 39.9, CollectedAt: now.Add(-7 * 24 * time.Hour)},
	}

	e := New(cfg)
	scored := e.Score(products, history)
	if len(scored) != 2 {
		t.Fatalf("expected 2 scored, got %d", len(scored))
	}
	if scored[0].ProductID != "hot1" {
		t.Errorf("expected hot1 ranked first, got %s", scored[0].ProductID)
	}
	if scored[0].Score <= scored[1].Score {
		t.Errorf("hot score %v should exceed cold score %v", scored[0].Score, scored[1].Score)
	}
	if scored[0].Score > 100 {
		t.Errorf("score %v exceeds 100", scored[0].Score)
	}

	// 爆款应带上增速标签
	found := false
	for _, f := range scored[0].Flags {
		if strings.HasPrefix(f, "日增") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected velocity flag, got %v", scored[0].Flags)
	}
	// 没采到库存字段时不应误报缺货
	for _, f := range scored[0].Flags {
		if f == "缺货" {
			t.Errorf("unexpected 缺货 flag for unknown stock: %v", scored[0].Flags)
		}
	}
}

func TestScoreFreshnessFlag(t *testing.T) {
	cfg := config.HotConfig{
		WindowDays: 7, TopN: 10,
		Weights: config.HotWeights{
			Sales: 0.35, Velocity: 0.25, GMV: 0.2,
			Conversion: 0.1, Discount: 0.05, Rating: 0.03, Freshness: 0.02,
		},
	}
	products := []models.Product{
		{Source: "demo", ProductID: "new1", Title: "新品", Price: 59, Sales: 200, CollectedAt: time.Now()},
	}
	scored := New(cfg).Score(products, nil)
	if len(scored) != 1 {
		t.Fatalf("expected 1, got %d", len(scored))
	}
	found := false
	for _, f := range scored[0].Flags {
		if f == "新品" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected 新品 flag, got %v", scored[0].Flags)
	}
}

func TestScoreFiltersLowSales(t *testing.T) {
	cfg := config.HotConfig{
		MinSales: 100, TopN: 10,
		Weights: config.HotWeights{Sales: 1},
	}
	products := []models.Product{
		{Source: "demo", ProductID: "a", Title: "低", Price: 10, Sales: 5},
		{Source: "demo", ProductID: "b", Title: "高", Price: 10, Sales: 500},
	}
	scored := New(cfg).Score(products, nil)
	if len(scored) != 1 || scored[0].ProductID != "b" {
		t.Fatalf("expected only b, got %+v", scored)
	}
}
