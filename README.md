# Dujiao-Next

Dujiao-Next is a digital goods e-commerce platform. This repository contains the complete
application: the Go backend, the customer storefront, and the admin panel.

## 网页安装向导（V免签改造版）

向 `main` 推送后，GitHub Actions 会先测试，再自动构建并发布完整安装包到 [Releases](https://github.com/wstimin/faka/releases/latest)，无需手动打标签。发布版本读取 `internal/version/version.go` 中的 `Version`，使用 `v1.5.3-faka.N` 命名，每次更新先递增版本再推送；也可在 Actions 手动运行发布工作流。Linux x86_64 服务器下载名称含 `Linux_x86_64` 的 ZIP 或 TAR.GZ；`Source code` 是源码，不含可执行程序。

完整 Linux 安装包包含商城前台、管理后台、V免签 Fox 驱动和首次安装页面。服务器无需安装 Go、Node、PHP，也不需要手动创建 MariaDB 数据库。自动发货需要可连接的 Redis。

1. 上传完整安装包并解压，在解压目录用 root 执行一次 `bash start.sh`。脚本安装到 `/opt/dujiao-next-vmq` 并配置开机启动；已有商城数据不会被覆盖。
2. 打开脚本显示的专属安装链接，将 `SERVER_IP` 替换为公网 IP。默认端口 `8081`，与 V免签 `8080` 分开；也可在 1Panel 创建反向代理，目标填写 `http://127.0.0.1:8081`，通过自己的域名打开同一个安装链接。
3. 在网页填写 Redis 的宿主机地址、映射端口及密码，设置管理员和网站地址。密码至少 8 个字符，包含大写、小写和数字。专属链接会自动填写安装授权码，无需手工复制；直接访问 `/install` 时，授权码可从 `/opt/dujiao-next-vmq/.install-token` 读取。
4. 程序验证 Redis 数据库 `0` 和 `1` 的连接，在临时目录完成建表、管理员哈希和站点配置初始化，成功后一次性提交。连接失败或初始化失败可以修改信息重试。页面等到商城健康检查通过才跳转 `/admin/`。

网页安装的配置位于 `/opt/dujiao-next-vmq/db/config.yml`，数据库位于同目录 `dujiao.db`；管理员明文密码不写入配置。备份整个 `db/`（包含配置和密钥）及 `uploads/`。旧版根目录 `config.yml` 仍按原方式读取。已有配置或数据库会锁定安装，配置丢失时应恢复备份，不要删除数据库重新安装。

安装向导支持简体中文、繁体中文和英文。启动脚本创建 `dujiao-next-vmq.service`，查看日志用 `journalctl -u dujiao-next-vmq -n 60 --no-pager`。正式收款前请为商城配置 HTTPS，并做一笔小额实付确认手机监控、回调和自动发货。

## 16688 对接

`v1.6.3-faka.15` 在下单前检查代理库存和报价，付款后再次询价。库存同步只调整 16688 的可售状态，保留商品的手动上下架选择。采购结果不明或卡密数量异常时，请在「采购单管理 → 采购核对中 → 详情」核实上游记录。没有上游单号时至少等待两分钟。仅在确认未成单且未扣款时解除重试限制，已扣款请核实后补发完整内容。多份卡密每行一份，不要重复提交采购。

`v1.6.3-faka.14` 修正平台钱包余额显示，并为连接测试增加脱敏错误提示。若[官方在线调试](https://www.16688.com.cn/api/purchase/demo/)提示 OpenAPI 暂停，请暂缓上架依赖该货源的商品。余额查询成功仅代表该接口可用，仍需核实商品、询价、下单和查单权限。

`v1.6.3-faka.13` 新增 16688 已代理货源对接。后台新增站点选择 16688，填写 App ID 和 Secret，测试通过后选择商品导入。导入默认下架，确认成本、加价和库存后手动上架。仅支持人民币采购，付款后会扣运营钱包，首次上线前请用小额订单验证。采购结果不明须按订单号核对上游记录，切勿重复采购。

## 店面模板

`v1.6.3-faka.12` 同步官方主分支 `58922e8`，支持经典、数字保险库、鎏金、精密科技四套模板。后台可配置默认明暗模式及结算默认支付渠道。商品回收站继续保留历史订单、卡密和定价数据，恢复后默认下架。

`v1.5.3-faka.6` 新增鎏金模板。后台「系统设置 → 模板配置」可选择经典、数字保险库或「鎏金模板」，保存后刷新前台生效。鎏金使用暖米白、复古金和深棕灰配色，复用现有购买流程；游客查询和会员订单采用紧凑表格，点击「查看卡密」在当前页面弹出原始发货内容，可复制或下载。超过接口预览上限的内容只允许下载完整版，避免复制不完整内容。首页、商品中心和分类页跟随后台切换卡片或列表布局。

## 网页版本更新

`v1.5.3-faka.8` 支持在后台「系统设置 → 基础设置 → 后台入口」修改后台路径，此项单独保存。确认框会显示新的完整登录地址；支持托管重启的正式安装包保存后自动重启，确认新入口可访问后跳转。其他部署保存后需手动重启。重启前旧入口仍有效，重启生效后旧入口不再提供后台页面，也不会跳转到新入口。请先记下新地址；如果反向代理按旧路径配置，需要同步调整。路径保存在程序实际读取的配置文件中，不写入公开站点配置；`WEB_ADMIN_PATH` 环境变量覆盖时禁止在页面修改。

GitHub Release 正式安装包已启用后台更新。登录后台后点击顶部「检测更新」，更新源固定为 `wstimin/faka`，面板会显示来源、当前版本和最新版本。点击「一键升级」并确认后，页面显示下载、SHA-256 校验、解压和替换进度；通过 `start.sh` 托管的服务会自动重启，确认目标版本启动后自动刷新网页。下载失败或校验失败不会继续替换。未由可重启服务托管的程序只下载替换，需要手动重启，页面会明确提示。

更新只替换程序，保留 `db/`、配置、密钥、商品、卡密及上传文件，并保留上一版二进制备份。新版本启动可能进行数据库迁移，升级前请备份配置和数据库；已有回滚入口和 CLI 回滚保留原来的迁移风险校验，不自动强制回滚数据库。源码自行构建仍默认禁止在线更新；此前本地提供的 `BuildType=source` 安装包需先手工换成此仓库的 Release 包，之后才能使用网页升级。

## V免签 Fox 对接（本地改造版）

此源码增加 `V免签 Fox` 支付驱动，适用于 Fox V3 的 HMAC-SHA256 接口，支持人民币支付宝和微信收款。请使用本仓库的完整安装包；直接运行官方在线安装脚本下载的程序不包含此驱动。本改造版检测更新和下载均使用 `wstimin/faka`，不会查询官方仓库。

安装后在后台「支付渠道」新增渠道：

| 项目 | 填写内容 |
| --- | --- |
| 支付服务商 | V免签 Fox |
| 支付方式 | 支付宝或微信；同时收款时分别创建两个渠道 |
| 交互方式 | 跳转支付 |
| 网关地址 | Fox 服务根地址，例如 `http://服务器IP:8080`；不加 `/api/order/create` |
| 通讯密钥 | Fox 后台的通讯密钥；不是商城 JWT、管理员密码或易支付商户密钥 |
| 异步通知地址 | `https://商城域名/api/v1/payments/callback` |
| 同步返回地址 | `https://商城域名/pay` |

通知和返回地址会按当前后台访问域名预填，保存前确认它们是商城正式域名。商城货币设置为 `CNY`，Fox 上传对应收款码，配套监控 APK 保持在线。Fox 默认要求回调使用公网 HTTPS，因此正式收款前须完成商城域名和证书配置。Fox 的全局默认通知/返回地址可留空，本驱动每次下单都会传入。

顾客付款后由 Fox 验签回调确认订单，商城沿用现有的支付成功和发货流程。金额区分产生的实际付款金额由 Fox 收银台显示，回调按签名中的原始订单金额核对；重复通知不会重复入账。浏览器返回页本身不会确认付款。部署后仍需做一笔小额实付，确认手机监控、回调和卡密发货整条链路。

## ❤️ Brand Partners (Sponsors)

<table>
<tr>
<td width="180"><a href="https://niub.me"><img src="assets/partners/niub.png" alt="openmodel" width="150"></a></td>
<td> <a href="https://niub.me">NIUB — 数字服务，一站直达(DujiaoNext自营旗舰店)</a> 正在寻找更便捷的 AI 服务、社交账号或数字礼品卡？NIUB（niub.me）专注提供多种虚拟商品与数字服务，让不同类型的数字需求都能在一个站点完成选购。</td>
</tr>
<tr>
<td width="180"><a href="https://t.me/okktrxbot"><img src="assets/partners/okk-bot.png" alt="openmodel" width="150"></a></td>
<td> <a href="https://t.me/okktrxbot">OKK能量-能量租赁 · 转 USDT 省 80%+ 手续费 · 钱包出入账实时监听 · 群聊秒查地址</a> 转 USDT 前先租一笔能量，比直接消耗 TRX 更省手续费。能量谷峰计价制，采用全网智能比价，自动选择最低报价。</td>
</tr>



</table>

## Tech Stack

| Layer | Stack |
| --- | --- |
| Backend | Go 1.26 · Gin · GORM · SQLite / PostgreSQL |
| Auth | JWT (separate admin / user realms) · Casbin RBAC · TOTP 2FA |
| Async | asynq on Redis (optional — the server runs without it) |
| Config | Viper (`config.yml`) |
| Frontend | Vue 3 · Vite · TypeScript · Tailwind CSS v4 · pnpm 10 |
| Admin UI | shadcn-vue / reka-ui |

## Repository Layout

```
.
├── cmd/server/               # entry point; also hosts the `admin` operator subcommands
├── internal/
│   ├── app/                  # composition root
│   │   ├── container/        # dependency-injection container
│   │   ├── httpserver/       # Gin router, route groups, middleware
│   │   └── jobs/             # asynq worker service and consumers
│   ├── bootstrap/            # per-module wiring (adapters.go + wiring.go)
│   ├── modules/              # 35 business modules — one vertical slice per domain
│   ├── workflows/            # use cases that span several modules
│   ├── platform/             # framework-facing infrastructure
│   │   ├── database/gormdb/  # connection, auto-migration
│   │   └── http/             # response envelope, Gin helpers
│   ├── shared/               # dependency-free primitives (money, jsonmap, serial …)
│   ├── authz/                # Casbin RBAC: policy model, built-in role seeds
│   ├── web/                  # SPA embedding and mounting (build-tag gated)
│   ├── architecture/         # architecture guard tests — no production code
│   ├── cache/ config/ constants/ crypto/ i18n/ logger/ queue/ version/
│   └── admincmd/ htmltext/ persistence/ telegramidentity/ testkit/ upstream/
├── frontend/
│   ├── admin/                # admin panel SPA        (dev :5174)
│   └── user/                 # customer storefront SPA (dev :5173)
├── config.yml.example
├── Dockerfile                # single full-stack image
└── .goreleaser.yaml
```

Runtime directories created on first start: `db/` (SQLite), `uploads/`, `logs/`.

## Architecture

A modular monolith. Each domain under `internal/modules/<name>/` is a vertical slice with its
own layers:

| Layer | Holds | May import |
| --- | --- | --- |
| `domain/` | entities, value objects, business invariants | nothing from the other layers |
| `application/` | use cases, port interfaces | `domain`, `contract` |
| `infrastructure/` | GORM stores, gateways, queue adapters | `domain`, `application` ports |
| `transport/` | HTTP handlers, presenters | `application` contracts |
| `contract/` | port interfaces the application layer depends on, and the module's public surface for other modules | — |

**These rules are enforced by tests, not convention.** `internal/architecture/` parses every
import in the tree and fails the build on violations. The main ones:

- `domain` must not reach into `application`, `infrastructure`, or `transport`
- `application` must not import Gin or asynq — no transport libraries in use cases
- only a module's `infrastructure/gormstore` adapter may import GORM
- `transport` depends on application contracts, never on concrete stores
- `internal/shared` stays free of modules, GORM, Gin, and asynq
- `internal/platform` must not depend on business modules

Run them with the rest of the suite: `go test ./internal/architecture/...`

Modules never import each other's internals — they talk through `contract/`, and the wiring
lives in `internal/bootstrap/<module>/`.

### RBAC

Every `/api/v1/admin/...` route passes through Casbin. The permission catalog is generated
from the live route table, but the **built-in roles are hand-maintained** in
`internal/authz/bootstrap.go`. Adding an admin route without adding it to a role seed leaves
that route reachable only by the super admin. `internal/app/httpserver/rbac_coverage_test.go`
checks that every registered route is covered.

## Build Tags

| Tag | Effect |
| --- | --- |
| *(none)* | API only. No SPAs mounted — the default for local development. |
| `fullstack` | Embeds `internal/web/dist/{admin,user}` into the binary via `go:embed`. |
| `release` | Production behavior for outbound URL building. |

`go:embed all:dist/admin all:dist/user` requires **both** directories to exist, so a
`fullstack` build fails outright if the frontends were not built first. A plain `go build`
does not compile `embed_fullstack.go` — after touching `internal/web/`, verify with
`go build -tags release,fullstack ./cmd/server`.

## Run Modes

```bash
./dujiao-next                 # all    — HTTP server + background worker (default)
./dujiao-next -mode api       # HTTP server only
./dujiao-next -mode worker    # background worker only
```

Operator subcommands ship in the same binary, so a container needs no extra tooling:

```bash
./dujiao-next admin list-admins
./dujiao-next admin reset-password
./dujiao-next admin reset-2fa
```

## Frontend Notes

Two independent SPAs, both built with Vite and embedded at release time.

**Mount points.** The storefront is served at `/`; the admin panel at `web.admin_path`
(default `/admin`). `/api`, `/uploads`, and `/health` are reserved prefixes — an unmatched
path under them returns 404 instead of falling through to the SPA shell. Adding a new
top-level backend prefix means updating `reservedPaths` in `internal/web/handler.go`.

**The admin base path is resolved at runtime, not at build time.** Since `web.admin_path` is
configurable, `pnpm run build:fullstack` only injects a `<base href="__DJ_ADMIN_BASE__/">`
placeholder, which the server rewrites on startup. Consequences for admin code:

- native `<a href>` and `window.location` navigation must go through `adminUrl()` in
  `src/utils/adminBase.ts`
- `<router-link :to>` and `router.push()` must **not** — vue-router already carries the base,
  and prefixing again yields `/admin/admin/...`

**Storefront templates.** The customer frontend ships more than one look, selected by the
`storefront_template` site setting (`classic`, `vault`). Template pages live in
`src/templates/<name>/` and fall back to `src/views/` when a page has no template-specific
version; see `src/templates/registry.ts`. Append `?template=vault` to preview one locally.

**i18n.** Both frontends and all API responses are localized — Simplified Chinese, Traditional
Chinese, and English. Do not hard-code user-facing strings on either side.

## Quick Start (Deploy)

### Official one-click installer (Ubuntu / Debian)

On a fresh Ubuntu 22.04+ or Debian 12+ server, download and run the official
interactive installer:

```bash
curl -fsSL https://raw.githubusercontent.com/dujiao-next/dujiao-next/main/scripts/dujiao-next-manager.sh \
  -o /tmp/dujiao-next-manager.sh
sudo bash /tmp/dujiao-next-manager.sh install
```

The installer deploys the release binary with systemd, an isolated local Redis,
Nginx, SQLite, and a Let's Encrypt certificate. After installation, reopen the
management menu with:

```bash
sudo dujiao-next-manager
```

Common automation-friendly commands are also available:

```bash
sudo dujiao-next-manager status
sudo dujiao-next-manager logs app
sudo dujiao-next-manager restart
sudo dujiao-next-manager configure-domain
sudo dujiao-next-manager configure-admin-path
sudo dujiao-next-manager renew-cert
sudo dujiao-next-manager admin-reset-password
sudo dujiao-next-manager admin-reset-2fa
sudo dujiao-next-manager uninstall
```

The first release supports a single non-wildcard domain on Ubuntu/Debian only.
It does not adopt an existing manual installation. If SMTP is skipped, configure
it in the admin panel before enabling email-verification registration. Application
data lives in `/opt/dujiao-next`; installer state is stored in
`/etc/dujiao-next/install-state.json`. TLS failures leave only the ACME challenge
endpoint enabled, and `install` can be rerun after DNS or firewall repair. Safe
uninstall creates and verifies a `0600` recovery archive under
`/var/backups/dujiao-next` before deleting managed data.

### Manual binary installation

Download the latest `dujiao-next_*.tar.gz` from [Releases](https://github.com/dujiao-next/dujiao-next/releases):

```bash
tar -xzf dujiao-next_*.tar.gz
cp config.yml.example config.yml
# edit config.yml: set jwt.secret, user_jwt.secret, and web.admin_path
./dujiao-next
```

Full instructions: https://dujiao-next.com/deploy/

Or with Docker:

```bash
docker run -d -p 8080:8080 -v $PWD/config.yml:/app/config.yml:ro dujiaonext/dujiao-next:latest
```

## Quick Start (Develop)

Run the backend and the two frontends separately for hot reload:

```bash
go mod tidy && go run ./cmd/server   # :8080 — API only, no SPAs mounted

cd frontend/user  && pnpm install && pnpm run dev   # :5173
cd frontend/admin && pnpm install && pnpm run dev   # :5174
```

Both dev servers proxy `/api`, `/uploads`, `/sitemap.xml`, and `/robots.txt` to
`localhost:8080`. In production everything is same-origin, so these proxies are a
development-only concern.

> Use `pnpm` via corepack. `pnpm --dir X` does not read the `packageManager` field of the
> target directory and will pick the wrong version — `cd` into the package first.

## Building the Full-Stack Binary

```bash
goreleaser build --snapshot --single-target --clean
```

This builds both frontends, embeds them, and compiles with `-tags fullstack` — the same path
CI uses for releases. The manual equivalent:

```bash
(cd frontend/admin && pnpm run build:fullstack)   # injects the <base> placeholder
(cd frontend/user  && pnpm run build)
rm -rf internal/web/dist && mkdir -p internal/web/dist
cp -r frontend/admin/dist internal/web/dist/admin
cp -r frontend/user/dist  internal/web/dist/user
go build -tags release,fullstack -o dujiao-next ./cmd/server
```

Note that admin uses `build:fullstack`, not `build`. Plain `build` produces a bundle pinned to
`/`, which silently breaks a custom `web.admin_path`.

## Testing

```bash
go test ./...                              # full suite
go test ./internal/architecture/...        # dependency and layering guards
go test ./internal/modules/order/...       # one module

cd frontend/user  && pnpm run build        # includes vue-tsc type checking
cd frontend/admin && pnpm run build
```

Health check endpoint: `GET /health`

## Notes on Data Access

SQLite runs with `MaxOpenConns=1`. A store opens a transaction through
`WithinTransaction(func(tx contract.Transaction) error)`, and every query inside the closure
must go through that `tx` handle or a store bound to it via `WithTx(tx)`. Reaching for the
global DB handle instead asks for a second connection that will never be granted, deadlocking
the process — including indirectly, by calling a service that queries on its own. Read any
settings you need *before* opening the transaction, and keep outbound HTTP calls (payment
gateways and the like) outside it.

## Online Documentation

- https://dujiao-next.com
