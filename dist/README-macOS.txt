macOS 使用说明（Apple 芯片 M 系列适用）
=======================================

常见问题
--------
双击 spider 文件后提示：
  「未能打开文稿"spider"。文本编码 Unicode (UTF-8) 不适用。」

原因：macOS 的 Finder 无法直接运行没有扩展名的裸二进制文件，
它不知道这是程序，会当成文本文档交给 TextEdit 打开，于是报编码错误。
文件本身是好的（Mach-O arm64 可执行程序）。

三种正确用法，任选其一
----------------------

【方法一】双击「启动.command」（最省事）
    解压后直接双击 启动.command，会自动打开终端并运行。
    首次可能提示「无法打开，因为它来自身份不明的开发者」，
    点「右键打开」→ 再点「打开」即可。

【方法二】双击「服装爆款工具.app」
    这是标准的 macOS 应用包，双击直接运行。
    首次打开可能同样需要「右键打开」确认一次。

【方法三】终端里运行（功能最全，推荐）
    打开「终端」App（Spotlight 搜 Terminal），输入：

        cd <解压出来的文件夹>
        ./启动.command crawl

    或者直接：

        ./spider crawl

    如果提示 Permission denied，先加执行权限（只需一次）：

        chmod +x spider 启动.command

命令行参数
----------
    ./spider crawl                    自动找配置，抓取全部数据源
    ./spider crawl -source shein_dresses   只跑一个数据源
    ./spider crawl -o ./out           指定输出目录
    ./spider crawl -no-score          只采集不打分
    ./spider version                  查看版本
    ./spider help                     查看帮助

结果位置
--------
    data/shein/products.jsonl    原始商品数据
    data/shein/products.csv      原始数据（Excel 可打开）
    data/shein/hot_hot.csv       爆款榜
    data/shein/hot_hot.json      爆款榜（含维度明细）

「应用程序不受信任」的处理
--------------------------
如果 macOS 提示「无法打开，因为无法验证开发者」：

    右键点击 服装爆款工具.app → 选择「打开」→ 再点「打开」

或者在终端里解除隔离属性：

    xattr -cr /Applications/服装爆款工具.app

命令行方式一般不受影响，可以直接用。

注意
----
如果你从浏览器下载的压缩包，可能带有 quarantine 隔离属性，
首次运行会被拦。用上面的 xattr 命令解除即可。
从 zip 手工解压通常不会有这个问题。

合规提醒
--------
请确认你对目标站点有采集授权，遵守其 robots.txt 与服务条款。
