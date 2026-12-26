(() => {
  const el = {
    statusPill: document.getElementById("run-status-pill"),
    viewTabs: document.getElementById("report-view-tabs"),
    runView: document.getElementById("report-run-view"),
    refView: document.getElementById("report-reference"),
    runSelect: document.getElementById("run-select"),
    btnRefresh: document.getElementById("btn-refresh"),
    empty: document.getElementById("report-empty"),
    content: document.getElementById("report-content"),
    tweakBanner: document.getElementById("tweak-banner"),
    summaryCards: document.getElementById("summary-cards"),
    insightWindow: document.getElementById("insight-window-label"),
    insightsList: document.getElementById("insights-list"),
    rerunSeedBadge: document.getElementById("rerun-seed-badge"),
    rerunParams: document.getElementById("rerun-params"),
    rerunCommands: document.getElementById("rerun-commands"),
    configJson: document.getElementById("config-json"),
    dragModeTabs: document.getElementById("drag-mode-tabs"),
    btnZoomReset: document.getElementById("btn-chart-zoom-reset"),
    popScaleTabs: document.getElementById("pop-scale-tabs"),
    echartsMissing: document.getElementById("echarts-missing"),
    eventsCount: document.getElementById("events-count"),
    eventsTbody: document.getElementById("events-tbody"),
    ckptsCount: document.getElementById("ckpts-count"),
    ckptsTbody: document.getElementById("ckpts-tbody"),
    trackPop: document.getElementById("track-pop"),
    trackWorld: document.getElementById("track-world"),
    trackWeather: document.getElementById("track-weather"),
    weatherTrackSummary: document.getElementById("weather-track-summary"),
    trackDeaths: document.getElementById("track-deaths"),
    trackEvo: document.getElementById("track-evo"),
    trackBrain: document.getElementById("track-brain"),
    trackMemory: document.getElementById("track-memory"),
  };

  const CHART_GROUP = "primordial-report";
  const SEASON_COLORS = {
    Spring: "rgba(52, 211, 153, 0.065)",
    Summer: "rgba(250, 204, 21, 0.065)",
    Autumn: "rgba(249, 115, 22, 0.065)",
    Winter: "rgba(56, 189, 248, 0.085)",
  };
  const WEATHER_BAND_COLORS = {
    Rain: "rgba(56, 189, 248, 0.22)",
    Drought: "rgba(245, 158, 11, 0.24)",
  };
  const EVENT_COLORS = {
    extinction: "#f87171",
    stagnant: "#fcd34d",
    bottleneck: "#fb923c",
    niche_emerged: "#ec4899",
    niche_extinct: "#94a3b8",
    torpor_surge: "#38bdf8",
    new_year: "#34d399",
  };

  let runsList = [];
  let currentDetail = null;
  let activeView = "report"; // "report" or "reference"
  let popScale = "lin";
  let dragMode = "select"; // "select" (box zoom) or "pan" (drag scroll)
  let charts = [];

  function fmtInt(n) {
    return Number(n || 0).toLocaleString();
  }

  function fmtBytes(bytes) {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  }

  function fmtPct(frac) {
    return `${(Number(frac || 0) * 100).toFixed(1)}%`;
  }

  function escapeHTML(str) {
    return String(str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function copyWithFeedback(btn, text) {
    const done = () => {
      const orig = btn.textContent;
      btn.textContent = "Copied";
      setTimeout(() => { btn.textContent = orig; }, 1200);
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).then(done).catch(() => fallbackCopy(text, done));
    } else {
      fallbackCopy(text, done);
    }
  }

  function fallbackCopy(text, cb) {
    const ta = document.createElement("textarea");
    ta.value = text;
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand("copy"); } catch (_) {}
    document.body.removeChild(ta);
    cb();
  }

  async function loadRuns(preferredID) {
    try {
      const res = await fetch("/api/runs", { cache: "no-store" });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      runsList = data.runs || [];

      el.runSelect.innerHTML = "";
      if (runsList.length === 0) {
        el.empty.classList.remove("hidden");
        el.content.classList.add("hidden");
        el.statusPill.textContent = "No runs";
        el.statusPill.className = "pill stopped";
        return;
      }

      el.empty.classList.add("hidden");
      el.content.classList.remove("hidden");

      for (const r of runsList) {
        const opt = document.createElement("option");
        opt.value = r.id;
        const tweakTag = r.auto_tweaked ? " ↻" : "";
        opt.textContent = `${r.id}${tweakTag}  [${r.status}]  ${fmtInt(r.ticks)}t (${r.years.toFixed(2)}y) · seed ${r.seed}`;
        el.runSelect.appendChild(opt);
      }

      const target = preferredID && runsList.some((r) => r.id === preferredID)
        ? preferredID
        : runsList[0].id;
      el.runSelect.value = target;
      await loadRunDetail(target);
    } catch (err) {
      console.error("Failed to list runs:", err);
    }
  }

  async function loadRunDetail(runID) {
    try {
      const res = await fetch(`/api/runs/detail?id=${encodeURIComponent(runID)}&max_points=2400`, { cache: "no-store" });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      currentDetail = await res.json();

      const url = new URL(window.location.href);
      url.searchParams.set("id", runID);
      window.history.replaceState({}, "", url);

      renderReport(currentDetail);
    } catch (err) {
      console.error("Failed to load run detail:", err);
    }
  }

  function renderReport(d) {
    const s = d.summary;
    const a = d.analysis;

    el.statusPill.textContent = s.status;
    el.statusPill.className = `pill ${s.status}`;

    renderTweakBanner(d.meta && d.meta.auto_tweak);
    renderSummaryCards(s, a);
    renderInsights(a);
    renderRerunSection(d);
    renderEventsTable(d.events || []);
    renderCheckpointsTable(d);
    if (activeView === "report") {
      renderECharts(d);
    } else if (window.PrimordialReference) {
      window.PrimordialReference.render(d.meta && d.meta.config);
    }
  }

  function setActiveView(view) {
    activeView = view === "reference" ? "reference" : "report";
    for (const b of el.viewTabs.querySelectorAll(".tab-btn")) {
      b.classList.toggle("active", b.dataset.view === activeView);
    }
    el.runView.classList.toggle("hidden", activeView !== "report");
    el.refView.classList.toggle("hidden", activeView !== "reference");

    if (activeView === "reference") {
      if (window.PrimordialReference) {
        const cfg = currentDetail && currentDetail.meta ? currentDetail.meta.config : null;
        window.PrimordialReference.render(cfg);
      }
    } else {
      if (currentDetail) {
        renderECharts(currentDetail);
        for (const ch of charts) ch.resize();
      }
    }
  }

  function renderTweakBanner(tw) {
    if (!tw) {
      el.tweakBanner.classList.add("hidden");
      el.tweakBanner.innerHTML = "";
      return;
    }
    el.tweakBanner.classList.remove("hidden");

    const fmtNum = (n) => (Number.isInteger(n) ? fmtInt(n) : Number(n).toFixed(4).replace(/0+$/, "").replace(/\.$/, ""));
    const chips = (tw.changes || [])
      .map(
        (c) =>
          `<span class="tweak-chip mono">${escapeHTML(c.param)}: ${fmtNum(c.from)}<span class="arrow">→</span><strong>${fmtNum(c.to)}</strong></span>`
      )
      .join("");
    const anchorTag = tw.anchored_to_best
      ? `<span class="tweak-anchor-tag">Blended toward healthy anchor</span>`
      : "";
    const parentBtn = tw.parent_run_id
      ? `<button class="btn small" id="btn-open-parent-run">View previous run (${escapeHTML(tw.parent_run_id)}) →</button>`
      : "";

    el.tweakBanner.innerHTML = `
      <div class="tweak-banner-head">
        <div class="tweak-banner-title">
          <span class="ev-badge ${escapeHTML(tw.trigger)}">${escapeHTML(tw.trigger)}</span>
          <span>Auto-restarted run · ${escapeHTML((tw.diagnosis || "").replace(/_/g, " "))}</span>
          ${anchorTag}
        </div>
        ${parentBtn}
      </div>
      <div class="tweak-reason">${escapeHTML(tw.reason || "")}</div>
      <div class="tweak-chips">${chips}</div>
    `;

    const btn = el.tweakBanner.querySelector("#btn-open-parent-run");
    if (btn && tw.parent_run_id) {
      btn.addEventListener("click", () => {
        if (runsList.some((r) => r.id === tw.parent_run_id)) {
          el.runSelect.value = tw.parent_run_id;
        }
        loadRunDetail(tw.parent_run_id);
      });
    }
  }

  function renderSummaryCards(s, a) {
    const outcomeText = s.extinct
      ? `Extinct @ ${fmtInt(a.final_tick)}`
      : s.stagnant
        ? `Stagnant (${a.years_elapsed.toFixed(2)}y)`
        : `${a.years_elapsed.toFixed(2)} years`;

    const nicheBadges = (a.niches || [])
      .map((n) => {
        const opacity = n.peak_count > 0 ? "1" : "0.35";
        return `<span class="niche-pill ${n.niche}" style="opacity:${opacity}">${n.niche.slice(0, 4)} ${fmtInt(n.peak_count)} (${Math.round(n.peak_share * 100)}%)</span>`;
      })
      .join("");

    const dt = a.deaths || { total: 0, starvation: 0, predation: 0, danger: 0, illness: 0, old_age: 0 };
    const pct = (v) => (dt.total > 0 ? ((v / dt.total) * 100).toFixed(1) : "0.0");
    const finalClimate = a.final_weather ? `${a.final_season || "—"} / ${a.final_weather}` : (a.final_season || "—");

    el.summaryCards.innerHTML = `
      <div class="summary-card">
        <span class="k">Outcome &amp; Duration</span>
        <span class="big mono">${escapeHTML(outcomeText)}</span>
        <span class="sub">${fmtInt(a.final_tick)} ticks · Day ${fmtInt(a.final_day)} (${escapeHTML(finalClimate)})</span>
      </div>
      <div class="summary-card">
        <span class="k">Population Range</span>
        <span class="big mono">${fmtInt(a.final_pop)} <span class="muted">${s.status === "running" ? "current" : "final"}</span></span>
        <span class="sub">Peak ${fmtInt(a.peak_pop)} (t=${fmtInt(a.peak_pop_tick)}) · Low ${fmtInt(a.min_pop)} (${escapeHTML(a.min_pop_season || "—")})</span>
      </div>
      <div class="summary-card">
        <span class="k">Peak Niches Evolved</span>
        <div class="niche-mini-list">${nicheBadges}</div>
        <span class="sub">Peak count &amp; peak share of living pop</span>
      </div>
      <div class="summary-card">
        <span class="k">Evolution &amp; Survival</span>
        <span class="big mono">Gen ${fmtInt(a.max_gen)} · ${(a.peak_hidden || 0).toFixed(2)} hid</span>
        <span class="sub">Oldest ${fmtInt(a.oldest_age)}t · Cluster ${fmtPct(a.peak_huddle_warmth)} · Swarm ${(a.peak_cluster_index || 1).toFixed(1)}×</span>
      </div>
      <div class="summary-card">
        <span class="k">Causes of Death (${fmtInt(dt.total)})</span>
        <div class="death-bar" style="margin-top:0.25rem">
          <div class="bar-seg starvation" style="width:${pct(dt.starvation)}%"></div>
          <div class="bar-seg predation" style="width:${pct(dt.predation)}%"></div>
          <div class="bar-seg danger" style="width:${pct(dt.danger)}%"></div>
          <div class="bar-seg disease" style="width:${pct(dt.illness || 0)}%"></div>
          <div class="bar-seg oldage" style="width:${pct(dt.old_age)}%"></div>
        </div>
        <span class="sub mono">Stv ${pct(dt.starvation)}% · Prd ${pct(dt.predation)}% · Dng ${pct(dt.danger)}% · Ill ${pct(dt.illness || 0)}% · Old ${pct(dt.old_age)}%</span>
      </div>
    `;
  }

  function renderInsights(a) {
    el.insightWindow.textContent = `Analyzed ${fmtInt(a.total_rows)} samples`;
    const list = a.insights || [];
    if (list.length === 0) {
      el.insightsList.innerHTML = `<div class="muted">Not enough telemetry collected yet to summarize patterns.</div>`;
      return;
    }
    el.insightsList.innerHTML = list
      .map(
        (ins) => `
          <div class="insight-card ${escapeHTML(ins.category)}">
            <div class="insight-title">${escapeHTML(ins.title)}</div>
            <div class="insight-detail">${escapeHTML(ins.detail)}</div>
          </div>`
      )
      .join("");
  }

  function renderRerunSection(d) {
    const cfg = d.meta.config;
    const cfgPath = d.summary.config_path;
    el.rerunSeedBadge.textContent = `seed ${cfg.seed}`;

    const popCapLabel = cfg.population.maximum_size > 0 ? `max ${cfg.population.maximum_size}` : "unlimited";
    el.rerunParams.innerHTML = `
      <div class="rerun-param"><span class="label">World</span><span class="mono">${cfg.world.width}×${cfg.world.height}</span></div>
      <div class="rerun-param"><span class="label">Food</span><span class="mono">dens ${cfg.world.food_density} · reg ${cfg.world.food_regrowth_rate}</span></div>
      <div class="rerun-param"><span class="label">Population</span><span class="mono">${cfg.population.initial_size} · ${popCapLabel}</span></div>
      <div class="rerun-param"><span class="label">Mutation</span><span class="mono">${cfg.evolution.mutation_rate} · ${cfg.brain.initial_neurons} neurons</span></div>
    `;

    const cmds = [
      {
        label: "Re-run live in browser observer",
        cmd: `go run ./cmd/observer -config ${cfgPath} -addr :8080`,
      },
      {
        label: "Re-run headless at full CPU speed (with recording)",
        cmd: `go run ./cmd/primordial -config ${cfgPath} -ticks 40000 -report 1000 -record data/runs`,
      },
    ];
    if (d.checkpoints && d.checkpoints.length > 0) {
      const latest = d.checkpoints[0];
      cmds.push({
        label: `Resume from latest saved checkpoint (tick ${fmtInt(latest.tick)})`,
        cmd: `go run ./cmd/primordial -config ${cfgPath} -load ${latest.path} -ticks 10000 -report 500`,
      });
    }

    el.rerunCommands.innerHTML = "";
    for (const item of cmds) {
      const block = document.createElement("div");
      block.className = "cmd-block";
      block.innerHTML = `
        <div class="cmd-head">
          <span>${escapeHTML(item.label)}</span>
          <button class="btn small copy-btn">Copy</button>
        </div>
        <code class="cmd-code mono">${escapeHTML(item.cmd)}</code>
      `;
      block.querySelector(".copy-btn").addEventListener("click", (evt) => {
        copyWithFeedback(evt.currentTarget, item.cmd);
      });
      el.rerunCommands.appendChild(block);
    }

    el.configJson.textContent = JSON.stringify(cfg, null, 2);
  }

  const EVENT_DESCRIPTIONS = {
    bottleneck:
      "Population crash: total living organisms dropped below 30, squeezing genetic diversity down to a few surviving lineages. Clears once population recovers to 60+.",
    extinction:
      "Total wipeout: every organism died (population reached 0). Recording halts and pre-extinction checkpoints are preserved for replay.",
    niche_emerged:
      "Ecological niche emerged: a diet niche (herbivore, scavenger, predator, or omnivore) grew to at least 5 living organisms.",
    niche_extinct:
      "Ecological niche lost: a previously active diet niche (herbivore, scavenger, predator, or omnivore) dropped to 0 living organisms.",
    lineage_forked:
      "Lineage forked & established: a newborn diverged from its lineage founder (Diet L1 ≥ 0.40 or Combined Traits ≥ 0.58) and established a surviving branch (≥3 organisms or +2 generations).",
    torpor_surge:
      "Mass dormancy / diapause: at least 10% of living organisms entered deep dormancy inside cover to conserve energy (clears below 5%).",
    new_year:
      "Full seasonal cycle completed (80 days / 32,000 ticks across Spring, Summer, Autumn, and Winter).",
    stagnant:
      "Evolutionary plateau: a single niche stayed ≥98% dominant with flat brain, trait, and behavior metrics across consecutive years.",
  };

  let eventHoverTip = null;
  function getEventHoverTip() {
    if (!eventHoverTip) {
      eventHoverTip = document.createElement("div");
      eventHoverTip.className = "event-hover-tip hidden";
      document.body.appendChild(eventHoverTip);
    }
    return eventHoverTip;
  }

  function showEventHoverTip(ev, clientX, clientY) {
    const tip = getEventHoverTip();
    const desc = EVENT_DESCRIPTIONS[ev.type] || "Simulation milestone event.";
    const label = (ev.type || "").replace(/_/g, " ");
    tip.innerHTML = `
      <div class="event-hover-tip-head">
        <span class="ev-badge ${escapeHTML(ev.type)}">${escapeHTML(label)}</span>
        <span class="muted mono">tick ${fmtInt(ev.tick)}</span>
      </div>
      <div class="event-hover-tip-body">${escapeHTML(desc)}</div>
    `;
    tip.classList.remove("hidden");
    positionEventHoverTip(clientX, clientY);
  }

  function positionEventHoverTip(clientX, clientY) {
    if (!eventHoverTip || eventHoverTip.classList.contains("hidden")) return;
    const pad = 12;
    const w = eventHoverTip.offsetWidth || 300;
    const h = eventHoverTip.offsetHeight || 90;
    let left = clientX + 14;
    if (left + w > window.innerWidth - pad) left = Math.max(pad, clientX - w - 14);
    let top = clientY + 14;
    if (top + h > window.innerHeight - pad) top = Math.max(pad, clientY - h - 14);
    eventHoverTip.style.left = `${Math.round(left)}px`;
    eventHoverTip.style.top = `${Math.round(top)}px`;
  }

  function hideEventHoverTip() {
    if (eventHoverTip) eventHoverTip.classList.add("hidden");
  }

  function formatEventDetails(ev) {
    const det = ev.details || {};
    switch (ev.type) {
      case "extinction": {
        const illPart = det.deaths_illness ? `, ill=${det.deaths_illness}` : "";
        return `food=${det.food ?? 0}, starve=${det.deaths_starve ?? 0}, pred=${det.deaths_predation ?? 0}, danger=${det.deaths_danger ?? 0}${illPart}`;
      }
      case "bottleneck":
        return `food=${det.food ?? 0}, lineages=${det.lineages ?? 0}, starve=${det.deaths_starve ?? 0}`;
      case "niche_emerged":
        return `${det.niche} reached ${det.count}`;
      case "niche_extinct":
        return `${det.niche} disappeared`;
      case "lineage_forked": {
        const parent = det.parent_lineage_id ? ` ↳ #${det.parent_lineage_id}` : "";
        const why = det.detail || det.reason || "diverged";
        return `#${det.lineage_id} (${det.niche || "?"})${parent} · ${why}`;
      }
      case "torpor_surge":
        return `${det.in_torpor} in diapause (${fmtPct(det.share)})`;
      case "new_year":
        return `Year ${det.year} · gen ${det.max_gen} · hid ${(det.avg_hidden || 0).toFixed(2)}`;
      case "stagnant":
        return `${det.years} flat single-niche years (lineages=${det.lineages})`;
      default:
        return JSON.stringify(det);
    }
  }

  function renderEventsTable(events) {
    hideEventHoverTip();
    const visible = events.filter((ev) => ev.type !== "lineage_forked");
    el.eventsCount.textContent = `${visible.length} event${visible.length === 1 ? "" : "s"}`;
    el.eventsTbody.innerHTML = "";
    if (visible.length === 0) {
      el.eventsTbody.innerHTML = `<tr><td colspan="5" class="muted">No milestone events recorded yet.</td></tr>`;
      return;
    }
    for (const ev of visible) {
      const tr = document.createElement("tr");
      tr.className = "clickable";
      tr.dataset.tick = String(ev.tick);
      const whenClimate = ev.weather
        ? `${(ev.season || "").slice(0, 3)}/${ev.weather.slice(0, 3)}`
        : (ev.season || "").slice(0, 3);
      tr.innerHTML = `
        <td class="mono">${fmtInt(ev.tick)}</td>
        <td class="mono">D${ev.day} ${escapeHTML(whenClimate)}</td>
        <td><span class="ev-badge ${escapeHTML(ev.type)}">${escapeHTML(ev.type.replace("_", " "))}</span></td>
        <td class="mono">${fmtInt(ev.pop)}</td>
        <td class="muted">${escapeHTML(formatEventDetails(ev))}</td>
      `;
      tr.addEventListener("mouseenter", (evt) => showEventHoverTip(ev, evt.clientX, evt.clientY));
      tr.addEventListener("mousemove", (evt) => positionEventHoverTip(evt.clientX, evt.clientY));
      tr.addEventListener("mouseleave", hideEventHoverTip);
      tr.addEventListener("click", () => zoomToTickWindow(ev.tick));
      el.eventsTbody.appendChild(tr);
    }
  }

  function renderCheckpointsTable(d) {
    const ckpts = d.checkpoints || [];
    el.ckptsCount.textContent = `${ckpts.length} file${ckpts.length === 1 ? "" : "s"}`;
    el.ckptsTbody.innerHTML = "";
    if (ckpts.length === 0) {
      el.ckptsTbody.innerHTML = `<tr><td colspan="4" class="muted">No checkpoints saved yet (first rolling checkpoint at tick 5,000).</td></tr>`;
      return;
    }
    for (const c of ckpts) {
      const cmd = `go run ./cmd/primordial -config ${d.summary.config_path} -load ${c.path} -ticks 10000 -report 500`;
      const tr = document.createElement("tr");
      tr.innerHTML = `
        <td class="mono">${fmtInt(c.tick)}</td>
        <td class="mono">${escapeHTML(c.name)}</td>
        <td class="mono">${fmtBytes(c.size_bytes)}</td>
        <td><button class="btn small copy-ckpt">Copy cmd</button></td>
      `;
      tr.querySelector(".copy-ckpt").addEventListener("click", (evt) => {
        copyWithFeedback(evt.currentTarget, cmd);
      });
      el.ckptsTbody.appendChild(tr);
    }
  }

  // --- ECharts synchronized multi-track setup ---

  function ensureCharts() {
    if (typeof window.echarts === "undefined") {
      el.echartsMissing.classList.remove("hidden");
      return false;
    }
    el.echartsMissing.classList.add("hidden");
    if (charts.length > 0) return true;

    const containers = [
      el.trackPop,
      el.trackWorld,
      el.trackWeather,
      el.trackDeaths,
      el.trackEvo,
      el.trackBrain,
      el.trackMemory,
    ];
    charts = containers.map((dom) => {
      const inst = window.echarts.init(dom, null, { renderer: "canvas" });
      inst.group = CHART_GROUP;
      return inst;
    });
    window.echarts.connect(CHART_GROUP);
    window.addEventListener("resize", () => {
      for (const ch of charts) ch.resize();
    });
    return true;
  }

  function buildSeasonMarkAreas(rows) {
    if (rows.length < 2) return [];
    const areas = [];
    let startIdx = 0;
    for (let i = 1; i <= rows.length; i++) {
      if (i === rows.length || rows[i].season !== rows[startIdx].season) {
        const season = rows[startIdx].season;
        const endTick = i < rows.length ? rows[i].tick : rows[i - 1].tick;
        areas.push([
          { xAxis: rows[startIdx].tick, itemStyle: { color: SEASON_COLORS[season] || "transparent" } },
          { xAxis: endTick },
        ]);
        startIdx = i;
      }
    }
    return areas;
  }

  function buildWeatherMarkAreas(rows) {
    if (rows.length < 2) return [];
    const areas = [];
    let startIdx = 0;
    for (let i = 1; i <= rows.length; i++) {
      if (i === rows.length || rows[i].weather !== rows[startIdx].weather) {
        const weather = rows[startIdx].weather;
        const color = WEATHER_BAND_COLORS[weather];
        if (color) {
          const endTick = i < rows.length ? rows[i].tick : rows[i - 1].tick;
          areas.push([
            { xAxis: rows[startIdx].tick, itemStyle: { color } },
            { xAxis: endTick },
          ]);
        }
        startIdx = i;
      }
    }
    return areas;
  }

  function buildEventMarkLines(events) {
    return events
      .filter((ev) => ev.type !== "lineage_forked" && ev.type !== "new_year")
      .map((ev) => ({
        xAxis: ev.tick,
        lineStyle: { color: EVENT_COLORS[ev.type] || "#94a3b8", type: "dashed", width: 1, opacity: 0.65 },
        label: { show: false },
      }));
  }

  function buildRowLookup(rows) {
    const map = new Map();
    for (const r of rows) map.set(r.tick, r);
    return map;
  }

  function makeTooltipFormatter(rowByTick, valueFormatter) {
    return (params) => {
      if (!params || params.length === 0) return "";
      const tick = params[0].value[0];
      const r = rowByTick.get(tick);
      const header = r
        ? `<strong>t=${fmtInt(tick)}</strong> · D${r.day} ${r.is_night ? "Night" : "Day"} · ${escapeHTML(r.season)}${r.weather ? ` · ${escapeHTML(r.weather)}` : ""}`
        : `<strong>t=${fmtInt(tick)}</strong>`;
      const lines = params.map((p) => {
        const raw = Array.isArray(p.value) ? p.value[1] : p.value;
        const formatted = valueFormatter ? valueFormatter(p.seriesName, raw, r) : fmtValue(raw);
        return `<div style="display:flex;justify-content:space-between;gap:14px;">` +
          `<span>${p.marker}${escapeHTML(p.seriesName)}</span>` +
          `<strong style="font-family:ui-monospace,monospace">${formatted}</strong>` +
          `</div>`;
      });
      return `<div style="font-size:12px;line-height:1.5">` +
        `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1">${header}</div>` +
        lines.join("") +
        `</div>`;
    };
  }

  function fmtValue(v) {
    if (v === null || v === undefined || Number.isNaN(v)) return "—";
    if (Number.isInteger(v)) return fmtInt(v);
    return Number(v).toFixed(2);
  }

  function baseTrackOption(rows, events, rowByTick, { yAxes, series, tooltipFmt, hasSlider = false, markAreas = null }) {
    const minT = rows.length > 0 ? rows[0].tick : 0;
    const maxT = rows.length > 0 ? Math.max(rows[rows.length - 1].tick, minT + 1) : 1;

    const dataZoom = [
      {
        type: "inside",
        xAxisIndex: 0,
        filterMode: "weakFilter",
        zoomOnMouseWheel: true,
        moveOnMouseMove: dragMode === "pan",
        moveOnMouseWheel: false,
      },
    ];
    if (hasSlider) {
      dataZoom.push({
        type: "slider",
        xAxisIndex: 0,
        filterMode: "weakFilter",
        height: 22,
        bottom: 6,
        borderColor: "#273244",
        backgroundColor: "#0b0f14",
        fillerColor: "rgba(56, 189, 248, 0.18)",
        handleStyle: { color: "#38bdf8", borderColor: "#38bdf8" },
        textStyle: { color: "#8b9bb0", fontSize: 10, fontFamily: "ui-monospace, monospace" },
      });
    }

    // Attach background bands & event lines to the first series cleanly.
    if (series.length > 0) {
      series[0].markArea = { silent: true, data: markAreas !== null ? markAreas : buildSeasonMarkAreas(rows) };
      series[0].markLine = { silent: true, symbol: "none", animation: false, data: buildEventMarkLines(events) };
    }

    return {
      animation: false,
      backgroundColor: "transparent",
      grid: {
        left: 56,
        right: yAxes.length > 1 ? 56 : 18,
        top: 30,
        bottom: hasSlider ? 52 : 24,
      },
      legend: {
        top: 4,
        left: 54,
        textStyle: { color: "#9fb0c7", fontSize: 11 },
        itemWidth: 12,
        itemHeight: 8,
      },
      toolbox: {
        show: true,
        right: 12,
        top: 2,
        itemSize: 12,
        feature: {
          dataZoom: {
            yAxisIndex: "none",
            title: { zoom: "Drag zoom", back: "Undo zoom" },
          },
        },
        iconStyle: { borderColor: "#64748b" },
      },
      tooltip: {
        trigger: "axis",
        confine: true,
        padding: [6, 10],
        backgroundColor: "rgba(15, 23, 42, 0.96)",
        borderColor: "#334155",
        borderWidth: 1,
        textStyle: { color: "#e6edf3" },
        axisPointer: {
          type: "line",
          lineStyle: { color: "rgba(226, 232, 240, 0.55)", width: 1 },
        },
        formatter: makeTooltipFormatter(rowByTick, tooltipFmt),
      },
      xAxis: {
        type: "value",
        min: minT,
        max: maxT,
        axisLine: { lineStyle: { color: "#273244" } },
        axisLabel: {
          color: "#8b9bb0",
          fontSize: 10,
          fontFamily: "ui-monospace, monospace",
          formatter: (v) => (v >= 1000 ? `${(v / 1000).toFixed(v % 1000 === 0 ? 0 : 1)}k` : `${Math.round(v)}`),
        },
        splitLine: { show: false },
      },
      yAxis: yAxes,
      dataZoom,
      series,
    };
  }

  function makeYAxis(opts = {}) {
    return {
      type: opts.log ? "log" : "value",
      min: opts.min !== undefined ? opts.min : (opts.log ? 1 : 0),
      max: opts.max,
      name: opts.name || "",
      nameTextStyle: { color: "#64748b", fontSize: 10 },
      scale: opts.scale || false,
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: {
        color: opts.color || "#8b9bb0",
        fontSize: 10,
        fontFamily: "ui-monospace, monospace",
        formatter: opts.formatter,
      },
      splitLine: {
        show: opts.splitLine !== false,
        lineStyle: { color: "rgba(148, 163, 184, 0.11)" },
      },
    };
  }

  function lineSeries(name, data, color, opts = {}) {
    return {
      name,
      type: "line",
      data,
      showSymbol: false,
      smooth: false,
      yAxisIndex: opts.yAxisIndex || 0,
      lineStyle: { color, width: opts.width || 1.8, type: opts.dash ? "dashed" : "solid" },
      itemStyle: { color },
      areaStyle: opts.area ? { color: opts.area } : undefined,
    };
  }

  function renderECharts(d) {
    if (!ensureCharts()) return;
    const rows = d.telemetry || [];
    const events = d.events || [];
    const rowByTick = buildRowLookup(rows);

    const logVal = (v) => (popScale === "log" ? Math.max(1, v || 0) : (v || 0));

    // 1. Population by Niche
    charts[0].setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [makeYAxis({ log: popScale === "log" })],
        series: [
          lineSeries("Herbivore", rows.map((r) => [r.tick, logVal(r.herbivores)]), "#34d399", { width: 2.0 }),
          lineSeries("Scavenger", rows.map((r) => [r.tick, logVal(r.scavengers)]), "#f59e0b"),
          lineSeries("Predator", rows.map((r) => [r.tick, logVal(r.predators)]), "#ec4899"),
          lineSeries("Omnivore", rows.map((r) => [r.tick, logVal(r.omnivores)]), "#a78bfa", { width: 1.5 }),
          lineSeries("Total Pop", rows.map((r) => [r.tick, logVal(r.pop)]), "rgba(226, 232, 240, 0.55)", { width: 1.2, dash: true }),
        ],
        tooltipFmt: (name, val, r) => {
          if (!r) return fmtInt(val);
          const actual = {
            Herbivore: r.herbivores,
            Scavenger: r.scavengers,
            Predator: r.predators,
            Omnivore: r.omnivores,
            "Total Pop": r.pop,
          }[name];
          return fmtInt(actual !== undefined ? actual : val);
        },
      }),
      true
    );

    // 2. World Resources & Oasis Fertility
    charts[1].setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [
          makeYAxis({}),
          makeYAxis({ max: 100, color: "#4ade80", splitLine: false, formatter: (v) => `${v}%` }),
        ],
        series: [
          lineSeries("Plants", rows.map((r) => [r.tick, r.food || 0]), "#4ade80", { width: 1.8 }),
          lineSeries("Corpses", rows.map((r) => [r.tick, r.corpses || 0]), "#facc15", { width: 1.5 }),
          lineSeries("Oasis Fertility", rows.map((r) => [r.tick, Number(((r.avg_oasis_fertility || 0) * 100).toFixed(1))]), "rgba(74, 222, 128, 0.65)", { yAxisIndex: 1, width: 1.3, dash: true }),
        ],
        tooltipFmt: (name, val) => (name === "Oasis Fertility" ? `${Number(val).toFixed(1)}%` : fmtInt(val)),
      }),
      true
    );

    // 3. Weather & Climate (stochastic Rain/Drought bands + Effective Regrowth + Ambient Temperature)
    const analysis = d.analysis || {};
    const hasWeather = Boolean(analysis.has_weather) || rows.some((r) => Boolean(r.weather));
    if (el.weatherTrackSummary) {
      if (hasWeather) {
        el.weatherTrackSummary.innerHTML =
          `<span class="weather-swatch rain">Rain ${fmtPct(analysis.rain_share)} (1.65×)</span>` +
          `<span class="weather-swatch mild">Mild ${fmtPct(analysis.mild_share)} (1.00×)</span>` +
          `<span class="weather-swatch drought">Drought ${fmtPct(analysis.drought_share)} (0.42×)</span>`;
      } else {
        el.weatherTrackSummary.textContent = "Seasonal climate & ambient temperature";
      }
    }
    const weatherSeries = [
      lineSeries(
        "Effective Regrowth",
        rows.map((r) => [r.tick, Number((r.climate_growth || r.season_growth || 0).toFixed(2))]),
        "#34d399",
        { width: 1.9 }
      ),
      lineSeries(
        "Seasonal Baseline",
        rows.map((r) => [r.tick, Number((r.season_growth || 0).toFixed(2))]),
        "rgba(148, 163, 184, 0.72)",
        { width: 1.2, dash: true }
      ),
      lineSeries(
        "Ambient Temperature",
        rows.map((r) => [r.tick, Number((1 - (r.ambient_cold || 0)).toFixed(2))]),
        "#fb923c",
        { yAxisIndex: 1, width: 1.5, area: "rgba(251, 146, 60, 0.12)" }
      ),
    ];
    weatherSeries[2].markLine = {
      silent: true,
      symbol: "none",
      animation: false,
      data: [
        {
          yAxis: 0.82,
          lineStyle: { color: "rgba(56, 189, 248, 0.45)", type: "dashed", width: 1 },
          label: { show: false },
        },
      ],
    };
    charts[2].setOption(
      baseTrackOption(rows, events, rowByTick, {
        markAreas: hasWeather ? buildWeatherMarkAreas(rows) : null,
        yAxes: [
          makeYAxis({ min: 0, max: 2.6, formatter: (v) => `${Number(v).toFixed(1)}×` }),
          makeYAxis({ min: 0, max: 1.0, color: "#fb923c", splitLine: false, formatter: (v) => Number(v).toFixed(1) }),
        ],
        series: weatherSeries,
        tooltipFmt: (name, val, r) => {
          if (name === "Ambient Temperature") {
            const v = Number(val);
            const tag = v <= 0.40 ? "Freeze" : v <= 0.80 ? "Cool" : "Warm";
            return `${v.toFixed(2)} (${tag})`;
          }
          if (name === "Effective Regrowth" && r && r.weather) {
            const wf = r.weather_factor ? ` ${Number(r.weather_factor).toFixed(2)}×` : "";
            return `${Number(val).toFixed(2)}× (${r.weather}${wf})`;
          }
          return `${Number(val).toFixed(2)}×`;
        },
      }),
      true
    );

    // 4. Deaths per Sample Window (stacked bars)
    const barSeries = (name, data, color) => ({
      name,
      type: "bar",
      stack: "deaths",
      data,
      barMaxWidth: 10,
      itemStyle: { color },
    });
    charts[3].setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [makeYAxis({})],
        series: [
          barSeries("Starvation", rows.map((r) => [r.tick, r.deaths_starve || 0]), "#f59e0b"),
          barSeries("Predation", rows.map((r) => [r.tick, r.deaths_predation || 0]), "#ec4899"),
          barSeries("Hazards", rows.map((r) => [r.tick, r.deaths_danger || 0]), "#f85149"),
          barSeries("Illness", rows.map((r) => [r.tick, r.deaths_illness || 0]), "#a3e635"),
          barSeries("Old Age", rows.map((r) => [r.tick, r.deaths_old_age || 0]), "#a78bfa"),
        ],
        tooltipFmt: (_name, val) => fmtInt(val),
      }),
      true
    );

    // 5. Behaviour, Cover, Clustering & Swarming (with Body Size & Vision in tooltip)
    charts[4].setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [
          makeYAxis({ max: 100, formatter: (v) => `${v}%` }),
          makeYAxis({ color: "#f59e0b", splitLine: false, formatter: (v) => `${Number(v).toFixed(1)}×` }),
        ],
        series: [
          lineSeries("% In Cover", rows.map((r) => [r.tick, r.pop > 0 ? Number(((r.in_cover / r.pop) * 100).toFixed(1)) : 0]), "#7dd3fc", { width: 1.8, area: "rgba(125, 211, 252, 0.14)" }),
          lineSeries("Cluster Warmth %", rows.map((r) => [r.tick, Number(((r.avg_huddle_warmth || 0) * 100).toFixed(1))]), "#fb7185", { width: 1.8 }),
          lineSeries("Avg Armor %", rows.map((r) => [r.tick, Number(((r.avg_armor || 0) * 100).toFixed(1))]), "#94a3b8", { width: 1.6, dash: true }),
          lineSeries("Avg Body Size", rows.map((r) => [r.tick, Number((r.avg_body_size || 1).toFixed(2))]), "#34d399", { yAxisIndex: 1, width: 1.5, dash: true }),
          lineSeries("Swarm Index", rows.map((r) => [r.tick, Number((r.cluster_index || 1).toFixed(2))]), "#f59e0b", { yAxisIndex: 1, width: 1.6 }),
        ],
        tooltipFmt: (name, val, r) => {
          if (name === "% In Cover") return `${Number(val).toFixed(1)}% (${fmtInt(r ? r.in_cover : 0)})`;
          if (name === "Cluster Warmth %") return `+${Number(val).toFixed(1)}% chill saved`;
          if (name === "Avg Armor %") return `${Number(val).toFixed(1)}% carapace`;
          if (name === "Avg Body Size") {
            const aim = r && r.avg_eye_angle_deg ? ` @ ±${Math.round(r.avg_eye_angle_deg)}°` : "";
            return `${Number(val).toFixed(2)}× (FOV ${Math.round((r && r.avg_vision_deg) || 0)}°${aim})`;
          }
          return `${Number(val).toFixed(2)}×`;
        },
      }),
      true
    );

    // 6. Brain Complexity
    charts[5].setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [
          makeYAxis({}),
          makeYAxis({ color: "#a78bfa", splitLine: false }),
        ],
        series: [
          lineSeries("Avg Hidden Neurons", rows.map((r) => [r.tick, Number((r.avg_hidden || 0).toFixed(2))]), "#34d399", { width: 2.0 }),
          lineSeries("Max Hidden Neurons", rows.map((r) => [r.tick, r.max_hidden || 0]), "#6ee7b7", { width: 1.3, dash: true }),
          lineSeries("Avg Connections", rows.map((r) => [r.tick, Number((r.avg_conns || 0).toFixed(1))]), "#a78bfa", { yAxisIndex: 1, width: 1.7 }),
        ],
        tooltipFmt: (name, val) => (name === "Max Hidden Neurons" ? fmtInt(val) : Number(val).toFixed(2)),
      }),
      true
    );

    // 7. Memory & Lifetime Plasticity (includes shared bottom zoom/pan slider)
    charts[6].setOption(
      baseTrackOption(rows, events, rowByTick, {
        hasSlider: true,
        yAxes: [
          makeYAxis({}),
          makeYAxis({ max: 100, color: "#7dd3fc", splitLine: false, formatter: (v) => `${v}%` }),
        ],
        series: [
          lineSeries("Avg Recurrent Synapses", rows.map((r) => [r.tick, Number((r.avg_recurrent || 0).toFixed(2))]), "#22d3ee", { width: 2.0 }),
          lineSeries("Lifetime Learning Δ", rows.map((r) => [r.tick, Number((r.avg_plastic_delta || 0).toFixed(3))]), "#facc15", { width: 1.8 }),
          lineSeries("% Recurrent Brains", rows.map((r) => [r.tick, Number(((r.recurrent_share || 0) * 100).toFixed(1))]), "rgba(125, 211, 252, 0.75)", { yAxisIndex: 1, width: 1.5 }),
          lineSeries("Learning Rate (×100)", rows.map((r) => [r.tick, Number(((r.avg_learning_rate || 0) * 100).toFixed(2))]), "#f472b6", { width: 1.3, dash: true }),
        ],
        tooltipFmt: (name, val, r) => {
          if (name === "% Recurrent Brains") return `${Number(val).toFixed(1)}%`;
          if (name === "Learning Rate (×100)") return Number(r ? r.avg_learning_rate : val / 100).toFixed(4);
          if (name === "Lifetime Learning Δ") return Number(val).toFixed(3);
          return Number(val).toFixed(2);
        },
      }),
      true
    );

    applyDragMode();
  }

  function applyDragMode() {
    for (const ch of charts) {
      ch.setOption({
        dataZoom: [{ moveOnMouseMove: dragMode === "pan" }],
      });
      ch.dispatchAction({
        type: "takeGlobalCursor",
        key: "dataZoomSelect",
        dataZoomSelectActive: dragMode === "select",
      });
    }
  }

  function resetAllZoom() {
    for (const ch of charts) {
      ch.dispatchAction({ type: "dataZoom", start: 0, end: 100 });
    }
  }

  function zoomToTickWindow(centerTick) {
    if (!currentDetail || !currentDetail.telemetry || currentDetail.telemetry.length < 2) return;
    const rows = currentDetail.telemetry;
    const minT = rows[0].tick;
    const maxT = rows[rows.length - 1].tick;
    const span = Math.max(1, maxT - minT);
    const halfWin = Math.max(2000, span * 0.08);
    const startValue = Math.max(minT, centerTick - halfWin);
    const endValue = Math.min(maxT, centerTick + halfWin);
    for (const ch of charts) {
      ch.dispatchAction({ type: "dataZoom", startValue, endValue });
    }
  }

  el.dragModeTabs.addEventListener("click", (evt) => {
    const btn = evt.target.closest("[data-drag]");
    if (!btn) return;
    dragMode = btn.dataset.drag;
    for (const b of el.dragModeTabs.querySelectorAll(".tab-btn")) {
      b.classList.toggle("active", b === btn);
    }
    applyDragMode();
  });

  el.btnZoomReset.addEventListener("click", resetAllZoom);

  el.popScaleTabs.addEventListener("click", (evt) => {
    const btn = evt.target.closest("[data-scale]");
    if (!btn) return;
    popScale = btn.dataset.scale;
    for (const b of el.popScaleTabs.querySelectorAll(".tab-btn")) {
      b.classList.toggle("active", b === btn);
    }
    if (currentDetail) renderECharts(currentDetail);
  });

  el.viewTabs.addEventListener("click", (evt) => {
    const btn = evt.target.closest("[data-view]");
    if (!btn) return;
    setActiveView(btn.dataset.view);
  });

  el.runSelect.addEventListener("change", () => loadRunDetail(el.runSelect.value));
  el.btnRefresh.addEventListener("click", () => loadRuns(el.runSelect.value));

  const params = new URLSearchParams(window.location.search);
  const initialID = params.get("id");
  if (params.get("view") === "reference") {
    setActiveView("reference");
  }
  loadRuns(initialID);
})();
