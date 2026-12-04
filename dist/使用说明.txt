服装商城信息流采集 + 爆款检测工具包
=====================================

目录内容
--------
spider.exe          主程序（Windows x64）
configs/            配置目录
  example.yaml      通用配置模板（改选择器即可接入新站点）
  shein.yaml        Shein 已配好的配置，开箱可用
README.md           完整文档

快速开始
--------
解压后直接双击运行，或在命令行执行：

     spider crawl

程序会自动找到 configs/shein.yaml（已配好 Shein 的真实站点），抓完后
结果写在本目录的 data/shein/ 下：

     data/shein/products.jsonl          原始商品数据（每行一条 JSON）
     data/shein/products.csv            原始数据（Excel 可直接打开）
     data/shein/hot_hot.csv             爆款榜（含分数、标签、选品建议）
     data/shein/hot_hot.json            爆款榜（含各维度得分明细）
     data/shein/products_history.jsonl  历史快照，下次运行用于算销量增速

如果想手动指定配置和输出：

     spider crawl -c configs/shein.yaml -o ./out

常用命令
--------
  spider crawl                           自动找配置，抓取全部数据源
  spider crawl -c configs/shein.yaml      指定配置
  spider crawl -source shein_dresses      只跑一个数据源
  spider crawl -o ./out                   指定输出目录
  spider crawl -no-score                  只采集不打分
  spider version                          查看版本
  spider help                             查看帮助

关于数据目录
------------
输出目录在配置里用相对路径写（output_dir: "./data/shein"），
以「程序所在目录」为基准，所以从任何地方运行程序，结果都在同一处。
用 -o 参数可以临时改到别处。

注意：configs/example.yaml 是模板，里面的域名是 example.com 占位地址，
指向它必然抓不到数据。程序检测到这一点会提示你。

接入新站点
----------
不需要改代码。在 configs/ 里加一个 sources 条目即可：

  - name: my_site
    adapter: html_list          # 列表页 HTML 解析
    base_url: "https://example.com"
    list_url: "https://example.com/list?page={page}"
    page_start: 1
    page_count: 3
    item_selector: "div.product-card"
    fields:
      title: "h3.title"
      price: "span.price"
      sales: "span.sales"
    attrs:
      url: href

如果站点前端是从 JSON 接口渲染的（多数电商都是），用 adapter: json_api：

  - name: my_site
    adapter: json_api
    base_url: "https://example.com"
    api_url: "https://example.com/api/products?page={page}"
    embedded_json: "var gbRawData = "    # HTML 内嵌 JSON 时的变量名
    items_path: "results.items"          # 商品数组在 JSON 里的路径
    json_fields:
      title: "goods_name"
      price: "price.amount|sale.amount"  # 回退链：跳过零值取下一个

怎么找接口和字段：
  浏览器 F12 -> Network -> 筛选 XHR -> 翻页时重复发送的请求就是接口；
  响应里商品数组的位置填 items_path，每个商品里的字段名填 json_fields。

合规提醒
--------
请确认你对目标站点有采集授权，遵守其 robots.txt 与服务条款，
只采集公开展示的商品信息，不采集用户个人数据。
配置里的 authorized 字段设为 true 表示你已确认。
默认 6 秒请求间隔，请勿调至 0。
