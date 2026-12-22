# Admin Dock 功能设计：多标签筛选、账号备注与可选登录鉴权

日期：2026-12-22

## 1. 背景与目标

Admin Dock 当前是一个轻量的 Go + SQLite + Vue 3 后台导航启动台，支持按环境（`prod` / `test` / `dev`）筛选、关键词搜索、自动抓取站点标题与图标、自定义图标上传及 CRUD 管理。

本次需求不进行无关的整体重构或性能专项优化，专注新增三项相互配合的功能：

1. **多标签（Tag）与单选筛选**：每个后台站点可添加多个标签，首页支持按标签单选筛选，搜索同时覆盖标签。
2. **账号、密码与备注 + 卡片快捷查看**：每个站点可选保存用户名、密码和备注；首页卡片左上角提供快捷入口，无需进入「管理模式」即可弹出查看、明文切换和一键复制。
3. **可选的 `.env` 登录鉴权**：默认关闭（保持零门槛体验）；当在 `.env`（或环境变量）中配置登录密码后自动启用，保护保存的站点及账号密码。

### 非目标（Out of Scope）

- 不做多用户账号体系、角色权限或 OAuth/SSO。
- 不做独立的标签管理页（标签随站点增删自动聚合与回收）。
- 不做数据库字段落盘加密（当前通过 `.env` 登录鉴权 + 内网/宿主机访问控制保护；如后续需要可独立演进）。
- 不做本次功能之外的存量代码重构或样式文件拆分。

---

## 2. 方案对比与决策

### 2.1 登录鉴权方案

| 方案 | 做法 | 取舍 |
|---|---|---|
| **方案 A（已选定）**：内置登录页 + HttpOnly Cookie 会话 | `.env` 配置 `AUTH_PASSWORD` 即启用；后端提供 `/api/auth/*` 接口与 HMAC-SHA256 签名 Cookie 中间件；前端渲染统一风格的登录页和顶栏退出按钮 | 比 Basic Auth 多一套轻量接口和登录组件，但体验完整、支持可靠退出、兼容浏览器密码管理器，且不增加 Go 第三方依赖 |
| **方案 B（放弃）**：HTTP Basic Auth | 后端中间件校验 `Authorization: Basic` | 改动最少，但浏览器原生弹窗生硬、难以可靠退出、移动端体验差 |

### 2.2 数据存储方案（Builder/实现决策，已同步确认）

- **标签存储**：新增规范化关联表 `bookmark_tags(bookmark_id, tag, sort_order)` + 外键 `ON DELETE CASCADE` + 索引，优于 JSON 字段——查询、排序和去重更干净，且写入与主表置于同一 SQLite 事务内保证原子性。
- **账号与备注存储**：通过幂等迁移在 `bookmarks` 表直接新增 `username`、`password`、`notes` 三列，老数据库升级不丢数据。
- **会话签名密钥**：未显式配置 `AUTH_SECRET` 时，后端自动生成随机 32 字节密钥并持久化到 SQLite `app_meta` 表，容器或进程重启后已登录会话不会无故失效。

---

## 3. 详细设计

### 3.1 数据库结构与迁移（`internal/app/store.go`）

1. **启用外键约束**：修复 `OpenStore` 中 `:memory:` 模式未开启 `foreign_keys` 的情况，确保文件库和内存测试库都执行 `PRAGMA foreign_keys = ON`。
2. **幂等表结构迁移**：
   - `bookmarks` 表创建语句包含新列；对已有数据库，通过 `PRAGMA table_info(bookmarks)` 检测缺失列并执行：
     - `ALTER TABLE bookmarks ADD COLUMN username TEXT NOT NULL DEFAULT ''`
     - `ALTER TABLE bookmarks ADD COLUMN password TEXT NOT NULL DEFAULT ''`
     - `ALTER TABLE bookmarks ADD COLUMN notes TEXT NOT NULL DEFAULT ''`
   - 新增 `bookmark_tags` 表：
     ```sql
     CREATE TABLE IF NOT EXISTS bookmark_tags (
       bookmark_id INTEGER NOT NULL,
       tag TEXT NOT NULL,
       sort_order INTEGER NOT NULL DEFAULT 0,
       PRIMARY KEY (bookmark_id, tag),
       FOREIGN KEY (bookmark_id) REFERENCES bookmarks(id) ON DELETE CASCADE
     );
     CREATE INDEX IF NOT EXISTS idx_bookmark_tags_tag ON bookmark_tags(tag COLLATE NOCASE);
     ```
   - 新增 `app_meta` 表：
     ```sql
     CREATE TABLE IF NOT EXISTS app_meta (
       key TEXT PRIMARY KEY,
       value TEXT NOT NULL
     );
     ```
3. **读写模型与事务**：
   - `Bookmark` 结构体新增：
     - `Tags []string` (`json:"tags"`，空时始终初始化为 `[]string{}`，序列化为 `[]` 而非 `null`)
     - `Username string` (`json:"username"`)
     - `Password string` (`json:"password"`)
     - `Notes string` (`json:"notes"`)
   - `BookmarkInput` 结构体新增同名字段 `Tags`、`Username`、`Password`、`Notes`。
   - **事务与连接池安全**：由于 `OpenStore` 设置了 `db.SetMaxOpenConns(1)`，`Create` / `Update` 在 `tx` 事务内完成存在性校验（如 `UPDATE` 检查 `RowsAffected`）、主表写入和 `bookmark_tags` 替换（按顺序 `INSERT OR IGNORE` 做防御性去重），**先 `tx.Commit()` 再调用 `s.Get(id)`**，避免单连接池死锁。`IsConflict` 同时收窄或配合去重逻辑，避免标签冲突被误报为网址重复。
   - `List` 使用两次查询（一次查 `bookmarks`，一次按 `bookmark_id, sort_order` 批量查全部 `bookmark_tags` 并在内存组装），避免 N+1 查询；`Get(id)` 同步加载 `username`、`password`、`notes` 和有序 `tags`。
4. **输入校验与规范化（`NormalizeInput`）**：
   - `Tags`：逐项 `strings.TrimSpace`，丢弃空项；按小写去重并保留首次出现的大小写；单标签最多 **30 个字符（rune）**；单条书签最多 **10 个标签**。超限返回 `400` 中文错误提示（`每个标签不能超过 30 个字符`、`最多添加 10 个标签`）。
   - `Username`：`strings.TrimSpace`，最多 **120 个字符（rune）**（超限提示 `用户名不能超过 120 个字符`）。
   - `Password`：不做 trim（保留首尾空格以防真实密码含空格），最多 **256 个字符（rune）**（超限提示 `密码不能超过 256 个字符`）。
   - `Notes`：`strings.TrimSpace`，最多 **1000 个字符（rune）**，保留换行符（超限提示 `备注不能超过 1000 个字符`）。

### 3.2 登录鉴权（`cmd/server/env.go`、`internal/app/auth.go`、`internal/app/handler.go`）

1. **环境变量与 `.env` 加载**：
   - 配置项（均记录在 `.env.example` 并通过 `docker-compose.yml` 的 `environment:` 使用 `${VAR:-}` 透传；空字符串视为「使用默认值」而非非法配置）：
     - `AUTH_PASSWORD`：留空（默认）时**关闭鉴权**；配置非空值时**自动开启鉴权**。
     - `AUTH_USERNAME`：开启鉴权时的登录用户名，留空默认 `admin`。
     - `AUTH_SECRET`：可选，HMAC-SHA256 会话签名密钥；仅在开启鉴权且留空时自动生成 32 字节随机十六进制串并通过 `INSERT OR IGNORE` + `SELECT` 持久化到 `app_meta`（`key = 'auth_secret'`）。
     - `AUTH_SESSION_TTL`：可选，会话有效期（Go duration 格式，如 `168h`、`24h`），留空默认 `168h`（7 天），最小 `5m`（非空且非法时启动报错并给出清晰日志）。
     - `AUTH_COOKIE_SECURE`：可选，留空或 `auto`（默认）/ `true` / `false`（其它非空值启动报错）。`auto` 时根据请求是否为 TLS 或 `X-Forwarded-Proto: https` 决定 Cookie 的 `Secure` 标记，兼顾本地/内网 HTTP 与反向代理 HTTPS。
   - `.env` 文件读取：服务启动时若当前工作目录存在 `.env`，自动解析 `KEY=VALUE`（跳过空行和以 `#` 开头的注释行，**不截断未加引号值中的 `#`** 避免含 `#` 的密码被截断，支持可选成对单/双引号及 `export ` 前缀），**仅写入尚未在系统环境变量中设置的键**，确保 Docker Compose / 命令行显式环境变量优先级最高。
   - 忽略敏感文件：同时将 `.env` 加入 `.gitignore` 和 `.dockerignore`，防止提交或打入镜像构建上下文。
2. **会话、缓存与安全机制**：
   - Cookie 名称：`admin_dock_session`，属性：`Path=/`、`HttpOnly=true`、`SameSite=Lax`、`MaxAge=int(ttl.Seconds())`（退出清理 Cookie 时保持相同 `Path`/`HttpOnly`/`SameSite`/`Secure` 属性）。
   - 签名方案：Token 格式为 `base64url(username + "|" + expUnix) + "." + base64url(HMAC-SHA256(derivedKey, payload))`；解析时用 `strings.LastIndex(payload, "|")` 切分，兼容用户名包含 `|` 的情况。
   - `derivedKey = HMAC-SHA256(authSecret, authUsername + "\x00" + authPassword)`：一旦修改 `.env` 中的用户名或密码并重启，旧 Cookie 会自动失效。
   - 登录校验：对用户名和密码分别做 SHA-256 后使用 `subtle.ConstantTimeCompare` 常量时间比对。
   - 防爆破限流（实现默认决策）：对 `POST /api/auth/login` 使用基于 `net.SplitHostPort(r.RemoteAddr)` 的内存滑动窗口限流（5 分钟内连续失败达到 10 次返回 `429 Too Many Requests`、`尝试次数过多，请稍后再试`，登录成功清零，附带惰性过期清理）。
   - **缓存头保护**：
     - 所有 `/api/bookmarks*` 和 `/api/auth/*` JSON 响应设置 `Cache-Control: no-store`，防止代理或浏览器缓存含密码/会话状态的响应。
     - `/api/bookmarks/:id/icon` 在关闭鉴权时维持原有 `public, max-age=31536000, immutable`；开启鉴权时改为 `private, no-cache` + `Vary: Cookie`，防止反向代理缓存受保护的图标。
3. **鉴权 API 与路由权限**：
   - 保持 `NewHandler(store, staticDir)` 兼容（默认无鉴权），新增 `NewHandlerWithAuth(store, staticDir, auth)` 供 `main.go` 与测试使用。
   - **始终公开**：
     - `GET /api/health`（保障 Docker 健康检查）
     - `GET /api/auth/status`：返回 `{ "enabled": bool, "authenticated": bool, "username": string }`（未登录或未启用时 `username` 为空字符串）
     - `POST /api/auth/login`：接收 `{ "username": string, "password": string }`；未启用鉴权时直接返回 `200 { "enabled": false, "authenticated": true, "username": "" }`；启用时校验通过则下发 Cookie 并返回 `200 { "enabled": true, "authenticated": true, "username": ... }`，失败返回 `401 { "error": "用户名或密码错误" }`
     - `POST /api/auth/logout`：清除 Cookie 并返回 `204 No Content`
     - 前端静态资源（`/` 及静态文件），以便浏览器加载登录页
   - **需鉴权（鉴权中间件在路径/ID 解析之前拦截，开启鉴权且未登录时统一返回 `401 { "error": "请先登录" }`）**：
     - `/api/bookmarks`（`GET`、`POST`）
     - `/api/bookmarks/preview`（`POST`）
     - `/api/bookmarks/:id`（`PUT`、`DELETE`）
     - `/api/bookmarks/:id/icon`（`GET`）

### 3.3 前端交互与界面（`client/src/`）

1. **认证流程与登录页（`LoginView.vue` + `App.vue` + `api.js`）**：
   - `<svg class="icon-sprite">` 始终挂载在根模板顶部，确保 `LoginView.vue` 内的 `<SvgIcon>` 正常显示。
   - 启动时先进入 `authChecking` 等待 `GET /api/auth/status`（避免未登录时闪现主界面骨架屏；若网络异常则显示可重试提示）：
     - `enabled === false`：直接进入现有首页，与当前体验完全一致，顶栏不显示退出按钮。
     - `enabled === true && !authenticated`：展示与 Admin Dock 统一视觉风格的居中登录卡片（品牌图标、用户名输入框留空配 placeholder `默认 admin`、密码输入框带显示切换、登录按钮、错误提示），此时不请求 `/api/bookmarks`，且屏蔽全局 `⌘/Ctrl+K` 快捷键。
     - `enabled === true && authenticated`：加载书签列表，并在顶栏右上角显示轻量的「退出」按钮（窄屏 `<= 590px` 紧凑展示以防挤占顶栏）。
   - 在 `client/src/api.js` 集中拦截非 `/api/auth/login` 请求的 `401` 响应（含 `previewBookmark`）：一旦命中即触发回调，清空内存中的书签列表、关闭所有已打开弹窗、切回登录页并弹出提示「登录已过期，请重新登录」。
   - 点击「退出」后调用 `POST /api/auth/logout`，清空本地书签数据并切回登录页。

2. **首页 Tag 单选筛选与搜索（`App.vue`）**：
   - 在现有环境筛选行下方新增一行 Tag 筛选条，**仅在至少存在 1 个标签时显示**。
   - 结构：`全部` + 所有已用标签（跨书签按小写聚合归并、展示最先出现的写法，按总使用次数降序、名称升序排列），每项显示标签名和对应书签总数（与环境筛选计数口径一致）；支持横向滚动与单选激活态；再次点击已激活标签可切回 `全部`。
   - 若编辑/删除后当前选中的标签已不存在，自动重置为 `全部`。
   - 筛选逻辑：`environment` ∧ `selectedTag`（大小写不敏感匹配）∧ `query`；搜索框同时匹配 `title`、`url`、`environment`、`tags`、`username`、`notes`（**不匹配 `password`**，避免通过搜索猜测密码）。
   - 「清除筛选」同时重置 `query`、`environment` 和 `selectedTag`，空态提示更新为「换个关键词、环境或标签试试。」。

3. **卡片展示与账号/备注快捷入口（`BookmarkTile.vue` + `BookmarkDetailModal.vue`）**：
   - 卡片主体点击行为保持不变：非管理模式下新标签页打开目标 URL，管理模式下打开编辑弹窗。
   - **Tag 展示与卡片高度适配**：卡片底部在域名下方增加一行精简 Tag 标签，最多显示 2 个（单标签过长自动省略），超过 2 个显示 `+N`（`title` 属性展示完整标签列表）。同步调整 `.launch-tile` 在 4 个响应式断点下的高度与内边距，保证有/无标签卡片视觉对齐，且 hover 时 `.open-indicator` 不与标签行碰撞（在有标签时平滑交叉淡入或留足垂直间距）。
   - **快捷凭证/备注入口**：
     - 当站点填写了 `username`、`password` 或 `notes` 任意一项，且当前不在管理模式时，在 `<article class="launch-tile">` 内以 `<a class="tile-link">` 的**同级元素**（而非嵌套在 `<a>` 内）渲染左上角轻量圆角小按钮（尺寸兼顾 320px 双列窄屏不遮挡居中 `AppIcon`；含用户名/密码时显示钥匙图标，仅含备注时显示备注图标；桌面和移动端均可见可点）。
     - 点击该按钮打开紧凑的 `BookmarkDetailModal.vue`：
       - 顶部：站点图标、标题、环境徽章、域名与关闭按钮。
       - 内容区（仅展示已填写项）：
         - **用户名**：等宽字体展示 + 一键「复制」按钮。
         - **密码**：每次打开/切换书签均重置为默认打码隐藏（`••••••••`），提供「显示/隐藏」切换按钮 + 一键「复制」按钮（隐藏状态下也能直接复制真实密码）。
         - **备注**：支持多行换行展示（`pre-wrap`）+ 一键「复制」按钮。
         - **标签**：若存在标签，完整列出全部标签（方便查看卡片上被折叠的 `+N` 标签）。
       - 底部：「编辑」按钮（直接切入编辑弹窗）+「打开站点」主按钮。
   - **弹窗滚动锁统一管理**：由 `App.vue` 通过单一状态（`modalOpen || Boolean(detailBookmark) || Boolean(pendingDelete)`）统一控制 `body.modal-open`，避免从详情浮层直接切入编辑弹窗时发生滚动锁竞态；全局 `⌘/Ctrl+K` 在任一弹窗打开时暂停触发。
   - **剪贴板复制兼容**：封装 `copyText(text)` 工具，优先使用 `navigator.clipboard.writeText`，在非 HTTPS 局域网 IP 环境下自动降级为隐藏 `textarea` + `document.execCommand('copy')`，复制成功后给出按钮短态切换或 Toast 提示。

4. **新增/编辑弹窗扩展（`BookmarkModal.vue`）**：
   - **标签字段**：
     - 标签输入容器展示已选标签芯片（点击 `×` 删除），输入框监听按键时先过滤 `event.isComposing`（避免中文输入法选词回车误触发），支持按 `Enter`（阻止表单提交）、英文逗号 `,` 或中文逗号 `，` 确认新增，空输入时按 `Backspace` 删除最后一个标签；失焦或直接提交时若输入框仍有未回车文字，也自动纳入标签。
     - 下方展示「已有标签」快捷点选列表（按小写去重并自动排除当前已选标签，输入时实时过滤），点击即可快速添加。
   - **账号与备注字段**（均可选）：
     - 用户名（`autocomplete="off"`）+ 密码（同行两列布局，小屏自动堆叠；密码支持切换显隐，设置 `autocomplete="new-password"` 避免浏览器误填登录态密码）。
     - 备注多行文本框（2~3 行，支持最大 1000 字），在 `styles.css` 中补齐 `textarea` 的基础字体继承与 `:focus-visible` 样式。

---

## 4. 留给实现的边界与验证要点

- **后端测试（`go test ./...`）**：
  - `Store`：旧表结构升级迁移测试、多标签增删改查及顺序/去重/上限校验、删除书签级联清理 `bookmark_tags`、`username`/`password`/`notes` 读写及密码空白保留。
  - `Handler` + `Auth`：默认无鉴权直通；开启鉴权后未登录访问书签/预览/图标返回 `401`、`/api/health` 保持 `200`；正确登录下发 Cookie 后正常访问；错误密码返回 `401` 与连续失败限流 `429`；退出后 Cookie 失效；修改密码后旧 Cookie 自动失效；`.env` 解析不覆盖已有环境变量。
- **前端构建与验证**：
  - `npm run build` 无错误；`go test ./...` 与 `go vet ./...` 全部通过；`docker compose config` 校验通过。
  - 真实启动服务（开启与关闭鉴权两种状态）并在浏览器验证登录、退出、添加多标签、单选筛选、卡片快捷查看/复制密码及编辑流程。
