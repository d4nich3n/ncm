"use strict";

(() => {
  const sorting = globalThis.NCMTableSort;
  const $ = id => document.getElementById(id);
  const dom = {
    rows: $("monitor-rows"), empty: $("empty-state"), search: $("search"),
    group: $("group-filter"), type: $("type-filter"), status: $("status-filter"),
    sort: $("sort-filter"), pageSize: $("page-size"), refreshRate: $("refresh-rate"),
    refresh: $("refresh-button"), banner: $("connection-banner"), attention: $("attention-strip"),
    dialog: $("detail-dialog"), dialogTitle: $("dialog-title"), dialogContent: $("dialog-content"),
    navDashboard: $("nav-dashboard"), navProblems: $("nav-problems")
  };

  const typeLabels = {
    icmp: "ICMP", tcp: "TCP", tcp_request: "TCP Echo", udp_request: "UDP Echo",
    http: "HTTP(S)", http_content: "HTTP Content", http_request: "HTTP Request",
    dns: "DNS", tls: "TLS / SSL", mqtt: "MQTT"
  };
  const state = {
    monitors: [], loaded: false, stale: false, health: null, healthError: false,
    lastSync: null, headerSort: null, page: 1, loading: false, timer: null, dialogMode: null, dialogID: null
  };

  const groupRefs=m=>m.groups?.length?m.groups:[{name:m.group||"Default"}];
  const groupLabels=m=>groupRefs(m).map(g=>g.name).join(" · ");
  const groupKeys=m=>[...new Set(groupRefs(m).flatMap(g=>[g.name,g.parent_name].filter(Boolean)))];
  function element(tag, className, value) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (value !== undefined && value !== null) node.textContent = String(value);
    return node;
  }

  function text(id, value) { $(id).textContent = String(value); }
  function dot(id, mode) { $(id).className = "dot " + mode; }
  function stateOf(m) { return m.state === "UP" || m.state === "DOWN" ? m.state : "UNKNOWN"; }
  function typeOf(m) { return Object.hasOwn(typeLabels, m.type) ? typeLabels[m.type] : String(m.type || "—"); }
  function finite(v) { return typeof v === "number" && Number.isFinite(v); }
  function count(v) { return finite(v) ? Math.max(0, v) : 0; }
  function duration(v) { return finite(v) && v >= 0 ? (v === 0 ? "<1 ms" : v.toLocaleString("en-US") + " ms") : "—"; }
  function asDate(value) {
    if (!value) return null;
    const normalized = typeof value === "string" ? value.replace(/(\.\d{3})\d+(Z|[+-]\d\d:\d\d)$/, "$1$2") : value;
    const d = new Date(normalized);
    return Number.isNaN(d.getTime()) ? null : d;
  }
  const clock = new Intl.DateTimeFormat("en-GB", { hour:"2-digit", minute:"2-digit", second:"2-digit", hourCycle:"h23" });
  const calendar = new Intl.DateTimeFormat("en-GB", { day:"2-digit", month:"short", year:"numeric" });
  function formatTime(value, withDate = false) {
    const d = asDate(value);
    if (!d) return "—";
    return withDate ? calendar.format(d) + " " + clock.format(d) : clock.format(d);
  }
  function age(value) {
    const d = asDate(value);
    if (!d) return "";
    const seconds = Math.floor(Math.max(0, Date.now() - d.getTime()) / 1000);
    if (seconds < 60) return seconds + " sec ago";
    if (seconds < 3600) return Math.floor(seconds / 60) + " min ago";
    if (seconds < 86400) return Math.floor(seconds / 3600) + " hr ago";
    return Math.floor(seconds / 86400) + " day(s) ago";
  }
  function stateBadge(result) {
    const name = ["UP", "DOWN", "UNKNOWN"].includes(result) ? result : "UNKNOWN";
    const b = element("span", "state-badge state-" + name.toLowerCase());
    b.append(element("span", "dot"), document.createTextNode(name));
    return b;
  }

  function pendingFailure(m) { return stateOf(m) !== "DOWN" && count(m.consecutive_failures) > 0; }
  function pendingRecovery(m) { return stateOf(m) === "DOWN" && count(m.consecutive_successes) > 0; }
  function summarize(records) {
    const totals = { ALL: records.length, UP: 0, DOWN: 0, UNKNOWN: 0, pending: 0, recovering: 0, persistence: 0 };
    for (const m of records) {
      totals[stateOf(m)]++;
      if (pendingFailure(m)) totals.pending++;
      if (pendingRecovery(m)) totals.recovering++;
      if (m.persistence_error) totals.persistence++;
    }
    return totals;
  }

  function renderConnection() {
    const paused = Number(dom.refreshRate.value) === 0;
    const normal = state.loaded && !state.stale;
    const healthy = state.health && state.health.status === "ok" && !state.healthError;

    dot("sync-dot", state.stale ? "down" : !state.loaded ? "neutral" : paused ? "warn" : "up");
    text("sync-status", state.stale ? "API unavailable" : !state.loaded ? "Connecting…" : paused ? "Refresh paused" : "Connected");
    text("last-sync", state.lastSync ? formatTime(state.lastSync) : "—");

    let serverText = "Connecting", serverTone = "neutral";
    if (state.stale) { serverText = "Status API unavailable"; serverTone = "down"; }
    else if (state.healthError) { serverText = "Health unavailable"; serverTone = "warn"; }
    else if (state.health && !healthy) { serverText = "System degraded"; serverTone = "warn"; }
    else if (normal && healthy) { serverText = "Engine online"; serverTone = "up"; }
    text("server-label", serverText); dot("server-dot", serverTone);

    text("data-label", state.stale ? (state.loaded ? "Stale snapshot" : "No live data") : !state.loaded ? "Awaiting data" : paused ? "Paused snapshot" : "Auto-refresh on");
    dot("data-dot", state.stale ? "down" : state.loaded && !paused ? "up" : paused ? "warn" : "neutral");
    dom.banner.classList.remove("hidden", "warning", "error", "info");
    if (state.stale) {
      dom.banner.classList.add("error");
      dom.banner.textContent = state.loaded
        ? "Status API unavailable. Showing the last successful snapshot from " + formatTime(state.lastSync, true) + ". Current availability is unknown."
        : "Could not reach the status API. Monitor state is unknown. Check the NCM service or try Refresh.";
    } else if (!state.loaded) {
      dom.banner.classList.add("info");
      dom.banner.textContent = "Connecting to the monitoring engine…";
    } else if (state.healthError || (state.health && !healthy)) {
      dom.banner.classList.add("warning");
      dom.banner.textContent = state.healthError
        ? "Monitor status is available, but the system health endpoint is unavailable. Inspect NCM health."
        : "The monitoring engine reported degraded system health. Incident persistence or database availability may be affected.";
    } else if (paused) {
      dom.banner.classList.add("warning");
      dom.banner.textContent = "Auto-refresh paused. The displayed results are a snapshot; select a refresh interval or press Refresh for current status.";
    } else {
      dom.banner.classList.add("hidden");
    }
  }

  function renderSummary() {
    const records = filtered(), t = summarize(records), global = summarize(state.monitors);
    text("total-count", state.loaded ? t.ALL : "—");
    text("up-count", state.loaded ? t.UP : "—");
    text("down-count", state.loaded ? t.DOWN : "—");
    text("unknown-count", state.loaded ? t.UNKNOWN : "—");
    text("up-sub", state.loaded && t.ALL ? Math.round(t.UP / t.ALL * 100) + "% of matching monitors" : "—");
    text("total-sub", state.loaded ? new Set(records.flatMap(groupKeys)).size + " monitor group(s)" : "Enabled monitors");
    text("down-sub", t.recovering ? t.recovering + " awaiting recovery" : "Confirmed failures");
    text("nav-problem-count", state.loaded ? global.DOWN : "—");
    $("nav-problem-count").classList.toggle("has-problems", state.loaded && global.DOWN > 0);
    for (const button of document.querySelectorAll(".metric")) {
      const selected = button.dataset.state === dom.status.value;
      button.classList.toggle("selected", selected);
      button.setAttribute("aria-pressed", String(selected));
    }
    const messages = [];
    if (t.pending) messages.push(t.pending + " monitor(s) with consecutive failures below the incident threshold");
    if (t.recovering) messages.push(t.recovering + " monitor(s) awaiting recovery confirmation");
    if (t.persistence) messages.push(t.persistence + " monitor(s) reporting an incident persistence error");
    dom.attention.classList.toggle("hidden", !state.loaded || !messages.length);
    dom.attention.textContent = (state.stale ? "Last snapshot: " : "") + messages.join(" · ");
  }

  function refreshOptions(select, entries, allLabel, labelFn) {
    const selected = select.value;
    const list = [...entries].sort((a, b) => labelFn(a).localeCompare(labelFn(b)));
    select.replaceChildren();
    const first = element("option", "", allLabel); first.value = ""; select.append(first);
    for (const value of list) {
      const option = element("option", "", labelFn(value)); option.value = value; select.append(option);
    }
    select.value = list.includes(selected) ? selected : "";
  }

  function refreshFilters() {
    refreshOptions(dom.group, new Set(state.monitors.flatMap(groupKeys)), "All groups", x => x);
    refreshOptions(dom.type, new Set(state.monitors.map(m => String(m.type || "unknown"))), "All types", x => Object.hasOwn(typeLabels, x) ? typeLabels[x] : x);
  }

  function filtered() {
    const q = dom.search.value.trim().toLowerCase();
    const group = dom.group.value, type = dom.type.value, status = dom.status.value;
    const result = state.monitors.filter(m => {
      if (group && !groupKeys(m).includes(group)) return false;
      if (type && m.type !== type) return false;
      if (status !== "ALL" && stateOf(m) !== status) return false;
      return !q || [m.name, m.target, groupLabels(m), typeOf(m), m.last_error].some(v => String(v || "").toLowerCase().includes(q));
    });
    if (state.headerSort) return sorting.rows(result,state.headerSort,{name:m=>m.name,type:typeOf,target:m=>m.target,status:stateOf,latency:m=>m.last_latency_ms,recent:m=>asDate(m.last_check)?.getTime()});
    const byName = (a,b) => String(a.name || "").localeCompare(String(b.name || ""), undefined, {numeric: true}) || Number(a.id) - Number(b.id);
    const priority = m => m.persistence_error ? 0 : stateOf(m) === "DOWN" ? 1 : pendingFailure(m) ? 2 : stateOf(m) === "UNKNOWN" ? 3 : 4;
    result.sort((a,b) => {
      switch (dom.sort.value) {
        case "name": return byName(a,b);
        case "latency": return (finite(b.last_latency_ms) ? b.last_latency_ms : -1) - (finite(a.last_latency_ms) ? a.last_latency_ms : -1) || byName(a,b);
        case "recent": return (asDate(b.last_check)?.getTime() || 0) - (asDate(a.last_check)?.getTime() || 0) || byName(a,b);
        default: return priority(a) - priority(b) || byName(a,b);
      }
    });
    return result;
  }

  function monitorRow(m) {
    const status = stateOf(m);
    const row = element("tr", status === "DOWN" ? "row-down" : pendingFailure(m) || m.persistence_error ? "row-pending" : "");
    const nameCell = element("td");
    nameCell.append(element("div", "monitor-name", m.name || "Unnamed monitor"), element("span", "monitor-group", groupLabels(m)));
    const typeCell = element("td"); typeCell.append(element("span", "type-tag", typeOf(m)));
    const targetCell = element("td"); const target = element("span", "target", m.target || "—");
    target.title = String(m.target || ""); targetCell.append(target);
    const statusCell = element("td"); statusCell.append(stateBadge(status));
    let note = "", tone = "";
    if (m.persistence_error) { note = "Persistence error"; tone = "error"; }
    else if (pendingRecovery(m)) { note = count(m.consecutive_successes) + "/" + count(m.recovery_threshold) + " recovery"; tone = "warning"; }
    else if (pendingFailure(m)) { note = count(m.consecutive_failures) + "/" + count(m.failure_threshold) + " failed"; tone = "warning"; }
    else if (status === "DOWN") { note = m.last_error ? String(m.last_error).split(":")[0].slice(0, 32) : "Incident active"; tone = "error"; }
    if (note) {
      const sub = element("span", "state-detail " + tone, note);
      sub.title = String(m.persistence_error || m.last_error || note);
      statusCell.append(sub);
    }
    const latencyCell = element("td", "num", duration(m.last_latency_ms));
    const whenCell = element("td");
    const when = element("span", "check-date", formatTime(m.last_check));
    when.title = formatTime(m.last_check, true);
    whenCell.append(when, element("span", "check-age", age(m.last_check)));
    const actionCell = element("td", "num");
    const button = element("button", "detail-btn", "Details"); button.type = "button";
    button.dataset.monitorId = String(m.id);
    button.setAttribute("aria-label", "Details for " + String(m.name || m.id));
    button.addEventListener("click", () => openDetails(m.id));
    actionCell.append(button);
    row.append(nameCell, typeCell, targetCell, statusCell, latencyCell, whenCell, actionCell);
    return row;
  }

  function renderTable() {
    const shown = filtered(), size = Number(dom.pageSize.value) || 25;
    const preset={name:{key:"name",dir:"asc"},latency:{key:"latency",dir:"desc"},recent:{key:"recent",dir:"desc"}}[dom.sort.value]||{key:"problem",dir:"asc"};
    sorting.header(document,$("dashboard-head"),[["Monitor / group","name","name-col"],["Type","type"],["Target","target","target-col"],["Status","status"],["Check time","latency","num"],["Last check","recent"],["Details"]],state.headerSort||preset,key=>{
      state.headerSort=sorting.next(state.headerSort||preset,key);dom.sort.value="header";applyFilter();
    });
    const pages = Math.max(1, Math.ceil(shown.length / size));
    state.page = Math.max(1, Math.min(state.page, pages));
    const first = (state.page - 1) * size, last = Math.min(shown.length, first + size);
    const fragment = document.createDocumentFragment();
    for (const m of shown.slice(first, last)) fragment.append(monitorRow(m));
    // Keep keyboard focus on the same detail button through a background refresh.
    const focused = document.activeElement?.dataset?.monitorID;
    dom.rows.replaceChildren(fragment);
    if (focused) {
      const next = Array.from(dom.rows.querySelectorAll("button[data-monitor-id]")).find(b => b.dataset.monitorId === focused);
      if (next) next.focus({preventScroll:true});
    }
    dom.empty.classList.toggle("hidden", shown.length > 0);
    dom.empty.textContent = !state.loaded ? (state.stale ? "No live monitor data. Check the server connection." : "Waiting for monitor data…")
      : state.monitors.length === 0 ? "No enabled monitors. Add or enable a monitor in SQLite, then restart NCM."
      : dom.status.value === "DOWN" && !dom.search.value && !dom.group.value && !dom.type.value
        ? "No confirmed DOWN monitors in the current snapshot."
        : "No monitors match the selected filters.";
    text("result-count", state.loaded ? (shown.length ? `Showing ${first + 1}–${last} of ${shown.length}` : "Showing 0 monitors") + " · " + state.monitors.length + " enabled" : "No monitor data");
    text("page-label", state.page + " / " + pages);
    $("prev-page").disabled = state.page <= 1;
    $("next-page").disabled = state.page >= pages;
    const problemView = dom.status.value === "DOWN";
    text("monitor-title", problemView ? "Active problems" : "Connectivity monitors");
    text("section-label", problemView ? "Active problems" : "Dashboard");
    const t = summarize(shown);
    text("monitor-subtitle", !state.loaded ? "Waiting for monitor data" : problemView ? t.DOWN + " confirmed DOWN monitor(s)" : "Latest result per enabled monitor");
    dom.navDashboard.classList.toggle("active", !problemView);
    dom.navProblems.classList.toggle("active", problemView);
    dom.navDashboard.toggleAttribute("aria-current", !problemView);
    if (!problemView) dom.navDashboard.setAttribute("aria-current", "page");
    dom.navProblems.toggleAttribute("aria-current", problemView);
    if (problemView) dom.navProblems.setAttribute("aria-current", "page");
  }

  function detailField(label, value, wide = false) {
    const box = element("div", "detail-field" + (wide ? " wide" : ""));
    box.append(element("dt", "", label), element("dd", "", value === null || value === undefined || value === "" ? "—" : value));
    return box;
  }

  const manualResults=new Map();
  const manualRunning=new Set();
  function renderDetails() {
    if (!dom.dialog.open) return;
    const content = dom.dialogContent;
    content.replaceChildren();
    if (state.dialogMode === "health") {
      $("dialog-kicker").textContent = "SYSTEM";
      dom.dialogTitle.textContent = "System health";
      const h = state.health;
      const grid = element("dl", "details-grid");
      grid.append(
        detailField("Status API", state.stale ? "Unavailable" : state.loaded ? "Reachable" : "Awaiting data"),
        detailField("Database", h && !state.healthError ? String(h.database || "unknown").toUpperCase() : "Unknown"),
        detailField("Engine", h && !state.healthError ? String(h.monitoring || "unknown").toUpperCase() : "Unknown"),
        detailField("Application version", h && !state.healthError ? h.version || "—" : "—"),
        detailField("Monitor count", h && !state.healthError ? h.monitor_count : "—"),
        detailField("Last successful status sync", formatTime(state.lastSync, true), true)
      );
      content.append(grid);
      if (state.healthError || state.stale) content.append(element("div", "detail-error", "Latest system health request failed or status data is unavailable. A retained snapshot is not current health."));
      return;
    }
    const m = state.monitors.find(item => String(item.id) === String(state.dialogID));
    $("dialog-kicker").textContent = "MONITOR DETAILS";
    if (!m) { dom.dialogTitle.textContent = "Monitor unavailable"; content.append(element("p", "", "The monitor is no longer present in the enabled snapshot.")); return; }
    dom.dialogTitle.textContent = m.name || "Monitor";
    const statusLine = element("div", "detail-status");
    statusLine.append(stateBadge(stateOf(m)), element("span", "", state.stale ? "Stale snapshot" : Number(dom.refreshRate.value) === 0 ? "Paused snapshot" : "Latest engine result"));
    content.append(statusLine);
    const grid = element("dl", "details-grid");
    grid.append(
      detailField("Groups", groupLabels(m)), detailField("Type", typeOf(m)),
      detailField("Target", m.target, true),
      detailField("Check time", duration(m.last_latency_ms)), detailField("Last check", formatTime(m.last_check, true)),
      detailField("Check interval", count(m.interval_seconds) + " sec"), detailField("Timeout", count(m.timeout_seconds) + " sec"),
      detailField("Consecutive failures", count(m.consecutive_failures) + " / " + count(m.failure_threshold)),
      detailField("Consecutive successes", count(m.consecutive_successes) + " / " + count(m.recovery_threshold)),
      detailField("Open incident ID", m.incident_id ?? "None")
    );
    content.append(grid);
    if (document.body?.dataset?.authenticated) {
      const id=String(m.id),wrap=element("div","manual-test");
      const b=element("button","btn secondary",manualRunning.has(id)?"Testing…":"Test connection");b.type="button";b.disabled=manualRunning.has(id);
      const result=element("span","",manualResults.get(id)||"");
      b.addEventListener("click",async()=>{
        if(manualRunning.has(id))return;
        manualRunning.add(id);manualResults.delete(id);renderDetails();
        try{
          const r=await fetch("/api/monitors/"+encodeURIComponent(id)+"/test",{method:"POST",credentials:"same-origin",headers:{"Content-Type":"application/json","X-NCM-Management":"1"},body:"{}"});
          if(r.status===401){window.location.assign("/login");return;}
          const data=await r.json();if(!r.ok)throw new Error(data.error||"Test failed");
          manualResults.set(id,(data.ok?"PASS":"FAIL")+" · "+data.elapsed_ms+" ms · "+data.message);
        }catch(err){manualResults.set(id,err.message);}finally{manualRunning.delete(id);renderDetails();}
      });
      wrap.append(b,result);content.append(wrap);
    }
    if (m.last_error) {
      const error = element("div", "detail-error"); error.append(element("strong", "", "Latest check error"), document.createElement("br"), document.createTextNode(String(m.last_error)));
      content.append(error);
    }
    if (m.persistence_error) {
      const error = element("div", "detail-error"); error.append(element("strong", "", "Incident persistence error"), document.createElement("br"), document.createTextNode(String(m.persistence_error)));
      content.append(error);
    }
  }

  function openDetails(id) {
    state.dialogID = id; state.dialogMode = "monitor";
    if (!dom.dialog.open) dom.dialog.showModal();
    renderDetails();
  }
  function openHealth() {
    state.dialogMode = "health"; state.dialogID = null;
    if (!dom.dialog.open) dom.dialog.showModal();
    renderDetails();
  }

  function render() { renderConnection(); renderSummary(); renderTable(); renderDetails(); }
  function applyFilter() { state.page = 1; render(); }
  function setStatus(value, resetOthers = false) {
    if (resetOthers) { dom.search.value = ""; dom.group.value = ""; dom.type.value = ""; dom.sort.value = "problem"; state.headerSort=null; }
    dom.status.value = value;
    applyFilter();
  }

  async function fetchJSON(path, allowDegraded = false) {
    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 4500);
    try {
      const response = await fetch(path, { cache: "no-store", credentials: "same-origin", signal: controller.signal, headers: {Accept:"application/json"} });
      if (response.status===401&&document.body?.dataset?.authenticated) window.location.assign("/login");
      if (!response.ok && !(allowDegraded && response.status === 503)) throw new Error("HTTP " + response.status);
      return await response.json();
    } finally { clearTimeout(timeout); }
  }

  function schedule() {
    clearTimeout(state.timer);
    const rate = Number(dom.refreshRate.value);
    if (rate > 0) state.timer = setTimeout(refresh, rate * 1000);
  }

  async function refresh() {
    if (state.loading) return;
    clearTimeout(state.timer);
    state.loading = true;
    dom.refresh.disabled = true;
    dom.refresh.setAttribute("aria-busy","true");
    try {
      const [snapshot, health] = await Promise.allSettled([fetchJSON("/api/status"), fetchJSON("/healthz", true)]);
      if (snapshot.status === "fulfilled" && Array.isArray(snapshot.value) &&
          snapshot.value.every(m => m && typeof m === "object" && finite(m.id) && typeof m.state === "string")) {
        state.monitors = snapshot.value;
        state.loaded = true;
        state.stale = false;
        state.lastSync = new Date();
        refreshFilters();
      } else { state.stale = true; }
      if (health.status === "fulfilled" && health.value && typeof health.value === "object" && typeof health.value.status === "string") {
        state.health = health.value; state.healthError = false;
      } else { state.healthError = true; }
      render();
    } finally {
      state.loading = false;
      dom.refresh.disabled = false;
      dom.refresh.removeAttribute("aria-busy");
      schedule();
    }
  }

  for (const button of document.querySelectorAll(".metric")) button.addEventListener("click", () => setStatus(button.dataset.state));
  dom.navDashboard.addEventListener("click", () => setStatus("ALL", true));
  dom.navProblems.addEventListener("click", () => setStatus("DOWN", true));
  $("health-button").addEventListener("click", openHealth);
  for (const id of ["close-dialog","close-dialog-bottom"]) $(id).addEventListener("click", () => dom.dialog.close());
  dom.dialog.addEventListener("click", event => { if (event.target === dom.dialog) dom.dialog.close(); });
  dom.search.addEventListener("input", applyFilter);
  for (const input of [dom.group, dom.type, dom.status, dom.pageSize]) input.addEventListener("change", applyFilter);
  dom.sort.addEventListener("change",()=>{state.headerSort=null;applyFilter();});
  $("clear-filters").addEventListener("click", () => setStatus("ALL", true));
  $("prev-page").addEventListener("click", () => { state.page--; renderTable(); });
  $("next-page").addEventListener("click", () => { state.page++; renderTable(); });
  dom.refresh.addEventListener("click", refresh);
  dom.refreshRate.addEventListener("change", () => { clearTimeout(state.timer); renderConnection(); renderDetails(); if (!state.loading) schedule(); });

  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  text("timezone-label", "Time: " + (zone || "local browser"));
  if (typeof location !== "undefined") {
    const selected = new URLSearchParams(location.search).get("view");
    if (selected === "problems") setStatus("DOWN", true);
    else if (selected === "health") openHealth();
  }
  render();
  refresh();
})();
