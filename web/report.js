(() => {
  const el = {
    statusPill: document.getElementById("run-status-pill"),
    viewTabs: document.getElementById("report-view-tabs"),
    runView: document.getElementById("report-run-view"),
    clusterView: document.getElementById("report-cluster-view"),
    refView: document.getElementById("report-reference"),
    runFilterTabs: document.getElementById("run-filter-tabs"),
    devicePickerWrap: document.getElementById("device-picker-wrap"),
    deviceSelect: document.getElementById("device-select"),
    btnLiveObserver: document.getElementById("btn-live-observer"),
    runSort: document.getElementById("run-sort"),
    runSelect: document.getElementById("run-select"),
    compareSelect: document.getElementById("compare-select"),
    comparePanel: document.getElementById("compare-panel"),
    eraPanel: document.getElementById("era-panel"),
    eraCount: document.getElementById("era-count"),
    eraThead: document.getElementById("era-thead"),
    eraTbody: document.getElementById("era-tbody"),
    zoomResBadge: document.getElementById("zoom-res-badge"),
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
    worldScaleTabs: document.getElementById("world-scale-tabs"),
    nicheScaleTabs: document.getElementById("niche-scale-tabs"),
    lineageScaleTabs: document.getElementById("lineage-scale-tabs"),
    echartsMissing: document.getElementById("echarts-missing"),
    eventsCount: document.getElementById("events-count"),
    eventsTbody: document.getElementById("events-tbody"),
    ckptsCount: document.getElementById("ckpts-count"),
    ckptsTbody: document.getElementById("ckpts-tbody"),
    trackPop: document.getElementById("track-pop"),
    trackDiet: document.getElementById("track-diet"),
    trackWorld: document.getElementById("track-world"),
    trackWeather: document.getElementById("track-weather"),
    weatherTrackSummary: document.getElementById("weather-track-summary"),
    trackDeaths: document.getElementById("track-deaths"),
    trackEvo: document.getElementById("track-evo"),
    trackNicheTraits: document.getElementById("track-niche-traits"),
    nicheTraitTabs: document.getElementById("niche-trait-tabs"),
    trackOptics: document.getElementById("track-optics"),
    opticsModeTabs: document.getElementById("optics-mode-tabs"),
    trackColorBlock: document.getElementById("track-color-block"),
    trackColor: document.getElementById("track-color"),
    colorTrackSummary: document.getElementById("color-track-summary"),
    trackLineages: document.getElementById("track-lineages"),
    trackBrain: document.getElementById("track-brain"),
    trackMemory: document.getElementById("track-memory"),
    memoryModeTabs: document.getElementById("memory-mode-tabs"),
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
    migration_in: "#10b981",
    migration_out: "#a78bfa",
  };

  let discoveredDevices = [];
  let selectedDevice = null;
  let runsList = [];
  let currentDetail = null;
  let compareDetail = null;
  let runFilter = "all"; // "all", "5y", "20y", "running"
  let runSortBy = "newest"; // "newest", "longest", "gen", "pop"
  let activeView = "report"; // "report" or "reference"
  let popScale = "lin";
  let worldScale = "lin";
  let nicheScale = "lin";
  let lineageScale = "lin";
  let dragMode = "select"; // "select" (box zoom) or "pan" (drag scroll)
  let nicheTraitMetric = "metabolism";
  let opticsMode = "all"; // "all" or "niche"
  let memoryMode = "all"; // "all" or "niche"
  let charts = [];
  let zoomedRows = null;
  let zoomFetchTimer = null;
  let zoomFetchSeq = 0;
  let isApplyingZoom = false;

  function activeRows() {
    if (zoomedRows && zoomedRows.length > 0) return zoomedRows;
    return (currentDetail && currentDetail.telemetry) || [];
  }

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

  function getFilteredSortedRuns(keepID) {
    let list = runsList.filter((r) => {
      if (keepID && r.id === keepID) return true;
      if (runFilter === "5y") return r.years >= 5;
      if (runFilter === "20y") return r.years >= 20;
      if (runFilter === "running") return r.status === "running";
      return true;
    });
    if (list.length === 0) list = runsList.slice();
    list.sort((a, b) => {
      if (runSortBy === "longest") return (b.ticks - a.ticks) || b.id.localeCompare(a.id);
      if (runSortBy === "gen") return (b.max_gen - a.max_gen) || (b.ticks - a.ticks);
      if (runSortBy === "pop") return (b.peak_pop - a.peak_pop) || (b.ticks - a.ticks);
      if (a.started_at !== b.started_at) return b.started_at.localeCompare(a.started_at);
      return b.id.localeCompare(a.id);
    });
    return list;
  }

  function populateRunPickers(preferredID) {
    const filtered = getFilteredSortedRuns(preferredID);
    el.runSelect.innerHTML = "";
    for (const r of filtered) {
      const opt = document.createElement("option");
      opt.value = r.id;
      const tweakTag = r.auto_tweaked ? " ↻" : "";
      opt.textContent = `${r.id}${tweakTag}  [${r.status}]  ${fmtInt(r.ticks)}t (${r.years.toFixed(1)}y) · seed ${r.seed}`;
      el.runSelect.appendChild(opt);
    }

    if (el.compareSelect) {
      const prevCmp = el.compareSelect.value;
      el.compareSelect.innerHTML = `<option value="">Compare…</option>`;
      for (const r of filtered) {
        const opt = document.createElement("option");
        opt.value = r.id;
        opt.textContent = `${r.id} (${r.years.toFixed(1)}y · ${r.status})`;
        el.compareSelect.appendChild(opt);
      }
      if (prevCmp && filtered.some((r) => r.id === prevCmp)) {
        el.compareSelect.value = prevCmp;
      }
    }

    const target = preferredID && filtered.some((r) => r.id === preferredID)
      ? preferredID
      : filtered[0].id;
    el.runSelect.value = target;
    return target;
  }

  async function fetchDeviceJSON(apiPath) {
    if (!selectedDevice || selectedDevice.isSelf) {
      const res = await fetch(apiPath, { cache: "no-store" });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      return await res.json();
    }
    const proxyURL = `/api/cluster/proxy?addr=${encodeURIComponent(selectedDevice.addr)}&path=${encodeURIComponent(apiPath)}`;
    try {
      const res = await fetch(proxyURL, { cache: "no-store" });
      if (res.ok) return await res.json();
      if (res.status !== 404) throw new Error(`Proxy HTTP ${res.status}`);
    } catch (err) {
      // Fall through to direct CORS fetch if proxy is unavailable.
    }
    const directURL = `http://${selectedDevice.addr}${apiPath}`;
    const res = await fetch(directURL, { cache: "no-store" });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    return await res.json();
  }

  function updateDeviceLinkAndURL() {
    const isRemote = selectedDevice && !selectedDevice.isSelf;
    if (el.deviceSelect) {
      el.deviceSelect.classList.toggle("remote", !!isRemote);
    }
    if (el.btnLiveObserver) {
      if (isRemote) {
        el.btnLiveObserver.href = `http://${selectedDevice.addr}/`;
        el.btnLiveObserver.target = "_blank";
        el.btnLiveObserver.rel = "noopener";
        el.btnLiveObserver.textContent = `${selectedDevice.id} Live ↗`;
      } else {
        el.btnLiveObserver.href = "/";
        el.btnLiveObserver.removeAttribute("target");
        el.btnLiveObserver.removeAttribute("rel");
        el.btnLiveObserver.textContent = "Live Observer";
      }
    }
    const url = new URL(window.location.href);
    if (isRemote) {
      url.searchParams.set("device", selectedDevice.id);
    } else {
      url.searchParams.delete("device");
    }
    window.history.replaceState({}, "", url);
  }

  async function discoverDevices(preferredDeviceID) {
    let localID = window.location.hostname || "local";
    let localEnv = "";
    let peers = [];
    try {
      const res = await fetch("/api/cluster", { cache: "no-store" });
      if (res.ok) {
        const st = await res.json();
        if (st && st.node_id) localID = st.node_id;
        if (st && st.environment) localEnv = st.environment;
        if (st && Array.isArray(st.peers)) peers = st.peers;
      }
    } catch (_) {}

    const list = [{ id: localID, env: localEnv, addr: "", isSelf: true }];
    const sortedPeers = peers.slice().sort((a, b) => String(a.node_id || a.addr).localeCompare(String(b.node_id || b.addr)));
    const seen = new Set();
    for (const p of sortedPeers) {
      if (!p || !p.addr || seen.has(p.addr)) continue;
      seen.add(p.addr);
      list.push({ id: p.node_id || p.addr, env: p.environment || "", addr: p.addr, isSelf: false });
    }
    discoveredDevices = list;

    const wantID = preferredDeviceID || (selectedDevice && selectedDevice.id) || localID;
    selectedDevice = list.find((d) => d.id === wantID || d.addr === wantID) || list[0];

    if (el.deviceSelect) {
      el.deviceSelect.innerHTML = "";
      for (const d of list) {
        const opt = document.createElement("option");
        opt.value = d.id;
        const envPart = d.env ? ` (${d.env})` : "";
        const localTag = d.isSelf ? " · local" : "";
        opt.textContent = `${d.id}${envPart}${localTag}`;
        el.deviceSelect.appendChild(opt);
      }
      el.deviceSelect.value = selectedDevice.id;
    }
    if (el.devicePickerWrap) {
      el.devicePickerWrap.classList.toggle("hidden", list.length <= 1);
    }
    updateDeviceLinkAndURL();
  }

  async function selectDevice(deviceID, switchToReport = false) {
    if (discoveredDevices.length === 0) {
      await discoverDevices(deviceID);
    } else {
      const found = discoveredDevices.find((d) => d.id === deviceID || d.addr === deviceID);
      if (found) selectedDevice = found;
      if (el.deviceSelect && selectedDevice) el.deviceSelect.value = selectedDevice.id;
    }
    compareDetail = null;
    if (el.compareSelect) el.compareSelect.value = "";
    currentDetail = null;
    zoomedRows = null;
    zoomFetchSeq++;
    updateDeviceLinkAndURL();
    if (switchToReport) {
      setActiveView("report");
    }
    await loadRuns(null);
  }

  async function loadRuns(preferredID) {
    try {
      const data = await fetchDeviceJSON("/api/runs");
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

      const target = populateRunPickers(preferredID);
      await loadRunDetail(target);
    } catch (err) {
      console.error("Failed to list runs:", err);
      el.statusPill.textContent = "Offline";
      el.statusPill.className = "pill extinct";
    }
  }

  async function loadRunDetail(runID) {
    try {
      currentDetail = await fetchDeviceJSON(`/api/runs/detail?id=${encodeURIComponent(runID)}&max_points=2400`);
      zoomedRows = null;
      zoomFetchSeq++;
      if (el.zoomResBadge) el.zoomResBadge.classList.add("hidden");

      const url = new URL(window.location.href);
      url.searchParams.set("id", runID);
      window.history.replaceState({}, "", url);

      renderReport(currentDetail);
      if (compareDetail) renderComparePanel();
    } catch (err) {
      console.error("Failed to load run detail:", err);
    }
  }

  async function loadCompareRun(runID) {
    if (!runID) {
      compareDetail = null;
      renderComparePanel();
      return;
    }
    try {
      compareDetail = await fetchDeviceJSON(`/api/runs/detail?id=${encodeURIComponent(runID)}&max_points=20`);
      renderComparePanel();
    } catch (err) {
      console.error("Failed to load comparison run:", err);
    }
  }

  function renderReport(d) {
    const s = d.summary;
    const a = d.analysis;

    el.statusPill.textContent = s.status;
    el.statusPill.className = `pill ${s.status}`;

    renderTweakBanner(d.meta && d.meta.auto_tweak);
    renderSummaryCards(s, a);
    renderComparePanel();
    renderInsights(a);
    renderRerunSection(d);
    renderEraTable(a);
    renderEventsTable(d.events || []);
    renderCheckpointsTable(d);
    if (activeView === "report") {
      renderECharts(d);
    } else if (window.PrimordialReference) {
      window.PrimordialReference.render(d.meta && d.meta.config);
    }
  }

  function swatchHTML(r, g, b) {
    return `<span class="era-swatch" style="background:${rgbCss(r, g, b)}" title="RGB (${r.toFixed(2)}, ${g.toFixed(2)}, ${b.toFixed(2)})"></span>`;
  }

  function renderEraTable(a) {
    if (!el.eraPanel || !el.eraThead || !el.eraTbody) return;
    const eras = (a && a.eras) || [];
    if (eras.length === 0) {
      el.eraPanel.classList.add("hidden");
      return;
    }
    el.eraPanel.classList.remove("hidden");
    const hasNicheDetails = eras.some((e) => e.niches && (e.niches.herbivore || e.niches.predator));
    const hasNicheBrain = eras.some(
      (e) =>
        e.niches &&
        Object.values(e.niches).some(
          (n) => (n.recurrent || 0) > 0 || (n.plastic_delta || 0) > 0 || (n.learning_rate || 0) > 0
        )
    );
    const hasPredBreakdown = eras.some((e) => (e.pred_on_pred || 0) > 0);
    if (el.eraCount) el.eraCount.textContent = `${eras.length} era${eras.length === 1 ? "" : "s"}`;

    if (hasNicheDetails) {
      el.eraThead.innerHTML = `<tr>
        <th>Era</th>
        <th>Pop (H / S / P / O)</th>
        <th>Plants / Corpses</th>
        <th>Cov%</th>
        <th>Brain (Hid · Syn · ↻ · Δ)</th>
        <th>Herbivore (${hasNicheBrain ? "Size · Arm · Hid/↻ · Δ · Cov" : "Size · Arm · Hid · Cov"})</th>
        <th>Predator (${hasNicheBrain ? "Size · Arm · FOV · Hid/↻ · Δ · Cov" : "Size · Arm · FOV · Hid · Cov"})</th>
        <th>Pred Kills${hasPredBreakdown ? " (P→P)" : ""}</th>
      </tr>`;
    } else {
      el.eraThead.innerHTML = `<tr>
        <th>Era</th>
        <th>Pop (H / S / P / O)</th>
        <th>Plants / Corpses</th>
        <th>Cov%</th>
        <th>Avg Size</th>
        <th>Avg Armor</th>
        <th>Brain (Hid · Syn · ↻ · Δ)</th>
        <th>Pred Kills</th>
      </tr>`;
    }

    const fmtEraBrainCell = (era) => {
      const hid = Number(era.hidden || 0);
      const maxH = Number(era.max_hidden || 0);
      const conns = Number(era.conns || 0);
      const rec = Number(era.recurrent || 0);
      const recPct = Number(era.recurrent_share || 0) * 100;
      const plast = Number(era.plastic_delta || 0);
      const lr = Number(era.learning_rate || 0);
      const topParts = [`<strong>${hid.toFixed(2)}h</strong>${maxH > 0 ? ` <span class="muted">(≤${maxH})</span>` : ""}`];
      if (conns > 0) topParts.push(`<strong>${conns.toFixed(1)}</strong> syn`);
      const subParts = [];
      if (rec > 0 || recPct > 0) subParts.push(`${rec.toFixed(2)}↻ (${recPct.toFixed(0)}%)`);
      if (plast > 0 || lr > 0) subParts.push(`Δ${plast.toFixed(3)}`);
      const tip = [
        `Avg Hidden: ${hid.toFixed(2)}${maxH > 0 ? ` (max ${maxH})` : ""}`,
        conns > 0 ? `Avg Synapses: ${conns.toFixed(1)}` : null,
        `Recurrent: ${rec.toFixed(2)} edges (${recPct.toFixed(1)}% of brains)`,
        `Plastic Δ: ${plast.toFixed(4)} · LR: ${lr.toFixed(5)}`,
      ].filter(Boolean).join(" · ");
      const subLine = subParts.length > 0 ? `<div class="era-brain-sub muted">${subParts.join(" · ")}</div>` : "";
      return `<div class="era-brain-cell mono" title="${escapeHTML(tip)}"><div>${topParts.join(" · ")}</div>${subLine}</div>`;
    };

    el.eraTbody.innerHTML = "";
    for (const era of eras) {
      const tr = document.createElement("tr");
      tr.title = `Click to zoom charts to ${era.label} (ticks ${fmtInt(era.start_tick)}–${fmtInt(era.end_tick)})`;
      const popCell = `<strong class="mono">${Math.round(era.pop)}</strong> <span class="muted mono">(${Math.round(era.herbivores)}/${era.scavengers.toFixed(0)}/${Math.round(era.predators)}/${Math.round(era.omnivores)})</span>`;
      const resCell = `<span class="mono">${Math.round(era.food)} / ${Math.round(era.corpses)}</span>`;
      const covCell = `<span class="mono">${(era.cover_share * 100).toFixed(1)}%</span>`;
      const brainCell = fmtEraBrainCell(era);
      const predShare = era.pred_deaths > 0 && era.pred_on_pred > 0
        ? ` <span class="muted">(${Math.round((era.pred_on_pred / era.pred_deaths) * 100)}%)</span>`
        : "";

      if (hasNicheDetails) {
        const h = era.niches && era.niches.herbivore;
        const p = era.niches && era.niches.predator;
        const brainPart = (n) =>
          hasNicheBrain
            ? `${n.hidden.toFixed(1)}h/${(n.recurrent || 0).toFixed(1)}↻ · Δ${(n.plastic_delta || 0).toFixed(3)}`
            : `${n.hidden.toFixed(1)}h`;
        const brainTip = (n) => {
          const bits = [];
          if ((n.conns || 0) > 0) bits.push(`Synapses ${(n.conns || 0).toFixed(1)}`);
          if (hasNicheBrain) {
            bits.push(`Recurrent ${(n.recurrent || 0).toFixed(2)}`);
            bits.push(`Plastic Δ ${(n.plastic_delta || 0).toFixed(4)}`);
            if ((n.learning_rate || 0) > 0) bits.push(`LR ${(n.learning_rate || 0).toFixed(4)}`);
          }
          return bits.length > 0 ? ` title="${escapeHTML(bits.join(" · "))}"` : "";
        };
        const hCell = h
          ? `${h.has_color ? swatchHTML(h.color_r, h.color_g, h.color_b) : ""}<span class="mono"${brainTip(h)}>${h.body_size.toFixed(2)}× · ${(h.armor * 100).toFixed(0)}% · ${brainPart(h)} · ${(h.cover_share * 100).toFixed(0)}%</span>`
          : `<span class="muted">—</span>`;
        const pCell = p
          ? `${p.has_color ? swatchHTML(p.color_r, p.color_g, p.color_b) : ""}<span class="mono"${brainTip(p)}>${p.body_size.toFixed(2)}× · ${(p.armor * 100).toFixed(0)}% · ${Math.round(p.vision_deg)}° · ${brainPart(p)} · ${(p.cover_share * 100).toFixed(0)}%</span>`
          : `<span class="muted">—</span>`;
        tr.innerHTML = `
          <td class="mono"><strong>${escapeHTML(era.label)}</strong></td>
          <td>${popCell}</td>
          <td>${resCell}</td>
          <td>${covCell}</td>
          <td>${brainCell}</td>
          <td>${hCell}</td>
          <td>${pCell}</td>
          <td class="mono">${fmtInt(era.pred_deaths)}${predShare}</td>
        `;
      } else {
        tr.innerHTML = `
          <td class="mono"><strong>${escapeHTML(era.label)}</strong></td>
          <td>${popCell}</td>
          <td>${resCell}</td>
          <td>${covCell}</td>
          <td class="mono">${era.body_size.toFixed(2)}×</td>
          <td class="mono">${(era.armor * 100).toFixed(1)}%</td>
          <td>${brainCell}</td>
          <td class="mono">${fmtInt(era.pred_deaths)}</td>
        `;
      }
      tr.addEventListener("click", () => {
        zoomToTickRange(era.start_tick, era.end_tick);
        const panel = document.querySelector(".charts-panel");
        if (panel) panel.scrollIntoView({ behavior: "smooth", block: "start" });
      });
      el.eraTbody.appendChild(tr);
    }
  }

  function renderComparePanel() {
    if (!el.comparePanel) return;
    if (!currentDetail || !compareDetail || compareDetail.summary.id === currentDetail.summary.id) {
      el.comparePanel.classList.add("hidden");
      el.comparePanel.innerHTML = "";
      return;
    }
    el.comparePanel.classList.remove("hidden");
    const A = currentDetail;
    const B = compareDetail;
    const aNiche = (d, name) => (d.analysis.niches || []).find((n) => n.niche === name) || { peak_count: 0, final_count: 0 };
    const lastEra = (d) => (d.analysis.eras && d.analysis.eras.length > 0 ? d.analysis.eras[d.analysis.eras.length - 1] : null);
    const eA = lastEra(A);
    const eB = lastEra(B);

    const fmtDelta = (va, vb, suffix = "", digits = 1) => {
      if (va === undefined || vb === undefined || Number.isNaN(va) || Number.isNaN(vb)) return `<span class="compare-delta neutral">—</span>`;
      const d = va - vb;
      if (Math.abs(d) < 1e-6) return `<span class="compare-delta neutral">0${suffix}</span>`;
      const cls = d > 0 ? "pos" : "neg";
      const s = d > 0 ? "+" : "";
      return `<span class="compare-delta ${cls} mono">${s}${digits === 0 ? fmtInt(Math.round(d)) : d.toFixed(digits)}${suffix}</span>`;
    };

    const brainOf = (d, era) => {
      const b = (d.analysis && d.analysis.brain) || {};
      const hasEra = era && (era.hidden > 0 || era.conns > 0 || era.recurrent > 0 || era.plastic_delta > 0);
      return {
        finalHidden: hasEra ? Number(era.hidden || 0) : Number(b.final_hidden || 0),
        peakHidden: Number(b.peak_hidden || d.analysis.peak_hidden || 0),
        maxHidden: Number(b.max_hidden || (era && era.max_hidden) || 0),
        finalConns: hasEra ? Number(era.conns || 0) : Number(b.final_conns || 0),
        peakConns: Number(b.peak_conns || 0),
        finalRec: hasEra ? Number(era.recurrent || 0) : Number(b.final_recurrent || 0),
        peakRec: Number(b.peak_recurrent || 0),
        finalRecShare: hasEra ? Number(era.recurrent_share || 0) : Number(b.final_recurrent_share || 0),
        finalPlastic: hasEra ? Number(era.plastic_delta || 0) : Number(b.final_plastic_delta || 0),
        peakPlastic: Number(b.peak_plastic_delta || 0),
        finalLR: hasEra ? Number(era.learning_rate || 0) : Number(b.final_learning_rate || 0),
      };
    };
    const bA = brainOf(A, eA);
    const bB = brainOf(B, eB);

    const fmtNicheEra = (era, key) => {
      const n = era && era.niches && era.niches[key];
      if (!n) return `<span class="muted">—</span>`;
      const hasBrain = (n.recurrent || 0) > 0 || (n.plastic_delta || 0) > 0 || (n.learning_rate || 0) > 0;
      const synPart = (n.conns || 0) > 0 ? ` · ${n.conns.toFixed(1)}s` : "";
      const brainExtra = hasBrain ? `/${(n.recurrent || 0).toFixed(1)}↻ · Δ${(n.plastic_delta || 0).toFixed(3)}` : "";
      return `${n.has_color ? swatchHTML(n.color_r, n.color_g, n.color_b) : ""}${n.body_size.toFixed(2)}× · ${(n.armor * 100).toFixed(0)}% arm · ${Math.round(n.vision_deg)}° · ${n.hidden.toFixed(1)}h${synPart}${brainExtra}`;
    };
    const nicheHiddenDelta = (key) => {
      const na = eA && eA.niches && eA.niches[key];
      const nb = eB && eB.niches && eB.niches[key];
      if (!na || !nb) return `<span class="muted">—</span>`;
      return fmtDelta(na.hidden, nb.hidden, "h", 2);
    };

    const rowsHTML = [
      ["Duration", `${A.summary.years.toFixed(1)}y (${fmtInt(A.summary.ticks)}t)`, `${B.summary.years.toFixed(1)}y (${fmtInt(B.summary.ticks)}t)`, fmtDelta(A.summary.years, B.summary.years, "y", 1)],
      ["Status / Seed", `${A.summary.status} · seed ${A.summary.seed}`, `${B.summary.status} · seed ${B.summary.seed}`, `<span class="muted">—</span>`],
      ["Peak / Final Pop", `${fmtInt(A.analysis.peak_pop)} / ${fmtInt(A.analysis.final_pop)}`, `${fmtInt(B.analysis.peak_pop)} / ${fmtInt(B.analysis.final_pop)}`, fmtDelta(A.analysis.peak_pop, B.analysis.peak_pop, "", 0)],
      ["Max Gen / Oldest", `${fmtInt(A.analysis.max_gen)} / ${fmtInt(A.analysis.oldest_age)}t`, `${fmtInt(B.analysis.max_gen)} / ${fmtInt(B.analysis.oldest_age)}t`, fmtDelta(A.analysis.max_gen, B.analysis.max_gen, " gen", 0)],
      ["Peak H / S / P / O", `${aNiche(A, "herbivore").peak_count} / ${aNiche(A, "scavenger").peak_count} / ${aNiche(A, "predator").peak_count} / ${aNiche(A, "omnivore").peak_count}`, `${aNiche(B, "herbivore").peak_count} / ${aNiche(B, "scavenger").peak_count} / ${aNiche(B, "predator").peak_count} / ${aNiche(B, "omnivore").peak_count}`, fmtDelta(aNiche(A, "predator").peak_count, aNiche(B, "predator").peak_count, " P", 0)],
      ["Deaths (Starve / Pred / Old)", `${fmtInt(A.analysis.deaths.starvation)} / ${fmtInt(A.analysis.deaths.predation)} / ${fmtInt(A.analysis.deaths.old_age)}`, `${fmtInt(B.analysis.deaths.starvation)} / ${fmtInt(B.analysis.deaths.predation)} / ${fmtInt(B.analysis.deaths.old_age)}`, fmtDelta(A.analysis.deaths.predation, B.analysis.deaths.predation, " pred", 0)],
      ["Brain: Hidden (Final Era / Peak)", `${bA.finalHidden.toFixed(2)}h <span class="muted">(peak ${bA.peakHidden.toFixed(2)} · max ${bA.maxHidden})</span>`, `${bB.finalHidden.toFixed(2)}h <span class="muted">(peak ${bB.peakHidden.toFixed(2)} · max ${bB.maxHidden})</span>`, fmtDelta(bA.finalHidden, bB.finalHidden, "h", 2)],
      ["Brain: Synapses (Final Era / Peak)", `${bA.finalConns.toFixed(1)} <span class="muted">(peak ${bA.peakConns.toFixed(1)})</span>`, `${bB.finalConns.toFixed(1)} <span class="muted">(peak ${bB.peakConns.toFixed(1)})</span>`, fmtDelta(bA.finalConns, bB.finalConns, " syn", 1)],
      ["Brain: Recurrent (Final Era · %)", `${bA.finalRec.toFixed(2)}↻ · ${(bA.finalRecShare * 100).toFixed(0)}% <span class="muted">(peak ${bA.peakRec.toFixed(2)}↻)</span>`, `${bB.finalRec.toFixed(2)}↻ · ${(bB.finalRecShare * 100).toFixed(0)}% <span class="muted">(peak ${bB.peakRec.toFixed(2)}↻)</span>`, fmtDelta(bA.finalRec, bB.finalRec, "↻", 2)],
      ["Brain: Plasticity (Final Era Δ · LR)", `Δ${bA.finalPlastic.toFixed(3)} <span class="muted">(peak ${bA.peakPlastic.toFixed(3)} · LR ${bA.finalLR.toFixed(4)})</span>`, `Δ${bB.finalPlastic.toFixed(3)} <span class="muted">(peak ${bB.peakPlastic.toFixed(3)} · LR ${bB.finalLR.toFixed(4)})</span>`, fmtDelta(bA.finalPlastic, bB.finalPlastic, " Δ", 3)],
      ["Final-Era Herbivores", fmtNicheEra(eA, "herbivore"), fmtNicheEra(eB, "herbivore"), nicheHiddenDelta("herbivore")],
      ["Final-Era Predators", fmtNicheEra(eA, "predator"), fmtNicheEra(eB, "predator"), nicheHiddenDelta("predator")],
    ].map(([label, va, vb, delta]) => `<tr><td><strong>${label}</strong></td><td class="mono">${va}</td><td class="mono">${vb}</td><td>${delta}</td></tr>`).join("");

    el.comparePanel.innerHTML = `
      <div class="panel-header">
        <h2>Side-by-Side Comparison</h2>
        <button class="btn small" id="btn-close-compare">Close ×</button>
      </div>
      <div class="table-scroll">
        <table class="compare-grid">
          <thead>
            <tr>
              <th>Metric</th>
              <th class="mono">Current: ${escapeHTML(A.summary.id)}</th>
              <th class="mono">Baseline: ${escapeHTML(B.summary.id)}</th>
              <th>Δ (Current − Baseline)</th>
            </tr>
          </thead>
          <tbody>${rowsHTML}</tbody>
        </table>
      </div>
    `;
    const closeBtn = document.getElementById("btn-close-compare");
    if (closeBtn) {
      closeBtn.addEventListener("click", () => {
        if (el.compareSelect) el.compareSelect.value = "";
        compareDetail = null;
        renderComparePanel();
      });
    }
  }

  function setActiveView(view) {
    activeView = view === "reference" ? "reference" : view === "cluster" ? "cluster" : "report";
    for (const b of el.viewTabs.querySelectorAll(".tab-btn")) {
      b.classList.toggle("active", b.dataset.view === activeView);
    }
    el.runView.classList.toggle("hidden", activeView !== "report");
    if (el.clusterView) el.clusterView.classList.toggle("hidden", activeView !== "cluster");
    el.refView.classList.toggle("hidden", activeView !== "reference");

    const url = new URL(window.location.href);
    if (activeView === "report") {
      url.searchParams.delete("view");
    } else {
      url.searchParams.set("view", activeView);
    }
    window.history.replaceState({}, "", url);

    if (activeView === "reference") {
      if (window.PrimordialReference) {
        const cfg = currentDetail && currentDetail.meta ? currentDetail.meta.config : null;
        window.PrimordialReference.render(cfg);
      }
    } else if (activeView === "cluster") {
      if (window.PrimordialClusterReport) {
        window.PrimordialClusterReport.load(false);
        setTimeout(() => window.PrimordialClusterReport.resize(), 40);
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
    migration_in:
      "Cross-device immigration: a band of organisms arrived from a peer environment, founding migrant lineage(s) carrying their device/environment history.",
    migration_out:
      "Cross-device emigration: a band of organisms dispersed to a peer environment, driven by local ecological hardship (hunger, food scarcity, climate chill).",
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
      case "migration_in":
        return `${det.imported ?? 0} arrived from ${det.source_device || "?"} (${det.source_environment || "?"})`;
      case "migration_out":
        return `${det.sent ?? 0} emigrated to ${det.target_device || "?"} (${det.target_environment || "?"}) · hardship ${(det.hardship || 0).toFixed(2)}`;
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
      el.trackDiet,
      el.trackWorld,
      el.trackWeather,
      el.trackDeaths,
      el.trackEvo,
      el.trackNicheTraits,
      el.trackOptics,
      el.trackColor,
      el.trackLineages,
      el.trackBrain,
      el.trackMemory,
    ];
    charts = containers.map((dom) => {
      const inst = window.echarts.init(dom, null, { renderer: "canvas" });
      inst.group = CHART_GROUP;
      attachLegendFilter(inst, dom);
      return inst;
    });
    window.echarts.connect(CHART_GROUP);
    charts[0].on("datazoom", handleChartZoomChanged);
    window.addEventListener("resize", () => {
      for (const ch of charts) ch.resize();
    });
    return true;
  }

  function handleChartZoomChanged() {
    if (isApplyingZoom || !currentDetail || !currentDetail.analysis) return;
    const baseRows = currentDetail.telemetry || [];
    if (baseRows.length < 2) return;
    const isDownsampled = (currentDetail.analysis.total_rows || 0) > baseRows.length;
    if (!isDownsampled) return;

    if (zoomFetchTimer) clearTimeout(zoomFetchTimer);
    zoomFetchTimer = setTimeout(() => {
      if (!charts[0] || !currentDetail) return;
      const opt = charts[0].getOption();
      const dz = opt && opt.dataZoom && opt.dataZoom[0];
      if (!dz) return;

      const curRows = activeRows();
      const curMin = curRows[0].tick;
      const curMax = curRows[curRows.length - 1].tick;
      const fullMin = baseRows[0].tick;
      const fullMax = baseRows[baseRows.length - 1].tick;
      const fullSpan = Math.max(1, fullMax - fullMin);

      let startVal = dz.startValue;
      let endVal = dz.endValue;
      if (startVal === undefined || endVal === undefined) {
        const sPct = (dz.start ?? 0) / 100;
        const ePct = (dz.end ?? 100) / 100;
        startVal = curMin + (curMax - curMin) * sPct;
        endVal = curMin + (curMax - curMin) * ePct;
      }
      const visSpan = Math.max(1, endVal - startVal);

      // If zoomed back out to nearly the full run, restore overview telemetry.
      if (zoomedRows && startVal <= fullMin + fullSpan * 0.02 && endVal >= fullMax - fullSpan * 0.02) {
        restoreFullOverview();
        return;
      }

      // Fetch full-resolution slice when zoomed below 45% of the full run span.
      if (visSpan < fullSpan * 0.45) {
        // Avoid redundant refetch if already holding a tight full-res slice covering [startVal, endVal].
        if (zoomedRows && zoomedRows.length < 2400 && zoomedRows[0].tick <= startVal && zoomedRows[zoomedRows.length - 1].tick >= endVal) {
          return;
        }
        const pad = Math.round(visSpan * 0.12);
        const fromTick = Math.max(0, Math.floor(startVal - pad));
        const toTick = Math.ceil(endVal + pad);
        fetchFullResWindow(fromTick, toTick, Math.floor(startVal), Math.ceil(endVal));
      }
    }, 260);
  }

  async function fetchFullResWindow(fromTick, toTick, viewStart, viewEnd) {
    if (!currentDetail) return;
    const seq = ++zoomFetchSeq;
    const runID = currentDetail.summary.id;
    try {
      const url = `/api/runs/detail?id=${encodeURIComponent(runID)}&max_points=2400&from_tick=${fromTick}&to_tick=${toTick}`;
      const slice = await fetchDeviceJSON(url);
      if (seq !== zoomFetchSeq || !currentDetail || currentDetail.summary.id !== runID) return;
      if (!slice.telemetry || slice.telemetry.length < 2) return;

      zoomedRows = slice.telemetry;
      if (el.zoomResBadge) {
        const dt = zoomedRows.length >= 2 ? Math.round((zoomedRows[zoomedRows.length - 1].tick - zoomedRows[0].tick) / (zoomedRows.length - 1)) : 200;
        el.zoomResBadge.textContent = `Full-res (~${fmtInt(dt)}t)`;
        el.zoomResBadge.classList.remove("hidden");
      }
      isApplyingZoom = true;
      renderECharts(currentDetail, zoomedRows);
      if (viewStart !== undefined && viewEnd !== undefined && viewEnd > viewStart) {
        for (const ch of charts) {
          const opt = ch.getOption();
          if (!opt || !opt.xAxis || opt.xAxis.length === 0) continue;
          ch.dispatchAction({ type: "dataZoom", startValue: viewStart, endValue: viewEnd });
        }
      }
      isApplyingZoom = false;
    } catch (err) {
      console.error("Failed to fetch full-res zoom window:", err);
    }
  }

  function restoreFullOverview() {
    if (!currentDetail) return;
    zoomedRows = null;
    zoomFetchSeq++;
    if (el.zoomResBadge) el.zoomResBadge.classList.add("hidden");
    isApplyingZoom = true;
    renderECharts(currentDetail);
    isApplyingZoom = false;
  }

  // Clicking a legend key isolates (filters to) that series; clicking the sole
  // active key again restores all series. Shift/Ctrl/Cmd+click toggles multiple.
  let lastLegendClick = { chart: null, multi: false };

  function attachLegendFilter(inst, dom) {
    const recordClick = (evt) => {
      lastLegendClick = {
        chart: inst,
        multi: Boolean(evt.shiftKey || evt.ctrlKey || evt.metaKey),
      };
    };
    dom.addEventListener("pointerdown", recordClick, true);
    dom.addEventListener("click", recordClick, true);

    inst.on("legendselectchanged", (params) => {
      const selected = params && params.selected;
      const name = params && params.name;
      if (!selected || !name) return;

      const names = Object.keys(selected);
      const preSelected = { ...selected, [name]: !selected[name] };

      // Ignore legend toggles forwarded from another chart via echarts.connect().
      if (lastLegendClick.chart !== inst) {
        inst.setOption({ legend: { selected: preSelected } });
        return;
      }

      if (names.length <= 1) {
        inst.setOption({ legend: { selected: { [name]: true } } });
        return;
      }

      if (lastLegendClick.multi) {
        if (!names.some((k) => selected[k])) {
          const allOn = {};
          for (const k of names) allOn[k] = true;
          inst.setOption({ legend: { selected: allOn } });
        }
        return;
      }

      const preOn = names.filter((k) => preSelected[k]);
      const wasSoleSelected = preOn.length === 1 && preOn[0] === name;
      const next = {};
      for (const k of names) {
        next[k] = wasSoleSelected ? true : k === name;
      }
      inst.setOption({ legend: { selected: next } });
    });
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

    // Keep seasonal background bands & event lines on a silent backdrop series
    // so filtering out series[0] via the legend never hides them.
    const legendData = series.map((s) => s.name);
    const plotSeries = series.slice();
    if (series.length > 0) {
      plotSeries.push({
        name: "__backdrop__",
        type: "line",
        data: [],
        silent: true,
        showSymbol: false,
        legendHoverLink: false,
        tooltip: { show: false },
        lineStyle: { opacity: 0 },
        itemStyle: { opacity: 0 },
        markArea: { silent: true, data: markAreas !== null ? markAreas : buildSeasonMarkAreas(rows) },
        markLine: { silent: true, symbol: "none", animation: false, data: buildEventMarkLines(events) },
      });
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
        data: legendData,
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
      series: plotSeries,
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

  function renderECharts(d, overrideRows = null) {
    if (!ensureCharts()) return;
    const rows = overrideRows || activeRows();
    const events = d.events || [];
    const rowByTick = buildRowLookup(rows);

    // 1. Population by Niche
    renderPopTrack(charts[0], rows, events, rowByTick);

    // 2. Continuous Diet Drift (Simplex Averages)
    const dietSeries = [
      lineSeries("Mean Herbivory %", rows.map((r) => [r.tick, Number(((r.diet_h || 0) * 100).toFixed(1))]), "#34d399", { width: 1.9 }),
      lineSeries("Mean Carrion %", rows.map((r) => [r.tick, Number(((r.diet_c || 0) * 100).toFixed(1))]), "#f59e0b", { width: 1.8 }),
      lineSeries("Mean Carnivory %", rows.map((r) => [r.tick, Number(((r.diet_p || 0) * 100).toFixed(1))]), "#ec4899", { width: 1.8 }),
    ];
    dietSeries[1].markLine = {
      silent: true,
      symbol: "none",
      animation: false,
      data: [{ yAxis: 55, lineStyle: { color: "rgba(148, 163, 184, 0.40)", type: "dashed", width: 1 }, label: { show: false } }],
    };
    charts[1].setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [makeYAxis({ min: 0, max: 100, formatter: (v) => `${v}%` })],
        series: dietSeries,
        tooltipFmt: (_name, val) => `${Number(val).toFixed(1)}%`,
      }),
      true
    );

    // 3. World Resources & Oasis Fertility
    renderWorldTrack(charts[2], rows, events, rowByTick);

    // 4. Weather & Climate (stochastic Rain/Drought bands + Effective Regrowth + Ambient Temperature)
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
    charts[3].setOption(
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

    // 5. Births & Deaths per Sample Window (stacked death bars + births + cannibalism line)
    const barSeries = (name, data, color) => ({
      name,
      type: "bar",
      stack: "deaths",
      data,
      barMaxWidth: 10,
      itemStyle: { color },
    });
    const hasPredBreakdown = rows.some((r) => (r.deaths_pred_h || 0) + (r.deaths_pred_p || 0) + (r.deaths_pred_s || 0) + (r.deaths_pred_o || 0) > 0);
    const deathSeries = [
      barSeries("Starvation", rows.map((r) => [r.tick, r.deaths_starve || 0]), "#f59e0b"),
      barSeries("Predation", rows.map((r) => [r.tick, r.deaths_predation || 0]), "#ec4899"),
      barSeries("Hazards", rows.map((r) => [r.tick, r.deaths_danger || 0]), "#f85149"),
      barSeries("Illness", rows.map((r) => [r.tick, r.deaths_illness || 0]), "#a3e635"),
      barSeries("Old Age", rows.map((r) => [r.tick, r.deaths_old_age || 0]), "#a78bfa"),
      lineSeries("Births", rows.map((r) => [r.tick, r.births || 0]), "#34d399", { width: 1.7, dash: true }),
    ];
    if (hasPredBreakdown) {
      deathSeries.push(lineSeries("Cannibalism (P→P)", rows.map((r) => [r.tick, r.deaths_pred_p || 0]), "#38bdf8", { width: 1.6, dash: true }));
    }
    charts[4].setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [makeYAxis({})],
        series: deathSeries,
        tooltipFmt: (name, val, r) => {
          if (name === "Predation" && r && hasPredBreakdown && (r.deaths_predation || 0) > 0) {
            return `${fmtInt(val)} (H:${fmtInt(r.deaths_pred_h || 0)} P:${fmtInt(r.deaths_pred_p || 0)} S:${fmtInt(r.deaths_pred_s || 0)} O:${fmtInt(r.deaths_pred_o || 0)})`;
          }
          return fmtInt(val);
        },
      }),
      true
    );

    // 6. Behaviour, Cover, Speed, Clustering & Swarming (with Body Size & Vision in tooltip)
    charts[5].setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [
          makeYAxis({
            max: (v) => Math.min(100, Math.max(20, Math.ceil((v.max * 1.15) / 5) * 5)),
            formatter: (v) => `${v}%`,
          }),
          makeYAxis({ color: "#f59e0b", splitLine: false, formatter: (v) => Number(v).toFixed(1) }),
        ],
        series: [
          lineSeries("% In Cover", rows.map((r) => [r.tick, r.pop > 0 ? Number(((r.in_cover / r.pop) * 100).toFixed(1)) : 0]), "#38bdf8", { width: 1.8, area: "rgba(56, 189, 248, 0.14)" }),
          lineSeries("Cluster Warmth %", rows.map((r) => [r.tick, Number(((r.avg_huddle_warmth || 0) * 100).toFixed(1))]), "#f43f5e", { width: 1.8 }),
          lineSeries("Avg Armor %", rows.map((r) => [r.tick, Number(((r.avg_armor || 0) * 100).toFixed(1))]), "#cbd5e1", { width: 1.5, dash: true }),
          lineSeries("Avg Speed", rows.map((r) => [r.tick, Number((r.avg_speed || 0).toFixed(2))]), "#c084fc", { yAxisIndex: 1, width: 1.7 }),
          lineSeries("Avg Body Size", rows.map((r) => [r.tick, Number((r.avg_body_size || 1).toFixed(2))]), "#34d399", { yAxisIndex: 1, width: 1.5, dash: true }),
          lineSeries("Swarm Index", rows.map((r) => [r.tick, Number((r.cluster_index || 1).toFixed(2))]), "#f59e0b", { yAxisIndex: 1, width: 1.7 }),
        ],
        tooltipFmt: (name, val, r) => {
          if (name === "% In Cover") return `${Number(val).toFixed(1)}% (${fmtInt(r ? r.in_cover : 0)})`;
          if (name === "Cluster Warmth %") return `+${Number(val).toFixed(1)}% chill saved`;
          if (name === "Avg Armor %") return `${Number(val).toFixed(1)}% carapace`;
          if (name === "Avg Speed") return `${Number(val).toFixed(2)} u/t`;
          if (name === "Avg Body Size") {
            const aim = r && r.avg_eye_angle_deg ? ` @ ±${Math.round(r.avg_eye_angle_deg)}°` : "";
            return `${Number(val).toFixed(2)}× (FOV ${Math.round((r && r.avg_vision_deg) || 0)}°${aim})`;
          }
          return `${Number(val).toFixed(2)}×`;
        },
      }),
      true
    );

    // 7. Arms Race & Per-Niche Trait Divergence
    renderNicheTraitsTrack(charts[6], rows, events, rowByTick);

    // 8. Optics Evolution (Vision Cone, Eye Spread & Blind Spot)
    renderOpticsTrack(charts[7], rows, events, rowByTick);

    // 9. Body Colour Evolution by Niche (true-colour synchronized ribbons vs. seasonal ground)
    renderColorEvolutionTrack(charts[8], d, rows, events, rowByTick);

    // 10. Lineage Diversity, Speciation & Lifespan
    renderLineagesTrack(charts[9], rows, events, rowByTick);

    // 11. Brain Complexity
    charts[10].setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [
          makeYAxis({}),
          makeYAxis({ color: "#a78bfa", splitLine: false }),
        ],
        series: [
          lineSeries("Avg Hidden Neurons", rows.map((r) => [r.tick, Number((r.avg_hidden || 0).toFixed(2))]), "#34d399", { width: 2.0 }),
          lineSeries("Max Hidden Neurons", rows.map((r) => [r.tick, r.max_hidden || 0]), "#f59e0b", { width: 1.4, dash: true }),
          lineSeries("Avg Connections", rows.map((r) => [r.tick, Number((r.avg_conns || 0).toFixed(1))]), "#a78bfa", { yAxisIndex: 1, width: 1.7 }),
        ],
        tooltipFmt: (name, val) => (name === "Max Hidden Neurons" ? fmtInt(val) : Number(val).toFixed(2)),
      }),
      true
    );

    // 12. Memory & Lifetime Plasticity
    renderMemoryTrack(charts[11], rows, events, rowByTick);

    applyDragMode();
  }

  function renderPopTrack(chart, rows, events, rowByTick) {
    const logVal = (v) => (popScale === "log" ? Math.max(1, v || 0) : (v || 0));
    chart.setOption(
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
  }

  function renderWorldTrack(chart, rows, events, rowByTick) {
    const isLog = worldScale === "log";
    const lv = (v) => (isLog ? Math.max(1, v || 0) : (v || 0));
    chart.setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [
          makeYAxis({ log: isLog }),
          makeYAxis({ max: 100, color: "#38bdf8", splitLine: false, formatter: (v) => `${v}%` }),
        ],
        series: [
          lineSeries("Plants", rows.map((r) => [r.tick, lv(r.food)]), "#4ade80", { width: 1.8 }),
          lineSeries("Corpses", rows.map((r) => [r.tick, lv(r.corpses)]), "#facc15", { width: 1.5 }),
          lineSeries("Oasis Fertility", rows.map((r) => [r.tick, Number(((r.avg_oasis_fertility || 0) * 100).toFixed(1))]), "#38bdf8", { yAxisIndex: 1, width: 1.4, dash: true }),
        ],
        tooltipFmt: (name, val, r) => {
          if (name === "Oasis Fertility") return `${Number(val).toFixed(1)}%`;
          if (r && name === "Plants") return fmtInt(r.food || 0);
          if (r && name === "Corpses") return fmtInt(r.corpses || 0);
          return fmtInt(val);
        },
      }),
      true
    );
  }

  function renderLineagesTrack(chart, rows, events, rowByTick) {
    const isLog = lineageScale === "log";
    const lv = (v) => (isLog ? Math.max(1, v || 0) : (v || 0));
    const hasOriginSplit = rows.some((r) => (r.seed_lineages || 0) > 0 || (r.forked_lineages || 0) > 0);
    const lineageSeries = hasOriginSplit
      ? [
          lineSeries("Starter Lineages", rows.map((r) => [r.tick, lv(r.seed_lineages)]), "#38bdf8", { width: 1.8 }),
          lineSeries("Forked Lineages", rows.map((r) => [r.tick, lv(r.forked_lineages)]), "#facc15", { width: 1.8 }),
          lineSeries("Total Lineages", rows.map((r) => [r.tick, lv(r.lineages)]), "rgba(226, 232, 240, 0.55)", { width: 1.2, dash: true }),
          lineSeries("Avg Age", rows.map((r) => [r.tick, Math.round(r.avg_age || 0)]), "#c084fc", { yAxisIndex: 1, width: 1.8 }),
          lineSeries("Oldest Age", rows.map((r) => [r.tick, r.oldest_age || 0]), "#fb923c", { yAxisIndex: 1, width: 1.4, dash: true }),
        ]
      : [
          lineSeries("Total Lineages", rows.map((r) => [r.tick, lv(r.lineages)]), "#38bdf8", { width: 1.9 }),
          lineSeries("Avg Age", rows.map((r) => [r.tick, Math.round(r.avg_age || 0)]), "#c084fc", { yAxisIndex: 1, width: 1.8 }),
          lineSeries("Oldest Age", rows.map((r) => [r.tick, r.oldest_age || 0]), "#fb923c", { yAxisIndex: 1, width: 1.4, dash: true }),
        ];
    chart.setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [
          makeYAxis({ log: isLog }),
          makeYAxis({ color: "#c084fc", splitLine: false, formatter: (v) => (v >= 1000 ? `${(v / 1000).toFixed(0)}k` : `${v}`) }),
        ],
        series: lineageSeries,
        tooltipFmt: (name, val, r) => {
          if (name === "Avg Age" || name === "Oldest Age") {
            const genSuffix = name === "Oldest Age" && r ? ` (max gen ${fmtInt(r.max_gen)})` : "";
            return `${fmtInt(val)}t${genSuffix}`;
          }
          if (r) {
            if (name === "Starter Lineages") return fmtInt(r.seed_lineages || 0);
            if (name === "Forked Lineages") return fmtInt(r.forked_lineages || 0);
            if (name === "Total Lineages") return fmtInt(r.lineages || 0);
          }
          return fmtInt(val);
        },
      }),
      true
    );
  }

  function renderNicheTraitsTrack(chart, rows, events, rowByTick) {
    const metricDefs = {
      metabolism: {
        label: "Metabolism",
        scale: 1,
        digits: 4,
        fmt: (v) => Number(v).toFixed(4),
        axisFmt: (v) => Number(v).toFixed(2),
        overall: (r) => r.avg_metabolism || 0,
        nicheField: "metabolism",
        allowLog: true,
        logMin: 0.01,
      },
      body_size: {
        label: "Body Size",
        scale: 1,
        digits: 2,
        fmt: (v) => `${Number(v).toFixed(2)}×`,
        axisFmt: (v) => `${Number(v).toFixed(1)}×`,
        overall: (r) => r.avg_body_size || 1,
        nicheField: "body_size",
        allowLog: true,
        logMin: 0.25,
      },
      armor: {
        label: "Armor %",
        scale: 100,
        digits: 1,
        fmt: (v) => `${Number(v).toFixed(1)}%`,
        axisFmt: (v) => `${v}%`,
        overall: (r) => (r.avg_armor || 0) * 100,
        nicheField: "armor",
        maxPct: true,
      },
      jaw_power: {
        label: "Jaw Power %",
        scale: 100,
        digits: 1,
        fmt: (v) => `${Number(v).toFixed(1)}%`,
        axisFmt: (v) => `${v}%`,
        overall: (r) => (r.avg_jaw_power || 0) * 100,
        nicheField: "jaw_power",
        maxPct: true,
      },
      insulation: {
        label: "Insulation %",
        scale: 100,
        digits: 1,
        fmt: (v) => `${Number(v).toFixed(1)}%`,
        axisFmt: (v) => `${v}%`,
        overall: (r) => (r.avg_insulation || 0) * 100,
        nicheField: "insulation",
        maxPct: true,
      },
      smell_gain: {
        label: "Smell Sensitivity",
        scale: 1,
        digits: 2,
        fmt: (v) => `${Number(v).toFixed(2)}×`,
        axisFmt: (v) => `${Number(v).toFixed(1)}×`,
        overall: (r) => r.avg_smell_gain || 0,
        nicheField: "smell_gain",
      },
      hidden: {
        label: "Hidden Neurons",
        scale: 1,
        digits: 2,
        fmt: (v) => Number(v).toFixed(2),
        axisFmt: (v) => Number(v).toFixed(1),
        overall: (r) => r.avg_hidden || 0,
        nicheField: "hidden",
      },
      recurrent: {
        label: "Recurrent Synapses",
        scale: 1,
        digits: 2,
        fmt: (v) => Number(v).toFixed(2),
        axisFmt: (v) => Number(v).toFixed(1),
        overall: (r) => r.avg_recurrent || 0,
        nicheField: "recurrent",
      },
      plastic_delta: {
        label: "Lifetime Learning Δ",
        scale: 1,
        digits: 4,
        fmt: (v) => Number(v).toFixed(4),
        axisFmt: (v) => Number(v).toFixed(3),
        overall: (r) => r.avg_plastic_delta || 0,
        nicheField: "plastic_delta",
        allowLog: true,
        logMin: 0.0005,
      },
      learning_rate: {
        label: "Learning Rate",
        scale: 1,
        digits: 4,
        fmt: (v) => Number(v).toFixed(4),
        axisFmt: (v) => Number(v).toFixed(3),
        overall: (r) => r.avg_learning_rate || 0,
        nicheField: "learning_rate",
        allowLog: true,
        logMin: 0.0001,
      },
      age: {
        label: "Avg Age",
        scale: 1,
        digits: 0,
        fmt: (v) => `${fmtInt(Math.round(v))}t`,
        axisFmt: (v) => (v >= 1000 ? `${(v / 1000).toFixed(0)}k` : `${v}`),
        overall: (r) => r.avg_age || 0,
        nicheField: "age",
        allowLog: true,
        logMin: 10,
      },
      speed: {
        label: "Avg Speed",
        scale: 1,
        digits: 2,
        fmt: (v) => `${Number(v).toFixed(2)} u/t`,
        axisFmt: (v) => Number(v).toFixed(1),
        overall: (r) => r.avg_speed || 0,
        nicheField: "speed",
      },
      cover_share: {
        label: "% In Cover",
        scale: 100,
        digits: 1,
        fmt: (v) => `${Number(v).toFixed(1)}%`,
        axisFmt: (v) => `${v}%`,
        overall: (r) => (r.pop > 0 ? (r.in_cover / r.pop) * 100 : 0),
        nicheField: "cover_share",
        maxPct: true,
      },
    };
    const def = metricDefs[nicheTraitMetric] || metricDefs.metabolism;
    const useLog = Boolean(def.allowLog) && nicheScale === "log";
    if (el.nicheScaleTabs) {
      el.nicheScaleTabs.classList.toggle("hidden", !def.allowLog);
    }
    const fmtVal = (v) => {
      if (v === null || v === undefined) return null;
      const scaled = v * def.scale;
      if (useLog) return scaled > 0 ? Number(Math.max(def.logMin || 0.001, scaled).toFixed(def.digits)) : null;
      return Number(scaled.toFixed(def.digits));
    };
    const nicheDefs = [
      { key: "herbivore", name: "Herbivore", color: "#34d399", count: (r) => r.herbivores || 0, width: 2.0 },
      { key: "predator", name: "Predator", color: "#ec4899", count: (r) => r.predators || 0, width: 2.0 },
      { key: "scavenger", name: "Scavenger", color: "#f59e0b", count: (r) => r.scavengers || 0, width: 1.7 },
      { key: "omnivore", name: "Omnivore", color: "#a78bfa", count: (r) => r.omnivores || 0, width: 1.5 },
    ];

    const series = [];
    for (const nd of nicheDefs) {
      let hasData = false;
      const pts = rows.map((r) => {
        const st = r.niche_traits && r.niche_traits[nd.key];
        const raw = st ? st[def.nicheField] : undefined;
        if (nd.count(r) > 0 && st && raw !== undefined) {
          const val = fmtVal(raw);
          if (val !== null) hasData = true;
          return [r.tick, val];
        }
        return [r.tick, null];
      });
      if (hasData) {
        series.push(lineSeries(nd.name, pts, nd.color, { width: nd.width }));
      }
    }
    series.push(
      lineSeries(
        "Overall Mean",
        rows.map((r) => {
          if (r.pop <= 0) return [r.tick, null];
          const raw = def.overall(r);
          if (useLog) return [r.tick, raw > 0 ? Number(Math.max(def.logMin || 0.001, raw).toFixed(def.digits)) : null];
          return [r.tick, Number(raw.toFixed(def.digits))];
        }),
        "rgba(226, 232, 240, 0.55)",
        { width: 1.3, dash: true }
      )
    );

    const yAxisOpts = { formatter: def.axisFmt, log: useLog };
    if (useLog) {
      yAxisOpts.min = def.logMin || 0.01;
      yAxisOpts.scale = true;
    } else if (def.maxPct) {
      yAxisOpts.max = (v) => Math.min(100, Math.max(20, Math.ceil((v.max * 1.15) / 5) * 5));
    }
    chart.setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [makeYAxis(yAxisOpts)],
        series,
        tooltipFmt: (_name, val) => (val === null || val === undefined ? "—" : def.fmt(val)),
      }),
      true
    );
  }

  function renderOpticsTrack(chart, rows, events, rowByTick) {
    const hasNicheOptics = rows.some((r) => r.niche_traits && Object.keys(r.niche_traits).length > 0);
    const useNiche = opticsMode === "niche" && hasNicheOptics;

    let series;
    if (useNiche) {
      series = [];
      const niches = [
        { key: "herbivore", label: "Herb", color: "#34d399", count: (r) => r.herbivores || 0 },
        { key: "predator", label: "Pred", color: "#ec4899", count: (r) => r.predators || 0 },
        { key: "scavenger", label: "Scav", color: "#f59e0b", count: (r) => r.scavengers || 0 },
        { key: "omnivore", label: "Omni", color: "#a78bfa", count: (r) => r.omnivores || 0 },
      ];
      for (const n of niches) {
        let hasAny = false;
        const conePts = rows.map((r) => {
          const st = r.niche_traits && r.niche_traits[n.key];
          if (n.count(r) > 0 && st && st.vision_deg !== undefined) {
            hasAny = true;
            return [r.tick, Number(st.vision_deg.toFixed(1))];
          }
          return [r.tick, null];
        });
        const aimPts = rows.map((r) => {
          const st = r.niche_traits && r.niche_traits[n.key];
          if (n.count(r) > 0 && st && st.eye_angle_deg !== undefined) {
            return [r.tick, Number(st.eye_angle_deg.toFixed(1))];
          }
          return [r.tick, null];
        });
        if (hasAny) {
          series.push(lineSeries(`${n.label} Cone`, conePts, n.color, { width: 1.9 }));
          series.push(lineSeries(`${n.label} Eye ±°`, aimPts, n.color, { width: 1.3, dash: true }));
        }
      }
    } else {
      series = [
        lineSeries("Vision Cone (°/eye)", rows.map((r) => [r.tick, Number((r.avg_vision_deg || 0).toFixed(1))]), "#38bdf8", { width: 1.9 }),
        lineSeries("Eye Placement (±°)", rows.map((r) => [r.tick, Number((r.avg_eye_angle_deg || 0).toFixed(1))]), "#f59e0b", { width: 1.8 }),
        lineSeries("Frontal Blind Spot (°)", rows.map((r) => [r.tick, Number((r.avg_blind_spot_deg || 0).toFixed(1))]), "#fb7185", { width: 1.5, dash: true }),
      ];
    }

    chart.setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [makeYAxis({ min: 0, max: 145, formatter: (v) => `${v}°` })],
        series,
        tooltipFmt: (name, val) => {
          if (val === null || val === undefined) return "—";
          if (name.includes("±°") || name.includes("Placement")) return `±${Number(val).toFixed(1)}°`;
          return `${Number(val).toFixed(1)}°`;
        },
      }),
      true
    );
  }

  function renderMemoryTrack(chart, rows, events, rowByTick) {
    const hasNicheMemory = rows.some(
      (r) =>
        r.niche_traits &&
        Object.values(r.niche_traits).some(
          (st) => st && (st.recurrent !== undefined || st.plastic_delta !== undefined || st.learning_rate !== undefined)
        )
    );
    const useNiche = memoryMode === "niche" && hasNicheMemory;

    if (useNiche) {
      const niches = [
        { key: "herbivore", label: "Herb", color: "#34d399", count: (r) => r.herbivores || 0 },
        { key: "predator", label: "Pred", color: "#ec4899", count: (r) => r.predators || 0 },
        { key: "scavenger", label: "Scav", color: "#f59e0b", count: (r) => r.scavengers || 0 },
        { key: "omnivore", label: "Omni", color: "#a78bfa", count: (r) => r.omnivores || 0 },
      ];
      const series = [];
      for (const n of niches) {
        let hasAny = false;
        const recPts = rows.map((r) => {
          const st = r.niche_traits && r.niche_traits[n.key];
          if (n.count(r) > 0 && st && st.recurrent !== undefined) {
            hasAny = true;
            return [r.tick, Number(st.recurrent.toFixed(2))];
          }
          return [r.tick, null];
        });
        const plastPts = rows.map((r) => {
          const st = r.niche_traits && r.niche_traits[n.key];
          if (n.count(r) > 0 && st && st.plastic_delta !== undefined) {
            hasAny = true;
            return [r.tick, Number(st.plastic_delta.toFixed(4))];
          }
          return [r.tick, null];
        });
        if (hasAny) {
          series.push(lineSeries(`${n.label} Recurrent`, recPts, n.color, { width: 1.9 }));
          series.push(lineSeries(`${n.label} Plastic Δ`, plastPts, n.color, { yAxisIndex: 1, width: 1.4, dash: true }));
        }
      }
      const keyByLabel = { Herb: "herbivore", Pred: "predator", Scav: "scavenger", Omni: "omnivore" };
      chart.setOption(
        baseTrackOption(rows, events, rowByTick, {
          yAxes: [
            makeYAxis({ formatter: (v) => Number(v).toFixed(1) }),
            makeYAxis({ color: "#facc15", splitLine: false, formatter: (v) => Number(v).toFixed(3) }),
          ],
          series,
          tooltipFmt: (name, val, r) => {
            if (val === null || val === undefined) return "—";
            if (name.includes("Plastic Δ")) {
              const label = name.split(" ")[0];
              const st = r && r.niche_traits && r.niche_traits[keyByLabel[label]];
              const lrNote = st && st.learning_rate !== undefined ? ` (LR ${Number(st.learning_rate).toFixed(4)})` : "";
              return `${Number(val).toFixed(4)}${lrNote}`;
            }
            return `${Number(val).toFixed(2)}↻`;
          },
        }),
        true
      );
      return;
    }

    chart.setOption(
      baseTrackOption(rows, events, rowByTick, {
        yAxes: [
          makeYAxis({}),
          makeYAxis({ max: 100, color: "#34d399", splitLine: false, formatter: (v) => `${v}%` }),
        ],
        series: [
          lineSeries("Avg Recurrent Synapses", rows.map((r) => [r.tick, Number((r.avg_recurrent || 0).toFixed(2))]), "#22d3ee", { width: 2.0 }),
          lineSeries("Lifetime Learning Δ", rows.map((r) => [r.tick, Number((r.avg_plastic_delta || 0).toFixed(3))]), "#facc15", { width: 1.8 }),
          lineSeries("% Recurrent Brains", rows.map((r) => [r.tick, Number(((r.recurrent_share || 0) * 100).toFixed(1))]), "#34d399", { yAxisIndex: 1, width: 1.6 }),
          lineSeries("Learning Rate (×100)", rows.map((r) => [r.tick, Number(((r.avg_learning_rate || 0) * 100).toFixed(2))]), "#f472b6", { width: 1.4, dash: true }),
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
  }

  function currentZoomWindow() {
    if (charts.length === 0) return null;
    const opt = charts[0].getOption();
    if (!opt || !opt.dataZoom || opt.dataZoom.length === 0) return null;
    const dz = opt.dataZoom[0];
    if (dz.startValue !== undefined && dz.endValue !== undefined) {
      return { startValue: dz.startValue, endValue: dz.endValue };
    }
    return { start: dz.start ?? 0, end: dz.end ?? 100 };
  }

  function restoreZoomOnChart(ch, win) {
    if (!ch || !win) return;
    ch.dispatchAction({ type: "dataZoom", ...win });
  }

  function groundColorAtTick(tick, seasonCycle) {
    const cycle = seasonCycle > 0 ? seasonCycle : 32000;
    const phase = (tick % cycle) / cycle;
    const wave = Math.sin((phase - 0.125) * 2 * Math.PI);
    const winterFrac = Math.max(0, Math.min(1, (1 - wave) * 0.5));
    return [
      0.48 + winterFrac * (0.62 - 0.48),
      0.33 + winterFrac * (0.67 - 0.33),
      0.20 + winterFrac * (0.74 - 0.20),
    ];
  }

  function rgbCss(r, g, b) {
    return `rgb(${Math.round(Math.max(0, Math.min(1, r)) * 255)}, ${Math.round(Math.max(0, Math.min(1, g)) * 255)}, ${Math.round(Math.max(0, Math.min(1, b)) * 255)})`;
  }

  function describeRgbName(r, g, b) {
    const maxC = Math.max(r, g, b);
    const minC = Math.min(r, g, b);
    const sat = maxC - minC;
    const lum = 0.299 * r + 0.587 * g + 0.114 * b;
    if (sat < 0.13) {
      if (lum < 0.22) return "dark charcoal";
      if (lum < 0.44) return "slate gray";
      if (lum < 0.72) return "pale stone";
      return "frost white";
    }
    const prefix = lum < 0.30 ? "dark " : lum > 0.72 ? "pale " : "";
    if (g >= r + 0.12 && g >= b + 0.10) {
      if (r > b + 0.10) return `${prefix}olive green`;
      if (b > r + 0.10) return `${prefix}teal green`;
      return `${prefix}foliage green`;
    }
    if (r >= g + 0.12 && r >= b + 0.12) {
      if (g > b + 0.12) return `${prefix}warm amber`;
      if (b > g + 0.12) return `${prefix}magenta-crimson`;
      return `${prefix}crimson red`;
    }
    if (b >= r + 0.10 && b >= g + 0.10) {
      if (g > r + 0.10) return `${prefix}frosty cyan`;
      if (r > g + 0.10) return `${prefix}violet-blue`;
      return `${prefix}cool blue`;
    }
    if (r > b + 0.12 && g > b + 0.12) return lum < 0.52 ? `${prefix}earthy tan` : `${prefix}warm ochre`;
    if (r > g + 0.10 && b > g + 0.10) return `${prefix}magenta`;
    return `${prefix}cyan-teal`;
  }

  function renderColorEvolutionTrack(chart, d, rows, events, rowByTick) {
    const hasColor = rows.some((r) => {
      const nt = r.niche_traits;
      if (!nt) return false;
      return Object.values(nt).some((s) => s && (s.color_r > 0 || s.color_g > 0 || s.color_b > 0));
    });

    if (el.trackColorBlock) {
      el.trackColorBlock.classList.toggle("hidden", !hasColor);
    }
    if (!hasColor) {
      chart.clear();
      return;
    }

    const seasonCycle = (d.meta && d.meta.config && d.meta.config.world && d.meta.config.world.season_cycle_ticks) || 32000;
    const lanes = [
      { key: "ground", label: "Ground" },
      { key: "omnivore", label: "Omnivore" },
      { key: "scavenger", label: "Scavenger" },
      { key: "predator", label: "Predator" },
      { key: "herbivore", label: "Herbivore" },
    ];
    const nicheKeys = ["herbivore", "predator", "scavenger", "omnivore"];
    const nicheCounts = (r, k) => ({
      herbivore: r.herbivores || 0,
      predator: r.predators || 0,
      scavenger: r.scavengers || 0,
      omnivore: r.omnivores || 0,
    }[k] || 0);

    // Build start -> latest colour summary badges in header.
    if (el.colorTrackSummary) {
      const chips = [];
      for (const k of nicheKeys) {
        let firstC = null;
        let lastC = null;
        for (const r of rows) {
          const st = r.niche_traits && r.niche_traits[k];
          if (st && nicheCounts(r, k) > 0 && (st.color_r > 0 || st.color_g > 0 || st.color_b > 0)) {
            if (!firstC) firstC = [st.color_r, st.color_g, st.color_b];
            lastC = [st.color_r, st.color_g, st.color_b];
          }
        }
        if (firstC && lastC) {
          const lbl = k.charAt(0).toUpperCase() + k.slice(1);
          chips.push(
            `<span class="color-evo-chip">` +
            `<span class="niche-dot ${k}"></span>${lbl} ` +
            `<i class="color-evo-swatch" style="background:${rgbCss(...firstC)}" title="Start: ${describeRgbName(...firstC)}"></i>` +
            `<span class="arrow">→</span>` +
            `<i class="color-evo-swatch" style="background:${rgbCss(...lastC)}" title="Latest: ${describeRgbName(...lastC)}"></i>` +
            `</span>`
          );
        }
      }
      el.colorTrackSummary.innerHTML = chips.join("");
    }

    // Build tile intervals [tStart, tEnd, laneIdx, r, g, b] for the custom ribbon series.
    const tiles = [];
    for (let i = 0; i < rows.length; i++) {
      const r = rows[i];
      const t0 = r.tick;
      const t1 = i + 1 < rows.length
        ? rows[i + 1].tick
        : (i > 0 ? t0 + Math.max(200, t0 - rows[i - 1].tick) : t0 + 200);
      const [gr, gg, gb] = groundColorAtTick(t0, seasonCycle);
      tiles.push([t0, t1, 0, gr, gg, gb]);

      const nt = r.niche_traits || {};
      for (let li = 1; li < lanes.length; li++) {
        const k = lanes[li].key;
        const st = nt[k];
        if (st && nicheCounts(r, k) > 0 && (st.color_r > 0 || st.color_g > 0 || st.color_b > 0)) {
          tiles.push([t0, t1, li, st.color_r, st.color_g, st.color_b]);
        }
      }
    }

    const minT = rows.length > 0 ? rows[0].tick : 0;
    const maxT = rows.length > 0 ? Math.max(rows[rows.length - 1].tick, minT + 1) : 1;

    chart.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 72, right: 18, top: 14, bottom: 24 },
      toolbox: {
        show: true,
        right: 12,
        top: 0,
        itemSize: 12,
        feature: {
          dataZoom: { yAxisIndex: "none", title: { zoom: "Drag zoom", back: "Undo zoom" } },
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
          lineStyle: { color: "rgba(226, 232, 240, 0.65)", width: 1 },
        },
        formatter: (params) => {
          if (!params || params.length === 0) return "";
          const tick = params[0].value[0];
          const r = rowByTick.get(tick);
          if (!r) return `<strong>t=${fmtInt(tick)}</strong>`;
          const header = `<strong>t=${fmtInt(tick)}</strong> · D${r.day} ${r.is_night ? "Night" : "Day"} · ${escapeHTML(r.season)}`;
          const [gr, gg, gb] = groundColorAtTick(tick, seasonCycle);
          const sw = (cr, cg, cb) =>
            `<i style="display:inline-block;width:24px;height:11px;border-radius:3px;border:1px solid rgba(255,255,255,0.45);background:${rgbCss(cr, cg, cb)};vertical-align:-1px;margin-right:6px;"></i>`;
          const lines = [
            `<div style="display:flex;justify-content:space-between;gap:14px;align-items:center">` +
            `<span>Ground</span><span>${sw(gr, gg, gb)}<span style="color:#cbd5e1">${describeRgbName(gr, gg, gb)}</span></span></div>`,
          ];
          const nt = r.niche_traits || {};
          for (const k of nicheKeys) {
            const st = nt[k];
            const cnt = nicheCounts(r, k);
            if (!st || cnt <= 0 || (st.color_r === 0 && st.color_g === 0 && st.color_b === 0)) continue;
            const lbl = k.charAt(0).toUpperCase() + k.slice(1);
            lines.push(
              `<div style="display:flex;justify-content:space-between;gap:14px;align-items:center">` +
              `<span>${lbl} <span style="color:#94a3b8">(${fmtInt(cnt)})</span></span>` +
              `<span>${sw(st.color_r, st.color_g, st.color_b)}<strong>${describeRgbName(st.color_r, st.color_g, st.color_b)}</strong></span></div>`
            );
          }
          return `<div style="font-size:12px;line-height:1.55">` +
            `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1">${header}</div>` +
            lines.join("") +
            `</div>`;
        },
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
      yAxis: {
        type: "category",
        data: lanes.map((l) => l.label),
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: { color: "#9fb0c7", fontSize: 11 },
        splitLine: { show: true, lineStyle: { color: "rgba(148, 163, 184, 0.08)" } },
      },
      dataZoom: [
        {
          type: "inside",
          xAxisIndex: 0,
          filterMode: "weakFilter",
          zoomOnMouseWheel: true,
          moveOnMouseMove: dragMode === "pan",
          moveOnMouseWheel: false,
        },
      ],
      series: [
        // Invisible anchor series at every sample tick so synchronized axis tooltips snap cleanly to every tick.
        {
          name: "TickAnchor",
          type: "line",
          data: rows.map((r) => [r.tick, "Ground"]),
          symbol: "none",
          lineStyle: { opacity: 0 },
          silent: true,
          markLine: { silent: true, symbol: "none", animation: false, data: buildEventMarkLines(events) },
        },
        {
          name: "BodyColour",
          type: "custom",
          silent: true,
          progressive: 0,
          renderItem: (params, api) => {
            const lane = api.value(2);
            const start = api.coord([api.value(0), lane]);
            const end = api.coord([api.value(1), lane]);
            const bandH = api.size([0, 1])[1] * 0.68;
            const rect = window.echarts.graphic.clipRectByRect(
              {
                x: start[0],
                y: start[1] - bandH * 0.5,
                width: Math.max(1.2, end[0] - start[0] + 0.6),
                height: bandH,
              },
              {
                x: params.coordSys.x,
                y: params.coordSys.y,
                width: params.coordSys.width,
                height: params.coordSys.height,
              }
            );
            if (!rect) return null;
            return {
              type: "rect",
              shape: rect,
              style: { fill: rgbCss(api.value(3), api.value(4), api.value(5)) },
            };
          },
          encode: { x: [0, 1], y: 2 },
          data: tiles,
        },
      ],
    }, true);
  }

  function applyDragMode() {
    for (const ch of charts) {
      const opt = ch.getOption();
      if (!opt || !opt.xAxis || opt.xAxis.length === 0) continue;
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
    if (zoomedRows) {
      restoreFullOverview();
      return;
    }
    isApplyingZoom = true;
    for (const ch of charts) {
      const opt = ch.getOption();
      if (!opt || !opt.xAxis || opt.xAxis.length === 0) continue;
      ch.dispatchAction({ type: "dataZoom", start: 0, end: 100 });
    }
    isApplyingZoom = false;
  }

  function zoomToTickRange(startValue, endValue) {
    if (!currentDetail || !currentDetail.telemetry || currentDetail.telemetry.length < 2) return;
    const baseRows = currentDetail.telemetry;
    const minT = baseRows[0].tick;
    const maxT = baseRows[baseRows.length - 1].tick;
    const s = Math.max(minT, startValue);
    const e = Math.min(maxT, Math.max(s + 200, endValue));
    const isDownsampled = (currentDetail.analysis.total_rows || 0) > baseRows.length;
    if (isDownsampled && (e - s) < (maxT - minT) * 0.45) {
      const pad = Math.round((e - s) * 0.08);
      fetchFullResWindow(Math.max(0, Math.floor(s - pad)), Math.ceil(e + pad), s, e);
      return;
    }
    if (zoomedRows) {
      restoreFullOverview();
    }
    isApplyingZoom = true;
    for (const ch of charts) {
      const opt = ch.getOption();
      if (!opt || !opt.xAxis || opt.xAxis.length === 0) continue;
      ch.dispatchAction({ type: "dataZoom", startValue: s, endValue: e });
    }
    isApplyingZoom = false;
  }

  function zoomToTickWindow(centerTick) {
    if (!currentDetail || !currentDetail.telemetry || currentDetail.telemetry.length < 2) return;
    const rows = currentDetail.telemetry;
    const minT = rows[0].tick;
    const maxT = rows[rows.length - 1].tick;
    const span = Math.max(1, maxT - minT);
    const halfWin = Math.max(2000, span * 0.08);
    zoomToTickRange(Math.max(minT, centerTick - halfWin), Math.min(maxT, centerTick + halfWin));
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

  function bindScaleTabs(container, setScale, chartIdx, renderFn) {
    if (!container) return;
    container.addEventListener("click", (evt) => {
      const btn = evt.target.closest("[data-scale]");
      if (!btn) return;
      setScale(btn.dataset.scale);
      for (const b of container.querySelectorAll(".tab-btn")) {
        b.classList.toggle("active", b === btn);
      }
      if (currentDetail && charts[chartIdx]) {
        const win = currentZoomWindow();
        const rows = activeRows();
        const events = currentDetail.events || [];
        renderFn(charts[chartIdx], rows, events, buildRowLookup(rows));
        restoreZoomOnChart(charts[chartIdx], win);
        applyDragMode();
      }
    });
  }

  bindScaleTabs(el.popScaleTabs, (s) => { popScale = s; }, 0, renderPopTrack);
  bindScaleTabs(el.worldScaleTabs, (s) => { worldScale = s; }, 2, renderWorldTrack);
  bindScaleTabs(el.nicheScaleTabs, (s) => { nicheScale = s; }, 6, renderNicheTraitsTrack);
  bindScaleTabs(el.lineageScaleTabs, (s) => { lineageScale = s; }, 9, renderLineagesTrack);

  if (el.nicheTraitTabs) {
    el.nicheTraitTabs.addEventListener("click", (evt) => {
      const btn = evt.target.closest("[data-metric]");
      if (!btn) return;
      nicheTraitMetric = btn.dataset.metric;
      for (const b of el.nicheTraitTabs.querySelectorAll(".tab-btn")) {
        b.classList.toggle("active", b === btn);
      }
      if (currentDetail && charts[6]) {
        const win = currentZoomWindow();
        const rows = activeRows();
        const events = currentDetail.events || [];
        renderNicheTraitsTrack(charts[6], rows, events, buildRowLookup(rows));
        restoreZoomOnChart(charts[6], win);
        applyDragMode();
      }
    });
  }

  if (el.opticsModeTabs) {
    el.opticsModeTabs.addEventListener("click", (evt) => {
      const btn = evt.target.closest("[data-optics]");
      if (!btn) return;
      opticsMode = btn.dataset.optics;
      for (const b of el.opticsModeTabs.querySelectorAll(".tab-btn")) {
        b.classList.toggle("active", b === btn);
      }
      if (currentDetail && charts[7]) {
        const win = currentZoomWindow();
        const rows = activeRows();
        const events = currentDetail.events || [];
        renderOpticsTrack(charts[7], rows, events, buildRowLookup(rows));
        restoreZoomOnChart(charts[7], win);
        applyDragMode();
      }
    });
  }

  if (el.memoryModeTabs) {
    el.memoryModeTabs.addEventListener("click", (evt) => {
      const btn = evt.target.closest("[data-memory]");
      if (!btn) return;
      memoryMode = btn.dataset.memory;
      for (const b of el.memoryModeTabs.querySelectorAll(".tab-btn")) {
        b.classList.toggle("active", b === btn);
      }
      if (currentDetail && charts[11]) {
        const win = currentZoomWindow();
        const rows = activeRows();
        const events = currentDetail.events || [];
        renderMemoryTrack(charts[11], rows, events, buildRowLookup(rows));
        restoreZoomOnChart(charts[11], win);
        applyDragMode();
      }
    });
  }

  if (el.runFilterTabs) {
    el.runFilterTabs.addEventListener("click", (evt) => {
      const btn = evt.target.closest("[data-filter]");
      if (!btn) return;
      runFilter = btn.dataset.filter;
      for (const b of el.runFilterTabs.querySelectorAll(".tab-btn")) {
        b.classList.toggle("active", b === btn);
      }
      const curID = currentDetail ? currentDetail.summary.id : el.runSelect.value;
      populateRunPickers(curID);
    });
  }

  if (el.runSort) {
    el.runSort.addEventListener("change", () => {
      runSortBy = el.runSort.value;
      const curID = currentDetail ? currentDetail.summary.id : el.runSelect.value;
      populateRunPickers(curID);
    });
  }

  if (el.compareSelect) {
    el.compareSelect.addEventListener("change", () => loadCompareRun(el.compareSelect.value));
  }

  el.viewTabs.addEventListener("click", (evt) => {
    const btn = evt.target.closest("[data-view]");
    if (!btn) return;
    setActiveView(btn.dataset.view);
  });

  if (el.deviceSelect) {
    el.deviceSelect.addEventListener("change", () => selectDevice(el.deviceSelect.value, activeView === "cluster"));
  }

  el.runSelect.addEventListener("change", () => loadRunDetail(el.runSelect.value));
  el.btnRefresh.addEventListener("click", async () => {
    if (activeView === "cluster" && window.PrimordialClusterReport) {
      window.PrimordialClusterReport.refresh();
    } else {
      await discoverDevices(selectedDevice && selectedDevice.id);
      await loadRuns(el.runSelect.value);
    }
  });

  window.PrimordialReport = {
    selectDevice: (deviceID) => selectDevice(deviceID, true),
  };

  const params = new URLSearchParams(window.location.search);
  const initialID = params.get("id");
  const initialDevice = params.get("device");
  const initialView = params.get("view");
  if (initialView === "reference" || initialView === "cluster") {
    setActiveView(initialView);
  }
  discoverDevices(initialDevice).then(() => loadRuns(initialID));
})();
