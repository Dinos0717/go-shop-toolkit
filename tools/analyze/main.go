package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

type Product struct {
	Source     string  `json:"source"`
	ProductID  string  `json:"product_id"`
	Title      string  `json:"title"`
	Brand      string  `json:"brand"`
	Category   string  `json:"category"`
	Price      float64 `json:"price"`
	Original   float64 `json:"original_price"`
	Sales      int     `json:"sales"`
	Reviews    int     `json:"reviews"`
	Rating     float64 `json:"rating"`
	Stock      int     `json:"stock"`
	StockKnown bool    `json:"stock_known"`
}

type Scored struct {
	Product
	Score     float64            `json:"score"`
	Breakdown map[string]float64 `json:"breakdown"`
	Flags     []string           `json:"flags"`
	Advice    string             `json:"advice"`
}

func loadJSONL(path string) []Product {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	var out []Product
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		var p Product
		if err := json.Unmarshal(sc.Bytes(), &p); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func main() {
	all := loadJSONL(`C:\Users\40603\go-shop-toolkit\data\shein\products.jsonl`)
	fmt.Printf("总条数: %d\n\n", len(all))

	// 封顶统计
	cappedReviews, cappedSales := 0, 0
	maxRev, maxSales := 0, 0
	for _, p := range all {
		if p.Reviews >= 1001 {
			cappedReviews++
		}
		if p.Sales >= 10000 {
			cappedSales++
		}
		if p.Reviews > maxRev {
			maxRev = p.Reviews
		}
		if p.Sales > maxSales {
			maxSales = p.Sales
		}
	}
	fmt.Printf("评论封顶(>=1001): %d 条 (%.0f%%)\n", cappedReviews, float64(cappedReviews)*100/float64(len(all)))
	fmt.Printf("销量封顶(>=10000): %d 条 (%.0f%%)\n", cappedSales, float64(cappedSales)*100/float64(len(all)))
	fmt.Printf("最大评论数: %d, 最大销量: %d\n\n", maxRev, maxSales)

	// conversion 分布
	fmt.Println("=== conversion (reviews/sales) 分布 ===")
	type bucket struct {
		name   string
		lo, hi int
	}
	buckets := []bucket{
		{"0 (无评论)", 0, 0}, {"0-10%", 1, 9}, {"10-30%", 10, 29},
		{"30-60%", 30, 59}, {"60-100%", 60, 100}, {">100% (异常)", 101, 9999},
	}
	counts := make([]int, len(buckets))
	for _, p := range all {
		if p.Sales == 0 {
			continue
		}
		c := p.Reviews * 100 / p.Sales
		for i, b := range buckets {
			if c >= b.lo && c <= b.hi {
				counts[i]++
			}
		}
	}
	for i, b := range buckets {
		fmt.Printf("  %-14s %d\n", b.name, counts[i])
	}

	// 销量分档
	fmt.Println("\n=== 销量分档 ===")
	salesBuckets := []struct {
		name   string
		lo, hi int
	}{
		{"<1000", 0, 999}, {"1000-2999", 1000, 2999}, {"3000-5999", 3000, 5999},
		{"6000-8999", 6000, 8999}, {"9000-9999", 9000, 9999}, {"10000 (封顶)", 10000, 999999},
	}
	for _, b := range salesBuckets {
		n := 0
		for _, p := range all {
			if p.Sales >= b.lo && p.Sales <= b.hi {
				n++
			}
		}
		fmt.Printf("  %-14s %d\n", b.name, n)
	}

	// 爆款榜 top20 分析
	fmt.Println("\n=== 爆款榜 top20 明细 ===")
	raw, err := os.ReadFile(`C:\Users\40603\go-shop-toolkit\data\shein\hot_hot.json`)
	if err != nil {
		panic(err)
	}
	var scored []Scored
	if err := json.Unmarshal(raw, &scored); err != nil {
		panic(err)
	}
	fmt.Printf("%-3s %-6s %-8s %-8s %-8s %-6s %-10s %s\n", "#", "分数", "销量", "评论", "价格", "评分", "转化率", "conversion得分")
	for i, s := range scored {
		if i >= 20 {
			break
		}
		conv := 0.0
		if s.Sales > 0 {
			conv = float64(s.Reviews) * 100 / float64(s.Sales)
		}
		fmt.Printf("%-3d %-6.1f %-8d %-8d %-8.2f %-6.2f %-10.1f %.4f\n",
			i+1, s.Score, s.Sales, s.Reviews, s.Price, s.Rating, conv, s.Breakdown["conversion"])
	}

	// 分数集中度
	var scores []float64
	for _, s := range scored {
		scores = append(scores, s.Score)
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(scores)))
	if len(scores) > 0 {
		fmt.Printf("\n分数: top=%.1f  p25=%.1f  median=%.1f  min=%.1f  极差=%.1f\n",
			scores[0], scores[len(scores)/4], scores[len(scores)/2], scores[len(scores)-1],
			scores[0]-scores[len(scores)-1])
	}
}
