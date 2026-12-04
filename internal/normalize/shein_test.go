package normalize

import "testing"

// TestSheinSalesLabel 覆盖 Shein 销量标签的实际格式。
// 站点展示形如 "6.8k+ sold" / "10k+ sold" / "100+ sold"。
func TestSheinSalesLabel(t *testing.T) {
	cases := map[string]int{
		"6.8k+ sold": 6800,
		"10k+ sold":  10000,
		"100+ sold":  100,
		"1.2k+ sold": 1200,
		"500+ sold":  500,
		"2.3k sold":  2300,
		"1.2万":       12000,
		"3.5万件":      35000,
		"1 sold":     1,
		"sold":       0,
		"":           0,
	}
	for in, want := range cases {
		if got := Sales(in); got != want {
			t.Errorf("Sales(%q) = %v, want %v", in, got, want)
		}
	}
}

// TestSalesNoUnitNoSuffix 确认纯数字与中文单位混合场景
func TestSalesNoUnitNoSuffix(t *testing.T) {
	if got := Sales("1234"); got != 1234 {
		t.Errorf("Sales(1234) = %v", got)
	}
	if got := Sales("已售 3.5万件"); got != 35000 {
		t.Errorf("Sales(已售 3.5万件) = %v", got)
	}
}
