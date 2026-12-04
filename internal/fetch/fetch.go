package fetch

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/Dinos0717/go-shop-toolkit/internal/config"
)

// Client 是一个带限速、重试与 Cookie 维持的 HTTP 客户端
type Client struct {
	doer    Doer
	cfg     *config.Config
	gate    chan struct{}
	lastReq time.Time
}

// ErrRiskControl 表示被站点的风控拦截（验证码 / 挑战页 / 403 / 429）
var ErrRiskControl = fmt.Errorf("触发目标站点风控")

// Response 是一次请求的结果。
//
// 这里不直接暴露 *http.Response：标准库 net/http 和 tls-client（基于 fhttp）
// 是两套互不兼容的类型体系，屏蔽掉差异后上层只认这一种结构。
type Response struct {
	StatusCode int    // 状态码
	Body       []byte // 完整响应体（已读完并关闭）
	URL        string // 跟随重定向后的最终 URL
	Path       string // 最终 URL 的路径，风控路径识别用
}

// Doer 发起 HTTP 请求的抽象。
//
// 两种实现：
//   - netDoer：标准库 net/http
//   - tlsDoer：tls-client，伪装浏览器的 TLS 指纹（JA3/JA4）
type Doer interface {
	// Do 发起一次 GET 请求，自动跟随重定向并读完响应体
	Do(ctx context.Context, rawURL string, headers map[string]string) (*Response, error)
	// CloseIdleConnections 释放空闲连接
	CloseIdleConnections()
}

// Option 客户端选项
type Option func(*options)

type options struct {
	tlsProfile    string
	tlsProfileSet bool
}

// WithTLSProfile 指定 TLS 指纹伪装所用的浏览器配置，例如 "chrome_131"。
//
// 优先级高于配置文件里的全局 tls_profile；传空串则显式关闭指纹伪装
// （用于全局开了、但某个源想用标准库的场景）。
func WithTLSProfile(name string) Option {
	return func(o *options) {
		o.tlsProfile = name
		o.tlsProfileSet = true
	}
}

// New 创建客户端。
//
// 默认使用标准库 net/http；配置了 tls_profile 时改用 tls-client
// 伪装浏览器 TLS 指纹，对抗按 JA3/JA4 指纹拦截的风控。
func New(cfg *config.Config, opts ...Option) (*Client, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	profile := cfg.TLSProfile
	if o.tlsProfileSet {
		profile = o.tlsProfile
	}

	var (
		doer Doer
		err  error
	)
	if profile == "" {
		doer, err = newNetDoer(cfg)
	} else {
		doer, err = newTLSDoer(cfg, profile)
	}
	if err != nil {
		return nil, err
	}
	return &Client{
		doer: doer,
		cfg:  cfg,
		gate: make(chan struct{}, 1),
	}, nil
}

// Get 发起 GET 请求，带全局限速与指数退避重试。
// 被风控拦截时返回包装了 ErrRiskControl 的错误，调用方可据此降级。
func (c *Client) Get(ctx context.Context, rawURL string, headers map[string]string) (*Response, error) {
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

		resp, err := c.doer.Do(ctx, rawURL, headers)
		if err != nil {
			// 重定向到风控页时，doer 会把 ErrRiskControl 包在错误里返回。
			// 这类错误立即失败，不浪费后续重试。
			if isRiskControl(err) {
				return nil, err
			}
			lastErr = err
			continue
		}

		// 被重定向到风控页：立即失败，不浪费后续重试
		if isRiskPath(resp.Path) {
			return nil, fmt.Errorf("%w: 被重定向到 %s", ErrRiskControl, resp.Path)
		}
		switch {
		case resp.StatusCode == 429:
			return nil, fmt.Errorf("%w: HTTP 429", ErrRiskControl)
		case resp.StatusCode == 403:
			return nil, fmt.Errorf("%w: HTTP 403", ErrRiskControl)
		case resp.StatusCode >= 500:
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		return resp, nil
	}
	return nil, fmt.Errorf("请求失败 %s: %w", rawURL, lastErr)
}

// isRiskControl 判断错误是不是风控类。
//
// 重定向被拦下时，net/http 会把 CheckRedirect 的错误包进 url.Error 再返回，
// 所以要用 errors.Is 穿透包装；再兜一层字符串比较，防止某条路径丢了错误链。
func isRiskControl(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrRiskControl) || strings.Contains(err.Error(), ErrRiskControl.Error())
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

// checkRedirect 决定是否跟随重定向。返回错误则中止重定向链。
//
// 风控页通常返回 200，所以必须在重定向发生的那一刻就识别，
// 等到最终响应再判断会漏掉（最终状态码是 200）。
func checkRedirect(path string, viaCount int) error {
	if viaCount >= 5 {
		return fmt.Errorf("重定向次数过多")
	}
	if isRiskPath(path) {
		return fmt.Errorf("%w: 被重定向到 %s", ErrRiskControl, path)
	}
	return nil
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
