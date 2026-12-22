(() => {
  const worldCanvas = document.getElementById("world-canvas");
  const wctx = worldCanvas.getContext("2d");
  const chartCanvas = document.getElementById("chart-canvas");
  const cctx = chartCanvas.getContext("2d");
  const brainCanvas = document.getElementById("brain-canvas");
  const bctx = brainCanvas.getContext("2d");

  const el = {
    expBadge: document.getElementById("exp-badge"),
    dayPill: document.getElementById("day-pill"),
    statusPill: document.getElementById("status-pill"),
    btnToggle: document.getElementById("btn-toggle"),
    btnStep1: document.getElementById("btn-step-1"),
    btnStep10: document.getElementById("btn-step-10"),
    btnCones: document.getElementById("btn-cones"),
    btnReset: document.getElementById("btn-reset"),
    tpsSlider: document.getElementById("tps-slider"),
    tpsLabel: document.getElementById("tps-label"),
    tick: document.getElementById("m-tick"),
    tps: document.getElementById("m-tps"),
    prey: document.getElementById("m-prey"),
    preds: document.getElementById("m-preds"),
    scavs: document.getElementById("m-scavs"),
    food: document.getElementById("m-food"),
    gen: document.getElementById("m-gen"),
    lineages: document.getElementById("m-lineages"),
    oldest: document.getElementById("m-oldest"),
    neurons: document.getElementById("m-neurons"),
    conns: document.getElementById("m-conns"),
    preyFov: document.getElementById("m-prey-fov"),
    predFov: document.getElementById("m-pred-fov"),
    scavFov: document.getElementById("m-scav-fov"),
    deathWindowLabel: document.getElementById("death-window-label"),
    barStarvation: document.getElementById("bar-starvation"),
    barPredation: document.getElementById("bar-predation"),
    barDanger: document.getElementById("bar-danger"),
    barOldAge: document.getElementById("bar-oldage"),
    dStarvation: document.getElementById("d-starvation"),
    dPredation: document.getElementById("d-predation"),
    dDanger: document.getElementById("d-danger"),
    dOldAge: document.getElementById("d-oldage"),
    predDeathTotal: document.getElementById("pred-death-total"),
    pbarStarvation: document.getElementById("pbar-starvation"),
    pbarDanger: document.getElementById("pbar-danger"),
    pbarOldAge: document.getElementById("pbar-oldage"),
    pdStarvation: document.getElementById("pd-starvation"),
    pdDanger: document.getElementById("pd-danger"),
    pdOldAge: document.getElementById("pd-oldage"),
    btnClearLineage: document.getElementById("btn-clear-lineage"),
    lineageTbody: document.getElementById("lineage-tbody"),
    btnClearSel: document.getElementById("btn-clear-selection"),
    insEmpty: document.getElementById("inspector-empty"),
    insBody: document.getElementById("inspector-body"),
    insId: document.getElementById("ins-id"),
    insLineage: document.getElementById("ins-lineage"),
    insGen: document.getElementById("ins-gen"),
    insAge: document.getElementById("ins-age"),
    insEnergy: document.getElementById("ins-energy"),
    insFk: document.getElementById("ins-fk"),
    insVision: document.getElementById("ins-vision"),
    insMetab: document.getElementById("ins-metab"),
    insTopo: document.getElementById("ins-topo"),
  };

  let latestSnapshot = null;
  let selectedOrgID = null;
  let highlightedLineageID = null;
  let showAllCones = false;
  let lastRecordedTick = -1;
  const history = [];
  const MAX_HISTORY = 160;
  let inFlight = false;

  function lineageColor(lineageId, alpha = 1.0) {
    const hue = (Number(lineageId) * 137.508) % 360;
    return `hsla(${hue.toFixed(1)}, 78%, 62%, ${alpha})`;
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
    const tps = Number(el.tpsSlider.value);
    el.tpsLabel.textContent = `${tps} tps`;
  });
  el.tpsSlider.addEventListener("change", () => {
    const tps = Number(el.tpsSlider.value);
    sendControl({ action: "speed", tps });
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
      renderLineages(latestSnapshot.stats.top_lineages || []);
      renderWorld(latestSnapshot);
    }
  });

  worldCanvas.addEventListener("click", (evt) => {
    if (!latestSnapshot || !latestSnapshot.organisms) return;
    const rect = worldCanvas.getBoundingClientRect();
    const wx = ((evt.clientX - rect.left) / rect.width) * latestSnapshot.width;
    const wy = ((evt.clientY - rect.top) / rect.height) * latestSnapshot.height;

    let best = null;
    const clickRadius = (16 / rect.width) * latestSnapshot.width;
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
      const detail = await res.json();
      renderInspector(detail);
    } catch (err) {
      console.error("inspect failed:", err);
    }
  }

  function updateUI(snap) {
    el.expBadge.textContent = `${snap.experiment_id} · seed ${snap.seed}`;
    const dayNum = snap.day_number || 1;
    el.dayPill.textContent = snap.is_night ? `☾ Night ${dayNum}` : `☀ Day ${dayNum}`;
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
    el.prey.textContent = (s.prey_count || 0).toLocaleString();
    const predCount = s.predator_count || 0;
    const inCaves = s.predators_in_caves || 0;
    el.preds.textContent = inCaves > 0 ? `${predCount.toLocaleString()} (${inCaves} cave)` : predCount.toLocaleString();
    el.scavs.textContent = (s.scavenger_count || 0).toLocaleString();
    el.food.textContent = `${s.food_count.toLocaleString()} / ${(s.corpse_count || 0).toLocaleString()}`;
    el.gen.textContent = s.max_generation.toLocaleString();
    el.lineages.textContent = s.distinct_lineages.toLocaleString();
    el.oldest.textContent = s.oldest_age.toLocaleString();
    el.neurons.textContent = s.avg_neurons.toFixed(1);
    el.conns.textContent = s.avg_connections.toFixed(1);
    el.preyFov.textContent = `${Math.round(s.avg_prey_vision_deg || 0)}°`;
    el.predFov.textContent = `${Math.round(s.avg_pred_vision_deg || 0)}°`;
    el.scavFov.textContent = `${Math.round(s.avg_scav_vision_deg || 0)}°`;

    if (snap.tick !== lastRecordedTick) {
      if (snap.tick < lastRecordedTick) {
        history.length = 0;
      }
      lastRecordedTick = snap.tick;
      const dc = s.deaths_by_cause || { starvation: 0, predation: 0, danger: 0, old_age: 0 };
      const pdc = s.predator_deaths || { starvation: 0, danger: 0, old_age: 0 };
      history.push({
        tick: snap.tick,
        prey: s.prey_count || 0,
        predsScaled: (s.predator_count || 0) * 5,
        scavsScaled: (s.scavenger_count || 0) * 3,
        lineages: s.distinct_lineages,
        starvation: dc.starvation || 0,
        predation: dc.predation || 0,
        danger: dc.danger || 0,
        old_age: dc.old_age || 0,
        pStarvation: pdc.starvation || 0,
        pDanger: pdc.danger || 0,
        pOldAge: pdc.old_age || 0,
      });
      if (history.length > MAX_HISTORY) {
        history.shift();
      }
    }

    renderDeathBreakdown(
      s.deaths_by_cause || { starvation: 0, predation: 0, danger: 0, old_age: 0 },
      s.predator_deaths || { starvation: 0, danger: 0, old_age: 0 }
    );
    renderLineages(s.top_lineages || []);
  }

  function renderDeathBreakdown(dc, pdc) {
    const starv = dc.starvation || 0;
    const pred = dc.predation || 0;
    const dang = dc.danger || 0;
    const age = dc.old_age || 0;
    const total = starv + pred + dang + age;

    let rStarv = starv;
    let rPred = pred;
    let rDang = dang;
    let rAge = age;
    let windowTicks = 0;
    if (history.length >= 2) {
      const oldest = history[0];
      const newest = history[history.length - 1];
      const dS = newest.starvation - oldest.starvation;
      const dP = newest.predation - oldest.predation;
      const dD = newest.danger - oldest.danger;
      const dA = newest.old_age - oldest.old_age;
      if (dS + dP + dD + dA > 0) {
        rStarv = dS;
        rPred = dP;
        rDang = dD;
        rAge = dA;
        windowTicks = newest.tick - oldest.tick;
      }
    }
    const rTotal = rStarv + rPred + rDang + rAge;

    const pct = (n, d) => (d > 0 ? Math.round((n / d) * 100) : 0);
    const barBase = rTotal > 0 ? rTotal : total;
    const bS = rTotal > 0 ? rStarv : starv;
    const bP = rTotal > 0 ? rPred : pred;
    const bD = rTotal > 0 ? rDang : dang;
    const bA = rTotal > 0 ? rAge : age;

    el.barStarvation.style.width = `${barBase > 0 ? (bS / barBase) * 100 : 0}%`;
    el.barPredation.style.width = `${barBase > 0 ? (bP / barBase) * 100 : 0}%`;
    el.barDanger.style.width = `${barBase > 0 ? (bD / barBase) * 100 : 0}%`;
    el.barOldAge.style.width = `${barBase > 0 ? (bA / barBase) * 100 : 0}%`;

    el.deathWindowLabel.textContent =
      windowTicks > 0 ? `bar: last ${windowTicks}t` : "total";

    const fmtRow = (count, tot, recCount, recTot) => {
      const totalPct = pct(count, tot);
      if (windowTicks > 0 && recTot > 0) {
        return `${count.toLocaleString()} (${totalPct}% · rec ${pct(recCount, recTot)}%)`;
      }
      return `${count.toLocaleString()} (${totalPct}%)`;
    };

    el.dStarvation.textContent = fmtRow(starv, total, rStarv, rTotal);
    el.dPredation.textContent = fmtRow(pred, total, rPred, rTotal);
    el.dDanger.textContent = fmtRow(dang, total, rDang, rTotal);
    el.dOldAge.textContent = fmtRow(age, total, rAge, rTotal);

    // Predator-only death breakdown.
    const pStarv = pdc.starvation || 0;
    const pDang = pdc.danger || 0;
    const pAge = pdc.old_age || 0;
    const pTotal = pStarv + pDang + pAge;

    let rpStarv = pStarv;
    let rpDang = pDang;
    let rpAge = pAge;
    let rpTotal = 0;
    if (history.length >= 2) {
      const oldest = history[0];
      const newest = history[history.length - 1];
      const dPS = newest.pStarvation - oldest.pStarvation;
      const dPD = newest.pDanger - oldest.pDanger;
      const dPA = newest.pOldAge - oldest.pOldAge;
      if (dPS + dPD + dPA > 0) {
        rpStarv = dPS;
        rpDang = dPD;
        rpAge = dPA;
        rpTotal = dPS + dPD + dPA;
      }
    }

    const pBarBase = rpTotal > 0 ? rpTotal : pTotal;
    const pbS = rpTotal > 0 ? rpStarv : pStarv;
    const pbD = rpTotal > 0 ? rpDang : pDang;
    const pbA = rpTotal > 0 ? rpAge : pAge;

    el.predDeathTotal.textContent = `${pTotal.toLocaleString()} total`;
    el.pbarStarvation.style.width = `${pBarBase > 0 ? (pbS / pBarBase) * 100 : 0}%`;
    el.pbarDanger.style.width = `${pBarBase > 0 ? (pbD / pBarBase) * 100 : 0}%`;
    el.pbarOldAge.style.width = `${pBarBase > 0 ? (pbA / pBarBase) * 100 : 0}%`;

    el.pdStarvation.textContent = fmtRow(pStarv, pTotal, rpStarv, rpTotal);
    el.pdDanger.textContent = fmtRow(pDang, pTotal, rpDang, rpTotal);
    el.pdOldAge.textContent = fmtRow(pAge, pTotal, rpAge, rpTotal);
  }

  function renderLineages(list) {
    el.lineageTbody.innerHTML = "";
    for (const lin of list) {
      const tr = document.createElement("tr");
      if (highlightedLineageID === lin.lineage_id) {
        tr.classList.add("active");
      }
      tr.addEventListener("click", () => {
        if (highlightedLineageID === lin.lineage_id) {
          highlightedLineageID = null;
          el.btnClearLineage.classList.add("hidden");
        } else {
          highlightedLineageID = lin.lineage_id;
          el.btnClearLineage.classList.remove("hidden");
        }
        renderLineages(list);
        if (latestSnapshot) renderWorld(latestSnapshot);
      });

      const color = lineageColor(lin.lineage_id, 1);
      const sharePct = (lin.share * 100).toFixed(1);
      const roleBadge = lin.predator
        ? `<span class="pred-tag">P</span>`
        : lin.scavenger
          ? `<span class="scav-tag">S</span>`
          : "";

      tr.innerHTML = `
        <td>
          <div class="lin-id-cell mono">
            <span class="lin-swatch" style="background:${color}"></span>
            #${lin.lineage_id} ${roleBadge}
          </div>
          <div class="share-bar-wrap">
            <div class="share-bar-fill" style="width:${Math.min(100, lin.share * 100)}%;background:${color}"></div>
          </div>
        </td>
        <td class="mono">${lin.count} <span class="muted">(${sharePct}%)</span></td>
        <td class="mono">${lin.max_generation}</td>
        <td class="mono">${lin.avg_food_eaten.toFixed(1)}</td>
        <td class="mono">${Math.round(lin.avg_vision_deg || 0)}°</td>
        <td class="mono">${lin.avg_neurons.toFixed(1)}/${lin.avg_connections.toFixed(0)}</td>
      `;
      el.lineageTbody.appendChild(tr);
    }
  }

  function renderWorld(snap) {
    const cw = worldCanvas.width;
    const ch = worldCanvas.height;
    const sx = cw / snap.width;
    const sy = ch / snap.height;

    // Gradual day -> dusk -> night -> dawn map palette so time of day is immediately clear.
    const light = snap.daylight !== undefined ? snap.daylight : 1.0;
    const phase = snap.day_phase !== undefined ? snap.day_phase : 0.25;
    const twilight = Math.max(0, 1 - Math.abs(light - 0.5) * 3.0); // peaks cleanly at dawn/dusk

    const bgR = Math.round(4 + light * 42 + twilight * 26);
    const bgG = Math.round(7 + light * 58 + twilight * 12);
    const bgB = Math.round(16 + light * 62 - twilight * 4);
    wctx.fillStyle = `rgb(${bgR}, ${bgG}, ${bgB})`;
    wctx.fillRect(0, 0, cw, ch);

    // Subtle spatial grid lines (brighter in day, dimmer at night).
    wctx.strokeStyle = `rgba(${Math.round(90 + light * 90)}, ${Math.round(115 + light * 95)}, ${Math.round(145 + light * 80)}, ${(0.12 + light * 0.14).toFixed(3)})`;
    wctx.lineWidth = 1;
    const step = snap.width >= 300 ? 40 : 20;
    const scaleFactor = Math.max(0.62, Math.min(1.0, Math.min(sx, sy) / 4.0));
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

    // Helper to draw circular zones seamlessly across toroidal edges.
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

    // Render zones: abundant food (green), caves (slate stone), danger (red), hiding spots (cyan).
    drawZones(snap.food_zones, "rgba(63, 185, 80, 0.08)", "rgba(63, 185, 80, 0.32)", true);
    drawZones(snap.cave_zones, "rgba(148, 163, 184, 0.22)", "rgba(203, 213, 225, 0.72)", false);
    if (snap.cave_zones && snap.cave_zones.length > 0) {
      wctx.font = "bold 11px ui-monospace, monospace";
      wctx.fillStyle = "rgba(226, 232, 240, 0.65)";
      wctx.textAlign = "center";
      wctx.textBaseline = "middle";
      for (const c of snap.cave_zones) {
        wctx.fillText("CAVE", c.x * sx, c.y * sy);
      }
    }
    drawZones(snap.danger_zones, "rgba(248, 81, 73, 0.22)", "rgba(248, 81, 73, 0.82)", false);
    drawZones(snap.refuge_zones, "rgba(56, 189, 248, 0.16)", "rgba(56, 189, 248, 0.82)", false);

    // Render food with soft halos so regular and corpse food stand out clearly.
    const foodHaloR = 5.0 * scaleFactor;
    const foodCoreR = 2.8 * scaleFactor;
    const corpseHaloR = 5.6 * scaleFactor;
    const corpseCoreR = 3.2 * scaleFactor;
    for (const f of snap.foods) {
      const fx = f.x * sx;
      const fy = f.y * sy;
      if (f.corpse) {
        wctx.fillStyle = "rgba(250, 204, 21, 0.28)";
        wctx.beginPath();
        wctx.arc(fx, fy, corpseHaloR, 0, Math.PI * 2);
        wctx.fill();

        wctx.fillStyle = "#facc15";
        wctx.beginPath();
        wctx.arc(fx, fy, corpseCoreR, 0, Math.PI * 2);
        wctx.fill();
      } else {
        wctx.fillStyle = "rgba(74, 222, 128, 0.25)";
        wctx.beginPath();
        wctx.arc(fx, fy, foodHaloR, 0, Math.PI * 2);
        wctx.fill();

        wctx.fillStyle = "#4ade80";
        wctx.beginPath();
        wctx.arc(fx, fy, foodCoreR, 0, Math.PI * 2);
        wctx.fill();
      }
    }

    // Draw vision cones for selected organism, highlighted lineage, or all when toggled on.
    for (const o of snap.organisms) {
      const isSelected = o.id === selectedOrgID;
      const isHighlighted = highlightedLineageID !== null && o.lineage_id === highlightedLineageID;
      if (!isSelected && !isHighlighted && !showAllCones) continue;

      const px = o.x * sx;
      const py = o.y * sy;
      const vr = (o.vision_range || 18) * ((sx + sy) * 0.5);
      const halfAngle = (o.vision_angle || Math.PI) * 0.5;
      const fillAlpha = isSelected ? 0.16 : isHighlighted ? 0.08 : 0.035;
      const strokeAlpha = isSelected ? 0.65 : isHighlighted ? 0.3 : 0.1;

      wctx.fillStyle = o.predator
        ? `rgba(236, 72, 153, ${fillAlpha})`
        : isSelected
          ? `rgba(56, 189, 248, ${fillAlpha})`
          : lineageColor(o.lineage_id, fillAlpha);
      wctx.strokeStyle = o.predator
        ? `rgba(244, 114, 182, ${strokeAlpha})`
        : isSelected
          ? `rgba(125, 211, 252, ${strokeAlpha})`
          : lineageColor(o.lineage_id, strokeAlpha);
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
    }

    // Render organisms: prey (darts), scavengers (amber kites), predators (magenta chevrons), with eyes.
    for (const o of snap.organisms) {
      const px = o.x * sx;
      const py = o.y * sy;
      const eNorm = Math.max(0.2, Math.min(1.0, o.energy / o.max_energy));
      const isHighlighted = highlightedLineageID !== null && o.lineage_id === highlightedLineageID;
      const isDimmed = highlightedLineageID !== null && !isHighlighted;
      const baseR = (o.predator ? 6.4 : o.scavenger ? 5.1 : 4.2) * scaleFactor;
      const r = (isHighlighted ? baseR + 1.2 : baseR) + eNorm * 2.2 * scaleFactor;
      const cos = Math.cos(o.heading);
      const sin = Math.sin(o.heading);

      const alpha = isDimmed ? 0.16 : isHighlighted ? 1.0 : o.predator || o.scavenger ? 0.95 : 0.45 + eNorm * 0.55;
      wctx.fillStyle = o.predator
        ? `rgba(236, 72, 153, ${alpha})`
        : o.scavenger
          ? `rgba(245, 158, 11, ${alpha})`
          : lineageColor(o.lineage_id, alpha);

      wctx.beginPath();
      if (o.predator) {
        // Sharp notched hunter chevron.
        wctx.moveTo(px + cos * r * 1.55, py + sin * r * 1.55);
        wctx.lineTo(px - cos * r * 0.95 - sin * r * 0.95, py - sin * r * 0.95 + cos * r * 0.95);
        wctx.lineTo(px - cos * r * 0.35, py - sin * r * 0.35);
        wctx.lineTo(px - cos * r * 0.95 + sin * r * 0.95, py - sin * r * 0.95 - cos * r * 0.95);
      } else if (o.scavenger) {
        // Sleek four-point kite/diamond.
        wctx.moveTo(px + cos * r * 1.4, py + sin * r * 1.4);
        wctx.lineTo(px - sin * r * 0.85, py + cos * r * 0.85);
        wctx.lineTo(px - cos * r * 1.1, py - sin * r * 1.1);
        wctx.lineTo(px + sin * r * 0.85, py - cos * r * 0.85);
      } else {
        wctx.moveTo(px + cos * r * 1.45, py + sin * r * 1.45);
        wctx.lineTo(px - cos * r - sin * r * 0.72, py - sin * r + cos * r * 0.72);
        wctx.lineTo(px - cos * r + sin * r * 0.72, py - sin * r - cos * r * 0.72);
      }
      wctx.closePath();
      wctx.fill();

      if (o.predator && !isDimmed) {
        wctx.strokeStyle = isHighlighted ? "#ffffff" : "rgba(255, 255, 255, 0.85)";
        wctx.lineWidth = isHighlighted ? 1.8 : 1.1;
        wctx.stroke();
      } else if (o.scavenger && !isDimmed) {
        wctx.strokeStyle = isHighlighted ? "#ffffff" : "rgba(254, 240, 138, 0.85)";
        wctx.lineWidth = isHighlighted ? 1.6 : 1.0;
        wctx.stroke();
      } else if (isHighlighted) {
        wctx.strokeStyle = "rgba(255, 255, 255, 0.75)";
        wctx.lineWidth = 1.2;
        wctx.stroke();
      }

      // Draw two eyes whose spread reflects narrow (forward binocular) vs. wide (side-mounted) FOV.
      if (!isDimmed) {
        const fovFrac = Math.max(0.1, Math.min(1, (o.vision_angle || Math.PI) / (Math.PI * 2)));
        const eyeSpread = 0.25 + fovFrac * 0.85; // radians off nose
        const eyeDist = r * (o.predator ? 0.78 : 0.72);
        const eyeR = (o.predator ? 1.5 : 1.15) * scaleFactor;
        wctx.fillStyle = o.predator ? "#fef08a" : "#ffffff";
        for (const side of [-1, 1]) {
          const ea = o.heading + side * eyeSpread;
          wctx.beginPath();
          wctx.arc(px + Math.cos(ea) * eyeDist, py + Math.sin(ea) * eyeDist, eyeR, 0, Math.PI * 2);
          wctx.fill();
        }
      }

      if (o.id === selectedOrgID) {
        wctx.strokeStyle = "#ffffff";
        wctx.lineWidth = 2;
        wctx.beginPath();
        wctx.arc(px, py, r + 6, 0, Math.PI * 2);
        wctx.stroke();
      }
    }

    // Gradual twilight / night atmospheric wash over the world map.
    if (twilight > 0.02) {
      wctx.fillStyle = `rgba(245, 130, 55, ${(twilight * 0.10).toFixed(3)})`;
      wctx.fillRect(0, 0, cw, ch);
    }
    if (light < 0.7) {
      const darkness = (0.7 - light) / 0.7;
      wctx.fillStyle = `rgba(4, 8, 26, ${(darkness * 0.38).toFixed(3)})`;
      wctx.fillRect(0, 0, cw, ch);
    }

    // Crisp on-map Day/Night HUD badge in the top-right corner of the canvas.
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

    const hudW = 128;
    const hudH = 38;
    const hudX = cw - hudW - 14;
    const hudY = 14;
    wctx.fillStyle = "rgba(11, 15, 22, 0.78)";
    wctx.strokeStyle = accent;
    wctx.lineWidth = 1.2;
    wctx.beginPath();
    wctx.roundRect(hudX, hudY, hudW, hudH, 8);
    wctx.fill();
    wctx.stroke();

    wctx.font = "bold 12px ui-monospace, monospace";
    wctx.fillStyle = accent;
    wctx.textAlign = "left";
    wctx.textBaseline = "middle";
    wctx.fillText(`${phaseIcon} ${phaseName} ${snap.day_number || 1}`, hudX + 10, hudY + 14);

    // Daylight progress bar inside the on-map HUD.
    const barX = hudX + 10;
    const barY = hudY + 26;
    const barW = hudW - 20;
    const barH = 5;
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

    let maxVal = 10;
    for (const pt of history) {
      if (pt.prey > maxVal) maxVal = pt.prey;
      if (pt.predsScaled > maxVal) maxVal = pt.predsScaled;
      if (pt.scavsScaled > maxVal) maxVal = pt.scavsScaled;
      if (pt.lineages > maxVal) maxVal = pt.lineages;
    }

    const padX = 8;
    const padY = 12;
    const plotW = cw - padX * 2;
    const plotH = ch - padY * 2;

    const drawSeries = (key, color) => {
      cctx.strokeStyle = color;
      cctx.lineWidth = 1.8;
      cctx.beginPath();
      for (let i = 0; i < history.length; i++) {
        const x = padX + (i / (history.length - 1)) * plotW;
        const y = padY + plotH - (history[i][key] / maxVal) * plotH;
        if (i === 0) cctx.moveTo(x, y);
        else cctx.lineTo(x, y);
      }
      cctx.stroke();
    };

    drawSeries("prey", "#38bdf8");
    drawSeries("predsScaled", "#ec4899");
    drawSeries("scavsScaled", "#f59e0b");
    drawSeries("lineages", "#3fb950");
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

    const roleLabel = detail.predator ? "Pred" : detail.scavenger ? "Scav" : "Prey";
    el.insId.textContent = `#${detail.id} [${roleLabel}]`;
    el.insLineage.textContent = `#${detail.lineage_id}`;
    el.insLineage.style.color = lineageColor(detail.lineage_id);
    el.insGen.textContent = String(detail.generation);
    el.insAge.textContent = String(detail.age);
    el.insEnergy.textContent = `${detail.energy.toFixed(1)} / ${detail.max_energy.toFixed(0)}`;
    el.insFk.textContent = `${detail.food_eaten} / ${detail.offspring}`;
    const deg = Math.round(((detail.vision_angle || 0) * 180) / Math.PI);
    el.insVision.textContent = `${deg}° · r${(detail.vision_range || 0).toFixed(1)}`;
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
        const y = ((i + 1) / (count + 1)) * (ch - 20) + 10;
        posByIdx.set(list[i].idx, { x, y, item: list[i] });
      }
    };

    layoutCol(inputs, 54);
    if (hidden.length > 0) {
      layoutCol(hidden, cw * 0.5);
    }
    layoutCol(outputs, cw - 54);

    // Draw connections (dashed if reading previous-tick state).
    for (const c of conns) {
      const from = posByIdx.get(c.from);
      const to = posByIdx.get(c.to);
      if (!from || !to) continue;

      const mag = Math.min(1, Math.abs(c.weight) / 2.5);
      const isDelayed = c.from >= numInputs;
      bctx.strokeStyle =
        c.weight >= 0
          ? `rgba(56, 189, 248, ${0.25 + mag * 0.7})`
          : `rgba(248, 113, 113, ${0.25 + mag * 0.7})`;
      bctx.lineWidth = 0.8 + mag * 2.0;
      bctx.setLineDash(isDelayed ? [4, 3] : []);

      bctx.beginPath();
      if (c.from === c.to) {
        bctx.arc(from.x, from.y - 11, 7, 0, Math.PI * 2);
      } else {
        bctx.moveTo(from.x, from.y);
        bctx.lineTo(to.x, to.y);
      }
      bctx.stroke();
    }
    bctx.setLineDash([]);

    // Draw neurons and I/O labels.
    bctx.font = "10px ui-monospace, monospace";
    bctx.textBaseline = "middle";

    for (const [idx, p] of posByIdx.entries()) {
      const act = Math.max(-1, Math.min(1, p.item.state));
      const fill =
        act >= 0
          ? `rgb(${Math.round(30 + act * 40)}, ${Math.round(80 + act * 140)}, ${Math.round(120 + act * 130)})`
          : `rgb(${Math.round(100 - act * 145)}, ${Math.round(50)}, ${Math.round(70)})`;

      bctx.fillStyle = fill;
      bctx.strokeStyle = "#e6edf3";
      bctx.lineWidth = 1.2;
      bctx.beginPath();
      bctx.arc(p.x, p.y, 6, 0, Math.PI * 2);
      bctx.fill();
      bctx.stroke();

      if (idx < numInputs) {
        const label = (detail.input_names && detail.input_names[idx]) || `in${idx}`;
        bctx.fillStyle = "#8b9bb0";
        bctx.textAlign = "right";
        bctx.fillText(label.slice(0, 7), p.x - 10, p.y);
      } else if (idx < hiddenStart) {
        const outIdx = idx - numInputs;
        const label = (detail.output_names && detail.output_names[outIdx]) || `out${outIdx}`;
        bctx.fillStyle = "#8b9bb0";
        bctx.textAlign = "left";
        bctx.fillText(label, p.x + 10, p.y);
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
      renderChart();
      if (selectedOrgID) {
        await fetchSelectedOrganism();
      }
    } catch (err) {
      console.error("snapshot poll error:", err);
    } finally {
      inFlight = false;
    }
  }

  pollOnce();
  setInterval(pollOnce, 65);
})();
