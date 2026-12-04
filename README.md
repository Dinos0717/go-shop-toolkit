# go-shop-toolkit

服装商城信息流采集 + 爆款检测工具包（Go）。

核心设计：**换站点只改 YAML 配置，不改 Go 代码**。选品逻辑（爆款打分）内置，不依赖任何外部平台 SDK。

---

## 目录结构

```
go-shop-toolkit/
├── cmd/spider/          # CLI 入口
├── internal/
│   ├── config/          # YAML 配置定义与默认值
│   ├── models/          # 统一商品模型（所有适配器输出这一种格式）
│   ├── normalize/       # 文本归一化（"¥1,299.00" → 1299、"3.5万件" → 35000）
│   ├── fetch/           # HTTP 客户端（限速、抖动、指数退避重试）
│   ├── adapter/         # 站点适配器（html_list / json_api）
│   ├── hot/             # 爆款打分引擎
│   └── store/           # 落盘（JSONL / CSV）
├── configs/example.yaml # 配置模板
└── internal/e2e/        # 端到端测试（本地假商城）
```

---

## 快速开始

```bash
go mod tidy
go build -o spider.exe ./cmd/spider
./spider.exe -c configs/example.yaml
```

首次跑不通是正常的——`example.yaml` 里的域名是占位的，换成真实站点即可。

### 常用参数

| 参数 | 说明 |
|---|---|
| `-c` | 配置文件路径（默认 `configs/example.yaml`） |
| `-o` | 输出目录，覆盖配置里的 `output_dir` |
| `-source` | 只跑指定的数据源 name |
| `-no-score` | 只采集，不做爆款打分 |

### 输出

运行后在 `output_dir` 生成：

| 文件 | 内容 |
|---|---|
| `products.jsonl` | 原始商品数据，每行一条 JSON |
| `products.csv` | 同上，Excel 可直接打开（带 BOM） |
| `hot_hot.csv` | **爆款榜**，含分数、标签、选品建议 |
| `hot_hot.json` | 爆款榜 JSON，含各维度得分明细 |
| `products_history.jsonl` | 历史快照，下次运行用于算销量增速 |

---

## 两种适配器

### 1. `html_list` —— 解析列表页 HTML

适合有服务端渲染的列表页 / 榜单页。

```yaml
- name: demo_dresses
  adapter: html_list
  base_url: "https://example.com"
  list_url: "https://example.com/women/dresses?page={page}"
  page_start: 1
  page_count: 3
  item_selector: "div.product-card"
  value_mode: text              # text | html
  fields:
    title: "h3.product-title"
    price: "span.price"
    sales: "span.sales-count"
    image: "img.product-img"
    url: "a.product-link"
  attrs:
    image: src                  # 该字段取属性而非文本
    url: href
```

`item_selector` 选中每个商品卡片，`fields` 里每个键是 CSS 选择器。

**支持的字段名**（认这些名字才会映射到统一模型）：

`title` `product_id` `price` `original_price` `sales` `sales_30d` `reviews` `rating` `stock` `brand` `shop` `category` `image` `url` `tag`

其他名字会进 `extra` 字段，不丢数据。

`product_id` 不配置时会自动从 URL 末段派生（`/p/1001` → `1001`），保证跨快照能匹配同一商品。

### 2. `json_api` —— 调前端 XHR 接口

**服装电商前端大多是从 JSON 接口渲染的，走接口比解析 HTML 稳定得多**——页面改版时 HTML 选择器经常失效，接口字段反而更耐用。优先找接口。

```yaml
- name: demo_api
  adapter: json_api
  base_url: "https://example.com"
  api_url: "https://example.com/api/products?page={page}"
  api_params:
    category: "dress"
  api_headers:
    Accept: "application/json"
  page_start: 1
  page_count: 5
  items_path: "data.items"     # 商品数组在 JSON 里的路径
  json_fields:
    title: "goods_name"
    price: "price_info.price"   # 支持多层路径
    sales: "sales_info.sold_num"
    rating: "comment_info.score"
```

**怎么找接口**：浏览器 F12 → Network → 筛选 XHR → 翻页时哪个请求发了两次，那就是它。`items_path` 就是响应里商品数组的位置。

---

## 爆款打分模型

综合分 0-100，7 个维度加权（权重在 YAML 里可调）：

| 维度 | 权重 | 含义 |
|---|---|---|
| `sales` | 0.35 | 销量绝对值（对数归一化） |
| `velocity` | 0.25 | 销量增速，**需要跑第二次才有值** |
| `gmv` | 0.20 | 成交额 = 销量 × 售价 |
| `conversion` | 0.10 | 评论数 / 销量，衡量真实成交深度 |
| `discount` | 0.05 | 折扣力度，爆款常伴随打折 |
| `rating` | 0.03 | 口碑 |
| `freshness` | 0.02 | 新品加成 |

**增速怎么算**：每次运行会把本次数据追加到 `products_history.jsonl`。下次运行时，拿本次销量减去上次快照销量，除以间隔天数，得到日增件数。所以**要跑两次以上，榜单才有增速维度**。

### 自动生成的标签

`高销` `日增4857件` `新品` `深折50%` `缺货` `库存紧张` `口碑好` `降价` `涨价`

### 选品建议

按分数区间自动给出：`强爆款+打折，适合跟款/备货` / `强爆款，建议优先排期` / `中等爆款且库存有限，可小批量试单` / `潜力款，观察 1-2 个周期再决定` / `暂不推荐`

### 调参

```yaml
hot:
  window_days: 7      # 增速计算窗口
  min_score: 30       # 综合分门槛
  min_sales: 100      # 最小销量，滤掉噪音商品
  min_reviews: 10     # 最小评论数
  top_n: 100

  # --- 数据质量保护（站点数据有截断/失真时必须配）---
  min_sales_for_conversion: 3000  # 转化率只在销量足够大时才计入
  reviews_cap: 1001               # 评论数封顶值，达到即视为截断，不计转化率
  min_velocity_gap_hours: 6       # 两次快照至少间隔多久才计算增速

  # --- 归一化刻度（绝对值，非按批次自适应）---
  sales_scale: 10000    # 该站销量满刻度（Shein 封顶 10000，淘宝可设 200000）
  gmv_scale: 1000000
  velocity_scale: 1000
  conversion_scale: 0.3
```

**为什么刻度要按站点配**：用固定绝对刻度而不是按批次自适应，是为了让分数只取决于商品本身。
按批次自适应的话，同一个商品今天 68 分明天可能 65 分（取决于同批采到了什么），
跨次运行无法比较，`min_score` 阈值也失去意义。

**为什么要有数据质量保护**：站点展示的数据经常是截断的（Shein 评论数封顶 1001、
销量封顶 10000）。不处理的话，"1000 销量 / 1001 评论 = 100% 转化率"会让低销量商品
靠虚高转化率挤到榜顶，把真爆款挤下去——这是实际踩到过的坑。

---

## 反爬与稳定性

内置：

- **全局限速 + 随机抖动**（`delay` / `delay_jitter`）——固定节奏是风控最容易识别的特征
- **指数退避重试**（429 / 5xx 自动重试 3 次）
- **Cookie 维持**（`http.Client` 自带 Jar）
- **URL 去重**由适配器层的分页逻辑保证

如需更高强度：

```yaml
proxy: "http://user:pass@host:port"
delay: 5s
delay_jitter: 3s
```

---

## 合规说明

请务必确认：

1. **你对目标站点有采集授权**，或该站点数据属于公开可采集范围
2. **遵守目标站点的 robots.txt 与服务条款**
3. 只采集公开展示的商品信息，不碰用户个人数据、评论者身份信息
4. 控制频率——本工具默认 2 秒间隔，不要为了快而去调成 0

配置里 `authorized: false` 时，程序启动会提醒你确认。把它改成 `true` 表示你已确认。

---

## 测试

```bash
go test ./...              # 全部测试
go test ./... -count=3     # 连跑 3 次验证结果稳定性
```

`internal/e2e` 会起一个本地假商城（HTML 列表页 + JSON 接口），跑通完整的采集 → 打分 → 落盘流程，不依赖任何外网。

---

## 加一个新站点

**不需要写代码。**在 `configs/*.yaml` 里加一个 `sources` 条目，配好 `list_url` + `item_selector` + `fields` 就行。

只有当站点需要登录态或 JS 渲染时，才需要新增适配器，实现 `adapter.Adapter` 接口（两个方法：`Fetch` 和 `Name`），然后在 `adapter.New` 里注册。

---

## 风控处理

工具包内置三层保护：

1. **识别风控**——两种方式都覆盖：
   - 重定向到挑战页（`/risk/challenge`、`/geetest` 等）：在 `CheckRedirect` 里拦截
   - **HTTP 200 + 验证码页面**：靠内容特征识别（很多站点这么做，不重定向也不返回 4xx，只看状态码发现不了）
2. **自动切换备用入口**——`fallback_urls` 里的入口依次尝试，记住当前可用的那个
3. **限速 + 抖动**——`delay` / `delay_jitter`，固定节奏是风控最容易识别的特征

被风控时 CLI 会明确提示，不会静默返回空数据：

```
[风控] shein_dresses 被目标站点拦截: 触发目标站点风控: 被重定向到 /risk/challenge
        建议: 调大 delay/delay_jitter、更换代理 IP、或换用其它区域入口(如 de./fr.)
```

**反爬强度参考**：Shein 连续抓 30+ 次后封锁该区域入口约 10 分钟以上。
工具包默认 6 秒间隔 + 5 秒抖动，单次运行抓 3 源 × 3 关键词 × 3 页约需 1-2 分钟。

---

## 已接入的真实站点：Shein

`configs/shein.yaml` 是接好 Shein 的完整配置，**Shein 不需要写任何专用 Go 代码**。

### 侦察结论（2026-12-03 实测）

| 项 | 结论 |
|---|---|
| 数据位置 | 搜索页把商品数据以 `var gbRawData = {...}` 内嵌在 HTML 里（750KB JSON） |
| 商品数组路径 | `results.bffProductsInfo.products` |
| 可用字段 | `goods_id` `goods_name` `discountPrice.amount`（实付价）`retailPrice.amount`（原价）`salePrice.amount` `comment_num`（评价数）`comment_rank_average`（评分）`productMaterial.salesLabel.labelLang`（销量）`stock` `premiumFlagNew.brandName`（品牌）`cate_name`（子分类）`detail_url` |
| **站点排序** | **不可用**——同一 URL 连抓 3 次顺序完全不同，`sort_by=sales` 等参数全部不生效 |
| **区域差异** | 美区 `us.` **有销量**（封顶 10000）；欧区 `de./fr.` **没有销量字段**，只有评论数（封顶 1001）+ 评分 |
| **风控** | 按区域入口分桶。`us.` 连续抓 30+ 次后跳 `/risk/challenge`，冷却 10 分钟不恢复；`de./fr.` 是独立桶不受影响 |
| robots.txt | 未禁止 `/pdsearch/` |

### 由此带来的三个设计决策

**1. 爆款榜必须本地打分，不能依赖站点排序**
既然站点排序随机，`sort_by` 无效，榜单完全由 `internal/hot` 的打分引擎产出。

**2. 多区域入口容错**
配置 `fallback_urls` 列多个区域入口，一个被封自动切下一个：

```yaml
api_url: "https://us.shein.com/pdsearch/{keyword}/?page={page}"
fallback_urls:
  - "https://de.shein.com/pdsearch/{keyword}/?page={page}"
  - "https://fr.shein.com/pdsearch/{keyword}/?page={page}"
```

**3. 引擎自动识别有无销量**
切到欧区（无销量）时，销量维度权重自动让给评论深度，销量门槛自动失效，
并在建议里注明"该站无销量数据"。

### 实测产出

```
[抓取] shein_dresses (json_api) ...
[完成] shein_dresses 抓到 729 条，耗时 1m8s
```

729 条唯一商品（原始 780 条去重后），爆款榜前几名：

| 排名 | 商品 | 销量 | 价格 | 折扣 | 评分 |
|---|---|---|---|---|---|
| 1 | SHEIN EZwear Burgundy Velvet | 3700 | $12.09 | -75% | 4.86 |
| 2 | Opulessa Vacation Knit Dress | 3500 | $29.56 | -66% | 4.41 |
| 3 | Romantic Cap Sleeve Dress | 3900 | $22.17 | -71% | 4.66 |

### 接 Shein 时踩到的坑（已全部在工具包里解决）

| 坑 | 现象 | 解决方案 |
|---|---|---|
| 销量字段格式 | `"6.8k+ sold"`，且在 10000 处封顶 | `normalize.Sales` 支持 k/w/万 单位 |
| **价格字段陷阱** | 无折扣时 `discountPrice.amount` 是 `"0.00"`，实际售价在 `salePrice.amount` | 配置支持**回退链** `a\|b\|c`，自动跳过零值 |
| 评论数封顶 | 超过 1001 显示 "1000+"，导致 `评论/销量` 算出 100% 虚高转化率 | `reviews_cap` + `min_sales_for_conversion` 双重保护 |
| 库存字段 | `stock` 是布尔标志（1=有货）不是数量，按数量解读会满屏误报"库存紧张" | `stock_is_flag: true` |
| 重复商品 | 多关键词/多页返回相同商品（780 条里只有 743 唯一） | 采集层自动去重 |
| **风控挑战页** | 返回 **HTTP 200** + 验证码页面，不重定向、不返回 4xx，只看状态码发现不了 | 内容特征识别（`risk/challenge`、`captcha_type` 等） |
| 假增速 | 一天内反复运行调试，两次快照只隔几十分钟却算出"日增4100件" | `min_velocity_gap_hours` 最小间隔门槛 + 小数天外推 |

---

## 参考的 Go 爬虫生态

本工具包只用 `goquery`（解析）+ `yaml.v3`（配置），没有引入重量级框架。若你的场景需要：

- **colly**（gocolly/colly/v2）—— 通用爬虫框架，带 robots.txt、域名级限速、并发控制，适合全站爬取
- **go-rod** / **playwright-go** —— 无头浏览器，处理 JS 渲染页和登录态
- **katana**（projectdiscovery）—— 标准 + 无头双模，做站点接口发现
- **Ferret**（MontFerret）—— 声明式 FQL，提取规则外置到文件而非 Go 代码
- **scrapemate**（gosom）—— 基于 Playwright-Go，自带 CSV 导出和缓存
- **goribot** / **Gospider** —— 分布式调度，多机部署

本工具包定位是**垂直的服装选品场景**，追求配置灵活和开箱即用，因此没做全站爬取和分布式。
