# 第 9 步：多设备联调清单（MrRSS × FreshRSS 1.31.0 × Fiery Feeds）

整个测试只用一个**专用测试账户**和一份**独立的 MrRSS 数据目录**：
- 不碰你的 `zhengfen` 账户；
- 不碰 `/Applications/MrRSS.app`；
- 不碰 `~/Library/Application Support/MrRSS`。

测试结束后可以全部删除（见最后一节）。

请把每一项的结果填在「结果」里，写「通过」或描述你看到的情况，然后把整份清单发给我。截图如果包含 RSSHub 订阅地址，请先把 `key=` 后面的内容遮住。

---

## 一、准备（约 20 分钟）

### 1. 在 FreshRSS 上建测试账户

1. 用管理员账户登录 https://reader.zhengfen.top ，进入「管理 → 用户管理」，新建用户：
   - 用户名：`mrrss-test`
   - 密码：自己定
2. 退出，用 `mrrss-test` 登录。进入「配置 → 账户」，设置 **API 密码**（和登录密码不同，后面要用）。
3. 在 `mrrss-test` 账户里建一个分类 `测试A`，并添加 3 个订阅。随便哪 3 个公开订阅源都可以，例如：
   - `https://www.ruanyifeng.com/blog/atom.xml` → 放进 `测试A`
   - `https://sspai.com/feed` → 放进 `测试A`
   - `https://github.com/FreshRSS/FreshRSS/releases.atom` → 放进默认分类

### 2. 在 Fiery Feeds 上登录测试账户

添加账户 → 选 FreshRSS（Google Reader API）：
- 服务器：`https://reader.zhengfen.top/api/greader.php`
- 用户名：`mrrss-test`
- 密码：上面设置的 **API 密码**

Fiery Feeds 支持同时登录多个账户，你原来的账户不受影响。

### 3. 在 Mac 上运行测试版 MrRSS（独立数据，不影响正在用的 App）

在终端里依次执行：

```bash
git clone -b feature/freshrss-bidirectional-management https://github.com/dylan439917/MrRSS.git ~/MrRSS-test-src
```

```bash
cd ~/MrRSS-test-src/frontend && npm ci && npm run build
```

```bash
cd ~/MrRSS-test-src && go build -tags server -o mrrss-test .
```

```bash
cd ~/MrRSS-test-src && ./mrrss-test --port 1365 --data-dir ~/MrRSS-test-data
```

启动后终端里会打印一行访问令牌（`Access token: …`）。用浏览器打开 http://127.0.0.1:1365/login ，粘贴令牌登录。这个终端窗口在测试期间保持打开。

在测试版 MrRSS 里进入「设置 → 插件 → FreshRSS」：
- 服务器：`https://reader.zhengfen.top`
- 用户名：`mrrss-test`
- API 密码：同上

保存后点一次「同步」。

在「设置 → 插件 → RSSHub」：
- 开启 RSSHub；
- 地址填 `https://rss.zhengfen.top:8444`；
- 填入访问密钥。

> 密钥只保存在你 Mac 上的测试数据目录里，不要发给我。

| 准备项 | 结果 |
| --- | --- |
| 测试版 MrRSS 同步后，侧栏出现 `测试A`（2 个订阅）和默认分类（1 个订阅），文章正常显示 | |
| 「设置 → 插件 → FreshRSS」显示上次同步成功、没有错误（旧版每次都显示失败，这是第 8 步修的） | |

---

## 二、从 MrRSS 发起的操作 → 网页和 iPhone 能看到

每做完一项，先在 FreshRSS 网页上刷新确认；再在 Fiery Feeds 里下拉刷新确认。

| # | 在 MrRSS 里做 | 预期 | 结果 |
| --- | --- | --- | --- |
| 1 | 点「添加订阅」，订阅位置选 FreshRSS，填 `https://www.solidot.org/index.rss`，分类选 `测试A` → 添加 | MrRSS 提示「已添加到 FreshRSS：…（测试A）」；网页和 Fiery Feeds 的 `测试A` 里都出现它 | |
| 2 | 同一个地址再添加一次 | 提示已存在，并定位到已有订阅；FreshRSS 中没有重复 | |
| 3 | 添加时分类直接输入一个新名字 `测试B` | FreshRSS 中出现分类 `测试B`，订阅在里面 | |
| 4 | 右键某个订阅 →「编辑订阅」，改标题为「改名测试」→ 保存 | 提示「已保存并同步到 FreshRSS」；网页和 Fiery Feeds 中标题已变 | |
| 5 | 把一个订阅从 `测试A` 拖到 `测试B` | 网页和 Fiery Feeds 中它已在 `测试B` | |
| 6 | 编辑订阅时尝试改地址 | 地址框是只读的，并说明 FreshRSS 不支持改地址 | |
| 7 | 右键分类 `测试B` →「重命名分类」，改为 `测试C` | 网页和 Fiery Feeds 中分类名已变 | |
| 8 | 把 `测试C` 重命名为 `测试A` | 被拒绝，提示已有同名分类；什么都没改 | |
| 9 | 右键 `测试C` →「删除分类」，确认框说明订阅会移到默认分类 → 确认 | 网页中 `测试C` 消失，里面的订阅到了默认分类，文章还在 | |
| 10 | 添加订阅填 `rsshub://` 加一个你常用的路由，订阅位置 FreshRSS | MrRSS 提示已添加；侧栏有 RSSHub 图标；Fiery Feeds 能看到文章。<br>编辑窗口里地址显示 `…?key=***`（MrRSS 里看不到密钥） | |
| 11 | 右键 `solidot` 订阅 →「取消订阅」，确认框说明服务器上的文章会被删除 → 确认 | 网页和 Fiery Feeds 中都没有了，MrRSS 侧栏也没有了 | |

## 三、从 iPhone / 网页发起的操作 → MrRSS 能看到

在 MrRSS 里点「同步」后检查。

| # | 在 Fiery Feeds 或网页里做 | 预期（MrRSS 同步后） | 结果 |
| --- | --- | --- | --- |
| 12 | Fiery Feeds 中添加一个新订阅 | 出现在 MrRSS 侧栏对应分类 | |
| 13 | 网页中给某个订阅改名、换分类 | MrRSS 中标题和分类跟着变，还是同一个订阅（文章、收藏都在） | |
| 14 | 在 Fiery Feeds 上读几篇文章、收藏一篇 | MrRSS 中这些文章变为已读，收藏的那篇在「收藏」里；Fiery Feeds 上的状态不会被 MrRSS 改回去 | |
| 15 | 在 MrRSS 中读几篇、收藏一篇 | Fiery Feeds 刷新后一致 | |
| 16 | Fiery Feeds 或网页中取消订阅一个（先在 MrRSS 里收藏它的一篇文章） | MrRSS 侧栏这个订阅出现红色「已在 FreshRSS 取消」图标，文章和收藏都还在；右键只剩「从 MrRSS 移除」 | |

## 四、异常和冲突

| # | 操作 | 预期 | 结果 |
| --- | --- | --- | --- |
| 17 | 关掉 Mac 的网络（或 Surge 里暂时断开），在 MrRSS 中给某订阅改名 | 提示「已在本机保存，FreshRSS 可连接时会自动同步」；侧栏显示待同步图标 | |
| 18 | 恢复网络，点「同步」 | 图标消失，网页上已改名 | |
| 19 | 再断网，在 MrRSS 中把某订阅改名为「我的名字」；同时在网页上把它改为「网页的名字」；恢复网络后同步 | MrRSS 显示「网页的名字」，侧栏是失败图标，说明「在其他设备上被改过」；右键「重试同步」后，网页上变为「我的名字」 | |
| 20 | 断网时尝试取消订阅 / 删除分类 | 提示无法连接、本机没有任何改动 | |

## 五、重启和回归

| # | 操作 | 预期 | 结果 |
| --- | --- | --- | --- |
| 21 | 在终端按 Ctrl+C 停止测试版，再执行一次第一节里的启动命令，重新打开 http://127.0.0.1:1365/login | 订阅、分类、已读/收藏、待同步和「已取消」标记都和停止前一样 | |
| 22 | 在测试版中阅读文章、切换视图、搜索、全文提取等日常功能 | 和你现在用的版本一样正常，界面没有变化 | |
| 23 | 打开你平时用的 `/Applications/MrRSS.app` | 照常使用，数据没有任何变化（测试版没有碰它） | |

---

## 六、测试结束后清理

1. 停止测试版：在终端按 Ctrl+C。
2. 删除测试数据和源码：

```bash
rm -rf ~/MrRSS-test-data ~/MrRSS-test-src
```

3. Fiery Feeds：删除 `mrrss-test` 账户。
4. FreshRSS：用管理员登录，在「管理 → 用户管理」删除 `mrrss-test`。

---

## 遇到问题时发给我什么

- 出问题的编号，以及你看到的提示文字（截图需先遮住密钥）。
- 测试版运行时的日志，在 `~/MrRSS-test-data/logs/debug.log`。日志中的密钥已自动遮挡，但发送前请再用下面的命令确认一遍，输出应为 `0`：

```bash
grep -c "你的RSSHub密钥" ~/MrRSS-test-data/logs/debug.log
```

（把「你的RSSHub密钥」替换成真实密钥。这条命令只在你自己的 Mac 上运行。）
