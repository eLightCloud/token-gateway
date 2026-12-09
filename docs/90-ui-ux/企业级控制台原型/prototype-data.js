window.prototypeData = (() => {
  const routes = [
    { id: "overview", title: "运行总览", group: "工作台", icon: "grid", description: "平台核心指标与运行状态" },
    { id: "playground", title: "Playground", group: "工作台", icon: "play", description: "验证模型接入与请求参数" },
    { id: "keys", title: "API 密钥", group: "API 服务", icon: "key", description: "管理密钥、额度、模型和 IP 限制" },
    { id: "models", title: "模型与定价", group: "API 服务", icon: "box", description: "模型元数据、供应商与部署管理" },
    { id: "channels", title: "渠道与请求策略", group: "API 服务", icon: "server", description: "上游渠道、健康检查与请求处理" },
    { id: "analytics", title: "调用分析", group: "观测与分析", icon: "chart", description: "模型、链路与用户调用分析" },
    { id: "logs", title: "使用日志", group: "观测与分析", icon: "logs", description: "通用、绘图与任务请求记录" },
    { id: "audit", title: "审计日志", group: "观测与分析", icon: "shield", description: "追踪管理操作与访问行为" },
    { id: "organizations", title: "组织管理", group: "组织与账务", icon: "building", description: "组织、成员、账单与优惠管理" },
    { id: "organization-detail", title: "组织详情", group: "组织与账务", icon: "building", description: "星澜科技" },
    { id: "usage", title: "我的组织用量", group: "组织与账务", icon: "chart", description: "星澜科技的组织用量快照" },
    { id: "invoice", title: "我的组织账单", group: "组织与账务", icon: "receipt", description: "已确认消费与账单快照" },
    { id: "reconciliation", title: "客户对账", group: "组织与账务", icon: "receipt", description: "客户账单、渠道记录与交易明细" },
    { id: "wallet", title: "个人钱包", group: "组织与账务", icon: "wallet", description: "余额、充值、订阅与交易记录" },
    { id: "users", title: "用户与权限", group: "平台治理", icon: "users", description: "平台账号与管理员权限" },
    { id: "resellers", title: "代理商管理", group: "平台治理", icon: "building", description: "代理商、客户与采购关系" },
    { id: "plugins", title: "任务插件", group: "平台治理", icon: "puzzle", description: "插件安装、启停与节点同步" },
    { id: "settings", title: "系统设置", group: "平台治理", icon: "settings", description: "站点、认证、计费、模型与安全配置" },
    { id: "quickstart", title: "首请求指南", group: "帮助", icon: "book", description: "创建密钥、准备额度并发送首个请求" }
  ];

  const periods = {
    day: {
      label: "近 24 小时", unit: "按小时汇总", success: 99.92, latency: 842, cost: 9284.60,
      previous: { requests: 105322, success: 99.86, latency: 891, cost: 8562.30 },
      labels: ["11:00", "12:00", "13:00", "14:00", "15:00", "16:00", "17:00", "18:00", "19:00", "20:00", "21:00", "22:00", "23:00", "00:00", "01:00", "02:00", "03:00", "04:00", "05:00", "06:00", "07:00", "08:00", "09:00", "10:00"],
      values: [4120, 4450, 3980, 5320, 5770, 5480, 6300, 6980, 6520, 7210, 6455, 5760, 5230, 4150, 3340, 3072, 2710, 2420, 2780, 3650, 4800, 6260, 7025, 7660],
      tickIndexes: [0, 4, 8, 12, 16, 20, 23]
    },
    week: {
      label: "近 7 天", unit: "按日汇总", success: 99.89, latency: 876, cost: 62584.20,
      previous: { requests: 685300, success: 99.84, latency: 904, cost: 60120.40 },
      labels: ["12-03", "12-04", "12-05", "12-06", "12-07", "12-08", "12-09"],
      values: [107840, 115308, 102849, 96272, 131480, 126298, 43532], tickIndexes: [0, 1, 2, 3, 4, 5, 6]
    },
    month: {
      label: "近 30 天", unit: "按日汇总", success: 99.87, latency: 884, cost: 268420.80,
      previous: { requests: 2846300, success: 99.81, latency: 918, cost: 251860.50 },
      labels: ["11-10", "11-11", "11-12", "11-13", "11-14", "11-15", "11-16", "11-17", "11-18", "11-19", "11-20", "11-21", "11-22", "11-23", "11-24", "11-25", "11-26", "11-27", "11-28", "11-29", "11-30", "12-01", "12-02", "12-03", "12-04", "12-05", "12-06", "12-07", "12-08", "12-09"],
      values: [90120, 94300, 88420, 101320, 108400, 98260, 76240, 81450, 92300, 104620, 110840, 106230, 84920, 79240, 96420, 112480, 118240, 109860, 89420, 82680, 102849, 96272, 107840, 115308, 131480, 126298, 118640, 109420, 126298, 43532],
      tickIndexes: [0, 5, 10, 15, 20, 25, 29]
    }
  };

  const keys = [
    { id: 1, name: "生产环境 · 主服务", prefix: "sk-lgt-prod••••••••8f2a", group: "企业客户", models: "全部模型", quota: "¥ 8,420.50 / 无限", expiry: "2027-12-31", lastUsed: "2026-12-09 10:24:18", status: "active", created: "2026-08-14", ip: "10.24.0.0/16" },
    { id: 2, name: "客服应用 · 线上", prefix: "sk-lgt-chat••••••••c91d", group: "默认分组", models: "gpt-4.1-mini 等 3 个", quota: "¥ 326.80 / ¥ 2,000", expiry: "2027-06-30", lastUsed: "2026-12-09 10:23:42", status: "active", created: "2026-09-02", ip: "未限制" },
    { id: 3, name: "数据分析 · 批处理", prefix: "sk-lgt-data••••••••20be", group: "企业客户", models: "claude-sonnet-4-5", quota: "¥ 1,208.40 / ¥ 5,000", expiry: "2027-03-31", lastUsed: "2026-12-09 09:58:03", status: "active", created: "2026-10-21", ip: "172.20.8.0/24" },
    { id: 4, name: "研发联调 · 临时", prefix: "sk-lgt-dev••••••••77aa", group: "默认分组", models: "gemini-2.5-flash", quota: "¥ 18.20 / ¥ 100", expiry: "2026-12-15", lastUsed: "2026-12-08 17:42:11", status: "active", created: "2026-12-01", ip: "未限制" },
    { id: 5, name: "旧版内容服务", prefix: "sk-lgt-old••••••••e34f", group: "默认分组", models: "全部模型", quota: "¥ 0.00 / ¥ 500", expiry: "永不过期", lastUsed: "2026-11-28 14:09:36", status: "disabled", created: "2026-05-19", ip: "未限制" }
  ];

  const models = [
    { id: "gpt-4.1", vendor: "OpenAI", type: "文本", endpoints: "/v1/chat/completions · /v1/responses", input: 14.40, output: 57.60, channels: 4, status: "active", context: "1M tokens", capabilities: "流式、函数调用、结构化输出", description: "面向企业复杂推理、代码与工具调用的通用模型。" },
    { id: "gpt-4.1-mini", vendor: "OpenAI", type: "文本", endpoints: "/v1/chat/completions · /v1/responses", input: 2.88, output: 11.52, channels: 3, status: "active", context: "1M tokens", capabilities: "流式、函数调用、结构化输出", description: "兼顾成本与响应速度的高频业务模型。" },
    { id: "claude-sonnet-4-5", vendor: "Anthropic", type: "文本", endpoints: "/v1/chat/completions · /v1/messages", input: 21.60, output: 108.00, channels: 3, status: "active", context: "200K tokens", capabilities: "流式、工具调用、视觉输入", description: "适用于代码、分析与长上下文知识工作。" },
    { id: "gemini-2.5-pro", vendor: "Google AI", type: "多模态", endpoints: "/v1/chat/completions · /v1beta/models", input: 9.00, output: 72.00, channels: 2, status: "degraded", context: "1M tokens", capabilities: "流式、视觉、函数调用", description: "多模态推理与长文档理解模型。" },
    { id: "gemini-2.5-flash", vendor: "Google AI", type: "多模态", endpoints: "/v1/chat/completions · /v1beta/models", input: 2.16, output: 18.00, channels: 2, status: "active", context: "1M tokens", capabilities: "流式、视觉、函数调用", description: "低延迟多模态模型，适合高并发交互。" },
    { id: "deepseek-v3", vendor: "DeepSeek", type: "文本", endpoints: "/v1/chat/completions", input: 2.00, output: 8.00, channels: 3, status: "active", context: "128K tokens", capabilities: "流式、函数调用", description: "通用中文与代码任务模型。" },
    { id: "qwen-max", vendor: "阿里云", type: "文本", endpoints: "/v1/chat/completions", input: 2.40, output: 9.60, channels: 2, status: "active", context: "256K tokens", capabilities: "流式、工具调用", description: "面向中文企业场景的通义千问模型。" },
    { id: "text-embedding-3-large", vendor: "OpenAI", type: "向量", endpoints: "/v1/embeddings", input: 0.94, output: null, channels: 2, status: "active", context: "8K tokens", capabilities: "3072 维向量", description: "用于检索、聚类与语义匹配的向量模型。" },
    { id: "dall-e-3", vendor: "OpenAI", type: "图像", endpoints: "/v1/images/generations", input: null, output: null, channels: 1, status: "active", context: "按次计费", capabilities: "1024×1024、1024×1792", description: "图像生成模型，按尺寸与质量计费。" }
  ];

  const channels = [
    { id: 101, name: "OpenAI · 美西主通道", vendor: "OpenAI", type: "OpenAI", models: 18, priority: 10, weight: 60, success: 99.98, latency: 624, status: "active", region: "美国西部", lastTest: "2026-12-09 10:20", endpoint: "https://api.openai.com" },
    { id: 102, name: "Azure · 日本东部", vendor: "Azure OpenAI", type: "Azure", models: 12, priority: 20, weight: 40, success: 98.72, latency: 1068, status: "degraded", region: "日本东部", lastTest: "2026-12-09 10:18", endpoint: "https://example.openai.azure.com" },
    { id: 103, name: "Anthropic · 企业账户", vendor: "Anthropic", type: "Claude", models: 8, priority: 10, weight: 70, success: 99.96, latency: 718, status: "active", region: "美国", lastTest: "2026-12-09 10:22", endpoint: "https://api.anthropic.com" },
    { id: 104, name: "Google AI · 亚太", vendor: "Google AI", type: "Gemini", models: 10, priority: 10, weight: 50, success: 97.84, latency: 1320, status: "degraded", region: "亚太", lastTest: "2026-12-09 10:15", endpoint: "https://generativelanguage.googleapis.com" },
    { id: 105, name: "DeepSeek · 官方", vendor: "DeepSeek", type: "OpenAI 兼容", models: 4, priority: 10, weight: 100, success: 99.91, latency: 806, region: "中国", status: "active", lastTest: "2026-12-09 10:21", endpoint: "https://api.deepseek.com" },
    { id: 106, name: "阿里云百炼 · 主账户", vendor: "阿里云", type: "OpenAI 兼容", models: 16, priority: 20, weight: 100, success: 99.94, latency: 542, status: "active", region: "中国华东", lastTest: "2026-12-09 10:19", endpoint: "https://dashscope.aliyuncs.com" }
  ];

  const logs = [
    { id: "req_7c92a1f8d2", time: "2026-12-09 10:24:31", user: "zhang.wei", token: "生产环境 · 主服务", model: "gpt-4.1", channel: "Azure · 日本东部", prompt: 2840, completion: 0, cost: 0.00, latency: 30002, status: 504, result: "上游超时", type: "common", ip: "10.24.18.42", note: "上游在 30 秒超时窗口内未返回响应。网关未产生消费扣费。" },
    { id: "req_6d31bc9a04", time: "2026-12-09 10:23:12", user: "li.na", token: "研发联调 · 临时", model: "gemini-2.5-pro", channel: "Google AI · 亚太", prompt: 1640, completion: 0, cost: 0.00, latency: 283, status: 429, result: "上游限流", type: "common", ip: "172.20.8.16", note: "请求达到上游渠道速率限制，可检查渠道权重与跨组重试配置。" },
    { id: "req_91ba02e810", time: "2026-12-09 10:22:48", user: "zhang.wei", token: "生产环境 · 主服务", model: "claude-sonnet-4-5", channel: "Anthropic · 企业账户", prompt: 3280, completion: 864, cost: 0.1642, latency: 2184, status: 200, result: "成功", type: "common", ip: "10.24.18.42", note: "请求成功，费用来自请求发生时的历史消费记录。" },
    { id: "req_196eb4cd72", time: "2026-12-09 10:21:07", user: "wang.fang", token: "客服应用 · 线上", model: "gpt-4.1-mini", channel: "Azure · 日本东部", prompt: 920, completion: 0, cost: 0.00, latency: 1469, status: 502, result: "上游错误", type: "common", ip: "10.24.20.11", note: "网关收到上游的无效响应，未向客户端转发不完整内容。" },
    { id: "req_2fe817ca09", time: "2026-12-09 10:20:54", user: "li.na", token: "数据分析 · 批处理", model: "deepseek-v3", channel: "DeepSeek · 官方", prompt: 6480, completion: 1206, cost: 0.0226, latency: 1892, status: 200, result: "成功", type: "common", ip: "172.20.8.16", note: "请求成功。" },
    { id: "task_82c10fd612", time: "2026-12-09 10:18:33", user: "chen.yu", token: "内容生成 · 图片", model: "dall-e-3", channel: "OpenAI · 美西主通道", prompt: 0, completion: 0, cost: 0.2880, latency: 12842, status: 200, result: "任务完成", type: "drawing", ip: "10.24.22.08", note: "图像任务已生成 1 个结果。" },
    { id: "task_118fd09a42", time: "2026-12-09 10:16:20", user: "system", token: "任务插件 · 视频", model: "video-enhance", channel: "任务插件", prompt: 0, completion: 0, cost: 0.00, latency: 0, status: 202, result: "处理中", type: "task", ip: "内部任务", note: "异步任务已受理，当前等待插件节点处理。" },
    { id: "req_42e8a013cd", time: "2026-12-09 10:14:09", user: "wang.fang", token: "客服应用 · 线上", model: "qwen-max", channel: "阿里云百炼 · 主账户", prompt: 1280, completion: 342, cost: 0.0064, latency: 946, status: 200, result: "成功", type: "common", ip: "10.24.20.11", note: "请求成功。" }
  ];

  const auditLogs = [
    { time: "2026-12-09 10:18:42", actor: "root@lighting.local", action: "更新渠道配置", target: "channel/102 · Azure 日本东部", result: "成功", ip: "10.10.2.18", detail: "调整跨组重试策略，未修改上游凭据。" },
    { time: "2026-12-09 09:52:16", actor: "ops@lighting.local", action: "停用 API 密钥", target: "key/5 · 旧版内容服务", result: "成功", ip: "10.10.2.24", detail: "密钥已停用，历史日志和账单记录保持不变。" },
    { time: "2026-12-09 09:30:05", actor: "finance@lighting.local", action: "导出组织账单", target: "organization/ORG-2026-001 · 2026-11", result: "成功", ip: "10.10.3.12", detail: "导出已确认消费 CSV，不包含请求 ID 或提示词内容。" },
    { time: "2026-12-09 09:12:51", actor: "unknown", action: "访问用户权限配置", target: "user/1082", result: "拒绝", ip: "203.0.113.42", detail: "当前账号缺少 user:permission 权限，服务端已拒绝请求。" },
    { time: "2026-12-09 08:46:37", actor: "root@lighting.local", action: "同步任务插件", target: "plugin/video-enhance · 3 个节点", result: "成功", ip: "10.10.2.18", detail: "节点插件版本和配置校验一致。" }
  ];

  const organizations = [
    { id: "ORG-2026-001", name: "星澜科技", members: 5, status: "active", updated: "2026-12-09 09:48", monthCost: 28642.80 },
    { id: "ORG-2026-002", name: "北辰数据", members: 8, status: "active", updated: "2026-12-08 18:20", monthCost: 19420.60 },
    { id: "ORG-2026-003", name: "云帆智能", members: 5, status: "active", updated: "2026-12-08 16:04", monthCost: 8264.20 },
    { id: "ORG-2026-004", name: "远舟实验室", members: 3, status: "suspended", updated: "2026-12-06 11:32", monthCost: 0 }
  ];

  const members = [
    { name: "张伟", account: "zhang.wei", role: "Admin", joined: "2026-01-12", billingStart: "2026-01-12", status: "active", cost: 8642.40 },
    { name: "李娜", account: "li.na", role: "Admin", joined: "2026-01-12", billingStart: "2026-01-12", status: "active", cost: 6420.80 },
    { name: "王芳", account: "wang.fang", role: "Member", joined: "2026-02-08", billingStart: "2026-02-08", status: "active", cost: 4286.20 },
    { name: "陈宇", account: "chen.yu", role: "Member", joined: "2026-03-16", billingStart: "2026-04-01", status: "active", cost: 3260.40 },
    { name: "赵明", account: "zhao.ming", role: "Member", joined: "2026-06-20", billingStart: "2026-06-20", status: "removed", cost: 0 }
  ];

  const users = [
    { id: 1001, name: "平台管理员", account: "root", email: "root@lighting.local", role: "Root", group: "默认分组", status: "active", lastActive: "2026-12-09 10:24", permissions: "全部权限" },
    { id: 1024, name: "运营管理员", account: "ops", email: "ops@lighting.local", role: "Admin", group: "默认分组", status: "active", lastActive: "2026-12-09 10:18", permissions: "渠道、日志、组织（只读）" },
    { id: 1042, name: "财务管理员", account: "finance", email: "finance@lighting.local", role: "Admin", group: "默认分组", status: "active", lastActive: "2026-12-09 09:30", permissions: "组织账单、客户对账、导出" },
    { id: 1082, name: "张伟", account: "zhang.wei", email: "zhang.wei@example.com", role: "User", group: "企业客户", status: "active", lastActive: "2026-12-09 10:24", permissions: "无平台管理权限" },
    { id: 1096, name: "旧版服务账号", account: "legacy-service", email: "legacy@example.com", role: "User", group: "默认分组", status: "disabled", lastActive: "2026-11-28 14:09", permissions: "无平台管理权限" }
  ];

  const resellers = [
    { id: "AGT-001", name: "华东企业服务", owner: "孙晨", customers: 18, monthCost: 48260.40, ratio: "85%", status: "active" },
    { id: "AGT-002", name: "南区数字科技", owner: "周洁", customers: 9, monthCost: 26420.80, ratio: "90%", status: "active" },
    { id: "AGT-003", name: "创新应用伙伴", owner: "何远", customers: 4, monthCost: 8240.00, ratio: "92%", status: "active" },
    { id: "AGT-004", name: "测试代理商", owner: "测试账号", customers: 0, monthCost: 0, ratio: "100%", status: "disabled" }
  ];

  const plugins = [
    { id: "video-enhance", name: "Video Enhancement", version: "1.4.2", tasks: "视频增强、超分辨率", nodes: "3 / 3 已同步", status: "active", source: "官方市场" },
    { id: "image-upscale", name: "Image Upscale", version: "2.1.0", tasks: "图像放大、细节修复", nodes: "3 / 3 已同步", status: "active", source: "官方市场" },
    { id: "content-moderation", name: "Content Moderation", version: "1.0.8", tasks: "文本与图像内容检测", nodes: "2 / 3 已同步", status: "warning", source: "本地安装" },
    { id: "legacy-video", name: "Legacy Video Tasks", version: "0.9.6", tasks: "旧版异步视频任务", nodes: "未同步", status: "disabled", source: "本地安装" }
  ];

  const transactions = [
    { id: "TXN-20261209-0182", time: "2026-12-09 10:22:48", type: "API 消费", detail: "req_91ba02e810 · claude-sonnet-4-5", amount: -0.1642, balance: 8420.3358, status: "已确认" },
    { id: "TXN-20261209-0179", time: "2026-12-09 10:20:54", type: "API 消费", detail: "req_2fe817ca09 · deepseek-v3", amount: -0.0226, balance: 8420.50, status: "已确认" },
    { id: "TXN-20261208-0924", time: "2026-12-08 16:30:00", type: "账户充值", detail: "订单 ORD-20261208-024 · 企业转账", amount: 5000.00, balance: 8420.5226, status: "已到账" },
    { id: "TXN-20261207-0618", time: "2026-12-07 09:12:04", type: "订阅扣费", detail: "企业标准版 · 2026-12", amount: -199.00, balance: 3420.5226, status: "已确认" }
  ];

  return { routes, periods, keys, models, channels, logs, auditLogs, organizations, members, users, resellers, plugins, transactions };
})();
