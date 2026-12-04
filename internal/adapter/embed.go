package adapter

import (
	"encoding/json"
	"fmt"
	"strings"
)

// extractEmbeddedJSON 从 HTML 中提取以 marker 开头的那段 JSON。
//
// 现在的 SPA/SSR 站点普遍把初始数据以
//
//	var gbRawData = {...};
//	window.__INITIAL_STATE__ = {...};
//
// 这种形式内嵌在 HTML 里，比解析 DOM 稳定得多。
func extractEmbeddedJSON(html string, marker string) ([]byte, error) {
	if marker == "" {
		return nil, fmt.Errorf("embedded_json 标记为空")
	}
	i := strings.Index(html, marker)
	if i < 0 {
		return nil, fmt.Errorf("页面中找不到标记 %q", marker)
	}
	j := i + len(marker)
	// 跳过 marker 与 JSON 之间的空白
	for j < len(html) && (html[j] == ' ' || html[j] == '\t' || html[j] == '\n' || html[j] == '\r') {
		j++
	}
	if j >= len(html) {
		return nil, fmt.Errorf("标记 %q 之后没有内容", marker)
	}
	if html[j] != '{' && html[j] != '[' {
		return nil, fmt.Errorf("标记 %q 之后不是 JSON（得到 %q）", marker, string(html[j]))
	}

	// 括号配对扫描，跳过字符串字面量
	depth := 0
	inStr := false
	esc := false
	for k := j; k < len(html); k++ {
		c := html[k]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if c == '\\' {
				esc = true
				continue
			}
			if c == '"' {
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return []byte(html[j : k+1]), nil
			}
		}
	}
	return nil, fmt.Errorf("JSON 未正常闭合")
}

// parseEmbeddedJSON 提取并解析内嵌 JSON
func parseEmbeddedJSON(html string, marker string) (interface{}, error) {
	raw, err := extractEmbeddedJSON(html, marker)
	if err != nil {
		return nil, err
	}
	var root interface{}
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("内嵌 JSON 解析失败: %w", err)
	}
	return root, nil
}
