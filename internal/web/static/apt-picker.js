/* Picker pop-ups for <select data-apt-select> (apartments) and <select data-onu-select> (an ONU of the register).
   External file: the admin CSP allows no inline script. The select stays in the form as the source of truth (name,
   value, the router filtering in app.js all keep working); this script hides it, shows a button with the choice, and
   opens a <dialog> that lists every option the select offers, with a search box. Without JS the plain select is what
   people use. */
(function () {
  "use strict";
  if (typeof HTMLDialogElement === "undefined") return;
  var doc = document;
  var seq = 0;

  function el(tag, cls, text) { var e = doc.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }
  function plural(n, one, many) { return n + " " + (n === 1 ? one : many); }
  function hexOf(s) { return (s || "").toLowerCase().replace(/[^0-9a-f]/g, ""); }

  var KINDS = {
    apt: {
      searchFrom: 8, // show the search box when there are more apartments than this
      title: "Choose an apartment",
      search: "Search by name, address or router", searchLabel: "Search apartments",
      none: "No apartments to choose from.", nomatch: "No apartment matches.",
      required: "Choose an apartment.",
      sub: function (o) { return o.getAttribute("data-address") || ""; },
      row: function (o) {
        var subs = Number(o.getAttribute("data-subs") || 0), routers = o.getAttribute("data-router-names");
        return { title: o.textContent, sub: o.getAttribute("data-address") || "", meta: plural(subs, "subscriber", "subscribers") + " · " + (routers ? "Router: " + routers : "No router yet") };
      },
      text: function (o) { return (o.textContent + " " + (o.getAttribute("data-address") || "") + " " + (o.getAttribute("data-router-names") || "")).toLowerCase(); }
    },
    onu: {
      searchFrom: 0, // always searchable: serial or MAC
      title: "Choose the ONU",
      search: "Search by serial or MAC, e.g. V2605 or 7C:87", searchLabel: "Search ONUs by serial or MAC",
      none: "No ONU in stock. Add it to the register first.", nomatch: "No ONU in stock matches. Add it to the register first.",
      required: "Choose the ONU from the register.",
      sub: function (o) { return [o.getAttribute("data-mac"), o.getAttribute("data-model")].filter(Boolean).join(" · "); },
      name: function (o) { return o.getAttribute("data-serial") || o.textContent; },
      row: function (o) {
        return { title: o.getAttribute("data-serial") || o.textContent, sub: o.getAttribute("data-mac") || "", mono: true, meta: o.getAttribute("data-model") || "Model not recorded" };
      },
      text: function (o) { return ((o.getAttribute("data-serial") || "") + " " + (o.getAttribute("data-mac") || "") + " " + (o.getAttribute("data-model") || "")).toLowerCase(); },
      hex: function (o) { return hexOf(o.getAttribute("data-mac")); },
      foot: { href: "/admin/equipment?tab=onu#add", text: "Not in the list? Add it to the register" }
    }
  };

  function offered(sel) {
    return Array.prototype.filter.call(sel.options, function (o) { return o.value && !o.hidden && !o.disabled; });
  }

  function enhance(sel, K) {
    if (sel._picker) return;
    sel._picker = true;
    var id = "pick-" + (++seq);
    var wrap = sel.closest("label") || sel.parentNode;
    wrap.classList.add("aptpick");

    var btn = el("button", "aptpick-btn");
    btn.type = "button";
    btn.setAttribute("aria-haspopup", "dialog");
    if (sel.id) { var lb = doc.querySelector('label[for="' + sel.id + '"]'); if (lb) { lb.id = lb.id || id + "-lb"; btn.setAttribute("aria-labelledby", lb.id + " " + id + "-v"); lb.htmlFor = ""; lb.addEventListener("click", function () { btn.click(); }); } }
    var name = el("span", "aptpick-name"), sub = el("span", "aptpick-sub");
    name.id = id + "-v";
    btn.appendChild(name); btn.appendChild(sub);
    sel.parentNode.insertBefore(btn, sel);
    // Keep the select in the form but out of sight and out of the tab order.
    sel.classList.add("aptpick-native");
    sel.tabIndex = -1;
    sel.setAttribute("aria-hidden", "true");
    // Required but empty: the browser would focus the invisible select. Show the problem on the picker instead.
    var err = el("span", "aptpick-err", K.required); err.id = id + "-err"; err.hidden = true; err.setAttribute("role", "alert");
    sel.parentNode.insertBefore(err, sel.nextSibling);
    function clearErr() { err.hidden = true; btn.removeAttribute("aria-invalid"); btn.removeAttribute("aria-describedby"); }
    sel.addEventListener("invalid", function (e) {
      e.preventDefault();
      err.hidden = false;
      btn.setAttribute("aria-invalid", "true");
      btn.setAttribute("aria-describedby", err.id);
      btn.focus();
    });
    sel.addEventListener("change", clearErr);

    function placeholder() {
      var first = sel.options[0];
      return first && !first.value ? first.textContent : K.title;
    }
    function sync() {
      var o = sel.options[sel.selectedIndex];
      if (o && o.value) {
        name.textContent = K.name ? K.name(o) : o.textContent;
        sub.textContent = K.sub(o);
        btn.classList.remove("empty");
      } else {
        name.textContent = placeholder();
        sub.textContent = "";
        btn.classList.add("empty");
      }
      sub.hidden = !sub.textContent;
    }
    sync();
    sel.addEventListener("change", sync);
    sel.addEventListener("ftn:aptsync", sync);
    sel.addEventListener("ftn:sync", sync);
    if (sel.form) sel.form.addEventListener("reset", function () { setTimeout(sync, 0); });

    // The dialog is built when first opened and refilled each time, because other code narrows the options.
    var dlg = null, q = null, list = null, empty = null;
    function build() {
      dlg = el("dialog", "modal aptpick-dlg");
      dlg.id = id;
      dlg.setAttribute("aria-labelledby", id + "-t");
      var card = el("div", "mcard");
      var head = el("header");
      var h = el("h2", null, K.title); h.id = id + "-t";
      var x = el("button", "ibtn"); x.type = "button"; x.setAttribute("data-close", ""); x.setAttribute("aria-label", "Close");
      x.innerHTML = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 6l12 12M18 6L6 18"/></svg>';
      head.appendChild(h); head.appendChild(x);
      card.appendChild(head);
      q = el("input", "aptpick-q"); q.type = "search"; q.autocomplete = "off"; q.spellcheck = false;
      q.placeholder = K.search; q.setAttribute("aria-label", K.searchLabel);
      q.setAttribute("aria-controls", id + "-list");
      card.appendChild(q);
      list = el("ul", "aptpick-list"); list.id = id + "-list";
      card.appendChild(list);
      empty = el("p", "muted aptpick-empty", K.nomatch); empty.hidden = true; empty.setAttribute("role", "status");
      card.appendChild(empty);
      if (K.foot) { var fp = el("p", "aptpick-foot"); var fa = el("a", null, K.foot.text); fa.href = K.foot.href; fp.appendChild(fa); card.appendChild(fp); }
      dlg.appendChild(card);
      doc.body.appendChild(dlg);
      q.addEventListener("input", filter);
      // Enter in the search box picks the only visible row; arrow down moves into the list.
      q.addEventListener("keydown", function (e) {
        if (e.key === "Enter") {
          e.preventDefault();
          var rows = visibleRows();
          if (rows.length === 1) rows[0].click();
        } else if (e.key === "ArrowDown") {
          var r0 = visibleRows()[0]; if (r0) { e.preventDefault(); r0.focus(); }
        }
      });
      list.addEventListener("keydown", function (e) {
        if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
        var rows = visibleRows(), i = rows.indexOf(doc.activeElement);
        if (i < 0) return;
        e.preventDefault();
        if (e.key === "ArrowDown" && i < rows.length - 1) rows[i + 1].focus();
        else if (e.key === "ArrowUp") (i > 0 ? rows[i - 1] : (q.hidden ? rows[0] : q)).focus();
      });
      dlg.addEventListener("close", function () { btn.focus(); });
    }
    function visibleRows() {
      return Array.prototype.filter.call(list.querySelectorAll(".aptrow"), function (b) { return !b.parentNode.hidden; });
    }
    function filter() {
      var t = q.value.toLowerCase().trim();
      var bare = t.replace(/[\s:.\-]/g, "");
      var macLike = bare !== "" && /^[0-9a-f]+$/.test(bare);
      Array.prototype.forEach.call(list.children, function (li) {
        var hit = !t || li.getAttribute("data-text").indexOf(t) >= 0 || (macLike && (li.getAttribute("data-hex") || "").indexOf(bare) >= 0);
        li.hidden = !hit;
      });
      empty.textContent = K.nomatch;
      empty.hidden = visibleRows().length > 0;
    }
    function fill() {
      list.textContent = "";
      var opts = offered(sel);
      opts.forEach(function (o) {
        var li = el("li");
        var b = el("button", "aptrow"); b.type = "button";
        if (o.value === sel.value) { b.classList.add("on"); b.setAttribute("aria-current", "true"); }
        var r = K.row(o);
        b.appendChild(el("b", null, r.title));
        if (r.sub) b.appendChild(el("span", "aptrow-addr" + (r.mono ? " mono" : ""), r.sub));
        if (r.meta) b.appendChild(el("span", "aptrow-meta", r.meta));
        li.setAttribute("data-text", K.text(o));
        if (K.hex) li.setAttribute("data-hex", K.hex(o));
        b.addEventListener("click", function () {
          sel.value = o.value;
          sel.dispatchEvent(new Event("change", { bubbles: true }));
          dlg.close();
        });
        li.appendChild(b);
        list.appendChild(li);
      });
      q.hidden = opts.length <= K.searchFrom;
      q.value = "";
      empty.textContent = opts.length ? K.nomatch : K.none;
      empty.hidden = opts.length > 0;
    }
    btn.addEventListener("click", function () {
      if (!dlg) build();
      fill();
      if (!dlg.open) dlg.showModal();
      var target = !q.hidden ? q : (list.querySelector(".aptrow.on") || list.querySelector(".aptrow") || dlg.querySelector("[data-close]"));
      target.focus();
      var on = list.querySelector(".aptrow.on");
      if (on && on.scrollIntoView) on.scrollIntoView({ block: "nearest" });
    });
  }

  Array.prototype.forEach.call(doc.querySelectorAll("select[data-apt-select]"), function (s) { enhance(s, KINDS.apt); });
  Array.prototype.forEach.call(doc.querySelectorAll("select[data-onu-select]"), function (s) { enhance(s, KINDS.onu); });
})();
