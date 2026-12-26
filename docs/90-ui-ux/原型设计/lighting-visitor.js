// 仅用于静态原型。演示身份是页面展示状态，不读取或保存任何凭据。
window.LightingPreview = (() => {
  const params = new URLSearchParams(location.search);
  const run = params.get("review") || "local";
  const scene = params.get("scene") || "priority";
  const $ = (s) => document.querySelector(s);
  let view;
  let member = params.get("member") === "1";
  let english = params.get("lang") === "en";
  const files = {
    home: "默认主页-V2.html",
    login: "登录-V2.html",
    model: "模型与价格-V2.html",
    console: "控制台总览.html",
  };
  const globe =
    '<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9.5"/><ellipse cx="12" cy="12" rx="4.2" ry="9.5"/><path d="M2.5 12h19"/></svg>';
  function urlFor(key, hash = "") {
    const url = new URL(files[key], location.href);
    url.searchParams.set("review", run);
    url.searchParams.set("scene", scene);
    url.searchParams.set("member", member ? "1" : "0");
    url.searchParams.set("lang", english ? "en" : "zh");
    if (key === "model") url.searchParams.set("account", member ? "personal" : "guest");
    url.hash = hash;
    return url;
  }
  function report() {
    if (parent === window) return;
    let page = view;
    if (view === "home" && location.hash === "#news") page = "news";
    if (view === "home" && $("#la-panel[open][data-mode=list]")) page = "bell";
    parent.postMessage(
      { review: run, view: page, member, lang: english ? "en" : "zh" },
      location.protocol === "file:" ? "*" : location.origin,
    );
  }
  function signIn(goal) {
    const url = urlFor("login");
    url.searchParams.set("goal", goal);
    if (view === "model" || view === "home") {
      url.searchParams.set("from", view);
      url.searchParams.set("context", location.search + location.hash);
    }
    location.assign(url.href);
  }
  function returnFromLogin(success) {
    member = success;
    const goal = params.get("goal");
    const from = params.get("from") === "model" ? "model" : "home";
    if (success && goal !== "model") {
      const hash = ["logs", "keys"].includes(goal) ? "#/" + goal : "#/overview";
      location.replace(urlFor("console", hash).href);
      return;
    }
    const url = urlFor(from);
    const [search, hash] = (params.get("context") || "").split("#");
    for (const [key, value] of new URLSearchParams(search)) {
      if (!["preview", "account", "lang", "member", "review", "scene"].includes(key))
        url.searchParams.set(key, value);
    }
    if (hash) url.hash = hash;
    location.replace(url.href);
  }
  function route(event) {
    const target = event.target.closest("a,[data-exit],[data-enter]");
    if (!target) return;
    if (target.hasAttribute("data-exit")) {
      member = false;
      location.assign(urlFor("home").href);
      return;
    }
    if (target.hasAttribute("data-enter")) {
      event.preventDefault();
      signIn(view === "model" ? "model" : "console");
      return;
    }
    const href = target.getAttribute("href");
    if (!href || href.startsWith("#")) return;
    const dest = new URL(target.href);
    if (dest.origin !== location.origin) return;
    const key = Object.keys(files).find(
      (k) => dest.pathname === new URL(files[k], location.href).pathname,
    );
    if (!key) return;
    event.preventDefault();
    if (!member && key === "console") {
      signIn(dest.hash.slice(2) || "console");
      return;
    }
    const url = urlFor(key, dest.hash);
    for (const [k, v] of dest.searchParams)
      if (!url.searchParams.has(k)) url.searchParams.set(k, v);
    location.assign(url.href);
  }
  function header() {
    if (view === "login") return;
    const bell = $(".la-bell");
    if (view === "console") {
      member = true;
      const account = $("#account-popover");
      $('a[href="./默认主页.html"]').href = "./默认主页-V2.html";
      account.insertAdjacentHTML(
        "beforeend",
        '<button class="popover-item" data-exit>退出登录</button>',
      );
    } else {
      $(".header-actions .login")?.remove();
      if (view === "model") {
        $("#account").hidden = true;
      }
      if (member) {
        const main = $(".header-actions>.btn");
        main.href = "./控制台总览.html";
        main.classList.add("lv-console-link");
        main.textContent = "进入控制台";
        bell.insertAdjacentHTML(
          "afterend",
          `<details class="lv-profile"><summary aria-label="账户菜单">管</summary><div><strong>平台管理员</strong><a href="./控制台总览.html">进入控制台</a><a href="./控制台总览.html#/keys">API 密钥</a><a href="./控制台总览.html#/logs">使用日志</a><button data-exit>退出登录</button></div></details>`,
        );
      } else {
        bell.insertAdjacentHTML(
          "afterend",
          '<a data-enter class="lv-login" href="./登录-V2.html">登录</a>',
        );
      }
      if (view === "home") {
        const nav = $(".mobile-sections");
        const extra = [...nav.children].slice(3);
        const small = matchMedia("(max-width:640px)");
        nav.insertAdjacentHTML(
          "beforeend",
          '<details class="lv-more"><summary>更多</summary><div></div></details>',
        );
        const more = $(".lv-more");
        function arrangeNav() {
          more.hidden = !small.matches;
          more.open = false;
          for (const a of extra) {
            if (small.matches) more.querySelector("div").append(a);
            else nav.insertBefore(a, more);
          }
        }
        small.addEventListener("change", arrangeNav);
        arrangeNav();
      }
      function dismiss(event) {
        for (const el of document.querySelectorAll(".lv-profile[open],.lv-more[open]")) {
          if (event.key === "Escape" || !el.contains(event.target) || event.target.closest("a")) {
            el.open = false;
            if (event.key === "Escape") el.querySelector("summary").focus();
          }
        }
      }
      document.addEventListener("keydown", dismiss);
      document.addEventListener("click", dismiss);
    }
    if (!$("[data-language]"))
      bell.insertAdjacentHTML("beforebegin", "<button data-language></button>");
  }
  function init(page) {
    view = page;
    if (view === "model" && !params.has("review")) return;
    document.body.classList.add("lv-" + page);
    header();
    const lang = $("[data-language]");
    lang.className = "lv-language";
    function applyLanguage() {
      document.documentElement.lang = english ? "en" : "zh-CN";
      lang.title = english ? "切换至简体中文" : "Switch to English";
      lang.setAttribute("aria-label", lang.title);
      lang.innerHTML = globe + "<span>" + (english ? "中文" : "EN") + "</span>";
      window.LightingCopy.apply(english);
      report();
    }
    lang.onclick = () => {
      const sections = [...document.querySelectorAll("main>section,main>.hero-bg")];
      const target = sections.find((node) => "#" + node.id === location.hash && node.id);
      const atSection = target && Math.abs(target.getBoundingClientRect().top) < innerHeight * 0.75;
      const anchor = atSection
        ? target
        : sections.find((node) => {
            const area = node.getBoundingClientRect();
            return area.top < innerHeight / 2 && area.bottom > innerHeight / 2;
          });
      const offset = anchor?.getBoundingClientRect().top;
      english = !english;
      applyLanguage();
      if (anchor && scrollY > 0) {
        requestAnimationFrame(() => {
          if (atSection) anchor.scrollIntoView({ block: "start", behavior: "instant" });
          else
            window.scrollBy({
              top: anchor.getBoundingClientRect().top - offset,
              behavior: "instant",
            });
        });
      }
      const url = new URL(location.href);
      url.searchParams.set("lang", english ? "en" : "zh");
      try {
        history.replaceState(null, "", url);
      } catch {
        /* 本地文件可禁用 history */
      }
    };
    applyLanguage();
    window.addEventListener("hashchange", report);
    if (view === "home")
      window.addEventListener("message", (event) => {
        if (event.source === parent && event.data?.review === run && event.data.pinNews)
          requestAnimationFrame(() => $("#news").scrollIntoView({ behavior: "instant" }));
      });
    if (view === "home" && location.hash === "#news") {
      window.addEventListener(
        "load",
        () => requestAnimationFrame(() => $("#news").scrollIntoView({ behavior: "instant" })),
        { once: true },
      );
    }
    document.addEventListener("click", route);
    if ($("#la-panel"))
      new MutationObserver(report).observe($("#la-panel"), {
        attributes: true,
        attributeFilter: ["open", "data-mode"],
      });
  }
  return { init, signIn, returnFromLogin, report };
})();
