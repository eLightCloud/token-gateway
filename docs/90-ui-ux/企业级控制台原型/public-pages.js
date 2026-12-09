(() => {
  "use strict";

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

  function showToast(message) {
    const toast = $("#public-toast");
    if (!toast) return;
    $("#public-toast-copy").textContent = message;
    toast.hidden = false;
    window.clearTimeout(showToast.timer);
    showToast.timer = window.setTimeout(() => { toast.hidden = true; }, 3600);
  }

  function initHomepage() {
    const header = $("#home-header");
    if (!header) return;
    const menuButton = $("[data-home-menu]");
    const navigation = $("#home-nav");
    const mobile = window.matchMedia("(max-width: 820px)");

    function setMenu(open, returnFocus = false) {
      const enabled = mobile.matches;
      navigation.hidden = enabled && !open;
      menuButton.setAttribute("aria-expanded", String(enabled && open));
      menuButton.setAttribute("aria-label", enabled && open ? "关闭页面导航" : "打开页面导航");
      $("use", menuButton).setAttribute("href", enabled && open ? "#icon-close" : "#icon-menu");
      if (returnFocus) menuButton.focus();
    }

    function syncNavigation() {
      setMenu(false);
      header.classList.toggle("is-compact", window.scrollY > 12 || mobile.matches);
    }

    menuButton.addEventListener("click", () => setMenu(navigation.hidden));
    navigation.addEventListener("click", (event) => {
      if (event.target.closest("a") && mobile.matches) setMenu(false);
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && mobile.matches && !navigation.hidden) setMenu(false, true);
    });
    document.addEventListener("click", (event) => {
      if (mobile.matches && !navigation.hidden && !event.target.closest(".home-header-inner")) setMenu(false);
    });
    window.addEventListener("scroll", () => header.classList.toggle("is-compact", window.scrollY > 12 || mobile.matches), { passive: true });
    mobile.addEventListener("change", syncNavigation);
    syncNavigation();

    $$('[data-open-recovery]').forEach((link) => {
      link.addEventListener("click", (event) => {
        event.preventDefault();
        window.location.href = "./登录注册.html#/login?recovery=1";
      });
    });
  }

  function initAuthentication() {
    const loginForm = $("#login-form");
    const registerForm = $("#register-form");
    if (!loginForm || !registerForm) return;

    const title = $("#auth-title");
    const subtitle = $("#auth-subtitle");
    const switchCopy = $("#auth-switch-copy");
    let verificationTimer = null;

    function currentMode() {
      return window.location.hash.startsWith("#/register") ? "register" : "login";
    }

    function clearResults() {
      $("#login-result").hidden = true;
      $("#register-result").hidden = true;
    }

    function renderMode() {
      const mode = currentMode();
      const isRegister = mode === "register";
      loginForm.hidden = isRegister;
      registerForm.hidden = !isRegister;
      if (!isRegister) $("#login-tab").setAttribute("aria-current", "page");
      else $("#login-tab").removeAttribute("aria-current");
      if (isRegister) $("#register-tab").setAttribute("aria-current", "page");
      else $("#register-tab").removeAttribute("aria-current");
      title.textContent = isRegister ? "创建 Lighting 账号" : "欢迎回来";
      subtitle.textContent = isRegister ? "建立个人账号，开始统一接入企业 AI 能力" : "登录以管理模型、渠道与企业用量";
      switchCopy.innerHTML = isRegister ? '已有账号？<a href="#/login">返回登录</a>' : '还没有账号？<a href="#/register">创建账号</a>';
      document.title = `${isRegister ? "创建账号" : "登录"} · Lighting`;
      clearResults();
      if (window.location.hash.includes("recovery=1")) {
        window.setTimeout(openRecovery, 0);
      }
    }

    function updatePasswordConfirmation() {
      const password = $("#register-password");
      const confirmation = $("#register-confirm");
      const hint = $("#password-match");
      if (!confirmation.value) {
        confirmation.setCustomValidity("");
        hint.textContent = "两次输入需保持一致。";
        hint.style.color = "";
        return;
      }
      const matches = password.value === confirmation.value;
      confirmation.setCustomValidity(matches ? "" : "两次输入的密码不一致");
      hint.textContent = matches ? "两次输入一致。" : "两次输入不一致，请重新确认。";
      hint.style.color = matches ? "#067647" : "#b42318";
    }

    $$('[data-password-toggle]').forEach((button) => {
      button.addEventListener("click", () => {
        const input = document.getElementById(button.dataset.passwordToggle);
        const showing = input.type === "text";
        input.type = showing ? "password" : "text";
        button.setAttribute("aria-pressed", String(!showing));
        button.setAttribute("aria-label", showing ? "显示密码" : "隐藏密码");
        $("use", button).setAttribute("href", showing ? "#icon-eye" : "#icon-eye-off");
      });
    });

    [$("#register-password"), $("#register-confirm")].forEach((input) => {
      input.addEventListener("input", updatePasswordConfirmation);
    });

    $("#send-code").addEventListener("click", () => {
      const email = $("#register-email");
      if (!email.checkValidity()) {
        email.reportValidity();
        return;
      }
      const button = $("#send-code");
      const status = $("#code-status");
      let remaining = 60;
      button.disabled = true;
      button.textContent = `${remaining}s 后重试`;
      status.textContent = "如果该邮箱可用于注册，验证码将发送至此邮箱。原型未实际发送邮件。";
      window.clearInterval(verificationTimer);
      verificationTimer = window.setInterval(() => {
        remaining -= 1;
        button.textContent = remaining > 0 ? `${remaining}s 后重试` : "重新获取";
        if (remaining <= 0) {
          window.clearInterval(verificationTimer);
          verificationTimer = null;
          button.disabled = false;
        }
      }, 1000);
    });

    loginForm.addEventListener("submit", (event) => {
      event.preventDefault();
      clearResults();
      if (!loginForm.checkValidity()) {
        loginForm.reportValidity();
        return;
      }
      $("#login-password").value = "";
      $("#login-result").hidden = false;
      $("#login-result").scrollIntoView({ block: "nearest", behavior: "smooth" });
    });

    registerForm.addEventListener("submit", (event) => {
      event.preventDefault();
      clearResults();
      updatePasswordConfirmation();
      if (!registerForm.checkValidity()) {
        registerForm.reportValidity();
        return;
      }
      $("#register-password").value = "";
      $("#register-confirm").value = "";
      $("#verification-code").value = "";
      updatePasswordConfirmation();
      $("#register-result").hidden = false;
      $("#register-result").scrollIntoView({ block: "nearest", behavior: "smooth" });
    });

    [loginForm, registerForm].forEach((form) => {
      form.addEventListener("input", () => {
        const result = form === loginForm ? $("#login-result") : $("#register-result");
        result.hidden = true;
      });
    });

    function openRecovery() {
      const dialog = $("#recovery-dialog");
      if (!dialog.open) {
        $("#recovery-result").hidden = true;
        dialog.showModal();
      }
    }

    $$('[data-open-recovery]').forEach((button) => button.addEventListener("click", openRecovery));

    $("#recovery-form").addEventListener("submit", (event) => {
      event.preventDefault();
      const form = event.currentTarget;
      if (!form.checkValidity()) {
        form.reportValidity();
        return;
      }
      $("#recovery-result").hidden = false;
      $("#recovery-email").value = "";
      $("#recovery-submit").hidden = true;
    });

    const methodContent = {
      passkey: {
        title: "Passkey 登录",
        description: "真实环境需要由服务器生成并校验认证挑战，验证签名、用户句柄、挑战来源与有效期，再创建或轮换服务端会话。此按钮只展示入口位置。"
      },
      oidc: {
        title: "企业 OIDC 登录",
        description: "真实环境应由部署方配置受信任的身份提供商，使用授权码流程与 PKCE，并在服务端验证 state、nonce、issuer、签名、重定向地址和授权码。此按钮不会发起跳转。"
      }
    };

    $$('[data-auth-method]').forEach((button) => {
      button.addEventListener("click", () => {
        const content = methodContent[button.dataset.authMethod];
        $("#method-title").textContent = content.title;
        $("#method-description").textContent = content.description;
        $("#method-dialog").showModal();
      });
    });

    const legalContent = {
      terms: {
        title: "用户协议（原型占位）",
        html: "<p>此说明用于展示注册流程中的协议阅读入口，不构成正式法律文本。</p><h3>账号与服务</h3><p>正式协议应说明账号责任、服务范围、可用性、费用、内容边界、终止条件与争议处理方式。</p><h3>安全使用</h3><p>使用者应妥善保护账号与 API Key，不得利用服务从事违法或侵害他人权益的活动。</p>"
      },
      privacy: {
        title: "隐私政策（原型占位）",
        html: "<p>此说明用于展示隐私政策入口，不构成正式法律文本。</p><h3>数据与目的</h3><p>正式政策应列明账号数据、调用日志、计量数据的收集目的、保存期限、共享范围与删除机制。</p><h3>你的权利</h3><p>正式政策还应提供访问、更正、删除、导出与撤回授权的方式及联系渠道。</p>"
      }
    };

    $$('[data-legal]').forEach((button) => {
      button.addEventListener("click", () => {
        const content = legalContent[button.dataset.legal];
        $("#legal-title").textContent = content.title;
        $("#legal-content").innerHTML = content.html;
        $("#legal-dialog").showModal();
      });
    });

    $$('[data-close-dialog]').forEach((button) => {
      button.addEventListener("click", () => button.closest("dialog").close());
    });

    $$("dialog").forEach((dialog) => {
      dialog.addEventListener("click", (event) => {
        if (event.target !== dialog) return;
        const rect = dialog.getBoundingClientRect();
        if (event.clientX < rect.left || event.clientX > rect.right || event.clientY < rect.top || event.clientY > rect.bottom) dialog.close();
      });
      dialog.addEventListener("close", () => {
        if (dialog.id === "recovery-dialog") {
          $("#recovery-form").reset();
          $("#recovery-result").hidden = true;
          $("#recovery-submit").hidden = false;
          if (window.location.hash.includes("recovery=1")) history.replaceState(null, "", "#/login");
        }
      });
    });

    window.addEventListener("hashchange", renderMode);
    renderMode();
  }

  initHomepage();
  initAuthentication();
})();
