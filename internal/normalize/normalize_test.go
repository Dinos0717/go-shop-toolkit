package normalize

import "testing"

func TestPrice(t *testing.T) {
	cases := map[string]float64{
		"¥1,299.00": 1299,
		"￥ 1299 ":   1299,
		"1299元":     1299,
		"1,299":     1299,
		"299.50":    299.5,
		"":          0,
		"暂无报价":      0,
	}
	for in, want := range cases {
		if got := Price(in); got != want {
			t.Errorf("Price(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestSales(t *testing.T) {
	cases := map[string]int{
		"已售 3.5万件": 35000,
		"1.2万+":    12000,
		"已售1000+":  1000,
		"500":      500,
		"2万件":      20000,
		"无":        0,
	}
	for in, want := range cases {
		if got := Sales(in); got != want {
			t.Errorf("Sales(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestRating(t *testing.T) {
	cases := map[string]float64{
		"4.8分": 4.8,
		"4.8":  4.8,
		"96":   4.8,
		"0":    0,
	}
	for in, want := range cases {
		if got := Rating(in); got != want {
			t.Errorf("Rating(%q) = %v, want %v", in, got, want)
		}
	}
}
