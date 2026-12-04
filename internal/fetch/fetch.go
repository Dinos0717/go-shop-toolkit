package fetch

import (
	"context"
	"crypto/tls"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
)

// Client 是一个带限速、重试与 Cookie 维持的 HTTP 客户端
type Client struct {
	hc      *http.Client
	cfg     *config.Config
	gate    chan struct{}
	lastReq time.Time
}

// ErrRiskControl 表示被站点的风控拦截（验证码 / 挑战页 / 403 / 429）
var ErrRiskControl = fmt.Errorf("触发目标站点风控")

// New 创建客户端
func New(cfg *config.Config) (*Client, error) {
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
	return &Client{
		hc: &http.Client{
			Transport: transport,
			Timeout:   cfg.Timeout,
			Jar:       jar,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return fmt.Errorf("重定向次数过多")
				}
				// 风控页通常返回 200，所以必须在重定向发生的那一刻就识别，
				// 等到最终响应再判断会漏掉（最终状态码是 200）。
				if isRiskPath(req.URL.Path) {
					return fmt.Errorf("%w: 被重定向到 %s", ErrRiskControl, req.URL.Path)
				}
				return nil
			},
		},
		cfg:  cfg,
		gate: make(chan struct{}, 1),
	}, nil
}

// Get 发起 GET 请求，带全局限速与指数退避重试。
// 被风控拦截时返回包装了 ErrRiskControl 的错误，调用方可据此降级。
func (c *Client) Get(ctx context.Context, rawURL string, headers map[string]string) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt*attempt) * 3 * time.Second
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
		}
		if err := c.wait(ctx); err != nil {
			return nil, err
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.cfg.UserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
		for k, v := range headers {
			req.Header.Set(k, v)
		}

		resp, err := c.hc.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		// 被重定向到风控页：立即失败，不浪费后续重试
		if isRiskPath(resp.Request.URL.Path) {
			resp.Body.Close()
			return nil, fmt.Errorf("%w: 被重定向到 %s", ErrRiskControl, resp.Request.URL.Path)
		}
		switch {
		case resp.StatusCode == http.StatusTooManyRequests:
			resp.Body.Close()
			lastErr = fmt.Errorf("%w: HTTP 429", ErrRiskControl)
			continue
		case resp.StatusCode == http.StatusForbidden:
			resp.Body.Close()
			return nil, fmt.Errorf("%w: HTTP 403", ErrRiskControl)
		case resp.StatusCode >= 500:
			resp.Body.Close()
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		return resp, nil
	}
	return nil, fmt.Errorf("请求失败 %s: %w", rawURL, lastErr)
}

// isRiskPath 判断路径是否是风控 / 验证挑战页
func isRiskPath(path string) bool {
	for _, marker := range []string{"/risk/challenge", "/risk", "/geetest", "/captcha", "/_sec", "/verify"} {
		if strings.Contains(path, marker) {
			return true
		}
	}
	return false
}

// wait 实现全局节流 + 抖动
func (c *Client) wait(ctx context.Context) error {
	c.gate <- struct{}{}
	defer func() { <-c.gate }()

	gap := c.cfg.Delay + time.Duration(rand.Int63n(int64(c.cfg.DelayJitter)))
	if !c.lastReq.IsZero() {
		since := time.Since(c.lastReq)
		if since < gap {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(gap - since):
			}
		}
	}
	c.lastReq = time.Now()
	return nil
}
