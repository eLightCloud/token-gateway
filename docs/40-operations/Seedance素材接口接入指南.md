---
status: current
owner: Dev Team
last-reviewed: 2026-12-27
---

# Seedance 素材创建、管理与视频引用指南

**素材 ID 从哪里拿？** 调用 `POST /v1/seedance/assets`，保存响应最外层的 `id`，例如 `ast_0123456789abcdef0123456789abcdef`。素材状态变为 `Active` 后，就可以在视频请求中反复引用它。

- **之前只在视频请求里传过图片链接？** 直接传入 `image_url` 的网络图片仅供当次生成使用，平台不会自动将图片存入您的素材库。要取得素材 ID，请用原图片链接创建一次素材。视频任务 ID 无法换取素材 ID。
- **已创建素材，忘了保存 ID？** 调用 `GET /v1/seedance/assets`，按名称和创建时间从 `items[].id` 找回。首次查找时建议先列出全部状态。
- **要把多张图片、视频和音频一起使用？** 每个文件各创建一次。从第二份起，创建时把第一份的 `id` 填入 `same_channel_as`。等所有素材都变为 `Active`，再一起提交视频任务。

**每个支持素材的 Seedance 渠道都有一个固定的默认素材组。** 平台自动创建和维护该组，素材 API 按账号和 API Key 隔离。查询、管理和视频引用请使用创建该素材的同一把 Key。同一账号换用另一把 Key 也无法直接访问原素材。素材组管理接口不对外开放，请省略 `GroupId`、`group_id` 和 `channel_id` 等字段。

## 1. 接口与认证

以下示例使用 Bash 和 cURL。将 `BASE_URL` 换成平台分配的 HTTPS 服务根地址，末尾省略 `/v1` 和斜杠。请使用有目标模型权限的 API Key，并将示例模型名换成您实际调用的完整模型名。示例中的媒体地址和 ID 均为占位值。

```bash
BASE_URL='https://api.example.com'
MODEL='doubao-seedance-2.0-byteplus'
read -rs -p 'API Key: ' API_KEY
printf '\n'
ASSETS="$BASE_URL/v1/seedance/assets"
TASKS="$BASE_URL/doubao/api/v3/contents/generations/tasks"
```

所有请求使用 `Authorization: Bearer <API_KEY>`。创建和改名使用 `Content-Type: application/json`。查询和删除不带请求体。

| 操作 | 方法与路径 | 成功响应 |
| --- | --- | --- |
| 创建一份素材 | `POST /v1/seedance/assets` | `201`，返回素材对象，读取 `id` |
| 列出我的素材 | `GET /v1/seedance/assets` | `200`，返回 `items` 和 `total` |
| 查看详情、刷新状态 | `GET /v1/seedance/assets/{asset_id}` | `200`，返回最新素材对象 |
| 修改名称 | `PATCH /v1/seedance/assets/{asset_id}` | `200`，返回更新后的素材对象 |
| 删除一份素材 | `DELETE /v1/seedance/assets/{asset_id}` | `204`，响应体为空 |

路径里的 `{asset_id}` 和创建时的 `same_channel_as` 都填原始 ID，例如 `ast_0123456789abcdef0123456789abcdef`。**仅在生成视频的媒体 URL 中加上 `asset://` 前缀。**

## 2. 创建素材并取得 ID

### 2.1 用网络链接创建第一张图片

```bash
curl -sS "$ASSETS" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<JSON
{
  "model": "$MODEL",
  "url": "https://media.example.com/coffee/cup.jpg",
  "asset_type": "Image",
  "name": "咖啡杯-正面"
}
JSON
```

成功时返回 HTTP `201`。保存下面的 `id` 字段，即使此时仍在处理中，也已经拿到了素材 ID。

```json
{
  "id": "ast_0123456789abcdef0123456789abcdef",
  "name": "咖啡杯-正面",
  "asset_type": "Image",
  "status": "Processing",
  "created_at": 1796169600,
  "updated_at": 1796169600
}
```

创建接口每次接收一个 JSON 对象，以下字段均为字符串。可选字段不用时直接省略。

| 字段 | 要求 | 填写说明 |
| --- | --- | --- |
| `url` | 必填 | 可直接读取文件的公开 HTTP/HTTPS 链接，推荐 HTTPS。也可传完整的 Base64 Data URL。签名链接需在处理期间保持有效 |
| `model` | 建议每次填写 | 填后续视频生成使用的模型名。未指定参照素材且存在多个可用渠道时，必须指定模型 |
| `asset_type` | 建议填写 | `Image`、`Video` 或 `Audio`，区分大小写，须与文件一致。链接没有文件扩展名时请显式指定 |
| `name` | 可选 | 建议使用容易查找的名称，例如项目名加镜头编号。程序应保存 ID 作为唯一标识 |
| `same_channel_as` | 多素材组合时建议填写 | 填当前 Key 已有素材的原始 ID，让新素材与它存放在同一渠道。第一份素材可省略 |

### 2.2 连续创建第二张图、视频和音频

同一个模型可能由多个渠道提供。**一次视频任务中引用的所有素材 ID 必须属于同一账号、同一把 Key 和同一渠道。** 为了让这四份素材能一起使用，请把 `CUP_ID` 换成第一张图返回的真实 ID。第一张图为 `Processing` 或 `Active` 时即可继续创建。

```bash
CUP_ID='ast_0123456789abcdef0123456789abcdef'

curl -sS "$ASSETS" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<JSON
{
  "model": "$MODEL",
  "same_channel_as": "$CUP_ID",
  "url": "https://media.example.com/coffee/biscuit.png",
  "asset_type": "Image",
  "name": "饼干-外观"
}
JSON
```

上例已创建第二张图。再按下表的视频和音频两行各提交一次请求，分别替换 `url`、`asset_type` 和 `name`，保留同一个 `model` 和 `same_channel_as`。每次都会返回该文件自己的 `id`。

| 文件 | `url` 示例 | `asset_type` | `name` | 保存响应中的 `id` |
| --- | --- | --- | --- | --- |
| 第二张图（上例） | `https://media.example.com/coffee/biscuit.png` | `Image` | 饼干-外观 | `BISCUIT_ID` |
| 参考视频 | `https://media.example.com/coffee/motion.mp4` | `Video` | 浸入动作 | `VIDEO_ID` |
| 参考音频 | `https://media.example.com/coffee/drip.wav` | `Audio` | 水滴环境声 | `AUDIO_ID` |

### 2.3 使用本地文件

把文件内容编码为标准 Base64，并将完整的 Data URL 放入同一个 `url` 字段。常见前缀有 `data:image/jpeg;base64,`、`data:video/mp4;base64,` 和 `data:audio/wav;base64,`。本机磁盘路径、裸 Base64 字符串或表单文件不能直接作为 `url`。

例如，用本地 `motion.mp4` 代替上表中的视频链接时，在文件所在目录执行以下命令。示例使用 Python 3 构造 JSON，再通过标准输入交给 cURL，避免大文件超出命令行长度限制。

```bash
python3 - "$MODEL" "$CUP_ID" <<'PY' | curl -sS "$ASSETS" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' --data-binary @-
import base64, json, sys
from pathlib import Path

encoded = base64.b64encode(Path("motion.mp4").read_bytes()).decode("ascii")
print(json.dumps({
    "model": sys.argv[1],
    "same_channel_as": sys.argv[2],
    "name": "浸入动作",
    "asset_type": "Video",
    "url": "data:video/mp4;base64," + encoded
}))
PY
```

| 素材 | 文件格式 | 单个文件规格 |
| --- | --- | --- |
| 图片 | JPEG、PNG、WebP、BMP、TIFF、GIF、HEIC、HEIF | 小于 30 MB。宽高比大于 0.4 且小于 2.5，宽和高均大于 300 且小于 6000 像素 |
| 视频 | MP4、MOV | 不超过 50 MB，2–15 秒，24–60 帧/秒，480p、720p 或 1080p。宽高比 0.4–2.5，宽和高各 300–6000 像素，总像素 407,696–8,295,044 |
| 音频 | MP3、WAV | 不超过 15 MB，2–15 秒 |

创建请求的完整 JSON 上限为 70 MiB，包含 Base64 编码和其他字段。涉及真人的参考素材请先入库，待状态为 `Active` 后使用素材 ID 引用。

## 3. 查询状态与找回 ID

### 查询单份素材

```bash
curl -sS "$ASSETS/$CUP_ID" -H "Authorization: Bearer $API_KEY"
```

响应结构与创建时相同。对每份素材分别查询，建议每隔 5–10 秒查一次，并设置等待上限。超时后保存 ID，稍后继续查询。

| `status` | 下一步 |
| --- | --- |
| `Processing` | 正在处理。继续查这份素材的详情，避免重复上传 |
| `Active` | 已就绪，可用于生成视频 |
| `Failed` | 停止轮询。检查文件格式、规格和链接可访问性，修正后重新创建并保存新 ID |

### 分页列出我的素材

```bash
curl -sS "$ASSETS?page_num=1&page_size=20" -H "Authorization: Bearer $API_KEY"
```

`page_num` 从 1 开始，默认 1。`page_size` 默认 20，取值 1–20。可追加 `&status=Active` 筛选状态，也可用 `Processing` 或 `Failed`。列表仅支持这三个查询参数，每个参数最多传一次。

```json
{
  "items": [
    {
      "id": "ast_0123456789abcdef0123456789abcdef",
      "name": "咖啡杯-正面",
      "asset_type": "Image",
      "status": "Active",
      "created_at": 1796169600,
      "updated_at": 1796169612
    }
  ],
  "total": 1
}
```

列表按创建先后倒序排列，`total` 是符合筛选条件的素材总数，时间为 Unix 秒级时间戳。列表显示最近一次记录的状态。**需要确认处理进度时，请按 ID 查询单份素材**，该接口会刷新状态。建议在业务系统中保存原文件、名称与素材 ID 的对应关系，列表不返回原始链接。

## 4. 用两张图片、一个视频和一段音频生成视频

将前三个变量替换为第 2.2 节中各次创建返回的 ID，`CUP_ID` 沿用第一张图的 ID。确认四份素材均为 `Active` 后，向 `POST /doubao/api/v3/contents/generations/tasks` 提交一次请求。请使用支持该组合的模型，具体数量与时长限制以所选模型为准。

```bash
BISCUIT_ID='ast_11111111111111111111111111111111'
VIDEO_ID='ast_22222222222222222222222222222222'
AUDIO_ID='ast_33333333333333333333333333333333'

curl -sS "$TASKS" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @- <<JSON
{
  "model": "$MODEL",
  "content": [
    {
      "type": "text",
      "text": "参考图1中的咖啡杯和图2中的饼干，按参考视频的动作将饼干浸入咖啡后提起。参考音频中的水滴声，让滴落声与画面同步。"
    },
    {
      "type": "image_url",
      "role": "reference_image",
      "image_url": {"url": "asset://$CUP_ID"}
    },
    {
      "type": "image_url",
      "role": "reference_image",
      "image_url": {"url": "asset://$BISCUIT_ID"}
    },
    {
      "type": "video_url",
      "role": "reference_video",
      "video_url": {"url": "asset://$VIDEO_ID"}
    },
    {
      "type": "audio_url",
      "role": "reference_audio",
      "audio_url": {"url": "asset://$AUDIO_ID"}
    }
  ],
  "duration": 4,
  "generate_audio": true
}
JSON
```

每份媒体在 `content` 数组里单独占一项。提示词里的文字只描述如何使用素材，实际引用由各项的 `url` 指定。`audio_url` 提供参考声音，`generate_audio: true` 要求输出有声视频。

**网络链接也可以与素材 ID 混用。** 例如，第二张图是普通商品图，且只需使用一次，可将第二个 `image_url` 条目替换为下面的对象，其他三份素材继续使用 ID。

```json
{
  "type": "image_url",
  "role": "reference_image",
  "image_url": {"url": "https://media.example.com/coffee/biscuit.png"}
}
```

视频任务受理后返回的 `id` 以 `task_` 开头。保存它，再用 `GET /doubao/api/v3/contents/generations/tasks/{task_id}` 查询进度。

```bash
TASK_ID='task_替换为本次视频任务ID'
curl -sS "$TASKS/$TASK_ID" -H "Authorization: Bearer $API_KEY"
```

`queued` 或 `running` 时继续查询，建议间隔 15 秒。`succeeded` 时读取 `content.video_url`。`failed`、`cancelled` 或 `expired` 时停止轮询，检查返回的 `error`。查询进度只需使用 GET，再次 POST 会创建新任务。

## 5. 修改名称与删除

### 修改名称

```bash
curl -sS -X PATCH "$ASSETS/$CUP_ID" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data '{"name":"咖啡杯-正面-定稿"}'
```

仅支持修改 `name`，新名称不能是空字符串或纯空白。成功后返回更新后的素材对象，沿用原 ID。若需替换文件，请创建新素材并在后续请求中使用新 ID。

### 删除素材

确认以后无需复用该素材时再执行。将 `DELETE_ID` 填为待删除的真实 ID。

```bash
DELETE_ID='ast_替换为待删除的素材ID'
curl -sS -i -X DELETE "$ASSETS/$DELETE_ID" -H "Authorization: Bearer $API_KEY"
```

成功返回 HTTP `204 No Content`，无需解析 JSON。已删除的 ID 无法继续用于新视频任务。

## 6. 常见错误

素材接口出错时可读取 `error.code` 和 `error.message`。例如，平台无法唯一确定存放渠道时会返回 HTTP `400`。

```json
{
  "error": {
    "code": "asset.model_required",
    "message": "有多个可用的 Seedance 素材渠道，请指定模型或同渠道的已有素材。"
  }
}
```

| HTTP | 错误或现象 | 处理方式 |
| --- | --- | --- |
| 400 | `asset.invalid_request` | 检查字段拼写、类型大小写、URL、Base64 前缀及分页范围，去掉多余字段 |
| 400 | `asset.model_required` | 创建时填写有权限的完整模型名，组合素材时一并填写 `same_channel_as` |
| 401 / 403 | 认证失败或 `asset.access_denied` | 检查 API Key、模型授权和素材访问权限 |
| 404 | `asset.not_found` | 确认使用原 Key，历史未绑定的素材先在控制台绑定，确认 ID 尚未删除，且路径中使用的是没有前缀的 `ast_…` |
| 409 | 素材未就绪或渠道不一致 | 单条查询所有素材的状态。如果渠道不同，用第一份素材的 ID 作 `same_channel_as`，重新创建需要一起使用的其他素材 |
| 409 | `asset.conflict` | 避免同时查询、改名或删除同一素材。参照素材已失败时请换用有效 ID |
| 413 | `asset.body_too_large` | 检查完整请求体大小。文件符合规格但编码后过大时，改用可直接读取的网络链接 |
| 502 / 503 | `asset.upstream_error` 或 `asset.library_unavailable` | 核对文件可访问性和模型的素材能力。创建超时先查列表，持续失败时提供请求时间、模型名及请求 ID 给技术支持 |

创建超时后请勿直接换渠道重传。排查时保留时间、模型、HTTP 状态码、脱敏错误和 `X-Lighting-Request-Id`，隐藏 API Key 和带签名的文件链接。管理员可按[渠道核验步骤](运维手册.md#按渠道启用素材)检查默认组。
