/* Blocking theme bootstrap: no attribute = follow the system. Also the pinned side rail. */
(function () {
  try {
    var t = localStorage.getItem("ftn-theme");
    if (t === "light" || t === "dark") document.documentElement.setAttribute("data-theme", t);
  } catch (e) {}
  /* the admin side rail is open by default; "folded" (set by the toggle in app.js) keeps it icons only. It is applied before
     the first paint so a folded rail does not open and shut on every page. The value "pinned" is from the hover-open rail, which
     is gone: a rail that was pinned open is simply open now, so the stale value is dropped and anything else stays open. */
  try {
    var r = localStorage.getItem("ftn-rail");
    if (r === "folded") document.documentElement.setAttribute("data-rail", "folded");
    else if (r !== null) localStorage.removeItem("ftn-rail");
  } catch (e) {}
})();
