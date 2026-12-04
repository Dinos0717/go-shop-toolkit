package adapter

import "strings"

// riskMarkers 是各站点风控挑战页常见的特征串。
// 挑战页通常返回 HTTP 200 但内容不是目标数据，只能靠内容特征识别。
var riskMarkers = []string{
	"risk/challenge",
	"captcha_type",
	"geetest",
	"slideCaptcha",
	"verifyCaptcha",
	"__risk_token",
	"Access Denied",
	"请求过于频繁",
	"访问受限",
}

// looksLikeRiskPage 判断响应内容是否像风控挑战页。
//
// 为什么要靠内容判断：很多站点被风控时返回 HTTP 200 + 一个验证码页面，
// 不重定向、不返回 4xx，只看状态码完全发现不了。
func looksLikeRiskPage(body string) bool {
	if len(body) > 200000 {
		// 超大页面通常是正常的商品列表，不可能是挑战页
		return false
	}
	for _, m := range riskMarkers {
		if strings.Contains(body, m) {
			return true
		}
	}
	return false
}
