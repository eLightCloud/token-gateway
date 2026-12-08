---
status: in-progress
owner: Dev Team
last-reviewed: 2026-12-05
---

# Kopix 直连 Seedance 2.5 纯文本有声草稿实测

**直连预检结果：Kopix 接口可达，未携带供应商凭据时返回 HTTP 401。** 本次预检没有获得任务 ID。随后经测试网关 #168 实测，Kopix 对该渠道账号返回了草稿未开通的具体错误；完整收发报文及供应商请求号见[网关转发与上游日志核验](./2026-12-05-Kopix有声草稿网关转发与上游日志核验.md)。

## 直连请求与实际返回

| 项目 | 记录 |
|---|---|
| 请求时间 | 2026-12-05 13:24:03 发起，13:24:06 收到响应，北京时间 |
| 目标 | `POST https://www.kopix.ai/api/v3/contents/generations/tasks` |
| 请求头 | `Content-Type: application/json`。本次预检未发送 `Authorization` 或 `X-API-Key` |
| 模型 | `doubao-seedance-2-5-260628`，取自 Kopix 接口文档 §4.1 的 2.5 示例。该 ID 与当前海外账号实际开通模型的对应关系尚待核对 |
| 输入与输出要求 | 一个纯文本条目；4 秒，480p 档，1:1，同时开启 `draft` 和 `generate_audio` |
| 响应 | HTTP 401，`Content-Type: application/json`，`Date: Sat, 05 Dec 2026 05:24:04 GMT` |

发送的 JSON 正文如下。

```json
{
  "model": "doubao-seedance-2-5-260628",
  "content": [
    {
      "type": "text",
      "text": "A jam biscuit gently taps a ceramic plate twice. Two clear taps are heard, with soft room ambience."
    }
  ],
  "duration": 4,
  "resolution": "480p",
  "ratio": "1:1",
  "generate_audio": true,
  "draft": true
}
```

Kopix 返回的原始正文如下。

```json
{"error":{"message":"Invalid API Key","type":"invalid_request_error","code":"invalid_api_key"}}
```

## 与前一天的渠道结果对照

2026-12-04 经测试网关渠道 #168 提交过纯文本、4 秒、480p、有声草稿。网关管理日志记录了上游 HTTP 400 和错误码 `InvalidParameter.DraftNotSupported`。上游消息明确指向当时使用的账号未开通草稿。网关请求号为 `202612041024524497161018268d9d6bD6cmgCe`。这条历史证据与 12 月 5 日的供应商直连预检分别记录。

## 带供应商凭据的验收

正式直连使用 Kopix 签发的测试 Key，随同一主机的请求发送 `Authorization: Bearer <Kopix API Key>`，并使用该账号获准的精确模型 ID。若创建响应返回 `id`，查询 `GET https://www.kopix.ai/api/v3/contents/generations/tasks/{id}` 至终态。通过条件是任务成功、查询中 `draft: true` 和 `generate_audio: true`，且 `content.video_url` 对应的成片含可解码的非静音音轨。收到明确拒绝时保留 HTTP 状态、错误码、原始消息和可用请求号。密钥和成片的签名下载参数不进入记录。[Kopix 接口文档 §4.1–4.2](./LLM接口文档.docx)
