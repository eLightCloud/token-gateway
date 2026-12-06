---
status: implemented
owner: Dev Team
last-reviewed: 2026-12-04
---

# Seedance 视频渠道与 ModelArk V3 接入设计

> **2026-12-06 素材接口修订。** 以下全站单一素材渠道及 `PUT /api/option/seedance_assets` 的描述属于旧版本。本次升级后，由素材的来源渠道自动管理默认组，旧设置接口返回 410。下游请求、管理入口、Kopix 账户限制与旧数据迁移见[多渠道默认素材组方案](../50-planning/2026-12-06-Seedance多渠道默认素材组方案.md)。视频 V3 路径仍适用。

本次接入要让国内和海外渠道分别发布、路由和定价各自的 Seedance 模型。网关用模型名中任意位置的 `seedance` 识别家族，用渠道绑定决定谁能执行任务，用模型映射决定实际发送的上游 ID。视频生成和状态查询统一走 **ModelArk V3**。用户拿我方任务 ID 向我方查询，由我方后台联系上游。提交前预扣、终态结算、退款及既有视频交付继续走同一条任务链。

**实施范围。** 本文的基线分析对应提交 `bae261e69`，第一章的接口状态对应当前工作区。发布和生产渠道联调需在部署环境确认。上游依据是仓库内《LLM接口文档 1.0》（生成日期 2026-12-03）第 2.1–2.6 节（素材管理）和第 4.1–4.4 节（视频任务）。该文档描述 Kopix 提供的火山 V3 接口，实际 BytePlus 渠道可用的区域、凭据与模型 ID 以该渠道开通信息为准。[上游接口文档](../70-research/LLM接口文档.docx)

## 一、上下游接口对照与开放状态

| 接口类别 | 下游目前能否调用 | 对应上游能力 |
| --- | --- | --- |
| 视频任务 | **已实现**。豆包插件启用后，提供创建、查单个任务、查列表和取消／删除四项原生接口 | 火山方舟 V3 视频任务接口 |
| 我的素材 | **已实现**。提供创建、列表、详情、改名、删除五项接口 | 素材管理的五个 Action，由平台处理用户归属 |
| 素材组 | **不开放**。平台独占管理一个默认 AIGC 素材组，用户不能创建、查看、选择、修改或删除组 | 素材组管理的五个 Action，仅平台服务端可使用 |

下表的**下游路径**均相对于我方网关域名，客户端使用 `Authorization: Bearer <我方 API 令牌>`。**上游路径**均相对于渠道根地址，Kopix 为 `https://www.kopix.ai`，仅平台持渠道凭据调用。上游已提供五个素材和五个素材组 Action。用户素材路由随网关发布。首次上传前由管理员绑定素材渠道；素材组只由平台维护。[上游接口文档 §2、§4](../70-research/LLM接口文档.docx)

### 1.1 视频任务接口对照（下游已实现）

| 操作 | 下游 → 我方网关 | 我方网关 → 上游 V3 | 两端如何关联 |
| --- | --- | --- | --- |
| 创建视频 | `POST /doubao/api/v3/contents/generations/tasks` | `POST /api/v3/contents/generations/tasks` | 客户提交公开 `model` 和非空 `content[]`。网关预扣后发送真实模型 ID，保存上游 `id`；下游受理响应为 `200`，其中 `id` 是我方 `task_*` |
| 查询状态和成片 | `GET /doubao/api/v3/contents/generations/tasks/{task_id}` | `GET /api/v3/contents/generations/tasks/{upstream_id}` | 客户 GET 读取本人的本地快照。**上游 GET 由我方后台轮询或补查用量触发**。下游看 `status`，成功时取 `content.video_url`，有尾帧时取 `content.last_frame_url`，失败时读 `error` |
| 列出我的视频任务 | `GET /doubao/api/v3/contents/generations/tasks` | 供应商提供 `GET /api/v3/contents/generations/tasks` | **下游列表只查我方任务库**，按用户和插件分页，返回 `items`、`total`。该请求不会触发上游列表调用 |
| 取消任务／删除结果 | `DELETE /doubao/api/v3/contents/generations/tasks/{task_id}` | `DELETE /api/v3/contents/generations/tasks/{upstream_id}` | 平台验证归属后按原渠道操作。Kopix 仅承诺可取消排队任务。上游确认或资源已不存在后，我方对可取消的任务走现有退款，对终态任务隐藏结果、保留账务记录，成功返回 `200 {}`。增强任务不支持此操作 |

`{task_id}` 是下游创建响应的我方 ID，`{upstream_id}` 是平台保存的供应商 ID。下游列表支持 `page_num`、`page_size`、`filter.status`、`filter.model`、`filter.service_tier` 和可重复的 `filter.task_ids`，默认第 1 页、每页 20 条。列表筛选支持公开别名及实际映射目标。视频路由已实现，具体海外别名能否调用仍取决于渠道绑定、模型识别和定价。[插件路由](../../plugins/local/doubao.js) · [路由注册](../../router/plugin-router.go) · [列表与取消处理](../../middleware/task_plugin_lifecycle.go)

同一插件还声明了不带 `/doubao` 的下游别名：`POST /api/v3/contents/generations/tasks`、`GET /api/v3/contents/generations/tasks/{task_id}`、`GET /api/v3/contents/generations/tasks`、`DELETE /api/v3/contents/generations/tasks/{task_id}`。这些路径同样访问**我方域名**，裸路径的注册受宿主路由冲突检查约束。对外集成统一推荐表中的带前缀路径。增强视频复用创建、查询和列表路由，创建时选择渠道派生的 `-enhance` 公开模型。现有增强任务处理器明确拒绝取消或删除。[增强任务操作限制](../../relay/channel/task/jsplugin/task_lifecycle.go) · [路由注册用例](../../router/plugin_router_test.go) · [列表与删除行为](../../middleware/task_plugin_lifecycle.go)

### 1.2 我的素材接口对照（下游已实现）

以下五项接口使用我方 API 令牌认证。用户只处理自己的素材，平台从唯一默认组解析真实的素材 ID。素材 Action 使用第 2 章的管理协议，**即便是查询或删除，平台向上游也使用 POST**。[上游 §2.4](../70-research/LLM接口文档.docx)

| 操作 | 下游 → 我方网关 | 我方网关 → 上游 Kopix | 我方处理与下游结果 |
| --- | --- | --- | --- |
| 创建素材 | `POST /v1/seedance/assets` | `POST /v1/video?Action=CreateAsset&Version=2024-01-01` | 下游传 `url`，可选 `name`、`asset_type`（`Image/Video/Audio`）。平台注入默认 `GroupId`；返回 `201`、我方素材 `id` 和当前 `status` |
| 列出我的素材 | `GET /v1/seedance/assets` | 平台对账时可用 `POST /v1/video?Action=ListAssets&Version=2024-01-01` | 下游按我方归属记录分页，支持 `page_num`、`page_size`、`status`，返回本人的 `items`、`total`。上游整组列表仅供平台内部使用 |
| 查看素材和处理进度 | `GET /v1/seedance/assets/{asset_id}` | `POST /v1/video?Action=GetAsset&Version=2024-01-01` | 平台验证归属并用上游 `Id` 查询；下游得到自己的素材 `id`、`name`、`asset_type` 和状态 `Processing/Active/Failed` |
| 修改素材名称 | `PATCH /v1/seedance/assets/{asset_id}` | `POST /v1/video?Action=UpdateAsset&Version=2024-01-01` | 下游提交 `{"name":"新名称"}`，平台用上游 `Id`、`Name` 更新，成功返回更新后的我方素材对象 |
| 删除素材 | `DELETE /v1/seedance/assets/{asset_id}` | `POST /v1/video?Action=DeleteAsset&Version=2024-01-01` | 只可删除本人的素材。上游确认后更新本地记录，返回 `204`、无响应体 |

素材详情、修改、删除及视频引用均按用户校验我方 `{asset_id}`。对其他用户或不存在的素材统一返回未找到。素材请求和响应不向下游提供上游账户、项目或 `GroupId`。

**启用素材库。** 部署此版本并完成数据库迁移后，超级管理员向 `PUT /api/option/seedance_assets` 提交 `{"channel_id":123}`（将 `123` 换成真实渠道 ID）。`GET /api/option/seedance_assets` 可查看绑定。指定一个启用的豆包 V3 直连渠道，配置 HTTPS 渠道地址和同一上游账户的单个 Bearer Key。首次成功上传时平台绑定 `default` 项目的默认组，后续请求复用它。同账户密钥可在原渠道轮换。已绑定库拒绝更换渠道。用户列表读取本地状态快照（每页 1–20 条），查询单个素材可刷新处理进度。跨用户访问返回 `404`，引用未就绪素材返回 `409`。[素材路由](../../router/seedance_assets.go) · [服务端实现](../../service/seedance_assets.go)

**在视频里引用素材**沿用 1.1 的创建视频接口。例如，我方素材 `ast_example` 进入 `Active` 后，下游可在 `content[]` 传 `{"type":"image_url","image_url":{"url":"asset://ast_example"},"role":"reference_image"}`。平台解析属主和所选渠道，再向上游填入真实素材 ID。这项我方素材 ID 的解析与上述五个接口一同交付。

### 1.3 素材组接口对照（仅平台管理）

**素材组不向下游开放任何接口。** 全平台只绑定一个默认 AIGC 素材组。当前平台自动调用 `CreateAssetGroup` 并持久化返回的组 ID。下表其余四项是供应商提供的组运维能力；平台没有为它们注册 HTTP 路由。[上游 §2.3、§2.6](../70-research/LLM接口文档.docx)

| 素材组操作 | 下游公开接口 | 我方平台 → 上游 Kopix | 平台用途 |
| --- | --- | --- | --- |
| 创建或复用默认组 | **无，不开放** | `POST /v1/video?Action=CreateAssetGroup&Version=2024-01-01` | 初始化时传 `Name`、`GroupType=AIGC`、`ProjectName=default` 并保存 `Result.Id`。同一上游账户重复调用返回已有组 ID |
| 查看默认组详情 | **无，不开放** | `POST /v1/video?Action=GetAssetGroup&Version=2024-01-01` | 按已绑定的组 `Id` 核对名称、类型与项目 |
| 列出上游素材组 | **无，不开放** | `POST /v1/video?Action=ListAssetGroups&Version=2024-01-01` | 平台恢复绑定或核对时按 `Filter.GroupType=AIGC` 查找指定账户的已有组 |
| 更新默认组 | **无，不开放** | `POST /v1/video?Action=UpdateAssetGroup&Version=2024-01-01` | 平台按 `Id` 维护组的 `Name` 或 `Description` |
| 删除默认组 | **无，不开放** | `POST /v1/video?Action=DeleteAssetGroup&Version=2024-01-01` | 仅供平台明确退役素材库时使用，先核对素材和在途引用。用户删除素材只走 `DeleteAsset` |

### 1.4 已有下游兼容入口与交付接口

已有客户端还可通过下表中的网关入口使用视频任务。兼容是指**下游与我方之间的请求格式**；本设计中网关至视频供应商的调用仍限定为 ModelArk V3。表内路径全部相对于我方域名。[宿主协议定义](../../pluginkit/routing.go) · [视频兼容路由](../../router/video-router.go) · [通用任务路由](../../router/task-router.go)

| 用途 | 已有下游方法与路径 | 客户端用途或限制 |
| --- | --- | --- |
| Videos 创建／查询 | `POST /v1/videos`、`GET /v1/videos/{task_id}` | 使用 Videos 格式提交和读取我方任务，豆包素材引用放入 `metadata.content`，不接受 multipart 二进制文件上传。按页列举与取消使用 1.1 的原生接口 |
| Videos 下载／探测 | `GET /v1/videos/{task_id}/content`、`HEAD /v1/videos/{task_id}/content` | 成功任务的视频内容，使用我方 API 令牌 |
| 旧版视频入口 | `POST /v1/video/generations`、`GET /v1/video/generations/{task_id}` | 兼容已有客户端，查询返回旧版任务格式 |
| Responses 创建／查询 | `POST /v1/responses`、`GET /v1/responses/{response_id}` | 视频任务可用同步、流式或后台模式。读取本用户仍可检索的结果时使用返回的 `resp_*` |
| 通用任务提交／查询 | `POST /v1/tasks/doubao`、`GET /v1/tasks/{task_id}` | 提交时指定公开模型，通用查询返回 `task_id`、平台、状态、进度和失败原因等摘要 |
| 发现任务产物 | `GET /v1/tasks/{task_id}/artifacts` | 枚举该任务实际提供的产物键和内容地址，如视频、可用的尾帧。这是生成后的产物，与用户素材库的输入素材分开 |
| 读取任务产物 | `GET /v1/tasks/{task_id}/artifacts/{artifact_key}/content`、`HEAD /v1/tasks/{task_id}/artifacts/{artifact_key}/content` | 使用我方 API 令牌，或使用平台签发且限于该任务和产物的访问链接；客户端优先使用返回的内容地址 |
| 查看可用模型 | `GET /v1/models`、`GET /v1/models/{model}` | 用列表发现权限范围内的可用模型。单模型详情还依赖静态模型信息，动态别名能否调用不能仅以详情响应判断 |

`POST /v1/videos/{video_id}/remix` 是网关已有的通用路由，当前豆包驱动没有专用的 Seedance remix 合同。需要在普通视频任务中使用样片时，按 V3 创建接口的 `content[].draft_task` 约定提交；增强任务不支持样片。SDK 的视频集合列表及取消操作应使用 1.1 明列的 V3 接口。[通用视频路由](../../router/video-router.go) · [豆包任务驱动](../../plugins/local/doubao.js)

控制台登录用户另可访问 `GET /api/task/self`（我的任务）、`GET /api/task/{task_id}/artifacts`（任务产物预览）、`GET /api/log/task_billing/{task_id}`（本人的超分任务账务摘要）。这些接口使用控制台用户鉴权；开发者集成使用上表的网关令牌接口。[控制台路由](../../router/api-router.go) · [增强账务摘要](../../controller/seedance_enhance.go)

## 二、上游视频生成与素材管理接口

本文中的 `modelv3` 指上游文档第 4 章的火山方舟 V3 视频协议，项目渠道字段取值为 `video_upstream_protocol=ark`。视频任务统一使用第 1.1 节对照表中的上游 V3 路径。Kopix 文档示例的渠道根地址是 `https://www.kopix.ai`，直连其他供应商时使用实际的 V3 根地址，在请求时拼接一次 `/api/v3/…`。我方向上游使用渠道的 Bearer API Key。[上游 §4](../70-research/LLM接口文档.docx) · [渠道协议配置](../../relaykit/dto/video_upstream_settings.go)

### 2.1 项目实际调用的创建视频接口

**我方网关直连文档所述 Kopix 渠道时，创建视频的完整地址是 `POST https://www.kopix.ai/api/v3/contents/generations/tasks`。** 其他直连 V3 渠道使用各自配置的根地址，加上相同路径 `/api/v3/contents/generations/tasks`。豆包插件的 `buildSubmitRequest` 在出站前将 `model` 替换为渠道映射后的真实 ID，再用渠道密钥发送请求。下例是网关发给 Kopix 的报文，模型取自上游 §4.1 的请求示例。[上游 §4.1](../70-research/LLM接口文档.docx) · [出站请求构造](../../plugins/local/doubao.js)

```http
POST /api/v3/contents/generations/tasks HTTP/1.1
Host: www.kopix.ai
Authorization: Bearer <渠道 API Key>
Content-Type: application/json

{"model":"doubao-seedance-2-5-260628","content":[{"type":"text","text":"一片叶子落在水面上"}],"duration":5}
```

成功受理后，网关保存响应中的 `id`，后续向同一渠道发 `GET /api/v3/contents/generations/tasks/{上游id}`。下游的创建、查询、列表和取消路径见第 1.1 节；第三节给出了完整调用示例。代码在上游类型明确配置为另一台 New API 网关时才向其追加 `/doubao`；Kopix 直连使用上面的完整地址。[请求与查询路径](../../plugins/local/doubao.js)

上游 §4.2 定义 `queued/running/succeeded/failed/cancelled/expired` 六种状态。任务详情含结果、`usage` 或 `error`；创建响应中的 `vo_id`、`billing` 可缺省。上游 §4.3 的 `filter.model` 精确筛选推理接入点 ID；我方列表支持的公开名筛选见第 1.1 节。

普通视频可按模型传 `resolution`、`ratio`、`duration` 或 `frames`、`generate_audio` 等原生字段。§4.1 写明时长和帧数择一、帧数优先，2.5 专属字段包括 `omni_reference_task_type`、`output_format`。适配与预扣应使用同一有效输入；同时提供两者时，应核对既有行为与上游优先级，防止按短时长预扣却发出更多帧。显式 `false` 应原样保留。文档列出的分辨率为 `480p`、`720p`、`1080p`、`4k`，可用于核对接口，每个版本、变体和渠道实际开放的档位应分别验证。§4.2 的结果 URL 有时效，交付沿用已有转存和结果读取机制。[上游 §4.1–4.2](../70-research/LLM接口文档.docx)

**协议约束作用于网关发出的流量。** 视频任务的创建、刷新状态、补查用量和取消都只发往上述 V3 路径。当前代码另有可选的南向 `openai_video` 驱动以及 CodeYY、Zapgogo 等配置。切换后，国内、海外凡承接 Seedance 新任务的渠道，应在保存与提交两个入口校验 `ark`。路由阶段主动排除仅提供 OpenAI 兼容协议的候选；没有 V3 渠道时在本地返回不可用；V3 返回错误时沿既有 V3 错误处理，禁止试探 `/v1/videos`、文档第 3 章的 `/v1/video/tasks` 或任何兼容端点。文档另列的 V3 等价路径也无需探测。已有客户端若使用我方已开放的 Videos 或 Responses 入口，它们属于北向输入格式，进入同一网关任务流程；新接入说明统一展示我方原生 V3 入口。[插件路由与南向构造](../../plugins/local/doubao.js)

### 2.2 平台专管一个默认素材组

管理员通过设置接口指定素材库使用的渠道。第 1.3 节逐项列出五个上游组操作与开放状态，本节说明平台如何绑定唯一默认组。[现有豆包路由](../../plugins/local/doubao.js)

**全平台只绑定一个默认 AIGC 素材组，所有用户共用这个组，每个用户只操作自己的素材。** 平台为素材库指定一个上游账户和项目（本设计取 `ProjectName=default`）。上游的唯一性按账户生效；平台的单组规则按整个素材库生效。新增用户、模型、渠道或轮换同一账户的密钥，均复用原绑定。其他上游账户不能访问该组时，不为它们另建组。[上游 §2.3、§2.6](../70-research/LLM接口文档.docx)

素材组和素材都由**我方服务端**向 Kopix 发送 `POST https://www.kopix.ai/v1/video?Action={操作名}&Version=2024-01-01`，JSON 放在请求体。这是第 2 章的素材管理接口，与第 4 章创建视频的 V3 路径分别使用。§2.1 列出 AK/SK 的 HMAC-SHA256 签名方式，并说明支持 Bearer API Key；服务端使用该上游账户已验证的凭据。解析响应时同时检查 HTTP 状态和 `ResponseMetadata.Error`，因为业务错误可能返回 HTTP 200、`Result=null`。记录 `ResponseMetadata.RequestId` 用于排障。[上游 §2.1、§2.5](../70-research/LLM接口文档.docx)

例如，初始化时调用 `POST https://www.kopix.ai/v1/video?Action=CreateAssetGroup&Version=2024-01-01`，取其 `Result.Id` 作为后续所有素材创建请求中的 `GroupId`。平台只保存一条有效绑定。并发初始化或首次创建响应丢失时，复用相同账户重试 `CreateAssetGroup`。§2.6 约定重复创建返回同一组 ID，因此不会因重启、超时或重试而多建。上游也支持 `CreateAsset` 省略 `GroupId` 时自动选组；我方在绑定就绪后**显式传入已保存的组 ID**。绑定无法确认时，暂停相关素材操作，避免写入错误账户。[上游 §2.4.1、§2.6](../70-research/LLM接口文档.docx)

### 2.3 用户在默认组内管理自己的素材

用户 API 提供“我的素材”的创建、列表、详情、改名、删除与引用。服务端按允许的素材操作构造上游请求，不开放组的创建、查看、列表、更新、删除或切换入口，也不开放可自选 `Action` 的通用转发。用户不能指定 `GroupId`、`Filter.GroupIds`、`ProjectName` 或上游账户；返回给用户的素材对象省略这些内部字段。以下是素材管理的执行约定。[上游 §2.3–2.5](../70-research/LLM接口文档.docx)

用户接口、上游方法和响应约定见第 1.2 节。实施时还要处理以下素材状态。

- **创建与引用。** `CreateAsset` 的 `URL` 可为文档支持的链接或 Base64。成功后同时记录用户、我方素材 ID、上游素材 ID（示例返回相同的 `Result.Id` 与 `Result.AssetId`）。创建后可能为 `Processing` 且 URL 为空；仅在 `Active` 后允许视频引用，`Failed` 表示处理失败。
- **列表与更新。** 平台核对上游时固定传 `Filter.GroupIds=[默认组ID]`，每页最多 20 条。按我方用户的归属统计数量；改名或删除经上游确认后再更新本地记录。
- **删除与在途引用。** 上游文档未定义删除被引用素材的效果，联调需覆盖此情况。删除素材本身不触发既有视频任务的取消或退款。

例如，创建图片素材时，上游 `CreateAsset` 的请求体可以是 `{"URL":"https://media.example/cat.png","AssetType":"Image","Name":"参考图","GroupId":"group-example","ProjectName":"default"}`。`group-example` 代表服务端保存的默认组 ID。素材处理完成后，V3 请求可包含 `{"type":"image_url","image_url":{"url":"asset://asset-example"},"role":"reference_image"}`。我方对所有用户入口中的素材 ID 引用执行相同的归属检查，避免直接传入别人的上游素材 ID 绕过“我的素材”。含库内素材的请求只选可读取该默认组的 V3 渠道；没有匹配渠道时在预扣和上游创建之前返回错误。普通视频的既有 URL 输入仍按视频协议处理。[上游 §2.4、§4.1](../70-research/LLM接口文档.docx)

## 三、一个视频任务怎样完成

| 参与方 | 提交时 | 查询与交付时 |
| --- | --- | --- |
| 客户端 | 用我方令牌、公开模型名和生成参数调用我方，保存响应中的我方任务 ID | 用同一用户身份和我方 ID 查状态。遇到排队或运行中继续查询，成功后取视频，失败时读取错误 |
| 我方网关 | 验证用户和模型权限，选定渠道，解析真实模型，冻结计费条件，完成预扣，以渠道凭据向上游提交并保存任务 | 后台用已存渠道和上游任务 ID 查 V3，更新本地任务，处理存储、结算或退款。客户 GET 读取自己有权查看的本地任务 |
| V3 视频供应商 | 接收真实模型 ID 与原生 `content`，异步受理，返回其任务 `id` | 提供状态、成片地址、实际用量或错误；URL 有有效期。通过第三方接入时，该供应商还可能有自己的底层任务号 |
| 渠道超分服务 | 仅在用户选择渠道派生的增强模型时，由已有链路发起源视频生成 | 既有 MediaKit / OSS 流程处理、存储并交付最终成片。我方继续对外维护同一个任务 |

**三个 ID 要分别保存和使用。** 客户查询键是我方生成的 `task_*`。上游第 4.1 节返回的必填 `id` 是网关后续向该供应商查询的键。经 Kopix 时，还可能返回底层火山任务号 `vo_id`，它是可选字段。以提交响应的 `id` 驱动轮询即可；客户端无需取得 `vo_id` 或渠道密钥。`X-Oneapi-Request-Id` 用于一次 HTTP 请求的排障。原生查询结果中的任务 ID 和模型名按我方任务与公开名呈现。基线创建响应会拷贝上游响应后覆盖主 `id`，上游可选扩展字段可能随响应返回；客户端只依赖主 `id` 进行后续操作。[任务标识](../../model/task.go) · [原生响应与插件](../../plugins/local/doubao.js)

```mermaid
sequenceDiagram
    participant C as 客户端
    participant G as 我方网关
    participant D as 我方任务库与账务
    participant W as 我方后台轮询
    participant U as 渠道 V3 上游
    C->>G: POST 我方 V3 接口，model 为公开名
    G->>D: 校验价格和余额，冻结条件并预扣
    G->>U: POST V3，model 为渠道映射后的 ID
    U-->>G: 返回上游 id
    G->>D: 持久化任务、渠道、上游 id 与计费快照
    G-->>C: 返回我方 task_id（响应字段 id）
    par 我方主动推进任务
        loop 任务进行中或需要补查用量
            W->>U: 按原渠道 GET V3/{上游id}
            U-->>W: 状态、结果、用量或错误
            W->>D: 更新状态；符合条件时结算或退款
        end
    and 客户按需查进度
        C->>G: GET 我方 V3/{我方task_id}
        G->>D: 按用户、平台和任务 ID 读取
        G-->>C: 最新已持久化状态和可交付结果
    end
```

例如，客户端向我方 `POST /doubao/api/v3/contents/generations/tasks` 提交下面的 JSON，收到 `{"id":"task_example"}` 后，轮询 **我方地址** `GET /doubao/api/v3/contents/generations/tasks/task_example`。网关另用自己的渠道凭据和上游返回的 `id` 查询。这里的模型、ID 和提示词都是示意值。

```json
{
  "model": "doubao-seedance-2.5-byteplus",
  "content": [{"type": "text", "text": "一片叶子缓缓落在水面上"}],
  "resolution": "720p",
  "duration": 5
}
```

用户通过 `status` **确认是否完成**。调用方可以先断开，稍后继续查询。当前豆包原生 GET 读取任务已持久化的最新状态，后台调度器负责查上游；一次用户 GET 与一次上游 GET 没有一一对应关系。启用任务更新且有任务待处理时，现有调度器按约 15 秒周期安排工作，实际可见时间还取决于调度和上游响应。客户反复查询、停止查询或关掉页面，都不应产生第二个生成任务或第二次提交扣费。供应商协议列有可选的 `callback_url`。我方原生创建请求应省略 `callback_url`，客户端通过我方 GET 接口查询进度。[原生查询](../../middleware/task_plugin.go) · [后台调度](../../controller/system_task_handlers.go) · [任务轮询](../../service/task_polling.go)

| 时点 | 普通 Seedance 视频的现有账务 |
| --- | --- |
| 发往上游之前 | 按已选插件、公开名、适用映射和用量表达式估算，冻结价格、分组倍率等计费条件。既有 `PrepareTaskBillingForAttempt` 成功后才发送创建请求。余额不足时不产生上游任务 |
| 上游受理 | 保存任务和计费快照，后续轮询使用原渠道与执行上下文。客户看到“已受理”只表示任务已创建 |
| 成功并返回实际用量 | 普通 V3 表达式计费优先读 `usage.completion_tokens`；仅在字段缺失时才取 `usage.total_tokens`，按冻结价格补扣或退差。供应商可选的 `billing` 仅供对照 |
| 成功但用量缺失或无效 | 当前实现可将用量标为 `usage_pending`，保留预扣并通过后台 GET 补查。成功响应里显式的零不能当作实测免费，也不能重新 POST 生成 |
| 失败、超时或取消 | 由既有终态处理和退款机制处理已预扣额度；相同终态重复到达仍只结算或退还一次 |

接入只向现有计费入口提供正确的公开名、能力字段与上游事实。预扣顺序、资金账户、结算公式的执行时机、状态收敛与退款幂等性均为本次验收条件。[提交与预扣](../../relay/relay_task.go) · [提交落库](../../controller/relay.go) · [退款](../../service/task_billing.go) · [用量补查](../../service/task_usage_reconciliation.go)

## 四、模型为什么加不上

| 基线中的阻塞点 | 对海外名的影响 | 需要修改的位置 |
| --- | --- | --- |
| 豆包插件用 `meta.models`、协议声明及能力表列举完整模型名。路由中的别名解析要求映射最终落到插件已声明的模型 | 一个供应商新名或 `ep-*` 即使是真实有效的上游 ID，也可能无法取得豆包任务绑定 | 在渠道发布模型与任务插件之间补充有作用域的家族识别；既有完整规格表继续用于已知能力。[插件声明](../../plugins/local/doubao.js) · [别名索引](../../model/task_model_alias.go) |
| 定价编辑器由后端插件绑定决定供应商页签；保存供应商表达式时也校验插件是否声明该模型 | 可能出现截图中海外模型缺 Doubao 页签，或保存时报 `plugin doubao does not declare this model` | 编辑、保存、价格预览、广场和执行都消费同一渠道绑定结果。[配置校验](../../model/model_pricing_config.go) · [价格展示](../../model/pricing.go) |
| 基线 `seedanceenhance.Models` 只有四个国内基础名。渠道派生、前端预览和增强计费结构依赖旧名单；普通视频存储另有前缀判断 | 勾选超分后海外基础名可能没有派生项；只改前端会导致「看得见但不能执行」 | 渠道投影、预览、可用性和计费字段使用一致规则。旧名单仅可作为历史任务识别依据。[增强合同](../../pkg/seedanceenhance/contract.go) · [渠道派生](../../model/seedance_enhance.go) · [视频存储](../../service/seedance_video_storage.go) |
| 基线的原生任务列表优先使用持久化的上游名筛选 | 任务提交成功后，用公开别名查列表可能找不到 | 我方列表在同一用户可见范围内同时支持公开名和原有上游名过滤。向上游查询单个任务仍使用任务 ID。[列表过滤](../../model/task_plugin_list.go) |

## 五、模型识别与映射方案

**匹配规则采用不区分大小写的连续子串 `seedance`。** 正则等价写法为 `(?i)seedance`，Go 可使用 `strings.Contains(strings.ToLower(name), "seedance")`。仅在比较时折叠大小写。保存渠道配置、出站请求、价格键和面向客户的名称均保留各自的原始拼写。

1. **确定候选范围。** 先取已启用渠道明确发布的公开模型和它的有效映射链。在豆包视频、支持豆包视频的火山渠道，或明确绑定 `doubao` 任务插件的通用渠道内，判断公开名或实际映射目标是否包含关键词。保留用户分组、令牌模型权限、已选插件和协议限制。任意用户临时拼出的名字没有渠道绑定，不能据此获准调用。
2. **确定出站 ID。** 有映射时发送终点的精确原值；无映射时，仅在渠道确实接受公开 ID 时原样发送。公开名能识别为 Seedance 时，允许目标是没有任何家族信息的 `ep-*`。公开名和目标均无关键词且没有已有明确绑定时，保留原有模型处理。映射循环、映射到已知图像模型或插件归属冲突应报明确配置错误。
3. **确定协议和能力。** 协议来自渠道的 V3 设置。已知能力优先用实际映射的型号规格；上游是 `ep-*` 时可用已核实的公开型号规格。未知版本仍可识别为视频模型，在已有 V3 合同和可安全预扣的范围内放行；自动时长上限或新分辨率缺少依据时，要求提供可计量参数或补充渠道能力。新增名称无需提交代码，新协议能力或费率仍需单独核实。
4. **确定价格归属。** 基础任务用请求的公开名支持单独定价，保留现有明确映射的价格解析规则。路由用的能力模板只描述字段与合法取值，不应把国内价格带给海外模型。海外服务方页签应能保存自己的表达式。渠道移除后，已有价格可以留存，但不能单独恢复模型的可调用性。

| 渠道公开基础名 | 该渠道配置的上游 ID | 设计结果 |
| --- | --- | --- |
| `doubao-seedance-2.0-byteplus` | `doubao-seedance-2.0`（文档中的命名示例） | 客户与定价页沿用海外公开名，出站传右栏精确值 |
| `doubao-seedance-2.5-byteplus` | `doubao-seedance-2.5`，或该渠道实际提供的 `ep-example-25`（示意） | 两种配置都以公开名识别家族，网关发送该渠道配置的精确 ID |
| `intl/Seedance-Next` | `vendor-SEEDANCE-next`（假设的新名称） | 即使 `seedance` 在中间或大小写不同，也可接入 |
| `overseas-video-pro` | `dreamina-seedance-example`（示意） | 由已绑定渠道的真实目标识别家族，保留对外短名；渠道超分也应能沿这份映射派生 |
| `unlisted-seedance-video` | 未配置渠道 | 拒绝路由；不创建可用定价绑定或增强模型 |
| `seedream-example` | 已知图像模型 | 继续走图像链路 |

这些映射是配置示例。上游文档既有点分系列名，也有带日期的具体请求示例；`-byteplus` 是本平台区分渠道的公开命名，不能由程序据此猜测上游 ID、域名或协议。

## 六、只从渠道基础模型派生超分

对每个已识别的渠道基础模型，定义唯一派生名 `公开基础名 + "-enhance"`。启用渠道超分后，渠道预览和管理定价页就应能看到该名称。以两条海外模型为例，得到 `doubao-seedance-2.0-byteplus-enhance` 和 `doubao-seedance-2.5-byteplus-enhance`。**渠道只维护基础模型及其映射。** 派生名留在我方路由能力中，不写回上游模型清单，不把 `-enhance` 拼进出站 `model`。基础短名通过上游目标识别时，增强身份应关联已解析的基础绑定，不能再要求派生名本身包含 `seedance`。

- **派生与撤回。** 渠道须支持豆包视频、使用 V3 并开启超分。用一个派生名关联一个基础绑定，同一渠道、分组内去重。已带保留后缀的条目不再派生，迁移前盘点既有同名人工别名。关闭开关或删除基础模型后撤回该渠道的派生能力，其他符合条件的渠道仍可服务；进行中的旧任务继续使用已保存的执行信息。
- **可见和可用。** 管理员先看到派生名，才能为它配置独立按秒价。用户模型列表和实际提交沿用现有资格检查，包括可用渠道、用户分组/权限、有效增强价格以及启用且准备就绪的 MediaKit、OSS 和凭据加密配置。管理界面应说明缺少哪项配置，避免把“尚未可用”误认为家族没有识别。[可用性检查](../../model/seedance_enhance_availability.go)
- **生成与交付。** 基线代码把源视频请求设为 **720p**，增强目标默认 **1080p**，可选 **2K**。本次只扩展哪些渠道及基础名能使用这条链，沿用现有输出结构、任务 ID 和成片交付。用户选择普通基础名仍生成普通视频。增强任务用请求秒数、目标分辨率、帧率档、参考视频输入预扣，最终按实测成片时长等事实结算；源视频 token 不再向客户另收一笔。[增强提交与结算](../../relay/channel/task/jsplugin/seedance_enhance.go) · [增强工作流](../../service/seedance_enhance.go) · [价格合同](../../pkg/seedanceenhance/pricing.go)

## 七、改动顺序与上线验收

| 阶段 | 最小改动 | 验收证据 |
| --- | --- | --- |
| 1. 统一识别 | 在渠道别名解析处定义家族判定与绑定；任务路由、计费能力、普通视频存储和前端预览共用同一组案例。识别路径同时处理公开名与映射终点 | 表格中的两条海外名、大小写混用、中间含关键字、短名映射、`ep-*` 和未登记名字逐项通过。无关渠道同名、已知图像和映射循环不能获得视频任务绑定 |
| 2. 收紧南向协议 | 视频任务在后台校验与发送前均只准 V3，冻结所选渠道与协议。连接地址、真实模型 ID、供应商和价格从各自配置读取 | 本地记录型上游断言请求方法、路径、真实 `model` 与 `id`。分别模拟成功、上游 4xx/5xx 和临时查询失败，整个记录中兼容接口调用次数为零 |
| 3. 打通定价和超分可见性 | 修复按完整名称过滤的服务方页签和保存校验。以已识别的基础绑定生成增强能力，覆盖老渠道刷新；前端显示与后端返回一致 | 两个基础名可分别保存价格。开关切换和连续刷新两次后，每个基础名最多一个增强名。未配增强价时管理员可编辑，用户不可调用；配置齐全后可调用，出站用基础映射 |
| 4. 回归已有中间层 | 沿用当前提交、平台查询、后台轮询、任务结算与退款。原生列表支持本用户按公开名筛选 | 余额不足时上游收到零次 POST；受理返回我方 ID；客户端停止或重复 GET 仍只有一次源生成和一次终态结算。验证有效用量、多退少补、缺用量后补查、失败退款、跨用户查询隔离、在途任务与超分交付 |
| 5. 接入默认素材库 | 平台初始化并复用唯一默认组，用户入口只接受素材操作，服务端校验归属和渠道可见性 | 两个用户并发首次上传及重启后只有一个组 ID。各用户只能列出、查看、修改、删除、引用自己的素材。向用户入口传组操作或外组 ID 应在本地拒绝。上游 HTTP 200 带业务错误不能标记创建成功。含可用素材的视频只发一次 V3 创建请求 |

部署前盘点旧渠道的 `openai_video` 配置、在途任务、人工 `-enhance` 名称与价格冲突。切换前让旧协议在途任务按既有处理完成，或单独核对未决任务；切换后的新任务仅选择 V3 渠道。验收应模拟两个渠道恰好返回相同的上游任务号，确认它们的公开任务和账务互不串联。基线后台轮询有以裸上游 ID 为键的索引，该场景若未通过，需另行评审渠道隔离，不能靠改扣费或让用户重试生成解决。[后台任务关联](../../service/task_polling.go)

旧渠道能力回填只更新本地派生绑定，重复启动要得到相同结果。涉及持久化时在 SQLite、MySQL、PostgreSQL 上检验全新库、已有渠道升级、重复刷新和索引唯一性。回退时停止为问题渠道接收新任务、撤回新增能力，保留订单、执行快照、上下游 ID 和预扣记录，让已受理任务按原生命周期收敛。上述项目是实施后的验收标准，本设计未对真实上游发起付费生成。

### 已执行的验证与供应商联调边界

| 验证 | 环境与结果 |
| --- | --- |
| 素材归属、并发操作与迁移 | 在 SQLite 3.50.4、MySQL 8.0.44、PostgreSQL 18.4 运行 `go test ./model -run '^TestSeedanceAssetLibraryAndOwnership$' -count=1 -v`。每种引擎都执行了两次新库启动，以及从提交 `bae261e69` 建库后连续两次升级，检查旧数据和唯一索引。仓库无发布标签，取改动前 HEAD 作为升级基线。 |
| 海外模型与渠道超分 | 同一三库矩阵运行 `go test ./controller -run '^TestSeedanceEnhanceModelLifecycleDatabaseMatrix$' -count=1 -v`，覆盖缓存开启和关闭、短名映射、自动派生与独立定价。 |
| 素材 API 与实际视频提交 | `go test ./router -run '^TestSeedanceA' -count=1 -v` 运行 `TestSeedanceAssetAPIAndVideoReferences` 和 `TestSeedanceArkOwnedAssetSubmission`。本人引用由本地 TLS 上游受理一次。非法引用在预扣前拒绝，客户端按请求语言取得错误说明。 |
| 跨渠道同号任务的轮询与退款 | 在隔离的测试库中分别设置 `TEST_TASK_DB_DIALECT` 为 `sqlite`、`mysql`、`postgres` 后，运行 `go test ./service -run '^TestRunTaskPollingOnceIsolatesEqualProviderIDs$' -count=1 -v`。两条渠道返回相同上游任务号时，各自的任务状态和退款独立。 |

每次详情、改名、删除和生成引用均按认证用户查找本地记录。素材请求体采用允许字段列表。安全检查参考 OWASP ASVS 5.0.0 及对象级授权指引。[OWASP ASVS](https://owasp.org/www-project-application-security-verification-standard/) · [对象级授权指引](https://cheatsheetseries.owasp.org/cheatsheets/Insecure_Direct_Object_Reference_Prevention_Cheat_Sheet.html)

真实供应商账户仍需确认模型 ID、Bearer 凭据以及删除已不存在素材时的业务错误码。上游文档没有列出该错误码。删除响应丢失时，网关保留待核实状态并阻止新引用；重试收到成功响应或明确的 `AssetNotFound` 后完成本地删除。创建素材只向上游发送一次；收到上游 ID 后，遇到临时数据库故障仅重试本地归属写入。如果上游已受理但连 ID 都未返回，需由平台按上游记录核对。
