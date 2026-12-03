/* Blocking theme bootstrap: no attribute = follow the system. Also the pinned side rail. */
(function () {
  try {
    var t = localStorage.getItem("ftn-theme");
    if (t === "light" || t === "dark") document.documentElement.setAttribute("data-theme", t);
  } catch (e) {}
  /* the admin side rail kept open (app.js sets it with the pin): applied before the first paint, so a pinned rail
     does not open with a slide on every page */
  try {
    if (localStorage.getItem("ftn-rail") === "pinned") document.documentElement.setAttribute("data-rail", "pinned");
  } catch (e) {}
})();
