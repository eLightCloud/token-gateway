---
status: current
owner: Dev Team
last-reviewed: 2026-12-27
---

# Seedance 视频渠道与 ModelArk V3 接入设计

国内和海外渠道分别发布、路由和定价。模型名用于识别 Seedance 家族，渠道绑定决定可用范围，模型映射决定上游 ID。客户端用平台任务 ID 查进度，后台在原渠道轮询。素材按渠道管理默认组，超分订单按提交时冻结的计费版本结算。部署验收见[运维手册](../40-operations/运维手册.md#seedance-素材与超分发布)。

上游依据是仓库内《LLM接口文档 1.0》（生成日期 2026-12-03）第 2.1–2.6 节（素材管理）和第 4.1–4.4 节（视频任务）。该文档描述 Kopix 提供的火山 V3 接口，实际 BytePlus 渠道可用的区域、凭据与模型 ID 以该渠道开通信息为准。[上游接口文档](../70-research/LLM接口文档.docx)

## 一、上下游接口对照与开放状态

| 接口类别 | 下游目前能否调用 | 对应上游能力 |
| --- | --- | --- |
| 视频任务 | **已实现**。豆包插件启用后，提供创建、查单个任务、查列表和取消／删除四项原生接口 | 火山方舟 V3 视频任务接口 |
| 我的素材 | **已实现**。提供创建、列表、详情、改名、删除五项接口 | 素材管理的五个 Action，由平台处理用户归属 |
| 素材组 | **不开放**。平台为每个支持素材的渠道管理一个默认 AIGC 素材组，用户不能创建、查看、选择、修改或删除组 | 素材组管理的五个 Action，仅平台服务端可使用 |

下表的**下游路径**均相对于我方网关域名，客户端使用 `Authorization: Bearer <我方 API 令牌>`。**上游路径**均相对于渠道根地址，Kopix 为 `https://www.kopix.ai`，仅平台持渠道凭据调用。上游已提供五个素材和五个素材组 Action。用户素材路由随网关发布。平台按上传请求选定渠道并初始化或复用该渠道的默认组。[上游接口文档 §2、§4](../70-research/LLM接口文档.docx)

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

以下五项接口使用我方 API 令牌认证。平台按用户和令牌查找素材，再从来源渠道解析真实的素材 ID。素材 Action 使用第 2 章的管理协议，**即便是查询或删除，平台向上游也使用 POST**。[上游 §2.4](../70-research/LLM接口文档.docx)

| 操作 | 下游 → 我方网关 | 我方网关 → 上游 Kopix | 我方处理与下游结果 |
| --- | --- | --- | --- |
| 创建素材 | `POST /v1/seedance/assets` | `POST /v1/video?Action=CreateAsset&Version=2024-01-01` | 下游传 `url`，可指定 `model`、`same_channel_as`、`name`、`asset_type`（`Image/Video/Audio`）。平台注入默认 `GroupId`；返回 `201`、我方素材 `id` 和当前 `status` |
| 列出我的素材 | `GET /v1/seedance/assets` | 平台对账时可用 `POST /v1/video?Action=ListAssets&Version=2024-01-01` | 下游按我方归属记录分页，支持 `page_num`、`page_size`、`status`，返回本人的 `items`、`total`。上游整组列表仅供平台内部使用 |
| 查看素材和处理进度 | `GET /v1/seedance/assets/{asset_id}` | `POST /v1/video?Action=GetAsset&Version=2024-01-01` | 平台验证归属并用上游 `Id` 查询；下游得到自己的素材 `id`、`name`、`asset_type` 和状态 `Processing/Active/Failed` |
| 修改素材名称 | `PATCH /v1/seedance/assets/{asset_id}` | `POST /v1/video?Action=UpdateAsset&Version=2024-01-01` | 下游提交 `{"name":"新名称"}`，平台用上游 `Id`、`Name` 更新，成功返回更新后的我方素材对象 |
| 删除素材 | `DELETE /v1/seedance/assets/{asset_id}` | `POST /v1/video?Action=DeleteAsset&Version=2024-01-01` | 只可删除本人的素材。上游确认后更新本地记录，返回 `204`、无响应体 |

[素材 API](../../router/seedance_assets.go)按用户 ID 和令牌 ID 校验归属。未知 ID、他人素材及同一用户其他 Key 的素材统一返回 404。列表读取本地快照，每页 1–20 条，详情可刷新进度。响应不包含上游账号、项目或组 ID。[控制台管理](../../router/seedance_asset_dashboard.go)可按用户查看本人素材。历史无令牌记录须显式绑定一次，不能自动授予任意 Key。见[归属模型](../../model/seedance_asset_owner.go)和[客户端示例](../40-operations/Seedance素材接口接入指南.md)。

[渠道管理](../../router/channel-router.go)通过 `GET /api/channel/{id}/seedance_assets` 查看状态，`POST /api/channel/{id}/seedance_assets/retry` 初始化或核验该渠道的组。[旧全站设置](../../controller/seedance_assets.go)的 `GET/PUT /api/option/seedance_assets` 已返回 410。

**在视频里引用素材**沿用 1.1 的创建视频接口。例如，我方素材 `ast_example` 进入 `Active` 后，下游可在 `content[]` 传 `{"type":"image_url","image_url":{"url":"asset://ast_example"},"role":"reference_image"}`。平台解析属主和所选渠道，再向上游填入真实素材 ID。这项我方素材 ID 的解析与上述五个接口一同交付。

### 1.3 素材组接口对照（仅平台管理）

**素材组不向下游开放任何接口。** 平台调用 `CreateAssetGroup` 和 `GetAssetGroup` 管理每个渠道的绑定。其余三项列出供应商能力，业务请求不会通过组名搜索认领、修改或删除组。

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

### 2.2 渠道选择与默认素材组

视频 V3 和素材管理是两种能力。[素材渠道检查](../../service/seedance_asset_channels.go)要求启用的 HTTPS 单密钥 V3 直连渠道。标准 Kopix 根地址可自动识别，其他地址须显式配置 `kopix` 并核实协议。素材和组操作使用 `POST /v1/video?Action={操作名}&Version=2024-01-01`。即使 HTTP 为 200，也要检查 `ResponseMetadata.Error` 和 `Result`。

1. [选定渠道](../../middleware/seedance_asset_routing.go)。对分组、公开模型、授权和已有渠道限制取交集。未指定模型时只有一个可用渠道才可直接使用。多个候选时指定模型后按分组和渠道策略选取，或用 `same_channel_as` 锁定已有素材的来源。参照素材允许处于 `Processing` 或 `Active`。
2. [取得默认组](../../model/seedance_channel_asset_group.go)。每个渠道一条绑定。首次上传或管理端显式初始化时领取租约，在事务外调用建组接口。已绑定渠道变更凭据或地址后，用新配置核对原组 ID、`default` 项目和 `AIGC` 类型。就绪且配置版本匹配时直接复用。
3. 发布前复核租约持有人和渠道配置版本。资源域、项目和上游组 ID 组成物理组唯一键。两个渠道指向同一 Kopix 组时，后一个不能认领。轮换密钥不能绕过组归属。
4. [创建素材](../../service/seedance_assets.go)时显式传入已绑定的 `GroupId`。保存公开 ID、来源渠道、上游 ID 和属主后返回 201。建组重试与素材上传分开处理，上传结果不明时禁止换渠道重传。已取得上游 ID 时仅重试本地写入。

### 2.3 视频引用与删除

[引用解析](../../service/seedance_asset_references.go)仅替换结构化媒体字段中的平台素材 ID。每份素材必须归当前用户和 Key，状态为 `Active`，且来自同一渠道。未就绪或混用渠道返回 409。[视频路由](../../middleware/seedance_video.go)在预扣前将来源渠道加入候选限制，基础版与增强版都要核对模型授权。纯网络图片不触发建组。

详情、改名和删除均回到来源渠道。删除响应不确定时保留待确认状态并阻止新引用。上游确认成功或明确返回 `AssetNotFound` 后完成本地删除。删除素材不触发已有任务退款。

例如，创建图片素材时，上游 `CreateAsset` 的请求体可以是 `{"URL":"https://media.example/cat.png","AssetType":"Image","Name":"参考图","GroupId":"group-example","ProjectName":"default"}`。`group-example` 代表服务端保存的默认组 ID。素材处理完成后，V3 请求可包含 `{"type":"image_url","image_url":{"url":"asset://asset-example"},"role":"reference_image"}`。我方对所有用户入口中的素材 ID 引用执行相同的归属检查，避免直接传入别人的上游素材 ID 绕过“我的素材”。含库内素材的请求只选可读取该默认组的 V3 渠道；没有匹配渠道时在预扣和上游创建之前返回错误。普通视频的既有 URL 输入仍按视频协议处理。[上游 §2.4、§4.1](../70-research/LLM接口文档.docx)

## 三、一个视频任务怎样完成

| 参与方 | 提交时 | 查询与交付时 |
| --- | --- | --- |
| 客户端 | 用我方令牌、公开模型名和生成参数调用我方，保存响应中的我方任务 ID | 用同一用户身份和我方 ID 查状态。遇到排队或运行中继续查询，成功后取视频，失败时读取错误 |
| 我方网关 | 验证用户和模型权限，选定渠道，解析真实模型，冻结计费条件，完成预扣，以渠道凭据向上游提交并保存任务 | 后台用已存渠道和上游任务 ID 查 V3，更新本地任务，处理存储、结算或退款。客户 GET 读取自己有权查看的本地任务 |
| V3 视频供应商 | 接收真实模型 ID 与原生 `content`，异步受理，返回其任务 `id` | 提供状态、成片地址、实际用量或错误；URL 有有效期。通过第三方接入时，该供应商还可能有自己的底层任务号 |
| 渠道超分服务 | 仅在用户选择渠道派生的增强模型时，由已有链路发起源视频生成 | 既有 MediaKit / OSS 流程处理、存储并交付最终成片。我方继续对外维护同一个任务 |

**三个 ID 要分别保存和使用。** 客户查询键是我方生成的 `task_*`。上游第 4.1 节返回的必填 `id` 是网关后续向该供应商查询的键。经 Kopix 时，还可能返回底层火山任务号 `vo_id`，它是可选字段。以提交响应的 `id` 驱动轮询即可；客户端无需取得 `vo_id` 或渠道密钥。`X-Lighting-Request-Id` 用于一次 HTTP 请求的排障。原生查询结果中的任务 ID 和模型名按我方任务与公开名呈现。基线创建响应会拷贝上游响应后覆盖主 `id`，上游可选扩展字段可能随响应返回；客户端只依赖主 `id` 进行后续操作。[任务标识](../../model/task.go) · [原生响应与插件](../../plugins/local/doubao.js)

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

## 四、模型接入排查

按[渠道别名](../../model/task_model_alias.go)、[定价绑定](../../model/model_pricing_config.go)、[增强能力](../../model/seedance_enhance.go)和[任务列表](../../model/task_plugin_list.go)的顺序核对。只有价格却没有有效渠道绑定时无法调用。公开名与上游名不同时，分别核查下游筛选名和实际出站 ID，避免把列表过滤问题误判为提交失败。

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
- **生成与交付。** [增强工作流](../../service/seedance_enhance.go)处理 720p 原片，目标默认 1080p，可选 2K。基础模型仍走普通视频流程。增强订单对外只返回一个任务 ID。

### 双项计费与使用日志

[任务计费上下文](../../model/task.go)中的 `seedance_billing_version=2` 标识双项计费。原片价格快照也可能存在于旧单，不能用它推断收费版本。切换前受理的订单按原合同结算，不追溯补扣。

| 环节 | 数据与约束 |
| --- | --- |
| 提交 | 同一渠道分别冻结基础模型和增强模型的价格、倍率和适用折扣。按两阶段估算合计预留，缺少必要价格或预留失败时停止提交。只向上游发起一次原片生成 |
| 计量 | [原片计量](../../model/seedance_dual_charge.go)优先取 `completion_tokens`，仅字段缺失时回退 `total_tokens`。显式零、非法值或越界值均不能代替有效用量。[超分计量](../../service/seedance_dual_settlement.go)使用成功执行记录的毫秒时长、目标分辨率、帧率与参考视频条件 |
| 交付和结算 | 分阶段计算客户实价与适用的代理采购价，分别校验额度上限并求和。客户按合计相对预扣结算一次。缺用量时保留待核，不能用预估补齐。[交付前补预留](../../service/seedance_enhance_reservation.go)失败时保留结果供重试，终局失败未交付则按原资金路径退款 |
| 日志发布 | [发布器](../../model/seedance_usage_publication.go)按已应用的结算凭证生成版本。先核对任务成功、用量已确认、操作键唯一且流水净额等于已确认费用。新版还须核对两项客户实价之和等于任务实扣。条件不满足时不启用合并视图。旧单只做[展示分摊](../../model/seedance_usage_allocation.go)，原片分摊上限为原净额。日志库故障后重投展示数据，不能再次结算 |

[角色化读取](../../model/seedance_usage_query.go)在服务端决定是否拆行。超管可见原片金额与超分金额，后者等于净额减去原片金额。旧单缺少可验证的原片用量或历史价格时，只展示净额和拆分待核原因。其他角色只见整单净额。列表、统计和导出须在同一筛选和版本下核对，原片 Token 和请求数均只计一次。见[产品验收](../10-product/核心业务流程.md#seedance-素材视频与超分账单)与[回归命令](../30-engineering/命令清单.md#seedance-素材和超分)。

## 七、接口与账务验收

| 边界 | 验收条件 |
| --- | --- |
| 模型与渠道 | 覆盖完整名、大小写、中间含关键词、短名映射和 `ep-*`。未发布、无关渠道同名、已知图像模型及映射循环不能获得视频绑定 |
| 上游协议 | 用记录型上游核对创建和查询方法、路径、真实模型与 ID。成功、4xx、5xx 和临时查询失败均不能触发跨协议试探 |
| 增强能力 | 两个基础名可独立定价。开关切换及重复刷新后各至多一个派生名。缺少增强价时管理员可编辑、用户不可调用 |
| 任务与账务 | 预留失败时上游收到零次请求。重复查询不重复生成或结算。[后台轮询](../../service/task_polling.go)须隔离不同渠道返回的同号任务及退款 |
| 素材 | 并发首传和重启后每渠道只认领一个组。不能越权操作素材或自选组。上游 HTTP 200 带业务错误时不能标记成功 |

上线前盘点旧渠道 `openai_video` 配置、在途任务、人工 `-enhance` 名称和价格冲突。保留既有任务执行快照、上下游 ID 和预扣记录。迁移与回退见[运维手册](../40-operations/运维手册.md#seedance-素材与超分发布)。

### 已执行的验证与供应商联调边界

| 验证 | 环境与结果 |
| --- | --- |
| 素材归属、并发操作与迁移 | 在 SQLite 3.50.4、MySQL 8.0.44、PostgreSQL 18.4 运行 `go test ./model -run '^TestSeedanceAssetLibraryAndOwnership$' -count=1 -v`。每种引擎都执行了两次新库启动，以及从提交 `bae261e69` 建库后连续两次升级，检查旧数据和唯一索引。仓库无发布标签，取改动前 HEAD 作为升级基线。 |
| 海外模型与渠道超分 | 同一三库矩阵运行 `go test ./controller -run '^TestSeedanceEnhanceModelLifecycleDatabaseMatrix$' -count=1 -v`，覆盖缓存开启和关闭、短名映射、自动派生与独立定价。 |
| 素材 API 与实际视频提交 | `go test ./router -run '^TestSeedanceA' -count=1 -v` 运行 `TestSeedanceAssetAPIAndVideoReferences` 和 `TestSeedanceArkOwnedAssetSubmission`。本人引用由本地 TLS 上游受理一次。非法引用在预扣前拒绝，客户端按请求语言取得错误说明。 |
| 跨渠道同号任务的轮询与退款 | 在隔离的测试库中分别设置 `TEST_TASK_DB_DIALECT` 为 `sqlite`、`mysql`、`postgres` 后，运行 `go test ./service -run '^TestRunTaskPollingOnceIsolatesEqualProviderIDs$' -count=1 -v`。两条渠道返回相同上游任务号时，各自的任务状态和退款独立。 |

素材接口采用允许字段列表，按用户和令牌共同校验归属。安全检查参考 OWASP ASVS 5.0.0 及对象级授权指引。[OWASP ASVS](https://owasp.org/www-project-application-security-verification-standard/) · [对象级授权指引](https://cheatsheetseries.owasp.org/cheatsheets/Insecure_Direct_Object_Reference_Prevention_Cheat_Sheet.html)

真实供应商账户仍需确认模型 ID、素材权限和删除已不存在素材时的业务错误码。如果上游已受理但连 ID 都未返回，需由平台按上游记录核对。
