package hot

import (
	"fmt"
	"testing"
	"time"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
)

func sheinCfg() config.HotConfig {
	return config.HotConfig{
		WindowDays:            7,
		TopN:                  100,
		MinSales:              1000,
		MinSalesForConversion: 3000,
		ReviewsCap:            1001,
		MinVelocityGapHours:   6,
		Weights: config.HotWeights{
			Sales: 0.30, Velocity: 0.20, GMV: 0.25,
			Conversion: 0.15, Discount: 0.05, Rating: 0.03, Freshness: 0.02,
		},
	}
}

// TestCappedReviewsDoNotInflateConversion 验证评论封顶的商品不靠虚高转化率上榜。
//
// 真实场景（Shein）：一个销量 1000、评论 1001（封顶）的商品，
// 转化率算出 100%，在旧模型里直接排到第一，把真爆款挤下去。
func TestCappedReviewsDoNotInflateConversion(t *testing.T) {
	products := []models.Product{
		// 低销量 + 封顶评论：转化率虚高
		{Source: "s", ProductID: "low", Title: "低销量封顶", Price: 20, Sales: 1000, Reviews: 1001, Rating: 4.8},
		// 真爆款：销量高、评论正常
		{Source: "s", ProductID: "hot", Title: "真爆款", Price: 30, Sales: 10000, Reviews: 900, Rating: 4.7},
	}
	scored := New(sheinCfg()).Score(products, nil)
	if len(scored) != 2 {
		t.Fatalf("expected 2, got %d", len(scored))
	}
	if scored[0].ProductID != "hot" {
		t.Errorf("expected hot ranked first, got %s (score %.1f vs %.1f)",
			scored[0].ProductID, scored[0].Score, scored[1].Score)
	}
	// 封顶商品的 conversion 维度必须是 0
	for _, s := range scored {
		if s.ProductID == "low" && s.Breakdown["conversion"] != 0 {
			t.Errorf("capped product should have 0 conversion contribution, got %v",
				s.Breakdown["conversion"])
		}
	}
}

// TestLowSalesExcludedFromConversion 验证销量低于门槛时不计转化率
func TestLowSalesExcludedFromConversion(t *testing.T) {
	products := []models.Product{
		{Source: "s", ProductID: "a", Price: 20, Sales: 1000, Reviews: 900, Rating: 4.8},
	}
	scored := New(sheinCfg()).Score(products, nil)
	if len(scored) != 1 {
		t.Fatalf("expected 1, got %d", len(scored))
	}
	if scored[0].Breakdown["conversion"] != 0 {
		t.Errorf("low-sales product should have 0 conversion contribution, got %v",
			scored[0].Breakdown["conversion"])
	}
}

// TestVelocityNeedsMinimumGap 验证间隔太近时不产生假增速。
//
// 一天内反复运行调试时，两次快照可能只隔几十分钟，
// 把销量增量当成日增会严重高估。
func TestVelocityNeedsMinimumGap(t *testing.T) {
	now := time.Now()
	products := []models.Product{
		{Source: "s", ProductID: "a", Price: 20, Sales: 5000, Reviews: 400, CollectedAt: now},
	}
	// 30 分钟前的快照：增量 500，但只过了 0.02 天
	history := []models.Product{
		{Source: "s", ProductID: "a", Price: 20, Sales: 4500, CollectedAt: now.Add(-30 * time.Minute)},
	}
	scored := New(sheinCfg()).Score(products, history)
	if len(scored) != 1 {
		t.Fatalf("expected 1, got %d", len(scored))
	}
	if scored[0].Breakdown["velocity"] != 0 {
		t.Errorf("expected no velocity for 30min gap, got %v", scored[0].Breakdown["velocity"])
	}
	for _, f := range scored[0].Flags {
		if len(f) > 2 && f[:2] == "日增" {
			t.Errorf("unexpected velocity flag: %v", scored[0].Flags)
		}
	}
}

// TestVelocityWithSufficientGap 验证间隔够长时正常算日增
func TestVelocityWithSufficientGap(t *testing.T) {
	now := time.Now()
	products := []models.Product{
		{Source: "s", ProductID: "a", Price: 20, Sales: 5500, Reviews: 400, CollectedAt: now},
	}
	history := []models.Product{
		{Source: "s", ProductID: "a", Price: 20, Sales: 5000, CollectedAt: now.Add(-24 * time.Hour)},
	}
	scored := New(sheinCfg()).Score(products, history)
	if len(scored) != 1 {
		t.Fatalf("expected 1, got %d", len(scored))
	}
	if scored[0].Breakdown["velocity"] <= 0 {
		t.Errorf("expected positive velocity, got %v", scored[0].Breakdown["velocity"])
	}
}

// TestNoSalesDataUsesReviewDepth 验证站点不暴露销量时改用评论深度
func TestNoSalesDataUsesReviewDepth(t *testing.T) {
	products := []models.Product{
		{Source: "s", ProductID: "a", Title: "评论多", Price: 20, Reviews: 1000, Rating: 4.8},
		{Source: "s", ProductID: "b", Title: "评论少", Price: 20, Reviews: 10, Rating: 4.5},
	}
	scored := New(sheinCfg()).Score(products, nil)
	if len(scored) != 2 {
		t.Fatalf("expected 2, got %d", len(scored))
	}
	if scored[0].ProductID != "a" {
		t.Errorf("expected a first, got %s", scored[0].ProductID)
	}
	// 无销量时不应出现"高销"标签
	for _, f := range scored[0].Flags {
		if f == "高销" {
			t.Errorf("unexpected 高销 flag without sales data: %v", scored[0].Flags)
		}
	}
}

// TestStockFlagNotTreatedAsQuantity 验证 stock 是布尔标志时不误报"库存紧张"
func TestStockFlagNotTreatedAsQuantity(t *testing.T) {
	products := []models.Product{
		{Source: "s", ProductID: "a", Price: 20, Sales: 5000, Reviews: 400,
			Stock: 1, StockKnown: true, StockIsFlag: true},
	}
	scored := New(sheinCfg()).Score(products, nil)
	for _, f := range scored[0].Flags {
		if f == "库存紧张" {
			t.Errorf("unexpected 库存紧张 for flag-style stock: %v", scored[0].Flags)
		}
	}
}

// TestScoreIsStableAcrossBatches 验证分数只取决于商品本身，不受同批次其它商品影响。
//
// 这是固定刻度归一化的核心目的：按批次自适应的话，同一个商品
// 在不同批次会得到不同分数，跨次运行无法比较，min_score 阈值也失去意义。
func TestScoreIsStableAcrossBatches(t *testing.T) {
	target := models.Product{
		Source: "s", ProductID: "target", Price: 25, Sales: 5000, Reviews: 400, Rating: 4.6,
	}
	others := make([]models.Product, 0, 50)
	for i := 0; i < 50; i++ {
		others = append(others, models.Product{
			Source: "s", ProductID: fmt.Sprintf("other-%d", i),
			Price: float64(10 + i*3), Sales: 1000 + i*500,
			Reviews: 100 + i*20, Rating: 4.0 + float64(i%10)/10,
		})
	}

	// 批次 A：只有目标商品
	alone := New(sheinCfg()).Score([]models.Product{target}, nil)
	// 批次 B：目标商品 + 50 个其它商品
	mixed := New(sheinCfg()).Score(append([]models.Product{target}, others...), nil)

	if len(alone) != 1 || len(mixed) == 0 {
		t.Fatalf("unexpected scoring result: %d / %d", len(alone), len(mixed))
	}

	var mixedTarget float64
	for _, s := range mixed {
		if s.ProductID == "target" {
			mixedTarget = s.Score
		}
	}
	if mixedTarget == 0 {
		t.Fatal("target not found in mixed batch")
	}
	if diff := alone[0].Score - mixedTarget; diff > 0.001 || diff < -0.001 {
		t.Errorf("score should not depend on batch composition: alone=%.4f mixed=%.4f",
			alone[0].Score, mixedTarget)
	}
}

// TestRankingFollowsSales 验证高销量商品排在前面
func TestRankingFollowsSales(t *testing.T) {
	products := []models.Product{
		{Source: "s", ProductID: "low", Price: 25, Sales: 1100, Reviews: 80, Rating: 4.5},
		{Source: "s", ProductID: "mid", Price: 25, Sales: 5000, Reviews: 400, Rating: 4.5},
		{Source: "s", ProductID: "high", Price: 25, Sales: 9900, Reviews: 800, Rating: 4.5},
	}
	scored := New(sheinCfg()).Score(products, nil)
	if len(scored) != 3 {
		t.Fatalf("expected 3, got %d", len(scored))
	}
	if scored[0].ProductID != "high" || scored[2].ProductID != "low" {
		t.Errorf("unexpected ranking: %s, %s, %s",
			scored[0].ProductID, scored[1].ProductID, scored[2].ProductID)
	}
}
