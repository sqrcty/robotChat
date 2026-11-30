# robotChat

一个开箱即用的 AI 聊天机器人：Go 后端 + 原生 HTML / CSS / JavaScript 前端，对接 **DeepSeek-V4.1-Flash**，支持 SSE 流式输出与 Markdown 渲染。

![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)
![No dependencies](https://img.shields.io/badge/backend-stdlib%20only-8b5cf6)
![License](https://img.shields.io/badge/license-MIT-22d3ee)

| 欢迎页 | 对话 |
| :---: | :---: |
| ![欢迎页](docs/preview-welcome.png) | ![对话](docs/preview-chat.png) |

## 功能

- **流式回复**：SSE 逐字输出，带打字指示器，可随时「停止生成」。
- **Markdown 渲染**：代码块、表格、列表、引用；代码块一键复制。
- **安全**：API Key 只存在服务端；Markdown 经 DOMPurify 过滤；CSP、`nosniff` 等安全响应头。
- **多轮上下文**：自动携带历史，超过 40 条自动裁剪，并保证从用户消息开始。
- **友好错误**：鉴权失败、余额不足、限流、超时都转成中文提示，不泄漏 Key。
- **深度思考**：若模型返回 `reasoning_content`，会展示可折叠的思考过程。
- **界面**：深色极光 + 玻璃拟态，响应式；无外部字体 / CDN 依赖，离线可用（调用模型除外）。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 后端 | Go 1.22+，标准库 `net/http`，**零第三方依赖** |
| 前端 | HTML5 + CSS3 + 原生 JS；`axios` 负责请求与流式读取 |
| 渲染 | `marked` + `DOMPurify`（已放在 `web/vendor/`，不走 CDN） |
| 模型 | DeepSeek API（OpenAI 兼容），`POST /chat/completions`，SSE |

## 目录结构

```text
robotChat/
├── main.go              # 启动、路由、中间件、优雅退出
├── config.go            # .env / 环境变量加载
├── deepseek.go          # DeepSeek 客户端与 SSE 解析
├── chat.go              # /api/chat 校验、流式/非流式处理
├── chat_test.go         # 使用 mock 上游的单元测试
├── .env.example         # 配置模板（API Key 标注位置）
├── web/
│   ├── index.html
│   ├── styles.css
│   ├── app.js
│   ├── favicon.svg
│   └── vendor/          # axios / marked / DOMPurify
└── README.md
```

## 快速开始

1. **准备 Go 1.22+**（本项目用 Go 1.25 开发验证）。

2. **填入 API Key**：

   ```powershell
   Copy-Item .env.example .env
   ```

   编辑 `.env`，把 `DEEPSEEK_API_KEY=` 后面填上你的 Key（`sk-` 开头）。
   申请地址：<https://platform.deepseek.com/api_keys>

3. **启动**：

   ```powershell
   go run .
   ```

4. 浏览器打开 <http://localhost:8080>。

> 默认只监听 `127.0.0.1`（仅本机可访问），因此不会触发 Windows 防火墙授权弹窗。需要手机或局域网访问时，把 `.env` 里的 `HOST` 改成 `0.0.0.0`，详见下方「启动时反复弹「是否允许联网」？」。

> 项目没有任何第三方 Go 依赖，不需要 `go mod tidy`，首次编译也无需联网。

### 生产构建

```powershell
go build -o robotChat.exe .
./robotChat.exe
```

## 配置

全部通过环境变量或 `.env` 配置，**环境变量优先级更高**（`.env` 不会覆盖已存在的变量）。

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `DEEPSEEK_API_KEY` | 空 | **必填**。DeepSeek API Key |
| `HOST` | `127.0.0.1` | 监听地址；默认仅本机，局域网访问设为 `0.0.0.0` |
| `PORT` | `8080` | 服务端口 |
| `DEEPSEEK_BASE_URL` | `https://api.deepseek.com` | OpenAI 兼容 API 根地址 |
| `DEEPSEEK_MODEL` | `deepseek-flash` | 模型 API id |
| `DEEPSEEK_MODEL_DISPLAY` | `DeepSeek-V4.1-Flash` | 页面展示名 |
| `DEEPSEEK_TIMEOUT_SECONDS` | `120` | 单次对话超时（秒，≥10） |
| `SYSTEM_PROMPT` | 内置人设 | 自定义系统提示词 |

### 启动时反复弹「是否允许联网」？

Windows 防火墙只在程序**监听非回环地址**时询问。本项目的默认 `HOST=127.0.0.1` 只监听本机，正常不会弹窗。

如果仍然弹窗：

- **你可能用的是 `go run .`**：它每次都在临时目录生成一个新的 exe，Windows 会把每次运行当成新程序。改用 `go build -o robotChat.exe .`，之后固定运行这个文件，只需允许一次。
- **检查是否设置过 `HOST=0.0.0.0`**：这是局域网访问模式，Windows 会要求授权。首次弹窗点「允许访问」即可；也可以管理员执行：

  ```powershell
  New-NetFirewallRule -DisplayName "robotChat" -Direction Inbound -Protocol TCP -LocalPort 8080 -Action Allow
  ```

- **如果弹窗来自 360 / 火绒等安全软件**（而不是 Windows 防火墙），按它的提示把 `robotChat.exe` 加入白名单即可。

> 访问 `api.deepseek.com` 是**出站**连接，Windows 防火墙默认放行，通常不会询问；反复弹窗基本都来自本机服务监听。

### 关于模型名（重要）

你给的名字 **DeepSeek-V4.1-Flash 是模型的产品名，不是 API id**。DeepSeek 官方文档明确要求调用时使用：

```text
base_url: https://api.deepseek.com
model:    deepseek-flash
```

- 官方说明：*"模型名请使用 `deepseek-flash`。该模型现已升级为 DeepSeek-V4.1-Flash-1017，调用方式保持不变。"*
- 旧名 `deepseek-v4-flash`、`deepseek-v4-flash-vision-exp` 仍可调用（会被路由到 V4.1-Flash）。
- 直接传 `DeepSeek-V4.1-Flash` 会得到 `model not found` 之类的 400 错误。

参考：[首次调用 API](https://api-docs.deepseek.com/zh-cn/) ·
[DeepSeek-V4.1-Flash 发布说明](https://api-docs.deepseek.com/zh-cn/news/news260910/)

页面右上角展示的仍是 `DeepSeek-V4.1-Flash`，实际请求使用的 id 由 `DEEPSEEK_MODEL` 决定。若要换模型（如 `deepseek-v4-pro`），只改这一项即可。

## API

### `POST /api/chat`

请求体：

```json
{
  "messages": [
    { "role": "user", "content": "你好" },
    { "role": "assistant", "content": "你好！有什么可以帮你？" },
    { "role": "user", "content": "介绍一下你自己" }
  ],
  "stream": true
}
```

- `messages` 必填，最后一条必须是 `user`；服务端会忽略客户端传入的 `system` 消息，并注入自己的系统提示词。
- `stream` 为 `true` 时返回 `text/event-stream`，否则返回普通 JSON。

非流式响应：

```json
{
  "reply": "我是 robotChat……",
  "model": "DeepSeek-V4.1-Flash",
  "usage": { "prompt_tokens": 20, "completion_tokens": 80, "total_tokens": 100 }
}
```

流式事件（每行 `data: <json>`，以 `data: [DONE]` 结束）：

```text
data: {"model":"DeepSeek-V4.1-Flash"}
data: {"reasoning":"先理解问题……"}
data: {"delta":"我是"}
data: {"delta":" robotChat"}
data: {"usage":{"prompt_tokens":20,"completion_tokens":80,"total_tokens":100}}
data: [DONE]
```

错误统一返回 `{"error":"中文提示"}`，状态码：`400` 参数错误、`429` 限流、`502` 上游失败、`503` 未配置 Key、`504` 超时。

### `GET /api/health`

```json
{
  "status": "ok",
  "model": "deepseek-flash",
  "displayName": "DeepSeek-V4.1-Flash",
  "keyConfigured": true,
  "serverTime": "2026-11-29T16:00:00+08:00"
}
```

页面用它显示模型徽标，并在未配置 Key 时给出提示。

## 测试

```powershell
go test ./... -v
go vet ./...
go build -o robotChat.exe .
```

测试用 `httptest` 启动一个假的 DeepSeek 上游，覆盖：成功对话、SSE 流式拼接、缺少 Key、鉴权失败、参数校验、历史裁剪、健康检查、静态页面与 404。

## 安全与已知限制

- `.gitignore` 已忽略所有 `.env*`（仅保留 `.env.example` 模板），Key 不会被 git 跟踪。
- API Key 只在服务端使用，不会出现在任何前端响应或日志里；上游错误日志只记录状态码与错误体。
- 本项目定位是单机 / 内网 demo：**没有登录、限流和多用户隔离**。公网部署前请加反向代理、鉴权与速率限制。
- 对话只保存在当前页面内存中，刷新即清空；尚未实现多会话与持久化。
- 前端依赖已本地 vendor，页面离线可打开；实际聊天仍需要访问 DeepSeek API。

### 上传 GitHub 前检查

1. `git status --short` 的输出里**不应出现 `.env`**。
2. `git check-ignore -v .env` 应提示被 `.gitignore` 命中。
3. 不要用网页拖拽、压缩整个目录的方式上传——`.gitignore` 只在 git 提交时生效，直接上传文件夹会把 `.env` 一起传上去。
4. 如果 Key 曾经出现在聊天记录、日志、截图或被提交过的历史里，请到 DeepSeek 控制台**吊销并重新生成**，再填入本地 `.env`。
5. 不要执行 `git add -f .env`（`-f` 会绕过忽略规则）。

## 自定义

- **人设**：设置 `SYSTEM_PROMPT`，或改 `config.go` 中的 `defaultSystemPrompt`。
- **配色 / 圆角 / 字号**：`web/styles.css` 顶部的 `:root` 变量。
- **欢迎页示例问题**：`web/index.html` 中的 `.suggestion` 按钮（`data-prompt`）。
- **上下文条数 / 单条长度**：`config.go` 的 `defaultMaxMessages`、`defaultMaxMsgRunes`。

## License

MIT
