package fetch

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strings"

	fhttp "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
	"github.com/Dinos0717/go-shop-toolkit/internal/config"
)

// tlsDoer 用 tls-client 伪装浏览器的 TLS 指纹（JA3/JA4）发起请求。
//
// 为什么需要：不少站点的风控不只看 UA 和 Cookie，而是直接按 TLS 握手的
// 指纹（JA3/JA4）识别客户端。Go 标准库的握手特征和浏览器不一样，
// 同一个 UA 用 Go 抓就是机器人，用浏览器抓就是正常流量。
// tls-client 用 uTLS 复刻真实浏览器的握手与扩展顺序，能显著降低被拦概率。
//
// 代价：多一个依赖，且只覆盖 TLS 层，HTTP/2 帧特征等仍然有差异，
// 所以它不能替代降速和 Cookie 维持，只是多一层伪装。
type tlsDoer struct {
	client tls_client.HttpClient
	cfg    *config.Config
}

// newTLSDoer 创建一个使用指定浏览器指纹的客户端
func newTLSDoer(cfg *config.Config, profileName string) (*tlsDoer, error) {
	profile, err := lookupProfile(profileName)
	if err != nil {
		return nil, err
	}

	opts := []tls_client.HttpClientOption{
		tls_client.WithClientProfile(profile),
		tls_client.WithTimeoutMilliseconds(int(cfg.Timeout.Milliseconds())),
		tls_client.WithCookieJar(tls_client.NewCookieJar()),
		// 重定向策略与标准库实现保持一致：重定向到风控页立刻中止。
		tls_client.WithCustomRedirectFunc(func(req *fhttp.Request, via []*fhttp.Request) error {
			return checkRedirect(req.URL.Path, len(via))
		}),
	}
	if cfg.Proxy != "" {
		opts = append(opts, tls_client.WithProxyUrl(cfg.Proxy))
	}

	client, err := tls_client.NewHttpClient(tls_client.NewNoopLogger(), opts...)
	if err != nil {
		return nil, fmt.Errorf("创建 TLS 指纹客户端失败: %w", err)
	}
	return &tlsDoer{client: client, cfg: cfg}, nil
}

func (d *tlsDoer) Do(ctx context.Context, rawURL string, headers map[string]string) (*Response, error) {
	req, err := fhttp.NewRequestWithContext(ctx, fhttp.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	applyBrowserHeaders(req.Header, d.cfg, headers)

	resp, err := d.client.Do(req)
	if err != nil {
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

func (d *tlsDoer) CloseIdleConnections() {
	d.client.CloseIdleConnections()
}

// chromeHeaderOrder 是 Chrome 发送请求头的顺序。
//
// 指纹检测不只看 TLS 握手，HTTP/2 头部字段的顺序也是特征之一——
// Go 标准库按 map 顺序写头部，一眼就能看出不是浏览器。
// 这里按 Chrome 的真实顺序排列，并同步设置 HeaderOrderKey。
var chromeHeaderOrder = []string{
	"upgrade-insecure-requests",
	"user-agent",
	"accept",
	"sec-fetch-site",
	"sec-fetch-mode",
	"sec-fetch-user",
	"sec-fetch-dest",
	"accept-language",
}

// applyBrowserHeaders 写入一组「像浏览器」的请求头。
//
// 键名全部用小写：fhttp 写头部时用的就是 map 里的键，
// 而 tls-client 会把 HeaderOrderKey 里的名字转成小写，
// 两边不一致就匹配不上，顺序设置会失效。
func applyBrowserHeaders(h fhttp.Header, cfg *config.Config, extra map[string]string) {
	h["upgrade-insecure-requests"] = []string{"1"}
	h["user-agent"] = []string{cfg.UserAgent}
	h["accept"] = []string{"text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8"}
	// 这几个 Sec-Fetch-* 不含版本信息，与具体 Chrome 版本无关，可以安全带上。
	h["sec-fetch-site"] = []string{"none"}
	h["sec-fetch-mode"] = []string{"navigate"}
	h["sec-fetch-user"] = []string{"?1"}
	h["sec-fetch-dest"] = []string{"document"}
	h["accept-language"] = []string{"zh-CN,zh;q=0.9,en;q=0.8"}

	order := append([]string{}, chromeHeaderOrder...)
	for k, v := range extra {
		key := strings.ToLower(k)
		h[key] = []string{v}
		order = append(order, key)
	}
	h[fhttp.HeaderOrderKey] = order
}

// tlsProfiles 把配置里的名字映射到 tls-client 的浏览器指纹配置。
//
// 名字统一小写，'-' 与 '_' 等价，方便写 "chrome-131"。
var tlsProfiles = map[string]profiles.ClientProfile{
	"chrome_103": profiles.Chrome_103,
	"chrome_104": profiles.Chrome_104,
	"chrome_105": profiles.Chrome_105,
	"chrome_106": profiles.Chrome_106,
	"chrome_107": profiles.Chrome_107,
	"chrome_108": profiles.Chrome_108,
	"chrome_109": profiles.Chrome_109,
	"chrome_110": profiles.Chrome_110,
	"chrome_111": profiles.Chrome_111,
	"chrome_112": profiles.Chrome_112,
	"chrome_117": profiles.Chrome_117,
	"chrome_120": profiles.Chrome_120,
	"chrome_124": profiles.Chrome_124,
	"chrome_131": profiles.Chrome_131,
	"chrome_133": profiles.Chrome_133,
	"chrome_144": profiles.Chrome_144,
	"chrome_146": profiles.Chrome_146,
	"chrome_150": profiles.Chrome_150,
	"chrome_152": profiles.Chrome_152,
	"chrome_154": profiles.Chrome_154,

	"firefox_102": profiles.Firefox_102,
	"firefox_104": profiles.Firefox_104,
	"firefox_105": profiles.Firefox_105,
	"firefox_106": profiles.Firefox_106,
	"firefox_108": profiles.Firefox_108,
	"firefox_110": profiles.Firefox_110,
	"firefox_117": profiles.Firefox_117,
	"firefox_120": profiles.Firefox_120,
	"firefox_123": profiles.Firefox_123,
	"firefox_132": profiles.Firefox_132,
	"firefox_133": profiles.Firefox_133,
	"firefox_135": profiles.Firefox_135,
	"firefox_147": profiles.Firefox_147,
	"firefox_148": profiles.Firefox_148,

	"opera_89": profiles.Opera_89,
	"opera_90": profiles.Opera_90,
	"opera_91": profiles.Opera_91,

	"brave_146": profiles.Brave_146,

	"safari_15_6_1":   profiles.Safari_15_6_1,
	"safari_16_0":     profiles.Safari_16_0,
	"safari_27_2":     profiles.Safari_27_2,
	"safari_ios_17_0": profiles.Safari_IOS_17_0,
	"safari_ios_18_0": profiles.Safari_IOS_18_0,
}

// lookupProfile 按名字取浏览器指纹配置
func lookupProfile(name string) (profiles.ClientProfile, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	key = strings.ReplaceAll(key, "-", "_")
	if p, ok := tlsProfiles[key]; ok {
		return p, nil
	}
	names := make([]string, 0, len(tlsProfiles))
	for k := range tlsProfiles {
		names = append(names, k)
	}
	sort.Strings(names)
	return profiles.ClientProfile{}, fmt.Errorf(
		"未知的 TLS 指纹 %q，可选值: %s", name, strings.Join(names, ", "))
}

// AvailableTLSProfiles 返回所有可用的指纹名，供帮助信息使用
func AvailableTLSProfiles() []string {
	names := make([]string, 0, len(tlsProfiles))
	for k := range tlsProfiles {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
