package fetch

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"time"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
)

// netDoer 基于标准库 net/http 的请求实现。
//
// 这是默认实现：不需要额外依赖，TLS 指纹是 Go 默认的，
// 对大多数站点足够。只有在明确被按 JA3/JA4 指纹拦截时才换 tlsDoer。
type netDoer struct {
	hc  *http.Client
	cfg *config.Config
}

func newNetDoer(cfg *config.Config) (*netDoer, error) {
	jar, _ := cookiejar.New(nil)
	transport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: false},
	}
	if cfg.Proxy != "" {
		u, err := url.Parse(cfg.Proxy)
		if err != nil {
			return nil, fmt.Errorf("代理地址无效: %w", err)
		}
		transport.Proxy = http.ProxyURL(u)
	}
	return &netDoer{
		hc: &http.Client{
			Transport: transport,
			Timeout:   cfg.Timeout,
			Jar:       jar,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return checkRedirect(req.URL.Path, len(via))
			},
		},
		cfg: cfg,
	}, nil
}

func (d *netDoer) Do(ctx context.Context, rawURL string, headers map[string]string) (*Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", d.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := d.hc.Do(req)
	if err != nil {
		// 重定向被中止时，net/http 会同时返回 resp 和 err。
		// 此时 resp.Body 已关闭，直接把错误传出去。
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	return &Response{
		StatusCode: resp.StatusCode,
		Body:       body,
		URL:        resp.Request.URL.String(),
		Path:       resp.Request.URL.Path,
	}, nil
}

func (d *netDoer) CloseIdleConnections() {
	d.hc.CloseIdleConnections()
}
