package adapter

import (
	"net/url"
	"strings"
)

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
