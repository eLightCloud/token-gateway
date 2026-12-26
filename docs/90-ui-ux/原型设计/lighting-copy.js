// 原型内的中英对照。保留原节点、用户输入、筛选值、代码样例和当前弹窗。
window.LightingCopy = (() => {
  const copy = {
    ...window.LightingModelCopy,
    "其他 AI 工具": "Other AI tools",
    复制网关名称: "Copy gateway name",
    复制密钥变量名: "Copy variable name",
    打开导航: "Open navigation",
    平台特性: "Platform features",

    选择工具: "Choose a tool",
    复制教程链接: "Copy guide link",
    客户端: "Client",
    桌面应用: "Desktop",
    接入模型: "Model",
    添加网关: "Add the gateway",
    "打开 Settings → Model Providers → Add → Gateway or custom provider。已有 Lighting 时，直接切换供应商。":
      "Open Settings → Model Providers → Add → Gateway or custom provider. If Lighting is listed, select it.",
    填写连接信息: "Enter connection details",
    "选择 Environment variable 认证。变量名栏只填名称，密钥在本机设置。勾选 Set as current provider 后保存。":
      "Use Environment variable authentication. Enter only the variable name, set the key locally and select Set as current provider. Save changes.",
    网关名称: "Gateway name",
    密钥变量名: "Key variable",
    "新建对话，发送「只回复 OK」。在使用日志中核对时间和模型，确认请求经过 Lighting。":
      "Start a chat and send “Reply only OK”. Verify the timestamp and model in Lighting usage logs.",
    "找不到添加网关的入口？": "Can’t find the gateway option?",
    "如何设置本机密钥？": "How do I set the key locally?",
    "打开 Codex 扩展": "Open the Codex extension",
    "已有同一环境的 Lighting 配置可直接验证。首次安装请使用 OpenAI 官方扩展。":
      "If Lighting is set up in this environment, verify it directly. Otherwise install the official OpenAI extension.",
    "安装 Codex 扩展": "Install Codex",
    合并网关配置: "Merge the gateway settings",
    "点击侧栏齿轮 → Codex Settings → Open config.toml。顶层参数放在第一个表之前，已有字段更新原值。":
      "Open the sidebar gear → Codex Settings → Open config.toml. Put top-level keys before the first table and update existing values in place.",
    "config.toml · 合并配置": "config.toml · Merge settings",
    "设置本机密钥并重启 VS Code": "Set the key and restart VS Code",
    下载: "Download",
    "确保进程能读取 LIGHTING_API_KEY。新建对话，发送「只回复 OK」。在使用日志中核对时间和模型，确认请求经过 Lighting。":
      "Check that the app can read LIGHTING_API_KEY. Send “Reply only OK” in a new chat and verify the timestamp and model in Lighting usage logs.",
    "在本机运行一次，先核对模型权限，再发一条测试消息。":
      "Run locally to check access and send a test message.",
    测试方式: "Test method",
    在线体验: "Try a demo",
    "验证 API 密钥": "Verify API key",
    验证连接: "Test connection",
    运行环境: "Environment",
    "需要 Python 3。在终端粘贴整段命令，按提示输入密钥，输入时不会显示字符。":
      "Requires Python 3. Paste the entire command in your terminal and enter the key at the hidden prompt.",
    复制测试命令: "Copy test",
    复制查询命令: "Copy query",
    "仅在本机运行。生成回复可能计费，请先核对目标域名。":
      "Run locally. Check the domain first. Generating a reply may incur charges.",
    查看命令与请求路径: "Commands and paths",
    结果预览: "Preview",
    已收到回复: "Reply received",
    "本次测试验证单次文本回复。流式输出和工具调用需另行验证。":
      "This verifies a single text response. Test streaming and tools separately.",
    协议: "Protocol",
    回复: "Reply",
    耗时: "Duration",
    "请求 ID": "Request ID",
    查看不同结果示例: "Sample outcomes",
    成功示例: "Success",
    "401 · 密钥无效": "401 · Invalid key",
    "403 · 无权限": "403 · Forbidden",
    "404 · 地址错误": "404 · Not found",
    "429 · 限流": "429 · Rate limited",
    模型不匹配: "Model mismatch",
    超时: "Timeout",
    空回复: "Empty reply",
    "5xx · 服务异常": "5xx · Service error",
    查看使用日志: "View usage logs",
    "请求没有成功？查看排查方法": "Troubleshoot a failed request",
    治理角色: "Access roles",
    组织负责人: "Owner",
    成员: "Member",
    给三名同事分配额度: "Allocate credit to three colleagues",
    "在用户管理中按权限调整个人钱包额度。例如研发成员各分配 500 和 300，测试成员分配 200。":
      "In User management, assign 500 and 300 units to two developers and 200 to a tester.",
    "让成员按工作用途创建独立密钥，设置限额、允许的模型、IP 和有效期。密钥限额约束该密钥的使用，不会额外充值。":
      "Create a key per use case. Set limits, permitted models, IPs and expiry. Limits do not add credit.",
    "离职或项目结束后按权限停用相关账号或密钥，并核对最后一次用量。":
      "Disable accounts or keys when a member leaves or a project ends. Check final usage.",
    "示例数据，单位为站点显示额度。具体可见范围取决于角色授权。":
      "Sample credits. Visibility depends on permissions.",
    "研发组 · 钱包用量示例": "Engineering · Sample usage",
    "已用额度 / 初始分配合计": "Used / Allocated",
    "研发 · 林": "Dev · Lin",
    "研发 · 陈": "Dev · Chen",
    "测试 · 李": "QA · Li",
    "200 成功": "200 Success",
    延迟: "Latency",
    "输入 / 输出 Token": "Input / output tokens",
    消费额度: "Credit spent",
    "按请求编号在使用日志中查看计价明细，并核对个人钱包和密钥剩余额度。":
      "Use the request ID to check charges in Usage logs, then check the wallet and key balances.",
    "查看对应协议的测试示例 ↑": "See the test for this protocol ↑",
    "企业 AI 统一接入、交付与运营服务平台": "Enterprise AI access, delivery and operations",
    页脚: "Footer",
    当前价格: "Current rates",
    "美元 / 1M Token": "USD / 1M tokens",
    复制详情链接: "Copy link",
    关闭详情: "Close details",
    详情内容: "Details",
    估算单次费用: "Estimate cost",
    "适合多轮问答、文本分析和内容撰写。": "For chat, text analysis and writing.",
    调用这个模型: "Use this model",
    计费方式: "Billing",
    调用接口: "Endpoints",
    模型名称: "Model name",
    模型价格: "Prices",
    供应商: window.LightingModelCopy ? "Supplier" : "Provider",
    操作: "Actions",
    按量计费: "Usage-based",
    分时计费: "Time-based",
    阶梯计费: "Tiered",
    "输入 Token": "Input tokens",
    "输出 Token": "Output tokens",
    "已缓存的输入 Token": "Cached input tokens",
    "仅按所填用量试算，不含缓存写入等其他费用。": "Estimate excludes cache writes and other fees.",
    复制代码: "Copy code",
    "在本机设置 LIGHTING_API_KEY 后，在 Bash 或 zsh 中运行。":
      "Set LIGHTING_API_KEY locally, then run in Bash or zsh.",
    "运行前请核对域名，实际调用可能产生费用。":
      "Check the domain first. API calls may incur charges. ",
    "获取 API 密钥 ↗": "Get API key ↗",
    预期结果: "Expected result",
    查看返回数据的: "Check the response field",
    "，预期得到": ". Expected value: ",
    "。": ".",
    "响应示例（节选）": "Sample response",
    请求参数与认证方式: "Parameters and authentication",
    "没有收到预期结果？": "Need help with the response?",
    平台控制台: "Admin console",
    "Root · 全平台管理范围": "Root · All services",
    "统一掌握 API 流量、服务质量、消费与渠道健康。":
      "Track API traffic, service quality, spending and channel health.",
    导出报表: "Export",
    "创建 API 密钥": "Create API key",
    "高保真交互原型 · 页面数据为模拟数据，不连接生产环境。":
      "Interactive preview with sample data only.",
    "近 24 小时": "Last 24 hours",
    "近 7 天": "Last 7 days",
    "近 30 天": "Last 30 days",
    全部模型: "All models",
    全部渠道: "All channels",
    总请求数: "Requests",
    请求成功率: "Success rate",
    平均延迟: "Avg. latency",
    记录消费: "Recorded spend",
    请求量趋势: "Request volume",
    渠道健康: "Channel health",
    请求数: "Requests",
    模型消费排行: "Spend by model",
    最近异常请求: "Recent errors",
    时间: "Time",
    "模型 / 渠道": "Model / channel",
    "按记录消费排序 · 非上游采购成本": "Ranked by recorded spend",
    查看完整调用分析: "View analytics",
    进入使用日志: "Open usage logs",
    查看全部渠道: "All channels",
    "API 密钥管理": "API keys",
    新建密钥: "Create key",
    "新建 API 密钥": "Create API key",
    按小时汇总: "Hourly",
    按天汇总: "Daily",
    搜索: "Search",
    名称: "Name",
    创建时间: "Created",
    可用额度: "Available credit",
    分组: "Group",
    有效期: "Expiry",
    正常: "Active",
    停用: "Disable",
    编辑: "Edit",
    删除: "Delete",
    通用: "General",
    绘图: "Images",
    任务: "Tasks",

    跳到主要内容: "Skip to content",
    "Lighting 默认主页": "Lighting home",
    主页导航: "Main navigation",
    页面章节: "Sections",
    工具接入: "Tools",
    模型与价格: "Models & pricing",
    连接测试: "API test",
    企业治理: "Governance",
    使用监控: "Usage",
    平台动态: "Updates",
    更多: "More",
    开始接入: "Get started",
    登录: "Sign in",
    进入控制台: "Console",
    账户菜单: "Account menu",
    平台管理员: "Admin",
    管: "A",
    退出登录: "Sign out",
    控制台: "Console",
    "LIGHTING　 /　 企业级 AI 网关": "LIGHTING   /   ENTERPRISE AI GATEWAY",
    "一个企业入口，": "One gateway.",
    "接入常用 AI 工具。": "Your AI tools.",
    "在 Codex、Claude Code 和 VS Code 里继续工作。": "Keep using Codex, Claude Code and VS Code. ",
    "用一个密钥访问多种模型，团队统一管理权限和用量。":
      "Reach multiple models with one key. Manage access and usage across your team.",
    配置我的工具: "Set up my tool",
    "测试 API 密钥": "Test API key",
    "我是管理员，查看如何分配预算": "For admins · Allocate a budget",
    快速接入: "Quick start",
    全部工具: "All tools",
    "桌面应用 · VS Code · CLI": "Desktop · VS Code · CLI",
    "VS Code · 终端": "VS Code · Terminal",
    选择官方扩展: "Choose an extension",
    导入本机配置: "Import local settings",
    "API 开发": "API development",
    "05　/　平台动态": "05   /   UPDATES",
    "最近有哪些更新？": "What’s new?",
    查看全部公告: "All announcements",
    阅读公告: "Read announcement",
    暂无新动态: "No recent updates",
    "新的产品更新和平台公告将在这里发布。": "Product updates and announcements will appear here.",
    平台: "Platform",
    法律: "Legal",
    隐私政策: "Privacy policy",
    用户协议: "Terms of use",
    "© 2026 Lighting. 保留所有权利。": "© 2026 Lighting. All rights reserved.",
    "企业 AI 统一接入、交付与运营服务": "Enterprise AI access, delivery and operations",
    "交互原型 · 示例数据。所有模板在浏览器本地生成，不接收密钥，不发送模型请求。正式内容以部署站点配置为准。":
      "Interactive demo. Templates are generated locally. This page does not collect keys or send model requests.",
    返回首页: "Back to home",
    返回模型与价格: "Back to models",
    "登录 Lighting": "Sign in to Lighting",
    "一个入口，": "One gateway.",
    "连接常用 AI 工具。": "Your AI tools.",
    "统一管理团队的模型权限与用量。": "Manage model access and usage across your team.",
    "管理 API 密钥，查看用量与费用。": "Manage API keys, usage and costs.",
    "登录后返回模型页面，查看你的专属价格。": "Sign in to return to this model and see your price.",
    "登录后前往 API 密钥管理，继续配置工具。": "Sign in to manage API keys and finish setup.",
    "登录后查看你的请求记录、用量和费用。": "Sign in to see your requests, usage and costs.",
    用户名或邮箱: "Username or email",
    密码: "Password",
    "忘记密码？": "Forgot password?",
    显示密码: "Show password",
    隐藏密码: "Hide password",
    "演示账号已填好，无需输入真实密码。": "Demo only. No real credentials needed.",
    "还没有账号？": "Need an account?",
    如何开通: "Request access",
    找回密码: "Recover password",
    开通账号: "Request access",
    "请联系企业管理员重置密码。本页仅供演示，不会发送邮件。":
      "Ask your administrator to reset your password. This demo does not send email.",
    "请联系企业管理员，提供工作邮箱并申请加入所在团队。":
      "Ask your administrator to invite you to the team using your work email.",
    平台公告: "Announcements",
    关闭公告: "Close announcements",
    未读: "Unread",
    全部已读: "Mark all as read",
    已读完: "All caught up",
    置顶: "Pinned",
    "收起横幅，保留未读": "Dismiss banner without marking as read",
    返回公告列表: "Back to announcements",
    全部公告: "All announcements",
    搜索公告: "Search announcements",
    "搜索公告、模型或功能": "Search announcements, models or features",
    未找到相关公告: "No matching announcements",
    清空搜索: "Clear search",
    暂无新公告: "No new announcements",
    "有新的平台动态时，会在这里提醒你。": "New updates will appear here.",
    我知道了: "Got it",
    稍后查看: "Later",
    查看公告: "Read announcement",
    刚刚: "Just now",
    昨天: "Yesterday",
    "2 小时前": "2 hours ago",
    "3 天前": "3 days ago",
    "6 天前": "6 days ago",
    价格调整: "Pricing",
    "DeepSeek V4.1 Flash 开启分时计价": "Off-peak pricing for DeepSeek V4.1 Flash",
    "DeepSeek V4.1 Flash 低峰单价下调 50%": "50% off DeepSeek V4.1 Flash at off-peak times",
    "低峰时段输入、输出单价减半，现有配置无需修改。":
      "Input and output cost half as much off peak. No configuration changes needed.",
    查看分时价格: "View rates",
    适用模型: "Model",
    高峰时段: "Peak hours",
    低峰时段: "Off peak",
    "周一至周五 09:00–12:00、14:00–18:00（北京时间）":
      "Mon–Fri, 09:00–12:00 and 14:00–18:00 (UTC+8)",
    "其余时段，包括周末全天。": "All other hours, including weekends.",
    "计费按调用时段自动切换。打开模型详情可查看当前标准价、个人折扣和各时段的单价。":
      "Rates change automatically. Open model details for standard rates, personal discounts and time-based prices.",
    "· 低峰时段输入、输出单价减半。": "· Half-price input and output off peak.",
    计划维护: "Maintenance",
    明日凌晨部分模型将短暂中断: "Brief model outage tomorrow",
    "明日 02:00–02:30 部分模型短暂不可用（北京时间）":
      "Some models offline tomorrow, 02:00–02:30 (UTC+8)",
    "· 明日 02:00–02:30 暂停调用（北京时间）": "· Offline tomorrow, 02:00–02:30 (UTC+8)",
    "北京时间 02:00–02:30，请提前调整批量任务。":
      "Reschedule batch jobs outside 02:00–02:30 (UTC+8).",
    查看影响范围: "Check impact",
    维护窗口: "Window",
    "明日 02:00–02:30（北京时间）": "Tomorrow, 02:00–02:30 (UTC+8)",
    受影响模型: "Models",
    其他服务: "Availability",
    "其他模型和控制台可正常使用。": "Other models and the console remain available.",
    "请将涉及上述模型的定时任务移到维护窗口之外。如果遇到超时，重试前请先核对使用日志，避免重复调用。":
      "Move scheduled jobs outside the maintenance window. If a request times out, check usage logs before retrying.",
    新模型: "New model",
    "Claude Opus 5.5 已上线": "Claude Opus 5.5 is now available",
    "支持 Messages 和 Chat Completions 两种接口。": "Supports Messages and Chat Completions.",
    查看调用示例: "View API example",
    "在模型详情中选择当前工具支持的协议，即可复制对应的请求地址和测试代码。调用前请确认密钥已获授权。":
      "Select your protocol to copy the endpoint and sample code. Check that your key has access.",
    接入指南: "Setup",
    "VS Code 新增两款插件配置指南": "Two new VS Code extension guides",
    "选择 Codex 或 Claude Code，按步骤完成接入。":
      "Choose Codex or Claude Code and follow the steps.",
    查看配置指南: "View setup guide",
    "在工具接入区域选择 VS Code，再选择已安装的插件。复制对应的网关地址和配置，重新加载编辑器后即可测试。":
      "Select VS Code and your extension. Copy the endpoint and configuration, then reload your editor.",
    产品更新: "Product",
    "使用日志支持按请求 ID 排查费用": "Trace costs by request ID in usage logs",
    "一处查看调用耗时、Token 用量和计费明细。": "See latency, token usage and cost in one place.",
    查看使用监控: "Explore usage",
    "打开使用监控，选择一条请求，即可查看请求协议和计费明细。发生超时时可先查看请求是否已完成。":
      "Select a request in Usage to see its protocol and charges. After a timeout, check whether it completed.",
    连接测试支持一次完成权限检查和试发: "Verify access and send a test in one step",
    "复制一段代码，在本机确认可用模型并获取首条回复。":
      "Run a local script to check models and get a reply.",
    打开连接测试: "Open API test",
    "在连接测试中选择协议和模型，复制适合当前系统的代码。密钥只在本机输入。":
      "Choose a protocol and model. Copy the sample for your system and enter your key locally.",
    维护完成: "Resolved",
    网关例行维护已完成: "Scheduled maintenance complete",
    "所有接口已恢复，原有密钥和接入地址可继续使用。":
      "All endpoints are back online. Keep using your current key and URL.",
    查看详情: "View details",
    "本次例行维护已结束。若仍遇到连接异常，请在连接测试中核对网关地址及模型权限。":
      "Maintenance is complete. If problems persist, check the gateway address and model access in API test.",
    "01　/　工具接入": "01   /   TOOLS",
    "你在哪个工具里使用 AI？": "Which tool do you use?",
    "选好工具和模型，我们会填好网关地址和配置参数。":
      "Choose a tool and model to get the gateway URL and settings.",
    "获取 API 密钥": "Get API key",
    官方文档: "Documentation",
    更多工具: "More tools",
    模型: "Model",
    "已安装 CC Switch？": "Already using CC Switch?",
    导入配置: "Import settings",
    复制: "Copy",
    复制链接: "Copy link",
    "密钥仅在本机设置，示例模型以实际权限为准。":
      "Set keys locally. Model availability depends on access.",
    测试模型接口: "Test model",
    "02　/　连接测试": "02   /   API TEST",
    "收到第一条 AI 回复": "Get your first AI reply",
    请求协议: "Protocol",
    预期输出: "Expected output",
    "03　/　治理与计量": "03   /   GOVERNANCE",
    "预算分给谁，费用花在哪？": "Who gets the budget and where does it go?",
    "04　/　使用监控": "04   /   USAGE",
    从一条请求查到耗时与费用: "Trace latency and cost",
    "选择请求，查看调用接口、Token 用量和失败原因。":
      "Select a request to see the endpoint, token usage and errors.",
    查看我的日志: "My logs",
    请求详情: "Request details",
    最近请求: "Recent requests",
    状态: "Status",
    演示数据: "Demo data",
    成功: "Success",
    失败: "Failed",
    全部: "All",
    模型详情: "Model details",
    价格与能力: "Pricing & capabilities",
    概览与价格: "Overview & pricing",
    接口调用: "API examples",
    性能: "Performance",
    模型能力: "Capabilities",
    文本: "Text",
    工具调用: "Tools",
    推理: "Reasoning",
    编程: "Coding",
    多模态: "Multimodal",
    "登录查看我的价格 →": "Sign in for my price →",
    标准价: "Standard rate",
    输入: "Input",
    输出: "Output",
    缓存读取: "Cache read",
    计费项: "Item",
    我的单价: "My rate",
    高峰价格: "Peak rates",
    低峰价格: "Off-peak rates",
    "北京时间周一至周五 09:00–12:00、14:00–18:00 为高峰，其余时间为低峰。":
      "Peak hours are Mon–Fri, 09:00–12:00 and 14:00–18:00 (UTC+8). All other hours are off peak.",
    "API 密钥": "API keys",
    使用日志: "Usage logs",
    工作台: "Workspace",
    平台治理: "Administration",
    组织与账务: "Organization & billing",
    观测与分析: "Monitoring",
    "API 服务": "API services",
    运行总览: "Overview",
    模型与定价: "Model pricing",
    渠道与请求策略: "Channels & routing",
    调用分析: "Analytics",
    审计日志: "Audit logs",
    组织管理: "Organizations",
    我的组织用量: "Organization usage",
    我的组织账单: "Invoices",
    客户对账: "Reconciliation",
    个人钱包: "Wallet",
    用户与权限: "Users & roles",
    代理商管理: "Resellers",
    任务插件: "Task plugins",
    系统设置: "Settings",
    "Lighting 控制台": "Lighting console",
    "搜索功能、模型或请求": "Search tools, models or requests",
    "交互原型 · 模拟数据": "Interactive demo",
    返回默认主页: "Back to home",
    "平台介绍、工具接入与控制台入口": "Tools and platform updates",
    个人资料: "Profile",
    账号信息与偏好: "Account preferences",
    安全与访问: "Security",
    "余额、充值与交易记录": "Balance and transactions",
  };
  function translate(value) {
    const key = value.trim();
    const match = key.match(/^(\d+) 月 (\d+) 日$/);
    if (match)
      return new Intl.DateTimeFormat("en", { month: "short", day: "numeric" }).format(
        new Date(2024, Number(match[1]) - 1, Number(match[2])),
      );
    if (Object.hasOwn(copy, key)) return value.replace(key, copy[key]);
    if (window.LightingModelCopy) {
      const endpoint = key.match(/^(.+?) · (https?:\/\/.+)$/);
      if (endpoint && Object.hasOwn(window.LightingModelCopy,endpoint[1])) return value.replace(endpoint[1],window.LightingModelCopy[endpoint[1]]);
    }
    return value
      .replace(/^选择 (.+) 并验证$/, "Select $1 and verify")
      .replace(/^沿用 (.+) 配置$/, "Using $1 settings")
      .replace(/^复制(.+)/, "Copy $1")
      .replace(/ · 文本 · 上下文 /, " · Text · Context ")
      .replace(/^我的折扣 .*省 (.+)$/, "You save $1")
      .replace(/^预计费用　/, "Estimate: ")
      .replace(
        /^(低峰|高峰)时段 · (.*) 切换至(高峰|低峰)（北京时间）$/,
        (all, current, time) =>
          (current === "低峰" ? "Off peak" : "Peak") +
          " · Changes " +
          time.replace("明天", "tomorrow").replace("周一", "Monday") +
          " (UTC+8)",
      )
      .replace(/^平台公告，(\d+) 条未读$/, "Announcements, $1 unread")
      .replace(/^(\d+) 条未读$/, "$1 unread");
  }
  const originals = new WeakMap();
  let en = false;
  function localize(node) {
    const isText = node.nodeType === Node.TEXT_NODE;
    if (!isText && node.nodeType !== Node.ELEMENT_NODE) return;
    if (isText && node.parentElement?.closest("script,style,pre,code,[data-language],textarea"))
      return;
    if (!isText && node.matches("script,style,svg,code,pre,textarea,[data-language]")) return;
    for (const key of isText ? ["text"] : ["aria-label", "title", "placeholder"]) {
      const value = isText ? node.nodeValue : node.getAttribute(key);
      if (!value) continue;
      const saved = originals.get(node) || {};
      const source = saved[key]?.en === value ? saved[key].zh : value;
      const result = en ? translate(source) : source;
      if (result === value) continue;
      saved[key] = { zh: source, en: result };
      originals.set(node, saved);
      if (isText) node.nodeValue = result;
      else node.setAttribute(key, result);
    }
    if (!isText) for (const child of node.childNodes) localize(child);
  }
  const observer = new MutationObserver((changes) => {
    if (!en) return;
    for (const record of changes) {
      if (record.type === "childList") {
        for (const child of record.addedNodes) localize(child);
      } else localize(record.target);
    }
  });
  function apply(english) {
    en = english;
    observer.disconnect();
    localize(document.body);
    if (en)
      observer.observe(document.body, {
        childList: true,
        subtree: true,
        characterData: true,
        attributes: true,
        attributeFilter: ["aria-label", "title", "placeholder"],
      });
  }
  return { translate, apply };
})();
