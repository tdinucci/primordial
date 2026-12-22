(() => {
  const worldCanvas = document.getElementById("world-canvas");
  const wctx = worldCanvas.getContext("2d");
  const ternaryCanvas = document.getElementById("ternary-canvas");
  const tctx = ternaryCanvas.getContext("2d");
  const chartCanvas = document.getElementById("chart-canvas");
  const cctx = chartCanvas.getContext("2d");
  const brainCanvas = document.getElementById("brain-canvas");
  const bctx = brainCanvas.getContext("2d");

  const NICHES = ["herbivore", "scavenger", "predator", "omnivore"];
  const NICHE_META = {
    herbivore: { label: "Herbivore", short: "H", color: "#34d399", rgb: [52, 211, 153] },
    scavenger: { label: "Scavenger", short: "S", color: "#f59e0b", rgb: [245, 158, 11] },
    predator: { label: "Predator", short: "P", color: "#ec4899", rgb: [236, 72, 153] },
    omnivore: { label: "Omnivore", short: "O", color: "#a78bfa", rgb: [167, 139, 250] },
  };

  const el = {
    expBadge: document.getElementById("exp-badge"),
    modeBadge: document.getElementById("mode-badge"),
    dayPill: document.getElementById("day-pill"),
    statusPill: document.getElementById("status-pill"),
    btnToggle: document.getElementById("btn-toggle"),
    btnStep1: document.getElementById("btn-step-1"),
    btnStep10: document.getElementById("btn-step-10"),
    btnCones: document.getElementById("btn-cones"),
    btnReset: document.getElementById("btn-reset"),
    btnZoomIn: document.getElementById("btn-zoom-in"),
    btnZoomOut: document.getElementById("btn-zoom-out"),
    btnZoomReset: document.getElementById("btn-zoom-reset"),
    tpsSlider: document.getElementById("tps-slider"),
    tpsLabel: document.getElementById("tps-label"),
    tick: document.getElementById("m-tick"),
    tps: document.getElementById("m-tps"),
    pop: document.getElementById("m-pop"),
    resources: document.getElementById("m-resources"),
    lineages: document.getElementById("m-lineages"),
    genAge: document.getElementById("m-gen-age"),
    brain: document.getElementById("m-brain"),
    sexBirths: document.getElementById("m-sex-births"),
    speciesCards: document.getElementById("species-cards"),
    dietMeanLabel: document.getElementById("diet-mean-label"),
    deathWindowLabel: document.getElementById("death-window-label"),
    deathBreakdown: document.getElementById("death-breakdown"),
    chartModeTabs: document.getElementById("chart-mode-tabs"),
    lineageFilterTabs: document.getElementById("lineage-filter-tabs"),
    btnClearLineage: document.getElementById("btn-clear-lineage"),
    lineageTbody: document.getElementById("lineage-tbody"),
    btnClearSel: document.getElementById("btn-clear-selection"),
    insEmpty: document.getElementById("inspector-empty"),
    insBody: document.getElementById("inspector-body"),
    insId: document.getElementById("ins-id"),
    insNichePill: document.getElementById("ins-niche-pill"),
    insBarH: document.getElementById("ins-bar-h"),
    insBarC: document.getElementById("ins-bar-c"),
    insBarP: document.getElementById("ins-bar-p"),
    insDietText: document.getElementById("ins-diet-text"),
    insLineage: document.getElementById("ins-lineage"),
    insGenAge: document.getElementById("ins-gen-age"),
    insEnergy: document.getElementById("ins-energy"),
    insStamina: document.getElementById("ins-stamina"),
    insStage: document.getElementById("ins-stage"),
    insFk: document.getElementById("ins-fk"),
    insVision: document.getElementById("ins-vision"),
    insCombat: document.getElementById("ins-combat"),
    insMetab: document.getElementById("ins-metab"),
    insTopo: document.getElementById("ins-topo"),
  };

  let latestSnapshot = null;
  let selectedOrgID = null;
  let highlightedLineageID = null;
  let showAllCones = false;
  let chartMode = "abs";
  let lineageFilter = "balanced";
  let lastRecordedTick = -1;
  const history = [];
  const MAX_HISTORY = 220;
  let inFlight = false;

  // Interactive camera (zoom + pan in canvas pixel space).
  const cam = { zoom: 1.0, x: 0, y: 0 };
  let isDragging = false;
  let dragMoved = false;
  let dragStartX = 0;
  let dragStartY = 0;
  let dragCamStartX = 0;
  let dragCamStartY = 0;

  function dietRGB(h, c, p) {
    const sum = h + c + p || 1;
    const hn = h / sum;
    const cn = c / sum;
    const pn = p / sum;
    const r = Math.round(hn * 52 + cn * 245 + pn * 236);
    const g = Math.round(hn * 211 + cn * 158 + pn * 72);
    const b = Math.round(hn * 153 + cn * 11 + pn * 153);
    return [r, g, b];
  }

  function dietColor(h, c, p, alpha = 1.0) {
    const [r, g, b] = dietRGB(h, c, p);
    return `rgba(${r}, ${g}, ${b}, ${alpha})`;
  }

  function lineageColor(lineageId, alpha = 1.0) {
    const hue = (Number(lineageId) * 137.508) % 360;
    return `hsla(${hue.toFixed(1)}, 78%, 62%, ${alpha})`;
  }

  function clampCamera() {
    const cw = worldCanvas.width;
    const ch = worldCanvas.height;
    if (cam.zoom <= 1.0) {
      cam.zoom = 1.0;
      cam.x = 0;
      cam.y = 0;
    } else {
      const minX = cw - cw * cam.zoom;
      const minY = ch - ch * cam.zoom;
      cam.x = Math.max(minX, Math.min(0, cam.x));
      cam.y = Math.max(minY, Math.min(0, cam.y));
    }
    el.btnZoomReset.textContent = `${cam.zoom.toFixed(1)}×`;
  }

  function zoomAt(factor, canvasX, canvasY) {
    const oldZoom = cam.zoom;
    const newZoom = Math.max(1.0, Math.min(6.0, oldZoom * factor));
    if (newZoom === oldZoom) return;
    const worldCanvasX = (canvasX - cam.x) / oldZoom;
    const worldCanvasY = (canvasY - cam.y) / oldZoom;
    cam.zoom = newZoom;
    cam.x = canvasX - worldCanvasX * newZoom;
    cam.y = canvasY - worldCanvasY * newZoom;
    clampCamera();
    if (latestSnapshot) renderWorld(latestSnapshot);
  }

  el.btnZoomIn.addEventListener("click", () => zoomAt(1.35, worldCanvas.width * 0.5, worldCanvas.height * 0.5));
  el.btnZoomOut.addEventListener("click", () => zoomAt(1 / 1.35, worldCanvas.width * 0.5, worldCanvas.height * 0.5));
  el.btnZoomReset.addEventListener("click", () => {
    cam.zoom = 1.0;
    clampCamera();
    if (latestSnapshot) renderWorld(latestSnapshot);
  });

  worldCanvas.addEventListener("wheel", (evt) => {
    evt.preventDefault();
    const rect = worldCanvas.getBoundingClientRect();
    const cx = ((evt.clientX - rect.left) / rect.width) * worldCanvas.width;
    const cy = ((evt.clientY - rect.top) / rect.height) * worldCanvas.height;
    zoomAt(evt.deltaY < 0 ? 1.18 : 1 / 1.18, cx, cy);
  }, { passive: false });

  worldCanvas.addEventListener("mousedown", (evt) => {
    if (evt.button !== 0) return;
    isDragging = true;
    dragMoved = false;
    dragStartX = evt.clientX;
    dragStartY = evt.clientY;
    dragCamStartX = cam.x;
    dragCamStartY = cam.y;
    worldCanvas.classList.add("dragging");
  });

  window.addEventListener("mousemove", (evt) => {
    if (!isDragging) return;
    const rect = worldCanvas.getBoundingClientRect();
    const dxScreen = evt.clientX - dragStartX;
    const dyScreen = evt.clientY - dragStartY;
    if (Math.hypot(dxScreen, dyScreen) > 4) dragMoved = true;
    if (cam.zoom > 1.0) {
      cam.x = dragCamStartX + (dxScreen / rect.width) * worldCanvas.width;
      cam.y = dragCamStartY + (dyScreen / rect.height) * worldCanvas.height;
      clampCamera();
      if (latestSnapshot) renderWorld(latestSnapshot);
    }
  });

  window.addEventListener("mouseup", () => {
    if (!isDragging) return;
    isDragging = false;
    worldCanvas.classList.remove("dragging");
  });

  el.chartModeTabs.addEventListener("click", (evt) => {
    const btn = evt.target.closest("[data-mode]");
    if (!btn) return;
    chartMode = btn.dataset.mode;
    for (const b of el.chartModeTabs.querySelectorAll(".tab-btn")) {
      b.classList.toggle("active", b === btn);
    }
    renderChart();
  });

  el.lineageFilterTabs.addEventListener("click", (evt) => {
    const btn = evt.target.closest("[data-niche]");
    if (!btn) return;
    lineageFilter = btn.dataset.niche;
    for (const b of el.lineageFilterTabs.querySelectorAll(".tab-btn")) {
      b.classList.toggle("active", b === btn);
    }
    if (latestSnapshot) renderLineages(latestSnapshot.stats);
  });

  async function sendControl(payload) {
    try {
      const res = await fetch("/api/control", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      if (!res.ok) return;
      if (payload.action === "reset") {
        history.length = 0;
        lastRecordedTick = -1;
        selectedOrgID = null;
        highlightedLineageID = null;
        el.btnClearLineage.classList.add("hidden");
        renderInspector(null);
      }
      await pollOnce();
    } catch (err) {
      console.error("control failed:", err);
    }
  }

  el.btnToggle.addEventListener("click", () => sendControl({ action: "toggle" }));
  el.btnStep1.addEventListener("click", () => sendControl({ action: "step", steps: 1 }));
  el.btnStep10.addEventListener("click", () => sendControl({ action: "step", steps: 10 }));
  el.btnCones.addEventListener("click", () => {
    showAllCones = !showAllCones;
    el.btnCones.textContent = showAllCones ? "Cones: On" : "Cones: Off";
    el.btnCones.classList.toggle("active", showAllCones);
    if (latestSnapshot) renderWorld(latestSnapshot);
  });
  el.btnReset.addEventListener("click", () => sendControl({ action: "reset" }));

  el.tpsSlider.addEventListener("input", () => {
    el.tpsLabel.textContent = `${Number(el.tpsSlider.value)} tps`;
  });
  el.tpsSlider.addEventListener("change", () => {
    sendControl({ action: "speed", tps: Number(el.tpsSlider.value) });
  });

  el.btnClearSel.addEventListener("click", () => {
    selectedOrgID = null;
    renderInspector(null);
    if (latestSnapshot) renderWorld(latestSnapshot);
  });

  el.btnClearLineage.addEventListener("click", () => {
    highlightedLineageID = null;
    el.btnClearLineage.classList.add("hidden");
    if (latestSnapshot) {
      renderLineages(latestSnapshot.stats);
      renderWorld(latestSnapshot);
    }
  });

  worldCanvas.addEventListener("click", (evt) => {
    if (dragMoved || !latestSnapshot || !latestSnapshot.organisms) return;
    const rect = worldCanvas.getBoundingClientRect();
    const cx = ((evt.clientX - rect.left) / rect.width) * worldCanvas.width;
    const cy = ((evt.clientY - rect.top) / rect.height) * worldCanvas.height;
    const wx = (((cx - cam.x) / cam.zoom) / worldCanvas.width) * latestSnapshot.width;
    const wy = (((cy - cam.y) / cam.zoom) / worldCanvas.height) * latestSnapshot.height;

    let best = null;
    const clickRadius = ((16 / rect.width) * latestSnapshot.width) / cam.zoom;
    let bestDistSq = clickRadius * clickRadius;
    for (const o of latestSnapshot.organisms) {
      const dx = o.x - wx;
      const dy = o.y - wy;
      const d2 = dx * dx + dy * dy;
      if (d2 < bestDistSq) {
        bestDistSq = d2;
        best = o;
      }
    }
    selectedOrgID = best ? best.id : null;
    if (!selectedOrgID) {
      renderInspector(null);
    } else {
      fetchSelectedOrganism();
    }
    renderWorld(latestSnapshot);
  });

  async function fetchSelectedOrganism() {
    if (!selectedOrgID) return;
    try {
      const res = await fetch(`/api/organism?id=${selectedOrgID}`);
      if (!res.ok) {
        if (res.status === 404) {
          el.insEmpty.textContent = `Organism #${selectedOrgID} died.`;
          el.insEmpty.classList.remove("hidden");
          el.insBody.classList.add("hidden");
          selectedOrgID = null;
        }
        return;
      }
      renderInspector(await res.json());
    } catch (err) {
      console.error("inspect failed:", err);
    }
  }

  function speciesMap(stats) {
    const map = {};
    for (const sp of stats.species || []) {
      map[sp.niche] = sp;
    }
    return map;
  }

  function updateUI(snap) {
    el.expBadge.textContent = `${snap.experiment_id} · seed ${snap.seed}`;
    el.modeBadge.textContent = snap.start_mode || "primordial";
    const dayNum = snap.day_number || 1;
    const season = snap.season || "Spring";
    el.dayPill.textContent = snap.is_night ? `☾ Night ${dayNum} · ${season}` : `☀ Day ${dayNum} · ${season}`;
    el.dayPill.className = `pill ${snap.is_night ? "night" : "day"}`;
    el.statusPill.textContent = snap.paused ? "Paused" : "Running";
    el.statusPill.className = `pill ${snap.paused ? "paused" : "running"}`;
    el.btnToggle.textContent = snap.paused ? "Play" : "Pause";

    if (document.activeElement !== el.tpsSlider) {
      el.tpsSlider.value = String(snap.target_tps);
      el.tpsLabel.textContent = `${snap.target_tps} tps`;
    }

    const s = snap.stats;
    el.tick.textContent = snap.tick.toLocaleString();
    el.tps.textContent = snap.actual_tps.toFixed(1);
    el.pop.textContent = s.population.toLocaleString();
    el.resources.textContent = `${s.food_count.toLocaleString()} / ${(s.corpse_count || 0).toLocaleString()}`;
    el.lineages.textContent = s.distinct_lineages.toLocaleString();
    el.genAge.textContent = `${s.max_generation} / ${s.oldest_age}`;
    el.brain.textContent = `${s.avg_neurons.toFixed(1)} / ${s.avg_connections.toFixed(1)}`;
    const sexPct = s.total_births > 0 ? Math.round(((s.sexual_births || 0) / s.total_births) * 100) : 0;
    el.sexBirths.textContent = `${sexPct}% (${s.juvenile_count || 0} juv)`;
    el.dietMeanLabel.textContent = `H ${Math.round((s.avg_herbivory || 0) * 100)}% · C ${Math.round((s.avg_carrion || 0) * 100)}% · P ${Math.round((s.avg_carnivory || 0) * 100)}%`;

    const spMap = speciesMap(s);
    if (snap.tick !== lastRecordedTick) {
      if (snap.tick < lastRecordedTick) history.length = 0;
      lastRecordedTick = snap.tick;
      const point = {
        tick: snap.tick,
        counts: {},
        lineages: {},
        deaths: {},
      };
      for (const n of NICHES) {
        const sp = spMap[n];
        point.counts[n] = sp ? sp.count : 0;
        point.lineages[n] = sp ? sp.lineages : 0;
        point.deaths[n] = sp && sp.deaths_by_cause ? { ...sp.deaths_by_cause } : { starvation: 0, predation: 0, danger: 0, old_age: 0 };
      }
      point.deathsAll = s.deaths_by_cause ? { ...s.deaths_by_cause } : { starvation: 0, predation: 0, danger: 0, old_age: 0 };
      history.push(point);
      if (history.length > MAX_HISTORY) history.shift();
    }

    renderSpeciesCards(spMap);
    renderDeathBreakdown(s, spMap);
    renderLineages(s);
  }

  function renderSpeciesCards(spMap) {
    el.speciesCards.innerHTML = "";
    for (const n of NICHES) {
      const sp = spMap[n] || {
        niche: n,
        count: 0,
        share: 0,
        juveniles: 0,
        lineages: 0,
        max_generation: 0,
        avg_energy: 0,
        avg_body_size: 0,
        avg_vision_deg: 0,
        avg_neurons: 0,
        avg_connections: 0,
        total_births: 0,
        sexual_births: 0,
        total_deaths: 0,
        in_caves: 0,
        in_refuges: 0,
      };
      const sharePct = Math.round((sp.share || 0) * 100);
      const sexPct = sp.total_births > 0 ? Math.round((sp.sexual_births / sp.total_births) * 100) : 0;
      const card = document.createElement("div");
      card.className = `species-card ${n}`;
      card.innerHTML = `
        <div class="species-card-head">
          <span class="species-name ${n}">${NICHE_META[n].label}</span>
          <span class="species-pop mono">${sp.count.toLocaleString()} <span class="muted">(${sharePct}%)</span></span>
        </div>
        <div class="species-row"><span class="k">Lin / Gen</span><span class="mono">${sp.lineages} / g${sp.max_generation}</span></div>
        <div class="species-row"><span class="k">Juv / Shelter</span><span class="mono">${sp.juveniles} / ${sp.in_caves + sp.in_refuges}</span></div>
        <div class="species-row"><span class="k">FOV / Size</span><span class="mono">${Math.round(sp.avg_vision_deg || 0)}° / ${(sp.avg_body_size || 0).toFixed(2)}×</span></div>
        <div class="species-row"><span class="k">Brain (N/E)</span><span class="mono">${(sp.avg_neurons || 0).toFixed(1)} / ${(sp.avg_connections || 0).toFixed(0)}</span></div>
        <div class="species-row"><span class="k">Birth (Sex)</span><span class="mono">${sp.total_births.toLocaleString()} (${sexPct}%)</span></div>
        <div class="species-row"><span class="k">Deaths</span><span class="mono">${sp.total_deaths.toLocaleString()}</span></div>
      `;
      el.speciesCards.appendChild(card);
    }
  }

  function renderDeathBreakdown(stats, spMap) {
    let windowTicks = 0;
    const oldest = history.length >= 2 ? history[0] : null;
    const newest = history.length >= 2 ? history[history.length - 1] : null;
    if (oldest && newest) {
      windowTicks = newest.tick - oldest.tick;
    }
    el.deathWindowLabel.textContent = windowTicks > 0 ? `bars: last ${windowTicks}t` : "total";

    const rows = [
      { key: "all", label: "All", color: "#e6edf3", total: stats.deaths_by_cause || {} },
      ...NICHES.map((n) => ({
        key: n,
        label: NICHE_META[n].label,
        color: NICHE_META[n].color,
        total: (spMap[n] && spMap[n].deaths_by_cause) || {},
      })),
    ];

    el.deathBreakdown.innerHTML = "";
    for (const row of rows) {
      const t = {
        starvation: row.total.starvation || 0,
        predation: row.total.predation || 0,
        danger: row.total.danger || 0,
        old_age: row.total.old_age || 0,
      };
      const sumAll = t.starvation + t.predation + t.danger + t.old_age;

      let b = t;
      if (oldest && newest) {
        const oldD = row.key === "all" ? oldest.deathsAll : oldest.deaths[row.key];
        const newD = row.key === "all" ? newest.deathsAll : newest.deaths[row.key];
        const dS = newD.starvation - oldD.starvation;
        const dP = newD.predation - oldD.predation;
        const dD = newD.danger - oldD.danger;
        const dA = newD.old_age - oldD.old_age;
        if (dS + dP + dD + dA > 0) {
          b = { starvation: dS, predation: dP, danger: dD, old_age: dA };
        }
      }
      const bSum = b.starvation + b.predation + b.danger + b.old_age;
      const wPct = (v) => (bSum > 0 ? ((v / bSum) * 100).toFixed(1) : "0");
      const totPct = (v) => (sumAll > 0 ? Math.round((v / sumAll) * 100) : 0);

      const div = document.createElement("div");
      div.className = "death-block";
      div.innerHTML = `
        <div class="death-block-head">
          <span style="color:${row.color};font-weight:700">${row.label}</span>
          <span class="muted mono">${sumAll.toLocaleString()} total</span>
        </div>
        <div class="death-bar">
          <div class="bar-seg starvation" style="width:${wPct(b.starvation)}%"></div>
          <div class="bar-seg predation" style="width:${wPct(b.predation)}%"></div>
          <div class="bar-seg danger" style="width:${wPct(b.danger)}%"></div>
          <div class="bar-seg oldage" style="width:${wPct(b.old_age)}%"></div>
        </div>
        <div class="death-compact-nums mono">
          <span>S ${totPct(t.starvation)}%</span>
          <span>P ${totPct(t.predation)}%</span>
          <span>D ${totPct(t.danger)}%</span>
          <span>A ${totPct(t.old_age)}%</span>
        </div>
      `;
      el.deathBreakdown.appendChild(div);
    }
  }

  function renderLineages(stats) {
    let list;
    if (lineageFilter === "balanced") {
      list = stats.top_by_niche || stats.top_lineages || [];
    } else {
      const source = stats.top_by_niche || stats.top_lineages || [];
      list = source.filter((l) => l.niche === lineageFilter);
    }

    el.lineageTbody.innerHTML = "";
    if (list.length === 0) {
      const tr = document.createElement("tr");
      tr.innerHTML = `<td colspan="6" class="muted" style="text-align:center;padding:0.6rem">No surviving lineages in this niche yet.</td>`;
      el.lineageTbody.appendChild(tr);
      return;
    }

    for (const lin of list) {
      const tr = document.createElement("tr");
      if (highlightedLineageID === lin.lineage_id) tr.classList.add("active");
      tr.addEventListener("click", () => {
        if (highlightedLineageID === lin.lineage_id) {
          highlightedLineageID = null;
          el.btnClearLineage.classList.add("hidden");
        } else {
          highlightedLineageID = lin.lineage_id;
          el.btnClearLineage.classList.remove("hidden");
        }
        renderLineages(stats);
        if (latestSnapshot) renderWorld(latestSnapshot);
      });

      const color = dietColor(lin.avg_herbivory || 0, lin.avg_carrion || 0, lin.avg_carnivory || 0, 1);
      const sharePct = (lin.share * 100).toFixed(1);
      const meta = NICHE_META[lin.niche] || NICHE_META.omnivore;
      const dietTxt = `${Math.round((lin.avg_herbivory || 0) * 100)}/${Math.round((lin.avg_carrion || 0) * 100)}/${Math.round((lin.avg_carnivory || 0) * 100)}`;

      tr.innerHTML = `
        <td>
          <div class="lin-id-cell mono">
            <span class="lin-swatch" style="background:${color}"></span>
            #${lin.lineage_id} <span class="niche-pill ${lin.niche}">${meta.short}</span>
          </div>
          <div class="share-bar-wrap">
            <div class="share-bar-fill" style="width:${Math.min(100, lin.share * 100)}%;background:${color}"></div>
          </div>
        </td>
        <td class="mono">${lin.count} <span class="muted">(${sharePct}%)</span></td>
        <td class="mono">${lin.max_generation}</td>
        <td class="mono">${dietTxt}</td>
        <td class="mono">${Math.round(lin.avg_vision_deg || 0)}°</td>
        <td class="mono">${lin.avg_neurons.toFixed(0)}/${lin.avg_connections.toFixed(0)}</td>
      `;
      el.lineageTbody.appendChild(tr);
    }
  }

  function renderTernary(snap) {
    const cw = ternaryCanvas.width;
    const ch = ternaryCanvas.height;
    tctx.fillStyle = "#080c11";
    tctx.fillRect(0, 0, cw, ch);

    const padX = 56;
    const topY = 26;
    const botY = ch - 28;
    const top = { x: cw * 0.5, y: topY };               // Herbivore (H=1)
    const left = { x: padX, y: botY };                  // Scavenger (C=1)
    const right = { x: cw - padX, y: botY };            // Predator (P=1)

    // Subtle triangle gridlines (55% specialist threshold boundaries).
    tctx.strokeStyle = "rgba(148, 163, 184, 0.22)";
    tctx.lineWidth = 1;
    tctx.beginPath();
    tctx.moveTo(top.x, top.y);
    tctx.lineTo(left.x, left.y);
    tctx.lineTo(right.x, right.y);
    tctx.closePath();
    tctx.stroke();

    const toXY = (h, c, p) => ({
      x: h * top.x + c * left.x + p * right.x,
      y: h * top.y + c * left.y + p * right.y,
    });

    // Draw dashed specialist boundary lines at 0.55 on each axis.
    tctx.setLineDash([3, 3]);
    tctx.strokeStyle = "rgba(148, 163, 184, 0.16)";
    const drawIso = (a, b) => {
      const p1 = toXY(a[0], a[1], a[2]);
      const p2 = toXY(b[0], b[1], b[2]);
      tctx.beginPath();
      tctx.moveTo(p1.x, p1.y);
      tctx.lineTo(p2.x, p2.y);
      tctx.stroke();
    };
    drawIso([0.55, 0.45, 0], [0.55, 0, 0.45]);
    drawIso([0.45, 0.55, 0], [0, 0.55, 0.45]);
    drawIso([0.45, 0, 0.55], [0, 0.45, 0.55]);
    tctx.setLineDash([]);

    // Corner labels.
    tctx.font = "bold 11px ui-monospace, monospace";
    tctx.textAlign = "center";
    tctx.fillStyle = NICHE_META.herbivore.color;
    tctx.fillText("HERBIVORE (H)", top.x, top.y - 11);
    tctx.textAlign = "left";
    tctx.fillStyle = NICHE_META.scavenger.color;
    tctx.fillText("SCAVENGER (C)", left.x - 36, left.y + 16);
    tctx.textAlign = "right";
    tctx.fillStyle = NICHE_META.predator.color;
    tctx.fillText("PREDATOR (P)", right.x + 36, right.y + 16);

    // Plot every living organism inside the simplex.
    for (const o of snap.organisms || []) {
      const h = o.herbivory || 0;
      const c = o.carrion || 0;
      const p = o.carnivory || 0;
      const pt = toXY(h, c, p);
      const isSelected = o.id === selectedOrgID;
      const isHighlighted = highlightedLineageID !== null && o.lineage_id === highlightedLineageID;
      tctx.fillStyle = dietColor(h, c, p, isSelected ? 1.0 : isHighlighted ? 0.95 : 0.52);
      tctx.beginPath();
      tctx.arc(pt.x, pt.y, isSelected ? 4.5 : isHighlighted ? 2.8 : 2.1, 0, Math.PI * 2);
      tctx.fill();
      if (isSelected) {
        tctx.strokeStyle = "#fff";
        tctx.lineWidth = 1.4;
        tctx.stroke();
      }
    }
  }

  function renderWorld(snap) {
    const cw = worldCanvas.width;
    const ch = worldCanvas.height;
    const sx = cw / snap.width;
    const sy = ch / snap.height;

    const light = snap.daylight !== undefined ? snap.daylight : 1.0;
    const phase = snap.day_phase !== undefined ? snap.day_phase : 0.25;
    const twilight = Math.max(0, 1 - Math.abs(light - 0.5) * 3.0);

    const bgR = Math.round(4 + light * 42 + twilight * 26);
    const bgG = Math.round(7 + light * 58 + twilight * 12);
    const bgB = Math.round(16 + light * 62 - twilight * 4);
    wctx.fillStyle = `rgb(${bgR}, ${bgG}, ${bgB})`;
    wctx.fillRect(0, 0, cw, ch);

    wctx.save();
    wctx.translate(cam.x, cam.y);
    wctx.scale(cam.zoom, cam.zoom);

    wctx.strokeStyle = `rgba(${Math.round(90 + light * 90)}, ${Math.round(115 + light * 95)}, ${Math.round(145 + light * 80)}, ${(0.12 + light * 0.14).toFixed(3)})`;
    wctx.lineWidth = 1 / cam.zoom;
    const step = snap.width >= 300 ? 40 : 20;
    const pxPerUnit = Math.min(sx, sy);
    wctx.beginPath();
    for (let x = step; x < snap.width; x += step) {
      const px = x * sx;
      wctx.moveTo(px, 0);
      wctx.lineTo(px, ch);
    }
    for (let y = step; y < snap.height; y += step) {
      const py = y * sy;
      wctx.moveTo(0, py);
      wctx.lineTo(cw, py);
    }
    wctx.stroke();

    const drawZones = (zones, fillStyle, strokeStyle, dashed) => {
      if (!zones || zones.length === 0) return;
      wctx.fillStyle = fillStyle;
      wctx.strokeStyle = strokeStyle;
      wctx.lineWidth = 1.5;
      wctx.setLineDash(dashed ? [6, 5] : []);
      for (const z of zones) {
        const rx = z.radius * sx;
        const ry = z.radius * sy;
        for (let ox = -1; ox <= 1; ox++) {
          for (let oy = -1; oy <= 1; oy++) {
            const cx = (z.x + ox * snap.width) * sx;
            const cy = (z.y + oy * snap.height) * sy;
            if (cx + rx < 0 || cx - rx > cw || cy + ry < 0 || cy - ry > ch) continue;
            wctx.beginPath();
            wctx.ellipse(cx, cy, rx, ry, 0, 0, Math.PI * 2);
            wctx.fill();
            wctx.stroke();
          }
        }
      }
      wctx.setLineDash([]);
    };

    if (snap.food_zones) {
      wctx.lineWidth = 1.5;
      wctx.setLineDash([6, 5]);
      for (const z of snap.food_zones) {
        const fert = Math.max(0.08, Math.min(1.0, z.fertility !== undefined ? z.fertility : 1.0));
        wctx.fillStyle = `rgba(63, 185, 80, ${(0.02 + fert * 0.11).toFixed(3)})`;
        wctx.strokeStyle = `rgba(63, 185, 80, ${(0.12 + fert * 0.38).toFixed(3)})`;
        const rx = z.radius * sx;
        const ry = z.radius * sy;
        for (let ox = -1; ox <= 1; ox++) {
          for (let oy = -1; oy <= 1; oy++) {
            const cx = (z.x + ox * snap.width) * sx;
            const cy = (z.y + oy * snap.height) * sy;
            if (cx + rx < 0 || cx - rx > cw || cy + ry < 0 || cy - ry > ch) continue;
            wctx.beginPath();
            wctx.ellipse(cx, cy, rx, ry, 0, 0, Math.PI * 2);
            wctx.fill();
            wctx.stroke();
          }
        }
      }
      wctx.setLineDash([]);
    }

    drawZones(snap.cave_zones, "rgba(148, 163, 184, 0.22)", "rgba(203, 213, 225, 0.72)", false);
    if (snap.cave_zones && snap.cave_zones.length > 0) {
      wctx.font = "bold 11px ui-monospace, monospace";
      wctx.fillStyle = "rgba(226, 232, 240, 0.65)";
      wctx.textAlign = "center";
      wctx.textBaseline = "middle";
      for (const c of snap.cave_zones) wctx.fillText("CAVE", c.x * sx, c.y * sy);
    }
    drawZones(snap.danger_zones, "rgba(248, 81, 73, 0.22)", "rgba(248, 81, 73, 0.82)", false);
    drawZones(snap.refuge_zones, "rgba(56, 189, 248, 0.16)", "rgba(56, 189, 248, 0.82)", false);

    // Small crisp food pellets and corpses so organisms stand out cleanly.
    const foodCoreR = Math.max(1.4, pxPerUnit * 0.50);
    const corpseCoreR = Math.max(2.0, pxPerUnit * 0.72);
    for (const f of snap.foods) {
      const fx = f.x * sx;
      const fy = f.y * sy;
      wctx.fillStyle = f.corpse ? "rgba(250, 204, 21, 0.90)" : "rgba(74, 222, 128, 0.76)";
      wctx.beginPath();
      wctx.arc(fx, fy, f.corpse ? corpseCoreR : foodCoreR, 0, Math.PI * 2);
      wctx.fill();
    }

    // Vision cones (and carrion scent ring for selected organism) colored uniformly by diet.
    for (const o of snap.organisms) {
      const isSelected = o.id === selectedOrgID;
      const isHighlighted = highlightedLineageID !== null && o.lineage_id === highlightedLineageID;
      if (!isSelected && !isHighlighted && !showAllCones) continue;

      const px = o.x * sx;
      const py = o.y * sy;
      const vr = (o.vision_range || 18) * ((sx + sy) * 0.5);
      const halfAngle = (o.vision_angle || Math.PI) * 0.5;
      const fillAlpha = isSelected ? 0.16 : isHighlighted ? 0.08 : 0.035;
      const strokeAlpha = isSelected ? 0.65 : isHighlighted ? 0.30 : 0.10;

      wctx.fillStyle = dietColor(o.herbivory, o.carrion, o.carnivory, fillAlpha);
      wctx.strokeStyle = dietColor(o.herbivory, o.carrion, o.carnivory, strokeAlpha);
      wctx.lineWidth = isSelected ? 1.4 : 0.8;

      wctx.beginPath();
      if (halfAngle >= Math.PI - 0.01) {
        wctx.arc(px, py, vr, 0, Math.PI * 2);
      } else {
        wctx.moveTo(px, py);
        wctx.arc(px, py, vr, o.heading - halfAngle, o.heading + halfAngle);
        wctx.closePath();
      }
      wctx.fill();
      wctx.stroke();

      if (isSelected) {
        // 5 eye-sector dividers.
        wctx.strokeStyle = "rgba(255, 255, 255, 0.28)";
        wctx.lineWidth = 0.9;
        wctx.beginPath();
        for (let sec = 1; sec < 5; sec++) {
          const a = o.heading - halfAngle + (sec / 5) * (halfAngle * 2);
          wctx.moveTo(px, py);
          wctx.lineTo(px + Math.cos(a) * vr, py + Math.sin(a) * vr);
        }
        wctx.stroke();

        // Dashed night-proof carrion scent range ring.
        const sr = (o.scent_range || 0) * ((sx + sy) * 0.5);
        if (sr > 2) {
          wctx.setLineDash([4, 4]);
          wctx.strokeStyle = "rgba(245, 158, 11, 0.45)";
          wctx.lineWidth = 1.0 / cam.zoom;
          wctx.beginPath();
          wctx.arc(px, py, sr, 0, Math.PI * 2);
          wctx.stroke();
          wctx.setLineDash([]);
        }
      }
    }

    // Organisms colored smoothly by diet simplex (H=green/teal, C=amber, P=pink).
    for (const o of snap.organisms) {
      const px = o.x * sx;
      const py = o.y * sy;
      const eNorm = Math.max(0.25, Math.min(1.0, o.energy / o.max_energy));
      const isHighlighted = highlightedLineageID !== null && o.lineage_id === highlightedLineageID;
      const isDimmed = highlightedLineageID !== null && !isHighlighted;
      const dietBulk = 1.0 + 0.10 * (o.carrion || 0) + 0.35 * (o.carnivory || 0);
      const bodyScale = (o.body_size || 1.0) * (0.68 + 0.32 * (o.maturity !== undefined ? o.maturity : 1.0));
      const r = (1.72 * dietBulk * bodyScale + (isHighlighted ? 0.45 : 0) + eNorm * 0.32) * pxPerUnit;
      const cos = Math.cos(o.heading);
      const sin = Math.sin(o.heading);

      if (o.sprinting && !isDimmed) {
        wctx.strokeStyle = dietColor(o.herbivory, o.carrion, o.carnivory, 0.72);
        wctx.lineWidth = Math.max(1.2, pxPerUnit * 0.5);
        wctx.beginPath();
        wctx.moveTo(px - cos * r * 0.9, py - sin * r * 0.9);
        wctx.lineTo(px - cos * r * 2.5, py - sin * r * 2.5);
        wctx.stroke();
      }

      const alpha = isDimmed ? 0.13 : isHighlighted ? 1.0 : 0.72 + eNorm * 0.28;
      wctx.fillStyle = dietColor(o.herbivory, o.carrion, o.carnivory, alpha);

      wctx.beginPath();
      if (o.niche === "predator") {
        wctx.moveTo(px + cos * r * 1.5, py + sin * r * 1.5);
        wctx.lineTo(px - cos * r * 0.95 - sin * r * 0.95, py - sin * r * 0.95 + cos * r * 0.95);
        wctx.lineTo(px - cos * r * 0.35, py - sin * r * 0.35);
        wctx.lineTo(px - cos * r * 0.95 + sin * r * 0.95, py - sin * r * 0.95 - cos * r * 0.95);
      } else if (o.niche === "scavenger") {
        wctx.moveTo(px + cos * r * 1.38, py + sin * r * 1.38);
        wctx.lineTo(px - sin * r * 0.85, py + cos * r * 0.85);
        wctx.lineTo(px - cos * r * 1.08, py - sin * r * 1.08);
        wctx.lineTo(px + sin * r * 0.85, py - cos * r * 0.85);
      } else if (o.niche === "omnivore") {
        wctx.moveTo(px + cos * r * 1.35, py + sin * r * 1.35);
        wctx.lineTo(px + cos * r * 0.3 - sin * r * 0.88, py + sin * r * 0.3 + cos * r * 0.88);
        wctx.lineTo(px - cos * r * 0.95 - sin * r * 0.55, py - sin * r * 0.95 + cos * r * 0.55);
        wctx.lineTo(px - cos * r * 0.95 + sin * r * 0.55, py - sin * r * 0.95 - cos * r * 0.55);
        wctx.lineTo(px + cos * r * 0.3 + sin * r * 0.88, py + sin * r * 0.3 - cos * r * 0.88);
      } else {
        wctx.moveTo(px + cos * r * 1.4, py + sin * r * 1.4);
        wctx.lineTo(px - cos * r - sin * r * 0.72, py - sin * r + cos * r * 0.72);
        wctx.lineTo(px - cos * r + sin * r * 0.72, py - sin * r - cos * r * 0.72);
      }
      wctx.closePath();
      wctx.fill();

      if (!isDimmed) {
        wctx.strokeStyle = isHighlighted ? "#ffffff" : "rgba(8, 12, 17, 0.65)";
        wctx.lineWidth = (isHighlighted ? 1.8 : 0.95) / cam.zoom;
        wctx.stroke();

        const fovFrac = Math.max(0.1, Math.min(1, (o.vision_angle || Math.PI) / (Math.PI * 2)));
        const eyeSpread = 0.25 + fovFrac * 0.85;
        const eyeDist = r * 0.72;
        const eyeR = Math.max(0.9, r * 0.21);
        wctx.fillStyle = "#ffffff";
        for (const side of [-1, 1]) {
          const ea = o.heading + side * eyeSpread;
          wctx.beginPath();
          wctx.arc(px + Math.cos(ea) * eyeDist, py + Math.sin(ea) * eyeDist, eyeR, 0, Math.PI * 2);
          wctx.fill();
        }
      }

      if (o.id === selectedOrgID) {
        wctx.strokeStyle = "#ffffff";
        wctx.lineWidth = 2 / cam.zoom;
        wctx.beginPath();
        wctx.arc(px, py, r + 5 / cam.zoom, 0, Math.PI * 2);
        wctx.stroke();
      }
    }

    wctx.restore();

    if (twilight > 0.02) {
      wctx.fillStyle = `rgba(245, 130, 55, ${(twilight * 0.10).toFixed(3)})`;
      wctx.fillRect(0, 0, cw, ch);
    }
    if (light < 0.7) {
      const darkness = (0.7 - light) / 0.7;
      wctx.fillStyle = `rgba(4, 8, 26, ${(darkness * 0.38).toFixed(3)})`;
      wctx.fillRect(0, 0, cw, ch);
    }

    let phaseName = "DAY";
    let phaseIcon = "☀";
    let accent = "#fde047";
    if (phase < 0.12 || phase >= 0.88) {
      phaseName = "DAWN";
      phaseIcon = "◐";
      accent = "#fb923c";
    } else if (phase >= 0.38 && phase < 0.62) {
      phaseName = "DUSK";
      phaseIcon = "◑";
      accent = "#fb923c";
    } else if (snap.is_night) {
      phaseName = "NIGHT";
      phaseIcon = "☾";
      accent = "#a5b4fc";
    }

    const hudW = 216;
    const hudH = 48;
    const hudX = cw - hudW - 18;
    const hudY = 18;
    wctx.fillStyle = "rgba(11, 15, 22, 0.82)";
    wctx.strokeStyle = accent;
    wctx.lineWidth = 1.6;
    wctx.beginPath();
    wctx.roundRect(hudX, hudY, hudW, hudH, 10);
    wctx.fill();
    wctx.stroke();

    wctx.font = "bold 15px ui-monospace, monospace";
    wctx.fillStyle = accent;
    wctx.textAlign = "left";
    wctx.textBaseline = "middle";
    const seasonShort = (snap.season || "Spring").slice(0, 3).toUpperCase();
    wctx.fillText(`${phaseIcon} ${phaseName} ${snap.day_number || 1} · ${seasonShort}`, hudX + 12, hudY + 18);

    const barX = hudX + 12;
    const barY = hudY + 33;
    const barW = hudW - 24;
    const barH = 6;
    wctx.fillStyle = "rgba(148, 163, 184, 0.25)";
    wctx.fillRect(barX, barY, barW, barH);
    wctx.fillStyle = accent;
    wctx.fillRect(barX, barY, Math.round(barW * light), barH);
  }

  function renderChart() {
    const cw = chartCanvas.width;
    const ch = chartCanvas.height;
    cctx.fillStyle = "#080c11";
    cctx.fillRect(0, 0, cw, ch);
    if (history.length < 2) return;

    const padX = 8;
    const padY = 12;
    const plotW = cw - padX * 2;
    const plotH = ch - padY * 2;

    const seriesValues = {};
    let globalMax = 1;
    for (const n of NICHES) {
      const vals = history.map((pt) => (chartMode === "lineages" ? pt.lineages[n] : pt.counts[n]));
      seriesValues[n] = vals;
      for (const v of vals) {
        if (v > globalMax) globalMax = v;
      }
    }

    const drawSeries = (n) => {
      const vals = seriesValues[n];
      let localMax = 1;
      for (const v of vals) if (v > localMax) localMax = v;
      const denom = chartMode === "norm" ? localMax : chartMode === "log" ? Math.log10(globalMax + 1) : globalMax;

      cctx.strokeStyle = NICHE_META[n].color;
      cctx.lineWidth = 1.9;
      cctx.beginPath();
      for (let i = 0; i < vals.length; i++) {
        const x = padX + (i / (vals.length - 1)) * plotW;
        const raw = chartMode === "log" ? Math.log10(vals[i] + 1) : vals[i];
        const y = padY + plotH - (raw / (denom || 1)) * plotH;
        if (i === 0) cctx.moveTo(x, y);
        else cctx.lineTo(x, y);
      }
      cctx.stroke();
    };

    for (const n of NICHES) drawSeries(n);
  }

  function renderInspector(detail) {
    if (!detail) {
      el.btnClearSel.classList.add("hidden");
      el.insBody.classList.add("hidden");
      el.insEmpty.textContent = "No organism selected.";
      el.insEmpty.classList.remove("hidden");
      return;
    }

    el.btnClearSel.classList.remove("hidden");
    el.insEmpty.classList.add("hidden");
    el.insBody.classList.remove("hidden");

    const hPct = Math.round((detail.herbivory || 0) * 100);
    const cPct = Math.round((detail.carrion || 0) * 100);
    const pPct = Math.max(0, 100 - hPct - cPct);
    const niche = detail.niche || "omnivore";
    const meta = NICHE_META[niche] || NICHE_META.omnivore;

    el.insId.textContent = `#${detail.id}`;
    el.insNichePill.textContent = meta.label;
    el.insNichePill.className = `niche-pill ${niche}`;
    el.insBarH.style.width = `${hPct}%`;
    el.insBarC.style.width = `${cPct}%`;
    el.insBarP.style.width = `${pPct}%`;
    el.insDietText.textContent = `Herb ${hPct}% · Carrion ${cPct}% · Carn ${pPct}%`;

    el.insLineage.textContent = `#${detail.lineage_id}`;
    el.insLineage.style.color = dietColor(detail.herbivory, detail.carrion, detail.carnivory, 1);
    el.insGenAge.textContent = `g${detail.generation} / ${detail.age}`;
    el.insEnergy.textContent = `${detail.energy.toFixed(1)} / ${detail.max_energy.toFixed(0)}`;
    el.insStamina.textContent = `${Math.round(detail.stamina || 0)}%${detail.sprinting ? " ⚡" : ""}`;
    const mat = detail.maturity !== undefined ? detail.maturity : 1.0;
    const stageStr = mat >= 1.0 ? "Adult" : `Juv ${Math.round(mat * 100)}%`;
    el.insStage.textContent = `${stageStr} · ${(detail.body_size || 1).toFixed(2)}×`;
    el.insFk.textContent = `${detail.food_eaten} / ${detail.offspring}`;
    const deg = Math.round(((detail.vision_angle || 0) * 180) / Math.PI);
    el.insVision.textContent = `${deg}° r${(detail.vision_range || 0).toFixed(0)} / s${(detail.scent_range || 0).toFixed(0)}`;
    el.insCombat.textContent = `${(detail.bite_damage || 0).toFixed(0)} / ${detail.can_hide ? "Yes" : "No"}`;
    el.insMetab.textContent = detail.genome.metabolism.toFixed(2);
    el.insTopo.textContent = `${detail.neurons}N (${detail.hidden}H) · ${detail.connections}E`;

    renderBrain(detail);
  }

  function renderBrain(detail) {
    const cw = brainCanvas.width;
    const ch = brainCanvas.height;
    bctx.fillStyle = "#080c11";
    bctx.fillRect(0, 0, cw, ch);

    const neuronCount = detail.genome.neuron_count || 0;
    const numInputs = detail.num_inputs || 0;
    const numOutputs = detail.num_outputs || 0;
    const hiddenStart = numInputs + numOutputs;
    const conns = detail.genome.connections || [];
    const states = detail.brain_state || [];

    const inputs = [];
    const hidden = [];
    const outputs = [];
    for (let idx = 0; idx < neuronCount; idx++) {
      const item = { idx, state: states[idx] || 0 };
      if (idx < numInputs) inputs.push(item);
      else if (idx < hiddenStart) outputs.push(item);
      else hidden.push(item);
    }

    const posByIdx = new Map();
    const layoutCol = (list, x) => {
      const count = list.length;
      for (let i = 0; i < count; i++) {
        const y = ((i + 1) / (count + 1)) * (ch - 18) + 9;
        posByIdx.set(list[i].idx, { x, y, item: list[i] });
      }
    };

    layoutCol(inputs, 56);
    if (hidden.length > 0) layoutCol(hidden, cw * 0.5);
    layoutCol(outputs, cw - 56);

    for (const c of conns) {
      const from = posByIdx.get(c.from);
      const to = posByIdx.get(c.to);
      if (!from || !to) continue;

      const mag = Math.min(1, Math.abs(c.weight) / 2.5);
      const isDelayed = c.from >= numInputs;
      bctx.strokeStyle =
        c.weight >= 0
          ? `rgba(56, 189, 248, ${0.22 + mag * 0.72})`
          : `rgba(248, 113, 113, ${0.22 + mag * 0.72})`;
      bctx.lineWidth = 0.75 + mag * 1.9;
      bctx.setLineDash(isDelayed ? [4, 3] : []);

      bctx.beginPath();
      if (c.from === c.to) {
        bctx.arc(from.x, from.y - 10, 6.5, 0, Math.PI * 2);
      } else {
        bctx.moveTo(from.x, from.y);
        bctx.lineTo(to.x, to.y);
      }
      bctx.stroke();
    }
    bctx.setLineDash([]);

    bctx.font = "9.5px ui-monospace, monospace";
    bctx.textBaseline = "middle";

    for (const [idx, p] of posByIdx.entries()) {
      const act = Math.max(-1, Math.min(1, p.item.state));
      const fill =
        act >= 0
          ? `rgb(${Math.round(30 + act * 40)}, ${Math.round(80 + act * 140)}, ${Math.round(120 + act * 130)})`
          : `rgb(${Math.round(100 - act * 145)}, 50, 70)`;

      bctx.fillStyle = fill;
      bctx.strokeStyle = "#e6edf3";
      bctx.lineWidth = 1.1;
      bctx.beginPath();
      bctx.arc(p.x, p.y, 4.8, 0, Math.PI * 2);
      bctx.fill();
      bctx.stroke();

      if (idx < numInputs) {
        const label = (detail.input_names && detail.input_names[idx]) || `in${idx}`;
        bctx.fillStyle = "#8b9bb0";
        bctx.textAlign = "right";
        bctx.fillText(label.slice(0, 7), p.x - 8, p.y);
      } else if (idx < hiddenStart) {
        const outIdx = idx - numInputs;
        const label = (detail.output_names && detail.output_names[outIdx]) || `out${outIdx}`;
        bctx.fillStyle = "#8b9bb0";
        bctx.textAlign = "left";
        bctx.fillText(label, p.x + 8, p.y);
      }
    }
  }

  async function pollOnce() {
    if (inFlight) return;
    inFlight = true;
    try {
      const res = await fetch("/api/snapshot");
      if (!res.ok) return;
      const snap = await res.json();
      latestSnapshot = snap;
      updateUI(snap);
      renderWorld(snap);
      renderTernary(snap);
      renderChart();
      if (selectedOrgID) await fetchSelectedOrganism();
    } catch (err) {
      console.error("snapshot poll error:", err);
    } finally {
      inFlight = false;
    }
  }

  pollOnce();
  setInterval(pollOnce, 65);
})();
