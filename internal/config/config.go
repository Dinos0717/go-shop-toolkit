package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 顶层配置
type Config struct {
	// 全局抓取参数
	Concurrency int           `yaml:"concurrency"`
	Delay       time.Duration `yaml:"delay"`        // 每个请求之间的基础间隔
	DelayJitter time.Duration `yaml:"delay_jitter"` // 随机抖动上限，避免固定节奏
	Timeout     time.Duration `yaml:"timeout"`
	UserAgent   string        `yaml:"user_agent"`
	Proxy       string        `yaml:"proxy"`
	// TLS 指纹伪装：把 TLS 握手伪装成指定浏览器的特征（JA3/JA4）。
	// 不少站点的风控会按握手指纹识别机器人，Go 标准库的指纹和浏览器不一样，
	// 同一个 UA 用 Go 抓就被拦。例: "chrome_131"，最好与 user_agent 里的
	// Chrome 版本对上。留空则用标准库 net/http。
	TLSProfile string `yaml:"tls_profile"`
	// 遵守 robots.txt（强烈建议保持 true）
	RespectRobots bool `yaml:"respect_robots"`
	// 尊重站点 ToS 提示：置 true 时工具会在日志中要求你确认已获授权
	Authorized bool `yaml:"authorized"`

	// 输出目录
	OutputDir string `yaml:"output_dir"`

	// 数据源列表
	Sources []Source `yaml:"sources"`

	// 爆款检测参数
	Hot HotConfig `yaml:"hot"`
}

// Source 一个站点的抓取配置
type Source struct {
	Name string `yaml:"name"` // 唯一标识，如 "shein_dresses"
	// Adapter 类型： "html_list"（列表页 HTML 解析）| "json_api"（XHR 接口）
	Adapter string `yaml:"adapter"`
	// 站点根域名，用于 robots.txt 检查和同域限速
	BaseURL string `yaml:"base_url"`

	// html_list 模式
	ListURL   string `yaml:"list_url"` // 支持 {page} 占位符
	PageStart int    `yaml:"page_start"`
	PageCount int    `yaml:"page_count"`
	// 列表项选择器与字段选择器
	ItemSelector string            `yaml:"item_selector"`
	Fields       map[string]string `yaml:"fields"` // 字段名 -> CSS 选择器
	// 字段值前缀方式：text / attr:href / html
	ValueMode string `yaml:"value_mode"`
	// 属性提取映射: 字段名 -> 属性名
	Attrs map[string]string `yaml:"attrs"`
	// 详情页：可选，二次请求补充字段
	DetailURLField string            `yaml:"detail_url_field"`
	DetailFields   map[string]string `yaml:"detail_fields"`

	// TLSProfile 覆盖全局的 tls_profile。留空表示沿用全局设置。
	TLSProfile string `yaml:"tls_profile"`

	// PreferJSONLD：列表页优先读 schema.org JSON-LD，读不到再回退到 CSS 选择器。
	// 默认关闭——很多列表页的 JSON-LD 只描述其中一个商品，直接用会得到错误的列表。
	PreferJSONLD bool `yaml:"prefer_jsonld"`
	// DetailJSONLD：抓商品详情页，用页面里的 schema.org JSON-LD 补全字段。
	// 比 CSS 选择器稳，站点改版时也不容易失效。
	DetailJSONLD bool `yaml:"detail_jsonld"`
	// DetailLimit：只对前 N 个商品抓详情页，0 表示不限制。
	// 详情页请求量是列表页的 N 倍，默认限制，避免把站点打爆。
	DetailLimit int `yaml:"detail_limit"`
	// JSONLDFields：JSON-LD 字段映射，字段名 -> JSON-LD 路径。
	// 路径支持 "a.b|c.d" 回退链，取第一个有意义的值。留空用内置默认映射。
	JSONLDFields map[string]string `yaml:"jsonld_fields"`
	// DetailOverwrite：详情页的值覆盖列表页已有的值。默认只补空缺。
	DetailOverwrite bool `yaml:"detail_overwrite"`

	// json_api 模式
	APIURL     string            `yaml:"api_url"`
	APIParams  map[string]string `yaml:"api_params"`
	APIHeaders map[string]string `yaml:"api_headers"`
	ItemsPath  string            `yaml:"items_path"` // JSON 里商品数组的路径，如 "data.items"
	// JSON 字段路径映射: 字段名 -> 相对路径，如 "price" -> "price.min"
	JSONFields map[string]string `yaml:"json_fields"`
	// RootFields：整页 JSON 顶层的数据，不在单个商品里。
	// 例如 Shein 的币种 currency 和总命中数 sum 都挂在 gbRawData 顶层。
	RootFields map[string]string `yaml:"root_fields"`
	// EmbeddedJSON：当接口返回的是 HTML 时，从页面内嵌的 JS 变量里取 JSON。
	// 例如 Shein: "var gbRawData = "。留空则按纯 JSON 接口处理。
	// 可以写多个候选标记，用逗号分隔，按顺序尝试第一个命中的。
	EmbeddedJSON string `yaml:"embedded_json"`
	// 备用入口：主入口被风控时依次尝试。
	// 例如 Shein 的 us./de./fr. 是独立的风控桶，封一个不影响其它。
	// 配置后 api_url 可省略，二者共用其余设置。
	FallbackURLs []string `yaml:"fallback_urls"`
	// 排序参数，透传给站点。部分站点的排序在服务端生效（会写进 URL）。
	SortBy    string `yaml:"sort_by"`
	SortParam string `yaml:"sort_param"` // 排序参数名，默认 sort_by
	// 站点的销量/评论展示有封顶时（如 "10k+ sold"），打开后按封顶值下限处理
	SalesCapped bool `yaml:"sales_capped"`
	// StockIsFlag：某些站点的 stock 字段是布尔标志（1=有货）而非数量。
	// 打开后 stock 只用于判断"缺货/有货"，不会按数量触发"库存紧张"。
	StockIsFlag bool `yaml:"stock_is_flag"`

	// 分类/关键词，用于给商品打标
	Category string   `yaml:"category"`
	Keywords []string `yaml:"keywords"`
	// 过滤：价格区间
	MinPrice float64 `yaml:"min_price"`
	MaxPrice float64 `yaml:"max_price"`
}

// Endpoints 返回该数据源的全部候选入口（主入口 + 备用入口）。
// 主入口在前，适配器会优先使用它，被风控时自动切到下一个。
func (s *Source) Endpoints() []string {
	var out []string
	if s.APIURL != "" {
		out = append(out, s.APIURL)
	}
	out = append(out, s.FallbackURLs...)
	return out
}

// HotConfig 爆款打分配置
type HotConfig struct {
	// 窗口天数：用于计算日均销量与增速
	WindowDays int `yaml:"window_days"`
	// 各维度权重（总和不必为 1，内部会归一化）
	Weights HotWeights `yaml:"weights"`
	// 入选阈值：综合分低于此值不进入榜单
	MinScore float64 `yaml:"min_score"`
	// 最小销量门槛，滤掉噪音商品
	MinSales int `yaml:"min_sales"`
	// 最小评论数，反映真实成交深度
	MinReviews int `yaml:"min_reviews"`
	// 转化率维度的最低销量门槛：销量太小时评论/销量的比值不稳定，
	// 不设这道门槛会让低销量商品靠虚高转化率挤到榜顶。
	MinSalesForConversion int `yaml:"min_sales_for_conversion"`
	// 评论数封顶值：站点展示评论数达到这个值说明被截断了（如 Shein 封顶 1001），
	// 这类商品的转化率失真，不参与转化率打分。0 表示不封顶。
	ReviewsCap int `yaml:"reviews_cap"`
	// 计算增速所需的最小时间间隔（小时）。两次快照间隔太近时，
	// 销量增量按日外推会严重高估，宁可不算增速也不要假增速。
	MinVelocityGapHours int `yaml:"min_velocity_gap_hours"`

	// 归一化基准值（绝对刻度，非按批次自适应）。
	//
	// 为什么用固定刻度而不是按批次自适应：按批次算的话，同一个商品
	// 今天得 82 分明天可能得 65 分（取决于同批采到了什么），
	// 分数就失去跨次运行的可比性，min_score 阈值也就失去意义。
	// 固定刻度让分数只取决于商品本身和站点量级。
	//
	// 各站点量级不同，按实际站点调整：
	//   Shein 销量封顶 10000 -> sales_scale: 10000
	//   淘宝销量过百万     -> sales_scale: 200000
	SalesScale      float64 `yaml:"sales_scale"`      // 销量归一化基准，默认 100000
	GMVScale        float64 `yaml:"gmv_scale"`        // 成交额归一化基准，默认 10000000
	VelocityScale   float64 `yaml:"velocity_scale"`   // 日增归一化基准，默认 1000
	ConversionScale float64 `yaml:"conversion_scale"` // 转化率归一化基准，默认 1.0

	// Top N
	TopN int `yaml:"top_n"`
}

// HotWeights 爆款各维度权重
type HotWeights struct {
	Sales      float64 `yaml:"sales"`      // 销量绝对值
	Velocity   float64 `yaml:"velocity"`   // 销量增速 / 日均动销
	GMV        float64 `yaml:"gmv"`        // 成交额
	Conversion float64 `yaml:"conversion"` // 评论/销量比，衡量转化
	Discount   float64 `yaml:"discount"`   // 折扣力度，爆款常伴随折扣
	Rating     float64 `yaml:"rating"`     // 评分与口碑
	Freshness  float64 `yaml:"freshness"`  // 新品加成
}

// Load 读取 YAML 配置
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置失败: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}
	c.applyDefaults()
	return &c, nil
}

func (c *Config) applyDefaults() {
	if c.Concurrency <= 0 {
		c.Concurrency = 4
	}
	if c.Delay <= 0 {
		c.Delay = 2 * time.Second
	}
	if c.DelayJitter <= 0 {
		c.DelayJitter = 1500 * time.Millisecond
	}
	if c.Timeout <= 0 {
		c.Timeout = 30 * time.Second
	}
	if c.UserAgent == "" {
		c.UserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
			"(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	}
	if c.OutputDir == "" {
		c.OutputDir = "./data"
	}
	if c.Hot.WindowDays <= 0 {
		c.Hot.WindowDays = 7
	}
	if c.Hot.TopN <= 0 {
		c.Hot.TopN = 50
	}
	if c.Hot.MinScore <= 0 {
		c.Hot.MinScore = 30
	}
	if c.Hot.SalesScale <= 0 {
		c.Hot.SalesScale = 100000
	}
	if c.Hot.GMVScale <= 0 {
		c.Hot.GMVScale = 10000000
	}
	if c.Hot.VelocityScale <= 0 {
		c.Hot.VelocityScale = 1000
	}
	if c.Hot.ConversionScale <= 0 {
		c.Hot.ConversionScale = 1.0
	}
	if c.Hot.MinVelocityGapHours <= 0 {
		c.Hot.MinVelocityGapHours = 6
	}
	w := c.Hot.Weights
	if w.Sales == 0 && w.Velocity == 0 && w.GMV == 0 {
		w.Sales, w.Velocity, w.GMV = 0.35, 0.25, 0.2
		w.Conversion, w.Discount, w.Rating, w.Freshness = 0.1, 0.05, 0.03, 0.02
		c.Hot.Weights = w
	}
	for i := range c.Sources {
		s := &c.Sources[i]
		if s.Adapter == "" {
			s.Adapter = "html_list"
		}
		if s.PageStart <= 0 {
			s.PageStart = 1
		}
		if s.PageCount <= 0 {
			s.PageCount = 3
		}
		if s.ValueMode == "" {
			s.ValueMode = "text"
		}
	}
}
