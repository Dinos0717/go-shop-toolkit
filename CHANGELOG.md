# 更新日志

本文件记录工具包的版本变化。格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)。

## [未发布]

`main` 分支相对 v1.0.0 的变化，尚未发布成 Release。

### 新增

- **TLS 指纹伪装**（`tls_profile`）——用 [tls-client](https://github.com/bogdanfinn/tls-client)（uTLS）
  伪装浏览器的 TLS 握手特征（JA3/JA4），请求头按 Chrome 的顺序发送（GREASE、密码套件顺序、
  `sec-fetch-*`）。对付「同一个 UA，用 Go 抓就被识别成机器人」这类风控。
  可选 `chrome_103` ~ `chrome_154`、`firefox_102` ~ `firefox_148`、`safari_*`、`opera_*`、`brave_146`。
- **schema.org JSON-LD 支持**——详情页用 `detail_jsonld` 补全字段（默认只补空缺），
  列表页可用 `prefer_jsonld` 优先读 JSON-LD。识别 `Product` / `ProductGroup`
  （商品组取所有变体的**最低价**），兼容 `offers` 的 null / 单对象 / 数组 / AggregateOffer 各种写法。
- `embedded_json` 支持多个候选标记（逗号分隔，取第一个命中的）。
- `root_fields`——取整页 JSON 顶层、不在单个商品里的数据（如 Shein 的币种、总命中数）。

### 修正

- **Shein 价格字段取错**：`discountPrice.amount` 不是售价而是立减金额，之前放在价格回退链第一位，
  导致**所有折扣商品的价格都被记成了折扣额**。现在价格取 `salePrice.amount`，
  立减金额用 `retailDiscountPrice.amount`、折扣率用 `retailDiscountPercent`
  （美区真实抓包 + 欧区实测复核过）。修正前采集到的历史数据价格字段不可信，需要重采。
- **商品 ID 会漂**：`deriveID` 原来取 URL 末段（商品标题 slug），站点改标题 slug 就变，
  同一件商品下次快照换了 ID，增速就断了。现在优先取 URL 里的 `-p-<id>`
  （= `goods_id`，与列表页内嵌 JSON 里的值一致）。**这会改变商品 ID 的格式**，旧快照的历史匹配会失效一次。
- 风控类错误改为立即失败并交给上层切备用入口，不再空转重试。

## [v1.0.0] - 2026-12-04

首个版本。

### 功能

- 两种适配器：`html_list`（列表页 HTML 解析）/ `json_api`（前端 XHR 接口），
  换站点只改 YAML 配置，不改 Go 代码
- 内嵌 JSON 提取（`embedded_json`），Shein 走 `var gbRawData`，
  商品数组在 `results.bffProductsInfo.products`
- 爆款打分：销量 / 增速 / GMV / 转化率 / 折扣 / 评分 / 新品 7 个维度加权，
  固定刻度保证跨次运行可比
- 风控三层保护：重定向挑战页拦截、HTTP 200 验证码页的内容特征识别、备用入口自动切换
- 全局限速与随机抖动、指数退避重试、Cookie 维持
- 输出原始数据（JSONL / CSV）、爆款榜（CSV / JSON）与历史快照

### 发布产物

- Windows / Linux / macOS × amd64 / arm64 共 6 个平台的压缩包
- 每个压缩包含：可执行文件 + `configs/` 配置样例 + README + 使用说明

### 已知问题（v1.1.0 修复）

- Shein 的价格字段取错，折扣商品的价格被记成了立减金额
- 商品 ID 会随站点改标题漂移，影响增速计算
- 无 TLS 指纹伪装能力
