(() => {
  const worldCanvas = document.getElementById("world-canvas");
  const wctx = worldCanvas.getContext("2d");

  // Cached procedural textures so each environment feature reads clearly with zero per-frame allocs.
  const worldPatterns = (() => {
    const makePat = (size, draw) => {
      const c = document.createElement("canvas");
      c.width = size;
      c.height = size;
      draw(c.getContext("2d"), size);
      return wctx.createPattern(c, "repeat");
    };
    return {
      oasis: makePat(22, (ctx) => {
        ctx.fillStyle = "rgba(74, 222, 128, 0.20)";
        ctx.beginPath();
        ctx.arc(5, 6, 1.5, 0, Math.PI * 2);
        ctx.arc(16, 15, 1.3, 0, Math.PI * 2);
        ctx.arc(15, 5, 1.0, 0, Math.PI * 2);
        ctx.fill();
      }),
      cover: makePat(18, (ctx, s) => {
        ctx.strokeStyle = "rgba(148, 163, 184, 0.06)";
        ctx.lineWidth = 1.0;
        ctx.beginPath();
        ctx.moveTo(0, s);
        ctx.lineTo(s, 0);
        ctx.moveTo(0, 0);
        ctx.lineTo(s, s);
        ctx.stroke();
      }),
      rock: makePat(20, (ctx) => {
        ctx.fillStyle = "rgba(148, 163, 184, 0.14)";
        ctx.fillRect(2, 4, 4, 2);
        ctx.fillRect(11, 13, 5, 2);
        ctx.fillStyle = "rgba(15, 23, 42, 0.35)";
        ctx.fillRect(8, 5, 4, 3);
        ctx.fillRect(1, 15, 4, 2);
      }),
      hazardStatic: makePat(14, (ctx, s) => {
        ctx.strokeStyle = "rgba(248, 113, 113, 0.38)";
        ctx.lineWidth = 2.6;
        ctx.beginPath();
        ctx.moveTo(-2, s + 2);
        ctx.lineTo(s + 2, -2);
        ctx.moveTo(-2, 2);
        ctx.lineTo(2, -2);
        ctx.moveTo(s - 2, s + 2);
        ctx.lineTo(s + 2, s - 2);
        ctx.stroke();
      }),
      hazardPulse: makePat(16, (ctx, s) => {
        ctx.strokeStyle = "rgba(251, 113, 133, 0.24)";
        ctx.lineWidth = 1.6;
        ctx.beginPath();
        ctx.arc(s * 0.5, s * 0.5, 4.5, 0, Math.PI * 2);
        ctx.stroke();
      }),
    };
  })();
  const ternaryCanvas = document.getElementById("ternary-canvas");
  const tctx = ternaryCanvas.getContext("2d");
  const chartCanvas = document.getElementById("chart-canvas");
  const cctx = chartCanvas.getContext("2d");
  const brainCanvas = document.getElementById("brain-canvas");
  const brainModalCanvas = document.getElementById("brain-modal-canvas");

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
    weatherPill: document.getElementById("weather-pill"),
    coldPill: document.getElementById("cold-pill"),
    statusPill: document.getElementById("status-pill"),
    btnToggle: document.getElementById("btn-toggle"),
    btnStep1: document.getElementById("btn-step-1"),
    btnStep10: document.getElementById("btn-step-10"),
    btnCones: document.getElementById("btn-cones"),
    btnAutoRestart: document.getElementById("btn-auto-restart"),
    btnReset: document.getElementById("btn-reset"),
    btnZoomIn: document.getElementById("btn-zoom-in"),
    btnZoomOut: document.getElementById("btn-zoom-out"),
    btnZoomReset: document.getElementById("btn-zoom-reset"),
    speedControl: document.getElementById("speed-control"),
    btnTpsDown: document.getElementById("btn-tps-down"),
    btnTpsUp: document.getElementById("btn-tps-up"),
    tpsSlider: document.getElementById("tps-slider"),
    tpsInput: document.getElementById("tps-input"),
    btnAutoTPS: document.getElementById("btn-auto-tps"),
    tick: document.getElementById("m-tick"),
    tps: document.getElementById("m-tps"),
    pop: document.getElementById("m-pop"),
    oasisFert: document.getElementById("m-oasis-fert"),
    plants: document.getElementById("m-plants"),
    corpses: document.getElementById("m-corpses"),
    maxGen: document.getElementById("m-max-gen"),
    oldest: document.getElementById("m-oldest"),
    speciesCards: document.getElementById("species-cards"),
    dietMeanLabel: document.getElementById("diet-mean-label"),
    deathWindowLabel: document.getElementById("death-window-label"),
    deathBreakdown: document.getElementById("death-breakdown"),
    chartModeTabs: document.getElementById("chart-mode-tabs"),
    chartLegendNiches: document.getElementById("chart-legend-niches"),
    chartLegendOrigins: document.getElementById("chart-legend-origins"),
    chartSeedCount: document.getElementById("chart-seed-count"),
    chartForkCount: document.getElementById("chart-fork-count"),
    lineageHelpBtn: document.getElementById("lineage-help-btn"),
    lineageOriginSummary: document.getElementById("lineage-origin-summary"),
    lineageFilterTabs: document.getElementById("lineage-filter-tabs"),
    btnForksOnly: document.getElementById("btn-forks-only"),
    btnClearLineage: document.getElementById("btn-clear-lineage"),
    lineageTbody: document.getElementById("lineage-tbody"),
    recentForksCount: document.getElementById("recent-forks-count"),
    recentForksList: document.getElementById("recent-forks-list"),
    btnClearSel: document.getElementById("btn-clear-selection"),
    insEmpty: document.getElementById("inspector-empty"),
    insBody: document.getElementById("inspector-body"),
    insId: document.getElementById("ins-id"),
    insNichePill: document.getElementById("ins-niche-pill"),
    insBarH: document.getElementById("ins-bar-h"),
    insBarC: document.getElementById("ins-bar-c"),
    insBarP: document.getElementById("ins-bar-p"),
    insDietText: document.getElementById("ins-diet-text"),
    insLineageCard: document.getElementById("ins-lineage-card"),
    insOriginBadge: document.getElementById("ins-origin-badge"),
    insOriginReason: document.getElementById("ins-origin-reason"),
    insOriginDetail: document.getElementById("ins-origin-detail"),
    insDriftMeters: document.getElementById("ins-drift-meters"),
    insDriftDietFill: document.getElementById("ins-drift-diet-fill"),
    insDriftDietVal: document.getElementById("ins-drift-diet-val"),
    insDriftGenomeFill: document.getElementById("ins-drift-genome-fill"),
    insDriftGenomeVal: document.getElementById("ins-drift-genome-val"),
    insDriftTop: document.getElementById("ins-drift-top"),
    insLineage: document.getElementById("ins-lineage"),
    insGen: document.getElementById("ins-gen"),
    insAge: document.getElementById("ins-age"),
    insEnergy: document.getElementById("ins-energy"),
    insSize: document.getElementById("ins-size"),
    insColor: document.getElementById("ins-color"),
    insCombat: document.getElementById("ins-combat"),
    insVision: document.getElementById("ins-vision"),
    insLife: document.getElementById("ins-life"),
    insMetab: document.getElementById("ins-metab"),
    insMeals: document.getElementById("ins-meals"),
    insKids: document.getElementById("ins-kids"),
    insLearn: document.getElementById("ins-learn"),
    insTopo: document.getElementById("ins-topo"),
    insShelter: document.getElementById("ins-shelter"),
    brainCanvasWrap: document.getElementById("brain-canvas-wrap"),
    brainActionStrip: document.getElementById("brain-action-strip"),
    brainDetailCard: document.getElementById("brain-detail-card"),
    btnFreezeBrain: document.getElementById("btn-freeze-brain"),
    brainFreezeTag: document.getElementById("brain-freeze-tag"),
    brainFilterTabs: document.getElementById("brain-filter-tabs"),
    btnExpandBrain: document.getElementById("btn-expand-brain"),
    brainModal: document.getElementById("brain-modal"),
    brainModalBackdrop: document.getElementById("brain-modal-backdrop"),
    brainModalMeta: document.getElementById("brain-modal-meta"),
    brainModalFreezeTag: document.getElementById("brain-modal-freeze-tag"),
    btnModalFreezeBrain: document.getElementById("btn-modal-freeze-brain"),
    brainModalActionStrip: document.getElementById("brain-modal-action-strip"),
    brainModalFilterTabs: document.getElementById("brain-modal-filter-tabs"),
    btnCloseBrainModal: document.getElementById("btn-close-brain-modal"),
    brainModalCanvasWrap: document.getElementById("brain-modal-canvas-wrap"),
    brainModalDetailCard: document.getElementById("brain-modal-detail-card"),
  };

  let latestSnapshot = null;
  let latestOrgDetail = null;
  let selectedOrgID = null;
  let highlightedLineageID = null;
  let highlightedNiche = null;
  let inspectSeq = 0;
  let inspectInFlightID = null;
  let lastDeathSig = "";
  let lastRecentForksSig = "";
  let showAllCones = false;
  let chartMode = "abs";
  let lineageFilter = "balanced";
  let forksOnly = false;
  const lineageDataByKey = new Map();
  let recentForksCache = [];
  let brainFilter = "all";
  const LEARNED_HIGHLIGHT_MIN_DELTA = 0.01;
  const LEARNED_HABIT_LIST_MIN_DELTA = 0.005;
  let brainViewFrozen = false;
  let frozenBrainDetail = null;
  let frozenBrainTick = null;
  let frozenOrgDied = false;
  let brainModalOpen = false;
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

  function bodyRGB(o) {
    if (o && o.color_r !== undefined && o.color_g !== undefined && o.color_b !== undefined) {
      const r = Math.round(Math.max(0, Math.min(1, o.color_r)) * 255);
      const g = Math.round(Math.max(0, Math.min(1, o.color_g)) * 255);
      const b = Math.round(Math.max(0, Math.min(1, o.color_b)) * 255);
      return [r, g, b];
    }
    return dietRGB(o ? o.herbivory : 1, o ? o.carrion : 0, o ? o.carnivory : 0);
  }

  function bodyColor(o, alpha = 1.0) {
    const [r, g, b] = bodyRGB(o);
    return `rgba(${r}, ${g}, ${b}, ${alpha})`;
  }

  function rgbHex(r, g, b) {
    const h = (v) => Math.max(0, Math.min(255, Math.round(v))).toString(16).padStart(2, "0");
    return `#${h(r)}${h(g)}${h(b)}`;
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
    const isOrigins = chartMode === "origins";
    if (el.chartLegendNiches) el.chartLegendNiches.classList.toggle("hidden", isOrigins);
    if (el.chartLegendOrigins) el.chartLegendOrigins.classList.toggle("hidden", !isOrigins);
    renderChart();
  });

  el.lineageFilterTabs.addEventListener("click", (evt) => {
    const btn = evt.target.closest("[data-niche]");
    if (!btn) return;
    lineageFilter = btn.dataset.niche;
    for (const b of el.lineageFilterTabs.querySelectorAll(".tab-btn")) {
      b.classList.toggle("active", b === btn);
    }
    if (latestSnapshot) renderLineages(latestSnapshot.stats, true);
  });

  if (el.btnForksOnly) {
    el.btnForksOnly.addEventListener("click", () => {
      forksOnly = !forksOnly;
      el.btnForksOnly.classList.toggle("active", forksOnly);
      if (latestSnapshot) renderLineages(latestSnapshot.stats, true);
    });
  }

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
        lastRecentForksSig = "";
        selectedOrgID = null;
        highlightedLineageID = null;
        highlightedNiche = null;
        el.lineageTbody.innerHTML = "";
        el.btnClearLineage.classList.add("hidden");
        renderRecentForks([]);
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
  el.btnAutoRestart.addEventListener("click", () => sendControl({ action: "auto_restart" }));
  el.btnReset.addEventListener("click", () => {
    const tick = latestSnapshot ? latestSnapshot.tick.toLocaleString() : "0";
    const pop = latestSnapshot && latestSnapshot.stats ? latestSnapshot.stats.population.toLocaleString() : "0";
    if (!window.confirm(`Reset the simulation?\n\nCurrent run is at tick ${tick} with ${pop} organisms. A fresh run will start from tick 0.`)) {
      return;
    }
    sendControl({ action: "reset" });
  });

  const TPS_MIN = 1;
  const TPS_SLIDER_MAX = 120;
  const TPS_HARD_MAX = 240;
  const TPS_SLIDER_STEPS = 1000;
  let currentTargetTPS = 30;
  let tpsSendTimer = null;

  function clampTPSVal(v) {
    const n = Math.round(Number(v));
    if (!Number.isFinite(n)) return currentTargetTPS;
    return Math.max(TPS_MIN, Math.min(TPS_HARD_MAX, n));
  }

  function sliderToTPS(pos) {
    const frac = Math.max(0, Math.min(1, Number(pos) / TPS_SLIDER_STEPS));
    return Math.max(TPS_MIN, Math.min(TPS_SLIDER_MAX, Math.round(Math.pow(TPS_SLIDER_MAX, frac))));
  }

  function tpsToSlider(tps) {
    const clamped = Math.max(TPS_MIN, Math.min(TPS_SLIDER_MAX, Number(tps) || TPS_MIN));
    return Math.round((Math.log(clamped) / Math.log(TPS_SLIDER_MAX)) * TPS_SLIDER_STEPS);
  }

  function applyTPS(tps, { syncSlider = true, syncInput = true, immediate = true } = {}) {
    const next = clampTPSVal(tps);
    currentTargetTPS = next;
    if (syncSlider && el.tpsSlider) el.tpsSlider.value = String(tpsToSlider(next));
    if (syncInput && el.tpsInput) el.tpsInput.value = String(next);
    if (immediate) {
      if (tpsSendTimer) {
        clearTimeout(tpsSendTimer);
        tpsSendTimer = null;
      }
      sendControl({ action: "speed", tps: next });
    } else if (!tpsSendTimer) {
      tpsSendTimer = setTimeout(() => {
        tpsSendTimer = null;
        sendControl({ action: "speed", tps: currentTargetTPS });
      }, 80);
    }
  }

  el.tpsSlider.addEventListener("input", () => {
    const tps = sliderToTPS(el.tpsSlider.value);
    applyTPS(tps, { syncSlider: false, syncInput: true, immediate: false });
  });
  el.tpsSlider.addEventListener("change", () => {
    const tps = sliderToTPS(el.tpsSlider.value);
    applyTPS(tps, { syncSlider: true, syncInput: true, immediate: true });
  });

  if (el.btnAutoTPS) {
    el.btnAutoTPS.addEventListener("click", () => sendControl({ action: "auto_tps" }));
  }

  if (el.btnTpsDown) {
    el.btnTpsDown.addEventListener("click", (evt) => {
      const step = evt.shiftKey ? 10 : 1;
      applyTPS(currentTargetTPS - step);
    });
  }
  if (el.btnTpsUp) {
    el.btnTpsUp.addEventListener("click", (evt) => {
      const step = evt.shiftKey ? 10 : 1;
      applyTPS(currentTargetTPS + step);
    });
  }
  if (el.tpsInput) {
    el.tpsInput.addEventListener("change", () => {
      applyTPS(el.tpsInput.value);
    });
    el.tpsInput.addEventListener("keydown", (evt) => {
      if (evt.key === "Enter") {
        evt.preventDefault();
        applyTPS(el.tpsInput.value);
        el.tpsInput.blur();
      }
    });
  }
  if (el.speedControl) {
    el.speedControl.addEventListener("wheel", (evt) => {
      evt.preventDefault();
      const step = evt.shiftKey ? 10 : 1;
      applyTPS(currentTargetTPS + (evt.deltaY < 0 ? step : -step));
    }, { passive: false });
  }

  el.btnClearSel.addEventListener("click", () => {
    selectedOrgID = null;
    inspectSeq++;
    renderInspector(null);
    if (latestSnapshot) renderWorld(latestSnapshot);
  });

  el.btnClearLineage.addEventListener("click", () => {
    highlightedLineageID = null;
    highlightedNiche = null;
    el.btnClearLineage.classList.add("hidden");
    if (latestSnapshot) {
      renderSpeciesCards(speciesMap(latestSnapshot.stats));
      renderLineages(latestSnapshot.stats);
      renderRecentForks(latestSnapshot.recent_forks || []);
      renderWorld(latestSnapshot);
      renderTernary(latestSnapshot);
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
      inspectSeq++;
      renderInspector(null);
    } else {
      fetchSelectedOrganism(true);
    }
    renderWorld(latestSnapshot);
  });

  async function fetchSelectedOrganism(force = false, triedIDs = null) {
    if (!selectedOrgID) return;
    if (!force && inspectInFlightID === selectedOrgID) return;
    const reqID = selectedOrgID;
    const seq = ++inspectSeq;
    inspectInFlightID = reqID;
    try {
      const res = await fetch(`/api/organism?id=${reqID}`);
      if (seq !== inspectSeq || selectedOrgID !== reqID) return;
      if (!res.ok) {
        if (res.status === 404) {
          if (brainViewFrozen && frozenBrainDetail && frozenBrainDetail.id === reqID) {
            // Keep the frozen brain snapshot open until the user unfreezes or selects something else.
            frozenOrgDied = true;
            latestOrgDetail = null;
            selectedOrgID = null;
            updateBrainFreezeUI();
            renderAllBrainViews(frozenBrainDetail);
            return;
          }
          // If a lineage or niche is highlighted, seamlessly follow the next living member.
          if (highlightedLineageID !== null || highlightedNiche !== null) {
            const seen = triedIDs ? new Set(triedIDs) : new Set();
            seen.add(reqID);
            const nextRep = pickRepresentativeOrganism(highlightedLineageID, highlightedNiche, seen);
            if (nextRep) {
              selectedOrgID = nextRep.id;
              inspectInFlightID = null;
              return fetchSelectedOrganism(true, seen);
            }
          }
          el.insEmpty.textContent = `Organism #${reqID} died.`;
          el.insEmpty.classList.remove("hidden");
          el.insBody.classList.add("hidden");
          latestOrgDetail = null;
          if (brainModalOpen) closeBrainModal();
          selectedOrgID = null;
        }
        return;
      }
      const detail = await res.json();
      if (seq !== inspectSeq || selectedOrgID !== reqID) return;
      renderInspector(detail);
    } catch (err) {
      console.error("inspect failed:", err);
    } finally {
      if (seq === inspectSeq && inspectInFlightID === reqID) {
        inspectInFlightID = null;
      }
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

    const cold = snap.ambient_cold !== undefined ? snap.ambient_cold : 0;
    const temp = Math.max(0, Math.min(1, 1 - cold));
    const tempLabel = temp <= 0.40 ? `❄ Freeze ${temp.toFixed(2)}` : temp <= 0.80 ? `〰 Cool ${temp.toFixed(2)}` : `☀ Warm ${temp.toFixed(2)}`;
    const tempCls = temp <= 0.40 ? "cold-freezing" : temp <= 0.80 ? "cold-cool" : "cold-mild";
    el.coldPill.textContent = tempLabel;
    el.coldPill.className = `pill ${tempCls}`;

    el.statusPill.textContent = snap.paused ? "Paused" : "Running";
    el.statusPill.className = `pill ${snap.paused ? "paused" : "running"}`;
    el.btnToggle.textContent = snap.paused ? "Play" : "Pause";
    if (el.btnAutoRestart) {
      const enabled = Boolean(snap.auto_restart);
      const count = snap.auto_restart_count || 0;
      el.btnAutoRestart.textContent = enabled
        ? (count > 0 ? `Auto-Restart: On (${count})` : "Auto-Restart: On")
        : "Auto-Restart: Off";
      el.btnAutoRestart.classList.toggle("active", enabled);
    }

    if (el.btnAutoTPS) {
      const autoOn = Boolean(snap.auto_tps);
      const cpuStr = typeof snap.cpu_pct === "number" ? `${Math.round(snap.cpu_pct)}%` : "—";
      const tempStr = snap.cpu_temp_c > 0 ? ` · ${snap.cpu_temp_c.toFixed(0)}°C` : "";
      const syncStr = snap.cluster_tps_cap > 0
        ? ` · cluster sync ≤ ${snap.cluster_tps_cap} tps (${snap.cluster_tps_peer || "peer"})`
        : "";
      el.btnAutoTPS.classList.toggle("active", autoOn);
      el.btnAutoTPS.textContent = autoOn ? `Auto ${cpuStr}` : "Auto";
      el.btnAutoTPS.title = `Auto-TPS: ${autoOn ? "On" : "Off"} · CPU ${cpuStr}${tempStr}${syncStr} (target 55–75%, max 68°C). Click to toggle; dragging the slider switches to manual.`;
    }

    if (document.activeElement !== el.tpsSlider && document.activeElement !== el.tpsInput) {
      currentTargetTPS = snap.target_tps;
      el.tpsSlider.value = String(tpsToSlider(snap.target_tps));
      if (el.tpsInput) el.tpsInput.value = String(snap.target_tps);
    }

    const s = snap.stats;
    el.tick.textContent = snap.tick.toLocaleString();
    el.tps.textContent = snap.actual_tps.toFixed(1);
    el.pop.textContent = s.population.toLocaleString();
    const avgFertPct = Math.round((snap.avg_oasis_fertility || 0) * 100);
    el.oasisFert.textContent = `${avgFertPct}%`;
    el.plants.textContent = s.food_count.toLocaleString();
    el.corpses.textContent = (s.corpse_count || 0).toLocaleString();
    el.maxGen.textContent = `g${s.max_generation}`;
    el.oldest.textContent = `${s.oldest_age.toLocaleString()}t`;
    el.dietMeanLabel.textContent = `H ${Math.round((s.avg_herbivory || 0) * 100)}% · C ${Math.round((s.avg_carrion || 0) * 100)}% · P ${Math.round((s.avg_carnivory || 0) * 100)}%`;

    const seedCount = s.seed_lineages !== undefined ? s.seed_lineages : s.distinct_lineages || 0;
    const forkCount = s.forked_lineages || 0;
    if (el.lineageOriginSummary) {
      el.lineageOriginSummary.textContent = `${seedCount.toLocaleString()} starter · ${forkCount.toLocaleString()} fork`;
    }
    if (el.chartSeedCount) el.chartSeedCount.textContent = seedCount.toLocaleString();
    if (el.chartForkCount) el.chartForkCount.textContent = forkCount.toLocaleString();

    const spMap = speciesMap(s);
    if (snap.tick !== lastRecordedTick) {
      if (snap.tick < lastRecordedTick) {
        history.length = 0;
        lastRecentForksSig = "";
        selectedOrgID = null;
        highlightedLineageID = null;
        highlightedNiche = null;
        el.btnClearLineage.classList.add("hidden");
        if (brainViewFrozen && frozenBrainDetail) {
          frozenOrgDied = true;
          latestOrgDetail = null;
          updateBrainFreezeUI();
          renderAllBrainViews(frozenBrainDetail);
        } else {
          renderInspector(null);
        }
      }
      lastRecordedTick = snap.tick;
      const point = {
        tick: snap.tick,
        counts: {},
        lineages: {},
        seedLineages: seedCount,
        forkedLineages: forkCount,
        deaths: {},
      };
      for (const n of NICHES) {
        const sp = spMap[n];
        point.counts[n] = sp ? sp.count : 0;
        point.lineages[n] = sp ? sp.lineages : 0;
        point.deaths[n] = sp && sp.deaths_by_cause
          ? { starvation: 0, predation: 0, old_age: 0, ...sp.deaths_by_cause }
          : { starvation: 0, predation: 0, old_age: 0 };
      }
      point.deathsAll = s.deaths_by_cause
        ? { starvation: 0, predation: 0, old_age: 0, ...s.deaths_by_cause }
        : { starvation: 0, predation: 0, old_age: 0 };
      history.push(point);
      if (history.length > MAX_HISTORY) history.shift();
    }

    renderSpeciesCards(spMap);
    renderDeathBreakdown(s, spMap);
    renderLineages(s);
    renderRecentForks(snap.recent_forks || []);
  }

  function isOrgHighlighted(o) {
    if (highlightedLineageID !== null) {
      return o.lineage_id === highlightedLineageID && (!highlightedNiche || o.niche === highlightedNiche);
    }
    return highlightedNiche !== null && o.niche === highlightedNiche;
  }

  function hasHighlight() {
    return highlightedLineageID !== null || highlightedNiche !== null;
  }

  // Delegate clicks on species cards so polling updates never swallow clicks.
  el.speciesCards.addEventListener("click", (evt) => {
    const card = evt.target.closest(".species-card[data-niche]");
    if (!card) return;
    const niche = card.dataset.niche;
    if (highlightedLineageID === null && highlightedNiche === niche) {
      highlightedNiche = null;
      selectedOrgID = null;
      inspectSeq++;
      el.btnClearLineage.classList.add("hidden");
      renderInspector(null);
    } else {
      highlightedLineageID = null;
      highlightedNiche = niche;
      el.btnClearLineage.classList.remove("hidden");
      const rep = pickRepresentativeOrganism(null, niche);
      if (rep) {
        selectedOrgID = rep.id;
        if (el.insBody.classList.contains("hidden")) {
          el.insEmpty.textContent = `Loading ${NICHE_META[niche].label} #${rep.id}...`;
        }
        fetchSelectedOrganism(true);
      } else {
        selectedOrgID = null;
        inspectSeq++;
        el.insEmpty.textContent = `No living ${NICHE_META[niche].label} organisms right now.`;
        el.insEmpty.classList.remove("hidden");
        el.insBody.classList.add("hidden");
      }
    }
    if (latestSnapshot) {
      renderSpeciesCards(speciesMap(latestSnapshot.stats));
      renderLineages(latestSnapshot.stats);
      renderRecentForks(latestSnapshot.recent_forks || []);
      renderWorld(latestSnapshot);
      renderTernary(latestSnapshot);
    }
  });

  const SPECIES_ROW_HELP = {
    head: {
      herbivore: { title: "Herbivore Niche", desc: "Organisms with ≥55% Herbivory (plant digestion)." },
      scavenger: { title: "Scavenger Niche", desc: "Organisms with ≥55% Carrion affinity (carcass digestion)." },
      predator: { title: "Predator Niche", desc: "Organisms with ≥55% Carnivory (mandible bite & fresh meat digestion)." },
      omnivore: { title: "Omnivore Niche", desc: "Generalists with <55% on all three diet axes — able to mix plants, corpses, and hunting." },
    },
    lineages: {
      title: "Lineages",
      desc: "Distinct surviving lineages in this niche — combining original starters and newly forked branches that diverged in diet or morphology.",
    },
    maxGen: {
      title: "Max Generation",
      desc: "Highest evolutionary generation reached by any living organism in this niche.",
    },
    cover: {
      title: "In Cover",
      desc: "Percentage of living organisms in this niche currently sheltered inside Cover zones (blocks sight, cuts chill & metabolism).",
    },
    fov: {
      title: "Vision FOV",
      desc: "Average compound-eye field of view. Narrower eyes see farther; wider eyes spot threats all around.",
    },
    size: {
      title: "Body Size",
      desc: "Average body-size multiplier (uncapped; naturally bounded by allometry). Larger bodies store more energy, live longer, chill slower, and bite harder, at higher upkeep.",
    },
    energy: {
      title: "Avg Energy",
      desc: "Mean current energy reserve across living organisms in this niche.",
    },
    age: {
      title: "Avg Age",
      desc: "Mean age in ticks of living organisms in this niche (~32,000 ticks ≈ 1 full year).",
    },
    brain: {
      title: "Avg Brain",
      desc: "Mean neurons (N), synapses/edges (E), and 1-tick recurrent feedback/self-memory synapses (↻) per brain in this niche. Baseline starts at 31N (28 inputs + 3 outputs + 0 hidden).",
    },
    births: {
      title: "Births",
      desc: "Cumulative asexual births in this niche.",
    },
    deaths: {
      title: "Deaths",
      desc: "Cumulative deaths in this niche. See Causes of Death below for the Starve / Predation / Old Age breakdown.",
    },
  };

  function createSpeciesCard(n) {
    const card = document.createElement("div");
    card.dataset.niche = n;
    card.className = `species-card ${n}`;

    const head = document.createElement("div");
    head.className = "species-card-head";
    head.dataset.helpKey = "head";
    const name = document.createElement("span");
    name.className = `species-name ${n}`;
    name.textContent = NICHE_META[n].label;
    const pop = document.createElement("span");
    pop.className = "species-pop mono";
    const popNum = document.createTextNode("");
    const popShare = document.createElement("span");
    popShare.className = "muted";
    pop.append(popNum, popShare);
    head.append(name, pop);
    card.appendChild(head);

    const makeRow = (label, helpKey) => {
      const row = document.createElement("div");
      row.className = "species-row";
      row.dataset.helpKey = helpKey;
      const k = document.createElement("span");
      k.className = "k";
      k.textContent = label;
      const v = document.createElement("span");
      v.className = "mono";
      row.append(k, v);
      card.appendChild(row);
      return v;
    };

    card._refs = {
      popNum,
      popShare,
      lineages: makeRow("Lineages", "lineages"),
      maxGen: makeRow("Max Gen", "maxGen"),
      cover: makeRow("In Cover", "cover"),
      fov: makeRow("Vision FOV", "fov"),
      size: makeRow("Body Size", "size"),
      energy: makeRow("Avg Energy", "energy"),
      age: makeRow("Avg Age", "age"),
      brain: makeRow("Brain", "brain"),
      births: makeRow("Births", "births"),
      deaths: makeRow("Deaths", "deaths"),
    };
    return card;
  }

  function renderSpeciesCards(spMap) {
    for (const n of NICHES) {
      let card = el.speciesCards.querySelector(`.species-card[data-niche="${n}"]`);
      if (!card) {
        card = createSpeciesCard(n);
        el.speciesCards.appendChild(card);
      }
      card.classList.toggle("active", highlightedLineageID === null && highlightedNiche === n);

      const sp = spMap[n] || {
        niche: n,
        count: 0,
        share: 0,
        lineages: 0,
        max_generation: 0,
        avg_age: 0,
        avg_energy: 0,
        avg_body_size: 0,
        avg_vision_deg: 0,
        avg_eye_angle_deg: 0,
        avg_neurons: 0,
        avg_connections: 0,
        total_births: 0,
        total_deaths: 0,
        in_safe: 0,
      };
      const sharePct = Math.round((sp.share || 0) * 100);
      const coverPct = sp.count > 0 ? Math.round(((sp.in_safe || 0) / sp.count) * 100) : 0;
      const r = card._refs;
      const setText = (node, val) => {
        if (node.textContent !== val) node.textContent = val;
      };
      const popStr = `${sp.count.toLocaleString()} `;
      if (r.popNum.nodeValue !== popStr) r.popNum.nodeValue = popStr;
      setText(r.popShare, `(${sharePct}%)`);
      setText(r.lineages, String(sp.lineages));
      setText(r.maxGen, `g${sp.max_generation}`);
      setText(r.cover, `${coverPct}%`);
      setText(r.fov, `${Math.round(sp.avg_vision_deg || 0)}° @ ±${Math.round(sp.avg_eye_angle_deg || 0)}°`);
      setText(r.size, `${(sp.avg_body_size || 0).toFixed(2)}×`);
      setText(r.energy, String(Math.round(sp.avg_energy || 0)));
      setText(r.age, `${Math.round(sp.avg_age || 0).toLocaleString()}t`);
      const recAvg = sp.avg_recurrent || 0;
      const recPart = recAvg >= 0.05 ? ` · ${recAvg.toFixed(1)}↻` : "";
      setText(r.brain, `${(sp.avg_neurons || 0).toFixed(1)}N · ${(sp.avg_connections || 0).toFixed(0)}E${recPart}`);
      setText(r.births, sp.total_births.toLocaleString());
      setText(r.deaths, sp.total_deaths.toLocaleString());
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

    const frag = [];
    for (const row of rows) {
      const t = {
        starvation: row.total.starvation || 0,
        predation: row.total.predation || 0,
        old_age: row.total.old_age || 0,
      };
      const sumAll = t.starvation + t.predation + t.old_age;

      let b = t;
      if (oldest && newest) {
        const oldD = row.key === "all" ? oldest.deathsAll : oldest.deaths[row.key];
        const newD = row.key === "all" ? newest.deathsAll : newest.deaths[row.key];
        const dS = newD.starvation - oldD.starvation;
        const dP = newD.predation - oldD.predation;
        const dA = newD.old_age - oldD.old_age;
        if (dS + dP + dA > 0) {
          b = { starvation: dS, predation: dP, old_age: dA };
        }
      }
      const bSum = b.starvation + b.predation + b.old_age;
      const wPct = (v) => (bSum > 0 ? ((v / bSum) * 100).toFixed(1) : "0");
      const totPct = (v) => (sumAll > 0 ? Math.round((v / sumAll) * 100) : 0);

      frag.push(`
        <div class="death-block">
          <div class="death-block-head">
            <span style="color:${row.color};font-weight:700">${row.label}</span>
            <span class="muted mono">${sumAll.toLocaleString()} total</span>
          </div>
          <div class="death-bar">
            <div class="bar-seg starvation" style="width:${wPct(b.starvation)}%"></div>
            <div class="bar-seg predation" style="width:${wPct(b.predation)}%"></div>
            <div class="bar-seg oldage" style="width:${wPct(b.old_age)}%"></div>
          </div>
          <div class="death-compact-nums mono">
            <span>S ${totPct(t.starvation)}%</span>
            <span>P ${totPct(t.predation)}%</span>
            <span>A ${totPct(t.old_age)}%</span>
          </div>
        </div>
      `);
    }
    const html = frag.join("");
    if (html !== lastDeathSig) {
      lastDeathSig = html;
      el.deathBreakdown.innerHTML = html;
    }
  }

  function pickRepresentativeOrganism(lineageId, niche, excludeIDs = null) {
    if (!latestSnapshot || !latestSnapshot.organisms) return null;
    let bestExact = null;
    let bestFallback = null;
    for (const o of latestSnapshot.organisms) {
      if (excludeIDs !== null) {
        if (excludeIDs instanceof Set ? excludeIDs.has(o.id) : o.id === excludeIDs) continue;
      }
      if (lineageId !== null && o.lineage_id !== lineageId) continue;
      if (lineageId !== null && (!bestFallback || o.energy > bestFallback.energy)) bestFallback = o;
      if ((!niche || o.niche === niche) && (!bestExact || o.energy > bestExact.energy)) bestExact = o;
    }
    return bestExact || bestFallback;
  }

  function handleLineageSelect(lineageId, niche) {
    const inspectorOpen = selectedOrgID !== null && !el.insBody.classList.contains("hidden");
    if (highlightedLineageID === lineageId && highlightedNiche === niche && inspectorOpen) {
      highlightedLineageID = null;
      highlightedNiche = null;
      selectedOrgID = null;
      inspectSeq++;
      el.btnClearLineage.classList.add("hidden");
      renderInspector(null);
    } else {
      highlightedLineageID = lineageId;
      highlightedNiche = niche;
      el.btnClearLineage.classList.remove("hidden");
      const rep = pickRepresentativeOrganism(lineageId, niche);
      if (rep) {
        selectedOrgID = rep.id;
        if (el.insBody.classList.contains("hidden")) {
          el.insEmpty.textContent = `Loading lineage #${lineageId} (#${rep.id})...`;
        }
        fetchSelectedOrganism(true);
      } else {
        selectedOrgID = null;
        inspectSeq++;
        el.insEmpty.textContent = `Lineage #${lineageId} has no living ${niche} organisms.`;
        el.insEmpty.classList.remove("hidden");
        el.insBody.classList.add("hidden");
      }
    }
    if (latestSnapshot) {
      renderSpeciesCards(speciesMap(latestSnapshot.stats));
      renderLineages(latestSnapshot.stats);
      renderRecentForks(latestSnapshot.recent_forks || []);
      renderWorld(latestSnapshot);
      renderTernary(latestSnapshot);
    }
  }

  // Freeze row reordering whenever the pointer is over the table (including after scrolling
  // or focusing back from another window), and select immediately on pointerdown so 65ms
  // polls can never swallow a click between mousedown and mouseup.
  let lineageHovered = false;
  const lineageTableEl = el.lineageTbody.closest("table") || el.lineageTbody;
  const markLineageHovered = () => {
    lineageHovered = true;
  };
  lineageTableEl.addEventListener("pointerenter", markLineageHovered);
  lineageTableEl.addEventListener("pointerover", markLineageHovered);
  lineageTableEl.addEventListener("pointermove", markLineageHovered);
  lineageTableEl.addEventListener("pointerleave", () => {
    lineageHovered = false;
    if (latestSnapshot) renderLineages(latestSnapshot.stats);
  });
  window.addEventListener("blur", () => {
    lineageHovered = false;
  });

  el.lineageTbody.addEventListener("pointerdown", (evt) => {
    if (evt.button !== 0) return;
    lineageHovered = true;
    const tr = evt.target.closest("tr[data-lineage-id]");
    if (!tr) return;
    evt.preventDefault();
    handleLineageSelect(Number(tr.dataset.lineageId), tr.dataset.niche);
  });

  function createLineageRow(lin) {
    const tr = document.createElement("tr");
    tr.dataset.key = `${lin.lineage_id}:${lin.niche}`;
    tr.dataset.lineageId = String(lin.lineage_id);
    tr.dataset.niche = lin.niche;

    const tdLin = document.createElement("td");
    const idCell = document.createElement("div");
    idCell.className = "lin-id-cell mono";
    const swatch = document.createElement("span");
    swatch.className = "lin-swatch";
    const idText = document.createTextNode("");
    const pill = document.createElement("span");
    idCell.append(swatch, idText, pill);
    const originLine = document.createElement("div");
    originLine.className = "lin-origin-line";
    const originTag = document.createElement("span");
    originTag.className = "lin-origin-tag seed mono";
    originLine.appendChild(originTag);
    const barWrap = document.createElement("div");
    barWrap.className = "share-bar-wrap";
    const barFill = document.createElement("div");
    barFill.className = "share-bar-fill";
    barWrap.appendChild(barFill);
    tdLin.append(idCell, originLine, barWrap);

    const tdPop = document.createElement("td");
    tdPop.className = "mono";
    const popNum = document.createTextNode("");
    const popShare = document.createElement("span");
    popShare.className = "muted";
    tdPop.append(popNum, popShare);

    const tdGen = document.createElement("td");
    tdGen.className = "mono";
    const tdDiet = document.createElement("td");
    tdDiet.className = "mono";
    const tdFov = document.createElement("td");
    tdFov.className = "mono";
    const tdBrain = document.createElement("td");
    tdBrain.className = "mono";

    tr.append(tdLin, tdPop, tdGen, tdDiet, tdFov, tdBrain);
    tr._refs = { swatch, idText, pill, originTag, barFill, popNum, popShare, tdGen, tdDiet, tdFov, tdBrain };
    return tr;
  }

  function formatShortTrail(path) {
    if (!Array.isArray(path) || path.length === 0) return "";
    return path.map((h) => h.device || h.environment || "?").join("→");
  }

  function formatFullTrail(path) {
    if (!Array.isArray(path) || path.length === 0) return "";
    return path
      .map((h) => (h.environment && h.environment !== h.device ? `${h.device} (${h.environment})` : (h.device || "?")))
      .join(" → ");
  }

  function formatOriginTag(lin) {
    const trail = formatShortTrail(lin.migration_path);
    const hasJourney = Array.isArray(lin.migration_path) && lin.migration_path.length > 1;
    if (lin.origin === "migrant") {
      return {
        cls: "lin-origin-tag migrant mono",
        text: hasJourney ? `⇄ ${trail}` : (lin.reason || "Migrant"),
      };
    }
    if (lin.origin === "fork") {
      const cls = lin.trigger === "diet" ? "lin-origin-tag fork-diet mono" : "lin-origin-tag fork-traits mono";
      const parentPart = lin.parent_lineage_id ? `↳#${lin.parent_lineage_id}` : "Fork";
      const reasonPart = lin.reason ? ` · ${lin.reason}` : "";
      const journeyPart = hasJourney ? ` · ⇄ ${trail}` : "";
      return { cls, text: `${parentPart}${reasonPart}${journeyPart}` };
    }
    return { cls: "lin-origin-tag seed mono", text: "Starter" };
  }

  function lineageBodyColor(lin) {
    if (lin && lin.avg_color_r !== undefined && lin.avg_color_g !== undefined && lin.avg_color_b !== undefined) {
      const r = Math.round(Math.max(0, Math.min(1, lin.avg_color_r)) * 255);
      const g = Math.round(Math.max(0, Math.min(1, lin.avg_color_g)) * 255);
      const b = Math.round(Math.max(0, Math.min(1, lin.avg_color_b)) * 255);
      return `rgb(${r}, ${g}, ${b})`;
    }
    // Fallback for live snapshots before backend restart: average organism body colors in this lineage.
    if (latestSnapshot && Array.isArray(latestSnapshot.organisms)) {
      let sr = 0, sg = 0, sb = 0, n = 0;
      for (const o of latestSnapshot.organisms) {
        if (o.lineage_id === lin.lineage_id && o.niche === lin.niche && o.color_r !== undefined) {
          sr += o.color_r;
          sg += o.color_g;
          sb += o.color_b;
          n++;
        }
      }
      if (n > 0) {
        return `rgb(${Math.round((sr / n) * 255)}, ${Math.round((sg / n) * 255)}, ${Math.round((sb / n) * 255)})`;
      }
    }
    return dietColor(lin.avg_herbivory || 0, lin.avg_carrion || 0, lin.avg_carnivory || 0, 1);
  }

  function updateLineageRow(tr, lin) {
    const r = tr._refs;
    const key = `${lin.lineage_id}:${lin.niche}`;
    lineageDataByKey.set(key, lin);
    const dietCol = dietColor(lin.avg_herbivory || 0, lin.avg_carrion || 0, lin.avg_carnivory || 0, 1);
    const evolvedCol = lineageBodyColor(lin);
    const sharePct = (lin.share * 100).toFixed(1);
    const meta = NICHE_META[lin.niche] || NICHE_META.omnivore;
    const dietTxt = `${Math.round((lin.avg_herbivory || 0) * 100)}/${Math.round((lin.avg_carrion || 0) * 100)}/${Math.round((lin.avg_carnivory || 0) * 100)}`;

    tr.classList.toggle("active", highlightedLineageID === lin.lineage_id && highlightedNiche === lin.niche);
    tr.classList.remove("stale");

    r.swatch.style.background = evolvedCol;
    r.swatch.style.borderColor = dietCol;
    r.swatch.title = "Evolved lineage body colour (ring = diet)";
    const idStr = `#${lin.lineage_id} `;
    if (r.idText.nodeValue !== idStr) r.idText.nodeValue = idStr;
    const pillClass = `niche-pill ${lin.niche}`;
    if (r.pill.className !== pillClass) r.pill.className = pillClass;
    if (r.pill.textContent !== meta.short) r.pill.textContent = meta.short;
    const tag = formatOriginTag(lin);
    if (r.originTag.className !== tag.cls) r.originTag.className = tag.cls;
    if (r.originTag.textContent !== tag.text) r.originTag.textContent = tag.text;
    r.barFill.style.width = `${Math.min(100, lin.share * 100)}%`;
    r.barFill.style.background = dietCol;

    const popStr = `${lin.count} `;
    if (r.popNum.nodeValue !== popStr) r.popNum.nodeValue = popStr;
    const shareStr = `(${sharePct}%)`;
    if (r.popShare.textContent !== shareStr) r.popShare.textContent = shareStr;
    const genStr = String(lin.max_generation);
    if (r.tdGen.textContent !== genStr) r.tdGen.textContent = genStr;
    if (r.tdDiet.textContent !== dietTxt) r.tdDiet.textContent = dietTxt;
    const fovStr = `${Math.round(lin.avg_vision_deg || 0)}°/±${Math.round(lin.avg_eye_angle_deg || 0)}°`;
    if (r.tdFov.textContent !== fovStr) r.tdFov.textContent = fovStr;
    const linRec = lin.avg_recurrent || 0;
    const brainStr = linRec >= 0.05
      ? `${lin.avg_neurons.toFixed(0)}/${lin.avg_connections.toFixed(0)}/${linRec.toFixed(1)}↻`
      : `${lin.avg_neurons.toFixed(0)}/${lin.avg_connections.toFixed(0)}`;
    if (r.tdBrain.textContent !== brainStr) r.tdBrain.textContent = brainStr;
    r.tdBrain.title = `Avg ${lin.avg_neurons.toFixed(1)} neurons / ${lin.avg_connections.toFixed(1)} synapses / ${linRec.toFixed(2)} recurrent loops`;
  }

  function renderLineages(stats, forceReorder = false) {
    let list;
    let source = stats.top_by_niche || stats.top_lineages || [];
    if (forksOnly) {
      source = source.filter((l) => l.origin === "fork");
    }
    if (lineageFilter === "balanced") {
      // Guarantee up to 3 rows per niche in the All tab so minority niches stay visible.
      const counts = {};
      list = [];
      for (const item of source) {
        const c = counts[item.niche] || 0;
        if (c >= 3) continue;
        counts[item.niche] = c + 1;
        list.push(item);
      }
    } else {
      list = source.filter((l) => l.niche === lineageFilter);
    }

    const existing = new Map();
    for (const tr of el.lineageTbody.querySelectorAll("tr[data-key]")) {
      existing.set(tr.dataset.key, tr);
    }

    if (lineageHovered && !forceReorder && existing.size > 0) {
      // Keep existing rows in place while hovered so nothing jumps under the pointer.
      const seenKeys = new Set();
      for (const lin of list) {
        const key = `${lin.lineage_id}:${lin.niche}`;
        seenKeys.add(key);
        let tr = existing.get(key);
        if (tr) {
          updateLineageRow(tr, lin);
        } else {
          tr = createLineageRow(lin);
          updateLineageRow(tr, lin);
          el.lineageTbody.appendChild(tr);
        }
      }
      for (const [key, tr] of existing.entries()) {
        if (!seenKeys.has(key)) {
          tr.classList.add("stale");
          tr.classList.toggle(
            "active",
            highlightedLineageID === Number(tr.dataset.lineageId) && highlightedNiche === tr.dataset.niche,
          );
        }
      }
      return;
    }

    if (list.length === 0) {
      const emptyMsg = forksOnly
        ? "No surviving forked lineages in this niche yet."
        : "No surviving lineages in this niche yet.";
      el.lineageTbody.innerHTML = `<tr><td colspan="6" class="muted" style="text-align:center;padding:0.6rem">${emptyMsg}</td></tr>`;
      return;
    }

    // Remove placeholder row if present.
    const placeholder = el.lineageTbody.querySelector("tr:not([data-key])");
    if (placeholder) placeholder.remove();

    const keepKeys = new Set();
    let prev = null;
    for (const lin of list) {
      const key = `${lin.lineage_id}:${lin.niche}`;
      keepKeys.add(key);

      let tr = existing.get(key);
      if (!tr) {
        tr = createLineageRow(lin);
      }
      updateLineageRow(tr, lin);

      const expectedNext = prev ? prev.nextElementSibling : el.lineageTbody.firstElementChild;
      if (tr !== expectedNext) {
        el.lineageTbody.insertBefore(tr, expectedNext);
      }
      prev = tr;
    }

    for (const [key, tr] of existing.entries()) {
      if (!keepKeys.has(key)) tr.remove();
    }
  }

  function renderRecentForks(forks) {
    if (!el.recentForksList || !el.recentForksCount) return;
    recentForksCache = forks || [];
    const total = recentForksCache.length;
    el.recentForksCount.textContent = String(total);

    const recent = recentForksCache.slice(-8).reverse();
    const sig = recent.map((f) => `${f.lineage_id}:${f.established_tick}:${highlightedLineageID === f.lineage_id ? 1 : 0}`).join("|");
    if (sig === lastRecentForksSig) return;
    lastRecentForksSig = sig;

    if (recent.length === 0) {
      el.recentForksList.innerHTML = `<div class="muted recent-forks-empty">No forked lineages established yet (needs ≥3 pop or +2 gen).</div>`;
      return;
    }

    el.recentForksList.innerHTML = recent
      .map((f, idx) => {
        const meta = NICHE_META[f.niche] || NICHE_META.omnivore;
        const tagCls = f.trigger === "diet" ? "lin-origin-tag fork-diet mono" : "lin-origin-tag fork-traits mono";
        const activeCls = highlightedLineageID === f.lineage_id ? " active" : "";
        return `
          <div class="recent-fork-item${activeCls}" data-fork-idx="${idx}" data-lineage-id="${f.lineage_id}" data-niche="${escHtml(f.niche || "")}">
            <div class="recent-fork-left">
              <span class="mono" style="font-weight:700">#${f.lineage_id}</span>
              <span class="niche-pill ${escHtml(f.niche || "omnivore")}">${meta.short}</span>
              <span class="${tagCls}">${escHtml(f.reason || "Diverged")}</span>
              <span class="recent-fork-reason muted mono">↳#${f.parent_lineage_id}</span>
            </div>
            <span class="recent-fork-tick mono">t${Number(f.founded_tick || 0).toLocaleString()}</span>
          </div>
        `;
      })
      .join("");
  }

  if (el.recentForksList) {
    el.recentForksList.addEventListener("pointerdown", (evt) => {
      if (evt.button !== 0) return;
      const item = evt.target.closest(".recent-fork-item[data-lineage-id]");
      if (!item) return;
      evt.preventDefault();
      handleLineageSelect(Number(item.dataset.lineageId), item.dataset.niche || null);
    });
  }

  function ternaryGeometry() {
    const cw = ternaryCanvas.width;
    const ch = ternaryCanvas.height;
    const padX = 56;
    const topY = 26;
    const botY = ch - 28;
    const top = { x: cw * 0.5, y: topY };               // Herbivore (H=1)
    const left = { x: padX, y: botY };                  // Scavenger (C=1)
    const right = { x: cw - padX, y: botY };            // Predator (P=1)
    const toXY = (h, c, p) => ({
      x: h * top.x + c * left.x + p * right.x,
      y: h * top.y + c * left.y + p * right.y,
    });
    return { cw, ch, top, left, right, toXY };
  }

  ternaryCanvas.addEventListener("click", (evt) => {
    if (!latestSnapshot || !latestSnapshot.organisms) return;
    const rect = ternaryCanvas.getBoundingClientRect();
    const cx = ((evt.clientX - rect.left) / rect.width) * ternaryCanvas.width;
    const cy = ((evt.clientY - rect.top) / rect.height) * ternaryCanvas.height;
    const { toXY } = ternaryGeometry();

    let best = null;
    let bestDistSq = 18 * 18;
    for (const o of latestSnapshot.organisms) {
      const pt = toXY(o.herbivory || 0, o.carrion || 0, o.carnivory || 0);
      const dx = pt.x - cx;
      const dy = pt.y - cy;
      const d2 = dx * dx + dy * dy;
      if (d2 < bestDistSq) {
        bestDistSq = d2;
        best = o;
      }
    }
    if (!best) return;
    highlightedLineageID = best.lineage_id;
    highlightedNiche = best.niche;
    el.btnClearLineage.classList.remove("hidden");
    selectedOrgID = best.id;
    if (el.insBody.classList.contains("hidden")) {
      el.insEmpty.textContent = `Loading lineage #${best.lineage_id} (#${best.id})...`;
    }
    fetchSelectedOrganism(true);
    renderSpeciesCards(speciesMap(latestSnapshot.stats));
    renderLineages(latestSnapshot.stats);
    renderWorld(latestSnapshot);
    renderTernary(latestSnapshot);
  });

  function renderTernary(snap) {
    const { cw, ch, top, left, right, toXY } = ternaryGeometry();
    tctx.fillStyle = "#080c11";
    tctx.fillRect(0, 0, cw, ch);

    // Subtle triangle gridlines (55% specialist threshold boundaries).
    tctx.strokeStyle = "rgba(148, 163, 184, 0.22)";
    tctx.lineWidth = 1;
    tctx.beginPath();
    tctx.moveTo(top.x, top.y);
    tctx.lineTo(left.x, left.y);
    tctx.lineTo(right.x, right.y);
    tctx.closePath();
    tctx.stroke();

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

    // Plot every living organism inside the simplex (draw selected organism on top).
    const activeHighlight = hasHighlight();
    let selectedPt = null;
    for (const o of snap.organisms || []) {
      const h = o.herbivory || 0;
      const c = o.carrion || 0;
      const p = o.carnivory || 0;
      const pt = toXY(h, c, p);
      const isSelected = o.id === selectedOrgID;
      if (isSelected) {
        selectedPt = { pt, h, c, p };
        continue;
      }
      const isHighlighted = isOrgHighlighted(o);
      const alpha = isHighlighted ? 0.92 : activeHighlight ? 0.18 : 0.52;
      tctx.fillStyle = dietColor(h, c, p, alpha);
      tctx.beginPath();
      tctx.arc(pt.x, pt.y, isHighlighted ? 2.8 : 2.0, 0, Math.PI * 2);
      tctx.fill();
    }
    if (selectedPt) {
      tctx.fillStyle = dietColor(selectedPt.h, selectedPt.c, selectedPt.p, 1.0);
      tctx.beginPath();
      tctx.arc(selectedPt.pt.x, selectedPt.pt.y, 4.6, 0, Math.PI * 2);
      tctx.fill();
      tctx.strokeStyle = "#ffffff";
      tctx.lineWidth = 1.6;
      tctx.stroke();
    }
  }

  function syncWorldCanvasSize(snap) {
    if (!snap || !snap.width || !snap.height) return;
    const aspect = snap.width / snap.height;
    const targetW = 1600;
    const targetH = Math.round(targetW / aspect);
    if (worldCanvas.width !== targetW || worldCanvas.height !== targetH) {
      worldCanvas.width = targetW;
      worldCanvas.height = targetH;
      worldCanvas.style.setProperty("--world-aspect", aspect.toFixed(6));
      clampCamera();
    }
  }

  function renderWorld(snap) {
    syncWorldCanvasSize(snap);
    const cw = worldCanvas.width;
    const ch = worldCanvas.height;
    const sx = cw / snap.width;
    const sy = ch / snap.height;

    const rawLight = snap.daylight !== undefined ? snap.daylight : 1.0;
    const lightScale = snap.ambient_light_scale > 0 && snap.ambient_light_scale < 1 ? snap.ambient_light_scale : 1.0;
    const light = rawLight * lightScale;
    const phase = snap.day_phase !== undefined ? snap.day_phase : 0.25;
    const twilight = Math.max(0, 1 - Math.abs(light - 0.5) * 3.0);
    const ambientLight = 0.25 + 0.75 * light;
    const gR = snap.ground_r !== undefined ? snap.ground_r : 0.48;
    const gG = snap.ground_g !== undefined ? snap.ground_g : 0.33;
    const gB = snap.ground_b !== undefined ? snap.ground_b : 0.20;
    const thermalGrad = snap.thermal_gradient || 0;

    // Dim the UI canvas backdrop so organisms, plants, corpses, and trails pop cleanly
    // while keeping the seasonal hue shift (rich dark earth brown -> cool slate winter frost).
    // (Physics ground reflectance in the engine is unchanged.)
    const uiGroundDim = 0.45;
    const groundCss = (r, g, b) => {
      const rr = Math.round(Math.min(255, r * ambientLight * uiGroundDim * 255 + twilight * 12));
      const gg = Math.round(Math.min(255, g * ambientLight * uiGroundDim * 255 + twilight * 5));
      const bb = Math.round(Math.max(0, Math.min(255, b * ambientLight * uiGroundDim * 255 - twilight * 3)));
      return `rgb(${rr}, ${gg}, ${bb})`;
    };
    wctx.fillStyle = groundCss(gR, gG, gB);
    wctx.fillRect(0, 0, cw, ch);

    wctx.save();
    wctx.translate(cam.x, cam.y);
    wctx.scale(cam.zoom, cam.zoom);

    // On thermal-gradient worlds, paint the smooth toroidal equator-to-pole ground shift
    // locked to world Y coordinates (warm brown equator at y=H/2 -> frosty poles at y=0, H).
    if (thermalGrad > 0) {
      const sPhase = snap.season_phase !== undefined ? snap.season_phase : 0.375;
      const sWave = Math.sin((sPhase - 0.125) * 2 * Math.PI);
      const baseWinter = (1.0 - sWave) * 0.5;
      const grad = wctx.createLinearGradient(0, 0, 0, ch);
      const stops = [
        [0.0, 1.0],
        [0.25, 0.5],
        [0.5, 0.0],
        [0.75, 0.5],
        [1.0, 1.0],
      ];
      for (const [pos, pole] of stops) {
        const wf = Math.max(0, Math.min(1, baseWinter + thermalGrad * (pole - 0.5)));
        const r = 0.48 + wf * (0.62 - 0.48);
        const g = 0.33 + wf * (0.67 - 0.33);
        const b = 0.20 + wf * (0.74 - 0.20);
        grad.addColorStop(pos, groundCss(r, g, b));
      }
      wctx.fillStyle = grad;
      wctx.fillRect(0, 0, cw, ch);
    }

    wctx.strokeStyle = `rgba(148, 163, 184, ${(0.07 + light * 0.04).toFixed(3)})`;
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

    // Traces a circular zone matching world.Zone.Contains.
    const traceZonePath = (z, cx, cy, scale = 1.0) => {
      const rx = z.radius * sx * scale;
      const ry = z.radius * sy * scale;
      if (z.half_len && z.half_len > 0) {
        const hl = z.half_len * sx * scale;
        const r = Math.max(0.5, (rx + ry) * 0.5);
        wctx.save();
        wctx.translate(cx, cy);
        wctx.rotate(z.angle || 0);
        wctx.beginPath();
        wctx.arc(-hl, 0, r, Math.PI * 0.5, Math.PI * 1.5);
        wctx.arc(hl, 0, r, -Math.PI * 0.5, Math.PI * 0.5);
        wctx.closePath();
        wctx.restore();
        return;
      }
      wctx.beginPath();
      wctx.ellipse(cx, cy, rx, ry, 0, 0, Math.PI * 2);
    };

    const drawZoneLabel = (text, cx, cy, minPx, color) => {
      if (minPx < 38) return;
      const fontSize = Math.max(10, Math.min(14, minPx * 0.17));
      wctx.save();
      wctx.font = `700 ${fontSize.toFixed(1)}px ui-monospace, monospace`;
      wctx.textAlign = "center";
      wctx.textBaseline = "middle";
      wctx.fillStyle = color;
      wctx.fillText(text, cx, cy);
      wctx.restore();
    };

    const forEachWrappedZone = (zones, fn) => {
      if (!zones || zones.length === 0) return;
      for (const z of zones) {
        const rx = z.radius * sx;
        const ry = z.radius * sy;
        const boundX = (z.radius + (z.half_len || 0)) * sx;
        const boundY = (z.radius + (z.half_len || 0)) * sy;
        for (let ox = -1; ox <= 1; ox++) {
          for (let oy = -1; oy <= 1; oy++) {
            const cx = (z.x + ox * snap.width) * sx;
            const cy = (z.y + oy * snap.height) * sy;
            if (cx + boundX < 0 || cx - boundX > cw || cy + boundY < 0 || cy - boundY > ch) continue;
            fn(z, cx, cy, rx, ry);
          }
        }
      }
    };

    // Food zones: pulsing fertile oases.
    forEachWrappedZone(snap.food_zones, (z, cx, cy, rx, ry) => {
      const fert = Math.max(0.08, Math.min(1.0, z.fertility !== undefined ? z.fertility : 1.0));
      traceZonePath(z, cx, cy, 1.0);
      wctx.setLineDash([6, 5]);
      wctx.fillStyle = `rgba(63, 185, 80, ${(0.05 + fert * 0.14).toFixed(3)})`;
      wctx.fill();
      if (worldPatterns.oasis) {
        wctx.save();
        wctx.globalAlpha = 0.25 + fert * 0.75;
        wctx.fillStyle = worldPatterns.oasis;
        wctx.fill();
        wctx.restore();
      }
      wctx.strokeStyle = `rgba(74, 222, 128, ${(0.22 + fert * 0.48).toFixed(3)})`;
      wctx.lineWidth = 1.6 / cam.zoom;
      wctx.stroke();

      if (fert > 0.35) {
        traceZonePath(z, cx, cy, 0.58);
        wctx.strokeStyle = `rgba(134, 239, 172, ${(fert * 0.28).toFixed(3)})`;
        wctx.lineWidth = (fert > 0.65 ? 1.6 : 1.0) / cam.zoom;
        wctx.stroke();
      }
      const fertPct = Math.round(fert * 100);
      const oasisLbl = fert >= 0.65 ? `BLOOM ${fertPct}%` : `OASIS ${fertPct}%`;
      drawZoneLabel(oasisLbl, cx, cy, Math.min(rx, ry) * cam.zoom, `rgba(134, 239, 172, ${(0.30 + fert * 0.42).toFixed(3)})`);
    });
    wctx.setLineDash([]);

    // Cover zones (360° low-clearance dark burrows & larger cover shelters with size-graded entry).
    const selectedOrg = selectedOrgID != null ? snap.organisms.find((o) => o.id === selectedOrgID) : null;
    const apertureRatio = snap.burrow_aperture_ratio > 0 ? snap.burrow_aperture_ratio : 0.16;

    forEachWrappedZone(snap.safe_zones, (z, cx, cy, rx, ry) => {
      const maxSize = z.radius * apertureRatio;
      const blocked = selectedOrg != null && (selectedOrg.body_size || 1.0) > maxSize;
      const passable = selectedOrg != null && !blocked;
      const screenR = Math.min(rx, ry) * cam.zoom;

      // 1. Dark underground chamber interior.
      traceZonePath(z, cx, cy, 1.0);
      wctx.fillStyle = "rgba(3, 5, 8, 0.90)";
      wctx.fill();
      if (worldPatterns.cover) {
        wctx.fillStyle = worldPatterns.cover;
        wctx.fill();
      }
      if (blocked) {
        wctx.fillStyle = "rgba(248, 113, 113, 0.10)";
        wctx.fill();
      }

      // 2. Uniform 360° overhang rim (solid red when blocked for selected body, sky-blue when passable).
      traceZonePath(z, cx, cy, 1.0);
      if (blocked) {
        wctx.strokeStyle = "rgba(248, 113, 113, 0.85)";
        wctx.lineWidth = 2.2 / cam.zoom;
        wctx.stroke();
      } else {
        wctx.strokeStyle = passable ? "rgba(56, 189, 248, 0.88)" : "rgba(148, 163, 184, 0.65)";
        wctx.lineWidth = (passable ? 2.0 : 1.5) / cam.zoom;
        wctx.setLineDash([4.5 / cam.zoom, 3 / cam.zoom]);
        wctx.stroke();
        wctx.setLineDash([]);
      }

      // 3. Label ("BURROW" / "COVER") + true-scale fit caliper (|───| = exact max body diameter) + ≤X.X×.
      if (screenR >= 12) {
        const tierTxt = maxSize < 1.5 ? "BURROW" : "COVER";
        const sizeTxt = `≤${maxSize.toFixed(1)}×`;
        const labelColor = blocked
          ? "rgba(252, 165, 165, 0.92)"
          : passable
            ? "rgba(125, 211, 252, 0.94)"
            : "rgba(186, 230, 253, 0.68)";
        const barColor = blocked
          ? "rgba(248, 113, 113, 0.80)"
          : passable
            ? "rgba(56, 189, 248, 0.90)"
            : "rgba(125, 211, 252, 0.58)";

        // True physical max body diameter in canvas units (2 * maxSize * pxPerUnit).
        const calHalf = Math.min(rx * 0.78, maxSize * pxPerUnit);
        const tickHalf = Math.max(2.0, Math.min(4.0, screenR * 0.11)) / cam.zoom;

        const drawCaliper = (barY) => {
          wctx.strokeStyle = barColor;
          wctx.lineWidth = (passable || blocked ? 1.5 : 1.2) / cam.zoom;
          wctx.beginPath();
          // Two end ticks + connecting clearance line showing exact max creature width that fits.
          wctx.moveTo(cx - calHalf, barY - tickHalf);
          wctx.lineTo(cx - calHalf, barY + tickHalf);
          wctx.moveTo(cx + calHalf, barY - tickHalf);
          wctx.lineTo(cx + calHalf, barY + tickHalf);
          wctx.moveTo(cx - calHalf, barY);
          wctx.lineTo(cx + calHalf, barY);
          wctx.stroke();
        };

        wctx.save();
        wctx.textAlign = "center";
        wctx.textBaseline = "middle";
        wctx.fillStyle = labelColor;
        if (screenR >= 30) {
          const topPx = Math.max(8.5, Math.min(12.5, screenR * 0.22)) / cam.zoom;
          const subPx = Math.max(7.5, Math.min(10.5, screenR * 0.17)) / cam.zoom;
          wctx.font = `700 ${topPx.toFixed(2)}px ui-monospace, monospace`;
          wctx.fillText(tierTxt, cx, cy - topPx * 0.92);
          drawCaliper(cy);
          wctx.font = `600 ${subPx.toFixed(2)}px ui-monospace, monospace`;
          wctx.fillText(blocked ? `BLOCKED ${sizeTxt}` : sizeTxt, cx, cy + subPx * 1.05);
        } else {
          const fPx = Math.max(7.5, Math.min(9.5, screenR * 0.44)) / cam.zoom;
          wctx.font = `700 ${fPx.toFixed(2)}px ui-monospace, monospace`;
          wctx.fillText(sizeTxt, cx, cy - fPx * 0.45);
          drawCaliper(cy + fPx * 0.55);
        }
        wctx.restore();
      }
    });

    // Passive body odor & decay trails (teal=Phero 1 Chem C, amber=decay Chem B, pink=Phero 2 Chem D).
    if (snap.scent_cuticle1 && snap.scent_decay && snap.scent_cuticle2 && snap.scent_cols > 0 && snap.scent_rows > 0) {
      const cellW = cw / snap.scent_cols;
      const cellH = ch / snap.scent_rows;
      for (let ry = 0; ry < snap.scent_rows; ry++) {
        const rowOff = ry * snap.scent_cols;
        for (let cx = 0; cx < snap.scent_cols; cx++) {
          const idx = rowOff + cx;
          const h = snap.scent_cuticle1[idx];
          const c = snap.scent_decay[idx];
          const p = snap.scent_cuticle2[idx];
          const total = h + c + p;
          if (total < 0.03) continue;
          const [r, g, b] = dietRGB(h, c, p);
          const a = Math.min(0.36, total * 0.44);
          wctx.fillStyle = `rgba(${r}, ${g}, ${b}, ${a.toFixed(3)})`;
          wctx.fillRect(cx * cellW, ry * cellH, cellW + 0.4, cellH + 0.4);
        }
      }
    }

    // Solid shaped terrain barriers (boulders, ridges, outcrops) with cast shadow + beveled crest.
    forEachWrappedZone(snap.obstacles, (z, cx, cy, rx, ry) => {
      traceZonePath(z, cx + rx * 0.08, cy + ry * 0.08, 1.01);
      wctx.fillStyle = "rgba(2, 6, 23, 0.52)";
      wctx.fill();

      traceZonePath(z, cx, cy, 1.0);
      wctx.fillStyle = "rgba(41, 53, 72, 0.96)";
      wctx.fill();
      if (worldPatterns.rock) {
        wctx.fillStyle = worldPatterns.rock;
        wctx.fill();
      }
      wctx.strokeStyle = "rgba(148, 163, 184, 0.78)";
      wctx.lineWidth = 2.2 / cam.zoom;
      wctx.stroke();

      traceZonePath(z, cx - rx * 0.12, cy - ry * 0.12, 0.56);
      wctx.fillStyle = "rgba(100, 116, 139, 0.48)";
      wctx.fill();
      drawZoneLabel("ROCK", cx, cy, Math.min(rx, ry) * cam.zoom, "rgba(226, 232, 240, 0.42)");
    });
    wctx.setLineDash([]);

    // Small crisp food pellets and carcasses (amber = fresh kill, bruised violet = rotting carrion).
    const foodCoreR = Math.max(1.2, pxPerUnit * 0.38);
    const corpseCoreR = Math.max(1.7, pxPerUnit * 0.58);
    for (const f of snap.foods) {
      const fx = f.x * sx;
      const fy = f.y * sy;
      if (f.corpse) {
        if (f.color_r !== undefined && f.color_g !== undefined && f.color_b !== undefined) {
          const r = Math.round(Math.min(255, Math.max(0, f.color_r * 255)));
          const g = Math.round(Math.min(255, Math.max(0, f.color_g * 255)));
          const b = Math.round(Math.min(255, Math.max(0, f.color_b * 255)));
          wctx.fillStyle = `rgba(${r}, ${g}, ${b}, 0.92)`;
        } else {
          wctx.fillStyle = f.rotting ? "rgba(167, 139, 250, 0.90)" : "rgba(250, 204, 21, 0.92)";
        }
      } else {
        wctx.fillStyle = "rgba(74, 222, 128, 0.76)";
      }
      wctx.beginPath();
      wctx.arc(fx, fy, f.corpse ? corpseCoreR : foodCoreR, 0, Math.PI * 2);
      wctx.fill();
    }

    // Dual vision cones (left & right eyes + extended forward binocular stereo overlap) colored by diet.
    for (const o of snap.organisms) {
      const isSelected = o.id === selectedOrgID;
      if (!isSelected && !showAllCones) continue;

      const px = o.x * sx;
      const py = o.y * sy;
      const unitScale = (sx + sy) * 0.5;
      const vr = (o.vision_range || 0) * unitScale;
      const binoVr = (o.binocular_range || (o.vision_range || 0) * 1.3) * unitScale;
      const halfEye = (o.vision_angle || 0) * 0.5;
      const eyeAngle = o.eye_angle !== undefined ? o.eye_angle : 0;
      if (vr <= 0.5 || halfEye <= 0.005) continue;

      const fillAlpha = isSelected ? 0.14 : 0.03;
      const strokeAlpha = isSelected ? 0.72 : 0.10;

      wctx.fillStyle = dietColor(o.herbivory, o.carrion, o.carnivory, fillAlpha);
      wctx.strokeStyle = dietColor(o.herbivory, o.carrion, o.carnivory, strokeAlpha);
      wctx.lineWidth = (isSelected ? 1.5 : 0.8) / cam.zoom;

      // Left eye cone (-eyeAngle) and right eye cone (+eyeAngle).
      for (const side of [-1, 1]) {
        const center = o.heading + side * eyeAngle;
        wctx.beginPath();
        wctx.moveTo(px, py);
        wctx.arc(px, py, vr, center - halfEye, center + halfEye);
        wctx.closePath();
        wctx.fill();
        wctx.stroke();
      }

      // Forward binocular stereo overlap zone (extends further out to binoVr when eyeAngle < halfEye).
      const binoHalf = halfEye - eyeAngle;
      if (binoHalf > 0.005) {
        wctx.fillStyle = dietColor(o.herbivory, o.carrion, o.carnivory, isSelected ? 0.12 : 0.025);
        wctx.strokeStyle = dietColor(o.herbivory, o.carrion, o.carnivory, isSelected ? 0.88 : 0.14);
        wctx.lineWidth = (isSelected ? 1.6 : 0.8) / cam.zoom;
        wctx.beginPath();
        wctx.moveTo(px, py);
        wctx.arc(px, py, binoVr, o.heading - binoHalf, o.heading + binoHalf);
        wctx.closePath();
        wctx.fill();
        wctx.stroke();
      }

      if (isSelected) {
        // Per-eye sector dividers (center axis of left & right eyes: L-out/L-in and R-in/R-out).
        wctx.strokeStyle = "rgba(255, 255, 255, 0.28)";
        wctx.lineWidth = 0.9 / cam.zoom;
        wctx.beginPath();
        for (const side of [-1, 1]) {
          const a = o.heading + side * eyeAngle;
          wctx.moveTo(px, py);
          wctx.lineTo(px + Math.cos(a) * vr, py + Math.sin(a) * vr);
        }
        wctx.stroke();
      }
    }

    // Organisms: body fill = evolved natural RGB cuticle color; outer ring & shape = diet niche.
    let selectedDraw = null;

    for (const o of snap.organisms) {
      const px = o.x * sx;
      const py = o.y * sy;
      const eNorm = Math.max(0.25, Math.min(1.0, o.energy / o.max_energy));
      const isSelected = o.id === selectedOrgID;
      const isHighlighted = isOrgHighlighted(o);
      const isDimmed = hasHighlight() && !isHighlighted && !isSelected;
      const bodyScale = o.body_size || 1.0;
      const boostR = isSelected ? 0.22 : isHighlighted ? 0.14 : 0;
      // Match drawn body scale closely to physical collision radius (1.0 * BodySize)
      // so organisms visibly sit cleanly outside blocked burrows and rock barriers.
      const r = (0.92 * bodyScale + boostR + eNorm * 0.08) * pxPerUnit;
      const cos = Math.cos(o.heading);
      const sin = Math.sin(o.heading);

      const alpha = isSelected ? 1.0 : isDimmed ? 0.13 : isHighlighted ? 0.96 : 0.86 + eNorm * 0.14;
      wctx.fillStyle = bodyColor(o, alpha);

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
        // Diet-colored perimeter ring so ecological role stays clear alongside evolved camouflage/mimicry.
        wctx.strokeStyle = isSelected
          ? "#ffffff"
          : dietColor(o.herbivory, o.carrion, o.carnivory, isHighlighted ? 1.0 : 0.92);
        wctx.lineWidth = (isSelected ? 2.1 : isHighlighted ? 1.9 : 1.55) / cam.zoom;
        wctx.stroke();

        // Subtle metallic dorsal carapace arc when carrying substantial armor.
        const armor = o.armor || 0;
        if (armor >= 0.18) {
          wctx.strokeStyle = `rgba(226, 232, 240, ${Math.min(0.90, 0.35 + armor * 0.55).toFixed(2)})`;
          wctx.lineWidth = (0.85 + armor * 0.95) / cam.zoom;
          wctx.beginPath();
          wctx.arc(px, py, r * 1.18, o.heading - 0.95, o.heading + 0.95);
          wctx.stroke();
        }

        const maxEyeRad = (125 * Math.PI) / 180;
        const spreadFrac = Math.max(0, Math.min(1, (o.eye_angle !== undefined ? o.eye_angle : 0.7) / maxEyeRad));
        const eyeSpread = 0.22 + spreadFrac * 1.15;
        const eyeDist = r * 0.72;
        const eyeR = Math.max(0.9, r * 0.21);
        wctx.fillStyle = "#ffffff";
        wctx.strokeStyle = "rgba(15, 23, 42, 0.75)";
        wctx.lineWidth = 0.65 / cam.zoom;
        for (const side of [-1, 1]) {
          const ea = o.heading + side * eyeSpread;
          wctx.beginPath();
          wctx.arc(px + Math.cos(ea) * eyeDist, py + Math.sin(ea) * eyeDist, eyeR, 0, Math.PI * 2);
          wctx.fill();
          wctx.stroke();
        }
      }

      if (isSelected) {
        selectedDraw = { px, py, r, id: o.id };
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

    // Crisp target reticle + #ID tag drawn above night tint so the inspected organism is always easy to spot.
    if (selectedDraw) {
      const sxPos = cam.x + selectedDraw.px * cam.zoom;
      const syPos = cam.y + selectedDraw.py * cam.zoom;
      const sr = selectedDraw.r * cam.zoom;
      if (sxPos > -40 && sxPos < cw + 40 && syPos > -40 && syPos < ch + 40) {
        const ringR = Math.max(12, sr + 7);
        wctx.save();
        wctx.strokeStyle = "rgba(56, 189, 248, 0.50)";
        wctx.lineWidth = 4.5;
        wctx.beginPath();
        wctx.arc(sxPos, syPos, ringR + 2.5, 0, Math.PI * 2);
        wctx.stroke();

        wctx.strokeStyle = "#ffffff";
        wctx.lineWidth = 2.2;
        wctx.beginPath();
        wctx.arc(sxPos, syPos, ringR, 0, Math.PI * 2);
        wctx.stroke();

        // Crosshair ticks at N/S/E/W.
        const tIn = ringR + 3;
        const tOut = ringR + 9;
        wctx.strokeStyle = "#7dd3fc";
        wctx.lineWidth = 2;
        wctx.beginPath();
        wctx.moveTo(sxPos - tOut, syPos);
        wctx.lineTo(sxPos - tIn, syPos);
        wctx.moveTo(sxPos + tIn, syPos);
        wctx.lineTo(sxPos + tOut, syPos);
        wctx.moveTo(sxPos, syPos - tOut);
        wctx.lineTo(sxPos, syPos - tIn);
        wctx.moveTo(sxPos, syPos + tIn);
        wctx.lineTo(sxPos, syPos + tOut);
        wctx.stroke();

        // #ID pill badge above the reticle.
        const tag = `#${selectedDraw.id}`;
        wctx.font = "700 12px ui-monospace, monospace";
        const tw = wctx.measureText(tag).width;
        const pillW = tw + 12;
        const pillH = 19;
        const pillX = Math.max(6, Math.min(cw - pillW - 6, sxPos - pillW * 0.5));
        const pillY = syPos - tOut - pillH - 4 >= 6 ? syPos - tOut - pillH - 4 : syPos + tOut + 5;
        wctx.fillStyle = "rgba(8, 12, 17, 0.90)";
        wctx.strokeStyle = "#7dd3fc";
        wctx.lineWidth = 1.4;
        wctx.beginPath();
        wctx.roundRect(pillX, pillY, pillW, pillH, 5);
        wctx.fill();
        wctx.stroke();

        wctx.fillStyle = "#ffffff";
        wctx.textAlign = "center";
        wctx.textBaseline = "middle";
        wctx.fillText(tag, pillX + pillW * 0.5, pillY + pillH * 0.5 + 0.5);
        wctx.restore();
      }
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

    const hudW = 248;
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

    wctx.font = "bold 13.5px ui-monospace, monospace";
    wctx.fillStyle = accent;
    wctx.textAlign = "left";
    wctx.textBaseline = "middle";
    const seasonShort = (snap.season || "Spring").slice(0, 3).toUpperCase();
    const coldVal = snap.ambient_cold !== undefined ? snap.ambient_cold : 0;
    const tempVal = Math.max(0, Math.min(1, 1 - coldVal));
    const tempIcon = tempVal <= 0.40 ? "❄" : "🌡";
    wctx.fillText(`${phaseIcon} ${phaseName} ${snap.day_number || 1} · ${seasonShort} · ${tempIcon}${tempVal.toFixed(2)}`, hudX + 12, hudY + 18);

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
    const padY = 16;
    const plotW = cw - padX * 2;
    const plotH = ch - padY * 2;

    if (chartMode === "origins") {
      const seedVals = history.map((pt) => pt.seedLineages || 0);
      const forkVals = history.map((pt) => pt.forkedLineages || 0);
      const maxSeed = Math.max(1, ...seedVals);
      const maxFork = Math.max(1, ...forkVals);

      const drawLine = (vals, denom, color, dashed) => {
        cctx.save();
        cctx.strokeStyle = color;
        cctx.lineWidth = 2.0;
        if (dashed) cctx.setLineDash([4, 3]);
        cctx.beginPath();
        for (let i = 0; i < vals.length; i++) {
          const x = padX + (i / (vals.length - 1)) * plotW;
          const y = padY + plotH - (vals[i] / denom) * plotH;
          if (i === 0) cctx.moveTo(x, y);
          else cctx.lineTo(x, y);
        }
        cctx.stroke();
        cctx.restore();
      };

      drawLine(seedVals, maxSeed, "#38bdf8", true);
      drawLine(forkVals, maxFork, "#facc15", false);

      cctx.font = "10px ui-monospace, monospace";
      cctx.textBaseline = "top";
      cctx.textAlign = "left";
      cctx.fillStyle = "#38bdf8";
      cctx.fillText(`Starter max ${maxSeed}`, padX, 3);
      cctx.textAlign = "right";
      cctx.fillStyle = "#facc15";
      cctx.fillText(`Fork max ${maxFork}`, cw - padX, 3);
      return;
    }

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
      latestOrgDetail = null;
      brainViewFrozen = false;
      frozenBrainDetail = null;
      frozenBrainTick = null;
      frozenOrgDied = false;
      updateBrainFreezeUI();
      brainViews.sidebar.hoverIdx = null;
      brainViews.sidebar.pinnedIdx = null;
      brainViews.modal.hoverIdx = null;
      brainViews.modal.pinnedIdx = null;
      if (el.brainActionStrip) el.brainActionStrip.innerHTML = "";
      if (el.brainDetailCard) el.brainDetailCard.innerHTML = "";
      if (brainModalOpen) closeBrainModal();
      el.btnClearSel.classList.add("hidden");
      el.insBody.classList.add("hidden");
      el.insEmpty.textContent = "No organism selected.";
      el.insEmpty.classList.remove("hidden");
      return;
    }

    const switchedOrg = (latestOrgDetail && latestOrgDetail.id !== detail.id) ||
      (frozenBrainDetail && frozenBrainDetail.id !== detail.id);
    if (switchedOrg) {
      brainViewFrozen = false;
      frozenBrainDetail = null;
      frozenBrainTick = null;
      frozenOrgDied = false;
      updateBrainFreezeUI();
      brainViews.sidebar.pinnedIdx = null;
      brainViews.modal.pinnedIdx = null;
    }
    latestOrgDetail = detail;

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

    const origin = detail.lineage_origin || { origin: "seed", reason: "Starter", detail: "Original primordial organism from simulation start" };
    const fullTrail = formatFullTrail(origin.migration_path);
    const hasJourney = Array.isArray(origin.migration_path) && origin.migration_path.length > 1;
    if (el.insOriginBadge) {
      if (origin.origin === "migrant") {
        el.insOriginBadge.className = "lin-origin-tag migrant mono";
        el.insOriginBadge.textContent = `Migrant · t${Number(origin.founded_tick || 0).toLocaleString()}`;
      } else if (origin.origin === "fork") {
        el.insOriginBadge.className = origin.trigger === "diet" ? "lin-origin-tag fork-diet mono" : "lin-origin-tag fork-traits mono";
        const parentStr = origin.parent_lineage_id ? `from #${origin.parent_lineage_id}` : "branch";
        el.insOriginBadge.textContent = `Forked ${parentStr} · t${Number(origin.founded_tick || 0).toLocaleString()}`;
      } else {
        el.insOriginBadge.className = "lin-origin-tag seed mono";
        el.insOriginBadge.textContent = "Starter";
      }
    }
    if (el.insOriginReason) {
      el.insOriginReason.textContent = (origin.origin === "fork" || origin.origin === "migrant") ? (origin.reason || "") : "";
    }
    if (el.insOriginDetail) {
      let detText = origin.detail || (origin.origin === "fork" ? "Diverged from parent founder." : "Original primordial organism from simulation start.");
      if (hasJourney && origin.origin !== "migrant") {
        detText += ` | Journey: ${fullTrail}`;
      } else if (hasJourney && origin.origin === "migrant" && !detText.includes("→")) {
        detText = `Journey: ${fullTrail}`;
      }
      el.insOriginDetail.textContent = detText;
    }
    const drift = detail.lineage_drift;
    if (drift && el.insDriftDietFill && el.insDriftGenomeFill) {
      const dThresh = drift.diet_threshold || 0.40;
      const gThresh = drift.genome_threshold || 0.58;
      const dDist = drift.diet_distance || 0;
      const gDist = drift.genome_distance || 0;
      const dPct = Math.min(100, (dDist / dThresh) * 100);
      const gPct = Math.min(100, (gDist / gThresh) * 100);
      el.insDriftDietFill.style.width = `${dPct.toFixed(1)}%`;
      el.insDriftDietFill.classList.toggle("near-fork", dPct >= 75);
      el.insDriftDietVal.textContent = `${dDist.toFixed(2)}/${dThresh.toFixed(2)}`;
      el.insDriftGenomeFill.style.width = `${gPct.toFixed(1)}%`;
      el.insDriftGenomeFill.classList.toggle("near-fork", gPct >= 75);
      el.insDriftGenomeVal.textContent = `${gDist.toFixed(2)}/${gThresh.toFixed(2)}`;
      if (el.insDriftTop) {
        if (drift.top_trait) {
          const note = drift.top_detail ? ` (${drift.top_detail})` : "";
          el.insDriftTop.textContent = `Next-fork drift: ${drift.top_trait}${note}`;
        } else {
          el.insDriftTop.textContent = "Next-fork drift: close to lineage founder";
        }
      }
    }

    el.insLineage.textContent = `#${detail.lineage_id}`;
    el.insLineage.style.color = dietColor(detail.herbivory, detail.carrion, detail.carnivory, 1);
    el.insGen.textContent = `g${detail.generation}`;
    el.insAge.textContent = `${detail.age.toLocaleString()}t`;
    el.insEnergy.textContent = `${detail.energy.toFixed(0)} / ${detail.max_energy.toFixed(0)}`;
    const bSize = detail.body_size || 1;
    const armPct = Math.round((detail.armor || 0) * 100);
    el.insSize.textContent = `${bSize.toFixed(2)}× · Arm ${armPct}%`;
    if (el.insColor) {
      const [cr, cg, cb] = bodyRGB(detail);
      const hex = rgbHex(cr, cg, cb);
      el.insColor.innerHTML = `<i class="color-swatch" style="background:${hex}" title="${hex}"></i>`;
    }
    el.insCombat.textContent = (detail.bite_damage || 0).toFixed(0);
    const coneDeg = Math.round(((detail.vision_angle || 0) * 180) / Math.PI);
    const aimDeg = Math.round(((detail.eye_angle || 0) * 180) / Math.PI);
    const stereoDeg = Math.max(0, coneDeg - 2 * aimDeg);
    const blindDeg = Math.max(0, 2 * aimDeg - coneDeg);
    const zoneTag = stereoDeg > 0 ? ` · ${stereoDeg}° stereo` : blindDeg > 0 ? ` · ${blindDeg}° blind` : "";
    el.insVision.textContent = `${coneDeg}°×2 @ ±${aimDeg}° · r${(detail.vision_range || 0).toFixed(0)}${zoneTag}`;
    const maxBio = detail.max_bio_age || 0;
    const bioAge = detail.bio_age || 0;
    const lifePct = maxBio > 0 ? Math.min(100, Math.round((bioAge / maxBio) * 100)) : 0;
    el.insLife.textContent = `${lifePct}% (${Math.round(bioAge).toLocaleString()}/${Math.round(maxBio).toLocaleString()} wear)`;
    el.insMetab.textContent = detail.genome.metabolism.toFixed(2);
    el.insMeals.textContent = String(detail.food_eaten);
    el.insKids.textContent = String(detail.offspring);
    const pDelta = detail.plastic_delta || 0;
    const lr = detail.genome.learning_rate || 0;
    const fr = detail.genome.forget_rate || 0;
    el.insLearn.textContent = `Δ${pDelta.toFixed(3)} · LR ${lr.toFixed(3)}`;
    el.insLearn.title = `Mean lifetime weight shift |w − w_base| = ${pDelta.toFixed(4)} · LearningRate = ${lr.toFixed(4)} · ForgetRate = ${fr.toFixed(5)}`;
    const hiddenTopo = computeHiddenLayers(detail);
    const hiddenSummary = hiddenTopo.numLayers > 1
      ? `${detail.hidden}H · ${hiddenTopo.numLayers}L`
      : `${detail.hidden}H`;
    const recCount = hiddenTopo.recurrentEdges.size;
    const recHtml = recCount > 0
      ? ` · <span class="rec-count-tag" title="1-tick recurrent feedback and self-memory synapses">${recCount}↻</span>`
      : ` · <span class="muted">0↻</span>`;
    el.insTopo.innerHTML = `${detail.neurons}N (${hiddenSummary}) · ${detail.connections}E${recHtml}`;
    const covPctIns = Math.round((detail.cover_factor || 0) * 100);
    const clusterPctIns = Math.round((detail.huddle_warmth || 0) * 100);
    const clusterText = clusterPctIns > 0 ? ` · +${clusterPctIns}% cluster` : "";
    el.insShelter.textContent = `${covPctIns > 0 ? `Cover ${covPctIns}%` : "Exposed"}${clusterText}`;

    if (!brainViewFrozen) {
      if (el.brainModalMeta) {
        el.brainModalMeta.innerHTML = `#${detail.id} ${escHtml(meta.label)} · ${detail.neurons}N (${hiddenSummary}) · ${detail.connections}E${recHtml}`;
      }
      renderAllBrainViews(detail);
    }
  }

  const BRAIN_INPUT_GROUPS = [
    { key: "eye-r", title: "EYES · RED (L / R)", accent: "#f87171", indices: [0, 1, 2, 3] },
    { key: "eye-g", title: "EYES · GREEN (L / R)", accent: "#4ade80", indices: [4, 5, 6, 7] },
    { key: "eye-b", title: "EYES · BLUE (L / R)", accent: "#60a5fa", indices: [8, 9, 10, 11] },
    { key: "antennae", title: "ANTENNAE (L / R)", accent: "#fbbf24", indices: [12, 13, 14, 15, 16, 17, 18, 19, 20, 21] },
    { key: "body", title: "BODY & INTERNAL", accent: "#c084fc", indices: [22, 23] },
    { key: "pain", title: "PAIN (F/R · L/R)", accent: "#fb7185", indices: [24, 25, 26, 27] },
  ];

  const BRAIN_INPUT_META = {
    0: { short: "L-Out", full: "Eye Red · Left Outer", desc: "Red light intensity in outer half of left eye cone (dims in shade/darkness)" },
    1: { short: "L-In", full: "Eye Red · Left Inner", desc: "Red light intensity in inner half of left eye cone (overlaps R-In when converged)" },
    2: { short: "R-In", full: "Eye Red · Right Inner", desc: "Red light intensity in inner half of right eye cone (overlaps L-In when converged)" },
    3: { short: "R-Out", full: "Eye Red · Right Outer", desc: "Red light intensity in outer half of right eye cone (dims in shade/darkness)" },
    4: { short: "L-Out", full: "Eye Green · Left Outer", desc: "Green light intensity in outer half of left eye cone (dims in shade/darkness)" },
    5: { short: "L-In", full: "Eye Green · Left Inner", desc: "Green light intensity in inner half of left eye cone (overlaps R-In when converged)" },
    6: { short: "R-In", full: "Eye Green · Right Inner", desc: "Green light intensity in inner half of right eye cone (overlaps L-In when converged)" },
    7: { short: "R-Out", full: "Eye Green · Right Outer", desc: "Green light intensity in outer half of right eye cone (dims in shade/darkness)" },
    8: { short: "L-Out", full: "Eye Blue · Left Outer", desc: "Blue light intensity in outer half of left eye cone (dims in shade/darkness)" },
    9: { short: "L-In", full: "Eye Blue · Left Inner", desc: "Blue light intensity in inner half of left eye cone (overlaps R-In when converged)" },
    10: { short: "R-In", full: "Eye Blue · Right Inner", desc: "Blue light intensity in inner half of right eye cone (overlaps L-In when converged)" },
    11: { short: "R-Out", full: "Eye Blue · Right Outer", desc: "Blue light intensity in outer half of right eye cone (dims in shade/darkness)" },
    12: { short: "L Plant (A)", full: "Ant L · Plant (A)", desc: "Plant foliage volatiles (Chem A) at left antenna" },
    13: { short: "R Plant (A)", full: "Ant R · Plant (A)", desc: "Plant foliage volatiles (Chem A) at right antenna" },
    14: { short: "L Decay (B)", full: "Ant L · Decay (B)", desc: "Carcass decay volatiles (Chem B) at left antenna" },
    15: { short: "R Decay (B)", full: "Ant R · Decay (B)", desc: "Carcass decay volatiles (Chem B) at right antenna" },
    16: { short: "L Phero 1 (C)", full: "Ant L · Phero 1 (C)", desc: "Passive body odor 1 (teal trail, Chem C) at left antenna — ratio with Phero 2 encodes lineage identity" },
    17: { short: "R Phero 1 (C)", full: "Ant R · Phero 1 (C)", desc: "Passive body odor 1 (teal trail, Chem C) at right antenna — ratio with Phero 2 encodes lineage identity" },
    18: { short: "L Phero 2 (D)", full: "Ant L · Phero 2 (D)", desc: "Passive body odor 2 (pink trail, Chem D) at left antenna — ratio with Phero 1 encodes lineage identity" },
    19: { short: "R Phero 2 (D)", full: "Ant R · Phero 2 (D)", desc: "Passive body odor 2 (pink trail, Chem D) at right antenna — ratio with Phero 1 encodes lineage identity" },
    20: { short: "L Earth (E)", full: "Ant L · Earth (E)", desc: "Damp subterranean earth/mineral burrow volatiles (Chem E) at left antenna" },
    21: { short: "R Earth (E)", full: "Ant R · Earth (E)", desc: "Damp subterranean earth/mineral burrow volatiles (Chem E) at right antenna" },
    22: { short: "Energy", full: "Energy", desc: "Internal energy reserve (0 = empty, 1 = full)" },
    23: { short: "Temperature", full: "Temperature", desc: "Felt ambient temperature (−1 freezing .. +1 warm)" },
    24: { short: "Front-L", full: "Pain · Front-Left", desc: "Directional nociception on the front-left body quadrant (rock hits, bites, or carcass toxins)" },
    25: { short: "Front-R", full: "Pain · Front-Right", desc: "Directional nociception on the front-right body quadrant (rock hits, bites, or carcass toxins)" },
    26: { short: "Rear-L", full: "Pain · Rear-Left", desc: "Directional nociception on the rear-left body quadrant (rear/flank bites or carcass toxins)" },
    27: { short: "Rear-R", full: "Pain · Rear-Right", desc: "Directional nociception on the rear-right body quadrant (rear/flank bites or carcass toxins)" },
  };

  const BRAIN_OUTPUT_DESC_BY_KIND = {
    move: "Speed: −1 stop/rest · +1 full speed (convex energy cost)",
    thrust: "Speed: −1 stop · +1 full speed",
    turn: "Steering: −1 left (CCW) · +1 right (CW)",
    bite: "Mouth / mandibles: ≥0.05 grazes plants, feeds on carcasses, or strikes prey in forward jaw cone",
  };

  const brainViews = {
    sidebar: {
      wide: false,
      canvas: brainCanvas,
      wrap: el.brainCanvasWrap,
      detailCard: el.brainDetailCard,
      actionStrip: el.brainActionStrip,
      hoverIdx: null,
      pinnedIdx: null,
      layout: null,
    },
    modal: {
      wide: true,
      canvas: brainModalCanvas,
      wrap: el.brainModalCanvasWrap,
      detailCard: el.brainModalDetailCard,
      actionStrip: el.brainModalActionStrip,
      hoverIdx: null,
      pinnedIdx: null,
      layout: null,
    },
  };

  function escHtml(str) {
    return String(str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function outputKindForIdx(detail, idx) {
    const numInputs = detail.num_inputs || 0;
    const outIdx = idx - numInputs;
    const raw = (detail.output_names && detail.output_names[outIdx]) || "";
    const low = raw.toLowerCase();
    if (low === "move" || low === "thrust" || low === "turn" || low === "sprint" || low === "bite") return low;
    if (outIdx === 0) return "move";
    if (outIdx === 1) return "turn";
    return "bite";
  }

  function neuronDisplayName(detail, idx, compact = false) {
    const numInputs = detail.num_inputs || 0;
    const numOutputs = detail.num_outputs || 0;
    const hiddenStart = numInputs + numOutputs;
    if (idx < numInputs) {
      const m = BRAIN_INPUT_META[idx];
      if (m) return compact ? m.short : m.full;
      return (detail.input_names && detail.input_names[idx]) || `Input ${idx}`;
    }
    if (idx < hiddenStart) {
      const outIdx = idx - numInputs;
      return (detail.output_names && detail.output_names[outIdx]) || `Out ${outIdx}`;
    }
    return `Hidden H${idx - hiddenStart + 1}`;
  }

  function isTemperatureInput(detail, idx) {
    const name = detail && detail.input_names && detail.input_names[idx];
    if (name) return name === "Temperature";
    return idx === 21;
  }

  function neuronBriefName(detail, idx) {
    const numInputs = detail.num_inputs || 0;
    const numOutputs = detail.num_outputs || 0;
    const hiddenStart = numInputs + numOutputs;
    if (idx < numInputs) {
      if (isTemperatureInput(detail, idx)) return "Temp";
      if (idx <= 3) return `Eye R · ${BRAIN_INPUT_META[idx].short}`;
      if (idx <= 7) return `Eye G · ${BRAIN_INPUT_META[idx].short}`;
      if (idx <= 11) return `Eye B · ${BRAIN_INPUT_META[idx].short}`;
      if (idx === 12) return "Ant L · Plant";
      if (idx === 13) return "Ant R · Plant";
      if (idx === 14) return "Ant L · Decay";
      if (idx === 15) return "Ant R · Decay";
      if (idx === 16) return "Ant L · Phero 1";
      if (idx === 17) return "Ant R · Phero 1";
      if (idx === 18) return "Ant L · Phero 2";
      if (idx === 19) return "Ant R · Phero 2";
      if (idx >= 22 && idx <= 25) return `Pain · ${BRAIN_INPUT_META[idx].short}`;
      return (BRAIN_INPUT_META[idx] && BRAIN_INPUT_META[idx].short) || `In ${idx}`;
    }
    if (idx < hiddenStart) {
      const outIdx = idx - numInputs;
      return (detail.output_names && detail.output_names[outIdx]) || `Out ${outIdx}`;
    }
    return `H${idx - hiddenStart + 1}`;
  }

  function neuronDescription(detail, idx) {
    const numInputs = detail.num_inputs || 0;
    const numOutputs = detail.num_outputs || 0;
    const hiddenStart = numInputs + numOutputs;
    if (idx < numInputs) {
      return (BRAIN_INPUT_META[idx] && BRAIN_INPUT_META[idx].desc) || "Sensory input channel";
    }
    if (idx < hiddenStart) {
      const kind = outputKindForIdx(detail, idx);
      return BRAIN_OUTPUT_DESC_BY_KIND[kind] || "Motor output channel";
    }
    return "Hidden interneuron (1-tick delay; dashed loops mark feedback/memory)";
  }

  function formatSigned(v, digits = 2) {
    if (Math.abs(v) < 0.005) return "0.00";
    return `${v >= 0 ? "+" : "−"}${Math.abs(v).toFixed(digits)}`;
  }

  function activationTextColor(v) {
    if (v > 0.08) return "#7dd3fc";
    if (v < -0.08) return "#fca5a5";
    return "#64748b";
  }

  function describeOutputAction(detail, idx, val) {
    const kind = outputKindForIdx(detail, idx);
    if (kind === "move") {
      if (val <= -0.88) {
        return { label: "Stopped", short: "Stop", cls: "is-neg", color: "#94a3b8" };
      }
      const pct = Math.max(0, Math.min(100, Math.round(((val + 1) * 0.5) * 100)));
      return { label: `Speed ${pct}%`, short: `${pct}%`, cls: pct >= 35 ? "is-pos" : "", color: pct >= 35 ? "#7dd3fc" : "#94a3b8" };
    }
    if (kind === "thrust") {
      if (val <= -0.88) return { label: "Stopped", short: "Stop", cls: "is-neg", color: "#94a3b8" };
      const pct = Math.max(0, Math.min(100, Math.round(((val + 1) * 0.5) * 100)));
      return { label: `Cruise ${pct}%`, short: `${pct}%`, cls: pct >= 35 ? "is-pos" : "", color: "#7dd3fc" };
    }
    if (kind === "turn") {
      if (Math.abs(val) < 0.08) return { label: "Straight", short: "Straight", cls: "", color: "#94a3b8" };
      const pct = Math.round(Math.abs(val) * 100);
      if (val < 0) return { label: `← Left ${pct}%`, short: `← L ${pct}%`, cls: "is-neg", color: "#fca5a5" };
      return { label: `Right ${pct}% →`, short: `R ${pct}% →`, cls: "is-pos", color: "#7dd3fc" };
    }
    if (kind === "sprint") {
      if (val > 0.15) {
        const pct = Math.round(Math.min(1, val) * 100);
        return { label: `Sprint ${pct}%`, short: `${pct}%`, cls: "is-sprint", color: "#fde047" };
      }
      return { label: "Off", short: "Off", cls: "", color: "#64748b" };
    }
    if (kind === "bite") {
      if (val >= 0.05) {
        const pct = Math.round(Math.min(1, val) * 100);
        return { label: `Biting ${pct}%`, short: `Bite ${pct}%`, cls: "is-bite", color: "#f472b6" };
      }
      return { label: "Jaw idle", short: "Idle", cls: "", color: "#64748b" };
    }
    return { label: formatSigned(val), short: formatSigned(val), cls: "", color: activationTextColor(val) };
  }

  function describeOutputMappingRule(kind) {
    if (kind === "move" || kind === "thrust") {
      return "Body map: (tanh + 1) / 2 → 0–100% speed (tanh 0.00 = 50% speed; ≤ −0.88 = stopped)";
    }
    if (kind === "turn") {
      return "Body map: −1.00 = full left · 0.00 = straight · +1.00 = full right";
    }
    if (kind === "bite") {
      return "Body map: tanh ≥ +0.05 bites (5–100% effort) · below +0.05 = jaw idle";
    }
    return "Body map: raw tanh activation in [−1.00, +1.00]";
  }

  function renderTanhStep(netSum, liveState) {
    const expected = Math.tanh(netSum);
    const satNote = Math.abs(netSum) >= 2.2
      ? (netSum > 0 ? " (saturated near +1)" : " (saturated near −1)")
      : "";
    const delayDiff = Math.abs(expected - liveState) >= 0.015
      ? `<div class="brain-calc-note">Live activation is <span class="mono">${escHtml(formatSigned(liveState, 2))}</span> because internal/memory wires read the previous tick (1-tick delay).</div>`
      : "";
    return `
      <div class="brain-calc-step">
        <div class="brain-detail-label">Step 2 · Squash Σ into [−1, +1] with tanh</div>
        <div class="brain-calc-eq mono">
          <span>tanh(${escHtml(formatSigned(netSum, 2))})</span>
          <span class="brain-calc-eq-val" style="color:${activationTextColor(liveState)}">= ${escHtml(formatSigned(expected, 2))}</span>
          ${satNote ? `<span class="muted">${escHtml(satNote)}</span>` : ""}
        </div>
        ${delayDiff}
      </div>
    `;
  }

  function renderBodyActionStep(kind, liveState, action) {
    let eqText;
    if (kind === "move" || kind === "thrust") {
      if (liveState <= -0.88) {
        eqText = `${formatSigned(liveState, 2)} ≤ −0.88  →  Stopped`;
      } else {
        const pct = Math.max(0, Math.min(100, Math.round(((liveState + 1) * 0.5) * 100)));
        eqText = `(${formatSigned(liveState, 2)} + 1) / 2  =  ${pct}%`;
      }
    } else if (kind === "turn") {
      if (Math.abs(liveState) < 0.08) {
        eqText = `|${formatSigned(liveState, 2)}| < 0.08  →  Straight`;
      } else {
        const pct = Math.round(Math.abs(liveState) * 100);
        eqText = liveState < 0 ? `${formatSigned(liveState, 2)}  →  ← Left ${pct}%` : `${formatSigned(liveState, 2)}  →  Right ${pct}% →`;
      }
    } else if (kind === "bite") {
      if (liveState >= 0.05) {
        const pct = Math.round(Math.min(1, liveState) * 100);
        eqText = `${formatSigned(liveState, 2)} ≥ +0.05  →  Biting ${pct}%`;
      } else {
        eqText = `${formatSigned(liveState, 2)} < +0.05  →  Jaw idle`;
      }
    } else {
      eqText = `tanh = ${formatSigned(liveState, 2)}`;
    }
    return `
      <div class="brain-calc-step">
        <div class="brain-detail-label">Step 3 · Convert tanh to body action</div>
        <div class="brain-calc-eq mono">
          <span style="color:${action.color};font-weight:700">${escHtml(eqText)}</span>
        </div>
        <div class="brain-calc-note">${escHtml(describeOutputMappingRule(kind))}</div>
      </div>
    `;
  }

  function graphOrderCompare(idxA, idxB, layout) {
    const posByIdx = layout && layout.posByIdx;
    const pA = posByIdx && posByIdx.get(idxA);
    const pB = posByIdx && posByIdx.get(idxB);
    if (pA && pB) {
      const colDiff = Math.round(pA.x / 20) - Math.round(pB.x / 20);
      if (colDiff !== 0) return colDiff;
      if (Math.abs(pA.y - pB.y) > 0.5) return pA.y - pB.y;
    }
    return idxA - idxB;
  }

  function renderIncomingLedger(detail, focusIdx, drivers, netSum, layout) {
    const numInputs = detail.num_inputs || 0;
    const wireDrivers = drivers
      .filter((d) => !d.isBias)
      .sort((a, b) => graphOrderCompare(a.fromIdx, b.fromIdx, layout));
    const biasDriver = drivers.find((d) => d.isBias);
    const ordered = biasDriver ? [...wireDrivers, biasDriver] : wireDrivers;

    let rowsHtml;
    if (ordered.length === 0) {
      rowsHtml = `<div class="muted">No incoming wires or bias.</div>`;
    } else {
      rowsHtml = ordered
        .map((d) => {
          const effectVal = d.idle ? (d.weight || 0) : d.signal;
          const verb = describeEffectVerb(detail, focusIdx, effectVal);
          const sigColor = d.idle
            ? "#64748b"
            : Math.abs(d.deltaW) >= LEARNED_HIGHLIGHT_MIN_DELTA
              ? "#facc15"
              : d.signal >= 0
                ? "#38bdf8"
                : "#f87171";
          const isSignedPre = d.fromIdx >= numInputs || isTemperatureInput(detail, d.fromIdx);
          const preStr = isSignedPre ? formatSigned(d.pre, 2) : d.pre.toFixed(2);
          const learnTag = !d.isBias && Math.abs(d.deltaW) >= LEARNED_HABIT_LIST_MIN_DELTA
            ? `<span class="brain-ledger-delta">Δ${escHtml(formatSigned(d.deltaW, 2))}</span>`
            : "";
          const recTag = d.isRecurrent ? " ↻" : (d.fromIdx >= numInputs ? " (1t)" : "");
          const rowTip = driverTooltip(detail, focusIdx, d, layout);
          const lhs = d.isBias
            ? `<span class="muted">resting bias</span>`
            : `<span>${escHtml(preStr)}</span> <span class="muted">×</span> <span>${escHtml(formatSigned(d.weight, 2))}</span>${learnTag}`;
          return `
            <div class="brain-ledger-row ${d.idle ? "is-idle" : ""}"${tipAttrs(rowTip)}>
              <div class="brain-ledger-top">
                <span class="brain-ledger-name">${escHtml(d.name)}${escHtml(recTag)}</span>
                <span class="brain-ledger-verb">${escHtml(verb)}</span>
              </div>
              <div class="brain-ledger-math mono">
                <span class="brain-ledger-lhs">${lhs}</span>
                <span class="brain-ledger-res" style="color:${sigColor}">= ${escHtml(formatSigned(d.signal, 2))}</span>
              </div>
            </div>
          `;
        })
        .join("");
    }

    return `
      <div class="brain-calc-step">
        <div class="brain-detail-label">Step 1 · Multiply each input by its weight, then add bias</div>
        <div class="brain-ledger">
          ${rowsHtml}
          <div class="brain-ledger-total mono">
            <span>Total sum (Σ)</span>
            <span>= ${escHtml(formatSigned(netSum, 2))}</span>
          </div>
        </div>
      </div>
    `;
  }

  function describeInputState(detail, idx, val) {
    if (isTemperatureInput(detail, idx)) {
      const word = val >= 0.30 ? "Warm" : val <= -0.30 ? "Freezing" : "Cool";
      return { text: `${word} (${formatSigned(val)})`, range: "[−1..+1]", color: val >= 0 ? "#7dd3fc" : "#fca5a5" };
    }
    const pct = Math.max(0, Math.min(100, Math.round(val * 100)));
    const name = detail && detail.input_names && detail.input_names[idx];
    if (name === "Energy" || idx === 20) {
      return { text: `${pct}% full (${val.toFixed(2)})`, range: "[0..1]", color: pct >= 35 ? "#7dd3fc" : "#fca5a5" };
    }
    if ((name && name.startsWith("Pain")) || (idx >= 22 && idx <= 25)) {
      if (val < 0.02) return { text: "No pain (0.00)", range: "[0..1]", color: "#64748b" };
      return { text: `Pain ${pct}% (${val.toFixed(2)})`, range: "[0..1]", color: "#fb7185" };
    }
    if (val < 0.02) {
      return { text: "Idle (0.00)", range: "[0..1]", color: "#64748b" };
    }
    return { text: `Active ${pct}% (${val.toFixed(2)})`, range: "[0..1]", color: "#7dd3fc" };
  }

  function fmtTermMath(pre, weight, signal, isSignedPre) {
    const preStr = isSignedPre ? formatSigned(pre, 2) : pre.toFixed(2);
    return `${preStr} × ${formatSigned(weight, 2)} = ${formatSigned(signal, 2)}`;
  }

  function describeEffectVerb(detail, targetIdx, signedVal) {
    const numInputs = detail.num_inputs || 0;
    const numOutputs = detail.num_outputs || 0;
    const hiddenStart = numInputs + numOutputs;
    if (Math.abs(signedVal) < 0.005) return "neutral";
    const pos = signedVal > 0;
    if (targetIdx >= numInputs && targetIdx < hiddenStart) {
      const kind = outputKindForIdx(detail, targetIdx);
      if (kind === "move" || kind === "thrust") return pos ? "faster" : "brake";
      if (kind === "turn") return pos ? "right →" : "← left";
      if (kind === "sprint") return pos ? "sprint" : "no sprint";
      if (kind === "bite") return pos ? "bite" : "hold";
    }
    return pos ? "excite" : "inhibit";
  }

  function collectIncomingDrivers(detail, targetIdx, recurrentEdges = null) {
    const numInputs = detail.num_inputs || 0;
    const conns = detail.genome.connections || [];
    const learnedWeights = detail.learned_weights || [];
    const biases = detail.genome.biases || [];
    const states = detail.brain_state || [];
    const recSet = recurrentEdges || computeHiddenLayers(detail).recurrentEdges;
    const drivers = [];

    if (targetIdx >= numInputs && targetIdx < biases.length) {
      const b = biases[targetIdx];
      drivers.push({
        fromIdx: -1,
        name: "Resting bias",
        briefName: "Bias",
        pre: 1,
        signal: b,
        weight: null,
        deltaW: 0,
        isBias: true,
        isSelf: false,
        isRecurrent: false,
        idle: Math.abs(b) < 0.015,
      });
    }

    for (let ci = 0; ci < conns.length; ci++) {
      const c = conns[ci];
      if (c.to !== targetIdx) continue;
      const liveW = ci < learnedWeights.length ? learnedWeights[ci] : c.weight;
      const deltaW = liveW - c.weight;
      const pre = states[c.from] || 0;
      const signal = pre * liveW;
      const isSelf = c.from === c.to;
      drivers.push({
        fromIdx: c.from,
        name: isSelf ? "Self memory loop" : neuronDisplayName(detail, c.from, false),
        briefName: isSelf ? "Self loop" : neuronBriefName(detail, c.from),
        pre,
        signal,
        weight: liveW,
        deltaW,
        isBias: false,
        isSelf,
        isRecurrent: recSet.has(ci),
        idle: Math.abs(signal) < 0.015,
      });
    }

    drivers.sort((a, b) => {
      if (a.idle !== b.idle) return a.idle ? 1 : -1;
      const diff = Math.abs(b.signal) - Math.abs(a.signal);
      if (Math.abs(diff) > 0.005) return diff;
      return Math.abs(b.weight || 0) - Math.abs(a.weight || 0);
    });
    return drivers;
  }

  function outputTooltip(detail, outIdx, act) {
    const kind = outputKindForIdx(detail, outIdx);
    const name = neuronDisplayName(detail, outIdx, false);
    const valStr = formatSigned(act);
    if (kind === "move") {
      return {
        title: `${name} (Forward Speed)`,
        desc: `Motor output in [−1, +1] (now ${valStr}). Maps smoothly from 0% (−1, conserves energy in cover) to 100% (+1, convex energy cost).`,
      };
    }
    if (kind === "turn") {
      return {
        title: `${name} (Steering)`,
        desc: `Motor output in [−1, +1] (now ${valStr}). Negative steers left (CCW), positive steers right (CW), and near 0 moves straight.`,
      };
    }
    if (kind === "bite") {
      return {
        title: `${name} (Mouth / Mandibles)`,
        desc: `Motor output in [−1, +1] (now ${valStr}). Values ≥ +0.05 actively bite to graze plants, feed on carcasses, or strike living prey inside the ±60° forward jaw cone (slows movement by up to 25% and spends jaw-muscle energy, plus heavy mandible cost & cooldown when striking); below +0.05 jaws stay closed.`,
      };
    }
    return {
      title: name,
      desc: `${neuronDescription(detail, outIdx)}. Current output: ${valStr}.`,
    };
  }

  function driverTooltip(detail, targetIdx, d, layout) {
    const numInputs = detail.num_inputs || 0;
    const numOutputs = detail.num_outputs || 0;
    const hiddenStart = numInputs + numOutputs;
    const targetName = neuronDisplayName(detail, targetIdx, false);
    const verb = describeEffectVerb(detail, targetIdx, d.idle ? (d.weight || 0) : d.signal);
    const learnedNote = Math.abs(d.deltaW) >= LEARNED_HABIT_LIST_MIN_DELTA
      ? ` Shifted Δ${formatSigned(d.deltaW, 3)} by lifetime Hebbian learning.`
      : "";

    if (d.isBias) {
      const dirHint = d.signal >= 0
        ? `pushes ${targetName} positive (${verb}) by default`
        : `pulls ${targetName} negative (${verb}) by default`;
      return {
        title: "Resting Bias (Default Habit)",
        desc: `An evolvable constant offset added to ${targetName} every tick — even with zero sensory input. Currently ${formatSigned(d.signal)}, so it ${dirHint} unless senses override it.`,
      };
    }
    if (d.isSelf) {
      return {
        title: "Self Memory Loop (↻ 1-Tick)",
        desc: `Feeds ${targetName}'s own activation from the previous tick back into itself (w ${formatSigned(d.weight)}), holding a fading short-term memory trace across ticks. Signal now: ${formatSigned(d.signal)}.${learnedNote}`,
      };
    }
    if (d.fromIdx >= 0 && d.fromIdx < numInputs) {
      const fullName = neuronDisplayName(detail, d.fromIdx, false);
      const senseDesc = neuronDescription(detail, d.fromIdx);
      const preText = isTemperatureInput(detail, d.fromIdx) ? formatSigned(d.pre) : d.pre.toFixed(2);
      const mathPart = d.idle
        ? `Currently idle (reading ${preText}); when active, weight ${formatSigned(d.weight)} pushes ${targetName} → ${verb}.`
        : `Reading ${preText} × weight ${formatSigned(d.weight)} = ${formatSigned(d.signal)} (${verb}).`;
      return {
        title: fullName,
        desc: `${senseDesc}. ${mathPart}${learnedNote}`,
      };
    }
    if (d.fromIdx >= numInputs && d.fromIdx < hiddenStart) {
      const srcOut = neuronDisplayName(detail, d.fromIdx, false);
      return {
        title: `${srcOut} Feedback (↻ 1-Tick)`,
        desc: `Recurrent efference copy feeding the previous tick's ${srcOut} output (${formatSigned(d.pre)}) into ${targetName} via weight ${formatSigned(d.weight)} = ${formatSigned(d.signal)} (${verb}).${learnedNote}`,
      };
    }
    const pos = layout && layout.posByIdx && layout.posByIdx.get(d.fromIdx);
    const layerInfo = pos && pos.layer && layout.numLayers > 1 ? ` (Layer ${pos.layer}/${layout.numLayers})` : "";
    const loopInfo = d.isRecurrent
      ? "via a 1-tick recurrent memory loop (↻)"
      : "within the same tick";
    const mathPart = d.idle
      ? `Currently idle; weight ${formatSigned(d.weight)} pushes ${targetName} → ${verb}.`
      : `State ${formatSigned(d.pre)} × weight ${formatSigned(d.weight)} = ${formatSigned(d.signal)} (${verb}).`;
    return {
      title: `${neuronDisplayName(detail, d.fromIdx, false)}${layerInfo}`,
      desc: `Interneuron driving ${targetName} ${loopInfo}. ${mathPart}${learnedNote}`,
    };
  }

  function tipAttrs(tip) {
    if (!tip) return "";
    return ` data-tip-title="${escHtml(tip.title)}" data-tip-body="${escHtml(tip.desc)}"`;
  }

  function renderBrainActionStrip(container, detail) {
    if (!container || !detail) return;
    const numInputs = detail.num_inputs || 0;
    const numOutputs = detail.num_outputs || 0;
    const states = detail.brain_state || [];
    const pills = [];
    for (let i = 0; i < numOutputs; i++) {
      const idx = numInputs + i;
      const name = neuronDisplayName(detail, idx, false);
      const act = states[idx] || 0;
      const desc = describeOutputAction(detail, idx, act);
      pills.push(`
        <div class="brain-action-pill ${desc.cls}">
          <span class="k">${escHtml(name)}</span>
          <span class="v mono">${escHtml(desc.label)}</span>
        </div>
      `);
    }
    container.innerHTML = pills.join("");
  }

  function renderBrainDetailCard(view, detail) {
    const card = view.detailCard;
    const layout = view.layout;
    if (!card || !detail) return;

    const numInputs = detail.num_inputs || 0;
    const numOutputs = detail.num_outputs || 0;
    const hiddenStart = numInputs + numOutputs;
    const conns = detail.genome.connections || [];
    const learnedWeights = detail.learned_weights || [];
    const states = detail.brain_state || [];

    const focusIdx = view.hoverIdx !== null ? view.hoverIdx : view.pinnedIdx;
    const hasFocus = focusIdx !== null && layout && layout.posByIdx.has(focusIdx);

    // Default idle summary: crisp scannable rows showing top active drivers per motor output.
    if (!hasFocus) {
      const maxDrivers = view.wide ? 3 : 2;
      const blocks = [];
      for (let i = 0; i < numOutputs; i++) {
        const outIdx = numInputs + i;
        const name = neuronDisplayName(detail, outIdx, false);
        const act = states[outIdx] || 0;
        const action = describeOutputAction(detail, outIdx, act);
        const outTip = outputTooltip(detail, outIdx, act);
        const allDrivers = collectIncomingDrivers(detail, outIdx, layout && layout.recurrentEdges);
        const netSum = allDrivers.reduce((acc, d) => acc + d.signal, 0);
        const drivers = allDrivers.filter((d) => !d.idle);
        const stageLine = `<div class="brain-summary-stage mono">Σ ${escHtml(formatSigned(netSum, 2))} → tanh ${escHtml(formatSigned(act, 2))} → <span style="color:${action.color}">${escHtml(action.label)}</span></div>`;
        let bodyHtml;
        if (drivers.length === 0) {
          const idleTip = {
            title: `${name}: No Active Drivers`,
            desc: `All incoming sensory signals and resting bias on ${name} are near zero right now (Σ ≈ 0.00 → tanh 0.00).`,
          };
          bodyHtml = `<div class="brain-summary-idle"${tipAttrs(idleTip)}>Neutral (no active drivers)</div>`;
        } else {
          const rows = drivers
            .slice(0, maxDrivers)
            .map((d) => {
              const verb = describeEffectVerb(detail, outIdx, d.signal);
              const sigColor = Math.abs(d.deltaW) >= LEARNED_HIGHLIGHT_MIN_DELTA ? "#facc15" : d.signal >= 0 ? "#7dd3fc" : "#fca5a5";
              const recTag = d.isRecurrent ? " ↻" : "";
              const rowTip = driverTooltip(detail, outIdx, d, layout);
              const isSignedPre = d.fromIdx >= numInputs || isTemperatureInput(detail, d.fromIdx);
              const preStr = isSignedPre ? formatSigned(d.pre, 2) : d.pre.toFixed(2);
              const lhs = d.isBias
                ? `<span class="muted">resting bias</span>`
                : `<span>${escHtml(preStr)}</span> <span class="muted">×</span> <span>${escHtml(formatSigned(d.weight, 2))}</span>`;
              return `
                <div class="brain-ledger-row"${tipAttrs(rowTip)}>
                  <div class="brain-ledger-top">
                    <span class="brain-ledger-name">${escHtml(d.briefName || d.name)}${escHtml(recTag)}</span>
                    <span class="brain-ledger-verb">${escHtml(verb)}</span>
                  </div>
                  <div class="brain-ledger-math mono">
                    <span class="brain-ledger-lhs">${lhs}</span>
                    <span class="brain-ledger-res" style="color:${sigColor}">= ${escHtml(formatSigned(d.signal, 2))}</span>
                  </div>
                </div>
              `;
            })
            .join("");
          const moreNote = drivers.length > maxDrivers
            ? `<div class="brain-calc-note">+${drivers.length - maxDrivers} more — click ${escHtml(name)} for full sum</div>`
            : "";
          bodyHtml = `<div class="brain-ledger">${rows}${moreNote}</div>`;
        }
        blocks.push(`
          <div class="brain-summary-item">
            <div class="brain-summary-head"${tipAttrs(outTip)}>
              <strong>${escHtml(name)}</strong>
              <span class="mono" style="color:${action.color};font-weight:700">${escHtml(action.label)}</span>
            </div>
            ${stageLine}
            ${bodyHtml}
          </div>
        `);
      }
      const modeBadge = brainViewFrozen
        ? `Frozen · t ${(frozenBrainTick || 0).toLocaleString()}${frozenOrgDied ? " (died)" : ""}`
        : "Live";
      const headerTip = {
        title: "Action Drivers",
        desc: "The strongest signals pushing each motor output right now. Each output sums its resting Bias plus all incoming signals (input × weight), then squashes the total with tanh into [−1, +1].",
      };
      const recSet = (layout && layout.recurrentEdges) || computeHiddenLayers(detail).recurrentEdges;
      let recSectionHtml = "";
      if (recSet && recSet.size > 0) {
        const recEntries = [];
        for (const ci of recSet) {
          const c = conns[ci];
          if (!c) continue;
          const liveW = ci < learnedWeights.length ? learnedWeights[ci] : c.weight;
          const deltaW = liveW - c.weight;
          const srcVal = states[c.from] || 0;
          const signal = srcVal * liveW;
          const isSelf = c.from === c.to;
          const edgeLabel = isSelf
            ? `${neuronDisplayName(detail, c.from, true)} ↻ (self)`
            : `${neuronDisplayName(detail, c.from, true)} → ${neuronDisplayName(detail, c.to, true)} ↻`;
          recEntries.push({ ci, c, liveW, deltaW, signal, isSelf, edgeLabel });
        }
        recEntries.sort((a, b) => Math.abs(b.signal) - Math.abs(a.signal) || Math.abs(b.liveW) - Math.abs(a.liveW));
        const maxRecRows = view.wide ? 8 : 5;
        const recRows = recEntries
          .slice(0, maxRecRows)
          .map((r) => {
            const idle = Math.abs(r.signal) < 0.015;
            const sigColor = idle
              ? "#c084fc"
              : Math.abs(r.deltaW) >= LEARNED_HIGHLIGHT_MIN_DELTA
                ? "#facc15"
                : r.signal >= 0
                  ? "#7dd3fc"
                  : "#fca5a5";
            const kindDesc = r.isSelf
              ? "Self-memory loop feeding this neuron's previous tick back into itself (1-tick delay)."
              : "Recurrent feedback synapse feeding a previous-tick activation backward in the network (1-tick delay).";
            const tip = {
              title: r.edgeLabel,
              desc: `${kindDesc} Weight ${formatSigned(r.liveW, 2)}, live signal ${formatSigned(r.signal, 2)}. Click to pin neuron.`,
            };
            return `
              <div class="brain-rec-row" data-pin-neuron="${r.c.to}"${tipAttrs(tip)}>
                <span class="brain-rec-edge">${escHtml(r.edgeLabel)}</span>
                <span class="brain-rec-meta mono">
                  <span class="muted">w ${escHtml(formatSigned(r.liveW, 2))}</span>
                  <span style="color:${sigColor};font-weight:700">${idle ? "idle" : `sig ${escHtml(formatSigned(r.signal, 2))}`}</span>
                </span>
              </div>
            `;
          })
          .join("");
        const moreRec = recEntries.length > maxRecRows
          ? `<div class="muted" style="font-size:0.65rem;padding:0.12rem 0.28rem">+${recEntries.length - maxRecRows} more recurrent loops</div>`
          : "";
        recSectionHtml = `
          <div class="brain-rec-section">
            <div class="brain-rec-head">
              <span class="brain-detail-label">Recurrent loops (${recEntries.length}↻)</span>
              <span class="muted mono" style="font-size:0.64rem">1-tick memory</span>
            </div>
            ${recRows}${moreRec}
          </div>
        `;
      }

      // Learned Habits section: ranks synapses shifted most by lifetime Hebbian plasticity.
      const learnedEntries = collectLearnedHabits(detail);
      let learnedSectionHtml = "";
      if (learnedEntries.length > 0) {
        const lr = detail.genome.learning_rate || 0;
        const fr = detail.genome.forget_rate || 0;
        const maxLearnedRows = view.wide ? 8 : 5;
        const lRows = learnedEntries
          .slice(0, maxLearnedRows)
          .map((item) => {
            const verb = describeEffectVerb(detail, item.c.to, item.liveW);
            const changeVerb = item.flipped ? "reversed" : item.strengthened ? "strengthened" : "weakened";
            const tagCls = item.flipped ? "flip" : item.strengthened ? "up" : "down";
            const tagText = item.flipped ? "⇄ flip" : item.strengthened ? "↑" : "↓";
            const tip = {
              title: `${item.edgeLabel} (${changeVerb})`,
              desc: `Lifetime Hebbian learning ${changeVerb} this synapse (${verb}) from inherited w ${formatSigned(item.baseW, 2)} to live w ${formatSigned(item.liveW, 2)} (Δ${formatSigned(item.deltaW, 3)}). Click to pin target neuron.`,
            };
            return `
              <div class="brain-rec-row" data-pin-neuron="${item.c.to}"${tipAttrs(tip)}>
                <span class="brain-rec-edge">${escHtml(item.edgeLabel)}</span>
                <span class="brain-rec-meta mono">
                  <span class="brain-learned-tag ${tagCls}">${tagText}</span>
                  <span class="muted">${escHtml(formatSigned(item.baseW, 2))}→${escHtml(formatSigned(item.liveW, 2))}</span>
                  <span style="color:#facc15;font-weight:700">Δ${escHtml(formatSigned(item.deltaW, 2))}</span>
                </span>
              </div>
            `;
          })
          .join("");
        const moreLearned = learnedEntries.length > maxLearnedRows
          ? `<div class="muted" style="font-size:0.65rem;padding:0.12rem 0.28rem">+${learnedEntries.length - maxLearnedRows} more learned shifts</div>`
          : "";
        learnedSectionHtml = `
          <div class="brain-learned-section">
            <div class="brain-learned-head">
              <span class="brain-detail-label">Learned habits (${learnedEntries.length}Δ)</span>
              <span class="muted mono" style="font-size:0.64rem">LR ${lr.toFixed(3)} · FR ${fr.toFixed(4)}</span>
            </div>
            ${lRows}${moreLearned}
          </div>
        `;
      }

      card.innerHTML = `
        <div class="brain-detail-head">
          <span class="brain-detail-label brain-tip-label" style="margin-bottom:0"${tipAttrs(headerTip)}>Action drivers</span>
          <span class="brain-detail-badge mono" style="color:${brainViewFrozen ? "#7dd3fc" : "#64748b"}">${escHtml(modeBadge)}</span>
        </div>
        <div class="brain-summary-block" style="margin-top:0.32rem">${blocks.join("")}</div>
        ${learnedSectionHtml}
        ${recSectionHtml}
      `;
      return;
    }

    const title = neuronDisplayName(detail, focusIdx, false);
    const desc = neuronDescription(detail, focusIdx);
    const state = states[focusIdx] || 0;
    const isPinned = view.pinnedIdx === focusIdx;
    const pinFooterHtml = isPinned
      ? `<div class="brain-detail-footer"><span>Pinned</span></div>`
      : "";

    // Case 1: Input neuron — show sensor value -> multiplied by each outgoing synapse weight.
    if (focusIdx < numInputs) {
      const inpState = describeInputState(detail, focusIdx, state);
      const isSignedInp = isTemperatureInput(detail, focusIdx);
      const valStr = isSignedInp ? formatSigned(state, 2) : state.toFixed(2);
      const outgoing = [];
      for (let ci = 0; ci < conns.length; ci++) {
        const c = conns[ci];
        if (c.from !== focusIdx) continue;
        const liveW = ci < learnedWeights.length ? learnedWeights[ci] : c.weight;
        const deltaW = liveW - c.weight;
        const signal = state * liveW;
        outgoing.push({
          toIdx: c.to,
          toName: neuronDisplayName(detail, c.to, false),
          liveW,
          deltaW,
          signal,
          idle: Math.abs(signal) < 0.01,
        });
      }
      outgoing.sort((a, b) => graphOrderCompare(a.toIdx, b.toIdx, layout));

      let rowsHtml;
      if (outgoing.length === 0) {
        rowsHtml = `<div class="muted">Not wired to any neuron — this organism ignores this sense.</div>`;
      } else {
        rowsHtml = outgoing
          .map((o) => {
            const verb = describeEffectVerb(detail, o.toIdx, o.idle ? o.liveW : o.signal);
            const sigColor = o.idle ? "#64748b" : Math.abs(o.deltaW) >= LEARNED_HIGHLIGHT_MIN_DELTA ? "#facc15" : o.signal >= 0 ? "#38bdf8" : "#f87171";
            const learnTag = Math.abs(o.deltaW) >= LEARNED_HABIT_LIST_MIN_DELTA
              ? `<span class="brain-ledger-delta">Δ${escHtml(formatSigned(o.deltaW, 2))}</span>`
              : "";
            return `
              <div class="brain-ledger-row ${o.idle ? "is-idle" : ""}">
                <div class="brain-ledger-top">
                  <span class="brain-ledger-name">→ ${escHtml(o.toName)}</span>
                  <span class="brain-ledger-verb">${o.idle ? `when active: ${escHtml(verb)}` : escHtml(verb)}</span>
                </div>
                <div class="brain-ledger-math mono">
                  <span class="brain-ledger-lhs"><span>${escHtml(valStr)}</span> <span class="muted">×</span> <span>${escHtml(formatSigned(o.liveW, 2))}</span>${learnTag}</span>
                  <span class="brain-ledger-res" style="color:${sigColor}">= ${escHtml(formatSigned(o.signal, 2))}</span>
                </div>
              </div>
            `;
          })
          .join("");
      }

      card.innerHTML = `
        <div class="brain-detail-head">
          <span class="brain-detail-title">${escHtml(title)}</span>
          <span class="brain-detail-badge mono" style="color:${inpState.color}">${escHtml(inpState.text)}</span>
        </div>
        <div class="brain-detail-desc">${escHtml(desc)}</div>
        <div class="brain-calc-step">
          <div class="brain-detail-label">Step 1 · Raw sensory reading (${escHtml(inpState.range)})</div>
          <div class="brain-calc-eq mono">
            <span>value</span>
            <span class="brain-calc-eq-val" style="color:${inpState.color}">= ${escHtml(valStr)}</span>
          </div>
        </div>
        <div class="brain-calc-step">
          <div class="brain-detail-label">Step 2 · Multiply by each wire's weight (value × weight)</div>
          <div class="brain-ledger">${rowsHtml}</div>
        </div>
        ${pinFooterHtml}
      `;
      return;
    }

    // Case 2: Output neuron — complete Step 1 (full sum ledger) -> Step 2 (tanh) -> Step 3 (body action).
    if (focusIdx < hiddenStart) {
      const action = describeOutputAction(detail, focusIdx, state);
      const kind = outputKindForIdx(detail, focusIdx);
      const drivers = collectIncomingDrivers(detail, focusIdx, layout && layout.recurrentEdges);
      const netPush = drivers.reduce((acc, d) => acc + d.signal, 0);

      card.innerHTML = `
        <div class="brain-detail-head">
          <span class="brain-detail-title">${escHtml(title)}</span>
          <span class="brain-detail-badge mono" style="color:${action.color}">${escHtml(action.label)}</span>
        </div>
        <div class="brain-detail-desc">${escHtml(desc)}</div>
        ${renderIncomingLedger(detail, focusIdx, drivers, netPush, layout)}
        ${renderTanhStep(netPush, state)}
        ${renderBodyActionStep(kind, state, action)}
        ${pinFooterHtml}
      `;
      return;
    }

    // Case 3: Hidden neuron — complete Step 1 (full sum ledger) -> Step 2 (tanh) -> Step 3 (outgoing push).
    const incoming = collectIncomingDrivers(detail, focusIdx, layout && layout.recurrentEdges);
    const netSum = incoming.reduce((acc, d) => acc + d.signal, 0);
    const outgoing = [];
    for (let ci = 0; ci < conns.length; ci++) {
      const c = conns[ci];
      if (c.from !== focusIdx) continue;
      const liveW = ci < learnedWeights.length ? learnedWeights[ci] : c.weight;
      const deltaW = liveW - c.weight;
      const signal = state * liveW;
      outgoing.push({
        toIdx: c.to,
        toName: c.to === focusIdx ? "Self memory loop" : neuronDisplayName(detail, c.to, false),
        liveW,
        deltaW,
        signal,
        idle: Math.abs(signal) < 0.01,
      });
    }
    outgoing.sort((a, b) => graphOrderCompare(a.toIdx, b.toIdx, layout));

    const outHtml = outgoing.length === 0
      ? `<div class="muted">Not connected to any downstream neuron.</div>`
      : outgoing.map((o) => {
          const verb = describeEffectVerb(detail, o.toIdx, o.idle ? o.liveW : o.signal);
          const sigColor = o.idle ? "#64748b" : Math.abs(o.deltaW) >= LEARNED_HIGHLIGHT_MIN_DELTA ? "#facc15" : o.signal >= 0 ? "#38bdf8" : "#f87171";
          const learnTag = Math.abs(o.deltaW) >= LEARNED_HABIT_LIST_MIN_DELTA
            ? `<span class="brain-ledger-delta">Δ${escHtml(formatSigned(o.deltaW, 2))}</span>`
            : "";
          return `
            <div class="brain-ledger-row ${o.idle ? "is-idle" : ""}">
              <div class="brain-ledger-top">
                <span class="brain-ledger-name">→ ${escHtml(o.toName)}</span>
                <span class="brain-ledger-verb">${escHtml(verb)}</span>
              </div>
              <div class="brain-ledger-math mono">
                <span class="brain-ledger-lhs"><span>${escHtml(formatSigned(state, 2))}</span> <span class="muted">×</span> <span>${escHtml(formatSigned(o.liveW, 2))}</span>${learnTag}</span>
                <span class="brain-ledger-res" style="color:${sigColor}">= ${escHtml(formatSigned(o.signal, 2))}</span>
              </div>
            </div>
          `;
        }).join("");

    const focusPos = layout && layout.posByIdx.get(focusIdx);
    const layerTag = focusPos && focusPos.layer && layout.numLayers > 1
      ? `L${focusPos.layer}/${layout.numLayers} · `
      : "";

    card.innerHTML = `
      <div class="brain-detail-head">
        <span class="brain-detail-title">${escHtml(title)}</span>
        <span class="brain-detail-badge mono" style="color:${activationTextColor(state)}">${escHtml(layerTag)}tanh ${escHtml(formatSigned(state))}</span>
      </div>
      <div class="brain-detail-desc">${escHtml(desc)}</div>
      ${renderIncomingLedger(detail, focusIdx, incoming, netSum, layout)}
      ${renderTanhStep(netSum, state)}
      <div class="brain-calc-step">
        <div class="brain-detail-label">Step 3 · Send tanh to next neurons (1-tick delay)</div>
        <div class="brain-ledger">${outHtml}</div>
      </div>
      ${pinFooterHtml}
    `;
  }

  // Computes cycle-aware topological hidden layers (1..numLayers) and classifies genuine
  // recurrent synapses (self-loops, output feedback, and hidden cycle back-edges) matching
  // internal/brain/brain.go 1-to-1.
  function computeHiddenLayers(detail) {
    const neuronCount = (detail && detail.genome && detail.genome.neuron_count) || 0;
    const numInputs = (detail && detail.num_inputs) || 0;
    const numOutputs = (detail && detail.num_outputs) || 0;
    const hiddenStart = numInputs + numOutputs;
    const conns = (detail && detail.genome && detail.genome.connections) || [];

    const hidden = [];
    for (let idx = hiddenStart; idx < neuronCount; idx++) hidden.push(idx);
    const layerByIdx = new Map();
    const recurrentEdges = new Set();
    if (hidden.length === 0) {
      for (let ci = 0; ci < conns.length; ci++) {
        if (conns[ci].from >= numInputs) recurrentEdges.add(ci);
      }
      return { layers: [], layerByIdx, numLayers: 0, recurrentEdges };
    }

    const hiddenSet = new Set(hidden);
    const hiddenOut = new Map();
    const fwdAdj = new Map();
    const revAdj = new Map();
    const fwdFromInputs = new Set();

    for (const h of hidden) hiddenOut.set(h, []);

    for (const c of conns) {
      const u = c.from;
      const v = c.to;
      if (u === v || u < 0 || v < 0 || u >= neuronCount || v >= neuronCount) continue;
      if (u < numInputs && hiddenSet.has(v)) fwdFromInputs.add(v);
      if (u < numInputs || hiddenSet.has(u)) {
        if (!fwdAdj.has(u)) fwdAdj.set(u, []);
        fwdAdj.get(u).push(v);
      }
      if (!revAdj.has(v)) revAdj.set(v, []);
      revAdj.get(v).push(u);
      if (hiddenSet.has(u) && hiddenSet.has(v)) {
        hiddenOut.get(u).push(v);
      }
    }

    // 1. Shortest distance from inputs (ignoring Output -> Hidden feedback).
    const distIn = new Map();
    const qIn = [];
    for (let i = 0; i < numInputs; i++) {
      distIn.set(i, 0);
      qIn.push(i);
    }
    for (let qi = 0; qi < qIn.length; qi++) {
      const u = qIn[qi];
      const d = distIn.get(u);
      const nexts = fwdAdj.get(u);
      if (!nexts) continue;
      for (const v of nexts) {
        if (hiddenSet.has(v) && !distIn.has(v)) {
          distIn.set(v, d + 1);
          qIn.push(v);
        }
      }
    }

    // 2. Shortest reverse distance to outputs.
    const distOut = new Map();
    const qOut = [];
    for (let o = numInputs; o < hiddenStart; o++) {
      distOut.set(o, 0);
      qOut.push(o);
    }
    for (let qi = 0; qi < qOut.length; qi++) {
      const v = qOut[qi];
      const d = distOut.get(v);
      const prevs = revAdj.get(v);
      if (!prevs) continue;
      for (const u of prevs) {
        if (hiddenSet.has(u) && !distOut.has(u)) {
          distOut.set(u, d + 1);
          qOut.push(u);
        }
      }
    }

    // 3. Pairwise reachability among hidden neurons to identify mutual cycles (SCCs).
    const reach = new Map();
    for (const start of hidden) {
      const vis = new Set();
      const stack = [...(hiddenOut.get(start) || [])];
      while (stack.length > 0) {
        const cur = stack.pop();
        if (vis.has(cur)) continue;
        vis.add(cur);
        const nexts = hiddenOut.get(cur);
        if (nexts) {
          for (const nxt of nexts) {
            if (!vis.has(nxt)) stack.push(nxt);
          }
        }
      }
      reach.set(start, vis);
    }

    const compareOrder = (u, v) => {
      const diU = distIn.has(u) ? distIn.get(u) : Infinity;
      const diV = distIn.has(v) ? distIn.get(v) : Infinity;
      if (diU !== diV) return diU - diV;
      const doU = distOut.has(u) ? distOut.get(u) : Infinity;
      const doV = distOut.has(v) ? distOut.get(v) : Infinity;
      if (doU !== doV) return doV - doU;
      return u - v;
    };

    // 4. Classify genuine recurrent edges and build the guaranteed-acyclic forward hidden DAG.
    const dagOut = new Map();
    const inDeg = new Map();
    const dagSeen = new Set();
    for (const h of hidden) {
      dagOut.set(h, []);
      inDeg.set(h, 0);
    }
    for (let ci = 0; ci < conns.length; ci++) {
      const u = conns[ci].from;
      const v = conns[ci].to;
      if (u === v || (u >= numInputs && u < hiddenStart)) {
        recurrentEdges.add(ci);
      } else if (hiddenSet.has(u) && hiddenSet.has(v)) {
        if (reach.get(v).has(u) && compareOrder(u, v) > 0) {
          recurrentEdges.add(ci);
        } else {
          const edgeKey = `${u}->${v}`;
          if (!dagSeen.has(edgeKey)) {
            dagSeen.add(edgeKey);
            dagOut.get(u).push(v);
            inDeg.set(v, inDeg.get(v) + 1);
          }
        }
      }
    }

    // 5. Kahn topological sort + longest-path depth assignment (1-indexed).
    const depth = new Map();
    const queue = [];
    for (const h of hidden) {
      depth.set(h, 1);
      if (inDeg.get(h) === 0) queue.push(h);
    }
    for (let qi = 0; qi < queue.length; qi++) {
      const u = queue[qi];
      const du = depth.get(u);
      for (const v of dagOut.get(u)) {
        if (du + 1 > depth.get(v)) depth.set(v, du + 1);
        const nd = inDeg.get(v) - 1;
        inDeg.set(v, nd);
        if (nd === 0) queue.push(v);
      }
    }

    let maxDepth = 1;
    for (const h of hidden) {
      const d = depth.get(h) || 1;
      if (d > maxDepth) maxDepth = d;
    }

    // Place input-less bias pacemaker neurons near the output side they drive.
    if (maxDepth > 1) {
      for (const h of hidden) {
        if (!distIn.has(h) && !fwdFromInputs.has(h) && (dagOut.get(h) || []).length === 0) {
          depth.set(h, maxDepth);
        }
      }
    }

    const rawBuckets = new Map();
    for (const h of hidden) {
      const d = depth.get(h) || 1;
      if (!rawBuckets.has(d)) rawBuckets.set(d, []);
      rawBuckets.get(d).push(h);
    }
    const sortedDepths = Array.from(rawBuckets.keys()).sort((a, b) => a - b);
    const layers = sortedDepths.map((d) => rawBuckets.get(d));
    for (let li = 0; li < layers.length; li++) {
      for (const h of layers[li]) layerByIdx.set(h, li + 1);
    }
    return { layers, layerByIdx, numLayers: layers.length, recurrentEdges };
  }

  function renderBrainView(view, detail) {
    const canvas = view.canvas;
    if (!canvas || !detail) return;
    const wide = view.wide;
    const rectW = canvas.clientWidth;
    if (rectW <= 0) return;

    const neuronCount = detail.genome.neuron_count || 0;
    const numInputs = detail.num_inputs || 0;
    const numOutputs = detail.num_outputs || 0;
    const hiddenStart = numInputs + numOutputs;
    const conns = detail.genome.connections || [];
    const learnedWeights = detail.learned_weights || [];
    const states = detail.brain_state || [];

    const wiredSet = new Set();
    for (const c of conns) {
      wiredSet.add(c.from);
      wiredSet.add(c.to);
    }

    // Build visible input groups (with fallback for any extra input indices beyond 31).
    const groupedIndices = new Set();
    const activeGroups = [];
    for (const g of BRAIN_INPUT_GROUPS) {
      const visible = [];
      for (const idx of g.indices) {
        if (idx >= numInputs) continue;
        groupedIndices.add(idx);
        if (brainFilter === "wired" && !wiredSet.has(idx)) continue;
        visible.push(idx);
      }
      if (visible.length > 0) {
        activeGroups.push({ ...g, indices: visible });
      }
    }
    const extraInputs = [];
    for (let idx = 0; idx < numInputs; idx++) {
      if (groupedIndices.has(idx)) continue;
      if (brainFilter === "wired" && !wiredSet.has(idx)) continue;
      extraInputs.push(idx);
    }
    if (extraInputs.length > 0) {
      activeGroups.push({ key: "other", title: "OTHER INPUTS", accent: "#94a3b8", indices: extraInputs });
    }

    const outputs = [];
    const hidden = [];
    for (let idx = numInputs; idx < neuronCount; idx++) {
      if (idx < hiddenStart) outputs.push(idx);
      else hidden.push(idx);
    }

    const rowStep = wide ? 22 : 18;
    const groupHeaderH = wide ? 21 : 17;
    const groupGap = wide ? 10 : 7;
    const topPad = wide ? 26 : 22;
    const botPad = 14;

    let totalRows = 0;
    for (const g of activeGroups) totalRows += g.indices.length;
    const contentH =
      topPad +
      botPad +
      activeGroups.length * groupHeaderH +
      Math.max(0, activeGroups.length - 1) * groupGap +
      totalRows * rowStep;
    const minH = wide ? 340 : 250;
    const cw = Math.round(rectW);
    const ch = Math.max(minH, Math.ceil(contentH));

    const dpr = Math.max(1, Math.min(3, window.devicePixelRatio || 1));
    const targetBufW = Math.round(cw * dpr);
    const targetBufH = Math.round(ch * dpr);
    if (canvas.width !== targetBufW || canvas.height !== targetBufH) {
      canvas.width = targetBufW;
      canvas.height = targetBufH;
    }
    if (canvas.style.height !== `${ch}px`) {
      canvas.style.height = `${ch}px`;
    }

    const ctx = canvas.getContext("2d");
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = "#080c11";
    ctx.fillRect(0, 0, cw, ch);

    const inputX = wide ? Math.min(340, Math.max(270, Math.round(cw * 0.37))) : Math.min(144, Math.max(122, Math.round(cw * 0.39)));
    const outputX = wide ? cw - 150 : cw - 78;
    const biases = detail.genome.biases || [];
    const netSumByIdx = new Float64Array(neuronCount);
    for (let idx = numInputs; idx < neuronCount; idx++) {
      netSumByIdx[idx] = idx < biases.length ? biases[idx] : 0;
    }
    for (let ci = 0; ci < conns.length; ci++) {
      const c = conns[ci];
      if (c.to < numInputs || c.to >= neuronCount) continue;
      const liveW = ci < learnedWeights.length ? learnedWeights[ci] : c.weight;
      netSumByIdx[c.to] += (states[c.from] || 0) * liveW;
    }
    const posByIdx = new Map();
    const groupBoxes = [];

    // Layout inputs grouped with headers and clean spacing.
    let yCursor = topPad;
    if (activeGroups.length > 0 && contentH < minH) {
      yCursor += Math.round((minH - contentH) * 0.5);
    }
    for (let gi = 0; gi < activeGroups.length; gi++) {
      const g = activeGroups[gi];
      const headerY = yCursor + groupHeaderH * 0.5;
      yCursor += groupHeaderH;
      const firstRowY = yCursor + rowStep * 0.5;
      for (let i = 0; i < g.indices.length; i++) {
        const idx = g.indices[i];
        const y = yCursor + rowStep * 0.5;
        posByIdx.set(idx, {
          x: inputX,
          y,
          kind: "input",
          wired: wiredSet.has(idx),
          accent: g.accent,
          state: states[idx] || 0,
        });
        yCursor += rowStep;
      }
      const lastRowY = yCursor - rowStep * 0.5;
      groupBoxes.push({
        title: g.title,
        accent: g.accent,
        headerY,
        topY: firstRowY - rowStep * 0.42,
        botY: lastRowY + rowStep * 0.42,
      });
      if (gi < activeGroups.length - 1) yCursor += groupGap;
    }

    // Layout outputs evenly with generous vertical breathing room.
    const outPadY = Math.min(72, ch * 0.14);
    for (let i = 0; i < outputs.length; i++) {
      const idx = outputs[i];
      const frac = outputs.length === 1 ? 0.5 : i / (outputs.length - 1);
      const y = outPadY + frac * (ch - outPadY * 2);
      posByIdx.set(idx, {
        x: outputX,
        y,
        kind: "output",
        wired: wiredSet.has(idx),
        accent: "#38bdf8",
        state: states[idx] || 0,
      });
    }

    // Layout hidden neurons by topological depth (left-to-right layers) with barycenter
    // vertical ordering to minimize edge crossings.
    const hiddenTopo = computeHiddenLayers(detail);
    const layerGuides = [];
    if (hiddenTopo.numLayers > 0) {
      const numLayers = hiddenTopo.numLayers;
      const sideMargin = wide ? 44 : 22;
      const span = Math.max(32, outputX - inputX - sideMargin * 2);
      const colStart = inputX + sideMargin;
      const colSpacing = numLayers > 1 ? span / (numLayers - 1) : span;
      const hidTopY = topPad + (wide ? 22 : 16);
      const hidBotY = Math.min(36, ch * 0.06);

      // Build undirected neighbor weights for barycenter vertical placement.
      const neighborLinks = new Map();
      for (const h of hidden) neighborLinks.set(h, []);
      for (let ci = 0; ci < conns.length; ci++) {
        const c = conns[ci];
        if (c.from === c.to) continue;
        const w = Math.max(0.1, Math.abs(ci < learnedWeights.length ? learnedWeights[ci] : c.weight));
        if (neighborLinks.has(c.from)) neighborLinks.get(c.from).push({ other: c.to, w });
        if (neighborLinks.has(c.to)) neighborLinks.get(c.to).push({ other: c.from, w });
      }

      for (let li = 0; li < numLayers; li++) {
        const list = [...hiddenTopo.layers[li]];
        const colX = numLayers === 1 ? (inputX + outputX) * 0.5 : colStart + li * colSpacing;
        layerGuides.push({
          x: colX,
          label: numLayers === 1 ? "HIDDEN" : `L${li + 1}`,
        });

        // Sort neurons within this layer by weighted average y of already-placed neighbors.
        const baryY = new Map();
        for (const idx of list) {
          let sumY = 0;
          let sumW = 0;
          for (const link of neighborLinks.get(idx) || []) {
            const np = posByIdx.get(link.other);
            if (!np) continue;
            sumY += np.y * link.w;
            sumW += link.w;
          }
          baryY.set(idx, sumW > 0 ? sumY / sumW : ch * 0.5);
        }
        list.sort((a, b) => {
          const dy = baryY.get(a) - baryY.get(b);
          return Math.abs(dy) > 1e-3 ? dy : a - b;
        });

        const availH = Math.max(40, ch - hidTopY - hidBotY);
        const needMicroStagger = list.length > 14 && colSpacing >= 26;
        const staggerAmp = needMicroStagger ? Math.min(wide ? 11 : 6, colSpacing * 0.22) : 0;

        for (let i = 0; i < list.length; i++) {
          const idx = list[i];
          const y = hidTopY + ((i + 1) / (list.length + 1)) * availH;
          const xJitter = staggerAmp > 0 ? (i % 2 === 0 ? -staggerAmp : staggerAmp) : 0;
          posByIdx.set(idx, {
            x: colX + xJitter,
            y,
            kind: "hidden",
            layer: li + 1,
            wired: wiredSet.has(idx),
            accent: "#94a3b8",
            state: states[idx] || 0,
          });
        }
      }
    }

    const focusIdx = view.hoverIdx !== null ? view.hoverIdx : view.pinnedIdx;
    const hasFocus = focusIdx !== null && posByIdx.has(focusIdx);
    const selfLoopNodes = new Set();
    const recurrentNodes = new Set();
    for (const ci of hiddenTopo.recurrentEdges) {
      const c = conns[ci];
      if (!c) continue;
      recurrentNodes.add(c.from);
      recurrentNodes.add(c.to);
      if (c.from === c.to) selfLoopNodes.add(c.from);
    }
    const neighborSet = new Set();
    if (hasFocus) {
      neighborSet.add(focusIdx);
      for (const c of conns) {
        if (c.from === focusIdx) neighborSet.add(c.to);
        if (c.to === focusIdx) neighborSet.add(c.from);
      }
    }

    // Column headers so every numeric column on the graph is explicitly labeled.
    const railX = wide ? 10 : 6;
    const labelX = wide ? 19 : 13;
    const valX = inputX - (wide ? 14 : 11);
    {
      const colHeadY = topPad * 0.5;
      ctx.save();
      ctx.font = `700 ${wide ? 9.5 : 8.5}px ui-monospace, monospace`;
      ctx.textBaseline = "middle";
      ctx.fillStyle = "rgba(148, 163, 184, 0.72)";
      ctx.textAlign = "left";
      ctx.fillText(wide ? "SENSORY INPUT" : "INPUT", labelX, colHeadY);
      ctx.textAlign = "right";
      ctx.fillText("VAL", valX, colHeadY);
      ctx.textAlign = "left";
      ctx.fillText(wide ? "MOTOR OUTPUT" : "OUTPUT", outputX + (wide ? 14 : 12), colHeadY);
      ctx.strokeStyle = "rgba(148, 163, 184, 0.12)";
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(railX, topPad - 2);
      ctx.lineTo(cw - 6, topPad - 2);
      ctx.stroke();
      ctx.restore();
    }

    // Group headers, subtle left color rail, and hover/pin row highlight.
    for (const gb of groupBoxes) {
      ctx.font = `700 ${wide ? 10 : 9}px ui-monospace, monospace`;
      ctx.textAlign = "left";
      ctx.textBaseline = "middle";
      ctx.fillStyle = gb.accent;
      ctx.globalAlpha = 0.85;
      ctx.fillText(gb.title, railX, gb.headerY);

      const titleW = ctx.measureText(gb.title).width;
      ctx.strokeStyle = "rgba(148, 163, 184, 0.16)";
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(railX + titleW + 6, gb.headerY);
      ctx.lineTo(inputX - 8, gb.headerY);
      ctx.stroke();

      ctx.globalAlpha = 0.55;
      ctx.fillStyle = gb.accent;
      ctx.fillRect(railX, gb.topY, wide ? 3.5 : 3, Math.max(4, gb.botY - gb.topY));
      ctx.globalAlpha = 1;
    }

    // Subtle topological layer guides & L1/L2/... headers for hidden columns.
    if (layerGuides.length > 0) {
      ctx.save();
      ctx.font = `700 ${wide ? 9.5 : 8.5}px ui-monospace, monospace`;
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      for (const lg of layerGuides) {
        ctx.strokeStyle = "rgba(148, 163, 184, 0.08)";
        ctx.lineWidth = 1;
        ctx.beginPath();
        ctx.moveTo(lg.x, topPad + 2);
        ctx.lineTo(lg.x, ch - botPad);
        ctx.stroke();

        ctx.fillStyle = "rgba(148, 163, 184, 0.65)";
        ctx.fillText(lg.label, lg.x, topPad * 0.5);
      }
      ctx.restore();
    }

    // Subtle row highlight for focused input/output.
    if (hasFocus) {
      const fp = posByIdx.get(focusIdx);
      if (fp.kind === "input") {
        ctx.fillStyle = "rgba(56, 189, 248, 0.13)";
        ctx.beginPath();
        ctx.roundRect(railX - 2, fp.y - rowStep * 0.46, inputX - railX + 10, rowStep * 0.92, 4);
        ctx.fill();
      } else if (fp.kind === "output") {
        ctx.fillStyle = "rgba(56, 189, 248, 0.13)";
        ctx.beginPath();
        ctx.roundRect(outputX - 10, fp.y - 17, cw - outputX + 6, 34, 5);
        ctx.fill();
      }
    }

    if (activeGroups.length === 0) {
      ctx.font = "11px ui-monospace, monospace";
      ctx.fillStyle = "#64748b";
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillText("No wired inputs in this genome", inputX * 0.55, ch * 0.5);
    }

    // Draw synapses (unified live-signal + blueprint view):
    //   Active wires glow cyan (+), coral (−), or gold (learned Δw);
    //   Idle wires stay muted blueprint threads and reveal their static weight on focus.
    //   Recurrent feedback / self-memory loops are drawn on top with a soft violet halo,
    //   crisp dashed stroke, and directional arrowhead so memory circuits stand out clearly.
    const edgeLabelsToDraw = [];
    const drawEdge = (ci, isFocusedEdge) => {
      const c = conns[ci];
      const from = posByIdx.get(c.from);
      const to = posByIdx.get(c.to);
      if (!from || !to) return;

      const liveW = ci < learnedWeights.length ? learnedWeights[ci] : c.weight;
      const signedDeltaW = liveW - c.weight;
      const deltaW = Math.abs(signedDeltaW);
      const isLearned = deltaW >= LEARNED_HIGHLIGHT_MIN_DELTA;
      const srcVal = states[c.from] || 0;
      const signal = srcVal * liveW;
      const isDelayed = hiddenTopo.recurrentEdges.has(ci);

      const sigMag = Math.min(1, Math.abs(signal) / 1.2);
      const isIdleSig = Math.abs(signal) < 0.015;
      const colorSign = isIdleSig ? liveW : signal;

      let alpha;
      let width;
      if (hasFocus) {
        if (isFocusedEdge) {
          alpha = isIdleSig ? (isDelayed ? 0.78 : 0.46) : 0.98;
          width = isIdleSig ? (isDelayed ? 1.65 : 1.15) : (isDelayed ? 2.0 + sigMag * 2.0 : 1.6 + sigMag * 2.0);
        } else {
          alpha = isDelayed ? 0.14 : 0.045;
          width = isDelayed ? 1.0 : 0.7;
        }
      } else if (isDelayed) {
        alpha = isIdleSig ? 0.62 : 0.72 + sigMag * 0.28;
        width = isIdleSig ? 1.45 : 1.7 + sigMag * 2.1;
      } else {
        alpha = isIdleSig ? 0.16 : 0.34 + sigMag * 0.62;
        width = isIdleSig ? 0.85 : 1.1 + sigMag * 2.2;
      }

      let coreStroke;
      if (isDelayed && isIdleSig) {
        coreStroke = `rgba(216, 180, 254, ${alpha.toFixed(3)})`;
      } else if (isIdleSig && !isFocusedEdge) {
        coreStroke = isLearned ? `rgba(250, 204, 21, ${Math.max(alpha, 0.38).toFixed(3)})` : `rgba(148, 163, 184, ${alpha.toFixed(3)})`;
      } else if (isLearned) {
        const goldAlpha = isIdleSig ? Math.min(alpha, 0.55) : alpha;
        coreStroke = `rgba(250, 204, 21, ${goldAlpha.toFixed(3)})`;
      } else if (colorSign >= 0) {
        coreStroke = `rgba(56, 189, 248, ${alpha.toFixed(3)})`;
      } else {
        coreStroke = `rgba(248, 113, 113, ${alpha.toFixed(3)})`;
      }

      const drawArrowHead = (x, y, angle, size, fillCol) => {
        ctx.save();
        ctx.setLineDash([]);
        ctx.fillStyle = fillCol;
        ctx.translate(x, y);
        ctx.rotate(angle);
        ctx.beginPath();
        ctx.moveTo(size, 0);
        ctx.lineTo(-size * 0.85, -size * 0.65);
        ctx.lineTo(-size * 0.42, 0);
        ctx.lineTo(-size * 0.85, size * 0.65);
        ctx.closePath();
        ctx.fill();
        ctx.restore();
      };

      const quadPointAndTangent = (p0x, p0y, cpx, cpy, p1x, p1y, t) => {
        const mt = 1 - t;
        const x = mt * mt * p0x + 2 * mt * t * cpx + t * t * p1x;
        const y = mt * mt * p0y + 2 * mt * t * cpy + t * t * p1y;
        const tx = 2 * mt * (cpx - p0x) + 2 * t * (p1x - cpx);
        const ty = 2 * mt * (cpy - p0y) + 2 * t * (p1y - cpy);
        return { x, y, angle: Math.atan2(ty, tx) };
      };

      let samplePoint = (t) => ({
        x: from.x + (to.x - from.x) * t,
        y: from.y + (to.y - from.y) * t,
      });
      let arrow = null;

      const traceEdgePath = () => {
        ctx.beginPath();
        if (c.from === c.to) {
          const nodeR = from.kind === "output" ? (wide ? 7.5 : 6.2) : (wide ? 6.8 : 5.5);
          const loopR = wide ? 12 : 9;
          const cy = from.y - nodeR - loopR + 2;
          ctx.arc(from.x, cy, loopR, 0, Math.PI * 2);
          samplePoint = () => ({ x: from.x, y: cy - loopR - 5 });
          arrow = { x: from.x + 2, y: cy - loopR, angle: 0 };
        } else if (Math.abs(to.x - from.x) < 12) {
          const bend = (to.y >= from.y ? 1 : -1) * (wide ? 36 : 24);
          const cx1 = from.x + bend;
          const cy1 = (from.y + to.y) * 0.5;
          ctx.moveTo(from.x, from.y);
          ctx.quadraticCurveTo(cx1, cy1, to.x, to.y);
          samplePoint = (t) => {
            const mt = 1 - t;
            return {
              x: mt * mt * from.x + 2 * mt * t * cx1 + t * t * to.x,
              y: mt * mt * from.y + 2 * mt * t * cy1 + t * t * to.y,
            };
          };
          if (isDelayed) arrow = quadPointAndTangent(from.x, from.y, cx1, cy1, to.x, to.y, 0.72);
        } else if (from.x > to.x) {
          const dy = to.y - from.y;
          const arch = (dy >= 0 ? -1 : 1) * (wide ? 34 : 22);
          const cpx = (from.x + to.x) * 0.5;
          const cpy = (from.y + to.y) * 0.5 + arch;
          ctx.moveTo(from.x, from.y);
          ctx.quadraticCurveTo(cpx, cpy, to.x, to.y);
          samplePoint = (t) => {
            const mt = 1 - t;
            return {
              x: mt * mt * from.x + 2 * mt * t * cpx + t * t * to.x,
              y: mt * mt * from.y + 2 * mt * t * cpy + t * t * to.y,
            };
          };
          arrow = quadPointAndTangent(from.x, from.y, cpx, cpy, to.x, to.y, 0.72);
        } else if (
          from.kind === "hidden" &&
          to.kind === "hidden" &&
          Math.abs(to.y - from.y) < 12 &&
          (to.layer || 0) - (from.layer || 0) >= 2
        ) {
          // Gentle arch for skip connections jumping across intermediate hidden layers.
          const arch = from.y > ch * 0.5 ? (wide ? 22 : 14) : -(wide ? 22 : 14);
          const cpx = (from.x + to.x) * 0.5;
          const cpy = (from.y + to.y) * 0.5 + arch;
          ctx.moveTo(from.x, from.y);
          ctx.quadraticCurveTo(cpx, cpy, to.x, to.y);
          samplePoint = (t) => {
            const mt = 1 - t;
            return {
              x: mt * mt * from.x + 2 * mt * t * cpx + t * t * to.x,
              y: mt * mt * from.y + 2 * mt * t * cpy + t * t * to.y,
            };
          };
          if (isDelayed) arrow = quadPointAndTangent(from.x, from.y, cpx, cpy, to.x, to.y, 0.72);
        } else {
          const dx = to.x - from.x;
          const c1x = from.x + dx * 0.42;
          const c2x = to.x - dx * 0.42;
          ctx.moveTo(from.x, from.y);
          ctx.bezierCurveTo(c1x, from.y, c2x, to.y, to.x, to.y);
          samplePoint = (t) => {
            const mt = 1 - t;
            return {
              x: mt * mt * mt * from.x + 3 * mt * mt * t * c1x + 3 * mt * t * t * c2x + t * t * t * to.x,
              y: mt * mt * mt * from.y + 3 * mt * mt * t * from.y + 3 * mt * t * t * to.y + t * t * t * to.y,
            };
          };
          if (isDelayed) {
            const t = 0.52;
            const mt = 1 - t;
            const mid = samplePoint(t);
            const tx = 3 * mt * mt * (c1x - from.x) + 6 * mt * t * (c2x - c1x) + 3 * t * t * (to.x - c2x);
            const ty = 6 * mt * t * (to.y - from.y);
            arrow = { x: mid.x, y: mid.y, angle: Math.atan2(ty, tx) };
          }
        }
      };

      // Soft violet under-glow behind every recurrent feedback/memory edge so it stands out immediately.
      if (isDelayed && (!hasFocus || isFocusedEdge)) {
        const glowAlpha = isFocusedEdge ? 0.42 : 0.28;
        ctx.save();
        ctx.setLineDash([]);
        ctx.strokeStyle = `rgba(192, 132, 252, ${glowAlpha})`;
        ctx.lineWidth = width + (wide ? 4.2 : 3.2);
        traceEdgePath();
        ctx.stroke();
        ctx.restore();
      }

      ctx.strokeStyle = coreStroke;
      ctx.lineWidth = width + (isLearned && !isIdleSig ? 0.35 : 0);
      ctx.setLineDash(isDelayed ? [5, 3] : []);
      traceEdgePath();
      ctx.stroke();

      if (arrow) {
        const arrowSize = Math.max(wide ? 5.6 : 4.4, width * 2.15);
        if (isDelayed && (!hasFocus || isFocusedEdge)) {
          drawArrowHead(arrow.x, arrow.y, arrow.angle, arrowSize + 1.4, "rgba(192, 132, 252, 0.72)");
        }
        drawArrowHead(arrow.x, arrow.y, arrow.angle, arrowSize, coreStroke);
      }

      const showDetailed = isFocusedEdge;
      const showWeightOnly = !hasFocus;
      if (showDetailed || showWeightOnly) {
        const recPrefix = isDelayed ? "↻ " : "";
        const learnSuffix = isLearned ? ` Δ${formatSigned(signedDeltaW, 2)}` : "";
        const shortText = `${recPrefix}w ${formatSigned(liveW, 2)}${isLearned ? " Δ" : ""}`;
        let pillText = shortText;
        if (showDetailed && wide) {
          pillText = isIdleSig
            ? `${recPrefix}w ${formatSigned(liveW, 2)}${learnSuffix} · idle`
            : `${recPrefix}w ${formatSigned(liveW, 2)}${learnSuffix} · sig ${formatSigned(signal, 2)}`;
        }
        const pillColor = isIdleSig
          ? (isDelayed ? "#d8b4fe" : isLearned ? "#fde047" : "#94a3b8")
          : isLearned
            ? "#facc15"
            : colorSign >= 0
              ? "#7dd3fc"
              : "#fca5a5";
        const candidateTs = c.from === c.to
          ? [0.5]
          : showDetailed && c.from === focusIdx
            ? [0.38, 0.52, 0.65, 0.26]
            : showDetailed
              ? [0.62, 0.48, 0.35, 0.74]
              : [0.50, 0.38, 0.62, 0.28, 0.72];
        const priority =
          (showDetailed ? 1000 : 0) +
          (isDelayed ? 200 : 0) +
          (isIdleSig ? 0 : 100) +
          Math.abs(signal) * 40 +
          Math.abs(liveW) * 10;
        edgeLabelsToDraw.push({
          candidates: candidateTs.map((t) => samplePoint(t)),
          text: pillText,
          shortText,
          color: pillColor,
          isDelayed,
          isLearned,
          detailed: showDetailed,
          priority,
        });
      }
    };

    // Draw feedforward edges first, then recurrent loops on top, then focused edges on top.
    for (let ci = 0; ci < conns.length; ci++) {
      const c = conns[ci];
      const isFocused = hasFocus && (c.from === focusIdx || c.to === focusIdx);
      if (!isFocused && !hiddenTopo.recurrentEdges.has(ci)) drawEdge(ci, false);
    }
    for (let ci = 0; ci < conns.length; ci++) {
      const c = conns[ci];
      const isFocused = hasFocus && (c.from === focusIdx || c.to === focusIdx);
      if (!isFocused && hiddenTopo.recurrentEdges.has(ci)) drawEdge(ci, false);
    }
    if (hasFocus) {
      for (let ci = 0; ci < conns.length; ci++) {
        const c = conns[ci];
        if ((c.from === focusIdx || c.to === focusIdx) && !hiddenTopo.recurrentEdges.has(ci)) drawEdge(ci, true);
      }
      for (let ci = 0; ci < conns.length; ci++) {
        const c = conns[ci];
        if ((c.from === focusIdx || c.to === focusIdx) && hiddenTopo.recurrentEdges.has(ci)) drawEdge(ci, true);
      }
    }
    ctx.setLineDash([]);

    // Draw neurons + crisp labels + explicitly labeled live numeric values.
    const barRightX = valX - 44;
    const barW = wide && barRightX - labelX > 205 ? 52 : 0;

    for (const [idx, p] of posByIdx.entries()) {
      const act = Math.max(-1, Math.min(1, p.state));
      const isFocused = hasFocus && idx === focusIdx;
      const isNeighbor = hasFocus && neighborSet.has(idx);
      const dimmedNode = hasFocus && !isNeighbor;
      const isRecNode = recurrentNodes.has(idx);

      const r = p.kind === "output" ? (wide ? 7.5 : 6.2) : p.kind === "hidden" ? (wide ? 6.8 : 5.5) : (wide ? 5.6 : 4.8);
      const fill =
        act >= 0
          ? `rgb(${Math.round(24 + act * 36)}, ${Math.round(70 + act * 145)}, ${Math.round(110 + act * 140)})`
          : `rgb(${Math.round(105 - act * 140)}, 46, 68)`;

      ctx.save();
      if (dimmedNode) ctx.globalAlpha = 0.28;
      else if (p.kind === "input" && !p.wired && !isFocused) ctx.globalAlpha = 0.42;

      if (isRecNode) {
        ctx.save();
        ctx.strokeStyle = "rgba(192, 132, 252, 0.72)";
        ctx.lineWidth = wide ? 1.6 : 1.3;
        ctx.setLineDash([3, 2]);
        ctx.beginPath();
        ctx.arc(p.x, p.y, r + (wide ? 3.8 : 3.0), 0, Math.PI * 2);
        ctx.stroke();
        ctx.restore();
      }

      ctx.fillStyle = fill;
      ctx.strokeStyle = isFocused ? "#ffffff" : isRecNode ? "#d8b4fe" : isNeighbor ? "#7dd3fc" : (p.wired ? "#e6edf3" : "#475569");
      ctx.lineWidth = isFocused ? 2.2 : isRecNode || isNeighbor ? 1.6 : 1.1;
      ctx.beginPath();
      ctx.arc(p.x, p.y, r, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();

      ctx.textBaseline = "middle";
      if (p.kind === "input") {
        const label = neuronDisplayName(detail, idx, !wide);
        ctx.font = `${isFocused || p.wired ? "600" : "400"} ${wide ? 11.5 : 10.5}px ui-monospace, monospace`;
        ctx.fillStyle = isFocused ? "#ffffff" : p.wired ? "#e6edf3" : "#7b8da4";
        ctx.textAlign = "left";
        ctx.fillText(label, labelX, p.y);

        // Mini activation bar in expanded modal view.
        if (wide && barW > 0) {
          const barX = barRightX - barW;
          const barY = p.y - 3;
          ctx.fillStyle = "rgba(30, 41, 59, 0.9)";
          ctx.fillRect(barX, barY, barW, 6);
          const isSigned = isTemperatureInput(detail, idx); // Temperature is [-1, +1]
          if (isSigned) {
            const mid = barX + barW * 0.5;
            const w = Math.abs(act) * (barW * 0.5);
            ctx.fillStyle = act >= 0 ? "#38bdf8" : "#f87171";
            ctx.fillRect(act >= 0 ? mid : mid - w, barY, w, 6);
          } else {
            const w = Math.max(0, act) * barW;
            ctx.fillStyle = p.accent;
            ctx.fillRect(barX, barY, w, 6);
          }
        }

        // Live activation readout aligned in a neat column.
        ctx.font = `${wide ? 10.5 : 9.5}px ui-monospace, monospace`;
        ctx.textAlign = "right";
        ctx.fillStyle = isFocused ? "#e0f2fe" : activationTextColor(act);
        const valText = isTemperatureInput(detail, idx) ? formatSigned(act, 2) : act.toFixed(2);
        ctx.fillText(valText, valX, p.y);
      } else if (p.kind === "output") {
        const label = neuronDisplayName(detail, idx, false);
        const action = describeOutputAction(detail, idx, act);
        const netSum = idx < netSumByIdx.length ? netSumByIdx[idx] : 0;
        const outMeta = wide
          ? `Σ ${formatSigned(netSum, 2)} → tanh ${formatSigned(act, 2)}`
          : `tanh ${formatSigned(act, 2)}`;
        ctx.font = `700 ${wide ? 12 : 11}px ui-monospace, monospace`;
        ctx.fillStyle = isFocused ? "#ffffff" : "#e6edf3";
        ctx.textAlign = "left";
        ctx.fillText(label, p.x + r + 7, p.y - 10);

        ctx.font = `600 ${wide ? 10.5 : 9.5}px ui-monospace, monospace`;
        ctx.fillStyle = action.color;
        ctx.fillText(wide ? action.label : action.short, p.x + r + 7, p.y + 2);

        ctx.font = `500 ${wide ? 9 : 8.5}px ui-monospace, monospace`;
        ctx.fillStyle = "#94a3b8";
        ctx.fillText(outMeta, p.x + r + 7, p.y + 13);
      } else {
        // Hidden neuron label H1, H2... plus explicit tanh activation readout.
        const hNum = idx - hiddenStart + 1;
        const hasSelf = selfLoopNodes.has(idx);
        const netSum = idx < netSumByIdx.length ? netSumByIdx[idx] : 0;
        ctx.font = `700 ${wide ? 9.5 : 8.5}px ui-monospace, monospace`;
        ctx.fillStyle = isFocused ? "#ffffff" : isRecNode ? "#e9d5ff" : "#cbd5e1";
        ctx.textAlign = "center";
        const nameY = hasSelf ? p.y + r + (wide ? 10 : 8.5) : p.y - r - 6;
        ctx.fillText(hasSelf ? `H${hNum}↻` : `H${hNum}`, p.x, nameY);

        ctx.font = `500 ${wide ? 8.5 : 7.5}px ui-monospace, monospace`;
        ctx.fillStyle = isFocused ? "#e0f2fe" : activationTextColor(act);
        const actY = hasSelf ? nameY + (wide ? 10 : 9) : p.y + r + (wide ? 10 : 8.5);
        const actText = wide
          ? `Σ ${formatSigned(netSum, 2)} → ${formatSigned(act, 2)}`
          : `tanh ${formatSigned(act, 2)}`;
        ctx.fillText(actText, p.x, actY);
      }
      ctx.restore();
    }

    // Draw collision-free edge weight pills on top of wires & nodes so weights stay crisp and legible.
    if (edgeLabelsToDraw.length > 0) {
      edgeLabelsToDraw.sort((a, b) => b.priority - a.priority);
      const placedBoxes = [];
      const padMargin = 3;
      const maxPills = hasFocus ? 18 : (wide ? 28 : 14);
      const ph = wide ? 14 : 13;
      const minX = inputX + 4;
      const maxX = outputX - 4;
      const spanW = maxX - minX;

      const overlapsAny = (x, y, pw) => {
        const l = x - pw * 0.5 - padMargin;
        const r = x + pw * 0.5 + padMargin;
        const t = y - ph * 0.5 - padMargin;
        const b = y + ph * 0.5 + padMargin;
        if (l < minX || r > maxX || t < topPad + 2 || b > ch - 4) return true;
        for (const box of placedBoxes) {
          if (!(r < box.l || l > box.r || b < box.t || t > box.b)) return true;
        }
        return false;
      };

      ctx.font = `700 ${wide ? 9.5 : 8.5}px ui-monospace, monospace`;
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      let drawn = 0;
      for (const lbl of edgeLabelsToDraw) {
        if (drawn >= maxPills) break;
        const textsToTry = lbl.shortText && lbl.shortText !== lbl.text ? [lbl.text, lbl.shortText] : [lbl.text];
        let chosen = null;
        let chosenText = lbl.text;
        let chosenPw = 0;
        for (const candidateText of textsToTry) {
          const tw = ctx.measureText(candidateText).width;
          const pw = tw + (wide ? 8 : 6);
          if (pw + padMargin * 2 > spanW) continue;
          const clampMinX = minX + pw * 0.5 + padMargin;
          const clampMaxX = maxX - pw * 0.5 - padMargin;
          for (const pt of lbl.candidates) {
            const cx = Math.max(clampMinX, Math.min(clampMaxX, pt.x));
            if (!overlapsAny(cx, pt.y, pw)) {
              chosen = { x: cx, y: pt.y };
              chosenText = candidateText;
              chosenPw = pw;
              break;
            }
          }
          if (chosen) break;
        }
        if (!chosen) continue;
        const pw = chosenPw;
        placedBoxes.push({
          l: chosen.x - pw * 0.5,
          r: chosen.x + pw * 0.5,
          t: chosen.y - ph * 0.5,
          b: chosen.y + ph * 0.5,
        });
        ctx.fillStyle = lbl.detailed ? "rgba(8, 12, 17, 0.94)" : "rgba(8, 12, 17, 0.84)";
        ctx.strokeStyle = lbl.isDelayed
          ? "rgba(192, 132, 252, 0.85)"
          : lbl.detailed
            ? "rgba(100, 116, 139, 0.85)"
            : "rgba(51, 65, 85, 0.72)";
        ctx.lineWidth = lbl.isDelayed ? 1.0 : 0.8;
        ctx.beginPath();
        ctx.roundRect(chosen.x - pw * 0.5, chosen.y - ph * 0.5, pw, ph, 3);
        ctx.fill();
        ctx.stroke();
        ctx.fillStyle = lbl.color;
        ctx.fillText(chosenText, chosen.x, chosen.y + 0.5);
        drawn++;
      }
    }

    view.layout = { cw, ch, inputX, outputX, rowStep, posByIdx, numLayers: hiddenTopo.numLayers, recurrentEdges: hiddenTopo.recurrentEdges };
    renderBrainActionStrip(view.actionStrip, detail);
    renderBrainDetailCard(view, detail);
  }

  function renderAllBrainViews(detail) {
    if (!detail) return;
    renderBrainView(brainViews.sidebar, detail);
    if (brainModalOpen) renderBrainView(brainViews.modal, detail);
  }

  function hitTestBrainView(view, cssX, cssY) {
    const layout = view.layout;
    if (!layout) return null;
    let bestIdx = null;
    let bestScore = Infinity;

    for (const [idx, p] of layout.posByIdx.entries()) {
      if (p.kind === "input") {
        if (cssX >= 2 && cssX <= layout.inputX + 12 && Math.abs(cssY - p.y) <= layout.rowStep * 0.5) {
          const score = Math.abs(cssY - p.y);
          if (score < bestScore) {
            bestScore = score;
            bestIdx = idx;
          }
        }
      } else if (p.kind === "output") {
        if (cssX >= layout.outputX - 12 && cssX <= layout.cw - 2 && Math.abs(cssY - p.y) <= 18) {
          const score = Math.abs(cssY - p.y);
          if (score < bestScore) {
            bestScore = score;
            bestIdx = idx;
          }
        }
      } else {
        const d = Math.hypot(cssX - p.x, cssY - p.y);
        if (d <= 14 && d < bestScore) {
          bestScore = d;
          bestIdx = idx;
        }
      }
    }
    return bestIdx;
  }

  function activeBrainDetail() {
    return brainViewFrozen && frozenBrainDetail ? frozenBrainDetail : latestOrgDetail;
  }

  function updateBrainFreezeUI() {
    const label = brainViewFrozen ? "▶ Live" : "⏸ Freeze";
    const title = brainViewFrozen
      ? "Resume live brain updates"
      : "Freeze brain view at this tick without pausing the simulation";
    for (const btn of [el.btnFreezeBrain, el.btnModalFreezeBrain]) {
      if (!btn) continue;
      btn.textContent = label;
      btn.title = title;
      btn.classList.toggle("is-frozen", brainViewFrozen);
    }
    const tagText = brainViewFrozen
      ? `Frozen · t ${(frozenBrainTick || 0).toLocaleString()}${frozenOrgDied ? " · died" : ""}`
      : "";
    for (const tag of [el.brainFreezeTag, el.brainModalFreezeTag]) {
      if (!tag) continue;
      tag.textContent = tagText;
      tag.classList.toggle("hidden", !brainViewFrozen);
    }
  }

  function setBrainViewFrozen(nextFrozen) {
    if (nextFrozen) {
      if (!latestOrgDetail) return;
      brainViewFrozen = true;
      frozenBrainDetail = latestOrgDetail;
      frozenBrainTick = latestSnapshot ? latestSnapshot.tick : null;
      frozenOrgDied = false;
      updateBrainFreezeUI();
      renderAllBrainViews(frozenBrainDetail);
      return;
    }
    const wasDead = frozenOrgDied;
    const deadID = frozenBrainDetail ? frozenBrainDetail.id : null;
    brainViewFrozen = false;
    frozenBrainDetail = null;
    frozenBrainTick = null;
    frozenOrgDied = false;
    updateBrainFreezeUI();
    if (latestOrgDetail) {
      renderAllBrainViews(latestOrgDetail);
    } else if (wasDead) {
      if (highlightedLineageID !== null || highlightedNiche !== null) {
        const nextRep = pickRepresentativeOrganism(highlightedLineageID, highlightedNiche);
        if (nextRep) {
          selectedOrgID = nextRep.id;
          fetchSelectedOrganism(true);
          return;
        }
      }
      renderInspector(null);
      if (deadID) el.insEmpty.textContent = `Organism #${deadID} died.`;
    }
  }

  function bindBrainCanvasInteractions(view) {
    const canvas = view.canvas;
    if (!canvas) return;

    canvas.addEventListener("mousemove", (evt) => {
      const detail = activeBrainDetail();
      if (!detail || !view.layout) return;
      const rect = canvas.getBoundingClientRect();
      const x = evt.clientX - rect.left;
      const y = evt.clientY - rect.top;
      const hit = hitTestBrainView(view, x, y);
      canvas.style.cursor = hit !== null ? "pointer" : "default";
      if (hit !== view.hoverIdx) {
        view.hoverIdx = hit;
        renderBrainView(view, detail);
      }
    });

    canvas.addEventListener("mouseleave", () => {
      canvas.style.cursor = "default";
      if (view.hoverIdx !== null) {
        view.hoverIdx = null;
        const detail = activeBrainDetail();
        if (detail) renderBrainView(view, detail);
      }
    });

    canvas.addEventListener("click", (evt) => {
      const detail = activeBrainDetail();
      if (!detail || !view.layout) return;
      const rect = canvas.getBoundingClientRect();
      const x = evt.clientX - rect.left;
      const y = evt.clientY - rect.top;
      const hit = hitTestBrainView(view, x, y);
      view.pinnedIdx = hit !== null && hit !== view.pinnedIdx ? hit : null;
      renderBrainView(view, detail);
    });
  }

  bindBrainCanvasInteractions(brainViews.sidebar);
  bindBrainCanvasInteractions(brainViews.modal);

  function collectLearnedHabits(detail) {
    if (!detail || !detail.genome) return [];
    const conns = detail.genome.connections || [];
    const learnedWeights = detail.learned_weights || [];
    const entries = [];
    for (let ci = 0; ci < conns.length; ci++) {
      const c = conns[ci];
      const baseW = c.weight;
      const liveW = ci < learnedWeights.length ? learnedWeights[ci] : baseW;
      const deltaW = liveW - baseW;
      if (Math.abs(deltaW) < LEARNED_HABIT_LIST_MIN_DELTA) continue;
      const isSelf = c.from === c.to;
      const edgeLabel = isSelf
        ? `${neuronDisplayName(detail, c.from, true)} ↻ (self)`
        : `${neuronDisplayName(detail, c.from, true)} → ${neuronDisplayName(detail, c.to, true)}`;
      entries.push({
        ci,
        c,
        baseW,
        liveW,
        deltaW,
        absDelta: Math.abs(deltaW),
        strengthened: Math.abs(liveW) > Math.abs(baseW),
        flipped: baseW * liveW < 0,
        edgeLabel,
      });
    }
    entries.sort((a, b) => b.absDelta - a.absDelta);
    return entries;
  }

  for (const view of [brainViews.sidebar, brainViews.modal]) {
    if (!view.detailCard) continue;
    view.detailCard.addEventListener("click", (evt) => {
      const row = evt.target.closest("[data-pin-neuron]");
      if (!row) return;
      const idx = Number(row.dataset.pinNeuron);
      if (!Number.isFinite(idx)) return;
      view.pinnedIdx = view.pinnedIdx === idx ? null : idx;
      const detail = activeBrainDetail();
      if (detail) renderBrainView(view, detail);
    });
  }

  if (el.btnFreezeBrain) {
    el.btnFreezeBrain.addEventListener("click", () => setBrainViewFrozen(!brainViewFrozen));
  }
  if (el.btnModalFreezeBrain) {
    el.btnModalFreezeBrain.addEventListener("click", () => setBrainViewFrozen(!brainViewFrozen));
  }

  function setBrainFilter(nextFilter) {
    brainFilter = nextFilter;
    for (const btn of document.querySelectorAll(".brain-filter-tabs [data-brain-filter]")) {
      btn.classList.toggle("active", btn.dataset.brainFilter === brainFilter);
    }
    const detail = activeBrainDetail();
    if (detail) renderAllBrainViews(detail);
  }

  if (el.brainFilterTabs) {
    el.brainFilterTabs.addEventListener("click", (evt) => {
      const btn = evt.target.closest("[data-brain-filter]");
      if (btn) setBrainFilter(btn.dataset.brainFilter);
    });
  }
  if (el.brainModalFilterTabs) {
    el.brainModalFilterTabs.addEventListener("click", (evt) => {
      const btn = evt.target.closest("[data-brain-filter]");
      if (btn) setBrainFilter(btn.dataset.brainFilter);
    });
  }

  function openBrainModal() {
    const detail = activeBrainDetail();
    if (!detail || !el.brainModal) return;
    brainModalOpen = true;
    el.brainModal.classList.remove("hidden");
    requestAnimationFrame(() => {
      const cur = activeBrainDetail();
      if (brainModalOpen && cur) renderBrainView(brainViews.modal, cur);
    });
  }

  function closeBrainModal() {
    brainModalOpen = false;
    brainViews.modal.hoverIdx = null;
    brainViews.modal.pinnedIdx = null;
    if (el.brainModal) el.brainModal.classList.add("hidden");
  }

  if (el.btnExpandBrain) el.btnExpandBrain.addEventListener("click", openBrainModal);
  if (el.btnCloseBrainModal) el.btnCloseBrainModal.addEventListener("click", closeBrainModal);
  if (el.brainModalBackdrop) el.brainModalBackdrop.addEventListener("click", closeBrainModal);
  window.addEventListener("keydown", (evt) => {
    if (evt.key === "Escape" && brainModalOpen) closeBrainModal();
  });
  window.addEventListener("resize", () => {
    const detail = activeBrainDetail();
    if (detail) renderAllBrainViews(detail);
  });

  // Instant hover tooltips explaining every World Telemetry metric.
  const WORLD_METRIC_HELP = {
    "m-tick": {
      title: "Tick",
      desc: "Total simulation steps elapsed. 400 ticks = 1 day/night cycle; 32,000 ticks = 1 full year (4 seasons of 20 days each).",
    },
    "m-tps": {
      title: "Actual TPS",
      desc: "Measured simulation ticks per second currently running on the server (compared against the Speed slider target).",
    },
    "m-pop": {
      title: "Population",
      desc: "Total living insects across all ecological niches (herbivores, scavengers, predators, and omnivores).",
    },
    "m-oasis-fert": {
      title: "Oasis Fertility",
      desc: "Average soil nutrient richness (15%–100%) across the 8 rotating fertile oases — boosted by blooms and decomposing corpses, depleted by dormancy and plant regrowth. Actual plant yield also scales with seasonal sunlight (0.30× Winter to 1.45× Summer).",
    },
    "m-plants": {
      title: "Plants",
      desc: "Living plants currently available to graze across the world.",
    },
    "m-corpses": {
      title: "Corpses",
      desc: "Uneaten carcasses currently on the map. They emit decay scent (Chem B), feed scavengers, and enrich soil when decomposed.",
    },
    "m-max-gen": {
      title: "Max Generation",
      desc: "Highest evolutionary generation reached by any living insect in the world.",
    },
    "m-oldest": {
      title: "Oldest Living",
      desc: "Age in ticks of the oldest currently living insect (~32,000 ticks ≈ 1 full year).",
    },
  };

  (() => {
    const tip = document.createElement("div");
    tip.className = "ui-hover-tip hidden";
    document.body.appendChild(tip);

    const place = (x, y) => {
      const pad = 12;
      const w = tip.offsetWidth || 280;
      const h = tip.offsetHeight || 80;
      let left = x - w - 14;
      if (left < pad) left = Math.min(window.innerWidth - w - pad, x + 14);
      let top = y + 14;
      if (top + h > window.innerHeight - pad) top = Math.max(pad, y - h - 14);
      tip.style.left = `${Math.round(left)}px`;
      tip.style.top = `${Math.round(top)}px`;
    };

    const show = (info, x, y) => {
      tip.innerHTML = `<div class="ui-hover-tip-title">${escHtml(info.title)}</div><div class="ui-hover-tip-body">${escHtml(info.desc)}</div>`;
      tip.classList.remove("hidden");
      place(x, y);
    };
    const hide = () => tip.classList.add("hidden");

    for (const card of document.querySelectorAll(".world-metrics .metric")) {
      const valEl = card.querySelector("[id]");
      const info = valEl && WORLD_METRIC_HELP[valEl.id];
      if (!info) continue;
      card.addEventListener("mouseenter", (evt) => show(info, evt.clientX, evt.clientY));
      card.addEventListener("mousemove", (evt) => place(evt.clientX, evt.clientY));
      card.addEventListener("mouseleave", hide);
    }

    // Delegated tooltips for every row & header inside Species Overview cards.
    let activeSpeciesRow = null;
    el.speciesCards.addEventListener("mousemove", (evt) => {
      const target = evt.target.closest("[data-help-key]");
      const card = evt.target.closest(".species-card[data-niche]");
      if (!target || !card) {
        if (activeSpeciesRow) {
          activeSpeciesRow = null;
          hide();
        }
        return;
      }
      if (target !== activeSpeciesRow) {
        activeSpeciesRow = target;
        const key = target.dataset.helpKey;
        const info = key === "head" ? SPECIES_ROW_HELP.head[card.dataset.niche] : SPECIES_ROW_HELP[key];
        if (info) show(info, evt.clientX, evt.clientY);
        else hide();
      } else {
        place(evt.clientX, evt.clientY);
      }
    });
    el.speciesCards.addEventListener("mouseleave", () => {
      activeSpeciesRow = null;
      hide();
    });

    // Instant tooltip explaining why lineages appear & fork.
    if (el.lineageHelpBtn) {
      const helpInfo = {
        title: "Why Lineages Emerge",
        desc:
          "1) Original Starters: Every initial organism starts with its own lineage ID (#1–#800). Early survival luck causes many starters to churn until a few dominate.\n" +
          "2) Divergence Forks (↳#parent): Whenever a newborn diverges from its lineage founder by Diet L1 ≥ 0.40 (a ≥20% diet shift) OR Combined Traits ≥ 0.58 (Diet + 0.5·Size + 0.4·FOV + 0.4·Eyes + 0.4·Armor), it forks a new lineage.",
      };
      el.lineageHelpBtn.addEventListener("mouseenter", (evt) => show(helpInfo, evt.clientX, evt.clientY));
      el.lineageHelpBtn.addEventListener("mousemove", (evt) => place(evt.clientX, evt.clientY));
      el.lineageHelpBtn.addEventListener("mouseleave", hide);
    }

    // Delegated rich tooltips for Top Lineages rows.
    let activeLinRow = null;
    el.lineageTbody.addEventListener("mousemove", (evt) => {
      const tr = evt.target.closest("tr[data-key]");
      if (!tr) {
        if (activeLinRow) {
          activeLinRow = null;
          hide();
        }
        return;
      }
      const lin = lineageDataByKey.get(tr.dataset.key);
      if (!lin) return;
      const meta = NICHE_META[lin.niche] || NICHE_META.omnivore;
      const title = lin.origin === "fork"
        ? `Lineage #${lin.lineage_id} (${meta.label}) · Forked from #${lin.parent_lineage_id}`
        : `Lineage #${lin.lineage_id} (${meta.label}) · Starter`;
      const originLine = lin.origin === "fork"
        ? `Forked at tick ${Number(lin.founded_tick || 0).toLocaleString()} · ${lin.detail || lin.reason || "Diverged from parent founder"}`
        : "Original starter lineage from simulation start. Offspring fork a new lineage once Diet dist ≥ 0.40 or Combined Trait dist ≥ 0.58.";
      const morphLine = `Size ${(lin.avg_body_size || 1).toFixed(2)}× · Armor ${Math.round((lin.avg_armor || 0) * 100)}% · FOV ${Math.round(lin.avg_vision_deg || 0)}° @ ±${Math.round(lin.avg_eye_angle_deg || 0)}°`;
      activeLinRow = tr;
      show({ title, desc: `${originLine}\n${morphLine}` }, evt.clientX, evt.clientY);
    });
    el.lineageTbody.addEventListener("mouseleave", () => {
      activeLinRow = null;
      hide();
    });

    // Delegated tooltips for Recent Established Forks items.
    if (el.recentForksList) {
      el.recentForksList.addEventListener("mousemove", (evt) => {
        const item = evt.target.closest(".recent-fork-item[data-fork-idx]");
        if (!item) {
          hide();
          return;
        }
        const recent = recentForksCache.slice(-8).reverse();
        const f = recent[Number(item.dataset.forkIdx)];
        if (!f) return;
        const meta = NICHE_META[f.niche] || NICHE_META.omnivore;
        show({
          title: `Established Fork #${f.lineage_id} (${meta.label}) ↳ #${f.parent_lineage_id}`,
          desc: `Forked at t${Number(f.founded_tick || 0).toLocaleString()}, established at t${Number(f.established_tick || 0).toLocaleString()} (pop ${f.pop}).\n${f.detail || f.reason || ""}`,
        }, evt.clientX, evt.clientY);
      });
      el.recentForksList.addEventListener("mouseleave", hide);
    }

    // Hover tooltip on Organism Inspector drift meters explaining the exact fork thresholds.
    if (el.insDriftMeters) {
      const driftInfo = () => {
        const d = latestOrgDetail && latestOrgDetail.lineage_drift;
        const parts = d
          ? `Current breakdown vs founder: Diet ${(d.diet_score || 0).toFixed(2)} + Size ${(d.size_score || 0).toFixed(2)} + Optics ${(d.optics_score || 0).toFixed(2)} + Armor ${(d.armor_score || 0).toFixed(2)} = ${(d.genome_distance || 0).toFixed(2)}.`
          : "";
        return {
          title: "Drift Toward Next Lineage Fork",
          desc: `When an offspring diverges from its lineage's founder by Diet L1 ≥ 0.40 OR Combined Traits ≥ 0.58, the child founds a new lineage.\n${parts}`,
        };
      };
      el.insDriftMeters.addEventListener("mouseenter", (evt) => show(driftInfo(), evt.clientX, evt.clientY));
      el.insDriftMeters.addEventListener("mousemove", (evt) => show(driftInfo(), evt.clientX, evt.clientY));
      el.insDriftMeters.addEventListener("mouseleave", hide);
    }

    // Delegated instant tooltips for any [data-tip-title] item inside the Brain Inspector cards.
    for (const container of [el.brainDetailCard, el.brainModalDetailCard]) {
      if (!container) continue;
      let activeTipEl = null;
      container.addEventListener("mousemove", (evt) => {
        const target = evt.target.closest("[data-tip-title]");
        if (!target) {
          if (activeTipEl) {
            activeTipEl = null;
            hide();
          }
          return;
        }
        const title = target.dataset.tipTitle || "";
        const desc = target.dataset.tipBody || "";
        if (target !== activeTipEl || tip.classList.contains("hidden")) {
          activeTipEl = target;
          show({ title, desc }, evt.clientX, evt.clientY);
        } else {
          // Refresh live text if values updated while hovering.
          show({ title, desc }, evt.clientX, evt.clientY);
        }
      });
      container.addEventListener("mouseleave", () => {
        activeTipEl = null;
        hide();
      });
    }
    window.addEventListener("mousedown", hide);
  })();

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
      if (selectedOrgID) await fetchSelectedOrganism(false);
    } catch (err) {
      console.error("snapshot poll error:", err);
    } finally {
      inFlight = false;
    }
  }

  const clusterPillEl = document.getElementById("cluster-pill");
  const btnMigrateNowEl = document.getElementById("btn-migrate-now");

  async function pollCluster() {
    if (!clusterPillEl) return;
    try {
      const res = await fetch("/api/cluster");
      if (!res.ok) return;
      const st = await res.json();
      if (!st || !st.enabled) {
        clusterPillEl.classList.add("hidden");
        if (btnMigrateNowEl) btnMigrateNowEl.classList.add("hidden");
        return;
      }
      const peers = Array.isArray(st.peers) ? st.peers : [];
      const h = (st.hardship && typeof st.hardship.hardship === "number") ? st.hardship.hardship : 0;
      clusterPillEl.classList.remove("hidden");
      clusterPillEl.textContent = `⇄ ${st.node_id || "node"} · ${peers.length} peer${peers.length === 1 ? "" : "s"} · ↑${st.total_sent || 0}/↓${st.total_received || 0}`;
      const peerLines = peers.length > 0
        ? peers.map((p) => `${p.node_id} (${p.environment || "?"}) @ ${p.addr} — pop ${p.pop}, stress ${(p.hardship || 0).toFixed(2)}`).join("\n")
        : "No other peers discovered yet on LAN.";
      clusterPillEl.title = `Click to open All Worlds cluster report\n\nNode: ${st.node_id} (${st.environment})\nLocal hardship: ${h.toFixed(2)} (hunger ${(st.hardship?.hunger || 0).toFixed(2)}, scarcity ${(st.hardship?.scarcity || 0).toFixed(2)}, chill ${(st.hardship?.chill || 0).toFixed(2)})\nSent: ${st.total_sent || 0} · Received: ${st.total_received || 0}\n\nLive peers:\n${peerLines}`;
      if (clusterPillEl) {
    clusterPillEl.style.cursor = "pointer";
    clusterPillEl.addEventListener("click", () => {
      window.open("/report.html?view=cluster", "_blank", "noopener");
    });
  }

  if (btnMigrateNowEl) {
        btnMigrateNowEl.classList.toggle("hidden", peers.length === 0);
      }
    } catch (_) {
      // Ignore transient poll failures.
    }
  }

  if (clusterPillEl) {
    clusterPillEl.style.cursor = "pointer";
    clusterPillEl.addEventListener("click", () => {
      window.open("/report.html?view=cluster", "_blank", "noopener");
    });
  }

  if (btnMigrateNowEl) {
    btnMigrateNowEl.addEventListener("click", async () => {
      btnMigrateNowEl.disabled = true;
      const origText = btnMigrateNowEl.textContent;
      btnMigrateNowEl.textContent = "Migrating…";
      try {
        const res = await fetch("/api/migrate/now", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: "{}",
        });
        if (res.ok) {
          const data = await res.json();
          btnMigrateNowEl.textContent = `Sent ${data.sent} → ${data.target_device}`;
          pollCluster();
        } else {
          btnMigrateNowEl.textContent = "Failed";
        }
      } catch (_) {
        btnMigrateNowEl.textContent = "Error";
      } finally {
        setTimeout(() => {
          btnMigrateNowEl.textContent = origText;
          btnMigrateNowEl.disabled = false;
        }, 2000);
      }
    });
  }

  pollOnce();
  pollCluster();
  setInterval(pollOnce, 65);
  setInterval(pollCluster, 5000);
})();
