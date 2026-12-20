(function () {
  let loadingPromise = null;
  let dialogStylesInjected = false;

  function loadCodeMirror() {
    if (window.SonarCodeMirror) return Promise.resolve(window.SonarCodeMirror);
    if (!loadingPromise) {
      loadingPromise = new Promise(function (resolve, reject) {
        const script = document.createElement("script");
        script.src = "/shared/vendor/codemirror/sonar-codemirror.js";
        script.onload = function () {
          if (window.SonarCodeMirror) resolve(window.SonarCodeMirror);
          else reject(new Error("editor bundle did not initialize"));
        };
        script.onerror = function () { reject(new Error("failed to load editor bundle")); };
        document.head.appendChild(script);
      });
    }
    return loadingPromise;
  }

  function editBlockedLabel(t, reason) {
    if (reason === "binary") return t("editBlockedBinary");
    if (reason === "encoding") return t("editBlockedEncoding");
    if (reason === "too_large") return t("editBlockedTooLarge");
    return t("editUnavailable");
  }

  function injectDialogStyles() {
    if (dialogStylesInjected) return;
    dialogStylesInjected = true;
    const style = document.createElement("style");
    style.textContent =
      ".sonar-modal-backdrop{position:fixed;inset:0;z-index:100;display:flex;align-items:center;justify-content:center;background:rgba(0,0,0,0.45);}" +
      ".sonar-modal-card{width:min(420px,calc(100vw - 32px));padding:18px;border-radius:10px;background:var(--bg-elevated);border:1px solid var(--border-strong);box-shadow:0 16px 48px rgba(0,0,0,0.4);display:flex;flex-direction:column;gap:12px;}" +
      ".sonar-modal-title{font-size:14px;font-weight:600;color:var(--text-primary);}" +
      ".sonar-modal-desc{font-size:12.5px;line-height:1.55;color:var(--text-secondary);}" +
      ".sonar-modal-actions{display:flex;justify-content:flex-end;gap:8px;margin-top:2px;}" +
      ".sonar-modal-btn{border:1px solid var(--border-default);background:var(--bg-active);color:var(--text-primary);border-radius:6px;padding:5px 11px;font-size:12px;cursor:pointer;}" +
      ".sonar-modal-btn:hover{background:var(--bg-hover);}" +
      ".sonar-modal-btn.primary{background:var(--text-primary);color:var(--bg-canvas);border-color:transparent;font-weight:500;}" +
      ".sonar-modal-btn.danger{background:var(--accent-warning);color:#1a1400;border-color:transparent;font-weight:500;}" +
      "@media (prefers-reduced-motion: reduce){*{transition:none!important;animation:none!important;}}";
    document.head.appendChild(style);
  }

  function showConflictDialog(opts) {
    opts = opts || {};
    injectDialogStyles();
    const t = window.sonar.t.bind(window.sonar);
    const backdrop = document.createElement("div");
    backdrop.className = "sonar-modal-backdrop";
    const card = document.createElement("div");
    card.className = "sonar-modal-card";
    backdrop.appendChild(card);

    const close = function () {
      if (backdrop.parentNode) backdrop.parentNode.removeChild(backdrop);
      document.removeEventListener("keydown", onKey, true);
    };
    const onKey = function (e) {
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); }
    };

    const title = document.createElement("div");
    title.className = "sonar-modal-title";
    title.textContent = opts.title || t("conflictTitle");
    const desc = document.createElement("div");
    desc.className = "sonar-modal-desc";
    desc.textContent = opts.desc || t("conflictDesc");
    const actions = document.createElement("div");
    actions.className = "sonar-modal-actions";

    const cancelBtn = document.createElement("button");
    cancelBtn.className = "sonar-modal-btn";
    cancelBtn.textContent = t("cancel");
    cancelBtn.onclick = function () { close(); if (opts.onCancel) opts.onCancel(); };

    const reloadBtn = document.createElement("button");
    reloadBtn.className = "sonar-modal-btn danger";
    reloadBtn.textContent = t("reloadFromDisk");
    reloadBtn.onclick = function () { close(); if (opts.onReload) opts.onReload(); };

    const overwriteBtn = document.createElement("button");
    overwriteBtn.className = "sonar-modal-btn primary";
    overwriteBtn.textContent = t("overwriteSave");
    overwriteBtn.onclick = function () { close(); if (opts.onOverwrite) opts.onOverwrite(); };

    actions.appendChild(cancelBtn);
    actions.appendChild(reloadBtn);
    actions.appendChild(overwriteBtn);
    card.appendChild(title);
    card.appendChild(desc);
    card.appendChild(actions);
    document.body.appendChild(backdrop);
    document.addEventListener("keydown", onKey, true);
  }

  window.SonarEdit = {
    loadCodeMirror: loadCodeMirror,
    editBlockedLabel: editBlockedLabel,
    showConflictDialog: showConflictDialog,
  };
})();
