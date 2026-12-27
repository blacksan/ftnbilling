/* Odin Connect admin: small vanilla script. No framework, no network except
   this site. Every handler the pages used to carry inline lives here, so the
   admin CSP can refuse inline script. */
"use strict";
(function () {
  var doc = document, root = doc.documentElement;
  function $(s, r) { return (r || doc).querySelector(s); }
  function $$(s, r) { return Array.prototype.slice.call((r || doc).querySelectorAll(s)); }
  function el(tag, cls, text) { var e = doc.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  // cap: a status word as a label ("in_stock" -> "In stock"), the same rule as the server's label().
  function cap(v) { v = String(v == null ? "" : v).replace(/[_-]+/g, " ").trim(); return v ? v.charAt(0).toUpperCase() + v.slice(1) : v; }
  // when: one date format for the whole admin, "2 Dec 2026, 07:54" (24-hour, East Africa Time), as the server writes it.
  var MON = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  // withSec adds the seconds (HH:mm:ss) for the live "Updated" and "Read" stamps.
  function when(d, withSec) {
    var p = {};
    try {
      new Intl.DateTimeFormat("en-GB", { timeZone: "Africa/Nairobi", year: "numeric", month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false })
        .formatToParts(d).forEach(function (x) { p[x.type] = x.value; });
    } catch (e) { var e3 = new Date(d.getTime() + 3 * 3600 * 1000); p = { day: e3.getUTCDate(), month: e3.getUTCMonth() + 1, year: e3.getUTCFullYear(), hour: e3.getUTCHours(), minute: e3.getUTCMinutes(), second: e3.getUTCSeconds() }; }
    var two = function (n) { n = String(Number(n)); return n.length < 2 ? "0" + n : n; };
    return Number(p.day) + " " + MON[Number(p.month) - 1] + " " + p.year + ", " + two(Number(p.hour) % 24) + ":" + two(p.minute) + (withSec ? ":" + two(p.second) : "");
  }
  // lockIcon: the duotone padlock of the admin icon set (a locked port), in place of an emoji.
  function lockIcon() {
    var ns = "http://www.w3.org/2000/svg", sv = doc.createElementNS(ns, "svg");
    sv.setAttribute("viewBox", "0 0 24 24"); sv.setAttribute("class", "lock"); sv.setAttribute("aria-hidden", "true");
    [["M7.4 10V7.6a4.6 4.6 0 0 1 9.2 0V10h-2.4V7.6a2.2 2.2 0 0 0-4.4 0V10z", ".4"], ["M6.4 9.6h11.2a2 2 0 0 1 2 2v7.2a2.6 2.6 0 0 1-2.6 2.6H7a2.6 2.6 0 0 1-2.6-2.6v-7.2a2 2 0 0 1 2-2z", ""]].forEach(function (d) {
      var p = doc.createElementNS(ns, "path"); p.setAttribute("d", d[0]); if (d[1]) p.setAttribute("opacity", d[1]); sv.appendChild(p);
    });
    return sv;
  }
  function csrf() { var i = $("input[name=_csrf]"); return i ? i.value : ""; }
  function enc(v) { return encodeURIComponent(v); }
  function getJSON(url) {
    return fetch(url, { credentials: "same-origin", headers: { Accept: "application/json" } }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (j) { j.__status = r.status; return j; });
    });
  }
  function postForm(url, data) {
    var body = new URLSearchParams();
    for (var k in data) if (data[k] != null) body.append(k, data[k]);
    body.set("_csrf", csrf());
    return fetch(url, { method: "POST", credentials: "same-origin", body: body, headers: { Accept: "application/json", "Content-Type": "application/x-www-form-urlencoded" } })
      .then(function (r) { return r.json().catch(function () { return {}; }).then(function (j) { j.__status = r.status; return j; }); });
  }

  /* ---- theme: system, light, dark ------------------------------------------ */
  var MODES = ["system", "light", "dark"], LABEL = { system: "System", light: "Light", dark: "Dark" };
  function themeNow() { var t = root.getAttribute("data-theme"); return t === "light" || t === "dark" ? t : "system"; }
  function themeSet(m) {
    if (m === "system") { root.removeAttribute("data-theme"); try { localStorage.removeItem("ftn-theme"); } catch (e) {} }
    else { root.setAttribute("data-theme", m); try { localStorage.setItem("ftn-theme", m); } catch (e) {} }
    themeLabel();
  }
  function themeLabel() {
    var n = MODES[(MODES.indexOf(themeNow()) + 1) % 3];
    $$("[data-theme-btn]").forEach(function (b) {
      b.setAttribute("aria-label", "Theme: " + LABEL[themeNow()] + ". Switch to " + LABEL[n]);
      b.title = "Theme: " + LABEL[themeNow()];
      var t = b.querySelector("[data-theme-text]"); if (t) t.textContent = "Theme: " + LABEL[themeNow()];
    });
  }
  doc.addEventListener("click", function (e) {
    var b = e.target.closest("[data-theme-btn]");
    if (b) { themeSet(MODES[(MODES.indexOf(themeNow()) + 1) % 3]); toast("Theme: " + LABEL[themeNow()]); }
  });
  themeLabel();

  /* ---- toasts ---------------------------------------------------------------- */
  function toast(msg, bad) {
    var box = $("#toasts"); if (!box) return;
    var t = el("div", "toast" + (bad ? " bad" : "")); t.appendChild(el("span", "", msg));
    var x = el("button", "", "×"); x.type = "button"; x.setAttribute("aria-label", "Dismiss"); x.onclick = function () { t.remove(); };
    t.appendChild(x); box.appendChild(t);
    setTimeout(function () { t.remove(); }, 5000);
  }
  var flash = $("[data-flash]");
  if (flash) {
    toast(flash.textContent, flash.classList.contains("bad"));
    flash.hidden = true;
    try {
      var u = new URL(location.href);
      if (u.searchParams.has("msg")) { u.searchParams.delete("msg"); history.replaceState(null, "", u.pathname + u.search + u.hash); }
    } catch (e) {}
  }

  /* ---- sidebar ---------------------------------------------------------------- */
  function navOpen(on) { doc.body.classList.toggle("nav-open", on); }
  doc.addEventListener("click", function (e) {
    if (e.target.closest("[data-nav-open]")) navOpen(true);
    else if (e.target.closest("[data-nav-close]") || e.target.closest(".side a.nav")) navOpen(false);
  });
  var saved = {};
  try { saved = JSON.parse(localStorage.getItem("ftn-nav") || "{}") || {}; } catch (e) {}
  $$(".side details[data-g]").forEach(function (d) {
    var g = d.getAttribute("data-g");
    if (saved[g] === false && !d.querySelector("[aria-current=page]")) d.open = false;
    d.addEventListener("toggle", function () { saved[g] = d.open; try { localStorage.setItem("ftn-nav", JSON.stringify(saved)); } catch (e) {} });
  });
  /* the side rail's toggle: folds the desktop rail to icons and opens it again; it stays as left (theme.js applies the state
     before the first paint). Open is the default and is stored as no value; the toggle is hidden in the phone drawer. */
  function railFolded() { return root.getAttribute("data-rail") === "folded"; }
  function railToggleLabel() {
    $$("[data-rail-pin]").forEach(function (b) {
      var t = railFolded() ? "Expand the menu" : "Collapse the menu";
      b.setAttribute("aria-expanded", railFolded() ? "false" : "true");
      b.setAttribute("aria-label", t); b.title = t;
    });
  }
  doc.addEventListener("click", function (e) {
    if (!e.target.closest("[data-rail-pin]")) return;
    var fold = !railFolded();
    if (fold) root.setAttribute("data-rail", "folded"); else root.removeAttribute("data-rail");
    try { if (fold) localStorage.setItem("ftn-rail", "folded"); else localStorage.removeItem("ftn-rail"); } catch (err) {}
    railToggleLabel();
  });
  railToggleLabel();
  /* the account menu is a popover attached to the chip at the foot of the rail: keep the chip's state in step */
  var am = $("#acct-menu"), who = $(".acct .who");
  if (am && who) {
    who.setAttribute("aria-expanded", "false");
    am.addEventListener("toggle", function (e) { who.setAttribute("aria-expanded", e.newState === "open" ? "true" : "false"); });
    /* a browser without popover (Safari before 17, Firefox before 125) would show the menu open for good: toggle it here */
    if (!HTMLElement.prototype.hasOwnProperty("popover")) {
      var amSet = function (open) { am.hidden = !open; who.setAttribute("aria-expanded", open ? "true" : "false"); };
      amSet(false);
      who.addEventListener("click", function () { amSet(am.hidden); });
      doc.addEventListener("click", function (e) { if (!am.hidden && !am.contains(e.target) && !who.contains(e.target)) amSet(false); });
      doc.addEventListener("keydown", function (e) { if (e.key === "Escape" && !am.hidden) { amSet(false); who.focus(); } });
    }
  }
  var rs = $("#router-switch");
  if (rs) rs.addEventListener("change", function () { location.href = "/admin/site/select?site=" + enc(rs.value) + "&next=" + enc(rs.getAttribute("data-next") || "/admin"); });
  /* tab strips: bring the current tab into view and fade the edge that has more */
  $$(".tabs,.chips").forEach(function (t) {
    function edges() { t.classList.toggle("more-l", t.scrollLeft > 4); t.classList.toggle("more-r", t.scrollLeft + t.clientWidth < t.scrollWidth - 4); }
    var cur = t.querySelector("[aria-current],[aria-selected=true],.on");
    if (cur && t.scrollWidth > t.clientWidth) t.scrollLeft = Math.max(0, cur.offsetLeft - (t.clientWidth - cur.offsetWidth) / 2);
    edges(); t.addEventListener("scroll", edges, { passive: true }); window.addEventListener("resize", edges);
  });
  $$("select[data-goto]").forEach(function (s) { s.addEventListener("change", function () { location.href = s.value; }); });

  /* Overview: the Today / Money / Network switch. The links work without script (?view=); with it the views switch in
     place and the address follows, so a reload or a shared link opens the same view. */
  var views = $$("[data-ov-view]");
  if (views.length && $(".ovview")) {
    views.forEach(function (a) {
      a.addEventListener("click", function (e) {
        var v = a.getAttribute("data-ov-view"), box = $("#ov-" + v);
        if (!box || e.ctrlKey || e.metaKey || e.shiftKey) return;
        e.preventDefault();
        $$(".ovview").forEach(function (x) { x.hidden = x !== box; });
        views.forEach(function (x) { if (x === a) x.setAttribute("aria-current", "page"); else x.removeAttribute("aria-current"); });
        try { var u = new URL(location.href); if (v === "today") u.searchParams.delete("view"); else u.searchParams.set("view", v); history.replaceState(null, "", u.pathname + u.search + u.hash); } catch (err) {}
      });
    });
  }
  /* small segmented switches inside a card (Revenue: 30 days / 12 months): each button shows its pane */
  doc.addEventListener("click", function (e) {
    var b = e.target.closest("[data-pane]"); if (!b) return;
    var grp = b.parentNode, pane = $("#" + b.getAttribute("data-pane")); if (!pane) return;
    $$("[data-pane]", grp).forEach(function (x) {
      var on = x === b, p = $("#" + x.getAttribute("data-pane"));
      x.setAttribute("aria-pressed", on ? "true" : "false"); if (p) p.hidden = !on;
    });
  });

  if (location.search.indexOf("add=1") >= 0) { var ar = $("#addrouter"); if (ar) setTimeout(function () { openDlg(ar); }, 50); }

  /* ---- dialogs ------------------------------------------------------------------ */
  function openDlg(d, opener) {
    if (!d) return;
    /* focus goes back to what opened the dialog; an item of a closed More menu hands it to the menu's button */
    var from = opener || doc.activeElement;
    /* the Add equipment chooser and its forms take each other's place; focus still goes back to the page's button */
    var host = from && from.closest && from.closest("dialog[data-swap]");
    if (host && host !== d && host.open) { from = host.__from; host.close(); }
    var pop = from && from.closest && from.closest("[popover]");
    if (pop) { from = $('[popovertarget="' + pop.id + '"]') || from; try { pop.hidePopover(); } catch (err) {} }
    d.__from = from;
    if (!d.__ret) {
      d.__ret = true;
      d.addEventListener("close", function () { var b = d.__from; if (b && b.isConnected && b.focus) setTimeout(function () { b.focus(); }, 0); });
    }
    d.removeAttribute("data-now"); /* shown by the server without script (CSS); the modal takes over */
    if (!d.open) d.showModal();
    var f = (d.classList.contains("sheet") && d.querySelector("input[type=radio]:checked"))
      || d.querySelector("[autofocus],input:not([type=hidden]):not([type=radio]):not([type=checkbox]):not([disabled]),select,textarea")
      || d.querySelector("input[type=radio]:checked,input[type=radio],button:not([disabled]):not([data-close]),a[href]:not([data-close])");
    if (f) setTimeout(function () { f.focus(); }, 30);
    d.dispatchEvent(new CustomEvent("ftn:open"));
  }
  doc.addEventListener("click", function (e) {
    var o = e.target.closest("[data-open]");
    if (o) {
      e.preventDefault();
      var dlg = $("#" + o.getAttribute("data-open"));
      var pre = o.getAttribute("data-mac"), preEq = o.getAttribute("data-equipment"); // "Add a subscriber with this ONU"
      var f = dlg && $("form", dlg);
      if (f && (pre || preEq) && $("select[data-onu-select]", f)) {
        var mi = $("input[name=mac]", f); if (mi && pre) mi.value = pre;
        if (o.getAttribute("data-site")) { var rsel = $("[data-router-select]", f); if (rsel) rsel.value = o.getAttribute("data-site"); aptsFor(f, o.getAttribute("data-site")); } else aptsFor(f, "");
        var fl = o.getAttribute("data-flat"); if (fl) { var ui = $("input[name=unit]", f); if (ui) ui.value = fl; }
        var osel = $("select[data-onu-select]", f); // the ONU of the register this house gets
        if (osel) {
          osel.value = preEq || "";
          osel.dispatchEvent(new Event("ftn:sync"));
          var op = osel.options[osel.selectedIndex];
          if (op && op.value) presetApts(f, (op.getAttribute("data-apts") || o.getAttribute("data-apts") || "").split(",").filter(Boolean));
        }
        if ($("[data-step]", f)) step(f, "form");
      } else if (dlg) {
        var f0 = $("form", dlg); if (f0) aptsFor(f0, ""); // not from a device row: show every apartment again
      }
      openDlg(dlg, o); return;
    }
    var c = e.target.closest("[data-close]");
    if (c) { e.preventDefault(); var d = c.closest("dialog"); if (d) d.close(); return; }
    /* a plain link to a read-first dialog on this page (a header action such as #add or #new) opens it too */
    var hl = e.target.closest('a[href^="#"]');
    var hd = hl && hl.getAttribute("href").length > 1 ? doc.getElementById(hl.getAttribute("href").slice(1)) : null;
    if (hd && hd.tagName === "DIALOG" && hd.classList.contains("dlg")) { e.preventDefault(); openDlg(hd, hl); return; }
    if (e.target.tagName === "DIALOG" && e.target.open) e.target.close();
  });

  // Pages that need a dialog open on load (a form error, or ?add=1) carry
  // <span hidden data-autoopen="dialog-id" data-mac data-flat>.
  $$("[data-autoopen]").forEach(function (n) {
    n.setAttribute("data-open", n.getAttribute("data-autoopen"));
    setTimeout(function () { n.click(); }, 60);
  });
  doc.addEventListener("click", function (e) { if (e.target.closest("[data-print]")) window.print(); });

  /* Read-first pages (admin_readfirst.html). A dialog opened from a link to its #id (a bookmark, or a page loaded
     with the hash) opens as a modal too. A form sent from a dialog is remembered for one page load: when the answer
     comes back as an error, the same dialog opens again with the error at its top, so it is not lost behind it. */
  (function () {
    var h = location.hash && location.hash.length > 1 ? $(location.hash) : null;
    if (h && h.tagName === "DIALOG" && h.classList.contains("dlg")) {
      try { history.replaceState(null, "", location.pathname + location.search); } catch (err) {}
      setTimeout(function () { openDlg(h); }, 60);
    }
    var KEY = "ftn-dlg";
    doc.addEventListener("submit", function (e) {
      var d = e.target.closest && e.target.closest("dialog.dlg");
      if (!d || e.defaultPrevented || !d.id) return;
      var act = "";
      try { act = new URL(e.target.getAttribute("action") || "", location.href).pathname; } catch (err) {}
      try { sessionStorage.setItem(KEY, JSON.stringify({ p: location.pathname + location.search, a: act, id: d.id, t: Date.now() })); } catch (err) {}
    });
    var memo = null;
    try { memo = JSON.parse(sessionStorage.getItem(KEY) || "null"); sessionStorage.removeItem(KEY); } catch (err) {}
    var fl = $("[data-flash]");
    /* the flash's ?msg= was already taken off the address above, so path and query compare as they were sent; a
       refused form that the server shows again at its own address (an OLT save) counts as the same page */
    var here = memo && (memo.p === location.pathname + location.search || (memo.a && memo.a === location.pathname));
    if (memo && fl && fl.classList.contains("bad") && here && Date.now() - (memo.t || 0) < 60000) {
      var dl = $("#" + memo.id);
      if (dl && dl.tagName === "DIALOG" && !dl.hasAttribute("data-now")) { /* data-now: the server put the error in it */
        var box = $(".mcard", dl) || dl, note = el("div", "flash bad", fl.textContent);
        note.setAttribute("role", "alert");
        var head = $("header", box);
        if (head && head.nextSibling) box.insertBefore(note, head.nextSibling); else box.insertBefore(note, box.firstChild);
        setTimeout(function () { openDlg(dl); }, 80);
      }
    }
  })();

  /* a popover goes under its button, its right edge on the button's; above it when there is no room below */
  function placeUnder(m, btn) {
    var r = btn.getBoundingClientRect(), w = m.offsetWidth, vw = doc.documentElement.clientWidth, vh = window.innerHeight;
    var left = Math.max(8, Math.min(r.right - w, vw - w - 8)), top = r.bottom + 6;
    if (top + m.offsetHeight > vh - 8) top = Math.max(8, r.top - m.offsetHeight - 6);
    m.style.left = left + "px"; m.style.top = top + "px"; m.classList.add("placed");
  }
  /* the filter popover of a list page */
  $$(".fpop[popover]").forEach(function (m) {
    var btn = $('[popovertarget="' + m.id + '"]');
    if (!btn) return;
    m.addEventListener("toggle", function (e) {
      var open = e.newState === "open";
      btn.setAttribute("aria-expanded", open ? "true" : "false");
      if (!open) return;
      placeUnder(m, btn);
      var f = $("select,input", m); if (f) f.focus();
    });
    window.addEventListener("scroll", function () { if (m.matches(":popover-open")) placeUnder(m, btn); }, { passive: true });
    /* Tab past its last field closes it; its own button is left to toggle it */
    doc.addEventListener("focusin", function (e) { if (e.target !== btn && !m.contains(e.target) && m.matches(":popover-open")) m.hidePopover(); });
  });

  /* More menus: a native popover under its button. Arrow keys, Home and End move between the items; Escape and a
     click outside close it (the browser does that). */
  $$(".rmenu[popover]").forEach(function (m) {
    var btn = $('[popovertarget="' + m.id + '"]');
    function items() { return $$('[role=menuitem]', m).filter(function (x) { return !x.disabled; }); }
    m.addEventListener("toggle", function (e) {
      var open = e.newState === "open";
      if (btn) btn.setAttribute("aria-expanded", open ? "true" : "false");
      if (!open || !btn) return;
      placeUnder(m, btn);
      var first = items()[0]; if (first) first.focus();
    });
    m.addEventListener("keydown", function (e) {
      var l = items(), i = l.indexOf(doc.activeElement), n = -1;
      if (e.key === "ArrowDown") n = (i + 1) % l.length;
      else if (e.key === "ArrowUp") n = (i - 1 + l.length) % l.length;
      else if (e.key === "Home") n = 0;
      else if (e.key === "End") n = l.length - 1;
      else if (e.key === "Tab") { try { m.hidePopover(); } catch (err) {} return; }
      if (n < 0 || !l.length) return;
      e.preventDefault(); l[n].focus();
    });
  });

  /* A native confirm for the simple "are you sure" buttons and forms. */
  doc.addEventListener("submit", function (e) {
    var m = (e.submitter && e.submitter.getAttribute && e.submitter.getAttribute("data-confirm")) || (e.target.getAttribute && e.target.getAttribute("data-confirm"));
    if (m && !window.confirm(m)) e.preventDefault();
  }, true);

  /* Changing the OLT port or the VLAN of a router that is set up cuts the customers off until the OLT uses the
     new setting, and changing the admin LAN ports can cut off WinBox. One handler, one dialog: it asks before the
     form is sent and sets confirm=1 (OLT/VLAN) and/or confirmname (the typed router name, for the admin LAN). */
  doc.addEventListener("submit", function (e) {
    var f = e.target;
    if (!f.hasAttribute || !f.hasAttribute("data-plumb") || f.__plumbOK) return;
    var olt = $("input[name=olt]", f), vlan = $("input[name=vlan]", f), ok = $("input[name=confirm]", f);
    var lan = $("input[name=lanports]", f), nm = $("input[name=confirmname]", f);
    /* effective values: a blank OLT port means the default port, so typing the default changes nothing */
    var dflt = f.getAttribute("data-olt-default") || "sfp-sfpplus1";
    var oltChanged = !!(olt && vlan && ok) && !((olt.value.trim() || dflt) === (f.getAttribute("data-olt") || dflt) && String(parseInt(vlan.value || "0", 10) || 0) === f.getAttribute("data-vlan"));
    var norm = function (v) { return String(v || "").replace(/\s+/g, "") || "ether2"; };
    var lanChanged = !!(lan && nm) && norm(lan.value) !== norm(f.getAttribute("data-lanports"));
    if (!oltChanged && !lanChanged) return;
    e.preventDefault();
    var paused = f.hasAttribute("data-paused") ? " Automatic fixes are paused; this change is still applied now." : "";
    var oltText = "Customers on the OLT lose service until the OLT uses the new setting. The server moves the port and the VLAN on the router by itself as soon as you confirm.";
    var lanText = "You may lose your WinBox session on this port. The server keeps the old admin LAN port until the new one has a link.";
    function go() { f.__plumbOK = true; if (f.requestSubmit) f.requestSubmit(); else f.submit(); }
    if (lanChanged) {
      var text = (oltChanged ? oltText + " " : "") + lanText + " Type the router name to confirm." + paused;
      askName(oltChanged ? "Change the OLT setting and the admin LAN?" : "Change the admin LAN ports?", text, "Change it", f.getAttribute("data-name")).then(function (typed) {
        if (typed == null) return;
        nm.value = typed; if (oltChanged) ok.value = "1"; go();
      });
    } else {
      ask("Change the OLT setting?", oltText + paused, "Change it").then(function (yes) { if (!yes) return; ok.value = "1"; go(); });
    }
  }, true);

  /* A dialog that shows what a fix will do and asks for a yes. */
  function ask(title, text, yes) {
    return new Promise(function (resolve) {
      var d = el("dialog", "modal"), f = el("div", "mcard");
      var h = el("header"); h.appendChild(el("h2", "", title)); f.appendChild(h);
      f.appendChild(el("p", "", text));
      var ft = el("footer"), n = el("button", "btn ghost", "Cancel"), y = el("button", "btn", yes || "Confirm");
      n.type = y.type = "button"; ft.appendChild(n); ft.appendChild(y); f.appendChild(ft); d.appendChild(f); doc.body.appendChild(d);
      function done(v) { d.close(); d.remove(); resolve(v); }
      n.onclick = function () { done(false); }; y.onclick = function () { done(true); };
      d.addEventListener("cancel", function () { done(false); });
      d.showModal(); y.focus();
    });
  }

  // askName is ask() with the router name typed to enable the button; it resolves to the typed name, or null.
  function askName(title, text, yes, name) {
    return new Promise(function (resolve) {
      var want = name || ($("[data-setup]") || {getAttribute: function () { return ""; }}).getAttribute("data-name") || "";
      var d = el("dialog", "modal"), f = el("div", "mcard");
      var h = el("header"); h.appendChild(el("h2", "", title)); f.appendChild(h);
      f.appendChild(el("p", "", text));
      var inp = el("input"); inp.placeholder = want; inp.autocomplete = "off"; inp.setAttribute("aria-label", "Router name"); inp.setAttribute("data-confirm-name", ""); f.appendChild(inp);
      var ft = el("footer"), n = el("button", "btn ghost", "Cancel"), y = el("button", "btn danger", yes || "Confirm");
      n.type = y.type = "button"; y.disabled = true; ft.appendChild(n); ft.appendChild(y); f.appendChild(ft); d.appendChild(f); doc.body.appendChild(d);
      function done(v) { d.close(); d.remove(); resolve(v); }
      inp.addEventListener("input", function () { y.disabled = inp.value.trim() !== want; });
      n.onclick = function () { done(null); }; y.onclick = function () { done(inp.value.trim()); };
      d.addEventListener("cancel", function () { done(null); });
      d.showModal(); inp.focus();
    });
  }

  /* ---- copy buttons ------------------------------------------------------------------ */
  doc.addEventListener("click", function (e) {
    var b = e.target.closest("[data-copy],[data-copy-from]"); if (!b) return;
    var text = b.getAttribute("data-copy");
    if (text == null) { var src = $(b.getAttribute("data-copy-from")); text = src ? (src.value != null ? src.value : src.textContent) : ""; }
    function ok() {
      toast("Copied to the clipboard");
      if (b.classList.contains("ibtn")) { b.classList.add("copied"); setTimeout(function () { b.classList.remove("copied"); }, 1600); return; } /* icon-only: keep the icon */
      var o = b.textContent; b.textContent = "Copied"; setTimeout(function () { b.textContent = o; }, 1600);
    }
    if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(text).then(ok, function () { fallback(); });
    else fallback();
    function fallback() {
      var t = el("textarea"); t.value = text; t.style.position = "fixed"; t.style.opacity = "0"; doc.body.appendChild(t); t.select();
      try { doc.execCommand("copy"); ok(); } catch (x) { toast("Select the text and copy it by hand", true); } t.remove();
    }
  });
  $$("textarea[readonly],input[readonly]").forEach(function (t) { t.addEventListener("focus", function () { t.select(); }); });

  /* ---- command palette ------------------------------------------------------------------ */
  var cmd = $("#cmdk"), cq = $("#cmdk-q"), cl = $("#cmdk-list"), cTimer = 0, cSeq = 0, cItems = [], cSel = 0;
  function navEntries() {
    return $$(".side a.nav").map(function (a) { return { title: a.firstChild && a.lastChild ? a.textContent.replace(/\d+$/, "").trim() : a.textContent.trim(), href: a.getAttribute("href") }; });
  }
  function cRender(groups) {
    cl.textContent = ""; cItems = [];
    var any = false;
    groups.forEach(function (g) {
      if (!g.items || !g.items.length) return;
      any = true;
      var h = el("li", "grp", g.name); h.setAttribute("role", "presentation"); cl.appendChild(h);
      g.items.forEach(function (it) {
        var li = el("li"); li.setAttribute("role", "presentation");
        var a = el("a"); a.href = it.href; a.setAttribute("role", "option"); a.appendChild(el("b", "", it.title));
        if (it.sub) a.appendChild(el("span", "", it.sub));
        li.appendChild(a); cl.appendChild(li); cItems.push(a);
      });
    });
    if (!any) cl.appendChild(el("li", "none", cq.value ? "Nothing found. Try a house number, phone number, MAC or receipt code." : "Type to search."));
    cSel = 0; cMark();
  }
  function cMark() { cItems.forEach(function (a, i) { a.setAttribute("aria-selected", i === cSel ? "true" : "false"); if (i === cSel) a.scrollIntoView({ block: "nearest" }); }); }
  function cRun() {
    var q = cq.value.trim(), seq = ++cSeq;
    var nav = navEntries().filter(function (n) { return !q || n.title.toLowerCase().indexOf(q.toLowerCase()) >= 0; });
    var groups = [{ name: "Go to", items: nav.slice(0, q ? 5 : 12) }];
    cRender(groups);
    if (q.length < 2) return;
    getJSON("/admin/search.json?q=" + enc(q)).then(function (j) {
      if (seq !== cSeq || !j.groups) return;
      cRender(j.groups.concat(groups));
    });
  }
  function cOpen() { if (!cmd) return; cq.value = ""; cRun(); openDlg(cmd); }
  if (cmd) {
    cq.addEventListener("input", function () { clearTimeout(cTimer); cTimer = setTimeout(cRun, 160); });
    cq.addEventListener("keydown", function (e) {
      if (e.key === "ArrowDown") { e.preventDefault(); cSel = Math.min(cItems.length - 1, cSel + 1); cMark(); }
      else if (e.key === "ArrowUp") { e.preventDefault(); cSel = Math.max(0, cSel - 1); cMark(); }
      else if (e.key === "Enter" && cItems[cSel]) { e.preventDefault(); location.href = cItems[cSel].href; }
    });
  }
  doc.addEventListener("click", function (e) { if (e.target.closest("[data-open-search]")) cOpen(); });
  doc.addEventListener("keydown", function (e) {
    var typing = /^(INPUT|TEXTAREA|SELECT)$/.test((e.target.tagName || "")) || e.target.isContentEditable;
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") { e.preventDefault(); cOpen(); }
    else if (e.key === "/" && !typing && !e.metaKey && !e.ctrlKey) { e.preventDefault(); cOpen(); }
  });
  /* Scrolled down, the header becomes a small pill: the page name and the search icon (app.css, .is-mini). It collapses and
     expands at different heights so it cannot flicker, never collapses on a page too short to scroll, and opens up again
     when the keyboard lands in it. */
  var topbar = $("header.top");
  if (topbar) {
    var topName = $("[data-to-top]", topbar), topSearch = $(".kbtn", topbar), topTick = false, tabbed = false;
    /* only focus reached with Tab holds the header open: focus handed back when the search closes must not */
    doc.addEventListener("keydown", function (e) { if (e.key === "Tab") tabbed = true; }, true);
    doc.addEventListener("pointerdown", function () { tabbed = false; }, true);
    var topMini = function (on) {
      if (on === topbar.classList.contains("is-mini")) return;
      topbar.classList.toggle("is-mini", on);
      topbar.classList.add("was-mini");
      if (!topSearch) return;
      var n = Number(topSearch.getAttribute("data-alerts")) || 0;
      topSearch.setAttribute("aria-label", on && n ? "Search, " + n + (n === 1 ? " open alert" : " open alerts") : "Search");
    };
    var keyboardInTop = function () {
      var a = doc.activeElement;
      return tabbed && !!a && topbar.contains(a);
    };
    var topUpdate = function () {
      topTick = false;
      var y = window.scrollY, room = doc.documentElement.scrollHeight - window.innerHeight;
      if (y < 4 || room <= 48) topMini(false);
      else if (y > 12 && !keyboardInTop()) topMini(true);
    };
    var topQueue = function () {
      if (!topTick) { topTick = true; requestAnimationFrame(topUpdate); }
    };
    window.addEventListener("scroll", topQueue, { passive: true });
    window.addEventListener("resize", topQueue);
    topbar.addEventListener("focusin", function (e) {
      if (!tabbed || !topbar.classList.contains("is-mini")) return;
      topMini(false);
      if (e.target === topName) {
        var next = $(".crumbs a", topbar) || topSearch;
        if (next) next.focus();
      }
    });
    topbar.addEventListener("focusout", function () { setTimeout(topQueue, 0); });
    if (topName) topName.addEventListener("click", function () {
      var still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      window.scrollTo({ top: 0, behavior: still ? "auto" : "smooth" });
    });
    topQueue();
  }
  var kb = $(".kbtn kbd"); if (kb && /Mac|iPhone|iPad/.test(navigator.platform)) kb.textContent = "⌘K";

  /* ---- Add customer ------------------------------------------------------------------------- */
  var macRe = /^[0-9A-F]{12}$/;
  function fmtMAC(v) {
    var h = v.toUpperCase().replace(/[^0-9A-F]/g, "");
    return macRe.test(h) ? h.match(/.{2}/g).join(":") : v.toUpperCase();
  }
  $$("input[name=mac]").forEach(function (i) {
    i.addEventListener("blur", function () { i.value = fmtMAC(i.value.trim()); });
    i.addEventListener("paste", function () { setTimeout(function () { i.value = fmtMAC(i.value.trim()); filterDevs(i.form); }, 0); });
    i.addEventListener("input", function () { filterDevs(i.form); });
  });
  function devsFor(form) {
    var sel = $("[data-router-select]", form), box = $("[data-devlist]", form), hint = $("[data-mac-hint]", form);
    if (!sel || !box) return;
    box.textContent = ""; form._devs = [];
    if (!sel.value) { if (hint) hint.textContent = "Choose a router to see the devices it can see."; return; }
    if (hint) hint.textContent = "Looking at what this router sees…";
    getJSON("/admin/routers/devices.json?router=" + enc(sel.value)).then(function (j) {
      form._devs = j.items || [];
      if (hint) hint.textContent = form._devs.length ? "Pick a device this router can see, or paste the MAC." : (j.error ? "Could not read the router. Paste the MAC instead." : "No new devices right now. Plug the ONT in, or paste its MAC.");
      filterDevs(form);
    }).catch(function () { if (hint) hint.textContent = "Could not read the router. Paste the MAC instead."; });
  }
  function filterDevs(form) {
    var box = $("[data-devlist]", form); if (!box) return;
    var q = ($("input[name=mac]", form).value || "").toUpperCase().replace(/[^0-9A-Z]/g, "");
    box.textContent = "";
    (form._devs || []).filter(function (d) { return !q || d.mac.replace(/:/g, "").indexOf(q) >= 0 || (d.host_name || "").toUpperCase().indexOf(q) >= 0; }).slice(0, 12).forEach(function (d) {
      var b = el("button"); b.type = "button";
      b.appendChild(el("b", "", d.mac));
      b.appendChild(el("span", "", [d.vendor || "unknown vendor", d.host_name, d.ip, d.online ? "online" : "seen " + (d.seen || "")].filter(Boolean).join(" · ")));
      b.onclick = function () { $("input[name=mac]", form).value = d.mac; box.textContent = ""; };
      box.appendChild(b);
    });
  }
  $$("[data-router-select]").forEach(function (s) { s.addEventListener("change", function () { devsFor(s.form); }); });
  /* Add customer: the apartment decides the router. One router: chosen and hidden. Several: only those are offered. */
  function aptRouters(form) {
    var a = $("[data-apt-select]", form), sel = $("[data-router-select]", form), fld = $("[data-router-field]", form);
    if (!a || !sel || !fld) return;
    var o = a.options[a.selectedIndex], ids = o && o.getAttribute("data-routers") ? o.getAttribute("data-routers").split(",") : [];
    Array.prototype.forEach.call(sel.options, function (op) { op.hidden = !!op.value && ids.length > 0 && ids.indexOf(op.value) < 0; op.disabled = op.hidden; });
    if (ids.length === 1) { sel.value = ids[0]; fld.hidden = true; }
    else { fld.hidden = ids.length === 0; if (ids.indexOf(sel.value) < 0) sel.value = ""; sel.required = ids.length > 1; }
    sel.dispatchEvent(new Event("change"));
  }
  /* A device row knows its router: offer the apartments that router serves, and take the only one. */
  function aptsFor(form, siteId) {
    var a = $("[data-apt-select]", form); if (!a) return;
    if (!siteId) { // opened from anywhere else: offer every apartment again
      Array.prototype.forEach.call(a.options, function (op) { op.hidden = false; op.disabled = false; });
      a.dispatchEvent(new Event("ftn:aptsync"));
      return;
    }
    var only = [];
    Array.prototype.forEach.call(a.options, function (op) {
      if (!op.value) return;
      var ids = (op.getAttribute("data-routers") || "").split(",");
      op.hidden = op.disabled = ids.indexOf(siteId) < 0;
      if (!op.hidden) only.push(op.value);
    });
    if (only.length === 1) { a.value = only[0]; }
    a.dispatchEvent(new Event("ftn:aptsync")); // the apartment picker button follows the select
    aptRouters(form);
    var sel = $("[data-router-select]", form); if (sel && sel.value !== siteId && Array.prototype.some.call(sel.options, function (op) { return op.value === siteId; })) sel.value = siteId;
  }
  $$("[data-apt-select]").forEach(function (a) { a.addEventListener("change", function () { aptRouters(a.form); }); });
  /* An ONU of the register that sits on a PON port: preselect the apartment(s) the port serves (one: chosen; several: only those are offered). */
  function presetApts(form, ids) {
    var a = $("[data-apt-select]", form); if (!a || !ids.length) return;
    Array.prototype.forEach.call(a.options, function (op) { if (op.value) { op.hidden = op.disabled = ids.indexOf(op.value) < 0; } });
    if (ids.length === 1) a.value = ids[0];
    a.dispatchEvent(new Event("ftn:aptsync")); aptRouters(form);
  }
  $$("select[name=equipment_id]").forEach(function (s) {
    s.addEventListener("change", function () {
      var op = s.options[s.selectedIndex], f = s.form, m = $("input[name=mac]", f);
      if (op && op.value) { if (m) m.value = op.getAttribute("data-mac") || ""; presetApts(f, (op.getAttribute("data-apts") || "").split(",").filter(Boolean)); }
    });
  });
  /* Account page: the apartment card narrows its router list to the saved apartment already chosen. */
  $$("form[data-apt-move]").forEach(function (f) { aptRouters(f); });
  var ac = $("#addcustomer");
  if (ac) ac.addEventListener("ftn:open", function () { var f = $("form", ac); if (f && !f._devs) devsFor(f); });

  function step(form, name) { $$("[data-step]", form).forEach(function (n) { n.hidden = n.getAttribute("data-step") !== name; }); }
  function provRow(box, id, text, state) {
    var r = $("#" + id, box);
    if (!r) { r = el("div", "row2"); r.id = id; r.appendChild(el("span")); r.appendChild(el("span", "t")); r.appendChild(el("span", "pill")); box.appendChild(r); }
    var ic = r.firstChild; ic.className = state === "work" ? "spin" : state === "ok" ? "mk ok" : state === "wait" ? "mk wait" : ""; ic.textContent = "";
    if (state === "ok") ic.appendChild(el("span", "sr-only", "done"));
    $(".t", r).textContent = text;
    var p = $(".pill", r); p.className = "pill " + (state === "ok" ? "active" : state === "wait" ? "queued" : state === "bad" ? "failed" : "paused");
    p.textContent = state === "ok" ? "Done" : state === "wait" ? "Queued" : state === "bad" ? "Failed" : "Working";
  }
  function pollAccount(form, id) {
    var box = $(".prov", form), tries = 0;
    function tick() {
      getJSON("/admin/accounts/status.json?id=" + enc(id)).then(function (j) {
        tries++;
        if (j.text) provRow(box, "pv-router", j.text, j.state);
        if (j.done || tries > 40) {
          if (!j.done && j.state !== "bad") provRow(box, "pv-router", "Queued: applies automatically when the router answers", "wait");
          return;
        }
        setTimeout(tick, tries < 6 ? 1000 : 2500);
      }).catch(function () { setTimeout(tick, 3000); });
    }
    tick();
  }
  function ajaxForm(form, kind) {
    form.addEventListener("submit", function (e) {
      e.preventDefault();
      var old = $(".ajax-err", form); if (old) old.remove();
      var btn = $("button[type=submit]", form); if (btn) btn.disabled = true;
      var body = new URLSearchParams(new FormData(form));
      fetch(form.action, { method: "POST", credentials: "same-origin", body: body, headers: { Accept: "application/json", "Content-Type": "application/x-www-form-urlencoded" } })
        .then(function (r) { return r.json().catch(function () { return { error: "The server sent something unexpected." }; }); })
        .then(function (j) {
          if (btn) btn.disabled = false;
          var cn = $("input[name=confirm_no_address]", form);
          if (!j.ok && j.confirm && cn && window.confirm(j.error + "\n\nCreate the customer on this device anyway?")) {
            cn.value = "1"; form.requestSubmit(); return; // sent again, confirmed
          }
          if (cn) cn.value = "";
          if (!j.ok) {
            var er = el("div", "flash bad ajax-err", j.error || "That did not work."); er.setAttribute("role", "alert");
            var first = $("[data-step=form]", form); first.insertBefore(er, first.firstChild); return;
          }
          if (kind === "customer") {
            onuUsed(body.get("equipment_id"));
            step(form, "status");
            var box = $(".prov", form); box.textContent = "";
            provRow(box, "pv-acct", "Account " + (j.flat || "") + " created (" + (j.code || "") + ")", "ok");
            var rt = j.router || {};
            provRow(box, "pv-router", rt.text || "Sending it to the router…", rt.state || "work");
            if (j.warning) provRow(box, "pv-warn", j.warning, "bad");
            var v = $("[data-view-account]", form); if (v && j.url) v.href = j.url;
            if (!rt.done) pollAccount(form, j.id);
          } else if (j.command && !j.warning) {
            /* on to the new router's Setup tab, which asks for the paste line itself (below). Only the router's id is
               kept for that one page load: never the line. */
            try { sessionStorage.setItem("ftn-line", j.id); } catch (err) {}
            location.assign(j.url);
          } else {
            step(form, "status");
            $("[data-join-cmd]", form).value = j.command || ""; $("[data-join-cmd2]", form).value = j.command_nocheck || "";
            var vr = $("[data-view-router]", form); if (vr && j.url) vr.href = j.url;
            if (j.warning) { var lw = el("div", "flash bad", j.warning); lw.setAttribute("role", "alert"); var jt = $("[data-join-text]", form); jt.parentNode.insertBefore(lw, jt); }
            if (!j.command) { $("[data-join-text]", form).textContent = j.note || "Router created. Open it to make the join command."; $("[data-join-spin]", form).hidden = true; }
            else pollJoin(form, j.id);
          }
        }).catch(function () { if (btn) btn.disabled = false; toast("Could not reach the server", true); });
    });
  }
  /* An ONU just given to a house is no longer in stock: every chooser on the page drops it ("Add another"). */
  function onuUsed(id) {
    if (!id) return;
    $$("select[data-onu-select]").forEach(function (s) {
      Array.prototype.slice.call(s.options).forEach(function (o) { if (o.value === id) s.removeChild(o); });
      s.dispatchEvent(new Event("ftn:sync"));
      var hint = $(".hint", s.parentNode);
      if (s.options.length === 1 && hint) {
        var a = el("a", "", "Add it to the register"); a.href = "/admin/equipment?tab=onu#add";
        hint.textContent = "No ONU in stock. "; hint.appendChild(a); hint.appendChild(doc.createTextNode(" first."));
      }
    });
  }
  $$("form[data-ajax=customer]").forEach(function (f) {
    ajaxForm(f, "customer");
    var again = $("[data-again]", f);
    if (again) again.addEventListener("click", function () { f.reset(); step(f, "form"); aptsFor(f, ""); aptRouters(f); f._devs = null; devsFor(f); });
  });
  $$("form[data-ajax=router]").forEach(function (f) { ajaxForm(f, "router"); });

  /* ---- the paste line (router Setup tab) -------------------------------------------------------------------- */
  /* Make the line by script and put the answer's dialog and card into this page, so the address stays the Setup tab
     and a reload never posts again (a new line would cancel the one already copied). The line stays in the page only. */
  function makeLine(form) {
    var btn = $("button:not([type=button])", form), was = $("[data-line-err]", form); if (btn) btn.disabled = true;
    if (was) was.remove();
    /* said inside the dialog: a toast would sit behind its backdrop */
    function refused(msg) {
      if (btn) btn.disabled = false;
      var n = el("p", "note bad", msg); n.setAttribute("role", "alert"); n.setAttribute("data-line-err", "");
      form.insertBefore(n, form.firstChild);
      var d = form.closest("dialog"); if (d && !d.open) openDlg(d, $('[data-open="d-join"]'));
    }
    fetch(form.getAttribute("action"), { method: "POST", credentials: "same-origin", body: new URLSearchParams(new FormData(form)) })
      .then(function (r) {
        return r.text().then(function (t) {
          var page = new DOMParser().parseFromString(t, "text/html"), got = page.getElementById("d-join");
          if (!got || !got.hasAttribute("data-now")) {
            if (new URL(r.url).pathname.indexOf("/admin/login") === 0) { location.assign(r.url); return; }
            refused("The line was not made. Reload the page and try again."); return;
          }
          var old = $("#d-join"), dlg = doc.importNode(got, true);
          $$("noscript", dlg).forEach(function (n) { n.remove(); }); /* parsed without script, it would show */
          if (old.open) old.close();
          old.parentNode.replaceChild(dlg, old);
          var card = $('[aria-labelledby="su-join-h"]'), fresh = page.querySelector('[aria-labelledby="su-join-h"]');
          if (card && fresh) card.parentNode.replaceChild(doc.importNode(fresh, true), card);
          openDlg(dlg, $('[data-open="d-join"]'));
        });
      })
      .catch(function () { refused("Could not reach the server. No line was shown; try again."); });
  }
  doc.addEventListener("submit", function (e) {
    var f = e.target;
    if (e.defaultPrevented || !window.fetch || f.getAttribute("action") !== "/admin/routers/join" || !$("#d-join")) return;
    e.preventDefault(); makeLine(f);
  });
  (function () {
    var want = null;
    try { want = sessionStorage.getItem("ftn-line"); sessionStorage.removeItem("ftn-line"); } catch (err) {}
    var s = $("[data-setup]"), f = $('#d-join form[action="/admin/routers/join"]');
    if (want && s && f && s.getAttribute("data-setup") === want) makeLine(f);
  })();

  /* A field the browser refuses inside a closed "More details" (or any disclosure): open it, so the message shows. */
  doc.addEventListener("invalid", function (e) {
    var t = e.target, d = t.closest && t.closest("details:not([open])");
    if (!d) return;
    for (; d; d = d.parentElement.closest("details:not([open])")) d.open = true;
    setTimeout(function () {
      if (t.form && t.form.querySelector("input:invalid,select:invalid,textarea:invalid") !== t) return;
      t.focus(); t.reportValidity();
    }, 0);
  }, true);

  /* Add OLT: in stock without a router, installed with one, until the status is chosen by hand. */
  $$("select[data-olt-status]").forEach(function (st) {
    var site = $("[data-olt-site]", st.form);
    if (!site) return;
    function auto() { return site.value ? "installed" : "in_stock"; }
    var hand = st.value !== auto();
    st.addEventListener("change", function () { hand = true; });
    site.addEventListener("change", function () { if (!hand) st.value = auto(); });
  });

  /* ---- join progress (Add router, router page) ------------------------------------------------ */
  // The wording of the derived setup state (GET /admin/routers/setup.json). done: the router is ready.
  function joinText(j) {
    if (j.state === "ready") return ["Ready. The router is set up and every check is green.", true];
    var na = j.next_action || {};
    if (j.state === "not_started" && j.join && j.join.state === "waiting") return ["Waiting for the line to be pasted on the router", false];
    if (na.text) return [na.text, false];
    return ["Waiting for the router", false];
  }
  function pollJoin(scope, id) {
    var txt = $("[data-join-text]", scope), spin = $("[data-join-spin]", scope), n = 0;
    if (!txt) return;
    (function tick() {
      getJSON("/admin/routers/setup.json?id=" + enc(id)).then(function (r) {
        var t = joinText(r); txt.textContent = t[0];
        if (t[1]) { if (spin) { spin.className = "mk ok"; spin.textContent = ""; spin.appendChild(el("span", "sr-only", "done")); } return; }
        if (++n < 400) setTimeout(tick, 3000);
      }).catch(function () { setTimeout(tick, 5000); });
    })();
  }
  $$("[data-join-poll]").forEach(function (b) { pollJoin(b, b.getAttribute("data-join-poll")); });

  /* ---- router form: show the fields of the chosen WAN mode ------------------------------------------ */
  $$("[data-wan-form]").forEach(function (box) {
    var sel = $("[data-wan-mode]", box);
    if (!sel) return;
    var sync = function () { $$("[data-wan-only]", box).forEach(function (x) { x.hidden = x.getAttribute("data-wan-only") !== sel.value; }); };
    sel.addEventListener("change", sync); sync();
  });

  /* ---- Live now ------------------------------------------------------------------------------------- */
  function bps(v) {
    if (!v || v < 1) return "0";
    if (v >= 1e9) return (v / 1e9).toFixed(1) + " Gbps";
    if (v >= 1e6) return (v / 1e6).toFixed(v >= 1e7 ? 0 : 1) + " Mbps";
    return Math.round(v / 1e3) + " kbps";
  }
  var live = $("[data-live]");
  if (live) {
    var tab = "all", last = null;
    var tbody = $("tbody", live);
    var draw = function () {
      if (!last) return;
      var rows = (last.rows || []).filter(function (r) { return tab === "all" || (tab === "flats" && r.kind === "flat") || (tab === "unregistered" && r.kind !== "flat"); });
      tbody.textContent = "";
      rows.forEach(function (r) {
        var tr = el("tr");
        function td(label, content, cls) { var c = el("td", cls || ""); c.setAttribute("data-label", label); if (content instanceof Node) c.appendChild(content); else c.textContent = content; tr.appendChild(c); return c; }
        var who = el("td", "who"), a = el("a"); a.href = r.href || "#"; a.appendChild(el("b", "", r.flat || r.mac)); who.appendChild(a); who.appendChild(el("span", "", r.tenant || (r.kind === "flat" ? "" : "not registered"))); tr.appendChild(who);
        td("IP", r.ip || "", "mono"); td("MAC", r.mac || "", "mono");
        td("Down", bps(r.down_bps), "n"); td("Up", bps(r.up_bps), "n"); td("Plan", r.cap_bps ? bps(r.cap_bps) : "", "n");
        td("Router", r.router || "");
        tbody.appendChild(tr);
      });
      $("[data-live-empty]", live).hidden = rows.length > 0;
      $(".tw", live).hidden = rows.length === 0;
      var set = function (k, v) { var n = $("[data-stat=" + k + "]", live); if (n) n.textContent = v; };
      set("online", String(last.online || 0)); set("down", bps(last.down_bps)); set("up", bps(last.up_bps)); set("busiest", last.busiest || "None");
      var cnts = { all: (last.rows || []).length, flats: last.flats || 0, unregistered: last.unregistered || 0 };
      $$("[data-livetab]", live).forEach(function (b) { $(".n", b).textContent = cnts[b.getAttribute("data-livetab")]; });
      var st = $("[data-live-at]", live); if (st) st.textContent = "Updated " + when(new Date(), true);
    };
    var load = function () { getJSON(live.getAttribute("data-live")).then(function (j) { if (j.rows) { last = j; draw(); } }).catch(function () {}); };
    $$("[data-livetab]", live).forEach(function (b) {
      b.addEventListener("click", function () { tab = b.getAttribute("data-livetab"); $$("[data-livetab]", live).forEach(function (x) { x.setAttribute("aria-selected", x === b ? "true" : "false"); }); draw(); });
    });
    load(); setInterval(function () { if (!doc.hidden) load(); }, 10000);
  }


  /* ---- Ports tab: every physical port, enable/disable, change role --------------------------------- */
  var portsBox = $("[data-ports]");
  if (portsBox) {
    (function () {
      var rid = portsBox.getAttribute("data-ports"), rname = portsBox.getAttribute("data-name");
      var body = $("[data-ports-body]", portsBox), at = $("[data-ports-at]", portsBox), warn = $("[data-ports-warn]", portsBox), applyEl = $("[data-ports-apply]", portsBox);
      var roles = {}, busy = false, timer = null, hasLink = true;
      /* ether1, ether2, ether10, sfp-sfpplus1 ...: by name, numbers as numbers */
      function byName(a, b) { return String(a.name).localeCompare(String(b.name), undefined, { numeric: true, sensitivity: "base" }); }
      function rate(v) { return v == null ? "-" : bps(v); }
      function pill(p) {
        if (p.disabled) return el("span", "pill paused", "Disabled");
        return el("span", "pill " + (p.running ? "online" : "offline"), p.running ? "Running" : "No link");
      }
      function call(p, data) {
        data.id = rid; data.port = p.name; busy = true;
        return postForm("/admin/routers/ports/update", data).then(function (j) {
          busy = false;
          if (j.__status === 200) { toast(data.disabled === "1" ? p.name + " disabled" : data.disabled === "0" ? p.name + " enabled" : p.name + " is now: " + (roles[data.role] || data.role)); load(); return j; }
          var m = (j.error && j.error.message) || "The change was refused.";
          toast(m, true); return j;
        }).catch(function () { busy = false; toast("The server did not answer.", true); });
      }
      // The typed-name confirmation is asked only when the server says it is needed; a wrong name is refused there too.
      function withName(p, warnText, title, yes, data) {
        return askName(title, warnText, yes, rname).then(function (typed) {
          if (typed == null) return;
          data.confirm_name = typed; return call(p, data);
        });
      }
      function toggle(p) {
        var off = !p.disabled, data = { disabled: off ? "1" : "0" };
        if (off && p.confirm_disable) return withName(p, p.disable_warning + " Type the router name to disable " + p.name + ".", "Disable " + p.name + "?", "Disable", data);
        if (off) return ask("Disable " + p.name + "?", p.disable_warning || (p.name + " stops carrying traffic until you enable it."), "Disable").then(function (y) { if (y) call(p, data); });
        return call(p, data);
      }
      function setRole(p, role) {
        var data = { role: role }, label = roles[role] || role;
        var needName = p.role === "lan" || role === "olt";
        var warnText = p.role === "lan" ? p.role_warning : role === "olt" ? "All customers on the OLT go offline while the OLT uplink moves to " + p.name + "." : "";
        if (needName) return withName(p, warnText + " Type the router name to make " + p.name + ": " + label + ".", "Make " + p.name + " " + label + "?", "Change role", data);
        var msg = role === "oltmgmt" ? "Cable this port to the OLT's management port. The server gives it an address and firewall rules so only the server can reach the OLT over SSH. Nothing else is allowed on it." : "The server sets it up on the router by itself.";
        return ask("Make " + p.name + " " + label + "?", msg, "Change role").then(function (y) { if (y) call(p, data); });
      }
      function row(p) {
        var tr = el("tr");
        function td(label, content, cls) { var c = el("td", cls || ""); c.setAttribute("data-label", label); if (content instanceof Node) c.appendChild(content); else c.textContent = content; tr.appendChild(c); return c; }
        var nm = el("span"); nm.appendChild(el("b", "mono", p.name)); if (p.comment) { nm.appendChild(el("br")); nm.appendChild(el("span", "muted", p.comment)); }
        td("Port", nm, "mono wrap");
        var rl = el("span"); if (p.locked) rl.appendChild(lockIcon());
        rl.appendChild(document.createTextNode(p.role_label));
        if (p.locked) rl.appendChild(el("span", "sr-only", " (locked)"));
        if (p.flats != null) rl.appendChild(el("span", "muted", " " + p.flats + " house" + (p.flats === 1 ? "" : "s")));
        if (p.apply && p.apply.state !== "ok") { var ap = el("div", "cport " + p.apply.state, p.apply.state === "applying" ? "applying…" : (p.apply.message || "not applied")); rl.appendChild(ap); }
        if (p.note) rl.appendChild(el("div", "muted", p.note));
        if (p.warning) { var wn = el("div", "warn", p.warning); wn.style.marginTop = "4px"; rl.appendChild(wn); }
        if (p.disabled && !p.locked && p.role !== "lan") rl.appendChild(el("div", "muted", "Switched off until you enable it."));
        td("Role", rl, "pnote");
        td("Link", p.link || "").hidden = !hasLink;
        td("State", pill(p));
        td("Receive", rate(p.rx_bps), "n"); td("Send", rate(p.tx_bps), "n"); td("MAC", p.mac || "", "mono");
        var act = el("td", "pact"); act.setAttribute("data-label", "Actions");
        if (p.locked) { act.appendChild(el("span", "muted", "locked: set in the router's network settings")); }
        else if (!p.can_change) { act.appendChild(el("span", "muted", p.needs_owner ? "owner only" : "")); }
        else {
          /* the OLT uplink is not switched off here (it can be enabled): give the OLT role to another port first */
          if (p.can_disable !== false) { var b = el("button", "ghost sm", p.disabled ? "Enable" : "Disable"); b.type = "button"; b.onclick = function () { toggle(p); }; act.appendChild(b); }
          else if (p.role === "olt") { act.appendChild(el("span", "muted", "OLT port: can\u2019t be switched off here. Give the OLT role to another port first.")); }
          if (p.role_options && p.role_options.length) {
            var sel = el("select"); sel.setAttribute("aria-label", "Change the role of " + p.name);
            var o0 = el("option", "", "Change role…"); o0.value = ""; sel.appendChild(o0);
            p.role_options.forEach(function (r) { var o = el("option", "", roles[r] || r); o.value = r; sel.appendChild(o); });
            sel.onchange = function () { var v = sel.value; sel.value = ""; if (v) setRole(p, v); };
            act.appendChild(doc.createTextNode(" ")); act.appendChild(sel);
          }
        }
        tr.appendChild(act);
        return tr;
      }
      function draw(j) {
        (j.roles || []).forEach(function (r) { roles[r.key] = r.label; });
        body.textContent = "";
        var items = (j.items || []).slice().sort(byName);
        hasLink = items.some(function (p) { return p.link; });
        $$("[data-col=link]", portsBox).forEach(function (h) { h.hidden = !hasLink; });
        items.forEach(function (p) { body.appendChild(row(p)); });
        if (!(j.items || []).length) { var tr = el("tr"), c = el("td", "muted", "The router could not be read. Ports show here once it answers."); c.colSpan = 8; tr.appendChild(c); body.appendChild(tr); }
        warn.hidden = j.reachable !== false || !(j.items || []).length;
        var cp = j.customer_port || {};
        var msgs = [cp.olt_message && ("OLT uplink: " + cp.olt_message), cp.lan_message && ("Admin LAN: " + cp.lan_message), cp.state === "error" && cp.text].filter(Boolean);
        applyEl.hidden = msgs.length === 0; applyEl.className = "cport error"; applyEl.textContent = msgs.join(" ");
        at.textContent = "Read " + when(new Date(), true);
      }
      function load() {
        if (busy) return;
        getJSON("/admin/routers/ports.json?id=" + enc(rid)).then(function (j) { if (j.items) draw(j); }).catch(function () {});
      }
      load();
      timer = setInterval(function () { if (!doc.hidden && !doc.querySelector("dialog[open]")) load(); }, 5000);
      window.addEventListener("pagehide", function () { clearInterval(timer); });
    })();
  }

  /* ---- customer port: the server applies it after a save; follow "applying" until it settles ---- */
  var cpEl = $("[data-cport=applying]");
  if (cpEl) {
    var cpId = new URLSearchParams(location.search).get("id");
    var pollCP = function () {
      getJSON("/admin/routers/customer-port.json?id=" + enc(cpId)).then(function (j) {
        if (j.__status !== 200) return;
        $$("[data-cport]").forEach(function (n) { n.textContent = j.text || ""; n.setAttribute("data-cport", j.state || ""); });
        if (j.state === "applying") setTimeout(pollCP, 3000);
      }).catch(function () {});
    };
    setTimeout(pollCP, 3000);
  }

  /* ---- Router setup tab: checklist, fixes, job stepper --------------------------------------------- */
  var setup = $("[data-setup]");
  if (setup) {
    var rid = setup.getAttribute("data-setup"), list = $("[data-checks]", setup), sum = $("[data-checks-sum]", setup);
    var ORDER = { fail: 0, warn: 1, unknown: 2, ok: 3, info: 4 }, MARK = { ok: "", warn: "!", fail: "×", unknown: "?", info: "i" }; // ok: a check drawn in CSS (.check.s-ok .st)
    var allBox = $("[data-checks-all]", setup), allList = $("[data-checks-list]", setup);
    var checkRow = function (it) {
      var li = el("li", "check s-" + it.status);
      li.appendChild(el("span", "st", it.status in MARK ? MARK[it.status] : "?")); li.lastChild.setAttribute("aria-label", it.status);
      if (it.status === "ok") li.lastChild.appendChild(el("span", "sr-only", "done"));
      var body = el("div"); body.appendChild(el("h4", "", it.title));
      if (it.id === "walled.dns" && it.status === "warn" && it.detail) {
        body.appendChild(el("p", "", "Unpaid houses can still look up website names. Act only if one shows heavy DNS traffic."));
        var more = el("details"); more.appendChild(el("summary", "muted", "Details")); more.appendChild(el("p", "muted", it.detail)); body.appendChild(more);
      } else if (it.detail) body.appendChild(el("p", "", it.detail));
      var evid = (it.evidence || []).filter(function (x) { return typeof x === "string" && x.trim() !== ""; });
      if (evid.length) {
        var dt = el("details"); dt.appendChild(el("summary", "muted", "What the router said"));
        var ul = el("ul", "ev"); evid.slice(0, 12).forEach(function (x) { ul.appendChild(el("li", "", x)); }); dt.appendChild(ul); body.appendChild(dt);
      }
      var fx = it.fix || {};
      if (it.auto && it.auto.text) body.appendChild(el("p", "muted auto-" + (it.auto.state || ""), it.auto.text));
      li.appendChild(body);
      // The server applies a safe fix by itself: no button, except "Try now" after a failed automatic attempt.
      var showBtn = (fx.kind === "confirm") || (fx.kind === "auto" && (!fx.automatic || fx.try_now));
      if (showBtn && it.status !== "ok" && it.status !== "info") {
        var wrap = el("div", "fix"), b = el("button", "btn sm", fx.kind === "auto" && fx.automatic ? "Try now" : (fx.label || "Fix")); b.type = "button";
        b.onclick = function () {
          var go = fx.kind === "confirm" ? ask(fx.label || "Confirm", fx.confirm_text || "Go ahead with this change?", fx.label || "Confirm") : Promise.resolve(true);
          go.then(function (yes) {
            if (!yes) return; b.disabled = true; b.textContent = "Working…";
            postForm("/admin/routers/fix", { id: rid, check: it.id, confirm: fx.kind === "confirm" ? "1" : "" }).then(function (r) {
              if (r.ok) toast((r.applied && r.applied.length ? r.applied.join(". ") : "Fixed") + "."); else toast(r.error || "That fix did not work.", true);
              loadChecks(true);
            });
          });
        };
        wrap.appendChild(b); li.appendChild(wrap);
      }
      return li;
    };
    // The checks that need a look come first; every check (the same rows) sits behind "Show all checks".
    var renderChecks = function (j) {
      list.textContent = ""; if (allList) allList.textContent = ""; if (allBox) allBox.hidden = true;
      if (!j.items) { list.appendChild(el("li", "ph", j.error ? "The router could not be read: " + j.error : "Could not load the checklist.")); sum.textContent = ""; return; }
      var s = j.summary || {};
      if (j.items.length && j.items.every(function (it) { return it.status === "unknown"; })) { sum.textContent = ""; list.appendChild(el("li", "ph", "The router has not answered yet, so its " + j.items.length + " checks are waiting. They appear here once the tunnel is up.")); return; }
      var items = j.items.slice().sort(function (a, b) { return (ORDER[a.status] - ORDER[b.status]) || 0; });
      var need = items.filter(function (it) { return it.status === "fail" || it.status === "warn" || it.status === "unknown"; });
      var unk = items.filter(function (it) { return it.status === "unknown"; }).length;
      var parts = [(s.ok || 0) + " fine"];
      if (s.fail) parts.push(s.fail + " to fix");
      if (s.warn) parts.push(s.warn + " to look at");
      if (unk) parts.push(unk + " not read yet");
      var inf = items.filter(function (it) { return it.status === "info"; }).length; // the server's summary leaves these out; they are in "Show all checks"
      if (inf) parts.push(inf + " for information");
      sum.textContent = parts.join(" \u00b7 ") + (j.router && j.router.reachable === false ? ". The router is not reachable right now." : "");
      need.forEach(function (it) { list.appendChild(checkRow(it)); });
      if (allList) { items.forEach(function (it) { allList.appendChild(checkRow(it)); }); allBox.hidden = false; $("summary", allBox).textContent = "Show all checks (" + items.length + ")"; }
    };
    var loadChecks = function (fresh) {
      sum.textContent = "Reading the router…";
      getJSON("/admin/routers/checks.json?id=" + enc(rid) + (fresh ? "&fresh=1" : "")).then(renderChecks).catch(function () { renderChecks({}); });
    };
    var rc = $("[data-recheck]", setup); if (rc) rc.addEventListener("click", function () { loadChecks(true); });
    loadChecks(false);

    // The four set-up steps are derived by the server (GET /admin/routers/setup.json): the router
    // fetched the script, the tunnel is up, the server can log in, the checks are green. The view
    // is drawn on the server too; this keeps it fresh every few seconds until the router is ready.
    var rname = setup.getAttribute("data-name") || "";
    var view = $("[data-setup-view]", setup), stateEl = $("[data-setup-state]", setup);
    var MARKS = { failed: "\u00d7" }; // ok: a check drawn in CSS (.steps .dot.ok)
    var STATE_LABEL = { not_started: "Not started", waiting_router: "Waiting for the router", stalled: "Stalled", online: "Online, checks pending", ready: "Ready" };
    var STEP_NAME = { script_fetched: "Paste the line", tunnel_up: "Tunnel up", server_login: "Server logs in", checks_green: "Checks green" };
    var drawSetup = function (j) {
      if (!view || !j || !j.steps) return;
      var views = $$("[data-setup-view]", setup); /* the paste-line dialog may have been swapped in since */
      views.forEach(function (v) { v.textContent = ""; });
      var na = j.next_action || {}, ready = j.state === "ready";
      var tone = ready ? "ok" : j.last_error ? "bad" : "";
      var nx = el("div", "next-action" + (tone ? " " + tone : "")); nx.setAttribute("role", "status"); nx.setAttribute("data-next-kind", na.kind || "none");
      nx.appendChild(el("b", "", ready ? "Ready" : (na.text || "")));
      if (j.last_error) nx.appendChild(el("span", "", j.last_error));
      if (!view.hasAttribute("data-steps-only")) view.appendChild(nx);
      var ol = el("ol", "steps");
      j.steps.forEach(function (st) {
        var cls = st.status === "ok" ? "done" : st.status === "running" ? "now" : st.status === "failed" ? "fail" : "";
        var li = el("li", cls); li.setAttribute("data-step-key", st.key || "");
        li.appendChild(el("span", "dot" + (st.status === "ok" ? " ok" : ""), st.status === "ok" ? "" : (MARKS[st.status] || String(st.n))));
        if (st.status === "ok") li.lastChild.appendChild(el("span", "sr-only", "done"));
        var d = el("div"); d.appendChild(el("b", "", STEP_NAME[st.key] || st.title || st.key || "")); if (st.detail) d.appendChild(el("span", "", st.detail)); li.appendChild(d); ol.appendChild(li);
      });
      views.forEach(function (v) { v.appendChild(v === view ? ol : ol.cloneNode(true)); });
      if (stateEl) { stateEl.textContent = STATE_LABEL[j.state] || cap(j.state); stateEl.className = "pill " + (ready ? "live" : "waiting"); }
      return ready;
    };
    var setupReady = null;
    var loadSetup = function () {
      getJSON("/admin/routers/setup.json?id=" + enc(rid)).then(function (j) {
        if (j.__status !== 200) return;
        var now = !!drawSetup(j);
        if (setupReady === false && now) loadChecks(false);
        setupReady = now;
      }).catch(function () {});
    };
    if (view) { loadSetup(); setInterval(function () { if (!doc.hidden) loadSetup(); }, 4000); }

    // Reset router (owner): the server forgets the router's keys and join state; the router itself
    // is rebuilt by the next line. The router name is typed to confirm.
    var rf = $("[data-reset-router]", setup);
    if (rf) rf.addEventListener("submit", function (e) {
      e.preventDefault();
      var typed = $("[name=confirm_name]", rf).value.trim();
      askName("Reset this router?", "The server forgets its tunnel and login. Houses stay. You will make a new line and paste it on the router. Type the router name to confirm.", "Reset router", rname).then(function (nm) {
        if (nm == null) return;
        postForm("/admin/routers/setup/reset", { id: rid, confirm_name: nm || typed }).then(function (r) {
          if (r.__status >= 200 && r.__status < 300) { toast("Router reset. Make a new line."); location.href = "/admin/routers/view?id=" + enc(rid) + "&tab=setup"; }
          else toast(r.error || "That did not work.", true);
        });
      });
    });
  }

  /* ---- router page: live tabs refresh in place ------------------------------------------------------ */
  // <div id="rt-live" data-refresh="10"> is fetched again from the same address and swapped in, unless
  // somebody is typing in it. Typing in the clients search reloads the list from the server (debounced).
  var rtLive = $("#rt-live[data-refresh]");
  if (rtLive) {
    var rtBusy = false;
    var rtSwap = function (url) {
      if (rtBusy) return; rtBusy = true;
      fetch(url, { credentials: "same-origin", headers: { Accept: "text/html" } }).then(function (r) { return r.text(); }).then(function (t) {
        var nd = new DOMParser().parseFromString(t, "text/html").getElementById("rt-live"), cur = $("#rt-live");
        if (nd && cur) {
          var q = $("[data-clients-q]", cur);
          if (q) { // keep the search form (and what is typed in it); swap its counts and everything below
            var cf = q.form, nf = $("form", nd), cs = $(".muted", cf), ns = nf && $(".muted", nf);
            if (cs && ns) cs.textContent = ns.textContent;
            while (cf.nextSibling) cf.parentNode.removeChild(cf.nextSibling);
            var after = nf ? nf.nextSibling : null;
            while (after) { var nx = after.nextSibling; cf.parentNode.appendChild(doc.importNode(after, true)); after = nx; }
          } else cur.innerHTML = nd.innerHTML;
        }
      }).catch(function () {}).then(function () { rtBusy = false; });
    };
    var rtUrl = function () { var u = new URL(location.href), q = $("[data-clients-q]"); if (q) u.searchParams.set("q", q.value.trim()); return u.pathname + u.search; };
    setInterval(function () { if (!doc.hidden && !doc.querySelector("dialog[open]")) rtSwap(rtUrl()); }, Number(rtLive.getAttribute("data-refresh")) * 1000);
    var cq = $("[data-clients-q]"), ct = null;
    if (cq) {
      var cform = cq.form;
      cform.addEventListener("submit", function (e) { e.preventDefault(); rtSwap(rtUrl()); });
      cq.addEventListener("input", function () { clearTimeout(ct); ct = setTimeout(function () { rtBusy = false; rtSwap(rtUrl()); }, 300); });
    }
  }

  // M-Pesa settings: poll the KES 1 test prompt until it is no longer pending.
  var stk = $("[data-stk]");
  if (stk) {
    var stkN = 0, pollStk = function () {
      getJSON("/admin/settings/mpesa/stk-test?id=" + enc(stk.getAttribute("data-stk"))).then(function (j) {
        $("[data-stk-status]", stk).textContent = j.status || "";
        $("[data-stk-detail]", stk).textContent = j.detail || (j.receipt ? "receipt " + j.receipt : "");
        if (j.status === "pending" && ++stkN < 15) setTimeout(pollStk, 8000);
      }).catch(function () {});
    };
    pollStk();
  }

  /* ---- small page helpers ----------------------------------------------------------------------------- */
  // Record payment: choosing the amount picks the plan with that price.
  var amt = $("[data-autopkg]");
  if (amt) {
    var pkgSel = $("#" + amt.getAttribute("data-autopkg"));
    amt.addEventListener("input", function () {
      for (var i = 0; i < pkgSel.options.length; i++) if (pkgSel.options[i].getAttribute("data-price") === amt.value) { pkgSel.selectedIndex = i; return; }
      pkgSel.selectedIndex = 0;
    });
  }
  // Table filter box: hides rows that do not contain the text.
  $$("input[data-filter]").forEach(function (inp) {
    var tb = $(inp.getAttribute("data-filter"));
    inp.addEventListener("input", function () {
      var q = inp.value.toLowerCase();
      $$("tbody tr", tb).forEach(function (tr) { tr.hidden = q && tr.textContent.toLowerCase().indexOf(q) < 0; });
    });
  });
  // Secure, Apply and Check now run in the background (one job per OLT): poll its status and reload the page when it has
  // finished. The poll stops on any 4xx (signed out, not allowed) and when the job is over.
  var sp = $("[data-job-poll]");
  if (sp && sp.getAttribute("data-running")) {
    var st = $("[data-job-stage]", sp), spUrl = sp.getAttribute("data-job-poll");
    var spTimer = setInterval(function () {
      if (doc.hidden) return;
      getJSON(spUrl).then(function (j) {
        if (j.__status >= 400 && j.__status < 500) { clearInterval(spTimer); return; } // signed out or not allowed: stop
        if (j.__status !== 200) return;
        if (j.running) { if (st && j.stage) st.textContent = j.stage; return; }
        clearInterval(spTimer); location.reload();
      }).catch(function () {});
    }, 3000);
  }
  // Auto refresh a section: <div data-reload="30"> reloads the page every N seconds when visible.
  var rl = $("[data-reload]");
  if (rl) setInterval(function () { if (!doc.hidden && !doc.querySelector("dialog[open]")) location.reload(); }, Number(rl.getAttribute("data-reload")) * 1000);
})();
