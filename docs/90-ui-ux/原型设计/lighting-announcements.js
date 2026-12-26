// 仅供本地原型评审。公告数据、相对时间和操作均为演示。
(() => {
  const view = document.currentScript.dataset.annView;
  const params = new URLSearchParams(location.search);
  const review = params.get("review");
  if (view === "console" && !review) return;
  const scene = ["urgent", "read", "normal", "empty"].includes(params.get("scene"))
    ? params.get("scene")
    : "priority";
  const home = "./默认主页-V2.html";
  const models = "./模型与价格-V2.html";
  const flash = "DeepSeek-V4.1-Flash";
  const $ = (selector) => document.querySelector(selector);
  const icons = {
    bell: '<path d="M5 9a7 7 0 0 1 14 0c0 6 2 6 2 8H3c0-2 2-2 2-8M10 21q2 2 4 0"/>',
    close: '<path d="m6 6 12 12M18 6 6 18"/>',
    arrow: '<path d="M4 12h16m-6-6 6 6-6 6"/>',
    back: '<path d="M20 12H4m6-6-6 6 6 6"/>',
    done: '<path d="m2 12 5 5L17 6m-6 9 2 2L23 6"/>',
    price:
      '<path d="M3 5v6l9 9a2 2 0 0 0 3 0l5-5a2 2 0 0 0 0-3l-9-9H5a2 2 0 0 0-2 2Z"/><circle cx="8" cy="8" r="1.3"/>',
    model: '<path d="m12 2 9 5v10l-9 5-9-5V7l9-5ZM3 7l9 5 9-5m-9 5v10M7.5 4.5l9 5"/>',
    tools: '<path d="m7 7-5 5 5 5m10-10 5 5-5 5M14 4l-4 16"/>',
    product: '<rect x="3" y="3" width="18" height="18" rx="3"/><path d="M8 16v-3m4 3V8m4 8v-6"/>',
    warning:
      '<path d="M10.3 4a2 2 0 0 1 3.4 0l8 14a2 2 0 0 1-1.7 3H4a2 2 0 0 1-1.7-3zM12 9v4m0 4h.01"/>',
    search: '<circle cx="10.5" cy="10.5" r="7"/><path d="m16 16 5 5"/>',
    calendar:
      '<rect x="3" y="5" width="18" height="16" rx="3"/><path d="M7 3v4m10-4v4M3 10h18m-13 5 3 3 5-5"/>',
  };
  const icon = (name) =>
    `<svg aria-hidden="true" class="la-icon" viewBox="0 0 24 24">${icons[name]}</svg>`;
  const price = {
    id: "price-1",
    kind: "price",
    tag: "价格调整",
    when: "2 小时前",
    age: 0,
    title: "DeepSeek V4.1 Flash 开启分时计价",
    summary: "低峰时段输入、输出单价减半，现有配置无需修改。",
    action: "查看分时价格",
    url: models + "?model=" + flash + "&tab=price",
    facts: [
      ["适用模型", flash],
      ["高峰时段", "周一至周五 09:00–12:00、14:00–18:00（北京时间）"],
      ["低峰时段", "其余时段，包括周末全天。"],
    ],
    body: "计费按调用时段自动切换。打开模型详情可查看当前标准价、个人折扣和各时段的单价。",
  };
  const urgent = {
    id: "maintenance-1",
    kind: "warning",
    tag: "计划维护",
    when: "刚刚",
    age: 0,
    title: "明日凌晨部分模型将短暂中断",
    summary: "北京时间 02:00–02:30，请提前调整批量任务。",
    action: "查看影响范围",
    facts: [
      ["维护窗口", "明日 02:00–02:30（北京时间）"],
      ["受影响模型", "DeepSeek V4.1 Flash、DeepSeek V4 Pro"],
      ["其他服务", "其他模型和控制台可正常使用。"],
    ],
    body: "请将涉及上述模型的定时任务移到维护窗口之外。如果遇到超时，重试前请先核对使用日志，避免重复调用。",
  };
  const regular = [
    {
      id: "model-1",
      kind: "model",
      tag: "新模型",
      when: "昨天",
      age: 1,
      title: "Claude Opus 5.5 已上线",
      summary: "支持 Messages 和 Chat Completions 两种接口。",
      action: "查看调用示例",
      url: models + "?model=claude-opus-5-5&tab=api",
      body: "在模型详情中选择当前工具支持的协议，即可复制对应的请求地址和测试代码。调用前请确认密钥已获授权。",
    },
    {
      id: "tool-1",
      kind: "tools",
      tag: "接入指南",
      when: "3 天前",
      age: 3,
      title: "VS Code 新增两款插件配置指南",
      summary: "选择 Codex 或 Claude Code，按步骤完成接入。",
      action: "查看配置指南",
      url: home + "?tool=vscode#tools",
      body: "在工具接入区域选择 VS Code，再选择已安装的插件。复制对应的网关地址和配置，重新加载编辑器后即可测试。",
    },
    {
      id: "log-1",
      kind: "product",
      tag: "产品更新",
      when: "6 天前",
      age: 6,
      title: "使用日志支持按请求 ID 排查费用",
      summary: "一处查看调用耗时、Token 用量和计费明细。",
      action: "查看使用监控",
      url: home + "#monitor",
      body: "打开使用监控，选择一条请求，即可查看请求协议和计费明细。发生超时时可先查看请求是否已完成。",
    },
    {
      id: "connection-1",
      kind: "tools",
      tag: "接入指南",
      age: 12,
      title: "连接测试支持一次完成权限检查和试发",
      summary: "复制一段代码，在本机确认可用模型并获取首条回复。",
      action: "打开连接测试",
      url: home + "#test",
      body: "在连接测试中选择协议和模型，复制适合当前系统的代码。密钥只在本机输入。",
    },
    {
      id: "history-1",
      kind: "calendar",
      tag: "维护完成",
      age: 25,
      title: "网关例行维护已完成",
      summary: "所有接口已恢复，原有密钥和接入地址可继续使用。",
      action: "查看详情",
      body: "本次例行维护已结束。若仍遇到连接异常，请在连接测试中核对网关地址及模型权限。",
    },
  ];
  // 历史记录可查阅，只有生效中的重要公告和近七天更新参与提醒。
  const featured = { urgent, priority: price, read: price }[scene];
  const items = scene === "empty" ? [] : [...(featured ? [featured] : []), ...regular];
  const recent = items.filter((item) => item.age < 7);
  const storageKey = "lighting-announce-prototype-v2";
  const version = [review || "local", scene].join("/");
  let saved;
  try {
    saved = JSON.parse(sessionStorage.getItem(storageKey));
  } catch {
    /* 本地文件可能禁用存储 */
  }
  const state =
    saved?.version === version
      ? saved
      : {
          version,
          seen: scene === "read" ? recent.map((item) => item.id) : ["log-1"],
          dismissed: false,
          reminded: false,
        };
  const unread = (item) => item.age < 7 && !state.seen.includes(item.id);
  function persist() {
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(state));
    } catch {
      /* 保持本页交互可用 */
    }
  }
  function archiveDate(item) {
    const day = new Date();
    day.setDate(day.getDate() - item.age);
    return `${day.getMonth() + 1} 月 ${day.getDate()} 日`;
  }
  function link(item) {
    const url = new URL(item.url, location.href);
    if (review) {
      url.searchParams.set("review", review);
      url.searchParams.set("scene", scene);
    }
    return url.href.replaceAll("&", "&amp;").replaceAll('"', "&quot;");
  }
  function cta(item, primary = false) {
    const attrs = item.url
      ? `href="${link(item)}" data-go="${item.id}"`
      : `data-detail="${item.id}"`;
    const el = item.url ? "a" : "button";
    return `<${el} ${attrs} class="la-link ${primary ? "la-primary" : ""}">${item.action}${icon("arrow")}</${el}>`;
  }
  const bell = document.createElement("button");
  bell.type = "button";
  bell.className = "la-bell";
  bell.setAttribute("aria-haspopup", "dialog");
  bell.setAttribute("aria-controls", "la-panel");
  bell.setAttribute("aria-expanded", "false");
  bell.innerHTML = icon("bell") + "<span hidden></span>";
  const banner = document.createElement("div");
  banner.className = "la la-banner";
  if (view === "home") {
    $(".notification-link").replaceWith(bell);
    $(".announcement").replaceWith(banner);
  } else if (view === "console") {
    $('[data-action="toggle-notifications"]').closest(".notification-wrap").replaceWith(bell);
    $("#main-content").prepend(banner);
    banner.classList.add("la-console");
  } else {
    $("#account").before(bell);
    $("#sections").after(banner);
    document.body.classList.add("la-model-view");
  }
  const panel = document.createElement("dialog");
  panel.id = "la-panel";
  panel.className = "la la-panel";
  panel.setAttribute("aria-labelledby", "la-title");
  document.body.append(panel);
  const closeButton = `<button class="la-close" data-dismiss aria-label="关闭公告">${icon("close")}</button>`;
  const dateText = (item) => item.when || archiveDate(item);
  const dot = (item) => (unread(item) ? '<i class="la-dot" aria-label="未读"></i>' : "");
  function draw() {
    const count = recent.filter(unread).length;
    bell.setAttribute("aria-label", `平台公告，${count} 条未读`);
    bell.lastElementChild.textContent = count > 9 ? "9+" : count;
    bell.lastElementChild.hidden = !count;
    bell.classList.toggle("is-urgent", featured === urgent && unread(urgent));
    banner.hidden = !featured || state.dismissed || (view === "model" && featured !== urgent);
    if (!banner.hidden) {
      banner.dataset.kind = featured.kind;
      banner.innerHTML = `<div class="la-strip">
        <button class="la-teaser" data-detail="${featured.id}">
          <span>${icon(featured.kind)}${featured.tag}</span>
          <strong>${featured === urgent ? "明日 02:00–02:30 部分模型短暂不可用（北京时间）" : "DeepSeek V4.1 Flash 低峰单价下调 50%"}</strong>
        </button>
        ${cta(featured)}
        <button class="la-close" data-hide aria-label="收起横幅，保留未读">${icon("close")}</button>
      </div>`;
    }
    if (view === "home") {
      const updates = $("#news .updates");
      const heading = $("#news .lv-heading");
      if (!heading.querySelector("button") && items.length)
        heading.insertAdjacentHTML(
          "beforeend",
          `<button class="lv-all" data-archive>查看全部公告 ${icon("arrow")}</button>`,
        );
      updates.classList.add("la");
      const first = featured || recent[0];
      if (!first) {
        updates.innerHTML =
          '<div class="lv-empty">' +
          icon("calendar") +
          "<strong>暂无新动态</strong><p>新的产品更新和平台公告将在这里发布。</p></div>";
      } else {
        const art = first.kind === "warning" ? "warning" : first.kind;
        updates.innerHTML = `<article class="lv-feature" data-kind="${first.kind}">
          <div class="lv-art" aria-hidden="true"><span>${icon(art)}</span></div>
          <div class="lv-meta"><b>${icon(first.kind)}${first.tag}</b>${archiveDate(first)}${dot(first)}</div>
          <h3><button data-detail="${first.id}">${first.title}</button></h3>
          <p>${first.summary}</p>
          <div class="lv-actions">${cta(first, true)}${first.url ? `<button data-detail="${first.id}">阅读公告</button>` : ""}</div>
        </article><div class="lv-recent">${recent
          .slice(1, 4)
          .map(
            (item) => `
          <article data-kind="${item.kind}">
            <span class="la-tile">${icon(item.kind)}</span>
            <div><div class="lv-meta"><b>${item.tag}</b>${archiveDate(item)}${dot(item)}</div>
            <h3><button data-detail="${item.id}">${item.title}</button></h3></div>
            ${cta(item)}
          </article>`,
          )
          .join("")}</div>`;
      }
    }
    persist();
  }
  function read(item) {
    if (!unread(item)) return;
    state.seen.push(item.id);
    draw();
  }
  function row(item, archive = false) {
    return `<article class="la-item" data-kind="${item.kind}">
      <span class="la-tile">${icon(item.kind)}</span>
      <div class="la-copy">
        <div class="la-meta"><b>${item.tag}</b><span>${dot(item)}${archive ? archiveDate(item) : dateText(item)}</span></div>
        <button class="la-subject" data-detail="${item.id}">${item.title}</button>
        ${archive ? "" : `<p>${item.summary}</p>`}
        ${cta(item)}
      </div>
    </article>`;
  }
  function highlight(item) {
    return `<article class="la-highlight" data-kind="${item.kind}">
      <div class="la-meta"><b>${icon(item.kind)} ${item.tag} <em>置顶</em></b><span>${dot(item)}${item.when}</span></div>
      <button class="la-subject" data-detail="${item.id}">${item.title}</button>
      <p>${item.summary}</p>${cta(item, true)}
    </article>`;
  }
  let current,
    previous,
    search = "",
    returnFocus;
  function align() {
    const rect = bell.getBoundingClientRect();
    panel.style.setProperty(
      "--la-right",
      Math.max(12, Math.min(innerWidth - 490, innerWidth - rect.right - 12)) + "px",
    );
    panel.style.setProperty("--la-top", Math.max(8, rect.bottom + 10) + "px");
  }
  function present(mode, html) {
    current = mode;
    panel.dataset.mode = mode;
    panel.innerHTML = html;
    align();
    if (!panel.open) {
      returnFocus = document.activeElement;
      panel.showModal();
    }
    panel.scrollTop = 0;
    bell.setAttribute("aria-expanded", String(mode === "list"));
    panel.querySelector("#la-title").focus({ preventScroll: true });
  }
  function list() {
    const count = recent.filter(unread).length;
    const rest = recent
      .filter((item) => item !== featured)
      .sort((a, b) => Number(unread(b)) - Number(unread(a)))
      .slice(0, featured ? 2 : 3);
    present(
      "list",
      `<header class="la-top">
      <h2 id="la-title" tabindex="-1">平台公告</h2>
      <span class="la-count" role="status">${count ? count + " 条未读" : items.length ? "已读完" : ""}</span>
      ${count ? `<button class="la-all" data-readall>${icon("done")}全部已读</button>` : ""}
      ${closeButton}</header>
      <div class="la-feed">
        ${featured ? highlight(featured) : ""}
        ${rest.map((item) => row(item)).join("")}
        ${recent.length ? "" : `<div class="la-empty">${icon("bell")}<strong>暂无新公告</strong><p>有新的平台动态时，会在这里提醒你。</p></div>`}
      </div>
      ${items.length ? `<button class="la-more" data-archive>查看全部公告 ${icon("arrow")}</button>` : ""}`,
    );
  }

  function filterArchive() {
    const query = search.toLowerCase().trim();
    const found = items.filter((item) =>
      [item.title, item.tag, item.summary, item.body]
        .flatMap((text) => [text, window.LightingCopy.translate(text)])
        .join(" ")
        .toLowerCase()
        .includes(query),
    );
    panel.querySelector(".la-feed").innerHTML =
      found.map((item) => row(item, true)).join("") ||
      '<div class="la-empty"><strong>未找到相关公告</strong><button class="la-link" data-clear-search>清空搜索</button></div>';
  }
  const back = `<button class="la-close" data-ann-back aria-label="返回公告列表">${icon("back")}</button>`;
  function archive() {
    present(
      "archive",
      `<header class="la-top">${back}<h2 id="la-title" tabindex="-1">全部公告</h2>${closeButton}</header>
      <label class="la-find">${icon("search")}<input type="search" aria-label="搜索公告" placeholder="搜索公告、模型或功能"></label>
      <div class="la-feed" aria-live="polite"></div>`,
    );
    const input = panel.querySelector("input");
    input.value = search;
    input.oninput = () => {
      search = input.value;
      filterArchive();
    };
    filterArchive();
  }
  function detail(item, reminder = false) {
    previous = panel.open ? current : null;
    if (!reminder) read(item);
    const actions = reminder
      ? `<button class="la-secondary" data-dismiss>稍后查看</button><button class="la-link la-primary" data-ack="${item.id}">我知道了</button>`
      : item.url && !(view === "model" && item === price && $("#detail").open)
        ? cta(item, true)
        : '<button class="la-link la-primary" data-dismiss>我知道了</button>';
    present(
      "detail",
      `<header class="la-top" data-kind="${item.kind}">
      ${previous ? back : ""}<span class="la-tile">${icon(item.kind)}</span><b>${item.tag}</b>
      <span class="la-date">${item.when || archiveDate(item)}</span>${closeButton}</header>
      <div class="la-feed la-article">
        <h2 id="la-title" tabindex="-1">${item.title}</h2>
        <p>${item.summary}</p>
        ${item.facts ? `<dl>${item.facts.map(([dt, dd]) => `<div><dt>${dt}</dt><dd>${dd}</dd></div>`).join("")}</dl>` : ""}
        <p>${item.body}</p>
      </div>
      <div class="la-actions">${actions}</div>`,
    );
  }
  bell.addEventListener("click", list);
  window.addEventListener("resize", align);
  panel.addEventListener("close", () => {
    bell.setAttribute("aria-expanded", "false");
    current = null;
    if (returnFocus?.isConnected && returnFocus !== document.body)
      returnFocus.focus({ preventScroll: true });
  });
  panel.addEventListener("click", (event) => {
    if (event.target !== panel) return;
    const { left, right, top, bottom } = panel.getBoundingClientRect();
    if (
      event.clientX < left ||
      event.clientX > right ||
      event.clientY < top ||
      event.clientY > bottom
    )
      panel.close();
  });
  document.addEventListener("click", (event) => {
    const target = event.target.closest("button,a");
    if (!target || !target.closest(".la,#news")) return;
    const data = target.dataset;
    if ("hide" in data) {
      state.dismissed = true;
      draw();
    } else if ("dismiss" in data) panel.close();
    else if ("readall" in data) {
      state.seen = recent.map((item) => item.id);
      draw();
      list();
    } else if ("archive" in data) {
      search = "";
      archive();
    } else if ("annBack" in data) {
      if (current === "detail" && previous === "archive") archive();
      else list();
    } else if ("clearSearch" in data) {
      search = "";
      panel.querySelector("input").value = "";
      filterArchive();
      panel.querySelector("input").focus();
    } else {
      const item = items.find((entry) => entry.id === (data.detail || data.go || data.ack));
      if (!item) return;
      if (data.detail) detail(item);
      else {
        read(item);
        if (panel.open) panel.close();
      }
    }
  });
  if (view === "model") {
    function attachNote() {
      const host = $("#price");
      const name = $("#model-name")?.textContent;
      const related =
        featured && (name === flash || (featured === urgent && name === "DeepSeek-V4-Pro-0813"));
      if (!related || host.querySelector(".la-note")) return;
      const note = document.createElement("div");
      note.className = "la la-note";
      note.dataset.kind = featured.kind;
      note.innerHTML = `${icon(featured.kind)}<div><strong>${featured.tag}</strong> · ${featured === urgent ? "明日 02:00–02:30 暂停调用（北京时间）" : "低峰时段输入、输出单价减半。"}
        <button class="la-link" data-detail="${featured.id}">查看公告${icon("arrow")}</button></div>`;
      host.prepend(note);
    }
    new MutationObserver(attachNote).observe($("#price"), { childList: true });
    attachNote();
  }
  draw();
  if (
    featured === urgent &&
    !state.reminded &&
    view !== "model" &&
    location.hash !== "#news" &&
    !params.has("preview")
  ) {
    state.reminded = true;
    persist();
    detail(urgent, true);
  } else if (params.get("preview") === "open") list();
  window.LightingPreview.init(view);
})();
