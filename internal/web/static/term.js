/* The live terminal (Tools page dialog and /admin/tools/term). The panel is a re-authentication form, then an xterm.js
   terminal on a WebSocket. Keys go to the device as they are typed; Escape and Ctrl+C belong to the device (Ctrl+C copies only while text is selected; Ctrl+Shift+C/V, right-click
   and middle-click copy and paste), so the
   dialog never closes from the keyboard while a session is live: it has a Close button, which asks first.
   xterm.js is vendored (static/vendor/xterm) and loaded only when a terminal is opened. */
(function () {
  "use strict";
  var doc = document;
  function $(s, r) { return (r || doc).querySelector(s); }
  function $$(s, r) { return Array.prototype.slice.call((r || doc).querySelectorAll(s)); }
  function enc(s) { return new TextEncoder().encode(s); }

  var KEYS = { esc: "\x1b", tab: "\t", ctrlc: "\x03", ctrld: "\x04", up: "\x1b[A", down: "\x1b[B", right: "\x1b[C", left: "\x1b[D" };
  var libs = null;
  function load(root) {
    if (!libs) {
      libs = Promise.all([import(root.getAttribute("data-xterm")), import(root.getAttribute("data-fit"))]).then(function (m) {
        return { Terminal: m[0].Terminal, FitAddon: m[1].FitAddon };
      });
      libs.catch(function () { libs = null; });
    }
    return libs;
  }

  /* the terminal's colours are the page's tokens, so both themes work and a theme change repaints it */
  function theme() {
    var cs = getComputedStyle(doc.documentElement);
    function v(n) { return cs.getPropertyValue(n).trim(); }
    return {
      background: v("--inset"), foreground: v("--ink"), cursor: v("--brand"), cursorAccent: v("--inset"),
      selectionBackground: v("--brand-soft"), selectionForeground: v("--ink"),
      black: v("--ink"), red: v("--bad"), green: v("--ok"), yellow: v("--warn"), blue: v("--info"), magenta: v("--chart-3"),
      cyan: v("--brand-ink"), white: v("--muted"),
      brightBlack: v("--muted"), brightRed: v("--bad"), brightGreen: v("--ok"), brightYellow: v("--warn"), brightBlue: v("--info"),
      brightMagenta: v("--chart-3"), brightCyan: v("--brand"), brightWhite: v("--ink")
    };
  }

  var panels = [];

  function Panel(root) {
    var self = this;
    this.root = root;
    this.dialog = root.closest("dialog");
    this.form = $("[data-term-form]", root);
    this.host = $("[data-term-host]", root);
    this.err = $("[data-term-err]", root);
    this.endNote = $("[data-term-end]", root);
    this.pill = $("[data-term-state]", root);
    this.label = $("[data-term-label]", root);
    this.keys = $("[data-term-keys]", root);
    this.reconnect = $("[data-term-reconnect]", root);
    this.warn = $("[data-term-warn]", root);
    this.warnMsg = $("[data-term-warn-msg]", root);
    this.extendBtn = $("[data-term-extend]", root);
    this.target = root.getAttribute("data-target") || "";
    this.name = root.getAttribute("data-label") || "";
    this.live = false;     // a session is connected (or connecting)
    this.closing = false;  // the person asked to end it
    this.term = null;
    this.fit = null;
    this.ws = null;
    this.ro = null;
    panels.push(this);

    this.form.addEventListener("submit", function (e) { e.preventDefault(); self.auth(); });
    this.reconnect.addEventListener("click", function () { self.showAuth(); });
    /* extending is a deliberate click or keypress on this button; the server logs it */
    if (this.extendBtn) this.extendBtn.addEventListener("click", function () { self.sendCtl({ t: "extend" }); if (self.term) self.term.focus(); });
    $("[data-term-newtab]", root).addEventListener("click", function () { self.newTab(); });
    var close = $("[data-term-close]", root);
    if (close) close.addEventListener("click", function () { self.close(); });
    var leave = $("[data-term-leave]", root);
    if (leave) leave.addEventListener("click", function (e) { if (!self.confirmEnd("Leave this page and end the live session?")) e.preventDefault(); else self.hangup("you left the page"); });
    $$("[data-k]", this.keys).forEach(function (b) {
      b.addEventListener("pointerdown", function (e) { e.preventDefault(); }); // keep the terminal focused
      b.addEventListener("click", function () { self.send(KEYS[b.getAttribute("data-k")] || ""); if (self.term) self.term.focus(); });
    });
    if (this.dialog) {
      // Escape belongs to the device while the terminal has focus, and a live session is never closed by the keyboard
      this.dialog.addEventListener("cancel", function (e) { if (self.live || self.termFocused()) e.preventDefault(); });
      // a click on the backdrop must not close it (app.js would): the dialog stops the click before it gets there
      this.dialog.addEventListener("click", function (e) { if (e.target === self.dialog) e.stopPropagation(); });
      // Some browsers close a dialog after a second Escape however it was cancelled; a live session reopens it at once
      this.dialog.addEventListener("close", function () {
        if (self.live && !self.closing) setTimeout(function () { if (self.live && !self.dialog.open) { self.dialog.showModal(); self.focusTerm(); } }, 0);
      });
    }
    this.setState("idle");
    if (!this.dialog && this.target) this.showAuth();
  }

  Panel.prototype.termFocused = function () { return !!(this.host && this.host.contains(doc.activeElement)); };
  Panel.prototype.focusTerm = function () { var t = this.term; if (t) setTimeout(function () { t.focus(); }, 0); };

  var STATES = {
    idle: ["Not connected", "unknown"], auth: ["Confirm to connect", "pending"], connecting: ["Connecting", "pending"],
    live: ["Connected", "live"], down: ["Disconnected", "offline"]
  };
  Panel.prototype.setState = function (k) {
    var s = STATES[k];
    this.state = k;
    this.pill.textContent = s[0];
    this.pill.className = "pill " + s[1];
  };

  Panel.prototype.setTarget = function (key, name) {
    this.target = key; this.name = name;
    this.root.setAttribute("data-target", key); this.root.setAttribute("data-label", name);
    this.label.textContent = name;
    $("input[name=target]", this.form).value = key;
  };

  Panel.prototype.showAuth = function () {
    this.teardown();
    this.endNote.hidden = true;
    this.err.hidden = true;
    this.host.hidden = true;
    this.keys.hidden = true;
    this.reconnect.hidden = true;
    this.warn.hidden = true;
    this.form.hidden = false;
    $("input[name=password]", this.form).value = "";
    $("input[name=code]", this.form).value = "";
    this.setState("auth");
    var pw = $("input[name=password]", this.form);
    setTimeout(function () { pw.focus(); }, 30);
  };

  Panel.prototype.teardown = function () {
    this.live = false;
    if (this.ws) { var w = this.ws; this.ws = null; w.onclose = w.onmessage = w.onerror = null; try { w.close(); } catch (e) {} }
    if (this.ro) { this.ro.disconnect(); this.ro = null; }
    if (this.term) { try { this.term.dispose(); } catch (e) {} this.term = null; }
    this.host.textContent = "";
  };

  Panel.prototype.auth = function () {
    var self = this, btn = $("button", this.form);
    this.err.hidden = true;
    if (btn.disabled) return;
    btn.disabled = true;
    var body = new URLSearchParams(new FormData(this.form));
    fetch(this.form.getAttribute("action"), { method: "POST", body: body, credentials: "same-origin", headers: { "X-CSRF-Token": body.get("_csrf") } })
      .then(function (r) { return r.json().catch(function () { return { error: "The server answered with an error (" + r.status + ")." }; }).then(function (j) { return [r.ok, j]; }); })
      .then(function (x) {
        btn.disabled = false;
        if (!x[0] || !x[1].ticket) { self.err.textContent = x[1].error || "Could not confirm."; self.err.hidden = false; return; }
        $("input[name=password]", self.form).value = "";
        $("input[name=code]", self.form).value = "";
        self.connect(x[1].ticket);
      })
      .catch(function () { btn.disabled = false; self.err.textContent = "Could not reach the server. Check your connection and try again."; self.err.hidden = false; });
  };

  Panel.prototype.connect = function (ticket) {
    var self = this;
    this.form.hidden = true;
    this.host.hidden = false;
    this.keys.hidden = !(matchMedia("(pointer:coarse)").matches || innerWidth <= 640);
    this.setState("connecting");
    this.live = true;
    this.closing = false;
    load(this.root).then(function (L) {
      if (!self.live) return;
      var t = new L.Terminal({ cursorBlink: true, scrollback: 5000, fontFamily: getComputedStyle(doc.documentElement).getPropertyValue("--f-mono") || "monospace",
        fontSize: 14, theme: theme(), allowProposedApi: false, convertEol: false });
      var fit = new L.FitAddon();
      t.loadAddon(fit);
      t.open(self.host);
      self.term = t; self.fit = fit;
      try { fit.fit(); } catch (e) {}
      t.attachCustomKeyEventHandler(function (ev) {
        if (ev.type === "keydown" && ev.key === "F6") { ev.preventDefault(); var b = $("[data-term-newtab]", self.root); if (b) b.focus(); return false; }
        if (ev.type === "keydown" && (ev.ctrlKey || ev.metaKey) && !ev.altKey) {
          var k = ev.key.toLowerCase();
          /* Ctrl+Shift+C / Ctrl+Insert / Cmd+C copy; plain Ctrl+C copies only while text is selected, else it is the device's interrupt */
          if ((k === "c" && (ev.shiftKey || ev.metaKey || t.hasSelection())) || (ev.key === "Insert" && !ev.shiftKey)) {
            if (t.hasSelection()) { ev.preventDefault(); self.copy(); return false; }
            if (ev.shiftKey || ev.metaKey) return false;
          } else if ((k === "v" && (ev.shiftKey || ev.metaKey)) || (ev.key === "Insert" && ev.shiftKey)) {
            /* the browser's own paste event reaches xterm's textarea and goes through onData: let it, unless the Clipboard API is the only route */
            return true;
          }
        }
        return true;
      });
      /* right-click: copy a selection, else paste; middle-click pastes. Both are user gestures, so the Clipboard API allows them */
      self.host.addEventListener("contextmenu", self.onCtx = function (ev) {
        ev.preventDefault();
        if (t.hasSelection()) { self.copy(); t.clearSelection(); } else self.paste();
        t.focus();
      });
      self.host.addEventListener("auxclick", self.onAux = function (ev) {
        if (ev.button !== 1) return;
        ev.preventDefault();
        self.paste();
        t.focus();
      });
      self.host.addEventListener("mousedown", self.onDown = function (ev) { if (ev.button === 1) ev.preventDefault(); }); // no autoscroll
      t.onData(function (d) { self.send(d); });
      t.onBinary(function (d) { if (self.ws && self.ws.readyState === 1) { var a = new Uint8Array(d.length); for (var i = 0; i < d.length; i++) a[i] = d.charCodeAt(i) & 255; self.ws.send(a); } });
      t.onResize(function (s) { self.sendCtl({ t: "resize", c: s.cols, r: s.rows }); });
      var pend = 0;
      self.ro = new ResizeObserver(function () { cancelAnimationFrame(pend); pend = requestAnimationFrame(function () { try { fit.fit(); } catch (e) {} }); });
      self.ro.observe(self.host);
      doc.fonts && doc.fonts.ready.then(function () { try { fit.fit(); } catch (e) {} });
      /* the one-time pass goes in the Sec-WebSocket-Protocol header, not in the URL, so no proxy log keeps it */
      var q = "target=" + encodeURIComponent(self.target) + "&cols=" + t.cols + "&rows=" + t.rows;
      var ws = new WebSocket((location.protocol === "https:" ? "wss://" : "ws://") + location.host + self.root.getAttribute("data-ws") + "?" + q, ["ftn.term.1", "ticket." + ticket]);
      ws.binaryType = "arraybuffer";
      self.ws = ws;
      self.opened = false;
      ws.onopen = function () { self.opened = true; self.focusTerm(); };
      ws.onmessage = function (e) {
        if (typeof e.data === "string") {
          var m; try { m = JSON.parse(e.data); } catch (x) { return; }
          if (m.t === "state" && m.s === "connected") { self.setState("live"); self.focusTerm(); }
          else if (m.t === "end") self.endMsg = m.msg || "";
          else if (m.t === "warn") { self.warnMsg.textContent = m.msg || "This session is about to end."; self.warn.hidden = !m.extend; }
          else if (m.t === "extended") self.warn.hidden = true;
          return;
        }
        t.write(new Uint8Array(e.data));
      };
      ws.onclose = function () { self.ended(); };
    }).catch(function () {
      self.live = false;
      self.setState("down");
      self.endNote.textContent = "The terminal could not be loaded. Reload the page and try again.";
      self.endNote.hidden = false;
      self.reconnect.hidden = false;
    });
  };

  Panel.prototype.ended = function () {
    var was = this.live;
    this.live = false;
    this.ws = null;
    this.setState("down");
    if (!was) return;
    var why = this.endMsg || (this.opened ? "The connection was lost." : "The connection was refused. The confirmation may have expired: confirm again.");
    this.endMsg = "";
    this.endNote.textContent = "Disconnected: " + why;
    this.endNote.hidden = false;
    this.reconnect.hidden = false;
    this.keys.hidden = true;
    this.warn.hidden = true;
    if (this.term) this.term.write("\r\n\x1b[31m[disconnected: " + why.replace(/[\x00-\x1f]/g, " ") + "]\x1b[0m\r\n");
  };

  /* copy the selection: Clipboard API, then the old execCommand route */
  Panel.prototype.copy = function () {
    var t = this.term, text = t ? t.getSelection() : "";
    if (!text) return;
    function legacy() {
      var ta = doc.createElement("textarea");
      ta.value = text; ta.setAttribute("readonly", ""); ta.style.position = "fixed"; ta.style.opacity = "0";
      (t.element || doc.body).appendChild(ta); ta.select();
      try { doc.execCommand("copy"); } catch (e) {}
      ta.remove(); t.focus();
    }
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text).catch(legacy); else legacy();
  };

  /* paste goes through term.paste(), which applies bracketed-paste and newline handling and then onData -> send -> the ws */
  Panel.prototype.paste = function () {
    var t = this.term;
    if (!t || !this.live) return;
    if (!navigator.clipboard || !navigator.clipboard.readText) { this.pasteNote(); return; }
    var self = this;
    navigator.clipboard.readText().then(function (text) { if (text && self.term) self.term.paste(text); }, function () { self.pasteNote(); });
  };
  Panel.prototype.pasteNote = function () {
    this.endNote.textContent = "The browser blocked reading the clipboard. Use Ctrl+Shift+V to paste.";
    this.endNote.hidden = false;
    var n = this.endNote;
    setTimeout(function () { if (n.textContent.indexOf("blocked reading") > -1 && !n.closest("[data-term]").querySelector("[data-term-reconnect]:not([hidden])")) n.hidden = true; }, 4000);
  };

  Panel.prototype.send = function (s) { if (this.ws && this.ws.readyState === 1 && s) this.ws.send(enc(s)); };
  Panel.prototype.sendCtl = function (o) { if (this.ws && this.ws.readyState === 1) this.ws.send(JSON.stringify(o)); };

  Panel.prototype.confirmEnd = function (msg) { return !this.live || window.confirm(msg); };

  /* ends the session on purpose: the server is told, so the log says "you closed the session" */
  Panel.prototype.hangup = function (why) {
    if (!this.live) return;
    this.closing = true;
    this.sendCtl({ t: "bye" });
    this.live = false;
    if (this.ws) { var w = this.ws; this.ws = null; w.onclose = null; setTimeout(function () { try { w.close(); } catch (e) {} }, 300); }
  };

  Panel.prototype.close = function () {
    if (!this.confirmEnd("End the live session on " + this.name + " and close the terminal?")) return;
    this.hangup();
    this.teardown();
    this.setState("idle");
    if (this.dialog) this.dialog.close();
  };

  /* the standalone page for the same device. A live session here ends first: an OLT takes one session at a time, and
     the new page asks for the password and code again. */
  Panel.prototype.newTab = function () {
    if (!this.target) return;
    if (!this.confirmEnd("Open " + this.name + " in a new tab? The session here ends and the new tab asks for your password and code again.")) return;
    var url = this.root.getAttribute("data-newtab") + "?target=" + encodeURIComponent(this.target);
    var wasLive = this.live;
    this.hangup();
    if (this.dialog) { this.teardown(); this.setState("idle"); this.dialog.close(); }
    if (wasLive && !this.dialog) { this.setState("down"); this.endNote.textContent = "This session was moved to a new tab."; this.endNote.hidden = false; this.reconnect.hidden = false; }
    window.open(url, "_blank", "noopener");
  };

  /* ---- the Tools page: buttons that open the dialog for the selected router or OLT ---- */
  doc.addEventListener("click", function (e) {
    var b = e.target.closest && e.target.closest("[data-term-open]");
    if (!b) return;
    var dlg = $("[data-term-dialog]");
    if (!dlg) return;
    e.preventDefault();
    var p = dlg.__panel || (dlg.__panel = new Panel($("[data-term]", dlg)));
    var sel = $(b.getAttribute("data-term-from"));
    if (!sel || !sel.value) return;
    var key = b.getAttribute("data-term-open") + ":" + sel.value, name = sel.options[sel.selectedIndex].text;
    if (p.live && p.target !== key && !window.confirm("End the live session on " + p.name + " and open " + name + "?")) return;
    if (p.live && p.target === key) { if (!dlg.open) dlg.showModal(); p.focusTerm(); return; }
    p.hangup();
    p.setTarget(key, name);
    p.showAuth();
    dlg.__from = b;
    if (!dlg.open) dlg.showModal();
    if (!dlg.__ret) {
      dlg.__ret = true;
      dlg.addEventListener("close", function () { var f = dlg.__from; if (f && f.isConnected && !p.live) setTimeout(function () { f.focus(); }, 0); });
    }
  });

  /* the standalone page has its panel in the page itself */
  $$("[data-term]").forEach(function (r) { if (!r.closest("dialog")) new Panel(r); });

  /* a live session survives neither a reload nor a closed tab: ask first */
  window.addEventListener("beforeunload", function (e) {
    if (panels.some(function (p) { return p.live; })) { e.preventDefault(); e.returnValue = ""; }
  });

  /* the theme can change while a terminal is open */
  new MutationObserver(function () { panels.forEach(function (p) { if (p.term) p.term.options.theme = theme(); }); })
    .observe(doc.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
  if (matchMedia) matchMedia("(prefers-color-scheme:dark)").addEventListener("change", function () { panels.forEach(function (p) { if (p.term) p.term.options.theme = theme(); }); });
})();
