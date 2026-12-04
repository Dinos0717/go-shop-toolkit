package hot

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
	"github.com/Dinos0717/go-shop-toolkit/internal/models"
)

// Engine 爆款检测引擎
type Engine struct {
	cfg config.HotConfig
}

// New 创建引擎
func New(cfg config.HotConfig) *Engine {
	// 兜底默认值。config.Load 会填一遍，但 HotConfig 也可能被代码直接构造，
	// 这时归一化刻度为 0 会让所有维度得 0 分。
	if cfg.SalesScale <= 0 {
		cfg.SalesScale = 100000
	}
	if cfg.GMVScale <= 0 {
		cfg.GMVScale = 10000000
	}
	if cfg.VelocityScale <= 0 {
		cfg.VelocityScale = 1000
	}
	if cfg.ConversionScale <= 0 {
		cfg.ConversionScale = 1.0
	}
	if cfg.MinVelocityGapHours <= 0 {
		cfg.MinVelocityGapHours = 6
	}
	return &Engine{cfg: cfg}
}

// sig 是一条商品的原始信号，在归一化之前计算
type sig struct {
	p         models.Product
	sales     float64
	velocity  float64
	gmv       float64
	conv      float64
	convOK    bool
	disc      float64
	rating    float64
	fresh     float64
	prevSales int
	prevPrice float64
}

// Score 对一批商品打分。
// history 为上一次采集的快照（可为空），用于计算销量增速。
func (e *Engine) Score(products []models.Product, history []models.Product) []models.Scored {
	prev := map[string]models.Product{}
	for _, h := range history {
		key := keyOf(h)
		if key != "" {
			prev[key] = h
		}
	}

	w := e.cfg.Weights
	weightSum := w.Sales + w.Velocity + w.GMV + w.Conversion + w.Discount + w.Rating + w.Freshness
	if weightSum <= 0 {
		weightSum = 1
	}

	// 全局判定这批数据是否带销量。
	// 有些站点（如 Shein 欧区）根本不暴露销量字段，只有评论数；
	// 这时销量维度的权重需要让位给评论数，否则所有商品在该维度都得 0 分。
	hasSales := false
	for _, p := range products {
		if p.Sales > 0 {
			hasSales = true
			break
		}
	}
	if !hasSales {
		// 销量权重让给成交深度（评论数）
		w.Sales = w.Conversion
		w.Conversion = 0
		weightSum = w.Sales + w.Velocity + w.GMV + w.Conversion + w.Discount + w.Rating + w.Freshness
		if weightSum <= 0 {
			weightSum = 1
		}
	}

	// ---- 第一遍：算原始信号 ----
	var sigs []sig
	now := time.Now()

	for _, p := range products {
		// 销量门槛只在数据确实带销量时生效。
		// 站点不暴露销量时（如 Shein 欧区），用销量门槛会把所有商品滤光。
		if hasSales && e.cfg.MinSales > 0 && p.Sales < e.cfg.MinSales && p.Sales30d < e.cfg.MinSales {
			continue
		}
		if e.cfg.MinReviews > 0 && p.Reviews < e.cfg.MinReviews {
			continue
		}

		s := sig{p: p}

		// 销量增速：用历史快照对比
		if old, ok := prev[keyOf(p)]; ok {
			s.prevSales = old.Sales
			s.prevPrice = old.Price
			// 用实际间隔的小时数算，不取整到天。
			// 一天内反复运行调试时，两次快照可能只隔几十分钟，
			// 若按 1 天摊算会把销量增量严重高估成「日增」。
			hours := now.Sub(old.CollectedAt).Hours()
			minGap := float64(e.cfg.MinVelocityGapHours)
			if minGap <= 0 {
				minGap = 6
			}
			if hours >= minGap {
				// 用小数天做外推：6 小时的增量按 0.25 天摊算，
				// 等于换算成日增速。最小间隔门槛限制了放大倍数。
				days := hours / 24
				if delta := p.Sales - old.Sales; delta > 0 {
					s.velocity = float64(delta) / days
				}
			}
		}

		s.sales = float64(p.Sales)
		s.gmv = p.GMV()

		// 转化率 = 评论数 / 销量。
		//
		// 必须做两件事，否则这个维度会反过来主导排名：
		//  1. 销量太小时转化率不稳定（1000 销量 / 1001 评论 = 100%），
		//     所以只在销量达到一定量级后才计入；
		//  2. 评论数被站点封顶时（Shein 封顶 1001）分母失真，
		//     封顶商品的转化率不可信，直接不计入。
		minSales := e.cfg.MinSalesForConversion
		if minSales <= 0 {
			minSales = 500
		}
		if p.Sales >= minSales && !reviewsCapped(p, e.cfg.ReviewsCap) {
			s.conv = float64(p.Reviews) / float64(p.Sales)
			s.convOK = true
		}

		s.disc = p.DiscountRate()
		s.rating = p.Rating
		if s.prevSales == 0 && p.Sales > 0 {
			s.fresh = 1.0 // 首次出现，视为新品
		}
		sigs = append(sigs, s)
	}

	if len(sigs) == 0 {
		return nil
	}

	// ---- 第二遍：按固定刻度归一化 ----
	//
	// 用配置里的绝对刻度（sales_scale 等），而不是按批次自适应。
	// 按批次自适应会让同一个商品在不同批次得到不同分数，
	// 跨次运行无法比较，min_score 阈值也失去意义。
	// 各站点的量级不同，所以刻度做成可配置：Shein 封顶 10000 就设 10000。
	salesScale := e.cfg.SalesScale
	gmvScale := e.cfg.GMVScale
	velScale := e.cfg.VelocityScale
	convScale := e.cfg.ConversionScale
	// 无销量时用评论数作深度信号，刻度跟评论数封顶值一致
	revScale := float64(e.cfg.ReviewsCap)
	if revScale <= 0 {
		revScale = 1000
	}

	var scored []models.Scored
	for _, s := range sigs {
		dSales := 0.0
		if hasSales {
			dSales = clamp(logNorm(s.sales, salesScale), 0, 1)
		}
		dVel := clamp(logNorm(s.velocity, velScale), 0, 1)
		dGMV := clamp(logNorm(s.gmv, gmvScale), 0, 1)
		dConv := 0.0
		if s.convOK {
			dConv = clamp(s.conv/convScale, 0, 1)
		}
		dDisc := clamp(s.disc/0.7, 0, 1)
		dRating := clamp((s.rating-3.0)/2.0, 0, 1)
		dFresh := s.fresh

		// 无销量数据时，用评论深度作为成交热度的替代信号
		if !hasSales {
			dSales = clamp(logNorm(float64(s.p.Reviews), revScale), 0, 1)
			if s.gmv == 0 {
				// GMV 无法计算时用「评论数 × 售价」近似
				dGMV = clamp(logNorm(float64(s.p.Reviews)*s.p.Price, gmvScale), 0, 1)
			}
		}

		// 维度按固定顺序累加：Go 的 map 迭代顺序随机，若直接遍历 map 求和，
		// 浮点累加顺序不同会产生末位差异，导致同分商品的排序在多次运行间漂移。
		dims := []struct {
			key   string
			score float64
		}{
			{"sales", w.Sales * dSales},
			{"velocity", w.Velocity * dVel},
			{"gmv", w.GMV * dGMV},
			{"conversion", w.Conversion * dConv},
			{"discount", w.Discount * dDisc},
			{"rating", w.Rating * dRating},
			{"freshness", w.Freshness * dFresh},
		}
		b := make(map[string]float64, len(dims))
		total := 0.0
		for _, d := range dims {
			b[d.key] = d.score
			total += d.score
		}
		score := total / weightSum * 100

		sc := models.Scored{Product: s.p, Score: score, Breakdown: b}
		sc.Flags = e.flags(s.p, s.prevSales, s.prevPrice, s.velocity, hasSales, s.convOK)
		sc.Advice = advice(sc, s.p, hasSales, s.convOK)
		scored = append(scored, sc)
	}

	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		// 同分时按 GMV 再按 ID 兜底，保证多次运行榜单顺序完全一致
		if scored[i].GMV() != scored[j].GMV() {
			return scored[i].GMV() > scored[j].GMV()
		}
		return keyOf(scored[i].Product) < keyOf(scored[j].Product)
	})

	// 分数门槛过滤
	if e.cfg.MinScore > 0 {
		filtered := scored[:0]
		for _, s := range scored {
			if s.Score >= e.cfg.MinScore {
				filtered = append(filtered, s)
			}
		}
		scored = filtered
	}

	if e.cfg.TopN > 0 && len(scored) > e.cfg.TopN {
		scored = scored[:e.cfg.TopN]
	}
	return scored
}

// logNorm 对数归一化：把 v 映射到 0-1，scale 是该维度的满刻度值。
//
// 用 log1p 是因为销量/GMV 的分布是长尾的——线性映射会让绝大多数商品
// 挤在下半段，头部爆款和腰部商品拉不开差距。
func logNorm(v, scale float64) float64 {
	if v <= 0 || scale <= 0 {
		return 0
	}
	return math.Log1p(v) / math.Log1p(scale)
}

// reviewsCapped 判断评论数是否被站点封顶。
// 封顶时评论/销量的比值失真，不能当转化率用。
func reviewsCapped(p models.Product, cap int) bool {
	if cap <= 0 {
		return false
	}
	return p.Reviews >= cap
}

// flags 生成可读的爆款标签
func (e *Engine) flags(p models.Product, prevSales int, prevPrice, velocity float64, hasSales, convOK bool) []string {
	var f []string
	if hasSales {
		if p.Sales >= 1000 {
			f = append(f, "高销")
		}
		if velocity >= 50 {
			f = append(f, fmt.Sprintf("日增%.0f件", velocity))
		}
		if prevSales == 0 && p.Sales > 0 {
			f = append(f, "新品")
		}
	} else {
		// 无销量时改用评论深度描述成交热度
		if p.Reviews >= 500 {
			f = append(f, "高评论")
		}
	}
	if p.DiscountRate() >= 0.4 {
		f = append(f, fmt.Sprintf("深折%.0f%%", p.DiscountRate()*100))
	}
	if p.StockKnown {
		if p.Stock == 0 {
			f = append(f, "缺货")
		} else if !p.StockIsFlag && p.Stock < 50 {
			// stock 是布尔标志时（1=有货）不能按数量解读
			f = append(f, "库存紧张")
		}
	}
	if p.Rating >= 4.8 && p.Reviews >= 100 {
		f = append(f, "口碑好")
	}
	if !convOK && p.Reviews > 0 && hasSales {
		f = append(f, "转化率失真")
	}
	if prevPrice > 0 && p.Price > 0 {
		delta := (p.Price - prevPrice) / prevPrice
		if delta <= -0.15 {
			f = append(f, "降价")
		} else if delta >= 0.15 {
			f = append(f, "涨价")
		}
	}
	return f
}

// advice 基于数据给一句选品建议
func advice(s models.Scored, p models.Product, hasSales, convOK bool) string {
	if !hasSales {
		// 站点不暴露销量时，建议措辞要更保守
		switch {
		case s.Score >= 70 && p.DiscountRate() >= 0.3:
			return "评论深度高+打折，值得跟款（注意：该站无销量数据）"
		case s.Score >= 70:
			return "评论深度高，优先排期（注意：该站无销量数据）"
		case s.Score >= 50:
			return "中等热度，建议小批量测试"
		default:
			return "暂不推荐"
		}
	}
	switch {
	case s.Score >= 70 && p.DiscountRate() >= 0.3:
		return "强爆款+打折，适合跟款/备货"
	case s.Score >= 70:
		return "强爆款，建议优先排期"
	case s.Score >= 50 && p.StockKnown && !p.StockIsFlag && p.Stock > 0 && p.Stock < 100:
		return "中等爆款且库存有限，可小批量试单"
	case s.Score >= 50:
		return "中等爆款，建议小批量测试"
	case s.Score >= 30:
		return "潜力款，观察 1-2 个周期再决定"
	default:
		return "暂不推荐"
	}
}

func keyOf(p models.Product) string {
	if p.ProductID != "" {
		return p.Source + "|" + p.ProductID
	}
	return p.Source + "|" + p.URL
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
