---
status: current
owner: Dev Team
last-reviewed: 2026-12-27
---

# 客户 API 接入指南

本指南面向使用 eLight 模型 API 的客户开发者，帮助您从创建 API Key 到完成第一次模型调用。平台提供 OpenAI 兼容接口，也支持 Anthropic 和 Gemini 格式的部分接口。具体可用模型和接口以平台页面展示为准。

## 1. 服务地址

| 用途 | 地址 |
| --- | --- |
| 平台安全入口 | [https://lightingtheword.com/](https://lightingtheword.com/) |
| OpenAI 兼容 API Base URL | `https://lightingtheword.com/v1` |
| Anthropic 兼容 API 根地址 | `https://lightingtheword.com` |
| Gemini 兼容 API 根地址 | `https://lightingtheword.com` |

`http://lightingtheword.com/` 当前会重定向到 HTTPS。SDK、命令行和生产代码应使用上表中的 HTTPS 地址；携带 API Key 的请求不可发送到明文 HTTP 地址。

> 注意：OpenAI SDK 的 `base_url` / `baseURL` 要以 `/v1` 结尾。不要配置成单个具体接口，例如 `/v1/chat/completions` 或 `/v1/responses`。

## 2. 接入前准备

### 2.1 登录平台

打开 [https://lightingtheword.com/](https://lightingtheword.com/) 并登录。如果您还没有账号，请先按页面提示完成注册，或联系为您提供服务的客户经理开通账号。

### 2.2 确认余额和模型

1. 在“钱包”或账户用量页面确认有可用额度；代理客户由所属代理分配额度。
2. 在“模型定价”页面查看可用模型、计费方式和支持的接口。
3. 记录要调用的完整模型 ID。请按页面展示原样填写，注意大小写、连字符和版本后缀。

### 2.3 创建 API Key

1. 进入“API Keys”页面：[https://lightingtheword.com/keys](https://lightingtheword.com/keys)。
2. 点击“创建 API Key”。
3. 填写一个容易识别的名称，例如 `production-order-service`。
4. 根据需要设置额度、到期时间、可用模型和允许访问的 IP。首次测试可保持管理员提供的默认分组。Key 的模型限制仍需与账户授权同时满足。
5. 创建后立即复制 API Key，并存入密钥管理工具或安全的环境变量。

API Key 是调用模型的凭据，不是网页登录密码。请不要将它写入前端代码、Git 仓库、截图、日志或客服工单。

## 3. 完成第一次调用

可从模型详情进入接入指引，选择匹配的工具和协议。登录或创建 Key 后核对页面保留的模型名和服务地址。先查询模型列表，再在本机运行一次最小生成示例。生成可能产生费用，请保存本次请求编号并在“使用日志”中核对消费。

### 3.1 配置环境变量

开发环境可先在当前终端设置：

```bash
export LIGHTING_API_KEY='sk-替换为您的APIKey'
```

生产环境请使用部署平台的 Secret 或专用密钥管理服务，不要在启动脚本中明文保存 API Key。

### 3.2 查询可用模型

```bash
curl --fail-with-body --silent --show-error \
  'https://lightingtheword.com/v1/models' \
  -H "Authorization: Bearer ${LIGHTING_API_KEY}"
```

请从返回结果的 `data[].id` 中选择模型，并在后续示例中用真实模型 ID 替换 `<MODEL_ID>`。如果结果为空或缺少所需模型，请检查 API Key 的模型限制和分组。

### 3.3 调用对话接口

```bash
curl --fail-with-body --silent --show-error \
  'https://lightingtheword.com/v1/chat/completions' \
  -H "Authorization: Bearer ${LIGHTING_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "<MODEL_ID>",
    "messages": [
      {"role": "user", "content": "请用一句话介绍你自己。"}
    ],
    "stream": false
  }'
```

成功时会返回 OpenAI 兼容的 JSON。对话文本通常位于：

```text
choices[0].message.content
```

## 4. 使用 OpenAI SDK

### 4.1 Python

安装 SDK：

```bash
python -m pip install openai
```

示例：

```python
import os

from openai import OpenAI

client = OpenAI(
    api_key=os.environ["LIGHTING_API_KEY"],
    base_url="https://lightingtheword.com/v1",
)

response = client.chat.completions.create(
    model="<MODEL_ID>",
    messages=[
        {"role": "user", "content": "请用一句话介绍你自己。"},
    ],
)

print(response.choices[0].message.content)
```

### 4.2 Node.js / TypeScript

安装 SDK：

```bash
npm install openai
```

示例：

```typescript
import OpenAI from 'openai'

const client = new OpenAI({
  apiKey: process.env.LIGHTING_API_KEY,
  baseURL: 'https://lightingtheword.com/v1',
})

const response = await client.chat.completions.create({
  model: '<MODEL_ID>',
  messages: [
    { role: 'user', content: '请用一句话介绍你自己。' },
  ],
})

console.log(response.choices[0].message.content)
```

## 5. 常用 OpenAI 兼容接口

| 场景 | 方法 | 路径 |
| --- | --- | --- |
| 查询模型 | `GET` | `/v1/models` |
| Chat Completions | `POST` | `/v1/chat/completions` |
| Responses API | `POST` | `/v1/responses` |
| 文本向量 | `POST` | `/v1/embeddings` |
| 图像生成 | `POST` | `/v1/images/generations` |
| 语音转文字 | `POST` | `/v1/audio/transcriptions` |
| 文本转语音 | `POST` | `/v1/audio/speech` |

不同模型支持的接口和参数不同。在开发前，请先在“模型定价”的模型详情中确认“支持的接口”，不要将 Chat Completions 参数直接用于 Responses、图像或音频接口。

Responses API 的最小请求示例：

```bash
curl --fail-with-body --silent --show-error \
  'https://lightingtheword.com/v1/responses' \
  -H "Authorization: Bearer ${LIGHTING_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "<MODEL_ID>",
    "input": "请返回 OK"
  }'
```

## 6. 在兼容 OpenAI 的客户端中配置

对于支持“自定义 OpenAI”或“OpenAI Compatible”的工具，通常只需填写：

| 配置项 | 配置值 |
| --- | --- |
| Provider / 提供商 | OpenAI Compatible / 自定义 OpenAI |
| API Base URL | `https://lightingtheword.com/v1` |
| API Key | “API Keys”页面创建的密钥 |
| Model / 模型 | `/v1/models` 返回的完整模型 ID |

如果工具要求分开填写“Host”和“API Version”，请分别使用 `https://lightingtheword.com` 和 `v1`。如果工具会自动追加 `/v1`，则只填写 `https://lightingtheword.com`，避免生成 `/v1/v1/...` 路径。

## 7. Anthropic 和 Gemini 格式

只有当目标模型页面明确显示支持对应接口时，才使用以下格式。

### 7.1 Anthropic Messages

```bash
curl --fail-with-body --silent --show-error \
  'https://lightingtheword.com/v1/messages' \
  -H "x-api-key: ${LIGHTING_API_KEY}" \
  -H 'anthropic-version: 2023-06-01' \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "<MODEL_ID>",
    "max_tokens": 1024,
    "messages": [
      {"role": "user", "content": "请返回 OK"}
    ]
  }'
```

### 7.2 Gemini generateContent

```bash
curl --fail-with-body --silent --show-error \
  'https://lightingtheword.com/v1beta/models/<MODEL_ID>:generateContent' \
  -H "x-goog-api-key: ${LIGHTING_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{
    "contents": [
      {"parts": [{"text": "请返回 OK"}]}
    ]
  }'
```

## 8. 流式输出

需要边生成边展示时，可将 `stream` 设为 `true`：

```json
{
  "model": "<MODEL_ID>",
  "messages": [
    {"role": "user", "content": "请详细介绍你自己。"}
  ],
  "stream": true
}
```

客户端应按 Server-Sent Events 逐条处理数据，并正确处理连接中断。不要将“已收到部分文本”当作请求已完整结束；对结果完整性有强要求的业务，应在客户端保存业务请求标识，并对中断结果进行明确标记。

## 9. 查询用量、余额和每日消费

以下示例适用于已启用新查询接口的网关版本。查询地址从站点根地址开始。金额以 USD 返回，使用保留 8 位小数的字符串。请在服务端使用十进制金额比较预警阈值。

### 9.1 用模型 API Key 查询用量

```bash
printf 'Authorization: Bearer %s\n' "$LIGHTING_API_KEY" |
  curl --fail-with-body --silent --show-error --max-time 30 -H @- \
    'https://lightingtheword.com/api/usage/cost/'
```

先检查 `success`，再读取 `data`。以下示例中的 Key 有独立限额，持有人已开启“允许查询用户额度”。

```json
{
  "success": true,
  "message": "",
  "data": {
    "currency": "USD",
    "key": {
      "limit": "50.00000000",
      "used": "12.50000000",
      "remaining": "37.50000000",
      "unlimited": false,
      "expires_at": 0
    },
    "account": {"balance": "100.00000000", "used": "80.00000000"},
    "observed_at": "2026-12-01T09:00:00+08:00"
  }
}
```

- `key.used` 是累计占用金额，可能包含预扣，返还后可减少。`key.remaining` 是独立限额的余量，耗尽后仍可查询。不限额时 `limit` 和 `remaining` 为 `null`。`expires_at` 为 Unix 秒，0 表示无到期时间。
- `account.balance` 对应个人钱包当前余额，`account.used` 对应钱包首页累计总用量。订阅承担的消费也可能计入用量。核对指定日的确认消费请查看消费账单。日报接口当前仅供联调。关闭授权时整个 `account` 字段省略。共享 Key 前请确认持有人是否需要查看账户数据。
- 旧程序可继续使用 `GET /api/usage/token/` 读取 Quota。两个用量入口均拒绝过期、禁用或已撤销的 Key。轮换时先验证新 Key，再撤销旧 Key。

### 9.2 用个人访问令牌监控钱包余额

在“安全与访问”中创建访问令牌，选择“个人余额”的读取权限（`balance:read`），设置有效期并将令牌存入服务端密钥管理工具。监控程序用这个令牌查询本人余额。

```bash
printf 'Authorization: Bearer %s\n' "$LIGHTING_BALANCE_PAT" |
  curl --fail-with-body --silent --show-error --max-time 30 -H @- \
    'https://lightingtheword.com/api/billing/self/balance'
```

读取 `data.balance`、`data.currency` 和 `data.observed_at`。保留零值和负值。请求失败时暂停本次余额判断。钱包余额、Key 限额和订阅权益分别检查，实际可用资金取决于账户的扣费偏好。

### 9.3 每日消费汇总联调

使用个人访问令牌，按北京时间指定一个已结束的自然日。每次只传一个 `date`，格式为 `YYYY-MM-DD`。

| 查询 | 路径 | 权限 |
| --- | --- | --- |
| 本人确认消费 | `/api/billing/self/summary?date=2026-11-30` | `billing_summary:read` |
| 本组织用量合计 | `/api/organization/current/billing/usage/summary?date=2026-11-30` | `organization_billing_summary:read`，由组织管理员签发 |

当前联调阶段，授权成功后返回以下结果。请保留缺失状态，避免将缺失金额记作零消费。

```json
{"success":true,"message":"","data":{"date":"2026-11-30","status":"unavailable"}}
```

接入报表后，`ready` 才提供 `data.amount` 和 `data.currency`。遇到 `not_ready` 可稍后有限次补查，遇到 `unavailable` 则停止轮询。人员转组或离职后需要重新授权。按日期更新已有记录，避免重复累计。

新增查询失败时检查 HTTP 状态及 `code`。400 修正参数，401 检查凭据，403 检查权限和来源，429 按 `Retry-After` 降低频率，503 稍后有限次重试。

### 9.4 请求、任务和交付状态

记录创建响应中的任务 ID，后续轮询和下载都用这个 ID。每次 HTTP 请求另有自己的请求编号。网关版本升级后，原任务可按原 ID 续查，旧响应头中已保存的请求编号仍可用于查询有权访问且保留期内的原日志。

| 网关响应头 | 使用方法 |
| --- | --- |
| `X-Lighting-Request-Id` | 记录本次请求编号。查提交日志时使用提交时的编号，轮询编号只对应本次查询 |
| `X-Lighting-Version` | 记录响应节点版本，便于排查多节点差异 |
| `X-Lighting-Other-Ratios` | 部分任务提交响应提供的倍率 JSON，不能据此推算最终扣款 |
| `X-Lighting-Usage-Reconciliation: pending` | 任务用量仍待核对，保留任务 ID 并稍后查询 |
| `X-Lighting-Media-Delivery: unavailable` | 媒体当前不可交付，核查任务详情，避免重新生成 |

后两项可在同一原生查询响应中出现。列表里的两个信号可能来自不同任务，需逐项确认。响应头缺省时仍以任务状态和实际交付结果为准。

## 10. 上线建议

- 为开发、测试和生产环境分别创建 API Key，不要共用同一把密钥。
- 按业务需要设置 Key 的额度、到期时间、模型白名单和 IP 白名单，遵循最小权限原则。
- 在服务端调用 API，不要让浏览器、移动端安装包或其他不可信客户端持有长期 API Key。
- 设置合理的连接超时和读取超时。推理、图像、音频等请求可能比普通对话需要更长的读取时间。
- 遇到 `429` 时优先遵循响应头中的 `Retry-After`；只读查询遇到可恢复的 `5xx` 时可有限次退避重试。
- 不要自动重试 `400`、`401` 或 `403`；应先修正请求、密钥或权限。Chat 和 Completions 每次提交独立执行并结算，即使使用相同的 `Idempotency-Key`。断流或超时时先核对原请求，结果不明时暂停重发。
- 在自己的日志中记录请求时间、模型、HTTP 状态码和网关返回的 `X-Lighting-Request-Id`，但不记录 API Key 和完整敏感提示词。

## 11. 常见问题

| 现象 | 常见原因 | 处理建议 |
| --- | --- | --- |
| `401 Unauthorized` | API Key 缺失、错误、失效或已禁用 | 确认使用 `Authorization: Bearer <API_KEY>`，并在“API Keys”页检查状态 |
| `403 Forbidden` | IP、模型、分组或账号权限限制 | 检查 Key 的 IP/模型限制和账号权限；确认出口 IP 与白名单一致 |
| `404 Not Found` | Base URL 重复了 `/v1`、路径错误，或模型不存在 | 打印 SDK 的最终请求地址，并通过 `/v1/models` 核对模型 ID |
| `429 Too Many Requests` | 触发频率限制或当前请求量较高 | 遵循 `Retry-After`，降低并发并使用退避重试 |
| 提示余额或额度不足 | 钱包、API Key 或订阅额度不足 | 核对 Key 剩余金额、钱包余额、订阅重置时间和扣费偏好，再决定是否充值或调整限额 |
| `5xx` 或连接中断 | 网络、网关或上游模型暂时异常 | 记录请求 ID 和发生时间。先查询任务状态或使用记录，执行结果不明时暂停重发并联系支持 |
| 调用成功但返回格式不符 | 选错接口协议，或使用了模型不支持的参数 | 确认当前使用的是 Chat Completions、Responses、Anthropic 还是 Gemini 格式 |

排查时以实际响应体中的错误信息为准。如需服务支持，请提供：

- 问题发生时间，包含时区；
- 请求的接口路径和模型 ID；
- HTTP 状态码和脱敏后的错误信息；
- `X-Lighting-Request-Id`，或“使用日志”页面中的请求 ID。

请勿提供完整 API Key。如果 API Key 已通过代码、日志、截图或聊天泄露，应立即在“API Keys”页禁用或删除旧 Key，然后创建新 Key。
