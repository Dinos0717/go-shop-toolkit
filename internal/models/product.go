package models

import "time"

// Product 是一条商品信息流的统一模型。
// 所有站点适配器都必须把原始字段归一化成这个结构，
// 下游（存储 / 打分 / 导出）只认这一种格式。
type Product struct {
	Source      string `json:"source"` // 数据源标识，对应配置里的 name
	Site        string `json:"site"`   // 站点名，可选，用于多站点对比
	ProductID   string `json:"product_id"`
	Title       string `json:"title"`
	Brand       string `json:"brand,omitempty"`
	Category    string `json:"category,omitempty"`
	SubCategory string `json:"sub_category,omitempty"`

	Price         float64 `json:"price"`
	OriginalPrice float64 `json:"original_price,omitempty"`
	Currency      string  `json:"currency,omitempty"`

	Sales    int     `json:"sales,omitempty"`     // 累计销量
	Sales30d int     `json:"sales_30d,omitempty"` // 近 30 日销量
	Reviews  int     `json:"reviews,omitempty"`   // 评价数
	Rating   float64 `json:"rating,omitempty"`    // 评分 0-5
	Stock    int     `json:"stock,omitempty"`     // 库存 / 可售 SKU 数
	// StockKnown 表示站点确实提供了库存字段。
	// 为 false 时 Stock=0 只是"没采到"，不能当成"缺货"。
	StockKnown bool `json:"stock_known,omitempty"`
	// StockIsFlag 表示站点的 stock 是布尔标志（1=有货）而非数量。
	// 这时不能按数量解读，1 件不等于"库存紧张"。
	StockIsFlag bool `json:"stock_is_flag,omitempty"`

	Image string            `json:"image,omitempty"`
	URL   string            `json:"url,omitempty"`
	Shop  string            `json:"shop,omitempty"`
	Tags  []string          `json:"tags,omitempty"`
	Extra map[string]string `json:"extra,omitempty"`

	CollectedAt time.Time `json:"collected_at"`
}

// GMV 估算：销量 * 售价
func (p Product) GMV() float64 {
	return float64(p.Sales) * p.Price
}

// DiscountRate 折扣率：0.35 表示打了 35% 的折扣（即低至 3.5 折）
func (p Product) DiscountRate() float64 {
	if p.OriginalPrice <= 0 || p.Price <= 0 || p.OriginalPrice <= p.Price {
		return 0
	}
	return 1 - p.Price/p.OriginalPrice
}

// Scored 是带爆款评分的商品
type Scored struct {
	Product
	Score     float64            `json:"score"`     // 0-100 综合爆款分
	Breakdown map[string]float64 `json:"breakdown"` // 各维度加权贡献，用于可解释性
	Flags     []string           `json:"flags,omitempty"`
	Advice    string             `json:"advice,omitempty"`
}
