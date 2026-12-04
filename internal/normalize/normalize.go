package normalize

import (
	"regexp"
	"strconv"
	"strings"
)

// numRe 匹配数字并捕获紧跟其后���中文量级单位。
// 顺序很重要：先匹配数字，再看单位是否在数字后紧邻位置。
var numRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*([万亿千kKwW]?)`)

var priceRe = regexp.MustCompile(`(\d[\d,]*)(?:\.(\d+))?`)

// Price 从任意文本里抽取价格。处理 "¥1,299.00" "1299元" "￥ 1299 " 等。
// 逗号按千分位剔除，小数点保留为小数部分。
func Price(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	m := priceRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	intPart := strings.ReplaceAll(m[1], ",", "")
	if intPart == "" {
		return 0
	}
	v, err := strconv.ParseFloat(intPart, 64)
	if err != nil {
		return 0
	}
	if m[2] != "" {
		frac, err := strconv.ParseFloat("0."+m[2], 64)
		if err == nil {
			v += frac
		}
	}
	return v
}

// Sales 抽取销量/件数。处理 "已售 3.5万件" "1.2万+" "已售1000+" 等。
func Sales(s string) int {
	v := num(s)
	if v < 0 {
		return 0
	}
	return int(v + 0.5)
}

// Float 抽取普通浮点数字（评分等）
func Float(s string) float64 {
	return num(s)
}

// num 抽取数字并应用中文量级
func num(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	m := numRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	switch strings.ToLower(m[2]) {
	case "万", "w":
		v *= 10000
	case "亿":
		v *= 100000000
	case "千", "k":
		v *= 1000
	}
	return v
}

// Rating 归一化评分到 0-5，兼容 "4.8分" "4.8" "98%" 这类
func Rating(s string) float64 {
	v := num(s)
	if v <= 0 {
		return 0
	}
	if v > 5 {
		// 可能是百分制
		if v <= 100 {
			return v / 20
		}
		return 0
	}
	return v
}
