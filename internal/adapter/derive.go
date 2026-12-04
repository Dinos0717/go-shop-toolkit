package adapter

import (
	"net/url"
	"regexp"
	"strings"
)

// goodsIDPattern 匹配 "-p-123456" 形式的商品 id。
//
// Shein/ASOS 这类站点都用这个写法，末尾的数字就是商品的 goods_id，
// 和列表页内嵌 JSON 里的 goods_id 是同一个值——详情页和列表页能对上，
// 打分引擎才能跨快照认出同一件商品。
var goodsIDPattern = regexp.MustCompile(`-p-(\d+)`)

// deriveID 从商品 URL 派生一个稳定 ID。
// 站点没提供显式 product_id 时的兜底，保证打分引擎能跨快照匹配同一商品。
func deriveID(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	// 优先取 "-p-123456" 里的数字，那才是真正的商品 id
	if m := goodsIDPattern.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	// 优先取路径最后一段里像 ID 的部分（去掉扩展名）
	path := strings.Trim(u.Path, "/")
	if path == "" {
		return ""
	}
	segments := strings.Split(path, "/")
	last := segments[len(segments)-1]
	if i := strings.IndexAny(last, "?"); i >= 0 {
		last = last[:i]
	}
	// 去掉常见文件扩展名
	for _, ext := range []string{".html", ".htm", ".php", ".aspx", ".json"} {
		last = strings.TrimSuffix(last, ext)
	}
	if last == "" {
		last = path
	}
	return last
}
