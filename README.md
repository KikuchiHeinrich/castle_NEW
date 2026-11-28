# backend-template-go

冰社后端通用的 Go+Echo+配置中心+账号中心 的模板！

## 在开始之前

搞后端写代码是工作中的很大一部分，但是还有一部分是如何防止你写的代码变成别人的小鸡（）因此，保持定时更新依赖是一个好习惯。请在开始写代码之前，把 `.github/dependabot.yml` 中的 assignee 换为你自己的 GitHub 账号，做自己后端的第一责任人！

## 本模板包含

1. 基础的 Go v1.27 和 Echo v5 框架依赖
2. 配置中心读取配置的模板 (internal/config/config.go)
3. 一些常用的 Echo Middleware
4. 标准 OIDC 登录、Redis 登录状态与应用会话，以及本服务独立签发和刷新的 HS256 JWT
5. MongoDB 和 Redis 的一些常用操作(InitDB)。如果使用 PostgreSQL ，推荐使用 gorm
6. 通知中心接入 // TODO：切换到 gRPC
7. 独立端口的 Prometheus 指标：Go/进程、Redis 状态与连接池、HTTP 请求；[接入说明](docs/2026-10-29-metrics.md)

## 如何使用

1. 全局将 `github.com/BingyanStudio/backend-template-go` 替换为你的项目的地址
2. 按需更改配置项和文件
3. `go mod tidy`
4. 将 `auth.redirect_url` 设置为前端登录回调页面，并配置 Redis
5. 开写！

## 配置模板

```yaml
auth:
  client_id: "your-client-id"
  client_secret: "your-client-secret"
  discovery_url: "https://id.example.com/.well-known/openid-configuration"
  redirect_url: "https://your-project.bingyan.net/login/callback"
  scopes: "openid profile email"
  jwt_secret: "replace-with-at-least-32-random-bytes"
# mongo:
#   uri: "mongodb://your-project:password@mongodb.databases:27017/your-project"
#   database: "your-project"
redis:
  addr: "your-project:6379"
  password: ""
  db: 0
debug: false
port: 3000
metrics_port: 9090 # 省略或为 0 时使用 9090，必须与业务端口不同
notification_api: "http://hustapp-push-system.hustapp-push-system/internal"
skipper_paths:
  - "/skipped_path"
sentry_dsn: "your-sentry-dsn"
```
