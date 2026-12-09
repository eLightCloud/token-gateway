(() => {
  "use strict";

  const data = window.prototypeData;
  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
  const main = $("#main-content");
  const state = {
    route: "overview",
    period: "day",
    modelFilter: "all",
    channelFilter: "all",
    chartTable: false,
    chartIndex: 23,
    modelTab: "catalog",
    analyticsTab: "models",
    logTab: "common",
    orgTab: "members",
    reconcileTab: "customer",
    settingsSection: "site",
    filters: {},
    playgroundMessages: [
      { role: "assistant", text: "接入参数已就绪。发送一条消息，可查看本地模拟的请求与响应结构。" }
    ]
  };

  const routeMap = Object.fromEntries(data.routes.map((route) => [route.id, route]));
  const hiddenRoutes = new Set(["organization-detail", "quickstart"]);
  const navOrder = ["工作台", "API 服务", "观测与分析", "组织与账务", "平台治理"];
  const viewRenderers = {};

  function escapeHTML(value) {
    return String(value ?? "").replace(/[&<>'"]/g, (character) => ({
      "&": "&amp;", "<": "&lt;", ">": "&gt;", "'": "&#39;", '"': "&quot;"
    })[character]);
  }

  function icon(name, className = "icon") {
    return `<svg class="${className}" aria-hidden="true"><use href="#i-${escapeHTML(name)}"></use></svg>`;
  }

  function number(value, maximumFractionDigits = 0) {
    return new Intl.NumberFormat("zh-CN", { maximumFractionDigits }).format(value);
  }

  function money(value, digits = 2) {
    return `¥ ${new Intl.NumberFormat("zh-CN", { minimumFractionDigits: digits, maximumFractionDigits: digits }).format(value)}`;
  }

  function percentDelta(current, previous, inverse = false) {
    const delta = ((current - previous) / previous) * 100;
    const improved = inverse ? delta < 0 : delta > 0;
    return `<span class="delta ${improved ? "delta-good" : "delta-bad"}">${delta >= 0 ? "↑" : "↓"} ${Math.abs(delta).toFixed(1)}%</span>`;
  }

  function statusBadge(status, label) {
    const config = {
      active: ["good", "check-circle", label || "启用"],
      success: ["good", "check-circle", label || "成功"],
      disabled: ["neutral", "pause", label || "停用"],
      removed: ["neutral", "minus", label || "已移除"],
      suspended: ["warning", "pause", label || "已暂停"],
      degraded: ["warning", "alert", label || "性能波动"],
      warning: ["warning", "alert", label || "需关注"],
      failed: ["critical", "alert", label || "失败"],
      processing: ["info", "refresh", label || "处理中"]
    };
    const [tone, iconName, text] = config[status] || ["info", "info", label || status];
    return `<span class="status status-${tone}">${icon(iconName)}<span>${escapeHTML(text)}</span></span>`;
  }

  function pageHeading(title, description, actions = "") {
    return `<div class="page-heading">
      <div><h1>${escapeHTML(title)}</h1><p>${escapeHTML(description)}</p></div>
      <div class="page-actions">${actions}</div>
    </div>`;
  }

  function panel(title, body, options = {}) {
    return `<section class="panel ${options.className || ""}">
      ${title ? `<div class="panel-header"><div><h2>${escapeHTML(title)}</h2>${options.description ? `<p>${escapeHTML(options.description)}</p>` : ""}</div><div class="panel-actions">${options.actions || ""}</div></div>` : ""}
      <div class="panel-body ${options.flush ? "panel-body-flush" : ""}">${body}</div>
      ${options.footer ? `<div class="panel-footer">${options.footer}</div>` : ""}
    </section>`;
  }

  function tabs(items, active, action) {
    return `<div class="tabs" role="tablist" aria-label="页面视图">${items.map((item) => `
      <button class="tab" type="button" role="tab" aria-selected="${item.id === active}" data-action="${action}" data-value="${item.id}">${escapeHTML(item.label)}</button>`).join("")}</div>`;
  }

  function emptyState(title, description) {
    return `<div class="empty-state">${icon("search")}<h3>${escapeHTML(title)}</h3><p>${escapeHTML(description)}</p></div>`;
  }

  function table(headers, rows, options = {}) {
    return `<div class="table-scroll"><table ${options.label ? `aria-label="${escapeHTML(options.label)}"` : ""}>
      <thead><tr>${headers.map((header) => `<th scope="col">${escapeHTML(header)}</th>`).join("")}</tr></thead>
      <tbody>${rows.length ? rows.join("") : `<tr><td colspan="${headers.length}">${emptyState("没有匹配的记录", "请调整筛选条件后重试。")}</td></tr>`}</tbody>
    </table></div>`;
  }

  function pagination(count) {
    return `<div class="pagination"><span>共 ${number(count)} 条 · 每页 20 条</span><div class="pagination-actions"><button class="btn btn-sm" disabled>上一页</button><span class="page-current">1</span><button class="btn btn-sm" disabled>下一页</button></div></div>`;
  }

  function filterText(key, placeholder, label = "搜索") {
    const value = state.filters[key] || "";
    return `<label class="field field-search"><span class="sr-only">${escapeHTML(label)}</span>${icon("search")}<input class="input" data-filter="${key}" value="${escapeHTML(value)}" placeholder="${escapeHTML(placeholder)}" type="search"></label>`;
  }

  function selectFilter(key, label, options) {
    const value = state.filters[key] || "all";
    return `<label class="field"><span class="sr-only">${escapeHTML(label)}</span><select class="select" data-filter="${key}" aria-label="${escapeHTML(label)}">${options.map((option) => `<option value="${escapeHTML(option.value)}" ${value === option.value ? "selected" : ""}>${escapeHTML(option.label)}</option>`).join("")}</select></label>`;
  }

  function matchesText(values, key) {
    const query = (state.filters[key] || "").trim().toLowerCase();
    return !query || values.some((value) => String(value).toLowerCase().includes(query));
  }

  function actionButton(label, action, options = {}) {
    return `<button type="button" class="btn ${options.primary ? "btn-primary" : ""} ${options.danger ? "btn-danger" : ""} ${options.small ? "btn-sm" : ""}" data-action="${action}" ${options.id !== undefined ? `data-id="${escapeHTML(options.id)}"` : ""} ${options.value !== undefined ? `data-value="${escapeHTML(options.value)}"` : ""}>${options.icon ? icon(options.icon) : ""}${escapeHTML(label)}</button>`;
  }

  function toast(message, tone = "success") {
    const region = $("#toast-region");
    const element = document.createElement("div");
    element.className = `toast toast-${tone}`;
    element.innerHTML = `${icon(tone === "success" ? "check-circle" : "alert")}<span></span>`;
    $("span", element).textContent = message;
    region.append(element);
    window.setTimeout(() => element.remove(), 3600);
  }

  function closePopovers() {
    $$(".popover").forEach((popover) => { popover.hidden = true; });
    $$('[data-action="toggle-notifications"], [data-action="toggle-account"]').forEach((button) => button.setAttribute("aria-expanded", "false"));
  }

  function setMobileNavigation(open) {
    const sidebar = $("#sidebar");
    const isMobile = window.matchMedia("(max-width: 1000px)").matches;
    sidebar.classList.toggle("nav-open", open);
    sidebar.inert = isMobile && !open;
    $("#nav-backdrop").hidden = !open;
    $('[data-action="open-nav"]').setAttribute("aria-expanded", String(open));
  }

  function openDialog(title, body, options = {}) {
    closePopovers();
    const dialog = $("#modal");
    dialog.className = `dialog ${options.wide ? "dialog-wide" : ""}`;
    dialog.innerHTML = `<form method="dialog" class="dialog-shell" ${options.formId ? `id="${options.formId}"` : ""}>
      <div class="dialog-header"><div><h2 id="modal-title">${escapeHTML(title)}</h2>${options.description ? `<p>${escapeHTML(options.description)}</p>` : ""}</div><button class="icon-button" value="cancel" aria-label="关闭对话框">${icon("close")}</button></div>
      <div class="dialog-body">${body}</div>
      <div class="dialog-footer">${options.footer || `<button class="btn" value="cancel">取消</button><button class="btn btn-primary" value="default">确认</button>`}</div>
    </form>`;
    dialog.showModal();
  }

  function openDrawer(title, body, options = {}) {
    closePopovers();
    const drawer = $("#drawer");
    drawer.innerHTML = `<div class="drawer-shell"><div class="drawer-header"><div><p class="eyebrow">${escapeHTML(options.eyebrow || "详情")}</p><h2 id="drawer-title">${escapeHTML(title)}</h2></div><button class="icon-button" type="button" data-action="close-drawer" aria-label="关闭详情">${icon("close")}</button></div><div class="drawer-body">${body}</div>${options.footer ? `<div class="drawer-footer">${options.footer}</div>` : ""}</div>`;
    drawer.showModal();
  }

  function closeDrawer() {
    $("#drawer").close();
  }

  function detailList(items) {
    return `<dl class="detail-list">${items.map(([label, value]) => `<div><dt>${escapeHTML(label)}</dt><dd>${value}</dd></div>`).join("")}</dl>`;
  }

  async function copyText(text) {
    try {
      await navigator.clipboard.writeText(text);
      toast("已复制到剪贴板");
    } catch {
      const textarea = document.createElement("textarea");
      textarea.value = text;
      textarea.style.position = "fixed";
      textarea.style.opacity = "0";
      document.body.append(textarea);
      textarea.select();
      const copied = document.execCommand("copy");
      textarea.remove();
      toast(copied ? "已复制到剪贴板" : "复制失败，请手动复制", copied ? "success" : "error");
    }
  }

  function exportDialog(source) {
    openDialog("导出数据", `<div class="alert alert-info">${icon("info")}<div><strong>导出范围与当前筛选一致</strong><p>时间范围：2026-12-09 00:00–10:30（Asia/Shanghai）<br>数据口径：已落库记录；最近数据约延迟 1 分钟。<br>敏感字段：不包含完整密钥、提示词或上游凭据。</p></div></div>
      <label class="field"><span>文件格式</span><select class="select" name="format"><option value="csv">CSV（UTF-8）</option><option value="json">JSON</option></select></label>
      <label class="check-row"><input type="checkbox" checked required><span>我已确认当前数据范围与使用目的</span></label>`, {
      description: `来源：${source}`,
      formId: "export-form",
      footer: `<button class="btn" value="cancel">取消</button><button class="btn btn-primary" value="default">${icon("download")}生成导出文件</button>`
    });
  }

  function downloadExport() {
    const rows = [["时间", "模块", "记录数", "数据口径"], ["2026-12-09", routeMap[state.route].title, "20", "模拟数据 · Asia/Shanghai"]];
    const csv = `﻿${rows.map((row) => row.map((cell) => `"${cell}"`).join(",")).join("\n")}`;
    const url = URL.createObjectURL(new Blob([csv], { type: "text/csv;charset=utf-8" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = `lighting-${state.route}-20261209.csv`;
    link.click();
    URL.revokeObjectURL(url);
    toast("导出文件已生成（模拟数据）");
  }

  function currentRoute() {
    const route = location.hash.replace(/^#\/?/, "").split("?")[0];
    return routeMap[route] ? route : "overview";
  }

  function navigate(route) {
    if (currentRoute() === route) {
      state.route = route;
      render();
    } else {
      location.hash = `#/${route}`;
    }
  }

  function renderNavigation() {
    $("#sidebar-nav").innerHTML = navOrder.map((group) => `<div class="nav-section"><h2>${group}</h2>${data.routes.filter((route) => route.group === group && !hiddenRoutes.has(route.id)).map((route) => `<a class="nav-item ${state.route === route.id || (state.route === "organization-detail" && route.id === "organizations") ? "active" : ""}" href="#/${route.id}" data-route="${route.id}" ${state.route === route.id ? 'aria-current="page"' : ""}>${icon(route.icon)}<span>${route.title}</span></a>`).join("")}</div>`).join("");
  }

  function render() {
    state.route = currentRoute();
    const route = routeMap[state.route];
    document.title = `${route.title} · Lighting 企业控制台`;
    $("#breadcrumb-current").textContent = route.title;
    renderNavigation();
    closePopovers();
    setMobileNavigation(false);
    main.innerHTML = (viewRenderers[state.route] || viewRenderers.overview)();
    main.scrollTop = 0;
    window.scrollTo({ top: 0, behavior: "instant" });
    if (state.route === "overview" || (state.route === "analytics" && state.analyticsTab === "models")) {
      bindCharts();
    }
  }

  function scopeFactor() {
    return (state.modelFilter === "all" ? 1 : 0.38) * (state.channelFilter === "all" ? 1 : 0.31);
  }

  function scopedLogs() {
    return data.logs.filter((log) => (state.modelFilter === "all" || log.model === state.modelFilter) && (state.channelFilter === "all" || log.channel === state.channelFilter));
  }

  function sharedFilters() {
    return `<div class="filter-bar" aria-label="总览筛选条件"><div class="segments" aria-label="时间范围">${Object.entries(data.periods).map(([id, period]) => `<button type="button" class="${state.period === id ? "active" : ""}" aria-pressed="${state.period === id}" data-action="set-period" data-value="${id}">${period.label}</button>`).join("")}</div>
      <label class="field"><span class="sr-only">模型</span><select id="scope-model" class="select" aria-label="模型筛选"><option value="all">全部模型</option>${data.models.filter((model) => model.type !== "向量").slice(0, 6).map((model) => `<option value="${model.id}" ${state.modelFilter === model.id ? "selected" : ""}>${model.id}</option>`).join("")}</select></label>
      <label class="field"><span class="sr-only">渠道</span><select id="scope-channel" class="select" aria-label="渠道筛选"><option value="all">全部渠道</option>${data.channels.map((channel) => `<option value="${escapeHTML(channel.name)}" ${state.channelFilter === channel.name ? "selected" : ""}>${escapeHTML(channel.name)}</option>`).join("")}</select></label>
      <span class="filter-meta">${icon("clock")}Asia/Shanghai · ${data.periods[state.period].unit}</span></div>`;
  }

  function requestChart(periodId = state.period, compact = false) {
    const period = data.periods[periodId];
    const factor = scopeFactor();
    const values = period.values.map((value) => Math.round(value * factor));
    const width = 920;
    const height = compact ? 250 : 292;
    const padding = { top: 22, right: 20, bottom: 38, left: 64 };
    const plotWidth = width - padding.left - padding.right;
    const plotHeight = height - padding.top - padding.bottom;
    const maxValue = Math.max(...values, 1) * 1.12;
    const x = (index) => padding.left + (index / Math.max(values.length - 1, 1)) * plotWidth;
    const y = (value) => padding.top + plotHeight - (value / maxValue) * plotHeight;
    const points = values.map((value, index) => `${x(index).toFixed(2)},${y(value).toFixed(2)}`).join(" ");
    const areaPath = `M ${x(0)},${padding.top + plotHeight} L ${values.map((value, index) => `${x(index)},${y(value)}`).join(" L ")} L ${x(values.length - 1)},${padding.top + plotHeight} Z`;
    const grid = [0, 0.25, 0.5, 0.75, 1].map((ratio) => {
      const gridY = padding.top + plotHeight * ratio;
      const value = maxValue * (1 - ratio);
      return `<line class="chart-grid" x1="${padding.left}" x2="${width - padding.right}" y1="${gridY}" y2="${gridY}"></line><text class="chart-axis-label" x="${padding.left - 12}" y="${gridY + 4}" text-anchor="end">${number(value / 1000, 1)}k</text>`;
    }).join("");
    const xLabels = period.tickIndexes.map((index) => `<text class="chart-axis-label" x="${x(index)}" y="${height - 12}" text-anchor="middle">${period.labels[index]}</text>`).join("");
    return `<div class="chart-wrap" data-chart="${periodId}" tabindex="0" role="img" aria-label="请求量趋势图，使用左右方向键查看每个数据点，或切换数据表。">
      <svg class="chart-svg" viewBox="0 0 ${width} ${height}" role="presentation">
        <defs><linearGradient id="request-area" x1="0" x2="0" y1="0" y2="1"><stop offset="0%" stop-color="#257de0" stop-opacity="0.22"></stop><stop offset="100%" stop-color="#257de0" stop-opacity="0.02"></stop></linearGradient></defs>
        ${grid}${xLabels}<path class="chart-area" d="${areaPath}"></path><polyline class="chart-line" points="${points}"></polyline>
        <g class="chart-crosshair" hidden><line x1="0" x2="0" y1="${padding.top}" y2="${padding.top + plotHeight}"></line><circle r="5" cx="0" cy="0"></circle></g>
        <rect class="chart-hit" x="${padding.left}" y="${padding.top}" width="${plotWidth}" height="${plotHeight}"></rect>
      </svg><div class="chart-tooltip" hidden></div>
    </div>${state.chartTable ? `<details class="chart-table" open><summary>隐藏数据表</summary>${table(["时间", "请求数"], period.labels.map((label, index) => `<tr><td>${label}</td><td>${number(values[index])}</td></tr>`), { label: "请求量趋势数据" })}</details>` : `<button class="btn btn-sm chart-table-toggle" type="button" data-action="toggle-chart-table">${icon("table")}查看数据表</button>`}`;
  }

  function bindCharts() {
    $$('[data-chart]').forEach((chart) => {
      const period = data.periods[chart.dataset.chart];
      const values = period.values.map((value) => Math.round(value * scopeFactor()));
      const showPoint = (index, clientX) => {
        const bounded = Math.max(0, Math.min(values.length - 1, index));
        state.chartIndex = bounded;
        const svg = $("svg", chart);
        const hit = $(".chart-hit", chart);
        const crosshair = $(".chart-crosshair", chart);
        const tooltip = $(".chart-tooltip", chart);
        const hitBox = hit.getBBox();
        const step = hitBox.width / Math.max(values.length - 1, 1);
        const x = hitBox.x + step * bounded;
        const maxValue = Math.max(...values, 1) * 1.12;
        const y = hitBox.y + hitBox.height - (values[bounded] / maxValue) * hitBox.height;
        const svgBox = svg.getBoundingClientRect();
        const scaleX = svgBox.width / 920;
        const scaleY = svgBox.height / Number(svg.getAttribute("viewBox").split(" ")[3]);
        $("line", crosshair).setAttribute("x1", x);
        $("line", crosshair).setAttribute("x2", x);
        $("circle", crosshair).setAttribute("cx", x);
        $("circle", crosshair).setAttribute("cy", y);
        crosshair.hidden = false;
        tooltip.innerHTML = `<span class="tooltip-label"></span><strong></strong><span class="tooltip-series"><i></i>成功与失败请求合计</span>`;
        $(".tooltip-label", tooltip).textContent = period.labels[bounded];
        $("strong", tooltip).textContent = `${number(values[bounded])} 次请求`;
        tooltip.hidden = false;
        const chartBox = chart.getBoundingClientRect();
        const pointerLeft = clientX === undefined ? x * scaleX : clientX - chartBox.left;
        tooltip.style.left = `${Math.max(12, Math.min(chartBox.width - 178, pointerLeft + 14))}px`;
        tooltip.style.top = `${Math.max(8, y * scaleY - 62)}px`;
        chart.setAttribute("aria-label", `${period.labels[bounded]}，${number(values[bounded])} 次请求。使用左右方向键查看其他数据点。`);
      };
      const hide = () => {
        $(".chart-crosshair", chart).hidden = true;
        $(".chart-tooltip", chart).hidden = true;
      };
      chart.addEventListener("pointermove", (event) => {
        const box = chart.getBoundingClientRect();
        const ratio = (event.clientX - box.left - 64 * (box.width / 920)) / ((920 - 84) * (box.width / 920));
        showPoint(Math.round(ratio * (values.length - 1)), event.clientX);
      });
      chart.addEventListener("pointerleave", hide);
      chart.addEventListener("focus", () => showPoint(state.chartIndex));
      chart.addEventListener("blur", hide);
      chart.addEventListener("keydown", (event) => {
        if (event.key === "ArrowRight" || event.key === "ArrowLeft") {
          event.preventDefault();
          showPoint(state.chartIndex + (event.key === "ArrowRight" ? 1 : -1));
        }
        if (event.key === "Escape") hide();
      });
    });
  }

  function modelBars() {
    const factor = scopeFactor();
    const items = [
      ["gpt-4.1-mini", 326420, "42.8%"], ["claude-sonnet-4-5", 184260, "24.2%"], ["deepseek-v3", 118640, "15.6%"], ["gemini-2.5-flash", 82420, "10.8%"], ["qwen-max", 50826, "6.6%"]
    ].filter(([model]) => state.modelFilter === "all" || model === state.modelFilter);
    const total = 762566 * factor;
    return `<div class="bar-list">${items.length ? items.map(([name, value, share]) => {
      const scaled = Math.round(value * factor);
      return `<div class="bar-row"><div class="bar-label"><span>${name}</span><strong>${money(scaled / 100, 2)}</strong></div><div class="bar-track" aria-hidden="true"><div class="bar-fill" style="width:${Math.max(3, scaled / (total || 1) * 100)}%"></div></div><div class="bar-meta"><span>${number(Math.round(scaled * 12.8))} 次请求</span><span>${share}</span></div></div>`;
    }).join("") : emptyState("暂无模型消费", "当前模型与渠道组合下没有模拟记录。")}</div>`;
  }

  viewRenderers.overview = () => {
    const period = data.periods[state.period];
    const factor = scopeFactor();
    const requests = Math.round(period.values.reduce((sum, value) => sum + value, 0) * factor);
    const failed = scopedLogs().filter((log) => log.status >= 400);
    const visibleChannels = data.channels.filter((channel) => state.channelFilter === "all" || channel.name === state.channelFilter);
    return `${pageHeading("运行总览", "统一掌握 API 流量、服务质量、消费与渠道健康。", `${actionButton("导出报表", "export", { icon: "download" })}${actionButton("创建 API 密钥", "create-key", { primary: true, icon: "plus" })}`)}
      <div class="prototype-notice">${icon("info")}高保真交互原型 · 页面数据为模拟数据，不连接生产环境。</div>
      ${sharedFilters()}
      <section class="metric-grid" aria-label="核心指标">
        <article class="metric-card"><div class="metric-label">总请求数 ${icon("logs")}</div><strong class="metric-value">${number(requests)}</strong><div class="metric-note">${percentDelta(requests, period.previous.requests * factor)}较上一周期</div></article>
        <article class="metric-card"><div class="metric-label">请求成功率 ${icon("check-circle")}</div><strong class="metric-value">${period.success.toFixed(2)}%</strong><div class="metric-note">${percentDelta(period.success, period.previous.success)}较上一周期</div></article>
        <article class="metric-card"><div class="metric-label">平均延迟 ${icon("clock")}</div><strong class="metric-value">${number(period.latency)} <small>ms</small></strong><div class="metric-note">${percentDelta(period.latency, period.previous.latency, true)}较上一周期</div></article>
        <article class="metric-card"><div class="metric-label">记录消费 ${icon("wallet")}</div><strong class="metric-value">${money(period.cost * factor)}</strong><div class="metric-note">${percentDelta(period.cost, period.previous.cost)}按请求发生时价格记录</div></article>
      </section>
      <div class="dashboard-grid dashboard-grid-wide">
        ${panel("请求量趋势", requestChart(), { description: `${period.label} · 成功与失败请求合计`, actions: `<span class="series-key"><i></i>请求数</span>` })}
        ${panel("渠道健康", `<div class="health-list">${visibleChannels.map((channel) => `<button class="health-row" type="button" data-action="channel-detail" data-id="${channel.id}"><span class="health-indicator health-${channel.status}"></span><span class="health-main"><strong>${escapeHTML(channel.name)}</strong><span>${channel.success.toFixed(2)}% 成功率</span></span><span class="health-latency">${number(channel.latency)} ms</span>${icon("chevron-right")}</button>`).join("") || emptyState("无匹配渠道", "请调整渠道筛选。")}</div>`, { description: "最近 15 分钟探测与请求表现", footer: `<button class="btn-link" data-route="channels">管理全部渠道 ${icon("arrow-right")}</button>` })}
      </div>
      <div class="dashboard-grid">
        ${panel("模型消费排行", modelBars(), { description: "按记录消费排序 · 非上游采购成本", footer: `<button class="btn-link" data-route="analytics">查看完整调用分析 ${icon("arrow-right")}</button>` })}
        ${panel("最近异常请求", table(["时间", "模型 / 渠道", "状态", "操作"], failed.slice(0, 4).map((log) => `<tr><td>${log.time.slice(11)}</td><td><strong>${log.model}</strong><span class="cell-secondary">${escapeHTML(log.channel)}</span></td><td><span class="http-status http-error">${log.status}</span> ${escapeHTML(log.result)}</td><td><button class="btn-link" data-action="log-detail" data-id="${log.id}">查看详情</button></td></tr>`), { label: "最近异常请求" }), { flush: true, footer: `<button class="btn-link" data-route="logs">进入使用日志 ${icon("arrow-right")}</button>` })}
      </div>`;
  };

  viewRenderers.playground = () => `${pageHeading("Playground", "在发送生产请求前验证模型、密钥和基础参数。", actionButton("查看首请求指南", "navigate", { value: "quickstart", icon: "book" }))}
    <div class="alert alert-info">${icon("info")}<div><strong>本地模拟模式</strong><p>此原型不会发送网络请求或产生费用。生产环境将由真实模型服务返回结果。</p></div></div>
    <div class="playground-layout"><aside class="panel playground-settings"><div class="panel-header"><h2>请求配置</h2></div><div class="panel-body form-stack">
      <label class="field"><span>API 密钥</span><select id="playground-key" class="select">${data.keys.filter((key) => key.status === "active").map((key) => `<option>${escapeHTML(key.name)}</option>`).join("")}</select></label>
      <label class="field"><span>模型</span><select id="playground-model" class="select">${data.models.filter((model) => model.type === "文本" && model.status === "active").map((model) => `<option>${model.id}</option>`).join("")}</select></label>
      <label class="field"><span>系统提示词</span><textarea id="playground-system" class="textarea" rows="4">你是企业 API 接入助手，请简洁回答。</textarea></label>
      <label class="field"><span>温度 <output id="temperature-output">0.7</output></span><input id="playground-temperature" type="range" min="0" max="2" step="0.1" value="0.7"></label>
      <label class="check-row"><input type="checkbox" checked><span>流式响应</span></label>
      <div class="request-summary"><span>接口</span><code>POST /v1/chat/completions</code><span>超时</span><strong>30 秒</strong></div>
    </div></aside>
    <section class="panel chat-panel"><div class="panel-header"><div><h2>会话</h2><p>仅保留在当前浏览器页面</p></div><button class="btn btn-sm" data-action="clear-chat">清空会话</button></div><div class="chat-messages" id="chat-messages" aria-live="polite">${state.playgroundMessages.map((message) => `<div class="message message-${message.role}"><span class="message-role">${message.role === "user" ? "你" : "模型"}</span><p>${escapeHTML(message.text)}</p></div>`).join("")}</div>
      <form id="playground-form" class="chat-composer"><label class="sr-only" for="playground-input">输入测试消息</label><textarea id="playground-input" class="textarea" rows="3" placeholder="输入一条测试消息，例如：解释什么是 API 网关。" required></textarea><div class="composer-footer"><span>Enter 发送 · Shift + Enter 换行</span><button class="btn btn-primary" type="submit">${icon("send")}发送测试</button></div></form>
    </section></div>`;

  viewRenderers.keys = () => {
    const filtered = data.keys.filter((key) => matchesText([key.name, key.prefix], "keys-query") && ((state.filters["keys-status"] || "all") === "all" || key.status === state.filters["keys-status"]));
    return `${pageHeading("API 密钥", "管理应用访问凭据、额度、可用模型与网络安全边界。", `${actionButton("连接信息", "connection-info", { icon: "code" })}${actionButton("创建 API 密钥", "create-key", { primary: true, icon: "plus" })}`)}
      <div class="alert alert-info">${icon("shield")}<div><strong>密钥仅在创建时完整展示一次</strong><p>列表只显示密钥前缀。API 密钥用于应用调用，与个人访问令牌（PAT）用途不同。</p></div></div>
      <div class="filter-bar">${filterText("keys-query", "搜索名称或密钥前缀")}${selectFilter("keys-status", "密钥状态", [{ value: "all", label: "全部状态" }, { value: "active", label: "启用" }, { value: "disabled", label: "停用" }])}<span class="filter-spacer"></span>${actionButton("刷新", "refresh", { small: true, icon: "refresh" })}</div>
      ${panel("密钥列表", table(["名称 / 密钥", "分组", "模型限制", "已用 / 总额度", "到期时间", "最近使用", "状态", "操作"], filtered.map((key) => `<tr><td><strong>${escapeHTML(key.name)}</strong><span class="cell-code">${escapeHTML(key.prefix)}</span></td><td>${escapeHTML(key.group)}</td><td>${escapeHTML(key.models)}</td><td>${escapeHTML(key.quota)}</td><td>${key.expiry}</td><td>${key.lastUsed}</td><td>${statusBadge(key.status)}</td><td><div class="row-actions"><button class="icon-button" data-action="edit-key" data-id="${key.id}" aria-label="编辑 ${escapeHTML(key.name)}">${icon("edit")}</button><button class="icon-button" data-action="toggle-key" data-id="${key.id}" aria-label="${key.status === "active" ? "停用" : "启用"} ${escapeHTML(key.name)}">${icon(key.status === "active" ? "pause" : "play")}</button><button class="icon-button" data-action="delete-key" data-id="${key.id}" aria-label="删除 ${escapeHTML(key.name)}">${icon("trash")}</button></div></td></tr>`), { label: "API 密钥列表" }), { flush: true, footer: pagination(filtered.length) })}`;
  };

  viewRenderers.models = () => {
    const filtered = data.models.filter((model) => matchesText([model.id, model.vendor, model.type], "models-query") && ((state.filters["models-type"] || "all") === "all" || model.type === state.filters["models-type"]));
    let content;
    if (state.modelTab === "vendors") {
      const vendors = [...new Set(data.models.map((model) => model.vendor))];
      content = table(["供应商", "模型数", "可用渠道", "支持类型", "管理"], vendors.map((vendor) => {
        const models = data.models.filter((model) => model.vendor === vendor);
        return `<tr><td><strong>${vendor}</strong></td><td>${models.length}</td><td>${data.channels.filter((channel) => channel.vendor.includes(vendor) || (vendor === "OpenAI" && channel.vendor === "Azure OpenAI")).length}</td><td>${[...new Set(models.map((model) => model.type))].join("、")}</td><td><button class="btn-link" data-action="vendor-detail" data-id="${vendor}">查看供应商</button></td></tr>`;
      }), { label: "模型供应商" });
    } else if (state.modelTab === "deployments") {
      content = table(["模型", "绑定渠道", "路由范围", "接口协议", "状态"], data.models.slice(0, 7).map((model) => `<tr><td><strong>${model.id}</strong></td><td>${model.channels} 个</td><td>${model.channels > 2 ? "多渠道调度" : "指定渠道"}</td><td><span class="cell-secondary">${model.endpoints}</span></td><td>${statusBadge(model.status)}</td></tr>`), { label: "模型部署关系" });
    } else {
      content = table(["模型", "供应商", "类型", "输入价 / 1M tokens", "输出价 / 1M tokens", "部署", "状态", "操作"], filtered.map((model) => `<tr><td><strong>${model.id}</strong><span class="cell-secondary">${model.context}</span></td><td>${model.vendor}</td><td>${model.type}</td><td>${model.input === null ? "按次 / 分辨率" : money(model.input)}</td><td>${model.output === null ? "—" : money(model.output)}</td><td>${model.channels} 个渠道</td><td>${statusBadge(model.status)}</td><td><button class="btn-link" data-action="model-detail" data-id="${model.id}">详情与定价</button></td></tr>`), { label: "模型目录" });
    }
    return `${pageHeading("模型与定价", "统一维护模型元数据、供应商能力、部署关系与调用价格。", `${actionButton("同步模型", "sync-models", { icon: "refresh" })}${actionButton("新增模型", "create-model", { primary: true, icon: "plus" })}`)}
      ${tabs([{ id: "catalog", label: "模型目录" }, { id: "vendors", label: "供应商" }, { id: "deployments", label: "部署关系" }], state.modelTab, "model-tab")}
      <div class="filter-bar">${filterText("models-query", "搜索模型或供应商")}${selectFilter("models-type", "模型类型", [{ value: "all", label: "全部类型" }, ...["文本", "多模态", "向量", "图像"].map((value) => ({ value, label: value }))])}<span class="filter-meta">价格为模拟人民币展示价，实际以系统配置为准</span></div>
      ${panel(state.modelTab === "catalog" ? "模型目录" : state.modelTab === "vendors" ? "供应商能力" : "模型部署关系", content, { flush: true, footer: pagination(filtered.length) })}`;
  };

  viewRenderers.channels = () => {
    const filtered = data.channels.filter((channel) => matchesText([channel.name, channel.vendor, channel.type], "channels-query") && ((state.filters["channels-status"] || "all") === "all" || channel.status === state.filters["channels-status"]));
    return `${pageHeading("渠道与请求策略", "管理上游连接、模型映射、调度权重与请求处理规则。", `${actionButton("请求处理配置", "request-policies", { icon: "settings" })}${actionButton("新增渠道", "create-channel", { primary: true, icon: "plus" })}`)}
      <div class="alert alert-warning">${icon("alert")}<div><strong>2 个渠道需要关注</strong><p>Azure 日本东部延迟升高；Google AI 亚太出现上游限流。渠道记录消费不等于上游采购成本。</p></div></div>
      <div class="filter-bar">${filterText("channels-query", "搜索渠道、供应商或类型")}${selectFilter("channels-status", "渠道状态", [{ value: "all", label: "全部状态" }, { value: "active", label: "正常" }, { value: "degraded", label: "性能波动" }])}<span class="filter-spacer"></span>${actionButton("测试全部", "test-all-channels", { small: true, icon: "zap" })}</div>
      ${panel("上游渠道", table(["渠道", "类型 / 区域", "模型", "优先级 / 权重", "成功率", "平均延迟", "状态", "操作"], filtered.map((channel) => `<tr><td><strong>${escapeHTML(channel.name)}</strong><span class="cell-secondary">ID ${channel.id} · 最近测试 ${channel.lastTest.slice(11)}</span></td><td>${channel.type}<span class="cell-secondary">${channel.region}</span></td><td>${channel.models}</td><td>${channel.priority} / ${channel.weight}</td><td>${channel.success.toFixed(2)}%</td><td>${channel.latency} ms</td><td>${statusBadge(channel.status)}</td><td><div class="row-actions"><button class="btn btn-sm" data-action="test-channel" data-id="${channel.id}">${icon("zap")}测试</button><button class="icon-button" data-action="channel-detail" data-id="${channel.id}" aria-label="查看 ${escapeHTML(channel.name)}">${icon("chevron-right")}</button></div></td></tr>`), { label: "渠道列表" }), { flush: true, footer: pagination(filtered.length) })}`;
  };

  viewRenderers.analytics = () => {
    if (state.analyticsTab === "flow") {
      return `${pageHeading("调用分析", "从模型、渠道链路与用户维度定位流量变化。", actionButton("导出分析", "export", { icon: "download" }))}${tabs([{ id: "models", label: "模型分析" }, { id: "flow", label: "渠道链路" }, { id: "users", label: "用户分析" }], state.analyticsTab, "analytics-tab")}${sharedFilters()}
        <div class="dashboard-grid">${panel("请求调度链路", `<div class="flow-diagram"><div><span>客户端请求</span><strong>128,428</strong></div>${icon("arrow-right")}<div><span>网关鉴权</span><strong>128,401</strong></div>${icon("arrow-right")}<div><span>渠道调度</span><strong>128,376</strong></div>${icon("arrow-right")}<div><span>成功响应</span><strong>128,272</strong></div></div><div class="alert alert-info">${icon("info")}<p>同一请求可能因跨组重试访问多个上游；链路计数用于定位阶段损耗，不等于上游采购账单。</p></div>`, { description: "当前筛选范围内的阶段转化" })}${panel("渠道调用分布", table(["渠道", "请求数", "成功率", "平均延迟", "记录消费"], data.channels.map((channel, index) => `<tr><td><strong>${channel.name}</strong></td><td>${number(42620 - index * 4380)}</td><td>${channel.success.toFixed(2)}%</td><td>${channel.latency} ms</td><td>${money(1840 - index * 180)}</td></tr>`), { label: "渠道调用分布" }), { flush: true })}</div>`;
    }
    if (state.analyticsTab === "users") {
      return `${pageHeading("调用分析", "从模型、渠道链路与用户维度定位流量变化。", actionButton("导出分析", "export", { icon: "download" }))}${tabs([{ id: "models", label: "模型分析" }, { id: "flow", label: "渠道链路" }, { id: "users", label: "用户分析" }], state.analyticsTab, "analytics-tab")}${sharedFilters()}
        ${panel("用户调用排行", table(["用户", "主要分组", "请求数", "成功率", "Token 总量", "记录消费", "操作"], data.users.slice(3).concat([{ account: "li.na", group: "企业客户" }, { account: "wang.fang", group: "默认分组" }, { account: "chen.yu", group: "企业客户" }]).map((user, index) => `<tr><td><strong>${user.account}</strong></td><td>${user.group}</td><td>${number(32840 - index * 5280)}</td><td>${(99.96 - index * 0.08).toFixed(2)}%</td><td>${number(28420000 - index * 4280000)}</td><td>${money(2842.60 - index * 420.2)}</td><td><button class="btn-link" data-action="user-usage" data-id="${user.account}">查看用量</button></td></tr>`), { label: "用户调用排行" }), { flush: true })}`;
    }
    return `${pageHeading("调用分析", "从模型、渠道链路与用户维度定位流量变化。", actionButton("导出分析", "export", { icon: "download" }))}${tabs([{ id: "models", label: "模型分析" }, { id: "flow", label: "渠道链路" }, { id: "users", label: "用户分析" }], state.analyticsTab, "analytics-tab")}${sharedFilters()}
      <div class="dashboard-grid dashboard-grid-wide">${panel("模型请求趋势", requestChart(), { description: "单一系列：全部请求 · 可切换数据表", actions: `<span class="series-key"><i></i>请求数</span>` })}${panel("消费结构", modelBars(), { description: "按模型记录消费排序" })}</div>
      ${panel("模型调用明细", table(["模型", "请求数", "成功率", "平均延迟", "输入 Tokens", "输出 Tokens", "记录消费"], data.models.slice(0, 6).filter((model) => state.modelFilter === "all" || model.id === state.modelFilter).map((model, index) => `<tr><td><strong>${model.id}</strong></td><td>${number(42860 - index * 4820)}</td><td>${(99.96 - index * 0.07).toFixed(2)}%</td><td>${642 + index * 106} ms</td><td>${number(28420000 - index * 2860000)}</td><td>${number(8240000 - index * 764000)}</td><td>${money(1842.60 - index * 210.4)}</td></tr>`), { label: "模型调用明细" }), { flush: true })}`;
  };

  function logRows(logs) {
    return logs.map((log) => `<tr><td><span class="cell-code">${log.id}</span><span class="cell-secondary">${log.time}</span></td><td>${log.user}<span class="cell-secondary">${escapeHTML(log.token)}</span></td><td><strong>${log.model}</strong><span class="cell-secondary">${escapeHTML(log.channel)}</span></td><td>${number(log.prompt + log.completion)}<span class="cell-secondary">输入 ${number(log.prompt)} · 输出 ${number(log.completion)}</span></td><td>${money(log.cost, 4)}</td><td>${number(log.latency)} ms</td><td><span class="http-status ${log.status >= 400 ? "http-error" : "http-success"}">${log.status}</span><span class="cell-secondary">${log.result}</span></td><td><button class="btn-link" data-action="log-detail" data-id="${log.id}">详情</button></td></tr>`);
  }

  viewRenderers.logs = () => {
    const filtered = data.logs.filter((log) => log.type === state.logTab && matchesText([log.id, log.user, log.model, log.token], "logs-query") && ((state.filters["logs-result"] || "all") === "all" || (state.filters["logs-result"] === "error" ? log.status >= 400 : log.status < 400)));
    return `${pageHeading("使用日志", "检索通用、绘图和异步任务请求，追踪模型调用结果。", `${actionButton("导出日志", "export", { icon: "download" })}${actionButton("审计日志", "navigate", { value: "audit", icon: "shield" })}`)}
      ${tabs([{ id: "common", label: "通用调用" }, { id: "drawing", label: "绘图任务" }, { id: "task", label: "异步任务" }], state.logTab, "log-tab")}
      <div class="filter-bar">${filterText("logs-query", "请求 ID、用户、模型或密钥")}${selectFilter("logs-result", "请求结果", [{ value: "all", label: "全部结果" }, { value: "success", label: "成功 / 已受理" }, { value: "error", label: "失败" }])}<label class="field date-field"><span class="sr-only">开始时间</span><input class="input" type="date" value="2026-12-09" aria-label="开始日期"></label><span class="filter-meta">Asia/Shanghai</span></div>
      ${panel("请求记录", table(["请求 ID / 时间", "用户 / 密钥", "模型 / 渠道", "Tokens", "记录消费", "耗时", "结果", "操作"], logRows(filtered), { label: "使用日志" }), { flush: true, footer: pagination(filtered.length) })}`;
  };

  viewRenderers.audit = () => {
    const filtered = data.auditLogs.filter((log) => matchesText([log.actor, log.action, log.target, log.ip], "audit-query") && ((state.filters["audit-result"] || "all") === "all" || log.result === state.filters["audit-result"]));
    return `${pageHeading("审计日志", "独立记录管理操作与访问行为，支持安全追溯。", actionButton("导出审计记录", "export", { icon: "download" }))}
      <div class="alert alert-info">${icon("shield")}<div><strong>审计日志与 API 使用日志分开存储与检索</strong><p>此视图不包含模型提示词；敏感操作以服务端实际鉴权结果为准。</p></div></div>
      <div class="filter-bar">${filterText("audit-query", "操作者、动作、对象或 IP")}${selectFilter("audit-result", "操作结果", [{ value: "all", label: "全部结果" }, { value: "成功", label: "成功" }, { value: "拒绝", label: "拒绝" }])}<span class="filter-meta">保留策略：180 天（模拟配置）</span></div>
      ${panel("管理操作记录", table(["时间", "操作者", "操作", "对象", "来源 IP", "结果", "详情"], filtered.map((log) => `<tr><td>${log.time}</td><td><strong>${log.actor}</strong></td><td>${log.action}</td><td>${log.target}</td><td><code>${log.ip}</code></td><td>${statusBadge(log.result === "成功" ? "success" : "failed", log.result)}</td><td><button class="btn-link" data-action="audit-detail" data-id="${log.time}">查看</button></td></tr>`), { label: "审计日志" }), { flush: true, footer: pagination(filtered.length) })}`;
  };

  viewRenderers.organizations = () => {
    const filtered = data.organizations.filter((org) => matchesText([org.id, org.name], "organizations-query") && ((state.filters["organizations-status"] || "all") === "all" || org.status === state.filters["organizations-status"]));
    return `${pageHeading("组织管理", "管理组织成员、用量、账单快照与 Root 专属优惠。", actionButton("新建组织", "create-organization", { primary: true, icon: "plus" }))}
      <div class="alert alert-info">${icon("info")}<div><strong>组织用于归属、用量和账务协作</strong><p>组织没有独立余额或组织 API 密钥。暂停组织不代表正在执行的请求会被自动冻结。</p></div></div>
      <div class="filter-bar">${filterText("organizations-query", "搜索组织名称或 ID")}${selectFilter("organizations-status", "组织状态", [{ value: "all", label: "全部状态" }, { value: "active", label: "正常" }, { value: "suspended", label: "已暂停" }])}</div>
      ${panel("组织列表", table(["组织", "成员", "本月记录消费", "最近更新", "状态", "操作"], filtered.map((org) => `<tr><td><strong>${escapeHTML(org.name)}</strong><span class="cell-code">${org.id}</span></td><td>${org.members}</td><td>${money(org.monthCost)}</td><td>${org.updated}</td><td>${statusBadge(org.status)}</td><td><button class="btn-link" data-action="organization-detail" data-id="${org.id}">管理组织 ${icon("arrow-right")}</button></td></tr>`), { label: "组织列表" }), { flush: true, footer: pagination(filtered.length) })}`;
  };

  function organizationTabContent() {
    if (state.orgTab === "billing") {
      return `${panel("2026 年 12 月用量", `<div class="metric-grid metric-grid-three"><article class="metric-card"><div class="metric-label">组织请求数</div><strong class="metric-value">1,284,620</strong></article><article class="metric-card"><div class="metric-label">确认消费</div><strong class="metric-value">${money(28642.80)}</strong></article><article class="metric-card"><div class="metric-label">参与计费成员</div><strong class="metric-value">4</strong></article></div><div class="alert alert-info">${icon("info")}<p>组织用量按成员计费归属汇总，不展示组织余额。历史记录保持请求发生时的价格。</p></div>`, { description: "统计截至 2026-12-09 10:30 · Asia/Shanghai" })}`;
    }
    if (state.orgTab === "invoice") return organizationInvoices(true);
    if (state.orgTab === "logs") {
      return panel("组织使用日志", table(["时间", "成员", "模型", "Tokens", "记录消费", "结果"], data.logs.slice(0, 5).map((log) => `<tr><td>${log.time}</td><td>${log.user}</td><td>${log.model}</td><td>${number(log.prompt + log.completion)}</td><td>${money(log.cost, 4)}</td><td>${log.status}</td></tr>`), { label: "组织使用日志" }), { flush: true });
    }
    if (state.orgTab === "discount") {
      return panel("组织优惠", `<div class="alert alert-warning">${icon("shield")}<div><strong>Root 专属配置</strong><p>优惠调整只影响生效后的新消费记录，不重算历史账单。</p></div></div><form id="discount-form" class="form-stack"><label class="field"><span>模型分组</span><select class="select"><option>企业客户</option><option>默认分组</option></select></label><label class="field"><span>折扣率</span><div class="input-suffix"><input class="input" type="number" min="0" max="100" value="85" required><span>%</span></div></label><label class="field"><span>生效时间</span><input class="input" type="datetime-local" value="2027-01-01T00:00"></label><div><button class="btn btn-primary" type="submit">保存优惠配置</button></div></form>`, { description: "按模型分组配置组织折扣" });
    }
    return panel("组织成员", table(["成员", "组织角色", "加入时间", "计费起始", "本月消费", "状态", "操作"], data.members.map((member) => `<tr><td><strong>${member.name}</strong><span class="cell-secondary">${member.account}</span></td><td><span class="badge">${member.role}</span></td><td>${member.joined}</td><td>${member.billingStart}</td><td>${money(member.cost)}</td><td>${statusBadge(member.status)}</td><td><button class="btn-link" data-action="edit-member" data-id="${member.account}">${member.status === "removed" ? "查看记录" : "调整角色"}</button></td></tr>`), { label: "组织成员" }), { flush: true, footer: pagination(data.members.length) });
  }

  viewRenderers["organization-detail"] = () => `${pageHeading("星澜科技", "ORG-2026-001 · 组织管理详情", `${actionButton("返回组织列表", "navigate", { value: "organizations", icon: "arrow-left" })}${actionButton("添加成员", "add-member", { primary: true, icon: "plus" })}`)}
    <div class="summary-strip"><div><span>组织状态</span>${statusBadge("active")}</div><div><span>成员</span><strong>5 人</strong></div><div><span>创建时间</span><strong>2026-01-12</strong></div><div><span>本月记录消费</span><strong>${money(28642.80)}</strong></div></div>
    ${tabs([{ id: "members", label: "成员" }, { id: "billing", label: "用量" }, { id: "invoice", label: "账单" }, { id: "logs", label: "日志" }, { id: "discount", label: "优惠（Root）" }], state.orgTab, "org-tab")}${organizationTabContent()}`;

  function organizationInvoices(admin = false) {
    const invoices = [
      { id: "INV-2026-11-ORG001", period: "2026-11", version: "v2 · 已确认", coverage: "完整账期", amount: 82420.60, generated: "2026-12-01 02:00" },
      { id: "INV-2026-10-ORG001", period: "2026-10", version: "v1 · 已确认", coverage: "完整账期", amount: 76842.20, generated: "2026-11-01 02:00" },
      { id: "INV-2026-09-ORG001", period: "2026-09", version: "v1 · 已确认", coverage: "完整账期", amount: 64208.40, generated: "2026-10-01 02:00" }
    ];
    return `${admin ? "" : pageHeading("我的组织账单", "星澜科技 · 查看已确认消费与可追溯账单快照。", actionButton("导出当前账单", "export", { icon: "download" }))}
      <div class="alert alert-info">${icon("receipt")}<div><strong>组织账单是消费快照，不是税务发票</strong><p>不包含发票抬头、税号或开票流程。金额以生成时确认的成员归属与历史消费为准。</p></div></div>
      <section class="metric-grid metric-grid-three"><article class="metric-card"><div class="metric-label">当前账期已确认消费</div><strong class="metric-value">${money(28642.80)}</strong><div class="metric-note">2026-12-01 至 2026-12-09 10:30</div></article><article class="metric-card"><div class="metric-label">上一账期</div><strong class="metric-value">${money(82420.60)}</strong><div class="metric-note">2026-11 · v2 已确认</div></article><article class="metric-card"><div class="metric-label">当前账期状态</div><strong class="metric-value metric-value-text">累计中</strong><div class="metric-note">账期结束后生成完整快照</div></article></section>
      ${panel("历史账单快照", table(["账期", "账单编号", "版本", "覆盖范围", "确认消费", "生成时间", "操作"], invoices.map((invoice) => `<tr><td><strong>${invoice.period}</strong></td><td><code>${invoice.id}</code></td><td>${invoice.version}</td><td>${invoice.coverage}</td><td>${money(invoice.amount)}</td><td>${invoice.generated}</td><td><button class="btn-link" data-action="invoice-detail" data-id="${invoice.id}">查看快照</button></td></tr>`), { label: "组织账单快照" }), { flush: true })}`;
  }

  viewRenderers.usage = () => `${pageHeading("我的组织用量", "星澜科技 · 查看当前账号可见的组织消费与成员归属。", actionButton("导出用量", "export", { icon: "download" }))}
    <div class="filter-bar"><div class="segments"><button class="active" type="button">2026 年 12 月</button><button type="button" data-action="toast" data-value="历史完整账期请从“我的组织账单”查看">2026 年 11 月</button></div><span class="filter-meta">统计截至 2026-12-09 10:30 · Asia/Shanghai</span></div>
    <section class="metric-grid metric-grid-three"><article class="metric-card"><div class="metric-label">组织请求数</div><strong class="metric-value">1,284,620</strong><div class="metric-note">仅统计已归属组织的成员请求</div></article><article class="metric-card"><div class="metric-label">确认消费</div><strong class="metric-value">${money(28642.80)}</strong><div class="metric-note">不是组织余额或预付款</div></article><article class="metric-card"><div class="metric-label">我的组织角色</div><strong class="metric-value metric-value-text">Admin</strong><div class="metric-note">可查看成员、账单与组织日志</div></article></section>
    <div class="dashboard-grid">${panel("成员消费", table(["成员", "请求数", "输入 Tokens", "输出 Tokens", "记录消费"], data.members.filter((member) => member.status === "active").map((member, index) => `<tr><td><strong>${member.name}</strong><span class="cell-secondary">${member.account}</span></td><td>${number(428620 - index * 68420)}</td><td>${number(28420000 - index * 3860000)}</td><td>${number(8240000 - index * 1020000)}</td><td>${money(member.cost)}</td></tr>`), { label: "组织成员消费" }), { flush: true })}${panel("归属说明", `<div class="step-list"><div><span>1</span><div><strong>请求发生时确认成员归属</strong><p>成员加入前的个人请求不会追溯计入组织。</p></div></div><div><span>2</span><div><strong>保留历史价格</strong><p>优惠或模型价格调整不会重算已记录消费。</p></div></div><div><span>3</span><div><strong>账期结束形成快照</strong><p>快照带版本与覆盖范围，供后续对账核查。</p></div></div></div>`)}</div>`;

  viewRenderers.invoice = () => organizationInvoices(false);

  viewRenderers.reconciliation = () => {
    let content;
    if (state.reconcileTab === "channel") {
      content = table(["渠道", "请求记录数", "成功请求", "记录消费", "上游成本", "覆盖范围"], data.channels.filter((channel) => matchesText([channel.name, channel.vendor, channel.type], "reconcile-query")).map((channel, index) => `<tr><td><strong>${channel.name}</strong></td><td>${number(42860 - index * 4280)}</td><td>${number(42120 - index * 4240)}</td><td>${money(6842.2 - index * 640.4)}</td><td><span class="badge">未接入</span></td><td>2026-12-01 至 12-09</td></tr>`), { label: "渠道账单核对" });
    } else if (state.reconcileTab === "transactions") {
      content = table(["交易编号", "时间", "类型", "关联对象", "金额", "状态"], data.transactions.filter((transaction) => matchesText([transaction.id, transaction.type, transaction.detail], "reconcile-query")).map((transaction) => `<tr><td><code>${transaction.id}</code></td><td>${transaction.time}</td><td>${transaction.type}</td><td>${transaction.detail}</td><td class="amount ${transaction.amount > 0 ? "amount-positive" : ""}">${transaction.amount > 0 ? "+" : ""}${money(transaction.amount, 4)}</td><td>${transaction.status}</td></tr>`), { label: "客户交易明细" });
    } else {
      content = table(["客户 / 组织", "请求记录数", "确认消费", "优惠后金额", "账期覆盖", "快照状态", "操作"], data.organizations.filter((org) => matchesText([org.id, org.name], "reconcile-query")).slice(0, 3).map((org, index) => `<tr><td><strong>${org.name}</strong><span class="cell-secondary">${org.id}</span></td><td>${number(1284620 - index * 284200)}</td><td>${money(org.monthCost)}</td><td>${money(org.monthCost * 0.85)}</td><td>2026-12-01 至 12-09</td><td><span class="badge badge-info">账期累计中</span></td><td><button class="btn-link" data-action="organization-detail" data-id="${org.id}">核查明细</button></td></tr>`), { label: "客户账单" });
    }
    return `${pageHeading("客户对账", "核对客户账单、渠道请求记录和交易明细，保持数据口径可追溯。", actionButton("导出对账数据", "export", { icon: "download" }))}
      <div class="filter-bar"><label class="field"><span class="sr-only">对账月份</span><input class="input" type="month" value="2026-12" aria-label="对账月份"></label>${filterText("reconcile-query", "搜索客户、组织或交易编号")}<span class="filter-meta">Asia/Shanghai · 已落库记录</span></div>
      <div class="alert alert-warning">${icon("info")}<div><strong>当前账期仍在累计，不是最终结算快照</strong><p>渠道侧展示的是平台记录消费，不代表上游供应商采购成本；上游成本未接入时明确显示“未接入”。</p></div></div>
      ${tabs([{ id: "customer", label: "客户账单" }, { id: "channel", label: "渠道记录" }, { id: "transactions", label: "交易明细" }], state.reconcileTab, "reconcile-tab")}${panel("对账明细 · 2026 年 12 月", content, { flush: true, footer: pagination(state.reconcileTab === "customer" ? data.organizations.filter((org) => matchesText([org.id, org.name], "reconcile-query")).slice(0, 3).length : state.reconcileTab === "channel" ? data.channels.filter((channel) => matchesText([channel.name, channel.vendor, channel.type], "reconcile-query")).length : data.transactions.filter((transaction) => matchesText([transaction.id, transaction.type, transaction.detail], "reconcile-query")).length) })}`;
  };

  viewRenderers.wallet = () => `${pageHeading("个人钱包", "管理个人账户余额、充值、订阅与交易记录。", `${actionButton("兑换码", "redeem", { icon: "receipt" })}${actionButton("账户充值", "top-up", { primary: true, icon: "plus" })}`)}
    <div class="wallet-grid"><section class="wallet-balance"><span>可用余额</span><strong>${money(8420.34)}</strong><p>Raw Quota：4,210,167.90 <button class="btn-link" data-action="quota-info" aria-label="了解 Raw Quota">${icon("info")}</button></p><div><span>本月消费</span><strong>${money(1864.28)}</strong></div><div><span>账户货币</span><strong>CNY · 人民币</strong></div></section>
    ${panel("当前订阅", `<div class="subscription-heading"><div><span class="badge badge-info">企业标准版</span><h3>高效接入，集中管理</h3></div><strong>¥ 199 / 月</strong></div><dl class="detail-list"><div><dt>当前周期</dt><dd>2026-12-01 至 2026-12-31</dd></div><div><dt>续费方式</dt><dd>余额自动续费</dd></div><div><dt>下次扣费</dt><dd>2027-01-01</dd></div></dl><button class="btn" data-action="manage-subscription">管理订阅</button>`)}</div>
    ${panel("交易记录", table(["交易编号 / 时间", "类型", "说明", "金额", "交易后余额", "状态"], data.transactions.map((transaction) => `<tr><td><code>${transaction.id}</code><span class="cell-secondary">${transaction.time}</span></td><td>${transaction.type}</td><td>${transaction.detail}</td><td class="amount ${transaction.amount > 0 ? "amount-positive" : ""}">${transaction.amount > 0 ? "+" : ""}${money(transaction.amount, 4)}</td><td>${money(transaction.balance, 4)}</td><td>${statusBadge("success", transaction.status)}</td></tr>`), { label: "个人钱包交易记录" }), { flush: true, footer: pagination(data.transactions.length) })}`;

  viewRenderers.users = () => {
    const filtered = data.users.filter((user) => matchesText([user.name, user.account, user.email], "users-query") && ((state.filters["users-role"] || "all") === "all" || user.role === state.filters["users-role"]));
    return `${pageHeading("用户与权限", "管理平台账号、用户分组与管理员权限矩阵。", `${actionButton("权限说明", "permission-info", { icon: "shield" })}${actionButton("新建用户", "create-user", { primary: true, icon: "plus" })}`)}
      <div class="alert alert-warning">${icon("shield")}<div><strong>权限由服务端强制执行</strong><p>菜单可见性只是体验层。管理员敏感权限变更需要二次验证，Root 权限不可由普通管理员授予。</p></div></div>
      <div class="filter-bar">${filterText("users-query", "搜索姓名、账号或邮箱")}${selectFilter("users-role", "平台角色", [{ value: "all", label: "全部角色" }, { value: "Root", label: "Root" }, { value: "Admin", label: "Admin" }, { value: "User", label: "User" }])}</div>
      ${panel("平台用户", table(["用户", "平台角色", "用户分组", "权限摘要", "最近活跃", "状态", "操作"], filtered.map((user) => `<tr><td><strong>${user.name}</strong><span class="cell-secondary">${user.account} · ${user.email}</span></td><td><span class="badge ${user.role === "Root" ? "badge-warning" : ""}">${user.role}</span></td><td>${user.group}</td><td>${user.permissions}</td><td>${user.lastActive}</td><td>${statusBadge(user.status)}</td><td><button class="btn btn-sm" data-action="edit-user" data-id="${user.id}">${icon("edit")}编辑</button></td></tr>`), { label: "平台用户列表" }), { flush: true, footer: pagination(filtered.length) })}`;
  };

  viewRenderers.resellers = () => `${pageHeading("代理商管理", "管理代理商账号、客户关系与采购结算视角。", `${actionButton("代理商工作台", "reseller-workspace", { icon: "grid" })}${actionButton("新增代理商", "create-reseller", { primary: true, icon: "plus" })}`)}
    <section class="metric-grid metric-grid-three"><article class="metric-card"><div class="metric-label">活跃代理商</div><strong class="metric-value">3</strong></article><article class="metric-card"><div class="metric-label">关联客户</div><strong class="metric-value">31</strong></article><article class="metric-card"><div class="metric-label">本月客户消费</div><strong class="metric-value">${money(82921.20)}</strong></article></section>
    ${panel("代理商列表", table(["代理商", "负责人", "客户数", "本月客户消费", "采购比例", "状态", "操作"], data.resellers.map((reseller) => `<tr><td><strong>${reseller.name}</strong><span class="cell-code">${reseller.id}</span></td><td>${reseller.owner}</td><td>${reseller.customers}</td><td>${money(reseller.monthCost)}</td><td>${reseller.ratio}</td><td>${statusBadge(reseller.status)}</td><td><button class="btn-link" data-action="reseller-detail" data-id="${reseller.id}">管理</button></td></tr>`), { label: "代理商列表" }), { flush: true, footer: pagination(data.resellers.length) })}`;

  viewRenderers.plugins = () => `${pageHeading("任务插件", "安装和维护异步任务插件，并同步至执行节点。", `${actionButton("同步全部节点", "sync-plugins", { icon: "refresh" })}${actionButton("安装插件", "install-plugin", { primary: true, icon: "plus" })}`)}
    <div class="alert alert-info">${icon("info")}<div><strong>任务插件不同于请求处理配置</strong><p>任务插件扩展异步任务类型；请求处理规则在渠道与请求策略中单独管理，不提供通用工作流编排。</p></div></div>
    <div class="plugin-grid">${data.plugins.map((plugin) => `<article class="panel plugin-card"><div class="plugin-icon">${icon("puzzle")}</div><div class="plugin-title"><div><h2>${plugin.name}</h2><code>${plugin.id} · v${plugin.version}</code></div>${statusBadge(plugin.status)}</div><p>${plugin.tasks}</p><dl class="detail-list"><div><dt>来源</dt><dd>${plugin.source}</dd></div><div><dt>节点状态</dt><dd>${plugin.nodes}</dd></div></dl><div class="plugin-actions"><button class="btn btn-sm" data-action="plugin-detail" data-id="${plugin.id}">配置</button><button class="btn btn-sm" data-action="toggle-plugin" data-id="${plugin.id}">${plugin.status === "active" ? "停用" : "启用"}</button></div></article>`).join("")}</div>`;

  const settingsSections = [
    { id: "site", label: "站点与品牌", icon: "grid", title: "站点与品牌", description: "站点名称、公告、默认语言与品牌资源。", fields: [["站点名称", "Lighting"], ["站点描述", "企业级 AI API 接入与治理平台"], ["默认语言", "简体中文"], ["服务状态公告", "全部核心服务运行正常"]] },
    { id: "auth", label: "认证与注册", icon: "shield", title: "认证与注册", description: "登录方式、注册策略与邮件身份验证。", fields: [["允许密码登录", "启用"], ["允许新用户注册", "启用"], ["注册邮箱验证", "启用"], ["个人访问令牌", "启用"]] },
    { id: "billing", label: "计费与支付", icon: "wallet", title: "计费与支付", description: "展示货币、汇率、充值与订阅基础配置。", fields: [["展示货币", "CNY · 人民币"], ["美元兑换比率", "7.20"], ["充值最低金额", "10.00"], ["订阅自动续费", "启用"]] },
    { id: "models", label: "模型配置", icon: "box", title: "模型配置", description: "模型同步、元数据与默认部署策略。", fields: [["模型元数据同步", "每日 02:00"], ["默认请求协议", "OpenAI 兼容"], ["模型价格展示", "人民币 / 1M tokens"], ["新模型默认状态", "待配置"]] },
    { id: "request", label: "请求策略", icon: "zap", title: "请求策略", description: "超时、重试、流式请求和跨组调度策略。", fields: [["上游超时", "30 秒"], ["失败重试次数", "2 次"], ["跨组重试", "按密钥配置"], ["流式空闲超时", "60 秒"]] },
    { id: "security", label: "安全与限制", icon: "shield", title: "安全与限制", description: "访问限制、敏感操作验证与审计保留。", fields: [["管理操作二次验证", "启用"], ["审计日志保留", "180 天"], ["登录失败限制", "5 次 / 15 分钟"], ["IP 白名单", "按密钥配置"]] },
    { id: "content", label: "控制台内容", icon: "edit", title: "控制台内容", description: "首页内容、帮助文档入口与页脚信息。", fields: [["控制台欢迎语", "统一接入，稳定运行"], ["首请求指南", "显示"], ["公告链接", "https://example.com/status"], ["页脚版权", "Lighting"]] },
    { id: "operations", label: "运营配置", icon: "settings", title: "运营配置", description: "任务调度、缓存清理与系统维护选项。", fields: [["账单快照生成", "每月 1 日 02:00"], ["统计数据时区", "Asia/Shanghai"], ["缓存清理", "每日 03:30"], ["节点插件同步", "手动 + 变更时"]] }
  ];

  viewRenderers.settings = () => {
    const section = settingsSections.find((item) => item.id === state.settingsSection);
    return `${pageHeading("系统设置", "集中维护站点、认证、计费、模型、安全和运营配置。")}
      <div class="settings-layout"><nav class="settings-nav" aria-label="系统设置分组">${settingsSections.map((item) => `<button class="${item.id === state.settingsSection ? "active" : ""}" data-action="settings-section" data-value="${item.id}">${icon(item.icon)}${item.label}${icon("chevron-right")}</button>`).join("")}</nav>
      ${panel(section.title, `<form id="settings-form" class="settings-form"><div class="alert alert-warning">${icon("alert")}<p>此处为配置界面原型。保存仅更新当前页面模拟状态，不修改服务端配置。</p></div><div class="settings-list">${section.fields.map(([label, value]) => `<label class="settings-field"><span>${label}</span><input class="input" name="${label}" value="${escapeHTML(value)}"></label>`).join("")}</div><div class="form-actions"><button class="btn" type="reset">重置</button><button class="btn btn-primary" type="submit">保存更改</button></div></form>`, { description: section.description })}</div>`;
  };

  viewRenderers.quickstart = () => `${pageHeading("首请求指南", "使用真实系统能力完成 API 接入：创建密钥、准备额度、发送请求。", actionButton("打开 Playground", "navigate", { value: "playground", icon: "play" }))}
    <div class="quickstart-layout"><section class="panel"><div class="panel-header"><div><h2>三步完成首次调用</h2><p>以 OpenAI 兼容的 Chat Completions 接口为例</p></div></div><div class="panel-body"><div class="step-list step-list-large"><div><span>1</span><div><h3>创建 API 密钥</h3><p>为应用设置独立名称、额度、可用模型与 IP 白名单。完整密钥只在创建时展示一次。</p><button class="btn btn-sm" data-action="create-key">创建密钥 ${icon("arrow-right")}</button></div></div><div><span>2</span><div><h3>准备账户额度</h3><p>在个人钱包充值，或确认当前密钥仍有余额和可用额度。组织本身没有独立余额。</p><button class="btn btn-sm" data-route="wallet">前往个人钱包 ${icon("arrow-right")}</button></div></div><div><span>3</span><div><h3>发送第一个请求</h3><p>将下方地址替换为实际部署域名，并使用你创建的密钥。</p></div></div></div>
      <div class="code-heading"><span>cURL · 示例</span><button class="btn btn-sm" data-action="copy" data-value="curl">${icon("copy")}复制</button></div><pre class="code-block" id="quickstart-code"><code>curl https://your-gateway.example.com/v1/chat/completions \\
  -H "Authorization: Bearer $LIGHTING_API_KEY" \\
  -H "Content-Type: application/json" \\
  -d '{
    "model": "gpt-4.1-mini",
    "messages": [
      {"role": "user", "content": "你好，Lighting"}
    ],
    "stream": true
  }'</code></pre>
      <div class="alert alert-info">${icon("info")}<p>请通过环境变量或密钥管理服务提供 <code>LIGHTING_API_KEY</code>，不要将真实密钥提交到代码仓库。</p></div></div></section>
      <aside>${panel("接入检查清单", `<ul class="check-list"><li>${icon("check-circle")}密钥状态为启用</li><li>${icon("check-circle")}账户与密钥额度充足</li><li>${icon("check-circle")}模型在密钥允许范围内</li><li>${icon("check-circle")}客户端 IP 符合白名单</li><li>${icon("check-circle")}请求模型已绑定可用渠道</li></ul>`)}${panel("需要帮助？", `<p class="panel-copy">请求失败时，先使用请求 ID 在使用日志中定位上游响应、耗时与计费结果。</p><button class="btn" data-route="logs">查询使用日志</button>`)}</aside></div>`;

  function keyForm(key) {
    return `<div class="form-grid"><label class="field field-full"><span>密钥名称</span><input class="input" name="name" value="${escapeHTML(key?.name || "")}" placeholder="例如：生产环境 · 主服务" required maxlength="60"></label>
      <label class="field"><span>用户分组</span><select class="select" name="group"><option ${key?.group === "默认分组" ? "selected" : ""}>默认分组</option><option ${key?.group === "企业客户" ? "selected" : ""}>企业客户</option><option>自动分组</option></select></label>
      <label class="field"><span>到期时间</span><input class="input" name="expiry" type="date" value="${key?.expiry?.match(/^\d{4}-\d{2}-\d{2}$/) ? key.expiry : "2027-12-31"}" required></label>
      <label class="field"><span>额度模式</span><select class="select" name="quotaMode" id="key-quota-mode"><option value="limited">有限额度</option><option value="unlimited" ${key?.quota?.includes("无限") ? "selected" : ""}>无限额度</option></select></label>
      <label class="field"><span>额度（人民币）</span><input class="input" name="quota" type="number" min="0" step="0.01" value="2000"></label>
      <label class="field field-full"><span>可用模型</span><select class="select" name="models"><option>全部模型</option><option>gpt-4.1-mini 等 3 个</option><option>claude-sonnet-4-5</option><option>gemini-2.5-flash</option></select><small>生产实现使用多选组件；此处展示典型限制选项。</small></label>
      <label class="field field-full"><span>IP / CIDR 白名单</span><input class="input" name="ip" value="${escapeHTML(key?.ip === "未限制" ? "" : key?.ip || "")}" placeholder="留空表示不限制，例如 10.24.0.0/16"><small>多个地址在生产实现中逐行填写并校验格式。</small></label>
      <label class="check-row field-full"><input type="checkbox" name="crossGroup"><span>允许跨组重试</span></label></div>`;
  }

  function createKeyDialog(key) {
    openDialog(key ? "编辑 API 密钥" : "创建 API 密钥", keyForm(key), {
      description: key ? "修改配置不会更换现有密钥。" : "使用最小权限原则配置应用访问边界。",
      formId: "key-form", wide: true,
      footer: `<button class="btn" value="cancel">取消</button><button class="btn btn-primary" value="default">${key ? "保存更改" : "创建密钥"}</button>`
    });
    $("#modal").dataset.keyId = key?.id || "";
  }

  function showCreatedKey(name) {
    const secret = `sk-lgt-demo-${Math.random().toString(36).slice(2, 10)}-${Math.random().toString(36).slice(2, 18)}`;
    data.keys.unshift({ id: Date.now(), name, prefix: `${secret.slice(0, 15)}••••••••${secret.slice(-4)}`, group: "默认分组", models: "全部模型", quota: "¥ 0.00 / ¥ 2,000", expiry: "2027-12-31", lastUsed: "尚未使用", status: "active", created: "2026-12-09", ip: "未限制" });
    openDialog("密钥创建成功", `<div class="alert alert-warning">${icon("alert")}<div><strong>请立即复制并安全保存</strong><p>这是唯一一次展示完整模拟密钥。关闭后只能查看前缀。</p></div></div><label class="field"><span>完整 API 密钥</span><div class="copy-field"><code id="created-secret">${secret}</code><button class="btn" type="button" data-action="copy-created-key">${icon("copy")}复制</button></div></label><p class="dialog-note">原型密钥仅用于演示，不可用于真实 API 调用。</p>`, { footer: `<button class="btn btn-primary" value="default">我已安全保存</button>` });
    $("#modal").addEventListener("close", () => {
      if (state.route === "keys") render();
    }, { once: true });
  }

  function logDetail(id) {
    const log = data.logs.find((item) => item.id === id);
    if (!log) return;
    openDrawer(log.id, `${detailList([["请求结果", `<span class="http-status ${log.status >= 400 ? "http-error" : "http-success"}">${log.status}</span> ${log.result}`], ["请求时间", log.time], ["用户 / 密钥", `${log.user} · ${escapeHTML(log.token)}`], ["模型", log.model], ["调度渠道", escapeHTML(log.channel)], ["来源 IP", `<code>${log.ip}</code>`], ["输入 Tokens", number(log.prompt)], ["输出 Tokens", number(log.completion)], ["记录消费", money(log.cost, 4)], ["请求耗时", `${number(log.latency)} ms`]])}<div class="drawer-section"><h3>诊断说明</h3><p>${escapeHTML(log.note)}</p></div><div class="drawer-section"><h3>数据边界</h3><p>此原型不展示提示词与响应正文。生产环境的可见字段由权限与日志配置决定。</p></div>`, { eyebrow: "请求详情", footer: `<button class="btn" data-action="copy" data-value="${log.id}">${icon("copy")}复制请求 ID</button><button class="btn btn-primary" data-action="close-drawer">完成</button>` });
  }

  function channelDetail(id) {
    const channel = data.channels.find((item) => item.id === Number(id));
    if (!channel) return;
    openDrawer(channel.name, `${detailList([["状态", statusBadge(channel.status)], ["渠道 ID", channel.id], ["协议类型", channel.type], ["服务区域", channel.region], ["上游地址", `<code>${channel.endpoint}</code>`], ["已配置模型", `${channel.models} 个`], ["优先级 / 权重", `${channel.priority} / ${channel.weight}`], ["请求成功率", `${channel.success.toFixed(2)}%`], ["平均延迟", `${channel.latency} ms`], ["最近测试", channel.lastTest]])}<div class="drawer-section"><h3>调度与映射</h3><p>支持模型获取与映射、多密钥、优先级、权重、渠道测试和请求插件。上游凭据仅以掩码展示。</p></div><div class="code-block"><code>Authorization: Bearer ••••••••••••8f2a<br>跨组重试：按请求策略<br>连接超时：10 秒<br>响应超时：30 秒</code></div>`, { eyebrow: "渠道详情", footer: `<button class="btn" data-action="test-channel" data-id="${channel.id}">${icon("zap")}测试渠道</button><button class="btn btn-primary" data-action="edit-channel" data-id="${channel.id}">编辑配置</button>` });
  }

  function modelDetail(id) {
    const model = data.models.find((item) => item.id === id);
    if (!model) return;
    openDrawer(model.id, `<p class="drawer-lead">${model.description}</p>${detailList([["供应商", model.vendor], ["模型类型", model.type], ["上下文", model.context], ["支持能力", model.capabilities], ["接口协议", `<code>${model.endpoints}</code>`], ["输入价格", model.input === null ? "按次 / 分辨率" : `${money(model.input)} / 1M tokens`], ["输出价格", model.output === null ? "—" : `${money(model.output)} / 1M tokens`], ["绑定渠道", `${model.channels} 个`], ["状态", statusBadge(model.status)]])}<div class="alert alert-info">${icon("info")}<p>此处为模拟展示价。实际请求消费以请求发生时的模型价格、倍率和优惠配置为准。</p></div>`, { eyebrow: "模型详情", footer: `<button class="btn" data-action="copy" data-value="${model.id}">${icon("copy")}复制模型 ID</button><button class="btn btn-primary" data-action="test-in-playground" data-value="${model.id}">在 Playground 测试</button>` });
  }

  function genericForm(title, fields, formId, description = "此操作仅修改原型中的模拟数据。") {
    openDialog(title, `<div class="form-stack">${fields.map((field) => `<label class="field"><span>${field.label}</span>${field.type === "select" ? `<select class="select" name="${field.name}">${field.options.map((option) => `<option>${option}</option>`).join("")}</select>` : `<input class="input" name="${field.name}" type="${field.type || "text"}" value="${escapeHTML(field.value || "")}" placeholder="${escapeHTML(field.placeholder || "")}" ${field.required === false ? "" : "required"}>`}</label>`).join("")}</div>`, { description, formId, footer: `<button class="btn" value="cancel">取消</button><button class="btn btn-primary" value="default">确认保存</button>` });
  }

  function handleAction(action, element) {
    const id = element.dataset.id;
    const value = element.dataset.value;
    const handlers = {
      "collapse-sidebar": () => { $(".app-shell").classList.toggle("sidebar-collapsed"); element.setAttribute("aria-expanded", String(!$(".app-shell").classList.contains("sidebar-collapsed"))); },
      "open-nav": () => setMobileNavigation(true),
      "close-nav": () => setMobileNavigation(false),
      "open-search": openSearch,
      "toggle-notifications": () => togglePopover("notification-popover", element),
      "toggle-account": () => togglePopover("account-popover", element),
      "profile": () => openDialog("个人资料", genericProfile(), { formId: "profile-form" }),
      "security": () => openDialog("账号安全", `<div class="settings-list"><button class="setting-link" data-action="toast" data-value="已模拟发送密码验证邮件">${icon("key")}<span><strong>修改登录密码</strong><small>通过当前密码与邮箱验证完成修改</small></span>${icon("chevron-right")}</button><button class="setting-link" data-action="pat-info">${icon("shield")}<span><strong>个人访问令牌（PAT）</strong><small>用于个人账号访问，与 API 密钥分开管理</small></span>${icon("chevron-right")}</button><button class="setting-link" data-action="toast" data-value="二次验证设置已打开（模拟）">${icon("check-circle")}<span><strong>二次验证</strong><small>保护敏感管理操作</small></span>${icon("chevron-right")}</button></div>`, { footer: `<button class="btn btn-primary" value="default">完成</button>` }),
      "close-drawer": closeDrawer,
      "navigate": () => navigate(value),
      "toast": () => toast(value || "操作已完成（模拟）"),
      "refresh": () => toast("数据已刷新 · 2026-12-09 10:30:00"),
      "export": () => exportDialog(routeMap[state.route].title),
      "set-period": () => { state.period = value; state.chartIndex = data.periods[value].values.length - 1; render(); },
      "toggle-chart-table": () => { state.chartTable = !state.chartTable; render(); },
      "create-key": () => createKeyDialog(),
      "edit-key": () => createKeyDialog(data.keys.find((key) => key.id === Number(id))),
      "copy-created-key": () => copyText($("#created-secret").textContent),
      "toggle-key": () => {
        const key = data.keys.find((item) => item.id === Number(id));
        openDialog(key.status === "active" ? "停用 API 密钥" : "启用 API 密钥", `<p>确认${key.status === "active" ? "停用" : "启用"}“<strong>${escapeHTML(key.name)}</strong>”？</p><p class="dialog-note">${key.status === "active" ? "停用后，使用此密钥的新请求将被拒绝；历史日志和账单不变。" : "启用后，请求仍需通过额度、模型和 IP 限制校验。"}</p>`, { formId: "toggle-key-form", footer: `<button class="btn" value="cancel">取消</button><button class="btn ${key.status === "active" ? "btn-danger" : "btn-primary"}" value="default">确认${key.status === "active" ? "停用" : "启用"}</button>` });
        $("#modal").dataset.keyId = key.id;
      },
      "delete-key": () => {
        const key = data.keys.find((item) => item.id === Number(id));
        openDialog("删除 API 密钥", `<div class="alert alert-danger">${icon("alert")}<p>删除后无法恢复，使用“<strong>${escapeHTML(key.name)}</strong>”的应用将立即无法调用。</p></div><label class="field"><span>输入密钥名称以确认</span><input class="input" name="confirmation" required data-expected="${escapeHTML(key.name)}"></label>`, { formId: "delete-key-form", footer: `<button class="btn" value="cancel">取消</button><button class="btn btn-danger" value="default">永久删除</button>` });
        $("#modal").dataset.keyId = key.id;
      },
      "connection-info": () => openDialog("API 连接信息", `<label class="field"><span>Base URL</span><div class="copy-field"><code>https://your-gateway.example.com/v1</code><button class="btn" data-action="copy" data-value="https://your-gateway.example.com/v1">${icon("copy")}复制</button></div></label><div class="alert alert-info">${icon("info")}<p>将示例域名替换为实际部署地址。密钥通过 <code>Authorization: Bearer</code> 请求头传递。</p></div>`, { footer: `<button class="btn btn-primary" value="default">完成</button>` }),
      "model-tab": () => { state.modelTab = value; render(); },
      "model-detail": () => modelDetail(id),
      "vendor-detail": () => openDrawer(id, `<p class="drawer-lead">查看该供应商在平台内的模型元数据、接口能力和渠道部署情况。</p>${detailList([["模型数量", data.models.filter((model) => model.vendor === id).length], ["模型类型", [...new Set(data.models.filter((model) => model.vendor === id).map((model) => model.type))].join("、")], ["价格维护", "按模型独立配置"], ["部署管理", "通过渠道与模型映射维护"]])}`, { eyebrow: "供应商" }),
      "create-model": () => genericForm("新增模型", [{ name: "id", label: "模型 ID", placeholder: "provider-model-name" }, { name: "vendor", label: "供应商" }, { name: "type", label: "模型类型", type: "select", options: ["文本", "多模态", "向量", "图像"] }, { name: "input", label: "输入价格 / 1M tokens", type: "number" }], "generic-form"),
      "sync-models": () => toast("模型元数据同步完成，新增 0 个、更新 3 个（模拟）"),
      "channel-detail": () => channelDetail(id),
      "test-channel": () => { toast(`渠道 ${id} 测试请求已发起`); window.setTimeout(() => toast(`渠道 ${id} 测试成功 · 842 ms`), 650); },
      "test-all-channels": () => toast("6 个渠道测试已加入队列（模拟）"),
      "create-channel": () => genericForm("新增上游渠道", [{ name: "name", label: "渠道名称" }, { name: "type", label: "协议类型", type: "select", options: ["OpenAI", "Azure", "Claude", "Gemini", "OpenAI 兼容"] }, { name: "endpoint", label: "上游 Base URL", placeholder: "https://api.example.com" }, { name: "secret", label: "上游凭据", type: "password", placeholder: "仅在创建时输入，列表不回显" }], "generic-form"),
      "edit-channel": () => { closeDrawer(); genericForm("编辑渠道配置", [{ name: "priority", label: "优先级", type: "number", value: "10" }, { name: "weight", label: "权重", type: "number", value: "60" }, { name: "models", label: "模型映射", value: "gpt-4.1 → gpt-4.1" }], "generic-form"); },
      "request-policies": () => openDialog("请求处理配置", `<div class="form-stack"><label class="field"><span>上游请求超时（秒）</span><input class="input" type="number" value="30"></label><label class="field"><span>失败重试次数</span><input class="input" type="number" value="2"></label><label class="check-row"><input type="checkbox" checked><span>允许符合条件的请求跨组重试</span></label><label class="field"><span>请求插件</span><select class="select"><option>不启用</option><option>标准请求头处理</option><option>自定义参数兼容</option></select></label><div class="alert alert-info">${icon("info")}<p>请求处理用于协议适配与请求策略，不是通用工作流自动化。</p></div></div>`, { formId: "generic-form" }),
      "analytics-tab": () => { state.analyticsTab = value; render(); },
      "user-usage": () => { openDrawer(id, `${requestChart("week", true)}${detailList([["统计范围", "近 7 天 · 当前用户（模拟汇总）"], ["Token 口径", "输入与输出分别记录"], ["金额口径", "请求发生时的历史消费"]])}`, { eyebrow: "用户调用分析" }); bindCharts(); },
      "log-tab": () => { state.logTab = value; render(); },
      "log-detail": () => logDetail(id),
      "audit-detail": () => {
        const log = data.auditLogs.find((item) => item.time === id);
        openDrawer(log.action, detailList([["操作时间", log.time], ["操作者", log.actor], ["操作对象", log.target], ["来源 IP", log.ip], ["服务端结果", statusBadge(log.result === "成功" ? "success" : "failed", log.result)]]), { eyebrow: "审计详情" });
      },
      "organization-detail": () => { state.orgTab = "members"; navigate("organization-detail"); },
      "create-organization": () => genericForm("新建组织", [{ name: "name", label: "组织名称" }, { name: "owner", label: "初始管理员账号", placeholder: "已存在的平台用户账号" }], "generic-form", "组织用于成员归属与账务协作，不创建独立余额。"),
      "org-tab": () => { state.orgTab = value; render(); },
      "add-member": () => genericForm("添加组织成员", [{ name: "account", label: "平台用户账号" }, { name: "role", label: "组织角色", type: "select", options: ["Member", "Admin"] }, { name: "billingStart", label: "计费起始日期", type: "date", value: "2026-12-09" }], "generic-form", "仅可添加已有平台用户，不生成邀请链接。"),
      "edit-member": () => genericForm("调整组织角色", [{ name: "role", label: "组织角色", type: "select", options: ["Member", "Admin"] }], "generic-form", "角色变更不影响历史计费归属。"),
      "invoice-detail": () => openDrawer(id, `${detailList([["账期", id.includes("2026-11") ? "2026-11" : "历史完整账期"], ["快照版本", "已确认版本"], ["覆盖范围", "完整自然月 · Asia/Shanghai"], ["成员范围", "按请求发生时组织归属"], ["价格口径", "历史价格，不重算"], ["税务属性", "非税务发票"]])}<div class="drawer-section"><h3>快照项目</h3>${table(["项目", "确认消费"], [["模型调用", money(72420.4)], ["绘图任务", money(6842.2)], ["其他已确认消费", money(3158)]], { label: "账单项目" })}</div>`, { eyebrow: "组织账单快照", footer: `<button class="btn btn-primary" data-action="export">${icon("download")}导出快照</button>` }),
      "reconcile-tab": () => { state.reconcileTab = value; render(); },
      "quota-info": () => openDialog("Amount 与 Raw Quota", `<p><strong>Amount</strong> 是按当前展示货币格式化后的金额；<strong>Raw Quota</strong> 是系统内部用于精确记账的原始配额值。</p><p>两者用于不同精度与审计场景，不应分别手动修改。原型仅展示字段关系。</p>`),
      "top-up": () => genericForm("账户充值", [{ name: "amount", label: "充值金额（人民币）", type: "number", value: "1000" }, { name: "method", label: "支付方式", type: "select", options: ["企业转账", "在线支付（模拟）"] }], "generic-form", "不会发起真实支付。充值进入个人账户，不进入组织余额。"),
      "redeem": () => genericForm("兑换充值码", [{ name: "code", label: "兑换码", placeholder: "输入兑换码" }], "generic-form"),
      "manage-subscription": () => genericForm("管理订阅", [{ name: "plan", label: "订阅方案", type: "select", options: ["企业标准版 · ¥199/月", "基础版 · ¥49/月", "取消自动续费"] }], "generic-form"),
      "edit-user": () => {
        const user = data.users.find((item) => item.id === Number(id));
        openDialog("编辑用户与权限", `${detailList([["用户", `${user.name} · ${user.account}`], ["当前角色", user.role]])}<div class="form-stack"><label class="field"><span>用户分组</span><select class="select"><option>${user.group}</option><option>默认分组</option><option>企业客户</option></select></label><label class="check-row"><input type="checkbox" ${user.status === "active" ? "checked" : ""}><span>允许账号登录</span></label>${user.role !== "User" ? `<label class="check-row"><input type="checkbox"><span>查看组织与账单</span></label><label class="check-row"><input type="checkbox"><span>管理渠道</span></label><label class="check-row"><input type="checkbox"><span>导出敏感数据</span></label>` : ""}<label class="field"><span>二次验证码</span><input class="input" inputmode="numeric" placeholder="敏感权限变更时必填"></label></div>`, { formId: "generic-form", description: "原型不执行真实权限变更；生产环境由服务端验证权限与二次认证。" });
      },
      "create-user": () => genericForm("新建平台用户", [{ name: "account", label: "登录账号" }, { name: "email", label: "邮箱", type: "email" }, { name: "password", label: "初始密码", type: "password" }], "generic-form"),
      "permission-info": () => openDialog("平台角色与组织角色", `<div class="detail-list"><div><dt>Root</dt><dd>平台最高权限，独有组织优惠等配置。</dd></div><div><dt>Admin</dt><dd>按权限矩阵授予平台管理能力，敏感操作需二次验证。</dd></div><div><dt>User</dt><dd>普通平台用户，无平台管理权限。</dd></div><div><dt>组织 Admin / Member</dt><dd>仅在组织范围内生效，与平台 Admin 不是同一角色。</dd></div></div>`),
      "reseller-detail": () => {
        const reseller = data.resellers.find((item) => item.id === id);
        openDrawer(reseller.name, `${detailList([["代理商 ID", reseller.id], ["负责人", reseller.owner], ["关联客户", reseller.customers], ["本月客户消费", money(reseller.monthCost)], ["采购比例", reseller.ratio], ["状态", statusBadge(reseller.status)]])}<div class="alert alert-info">${icon("info")}<p>代理商管理客户和采购关系，不改变平台的组织余额与账单边界。</p></div>`, { eyebrow: "代理商详情" });
      },
      "reseller-workspace": () => openDialog("代理商工作台", `<div class="metric-grid metric-grid-three"><article class="metric-card"><span>我的客户</span><strong class="metric-value">18</strong></article><article class="metric-card"><span>本月消费</span><strong class="metric-value">¥48,260</strong></article><article class="metric-card"><span>待结算采购</span><strong class="metric-value">¥41,021</strong></article></div><p class="dialog-note">这是代理商独立观察与业务工作区的入口预览，不与平台 Root 管理范围混用。</p>`),
      "create-reseller": () => genericForm("新增代理商", [{ name: "name", label: "代理商名称" }, { name: "owner", label: "负责人平台账号" }, { name: "ratio", label: "采购比例（%）", type: "number", value: "90" }], "generic-form"),
      "plugin-detail": () => genericForm("插件配置", [{ name: "endpoint", label: "执行节点地址", value: "http://task-node:8080" }, { name: "concurrency", label: "单节点并发任务数", type: "number", value: "4" }], "generic-form"),
      "toggle-plugin": () => toast(`插件 ${id} 状态已切换，等待节点同步（模拟）`),
      "sync-plugins": () => toast("插件配置已同步至 3 个执行节点（模拟）"),
      "install-plugin": () => genericForm("安装任务插件", [{ name: "source", label: "插件包地址或市场标识", placeholder: "plugin-name@version" }, { name: "nodes", label: "目标执行节点", type: "select", options: ["全部节点", "task-node-01", "task-node-02"] }], "generic-form"),
      "settings-section": () => { state.settingsSection = value; render(); },
      "test-in-playground": () => { closeDrawer(); navigate("playground"); },
      "clear-chat": () => { state.playgroundMessages = []; render(); },
      "copy": () => copyText(value === "curl" ? $("#quickstart-code").textContent : value),
      "pat-info": () => openDialog("个人访问令牌（PAT）", `<p>PAT 代表个人账号进行授权访问，与应用调用模型时使用的 API 密钥分开管理。两者拥有独立的创建、撤销和审计界面。</p><div class="alert alert-warning">${icon("shield")}<p>原型不提供真实令牌创建或认证功能。</p></div>`)
    };
    if (handlers[action]) handlers[action]();
  }

  function togglePopover(id, button) {
    const popover = $(`#${id}`);
    const shouldOpen = popover.hidden;
    closePopovers();
    popover.hidden = !shouldOpen;
    button.setAttribute("aria-expanded", String(shouldOpen));
  }

  function genericProfile() {
    return `<div class="form-stack"><label class="field"><span>显示名称</span><input class="input" name="name" value="平台管理员"></label><label class="field"><span>登录账号</span><input class="input" value="root" disabled></label><label class="field"><span>邮箱</span><input class="input" type="email" value="root@lighting.local"></label><label class="field"><span>时区</span><select class="select"><option>Asia/Shanghai (UTC+8)</option><option>UTC</option></select></label></div>`;
  }

  function openSearch() {
    closePopovers();
    const dialog = $("#command-dialog");
    dialog.showModal();
    $("#command-input").value = "";
    renderSearchResults("");
    $("#command-input").focus();
  }

  function renderSearchResults(query) {
    const normalized = query.trim().toLowerCase();
    const matches = data.routes.filter((route) => !hiddenRoutes.has(route.id) && (!normalized || `${route.title} ${route.description} ${route.group}`.toLowerCase().includes(normalized))).slice(0, 8);
    $("#command-results").innerHTML = matches.length ? matches.map((route) => `<button class="command-result" type="button" data-route="${route.id}">${icon(route.icon)}<span><strong>${route.title}</strong><small>${route.group} · ${route.description}</small></span><kbd>↵</kbd></button>`).join("") : emptyState("未找到页面", "尝试搜索“密钥”“日志”或“账单”。");
  }

  document.addEventListener("click", (event) => {
    const routeLink = event.target.closest("[data-route]");
    if (routeLink) {
      event.preventDefault();
      if ($("#command-dialog").open) $("#command-dialog").close();
      navigate(routeLink.dataset.route);
      return;
    }
    const actionElement = event.target.closest("[data-action]");
    if (actionElement) {
      event.preventDefault();
      handleAction(actionElement.dataset.action, actionElement);
      return;
    }
    if (!event.target.closest(".popover") && !event.target.closest('[data-action="toggle-notifications"]') && !event.target.closest('[data-action="toggle-account"]')) closePopovers();
  });

  document.addEventListener("input", (event) => {
    const input = event.target;
    if (input.id === "command-input") renderSearchResults(input.value);
    if (input.id === "playground-temperature") $("#temperature-output").textContent = input.value;
    if (input.matches("[data-filter]")) {
      state.filters[input.dataset.filter] = input.value;
      const selectionStart = input.selectionStart;
      render();
      const next = $(`[data-filter="${input.dataset.filter}"]`);
      if (next) {
        next.focus();
        if (typeof selectionStart === "number") next.setSelectionRange(selectionStart, selectionStart);
      }
    }
  });

  document.addEventListener("change", (event) => {
    if (event.target.id === "scope-model") { state.modelFilter = event.target.value; render(); }
    if (event.target.id === "scope-channel") { state.channelFilter = event.target.value; render(); }
  });

  document.addEventListener("submit", (event) => {
    const form = event.target;
    if (form.id === "playground-form") {
      event.preventDefault();
      const input = $("#playground-input");
      const text = input.value.trim();
      if (!text) return;
      state.playgroundMessages.push({ role: "user", text });
      state.playgroundMessages.push({ role: "assistant", text: `这是针对“${text.slice(0, 80)}”的本地模拟响应。真实环境中，网关会完成密钥鉴权、额度检查、模型路由和上游调用，并返回流式结果。` });
      render();
      $("#playground-input")?.focus();
      return;
    }
    if (!form.closest("dialog")) return;
    event.preventDefault();
    if (event.submitter?.value === "cancel") {
      form.closest("dialog").close();
      return;
    }
    if (!form.reportValidity()) return;
    const formData = new FormData(form);
    if (form.id === "export-form") { $("#modal").close(); downloadExport(); return; }
    if (form.id === "key-form") {
      const keyId = Number($("#modal").dataset.keyId);
      $("#modal").close();
      if (keyId) {
        const key = data.keys.find((item) => item.id === keyId);
        key.name = formData.get("name");
        key.group = formData.get("group");
        key.ip = formData.get("ip") || "未限制";
        toast("API 密钥配置已保存（模拟）");
        render();
      } else showCreatedKey(formData.get("name"));
      return;
    }
    if (form.id === "toggle-key-form") {
      const key = data.keys.find((item) => item.id === Number($("#modal").dataset.keyId));
      key.status = key.status === "active" ? "disabled" : "active";
      $("#modal").close(); render(); toast(`密钥已${key.status === "active" ? "启用" : "停用"}（模拟）`); return;
    }
    if (form.id === "delete-key-form") {
      const input = $("[name='confirmation']", form);
      if (input.value !== input.dataset.expected) { input.setCustomValidity("请输入完全一致的密钥名称"); input.reportValidity(); input.addEventListener("input", () => input.setCustomValidity(""), { once: true }); return; }
      const keyId = Number($("#modal").dataset.keyId);
      const index = data.keys.findIndex((item) => item.id === keyId);
      data.keys.splice(index, 1);
      $("#modal").close(); render(); toast("API 密钥已删除（模拟）"); return;
    }
    if (["settings-form", "discount-form", "generic-form", "profile-form"].includes(form.id)) {
      $("#modal").open && $("#modal").close();
      toast("更改已保存到当前原型会话（模拟）");
      return;
    }
    if (form.closest("dialog")?.open) form.closest("dialog").close();
  });

  document.addEventListener("keydown", (event) => {
    if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "k") {
      event.preventDefault();
      if ($("#command-dialog").open) $("#command-dialog").close(); else openSearch();
    }
    if (event.key === "Enter" && event.target.id === "command-input") {
      const first = $(".command-result");
      if (first) { event.preventDefault(); first.click(); }
    }
    if (event.key === "Enter" && event.target.id === "playground-input" && !event.shiftKey) {
      event.preventDefault();
      $("#playground-form").requestSubmit();
    }
    if (event.key === "Escape") {
      closePopovers();
      $("#sidebar").classList.remove("nav-open");
      $("#nav-backdrop").hidden = true;
    }
  });

  $("#nav-backdrop").addEventListener("click", () => setMobileNavigation(false));
  window.matchMedia("(max-width: 1000px)").addEventListener("change", () => setMobileNavigation(false));
  window.addEventListener("hashchange", render);
  if (!location.hash) history.replaceState(null, "", "#/overview");
  render();
})();
