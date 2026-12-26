---
status: historical
source-status: active
owner: Dev Team
archived-at: 2026-12-27
source-path: docs/80-dev/2026-12-26-Lighting对外HTTP头命名调整实施方案.md
source-revision: 4ca4f3afed05f432d244e50b267e24fccc1fc593
source-sha256: 67c862c993a7beccdfbb83d7ceef16a5caf4364d3deeeed4ad467f7231e6a01c
superseded-by: docs/20-architecture/架构概览.md
verified-targets:
  - path: docs/20-architecture/架构概览.md
    section: "首次选渠与请求追踪"
    sha256: 9135eef9bd64b028313f0f68e6775b723579824afae35524d87abd7a702a5449
  - path: docs/40-operations/客户API接入指南.md
    section: "9.4 请求、任务和交付状态"
    sha256: 6beb150fd23a2254753d5b4c34578734cece783e1e33d87f51a0164e0899dc75
  - path: docs/40-operations/运维手册.md
    section: "渠道亲和与请求编号排查"
    sha256: dac80a610ed8128a5a023f4461abb8df91fd76abab0bede3ddab781f84e56257
  - path: docs/30-engineering/命令清单.md
    section: "网关调用与版本回归"
    sha256: a966b50d31b79f5e0276f1492509864d0d2cb0dc371d01cb2ad545bf46bb508b
  - path: docs/50-planning/路线图.md
    section: "网关调用与发布验收"
    sha256: a2e0f22eeafcf4cfbc7e411d92e35909db097b89d3dd02213de0ee6b85a33588
archive-evidence: 按指定范围归档。TestRelayRetryUpstreamRequestID 和 TestGetOpenAIVideoRouteContinuesLegacySubmission 本地通过，代理与回滚待验收。
---

# Lighting 对外 HTTP 头命名调整实施方案

## 问题与目标

**输出统一、输入兼容、内部不变。** 网关主动返回的五个响应头统一使用 `X-Lighting-*`，发往上游模型供应商的默认应用标识更新为 `lighting`。两项在同一版本直接切换。切换前取得的请求编号仍可按原条件查日志，尚未完成的视频任务仍可凭原任务 ID 续查。

**查询接口无需为旧响应头增加别名。** 已核对的接口按编号值查询，均未使用五个旧响应头名称作为查询条件。保留已有参数、路径、权限和数据即可兼容历史编号。

| 通信方向 | 本次处理 |
| --- | --- |
| 下游客户 → 网关 | 继续接受原查询参数和路径编号，不要求客户回传任何新旧响应头 |
| 网关 → 上游供应商 | 更新现有供应商请求中的默认应用名称和来源网址，保留字段名及渠道覆盖规则 |
| 上游供应商 → 网关 | 保留编号候选字段及优先级，修复空值覆盖有效上游编号的问题。对外过滤和透传规则不变 |
| 网关 → 下游客户 | 仅更名网关自身写入的五个响应头，保留字段值、出现条件与写入时机 |

网关直接使用新名称，不双写旧名称，不增加兼容开关、客户分组或迁移阶段。项目名称、作者、版权、许可证和代码归属保持原样。

## 当前实际情况

基线为仓库 `ccaa4b343`。已核对路由、控制器、模型查询条件和控制台传参，并运行本地定向测试。尚未核验线上渠道配置或代理规则。

### 查询入口与旧 Key 核实结果

这里的旧 Key 指旧响应头的字段名。客户保存的编号值、API Key 凭据和 HTTP 字段名各有用途。以下查询均沿用现有凭据、数据可见范围和有效期。

| 查询场景 | 现有入口与实际输入 | 核实依据及处理结论 |
| --- | --- | --- |
| 个人使用日志 | `GET /api/log/self?request_id=A`、启用游标时的 `GET /api/log/self/page?request_id=A` | [路由](../../router/api-router.go#L423)、[筛选参数](../../controller/log.go#L19)和[查询条件](../../model/log.go#L518)均按编号值筛选。旧头中取得的 A 原样可用，仍受日志保留期、查询时间范围和用户权限限制 |
| 管理日志与导出 | `/api/log/`、`/api/log/page`、`/api/log/export`、`/api/log/self/export` | 沿用[日志筛选](../../controller/log.go#L30)。`request_id` 与 `upstream_request_id` 独立，不互相回退。[控制台](../../web/src/features/usage-logs/lib/utils.ts#L215)使用同名参数 |
| 按 API Key 查询日志 | `GET /api/log/token` | [GetLogByKey](../../controller/log.go#L238)按已认证的 `token_id` 查询。此处 Key 指调用凭据，与响应头命名无关 |
| 视频状态与内容 | `GET /v1/videos/:task_id`、`GET /v1/video/generations/:task_id`、`GET /v1/videos/:task_id/content` | [视频协议](../../pluginkit/routing.go#L101)、[旧版路由](../../router/video-router.go#L30)、[状态查询](../../relay/relay_task.go#L532)和[内容读取](../../controller/video_proxy.go#L65)沿用公开任务 ID。[普通查询](../../model/task.go#L491)按用户和任务 ID 匹配 |
| 原生任务、通用任务与控制台任务列表 | 原生协议指定的任务 ID、`GET /v1/tasks/:key`、`GET /api/task/self?task_id=T` | [原生查询](../../middleware/task_plugin.go#L1508)按用户、平台和任务 ID 查询。[通用读取路由](../../router/task-router.go#L22)的 [`:key`](../../controller/task.go#L41) 就是任务 ID。[任务列表](../../controller/task.go#L443)读取 `task_id` |
| 后台 Responses 任务 | `GET /v1/responses/:response_id` | [任务协议查询](../../controller/plugin_protocol.go#L960)使用原 `resp_…` 编号按既有规则定位任务，继续沿用原协议查询 |

例如，旧响应里 `X-Oneapi-Request-Id` 的值为 A，切换后仍传 `request_id=A`。把 `X-Oneapi-Request-Id=A` 或 `X-Lighting-Request-Id=A` 当作查询参数不会触发该筛选，不能以 HTTP 200 作为命中证据。验收时应检查实际返回记录。只在本地按旧头名读取新响应的程序仍会读到空值，服务端查询兼容不改变这一点。

### 下游响应头与内部编号共用常量

[全局中间件](../../main.go#L236)设置请求编号和版本。[请求编号中间件](../../middleware/request-id.go#L10)用 [common.RequestIdKey](../../common/constants.go#L197) 同时写入 Gin、Go Context 和 HTTP 响应。该常量还用于识别供应商返回的请求编号。若直接改动常量，内部取值和上游识别也会变化。

[Chat 和 Completions](../../router/relay-router.go)通过[结算收据](../../controller/chat_relay_receipt.go)保证成功响应前完成结算。合并项目主线后，每次入口请求有独立编号，旧版回放与尝试编号已停用。任务倍率由[提交响应](../../controller/relay.go#L970)写入，两个任务状态头则由[原生查询](../../middleware/task_plugin.go#L1565)和[列表](../../middleware/task_plugin_lifecycle.go#L159)共用的逻辑写入。

### 上游请求与响应分别处理

[OpenRouter 适配器](../../relay/channel/openai/adaptor.go#L242)在对应请求头为空时设置应用名称和网址。普通请求随后应用[渠道请求头覆盖](../../relay/channel/api_request.go#L389)。当前核对到的模型供应商默认标识集中在这两个字段。

[通用上游响应复制](../../service/http.go#L31)排除 `Content-Length` 和 `X-Oneapi-Request-Id`，后者单独采集到上游编号上下文。[渠道账单采集](../../service/channel_bill_transport.go#L60)依次识别 `X-Oneapi-Request-Id`、`X-Request-ID` 和 `X-Amzn-RequestId`。改名前，若第一个字段为空，传输层可选中后续字段的有效编号，响应复制时却可能再次写入空值，造成消费日志缺失上游编号。该缺陷单独修复。

**既有透传行为的影响。** 本地验证中，供应商返回的 `X-Lighting-Request-Id` 和 `X-Lighting-Media-Delivery` 均能通过通用复制路径到达下游。该路径使用 `Set`，更名后供应商同名值可能覆盖网关先写入的值，其他允许透传的旧名也可能出现在最终响应中。本次验收区分网关主动写入和供应商透传，不新增过滤、改写或回填逻辑。

## 优化方案

### 一、网关返回下游客户的五个响应头

| 现有名称 | 目标名称 | 取值与出现条件 |
| --- | --- | --- |
| `X-Oneapi-Request-Id` | `X-Lighting-Request-Id` | 每次入口请求由网关独立生成 |
| `X-Oneapi-Attempt-Id` | 已停用 | 同键请求也独立执行，网关不写入尝试编号 |
| `X-New-Api-Version` | `X-Lighting-Version` | 全局版本中间件返回的 `common.Version` |
| `X-New-Api-Other-Ratios` | `X-Lighting-Other-Ratios` | 任务提交响应中的 JSON 对象，例如 `{"seconds":5}`。空倍率为 `{}`，已写出的原生流不补发 |
| `X-NewAPI-Usage-Reconciliation` | `X-Lighting-Usage-Reconciliation` | 原生任务查询或列表中有可取回任务仍待核对用量时返回 `pending` |
| `X-NewAPI-Media-Delivery` | `X-Lighting-Media-Delivery` | 原生任务查询或列表中有可取回任务的交付状态为 `unavailable` 时返回该值 |

两个任务状态头可同时出现。列表中不同任务可以分别触发两个信号。已丢弃的结果继续跳过，没有信号时不补写默认状态。

在独立文件中集中定义五个下游响应头名称。原代码只改写出时使用的字段名，保留 `common.RequestIdKey`、`common.UpstreamRequestIdKey` 和所有内部读写。无需在运行时维护新旧名称映射。

| 写入位置 | 实施要求 |
| --- | --- |
| [全局请求编号](../../middleware/request-id.go#L16)、[版本](../../middleware/cors.go#L20) | 仅切换 HTTP 输出名称，保留编号生成、上下文赋值、版本值及 CORS 设置 |
| [结算收据](../../controller/chat_relay_receipt.go) | 保留主线的逐次结算和流式终止条件，沿用本次请求编号 |
| [任务倍率](../../controller/relay.go#L982) | 使用现有 JSON 序列化结果，原生流已写出时仍提前返回 |
| [任务交付](../../middleware/task_plugin_delivery.go#L11) | 只更换两个字段名，保留任务筛选、列表判断和原生响应正文 |

### 二、网关发往上游供应商的请求头

本次同步更新 OpenRouter 请求的两个默认值。应用名使用小写 `lighting`，来源网址采用[客户 API 接入指南列出的平台入口](../40-operations/客户API接入指南.md#L15)，使用 HTTPS 根地址。

| 供应商请求头 | 现有默认值 | 目标默认值 | 写入位置 |
| --- | --- | --- | --- |
| `X-OpenRouter-Title` | `New API` | `lighting` | [应用名称](../../relay/channel/openai/adaptor.go#L246) |
| `HTTP-Referer` | `https://www.newapi.ai` | `https://lightingtheword.com` | [应用来源](../../relay/channel/openai/adaptor.go#L243) |

- 沿用 OpenRouter 渠道判断和逐字段缺省判断。已指定的字段保留原值，缺少的另一项使用新默认值。显式渠道覆盖继续按原有顺序生效。
- 其他供应商沿用各自协议，不统一注入 OpenRouter 字段或通用 `User-Agent`。保留请求 URL、认证、签名、请求正文、重试和流式协商。
- [GitHub 版本查询](../../service/codex_models.go#L65)、[Bark 和 Gotify 通知](../../service/user_notify.go#L158)属于辅助服务，本次不改。[全局参数覆盖插件](../../plugins/tasks/param-override/plugin.js#L20)中的 `X-Request-Source` 仅为示例，不批量改写插件或已保存的渠道配置。

### 三、切换时在途视频任务的续查

重点覆盖下游客户在切换前已提交、切换后仍在轮询的视频任务。以 OpenAI 视频接口为例，T 表示公开任务 ID，A、B、C 分别表示三次 HTTP 请求的编号。

| 时点 | 下游操作 | 应观察到的结果 |
| --- | --- | --- |
| 切换前 | 调用 `POST /v1/videos`，保存响应正文中的 `id=T` 和响应头 `X-Oneapi-Request-Id` 中的 A | [创建回执](../../controller/relay.go#L1014)中的 [`id`](../../model/task.go#L702) 为公开任务 ID。无需从响应头推导任务 ID |
| 切换后，任务仍在执行 | 按原调用方式请求 `GET /v1/videos/T`，无须回传 A | 返回同一任务 T 的状态和进度，本次查询的 `X-Lighting-Request-Id` 为 B。B 用于追踪本次查询，后续仍凭 T 轮询 |
| 任务完成 | 任务支持内容下载时请求 `GET /v1/videos/T/content` | 在原授权和媒体有效期内按既有规则读取内容，下载请求有自己的编号 C。任务失败或内容不可用时保持原错误语义 |
| 追查提交记录 | 在原权限和时间范围内以 `request_id=A` 查已有日志 | 命中原来归属 A 的记录。B、C 不覆盖 A，不要求每次轮询和下载都生成消费日志 |

切换本身不触发重新提交、重建任务或重新扣费。保留原有后台轮询、用量核对和结算。若只有 A 而未保存 T，不新增以请求编号代替任务 ID 的查询路径。

两个任务状态头仍只由原来调用[交付状态逻辑](../../middleware/task_plugin_delivery.go#L11)的原生查询或列表按条件输出。[原生任务分派](../../router/plugin-router.go#L480)可能接管部分视频查询。普通视频轮询继续看响应正文，不能要求每次轮询都返回这两个头，也不能据其缺省断言结算或交付成功。切换时间不参与状态判断。

### 四、上游请求编号空值修复与业务边界

**上游编号独立修复。** 仅调整内部日志和渠道请求记录选取编号的方式。网关自己的 `request_id`、对外响应头过滤和透传顺序保持不变。

1. [传输层](../../service/channel_bill_transport.go#L60)按 `X-Oneapi-Request-Id` → `X-Request-ID` → `X-Amzn-RequestId` 顺序查找。每个字段按接收顺序[选择首个有效值](../../service/upstream_request_id.go#L6)，该字段没有有效值时才进入下一项。继续沿用[原校验](../../common/upstream_request_id.go#L7)，跳过空串、超过 128 字节及无效 UTF-8 的值，不新增 Lighting 候选项。
2. [响应复制](../../service/http.go#L31)仍拦截 `X-Oneapi-Request-Id`，仅在该字段有有效编号时写入上游编号上下文。空值或无效值不会清掉当前请求从标准头或 Amazon 头取得的编号。[OpenAI 音频](../../relay/channel/openai/audio.go#L32)和 [MiniMax 语音](../../relay/channel/minimax/tts.go#L188)沿用同一过滤函数。
3. [每次渠道尝试开始](../../service/channel_select.go#L440)时，仅将当前请求上下文中的 `common.UpstreamRequestIdKey` 置空。普通请求、任务提交和 Responses WebSocket 重新选择渠道均经过此处。[Claude 同渠道恢复重试](../../relay/claude_recovery.go#L334)单独开始一次尝试，也在开始时清空该值。这样即使构造请求时失败，当前错误日志也不会沿用上一次的供应商编号。
4. [HTTP 传输层](../../service/channel_bill_transport.go#L40)仍按本次响应写入编号，无响应或无有效编号时写入空值。渠道选择、重试次数、SDK 内部重试和计费逻辑不变。各次尝试共享本次入口的网关编号，已写入的日志不变，历史记录不回填。

不调整 API 路径、HTTP 状态码、错误类型、响应正文、鉴权、Cookie、JWT、幂等键、计费与退款、数据库、Redis、插件执行逻辑和前端界面。不新增环境变量或系统配置。

**内部关联必须单独验收。** 对本来就会写消费日志的普通请求，核对响应编号、Gin 和 Go Context 中的编号及[消费日志](../../model/log.go#L365)的 `request_id`。同一请求的上游编号仍独立记录。相同幂等键的多次入口请求分别核对，失败归档沿用[原归档编号入口](../../controller/failure_report.go#L23)。异步任务的[退款](../../service/task_billing.go#L230)和[重新计费](../../service/task_billing.go#L315)保留各自的业务编号，不把它们改成提交或轮询请求编号。

### 五、同步仓库内的调用示例、工具与测试

- 更新[客户 API 接入指南](../40-operations/客户API接入指南.md#L249)中的上线建议、故障排查字段，以及[任务插件 API v1](../../pluginkit/v1.md#L943)中的两个状态头名称。
- [全链路压测脚本](../../scripts/log-read-benchmark/full_chain.go#L89)从新下游响应头取请求编号，继续按原逻辑核对日志。
- 扩展[独立结算](../../router/chat_relay_receipt_test.go#L80)、[任务提交](../../controller/relay_task_plugin_test.go#L78)、[任务交付](../../middleware/task_plugin_lifecycle_test.go#L201)及[渠道请求头覆盖](../../relay/channel/api_request_test.go#L28)相关测试。复核[插件路由](../../router/plugin_router_test.go)、[视频路由](../../router/video_router_test.go)、[插件配置审计](../../router/task_plugin_options_router_test.go)和[分发失败](../../middleware/distributor_test.go)中读取 HTTP 头的断言。保留内部上下文断言，至少一组对外测试按约定字符串读取字段。

### 六、回归与验收

使用可控的模拟供应商，分别记录网关实际发出的上游请求头和返回下游的响应头。先用无同名头的供应商响应验证五项更名，再单独用冲突样本验证既有透传行为。HTTP 字段名按大小写不敏感比较，应用名称的值按小写精确比较。

| 场景 | 通过标准 |
| --- | --- |
| 历史编号与新编号查日志 | 准备切换前、切换后和其他用户的对照记录。使用原 `request_id` 参数分别查询，核对编号、记录内容与权限范围，排除筛选条件被忽略而返回整页数据的情况 |
| 跨版本视频任务 | 用旧版提交并保留一条未完成任务，切换到新版并复用原隔离库。按第三节执行 T 的续查和内容读取，确认同一任务、一次提交、无切换导致的重复扣费。另测旧版视频路由和原生任务查询 |
| 内部日志关联 | 普通请求与对应消费记录编号一致，历史记录未改写。失败归档使用本次请求编号。上游编号未与本地编号混用 |
| 普通请求、401、403、429、500 和 SSE | 原有编号和版本的出现条件不变。无供应商同名干扰时，只出现对应新名，旧名缺省。状态码、正文、首帧时机、终止帧和 `Retry-After` 保持基线行为 |
| 相同幂等键 | 分别发送相同内容和不同内容，验证各次入口请求独立分配编号、执行、记录与结算，且不向供应商转发客户端幂等键 |
| 任务提交 | 有倍率、空倍率、原生流三种场景分别核对 JSON 值、`{}` 和字段缺省 |
| 任务查询和列表 | 验证仅待核对、仅不可交付、两者同时、不同任务分别触发、正常任务和已丢弃结果。原生正文与任务状态不变 |
| OpenRouter 默认请求 | 模拟供应商收到 `X-OpenRouter-Title: lighting` 和 `HTTP-Referer: https://lightingtheword.com`，普通和流式请求均覆盖 |
| 已有值、渠道覆盖及其他供应商 | 分别指定单个字段和两个字段，验证仅缺省项使用新值、渠道覆盖优先。其他渠道未新增这两个字段 |
| 上游响应处理 | 对旧编号头、标准编号头、仅 Lighting 头、同名冲突、重试后无编号分别核对。补测重复值、空值和无效值。渠道记录与消费日志按第四节选取编号，通用复制、音频和语音的对外透传行为保持不变 |

同一入口请求内部的渠道重试仍沿用原请求编号，按主线规则结算。客户再次提交属于新请求，即使复用相同的 `Idempotency-Key`，也可能产生新的费用。

**改名前的基线验证。** 本地通过 7 个定向测试，覆盖[个人日志按编号筛选及用户隔离](../../controller/log_export_test.go#L251)的 SQLite 子用例、[视频创建回执](../../controller/relay_task_plugin_test.go#L162)、[视频查询与内容读取](../../router/video_router_test.go#L403)、[原生视频分派](../../router/video_router_test.go#L631)、[通用任务读取](../../controller/task_generic_test.go#L68)、[任务状态头](../../middleware/task_plugin_lifecycle_test.go#L201)和[幂等收据](../../router/chat_relay_receipt_test.go#L80)。跨版本验证及补充回归结果见[本地实施与回归记录](#本地实施与回归记录)。

在仓库根目录依次运行原三项评审补测、上游编号专项测试、渠道重试专项测试、定向回归和九个包的完整回归。命令在子 Shell 中清除外部测试库配置，收据测试使用隔离测试库，要求见[命令清单](../30-engineering/命令清单.md#使用日志和写入保护)。

```bash
(
  unset TEST_VIDEO_SQL_DSN RELAY_RECEIPT_TEST_DSN RELAY_RECEIPT_TEST_SQLITE RELAY_RECEIPT_TEST_UPGRADE
  go test -mod=readonly ./router ./middleware -run '^(TestGetOpenAIVideoRouteContinuesLegacySubmission|TestLightingOpenRouterHeaders|TestTaskDeliveryGapDoesNotAlterModelArkBody)$' -count=3 -v
  go test -mod=readonly ./service ./router -run '^(TestRelayLogsUpstreamRequestIDFallback|TestChannelBillHTTPDispatchRecordsObservedAttempts)$' -count=3 -v
  go test -mod=readonly ./router ./controller ./relay -run '^(TestRelayRetryUpstreamRequestID|TestChannelAffinityTaskRetry|TestClaudeRecoveryRetryUpstreamRequestID)$' -count=3 -v
  go test -mod=readonly ./router ./controller ./middleware ./service ./relay -run '^(TestRelayRetryUpstreamRequestID|TestClaudeRecovery.*|TestResponsesWebSocketReusesConnectionAndSettlesEachRequest|TestRelayTaskSubmitRetryRepricesAndReservesBeforeUpstream|TestRelayKeepAliveAcrossUpstreamRetries|TestChannelAffinityRetryPriorities|TestChannelAffinityTaskRetry|TestShouldRetryHonorsPinRetryMode|TestShouldRetryTaskRelayHonorsPinRetryMode|TestLightingOpenRouterHeaders|TestRelayLogsUpstreamRequestIDFallback|TestChatRelayReceipt|TestTextRelayIndependentRequests|TestFailureReportRecordsRecoveryResponse|TestGetOpenAIVideoRoute.*|TestPresentTaskSubmission.*|TestTaskDeliveryGapDoesNotAlterModelArkBody|TestChannelBillHTTPDispatchRecordsObservedAttempts|TestGetTaskDoesNotProjectArtifacts)$|^TestPersonalLogCursorDatabaseMatrix$/^sqlite$' -count=1 -v
  go test -mod=readonly ./router ./controller ./middleware ./service ./relay ./relay/helper ./relay/channel ./relay/channel/openai ./relay/channel/minimax -count=1
)
task docs:check
```

### 七、发布与回滚

两项改动随同一版本发布。上线后用隔离样本核对网关实际发出的两项供应商默认值和下游六个字段的出现条件。若发生网关写入遗漏、显式渠道配置被覆盖、上游编号与第四节规则不符或请求编号或结算异常，回滚至上一版网关并复查同组样本。数据库及渠道配置无需回滚。

**完成条件**为验收矩阵通过、仓库工具与接口文档同步、回滚验证有记录。仅保存脱敏的目标字段和测试结果。

### 渠道重试时的上游编号隔离验证

在隔离的 SQLite 测试库和模拟供应商环境中，修复前可复现上一渠道编号被写入下一渠道错误日志。修复后，以下三组专项测试连续执行 3 轮均通过，五个包的 29 项定向回归全部通过。

| 测试入口 | 核对结果 |
| --- | --- |
| [双渠道 HTTP 转发](../../router/provider_plugin_relay_test.go#L407) | A 返回 503 和编号 `A001`。B 在发送前失败时，A 的错误日志保留 `A001`，B 的错误日志编号为空，共用同一网关编号。供应商仅收到 1 次调用，用户和令牌额度均未减少。B 成功时，分别验证返回 `B001` 和未返回编号两种情况，均只产生 1 条消费记录，扣费与日志一致 |
| [任务重试](../../controller/channel_pin_retry_test.go#L545) | 模拟前一次提交留下编号。切换渠道和锁定原渠道两种重试均以空编号进入下一次提交，尝试顺序分别保持为 10 → 20 和 10 → 10 |
| [Claude 同渠道恢复](../../relay/claude_recovery_test.go#L285) | 模拟第一次响应被拒绝并带有编号，恢复请求发送前失败时不沿用该编号 |

**整包回归。** 九个相关包均已通过，包含一次整包复跑。工作区的流式超时配置更新后，重新执行九个包的完整测试，未排除用例。八个包通过，`controller` 仅[组织发票测试](../../controller/organization_e2e_test.go#L1102)超过了[5 秒等待时限](../../controller/organization_e2e_test.go#L417)。通过 Go overlay 临时还原两处编号清理后，该用例单独运行通过，保留修复单独运行也通过。随后使用相同的隔离环境执行 `go test -mod=readonly ./controller -count=1 -v`，整包通过。未调整发票逻辑或测试时限。

### 合并 main 前的本地实施与回归记录

六个响应头已集中定义在 [common/lighting_headers.go](../../common/lighting_headers.go)。OpenRouter 的两个默认值、客户接入指南、插件契约和全链路压测脚本已同步。网关、压测工具和独立 pluginkit 构建均通过，`task docs:check` 通过。

**首次跨版本实测通过。** 使用临时 Go 测试和模拟供应商，旧版通过 `POST /v1/videos` 提交一次，保存 `NOT_START` 状态的 SQLite 快照。新版打开该快照，用原任务 ID 查询到 `queued`，旧版视频路径和通用任务路径均返回同一任务。通过 `/api/log/self?request_id=A` 查到原消费记录。模拟任务完成后，视频状态为 `completed`，下载内容与样本一致。查询和下载返回新请求头。任务和消费记录各一条，扣费 5000 额度，切换前后余额均为 99995000。新版未再次调用供应商。任务完成由测试夹具写入，验证范围为跨版本读取和交付。

**评审后补充的自动化测试**

前三项测试在更名时各连续执行 3 次，全部通过。上游编号修复后，四个包的 15 项定向回归均通过，覆盖下表场景以及[幂等回放](../../router/chat_relay_receipt_test.go#L80)、失败报文关联、任务提交和用户日志隔离。首次实施时另以临时测试核对过 401、403、429、500 响应及上游同名头透传，这些临时用例未计入本轮结果。

| 测试入口 | 验证内容 |
| --- | --- |
| [跨版本视频续查](../../router/video_router_test.go#L283) | 按旧版请求编号规则提交一次视频，重新打开同一份 SQLite 文件，使用新版中间件按原任务 ID 查询视频、旧版路径及通用任务路径。凭旧请求编号查到原消费记录，无关编号无结果。模拟同一任务完成后，验证 `queued` → `completed` 和内容下载。逐次核对新请求编号互异、旧头缺省，供应商调用、任务和消费记录各一次，首次扣费与日志一致，续查后余额及原消费记录不变 |
| [网关和供应商编号关联](../../router/provider_plugin_relay_test.go#L348) | 通过本地 HTTP 网关和模拟供应商验证普通请求、流式请求、仅覆盖标题、仅覆盖来源、双项覆盖及其他供应商 6 种场景。同一条消费日志的 `request_id` 等于下游 Lighting 编号，`upstream_request_id` 等于供应商返回的编号，两者不同，旧编号头未返回客户 |
| [任务状态响应头](../../middleware/task_plugin_lifecycle_test.go#L201) | 覆盖正常、仅待核对、仅媒体不可交付、单任务同时触发、列表内不同任务分别触发、结果已丢弃 6 种场景。校验两个新头的值、数量和缺省条件，旧头均缺省，处理函数不写入正文 |
| [上游编号选择与重试](../../service/channel_bill_transport_test.go#L75) | 7 个子用例覆盖三个候选头同时有值、空值回退、同名多值、超长值、非法 UTF-8、重试时全空或缺失。核对渠道请求记录、复制前后的上游编号以及旧头过滤 |
| [消费日志中的上游编号](../../router/provider_plugin_relay_test.go#L389) | 模拟供应商返回空的 `X-Oneapi-Request-Id` 及两个不同的有效候选编号。经本地 HTTP 转发后，消费日志的 `upstream_request_id` 等于标准头编号，`request_id` 与下游 Lighting 编号一致，标准头照常透传，旧编号头仍被过滤 |

**上游编号专项回归通过。** 修复前，7 个子用例中有 4 个失败，HTTP 转发测试也复现了消费日志中上游编号为空的问题。修复后，两组专项测试连续执行 3 轮，全部通过。

视频自动化测试在同一测试进程中模拟旧版编号契约和轮询完成，复用实际提交、持久化、查询和下载逻辑。首次跨版本实测另行使用改名前后的代码，两个测试均未调用真实供应商。

**完整回归仍有两处基线失败。** 八个包中，`middleware`、`service`、`relay/helper`、`relay/channel`、`relay/channel/openai` 和 `relay/channel/minimax` 通过。`router` 和 `controller` 各有一个子用例失败。使用 `go test -overlay` 临时恢复本次修复前的 `service/http.go` 和 `service/channel_bill_transport.go`，排除新增的 `service/upstream_request_id.go`，保留 Lighting 更名，单独复跑以下两个子用例，均复现相同失败。

- [视频模型提交到图片路由](../../router/video_router_test.go#L228)在网关被拒绝，测试预期请求到达供应商。
- [代理商配置持久化失败](../../controller/user_manage_test.go#L1255)返回 500 和 `RESELLER_INTERNAL_ERROR`，测试预期 503 和 `RESELLER_PERSISTENCE_UNAVAILABLE`。

本轮未发现上游编号修复引入的新失败。`gofmt`、变更文件空白检查和 `task docs:check` 均通过。发布及回滚验证待执行。
