# 第 10 步：正式版打包、备份、替换与验收（macOS）

用 `feature/freshrss-bidirectional-management` 分支构建桌面版，替换 `/Applications/MrRSS.app`。

这一步会用到你的**真实数据**（`~/Library/Application Support/MrRSS`）和真实的 `zhengfen` 账户。所以：
- 先做完整备份再替换；
- 验收只做可撤销的操作。

每条命令单独复制、单独执行，都在同一个终端窗口里。

## 先了解：新版第一次运行会做什么

- **数据库：** 新增两张表 `reader_operation_queue` 和 `reader_feed_remote_state`，只新增、不修改已有数据。你现在用的版本会忽略这两张表，所以随时可以退回。
- **第一次同步：**
  - 只**从** FreshRSS 拉取，不会把本机的已读或收藏批量推上去（第 10 步前专门去掉了这个行为）。iPhone 上的未读数不会因为 Mac 换版本而变化。
  - 本机有、但 FreshRSS 上早已取消的订阅，会显示红色「已在 FreshRSS 取消」图标，文章和收藏都保留，由你决定是否移除。

## 1. 退出 MrRSS 并备份

在 MrRSS 里按 ⌘Q 退出，然后确认它已经退出：

```bash
pgrep -il mrrss
```

没有任何输出才继续。备份数据目录：

```bash
mkdir -p ~/MrRSS-backup-20261212 && cp -R ~/Library/Application\ Support/MrRSS ~/MrRSS-backup-20261212/data
```

检查备份的数据库是否完好，应输出 `ok`：

```bash
sqlite3 ~/MrRSS-backup-20261212/data/rss.db "PRAGMA integrity_check;"
```

## 2. 下载代码并构建

如果 `~/MrRSS-src` 还在，先删掉旧的：

```bash
rm -rf ~/MrRSS-src
```

```bash
git clone -b feature/freshrss-bidirectional-management https://github.com/dylan439917/MrRSS.git ~/MrRSS-src
```

```bash
cd ~/MrRSS-src/frontend && npm ci && npm run build
```

```bash
cd ~/MrRSS-src && go build -tags production -trimpath -buildvcs=false -ldflags="-w -s" -o build/bin/MrRSS .
```

出现 `ld: warning` 是正常的，不是错误。

## 3. 打包成 App 并签名

```bash
cd ~/MrRSS-src && rm -rf build/bin/MrRSS.app && mkdir -p build/bin/MrRSS.app/Contents/MacOS build/bin/MrRSS.app/Contents/Resources && cp build/bin/MrRSS build/bin/MrRSS.app/Contents/MacOS/ && cp build/darwin/icons.icns build/bin/MrRSS.app/Contents/Resources/ && cp build/darwin/Info.plist build/bin/MrRSS.app/Contents/
```

```bash
codesign --force --deep --sign - --entitlements build/darwin/entitlements.plist build/bin/MrRSS.app
```

## 4. 替换

把旧版移进备份文件夹（不删除），再装上新版：

```bash
mv /Applications/MrRSS.app ~/MrRSS-backup-20261212/
```

```bash
cp -R ~/MrRSS-src/build/bin/MrRSS.app /Applications/
```

```bash
open /Applications/MrRSS.app
```

## 5. 验收（只做可撤销的操作）

| # | 操作 | 预期 | 结果 |
| --- | --- | --- | --- |
| 1 | 打开新版 | 订阅、文章、收藏、已读状态和设置都在；界面和之前一样 | |
| 2 | 设置 → 插件 → FreshRSS，点同步 | 显示同步成功，**没有错误**（旧版每次都显示失败） | |
| 3 | 同步后看 iPhone 上 Fiery Feeds 的未读数 | 和同步前一样，没有大批文章突然变成已读 | |
| 4 | 侧栏是否出现红色「已在 FreshRSS 取消」图标 | 有的话，说明这些订阅在 FreshRSS 上早已不存在、只留在本机。告诉我有几个，先不要移除 | |
| 5 | 右键「未分类」 | 没有「重命名分类」「删除分类」 | |
| 6 | 添加订阅，选 FreshRSS，打开分类下拉 | 只有一个「FreshRSS 默认分类」，没有重复的「未分类」 | |
| 7 | 在 MrRSS 中添加一个**你目前没订阅的**订阅源到 FreshRSS（例如 `https://www.solidot.org/index.rss`） | 提示已添加；iPhone 上也出现 | |
| 8 | 把第 7 项的订阅改个名，再拖到另一个分类 | iPhone 上跟着变 | |
| 9 | 右键第 7 项的订阅 →「取消订阅」 | 确认框说明后果；确认后 MrRSS 和 iPhone 上都没有了 | |
| 10 | 在 MrRSS 读一篇、收藏一篇；在 iPhone 读一篇、收藏一篇 | 两边同步后一致 | |
| 11 | 设置 → 通用 | 「启动时检查更新」仍是关闭 | |
| 12 | 在终端检查日志里有没有未遮挡的密钥 | 下面命令的输出应为 `0` | |

第 12 项的命令：

```bash
grep -cE "key=[^*&[:space:]]" ~/Library/Application\ Support/MrRSS/logs/debug.log
```

## 6. 如果有问题：退回旧版

先按 ⌘Q 退出新版，然后：

```bash
rm -rf /Applications/MrRSS.app && mv ~/MrRSS-backup-20261212/MrRSS.app /Applications/
```

旧版可以直接使用当前数据（新增的两张表会被忽略）。只有数据本身出了问题，才需要恢复数据。恢复会丢掉备份之后的变化：

```bash
mv ~/Library/Application\ Support/MrRSS ~/MrRSS-data-broken && cp -R ~/MrRSS-backup-20261212/data ~/Library/Application\ Support/MrRSS
```

## 7. 用几天确认没问题后再清理

```bash
rm -rf ~/MrRSS-backup-20261212/MrRSS.app
```

`~/MrRSS-backup-20261212/data` 建议至少保留一段时间。`~/MrRSS-src` 如果以后还要更新，可以保留。

**千万不要删：** `~/Library/Application Support/MrRSS`
