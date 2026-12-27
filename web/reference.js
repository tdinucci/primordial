(() => {
  // Static simulation reference curves & diagrams grounded directly in Go engine constants.
  // Exposes window.PrimordialReference = { render(cfg), resize() }.

  const refCharts = {};
  let lastRenderedCfgKey = null;

  function clamp(v, lo, hi) {
    return Math.max(lo, Math.min(hi, v));
  }

  function fmtInt(n) {
    return Number(n || 0).toLocaleString();
  }

  function resolveConfig(cfg) {
    const w = (cfg && cfg.world) || {};
    const p = (cfg && cfg.population) || {};
    const b = (cfg && cfg.brain) || {};
    return {
      width: w.width || 520,
      height: w.height || 320,
      dayCycleTicks: w.day_cycle_ticks || 400,
      seasonCycleTicks: w.season_cycle_ticks || 32000,
      foodEnergy: w.food_energy || 12.0,
      baseMaxEnergy: p.max_energy || 280.0,
      visionRange: p.vision_range || 28.0,
      maxSpeed: p.max_speed || 2.0,
      initialNeurons: b.initial_neurons || 26,
      fromRun: Boolean(cfg),
    };
  }

  function attachLegendFilter(ch, dom) {
    let multi = false;
    const recordClick = (evt) => {
      multi = Boolean(evt.shiftKey || evt.ctrlKey || evt.metaKey);
    };
    dom.addEventListener("pointerdown", recordClick, true);
    dom.addEventListener("click", recordClick, true);

    ch.on("legendselectchanged", (params) => {
      const selected = params && params.selected;
      const name = params && params.name;
      if (!selected || !name) return;

      const names = Object.keys(selected);
      if (names.length <= 1) {
        ch.setOption({ legend: { selected: { [name]: true } } });
        return;
      }

      if (multi) {
        if (!names.some((k) => selected[k])) {
          const allOn = {};
          for (const k of names) allOn[k] = true;
          ch.setOption({ legend: { selected: allOn } });
        }
        return;
      }

      const preSelected = { ...selected, [name]: !selected[name] };
      const preOn = names.filter((k) => preSelected[k]);
      const wasSoleSelected = preOn.length === 1 && preOn[0] === name;
      const next = {};
      for (const k of names) {
        next[k] = wasSoleSelected ? true : k === name;
      }
      ch.setOption({ legend: { selected: next } });
    });
  }

  function initOrGetChart(id) {
    if (typeof window.echarts === "undefined") return null;
    if (refCharts[id]) return refCharts[id];
    const dom = document.getElementById(id);
    if (!dom) return null;
    const ch = window.echarts.init(dom, null, { renderer: "canvas" });
    attachLegendFilter(ch, dom);
    refCharts[id] = ch;
    return ch;
  }

  function baseAxisStyle(opts = {}) {
    return {
      type: opts.type || "value",
      min: opts.min,
      max: opts.max,
      name: opts.name || "",
      nameTextStyle: { color: "#64748b", fontSize: 10 },
      axisLine: { lineStyle: { color: "#273244" } },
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

  function baseTooltip(formatter) {
    return {
      trigger: "axis",
      confine: true,
      padding: [6, 10],
      backgroundColor: "rgba(15, 23, 42, 0.96)",
      borderColor: "#334155",
      borderWidth: 1,
      textStyle: { color: "#e6edf3", fontSize: 12 },
      axisPointer: { type: "line", lineStyle: { color: "rgba(226, 232, 240, 0.45)", width: 1 } },
      formatter,
    };
  }

  function renderBanner(rc) {
    const banner = document.getElementById("ref-config-banner");
    if (!banner) return;
    const source = rc.fromRun ? "Curves computed from selected run's config.json" : "Curves computed from baseline defaults";
    banner.innerHTML =
      `<strong>${source}</strong> ` +
      `<span class="mono muted">· ${rc.width}×${rc.height} world · ${fmtInt(rc.dayCycleTicks)}t/day · ` +
      `${fmtInt(rc.seasonCycleTicks)}t/year (${fmtInt(rc.seasonCycleTicks / 4)}t/season) · ` +
      `base max energy ${rc.baseMaxEnergy} · vision range ${rc.visionRange} · plant energy ~${rc.foodEnergy}</span>`;
  }

  // 1A. Annual Climate & Plant Regrowth (1 Full Year)
  function renderAnnualClimateChart(rc) {
    const ch = initOrGetChart("ref-chart-year");
    if (!ch) return;

    const year = rc.seasonCycleTicks;
    const steps = 160;
    const mild = [];
    const rain = [];
    const drought = [];
    const tempNoon = [];
    const tempNight = [];

    for (let i = 0; i <= steps; i++) {
      const sp = i / steps;
      const tick = Math.round(sp * year);
      const wave = Math.sin((sp - 0.125) * 2 * Math.PI);
      const seasonGrowth = wave >= 0 ? 1.0 + 0.45 * wave : 1.0 + 0.70 * wave;
      const gMild = Math.max(0.22, seasonGrowth * 1.00);
      const gRain = Math.max(0.22, seasonGrowth * 1.65);
      const gDrought = Math.max(0.22, seasonGrowth * 0.42);
      const seasonChill = (1.0 - wave) * 0.5;
      const noonTemp = 1.0 - clamp(0.65 * seasonChill, 0, 1);
      const nightTemp = 1.0 - clamp(0.65 * seasonChill + 0.35, 0, 1);

      mild.push([tick, Number(gMild.toFixed(2))]);
      rain.push([tick, Number(gRain.toFixed(2))]);
      drought.push([tick, Number(gDrought.toFixed(2))]);
      tempNoon.push([tick, Number(noonTemp.toFixed(2))]);
      tempNight.push([tick, Number(nightTemp.toFixed(2))]);
    }

    const q = year / 4;
    const seasonAreas = [
      [{ xAxis: 0, itemStyle: { color: "rgba(52, 211, 153, 0.08)" }, name: "Spring" }, { xAxis: q }],
      [{ xAxis: q, itemStyle: { color: "rgba(250, 204, 21, 0.08)" }, name: "Summer" }, { xAxis: 2 * q }],
      [{ xAxis: 2 * q, itemStyle: { color: "rgba(249, 115, 22, 0.08)" }, name: "Autumn" }, { xAxis: 3 * q }],
      [{ xAxis: 3 * q, itemStyle: { color: "rgba(56, 189, 248, 0.10)" }, name: "Winter" }, { xAxis: year }],
    ];

    ch.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 52, right: 52, top: 34, bottom: 28 },
      legend: { top: 4, left: 48, textStyle: { color: "#9fb0c7", fontSize: 11 }, itemWidth: 12, itemHeight: 8 },
      tooltip: baseTooltip((params) => {
        if (!params.length) return "";
        const tick = params[0].value[0];
        const sp = tick / year;
        const season = sp < 0.25 ? "Spring" : sp < 0.5 ? "Summer" : sp < 0.75 ? "Autumn" : "Winter";
        const rows = params.map((p) => {
          const isTemp = p.seriesName.includes("Temp");
          const val = isTemp ? Number(p.value[1]).toFixed(2) : `${Number(p.value[1]).toFixed(2)}×`;
          return `<div style="display:flex;justify-content:space-between;gap:14px"><span>${p.marker}${p.seriesName}</span><strong class="mono">${val}</strong></div>`;
        });
        return `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1"><strong>t=${fmtInt(tick)}</strong> · ${season}</div>${rows.join("")}`;
      }),
      xAxis: baseAxisStyle({
        min: 0,
        max: year,
        splitLine: false,
        formatter: (v) => (v >= 1000 ? `${(v / 1000).toFixed(0)}k` : `${v}`),
      }),
      yAxis: [
        baseAxisStyle({ min: 0, max: 2.6, formatter: (v) => `${v.toFixed(1)}×` }),
        baseAxisStyle({ min: 0, max: 1.0, color: "#fb923c", splitLine: false, formatter: (v) => v.toFixed(1) }),
      ],
      series: [
        {
          name: "Mild Regrowth",
          type: "line",
          showSymbol: false,
          data: mild,
          lineStyle: { color: "#34d399", width: 2.2 },
          itemStyle: { color: "#34d399" },
          markArea: {
            silent: true,
            label: { show: true, position: "insideTop", color: "#94a3b8", fontSize: 10 },
            data: seasonAreas,
          },
        },
        {
          name: "Rain Regrowth (1.65×)",
          type: "line",
          showSymbol: false,
          data: rain,
          lineStyle: { color: "#4ade80", width: 1.4, type: "dashed" },
          itemStyle: { color: "#4ade80" },
        },
        {
          name: "Drought Regrowth (0.42×, ≥0.22×)",
          type: "line",
          showSymbol: false,
          data: drought,
          lineStyle: { color: "#f59e0b", width: 1.6, type: "dashed" },
          itemStyle: { color: "#f59e0b" },
        },
        {
          name: "Daytime Temp",
          type: "line",
          yAxisIndex: 1,
          showSymbol: false,
          data: tempNoon,
          lineStyle: { color: "#fb923c", width: 1.8 },
          itemStyle: { color: "#fb923c" },
        },
        {
          name: "Midnight Temp",
          type: "line",
          yAxisIndex: 1,
          showSymbol: false,
          data: tempNight,
          lineStyle: { color: "#38bdf8", width: 1.5, type: "dotted" },
          itemStyle: { color: "#38bdf8" },
          markLine: {
            silent: true,
            symbol: "none",
            data: [{ yAxis: 0.82, lineStyle: { color: "rgba(56, 189, 248, 0.55)", type: "dashed", width: 1 }, label: { formatter: "Cold stress ≤0.82", color: "#7dd3fc", fontSize: 10, position: "insideEndTop" } }],
          },
        },
      ],
    });
  }

  // 1B. Day / Night Cycle (1 Day)
  function renderDayNightChart(rc) {
    const ch = initOrGetChart("ref-chart-day");
    if (!ch) return;

    const dayLen = rc.dayCycleTicks;
    const steps = 100;
    const daylight = [];
    const herbVis = [];
    const predVis = [];
    const summerTemp = [];
    const winterTemp = [];

    for (let i = 0; i <= steps; i++) {
      const dp = i / steps;
      const tick = Math.round(dp * dayLen);
      const dl = clamp(0.50 + 0.72 * Math.sin(dp * 2 * Math.PI), 0, 1);
      const hVis = (0.08 + 0.92 * dl) * 100;
      const pVis = (0.30 + 0.70 * dl) * 100;
      const nightChill = 1.0 - dl;
      // Peak Summer: seasonWave = +1 -> seasonChill = 0
      // Deep Winter: seasonWave = -1 -> seasonChill = 1
      const tSum = (1.0 - clamp(0.35 * nightChill, 0, 1)) * 100;
      const tWin = (1.0 - clamp(0.65 + 0.35 * nightChill, 0, 1)) * 100;

      daylight.push([tick, Number((dl * 100).toFixed(1))]);
      herbVis.push([tick, Number(hVis.toFixed(1))]);
      predVis.push([tick, Number(pVis.toFixed(1))]);
      summerTemp.push([tick, Number(tSum.toFixed(1))]);
      winterTemp.push([tick, Number(tWin.toFixed(1))]);
    }

    ch.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 48, right: 18, top: 34, bottom: 28 },
      legend: { top: 4, left: 44, textStyle: { color: "#9fb0c7", fontSize: 11 }, itemWidth: 12, itemHeight: 8 },
      tooltip: baseTooltip((params) => {
        if (!params.length) return "";
        const tick = params[0].value[0];
        const isNight = tick >= dayLen / 2;
        const rows = params.map((p) => {
          const val = p.seriesName.includes("Temp") ? (p.value[1] / 100).toFixed(2) : `${Number(p.value[1]).toFixed(1)}%`;
          return `<div style="display:flex;justify-content:space-between;gap:14px"><span>${p.marker}${p.seriesName}</span><strong class="mono">${val}</strong></div>`;
        });
        return `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1"><strong>Tick ${fmtInt(tick)} / ${fmtInt(dayLen)}</strong> · ${isNight ? "Night" : "Day"}</div>${rows.join("")}`;
      }),
      xAxis: baseAxisStyle({ min: 0, max: dayLen, splitLine: false, formatter: (v) => `${v}t` }),
      yAxis: baseAxisStyle({ min: 0, max: 100, formatter: (v) => `${v}%` }),
      series: [
        {
          name: "Daylight",
          type: "line",
          showSymbol: false,
          data: daylight,
          lineStyle: { color: "#fde047", width: 2.0 },
          itemStyle: { color: "#fde047" },
          areaStyle: { color: "rgba(250, 204, 21, 0.08)" },
          markArea: {
            silent: true,
            label: { show: true, position: "insideTop", color: "#94a3b8", fontSize: 10 },
            data: [[{ xAxis: dayLen / 2, itemStyle: { color: "rgba(99, 102, 241, 0.11)" }, name: "Night (50%)" }, { xAxis: dayLen }]],
          },
        },
        {
          name: "Herbivore Vision (%)",
          type: "line",
          showSymbol: false,
          data: herbVis,
          lineStyle: { color: "#34d399", width: 1.7, type: "dashed" },
          itemStyle: { color: "#34d399" },
        },
        {
          name: "Predator Vision (%)",
          type: "line",
          showSymbol: false,
          data: predVis,
          lineStyle: { color: "#ec4899", width: 1.8, type: "dashed" },
          itemStyle: { color: "#ec4899" },
        },
        {
          name: "Summer Temp (0–1)",
          type: "line",
          showSymbol: false,
          data: summerTemp,
          lineStyle: { color: "#fb923c", width: 1.8 },
          itemStyle: { color: "#fb923c" },
        },
        {
          name: "Winter Temp (0–1)",
          type: "line",
          showSymbol: false,
          data: winterTemp,
          lineStyle: { color: "#38bdf8", width: 2.0 },
          itemStyle: { color: "#38bdf8" },
          markLine: {
            silent: true,
            symbol: "none",
            data: [{ yAxis: 82, lineStyle: { color: "rgba(56, 189, 248, 0.55)", type: "dashed", width: 1 }, label: { formatter: "Cold stress ≤0.82", color: "#7dd3fc", fontSize: 10, position: "insideEndTop" } }],
          },
        },
      ],
    });
  }

  // Exact Go engine tick cost & aging helper for reference organism (size=1.0, metab=0.030, 90 deg/eye FOV, 2 hidden, 12 conns).
  function tickCostAndAging({ speedRatio, cover, ambientCold, clusterWarmth = 0, size = 1.0, metabBase = 0.030, fovFrac = 0.5, hidden = 2, conns = 12 }) {
    const brainBase = (hidden > 0 ? 0.0002 * Math.pow(hidden, 1.20) : 0) + (conns > 0 ? 0.00008 * Math.pow(conns, 1.15) : 0) + 0.00007 * (3 + hidden) * 0.4;
    const brainCost = brainBase * Math.pow(size, -0.75);
    const eyeCost = 0.009 * fovFrac;
    let metab = metabBase * Math.pow(size, 1.35);

    const restFrac = clamp(1.0 - speedRatio, 0, 1);
    const shelterFactor = 0.55 - restFrac * (0.55 - 0.20);
    metab *= 1.0 - cover * (1.0 - shelterFactor);
    const coldStress = clamp((ambientCold - 0.18) / 0.82, 0, 1);
    const sizeHeatLoss = Math.pow(size, -0.80);
    const clusterShield = 1.0 - clamp(clusterWarmth, 0, 0.65);
    const coldExposure = 0.040 * sizeHeatLoss * coldStress * (1.0 - 0.85 * cover) * clusterShield;
    const moveCost = 0.035 * Math.pow(speedRatio, 2.5);
    const cost = metab + coldExposure + brainCost + eyeCost + moveCost;
    return { cost, bioAgePerTick: cost };
  }

  // 2A. Energy Burn & Expected Lifespan vs. Behaviour
  function renderEnergyLifespanChart(rc) {
    const ch = initOrGetChart("ref-chart-energy");
    if (!ch) return;

    const bioBudget = 1900.0;
    const tank = rc.baseMaxEnergy;

    const dayForage = tickCostAndAging({ speedRatio: 0.70, cover: 0, ambientCold: 0.25 });
    const nightShelter = tickCostAndAging({ speedRatio: 0.0, cover: 1, ambientCold: 0.68 });
    const cluster6Warmth = 0.65 * (4.5 / (4.5 + 1.5)); // ~6 close neighbors (~48.8% chill savings)

    const regimes = [
      { label: "Thrifty Rest\n(Low metab, Burrow)", res: tickCostAndAging({ speedRatio: 0.0, cover: 1, ambientCold: 0.5, metabBase: 0.020, fovFrac: 0.35 }) },
      { label: "Summer Rest\n(Cover, 0%)", res: tickCostAndAging({ speedRatio: 0.0, cover: 1, ambientCold: 0.0 }) },
      { label: "Winter Rest\n(Cover, 0%)", res: tickCostAndAging({ speedRatio: 0.0, cover: 1, ambientCold: 1.0 }) },
      {
        label: "Day Forage +\nNight Shelter",
        res: {
          cost: (dayForage.cost + nightShelter.cost) * 0.5,
          bioAgePerTick: (dayForage.bioAgePerTick + nightShelter.bioAgePerTick) * 0.5,
        },
      },
      { label: "Winter Cluster\n(Open, 6 peers)", res: tickCostAndAging({ speedRatio: 0.10, cover: 0, ambientCold: 1.0, clusterWarmth: cluster6Warmth }) },
      { label: "Constant Cruise\n(Open, 70%)", res: tickCostAndAging({ speedRatio: 0.70, cover: 0, ambientCold: 0.25 }) },
      { label: "Full Sprint\n(Open, 100%)", res: tickCostAndAging({ speedRatio: 1.0, cover: 0, ambientCold: 0.25 }) },
    ];

    const labels = regimes.map((r) => r.label);
    const energyPerTick = regimes.map((r) => Number(r.res.cost.toFixed(3)));
    const lifespanK = regimes.map((r) => Number((bioBudget / r.res.bioAgePerTick / 1000).toFixed(1)));

    ch.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 52, right: 56, top: 34, bottom: 42 },
      legend: { top: 4, left: 48, textStyle: { color: "#9fb0c7", fontSize: 11 }, itemWidth: 12, itemHeight: 8 },
      tooltip: baseTooltip((params) => {
        if (!params.length) return "";
        const idx = params[0].dataIndex;
        const r = regimes[idx];
        const lifeTicks = Math.round(bioBudget / r.res.bioAgePerTick);
        const lifeYears = (lifeTicks / rc.seasonCycleTicks).toFixed(2);
        const fastTicks = Math.round(tank / r.res.cost);
        return (
          `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1"><strong>${r.label.replace("\n", " ")}</strong></div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>Energy Burn</span><strong class="mono">${r.res.cost.toFixed(3)} / tick</strong></div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>BioAge Wear</span><strong class="mono">${r.res.bioAgePerTick.toFixed(3)} / tick</strong></div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>Expected Lifespan</span><strong class="mono">${fmtInt(lifeTicks)}t (${lifeYears}y)</strong></div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>Survives Unfed (full tank)</span><strong class="mono">${fmtInt(fastTicks)} ticks</strong></div>`
        );
      }),
      xAxis: {
        type: "category",
        data: labels,
        axisLine: { lineStyle: { color: "#273244" } },
        axisTick: { show: false },
        axisLabel: { color: "#9fb0c7", fontSize: 10, interval: 0 },
      },
      yAxis: [
        baseAxisStyle({ min: 0, formatter: (v) => `${v.toFixed(2)}` }),
        baseAxisStyle({ type: "log", min: 5, max: 500, color: "#34d399", splitLine: false, formatter: (v) => `${v}k t` }),
      ],
      series: [
        {
          name: "Energy / Tick",
          type: "bar",
          data: energyPerTick,
          barMaxWidth: 26,
          itemStyle: { color: "#f59e0b", borderRadius: [3, 3, 0, 0] },
        },
        {
          name: "Expected Lifespan (k ticks)",
          type: "line",
          yAxisIndex: 1,
          data: lifespanK,
          symbolSize: 7,
          lineStyle: { color: "#34d399", width: 2.2 },
          itemStyle: { color: "#34d399" },
        },
      ],
    });
  }

  // 2B. Lifecycle Curve: Nymph Growth -> Adult Prime -> Elder Senescence
  function renderLifecycleChart() {
    const ch = initOrGetChart("ref-chart-lifecycle");
    if (!ch) return;

    // Plot across 0..100% of BioAge. A typical organism matures in the first ~10% of life (e.g. ~200 ticks / meals).
    const sizeSpeed = [];
    const vitality = [];
    const vulnerability = [];
    const metabPenalty = [];

    for (let pct = 0; pct <= 100; pct += 2) {
      const frac = pct / 100;
      // Illustrative maturation ramp over first 10% of biological life (0.45 -> 1.00)
      const maturity = clamp(0.45 + (frac / 0.10) * 0.55, 0.45, 1.0);
      const growthScale = 0.55 + 0.45 * maturity;
      const vit = frac <= 0.70 ? 1.0 : 1.0 - 0.60 * clamp((frac - 0.70) / 0.30, 0, 1);
      const vitScale = 0.40 + 0.60 * vit;
      const perf = growthScale * vitScale * 100;
      const vuln = (1.0 + 0.35 * (1.0 - maturity) + 0.35 * (1.0 - vit)) * 100;
      const metab = (1.0 + 0.35 * (1.0 - vit)) * 100;

      sizeSpeed.push([pct, Number(perf.toFixed(1))]);
      vitality.push([pct, Number((vit * 100).toFixed(1))]);
      vulnerability.push([pct, Number(vuln.toFixed(1))]);
      metabPenalty.push([pct, Number(metab.toFixed(1))]);
    }

    ch.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 48, right: 18, top: 34, bottom: 28 },
      legend: { top: 4, left: 44, textStyle: { color: "#9fb0c7", fontSize: 11 }, itemWidth: 12, itemHeight: 8 },
      tooltip: baseTooltip((params) => {
        if (!params.length) return "";
        const pct = params[0].value[0];
        const stage = pct < 10 ? "Nymph" : pct < 70 ? "Prime Adult" : "Elder Senescence";
        const rows = params.map((p) => `<div style="display:flex;justify-content:space-between;gap:14px"><span>${p.marker}${p.seriesName}</span><strong class="mono">${Number(p.value[1]).toFixed(1)}%</strong></div>`);
        return `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1"><strong>${pct}% BioAge</strong> · ${stage}</div>${rows.join("")}`;
      }),
      xAxis: baseAxisStyle({ min: 0, max: 100, splitLine: false, formatter: (v) => `${v}%` }),
      yAxis: baseAxisStyle({ min: 30, max: 145, formatter: (v) => `${v}%` }),
      series: [
        {
          name: "Speed & Bite Power",
          type: "line",
          showSymbol: false,
          data: sizeSpeed,
          lineStyle: { color: "#34d399", width: 2.2 },
          itemStyle: { color: "#34d399" },
          markArea: {
            silent: true,
            label: { show: true, position: "insideTop", color: "#94a3b8", fontSize: 10 },
            data: [
              [{ xAxis: 0, itemStyle: { color: "rgba(56, 189, 248, 0.08)" }, name: "Nymph" }, { xAxis: 10 }],
              [{ xAxis: 70, itemStyle: { color: "rgba(167, 139, 250, 0.10)" }, name: "Senescence (70–100%)" }, { xAxis: 100 }],
            ],
          },
        },
        {
          name: "Vitality",
          type: "line",
          showSymbol: false,
          data: vitality,
          lineStyle: { color: "#38bdf8", width: 1.7, type: "dashed" },
          itemStyle: { color: "#38bdf8" },
        },
        {
          name: "Damage Vulnerability",
          type: "line",
          showSymbol: false,
          data: vulnerability,
          lineStyle: { color: "#f87171", width: 1.8 },
          itemStyle: { color: "#f87171" },
        },
        {
          name: "Metabolic Upkeep",
          type: "line",
          showSymbol: false,
          data: metabPenalty,
          lineStyle: { color: "#f59e0b", width: 1.7 },
          itemStyle: { color: "#f59e0b" },
        },
      ],
    });
  }

  // 2C. Body Size Allometry (uncapped in engine; plotted 0.50x to 2.00x)
  function renderBodySizeChart() {
    const ch = initOrGetChart("ref-chart-size");
    if (!ch) return;

    const energy = [];
    const metab = [];
    const moveCost = [];
    const bioAge = [];
    const speed = [];
    const turn = [];
    const heatLoss = [];

    for (let s = 0.50; s <= 2.001; s += 0.05) {
      const sv = Number(s.toFixed(3));
      energy.push([sv, Number(Math.pow(sv, 1.30).toFixed(2))]);
      metab.push([sv, Number(Math.pow(sv, 1.35).toFixed(2))]);
      moveCost.push([sv, Number(Math.pow(sv, 1.20).toFixed(2))]);
      bioAge.push([sv, Number(Math.pow(sv, 0.55).toFixed(2))]);
      speed.push([sv, Number(Math.pow(sv, -0.20).toFixed(2))]);
      turn.push([sv, Number(Math.pow(sv, -0.35).toFixed(2))]);
      heatLoss.push([sv, Number(Math.pow(sv, -0.80).toFixed(2))]);
    }

    ch.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 48, right: 18, top: 34, bottom: 28 },
      legend: { top: 4, left: 44, textStyle: { color: "#9fb0c7", fontSize: 11 }, itemWidth: 12, itemHeight: 8 },
      tooltip: baseTooltip((params) => {
        if (!params.length) return "";
        const s = Number(params[0].value[0]).toFixed(2);
        const rows = params.map((p) => `<div style="display:flex;justify-content:space-between;gap:14px"><span>${p.marker}${p.seriesName}</span><strong class="mono">${Number(p.value[1]).toFixed(2)}×</strong></div>`);
        return `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1"><strong>BodySize = ${s}×</strong></div>${rows.join("")}`;
      }),
      xAxis: baseAxisStyle({ min: 0.50, max: 2.00, splitLine: false, formatter: (v) => `${v.toFixed(2)}×` }),
      yAxis: baseAxisStyle({ min: 0.3, max: 2.7, formatter: (v) => `${v.toFixed(1)}×` }),
      series: [
        { name: "Metabolic Cost (s^1.35)", type: "line", showSymbol: false, data: metab, lineStyle: { color: "#f87171", width: 2.0 }, itemStyle: { color: "#f87171" } },
        { name: "Move Cost (s^1.20)", type: "line", showSymbol: false, data: moveCost, lineStyle: { color: "#fb923c", width: 1.8, type: "dashed" }, itemStyle: { color: "#fb923c" } },
        { name: "Energy Capacity (s^1.30)", type: "line", showSymbol: false, data: energy, lineStyle: { color: "#34d399", width: 2.0 }, itemStyle: { color: "#34d399" } },
        { name: "Exposed Cold Loss (s^-0.80)", type: "line", showSymbol: false, data: heatLoss, lineStyle: { color: "#22d3ee", width: 2.0 }, itemStyle: { color: "#22d3ee" } },
        { name: "BioAge Budget (s^0.55)", type: "line", showSymbol: false, data: bioAge, lineStyle: { color: "#38bdf8", width: 1.6, type: "dotted" }, itemStyle: { color: "#38bdf8" } },
        { name: "Top Speed (s^-0.20)", type: "line", showSymbol: false, data: speed, lineStyle: { color: "#facc15", width: 1.6 }, itemStyle: { color: "#facc15" } },
        { name: "Turn Rate (s^-0.35)", type: "line", showSymbol: false, data: turn, lineStyle: { color: "#a78bfa", width: 1.6, type: "dashed" }, itemStyle: { color: "#a78bfa" } },
      ],
    });
  }

  // 2D. Diet Specialization & Bite Damage
  function renderDietChart() {
    const ch = initOrGetChart("ref-chart-diet");
    if (!ch) return;

    const plant = [];
    const corpse = [];
    const meat = [];
    const bite = [];
    const coldSens = [];

    for (let pct = 0; pct <= 100; pct += 2) {
      const w = pct / 100;
      const above = clamp((w - 0.05) / 0.95, 0, 1);
      plant.push([pct, Number((Math.pow(above, 1.15) * 1.00).toFixed(2))]);
      corpse.push([pct, Number((Math.pow(above, 0.75) * 0.95).toFixed(2))]);
      meat.push([pct, Number((Math.pow(above, 0.85) * 1.00).toFixed(2))]);
      bite.push([pct, Number((116.0 * Math.pow(above, 0.82)).toFixed(1))]);
      coldSens.push([pct, Number((0.05 + 0.95 * Math.pow(1 - w, 3.0)).toFixed(2))]);
    }

    ch.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 48, right: 52, top: 34, bottom: 28 },
      legend: { top: 4, left: 44, textStyle: { color: "#9fb0c7", fontSize: 11 }, itemWidth: 12, itemHeight: 8 },
      tooltip: baseTooltip((params) => {
        if (!params.length) return "";
        const pct = params[0].value[0];
        const w = pct / 100;
        const carnUpkeep = (0.04 * Math.pow(w, 1.85)).toFixed(4);
        const rows = params.map((p) => {
          let val = `${Number(p.value[1]).toFixed(2)}×`;
          if (p.seriesName === "Peak Bite Damage") val = `${Number(p.value[1]).toFixed(1)} dmg`;
          if (p.seriesName === "Cold Sensitivity") val = `${Number(p.value[1]).toFixed(2)} (+${carnUpkeep}/t upkeep)`;
          return `<div style="display:flex;justify-content:space-between;gap:14px"><span>${p.marker}${p.seriesName}</span><strong class="mono">${val}</strong></div>`;
        });
        return `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1"><strong>Diet Affinity = ${pct}%</strong> (floor 5%)</div>${rows.join("")}`;
      }),
      xAxis: baseAxisStyle({ min: 0, max: 100, splitLine: false, formatter: (v) => `${v}%` }),
      yAxis: [
        baseAxisStyle({ min: 0, max: 1.6, formatter: (v) => `${v.toFixed(1)}×` }),
        baseAxisStyle({ min: 0, max: 125, color: "#ec4899", splitLine: false, formatter: (v) => `${v} dmg` }),
      ],
      series: [
        { name: "Plant Digestion", type: "line", showSymbol: false, data: plant, lineStyle: { color: "#34d399", width: 2.0 }, itemStyle: { color: "#34d399" } },
        { name: "Corpse Digestion", type: "line", showSymbol: false, data: corpse, lineStyle: { color: "#f59e0b", width: 2.0 }, itemStyle: { color: "#f59e0b" } },
        { name: "Fresh Meat Digestion", type: "line", showSymbol: false, data: meat, lineStyle: { color: "#f472b6", width: 1.8, type: "dashed" }, itemStyle: { color: "#f472b6" } },
        { name: "Cold Sensitivity", type: "line", showSymbol: false, data: coldSens, lineStyle: { color: "#38bdf8", width: 1.6, type: "dotted" }, itemStyle: { color: "#38bdf8" } },
        { name: "Peak Bite Damage", type: "line", yAxisIndex: 1, showSymbol: false, data: bite, lineStyle: { color: "#ec4899", width: 2.2 }, itemStyle: { color: "#ec4899" } },
      ],
    });
  }

  // 2E. Two-Eye Cone Width vs. Monocular/Binocular Range & Energy Cost (0° blind .. 140°/eye)
  function renderVisionChart(rc) {
    const ch = initOrGetChart("ref-chart-vision");
    if (!ch) return;

    const maxDeg = 140;
    const maxRad = (maxDeg * Math.PI) / 180;
    const refRad = Math.PI * 0.5;
    const rawFov = (rad) => {
      if (rad <= 0) return 0;
      return Math.pow(rad / (rad + 0.18), 1.35) * Math.pow(refRad / (rad + 0.14), 0.72);
    };
    const normAtRef = rawFov(refRad);

    const monoRange = [];
    const binoRange = [];
    const eyeCost = [];

    for (let deg = 0; deg <= maxDeg; deg += 2) {
      const rad = (deg * Math.PI) / 180;
      const fovScale = rawFov(rad) / normAtRef;
      const dist = rc.visionRange * fovScale;
      const fovFrac = clamp(rad / Math.PI, 0, 1.0);
      const cost = 0.06 * fovFrac;
      monoRange.push([deg, Number(dist.toFixed(1))]);
      binoRange.push([deg, Number((dist * 1.30).toFixed(1))]);
      eyeCost.push([deg, Number(cost.toFixed(4))]);
    }

    ch.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 48, right: 56, top: 34, bottom: 28 },
      legend: { top: 4, left: 44, textStyle: { color: "#9fb0c7", fontSize: 11 }, itemWidth: 12, itemHeight: 8 },
      tooltip: baseTooltip((params) => {
        if (!params.length) return "";
        const deg = params[0].value[0];
        const dist = Number(params[0].value[1]);
        const bino = params[1] ? Number(params[1].value[1]) : dist * 1.30;
        const cost = params[2] ? Number(params[2].value[1]).toFixed(4) : "—";
        const archetype = deg === 0 ? "Blind (0 eye upkeep)" : deg < 15 ? "Vestigial Eye" : deg < 65 ? "Narrow Predator Cone" : deg > 110 ? "Wide Panoramic Eye" : "Balanced Cone";
        return (
          `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1"><strong>Per-Eye Cone ${deg}°</strong> · ${archetype}</div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>Monocular Range</span><strong class="mono">${dist.toFixed(1)}u (${(dist / rc.visionRange).toFixed(2)}×)</strong></div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>Binocular Overlap (+30%)</span><strong class="mono">${bino.toFixed(1)}u</strong></div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>Eye Upkeep Cost</span><strong class="mono">${cost} / tick</strong></div>`
        );
      }),
      xAxis: baseAxisStyle({ min: 0, max: maxDeg, splitLine: false, formatter: (v) => `${v}°` }),
      yAxis: [
        baseAxisStyle({ min: 0, formatter: (v) => `${v}u` }),
        baseAxisStyle({ min: 0, max: 0.065, color: "#f59e0b", splitLine: false, formatter: (v) => v.toFixed(3) }),
      ],
      series: [
        { name: "Monocular Range", type: "line", showSymbol: false, data: monoRange, lineStyle: { color: "#38bdf8", width: 2.2 }, itemStyle: { color: "#38bdf8" } },
        { name: "Binocular (+30%)", type: "line", showSymbol: false, data: binoRange, lineStyle: { color: "#34d399", width: 1.7, type: "dotted" }, itemStyle: { color: "#34d399" } },
        { name: "Eye Cost / Tick", type: "line", yAxisIndex: 1, showSymbol: false, data: eyeCost, lineStyle: { color: "#f59e0b", width: 1.8, type: "dashed" }, itemStyle: { color: "#f59e0b" } },
      ],
    });
  }

  // 2F. Genome Traits Table
  function renderTraitsTable() {
    const tbody = document.getElementById("ref-traits-tbody");
    if (!tbody || tbody.dataset.populated === "1") return;
    tbody.dataset.populated = "1";

    const traits = [
      ["Metabolism", "0.030", "> 0 (uncapped)", "±8% log-normal", "Pace-of-life engine: higher metabolism boosts speed, bite power, and cold resistance — at higher energy burn and faster BioAge wear."],
      ["BodySize", "0.90 – 1.12", "> 0 (uncapped)", "1.5× rate, ±6% log-normal", "Allometric scaling: larger bodies store more energy, live longer, bite harder, and chill slower — paid for by heavier locomotion burn (s^1.20), mild top-speed/turn drag, and tighter burrow constriction inside cover."],
      ["Armor", "0.02 – 0.14", "0.00 – 1.00", "1.5× rate, σ = 0.06", "Continuous carapace/shell: concave bite mitigation (up to 55%, diminishing returns near 1.0) and minimal cold shielding (5%), paid for by convex birth biomass (+55%), ongoing basal maintenance (+28%), -30% speed, -20% turn rate, and convex move burn (+55%)."],
      ["VisionAngle", "70° – 120° / eye", "0° – 140° / eye", "2.0× rate, σ = 12.6°", "Per-eye diffraction-limited cone width: narrower cones boost range & cut upkeep; 0° evolves blind eyes."],
      ["EyeAngle", "±20° – ±80°", "0° – ±125° outward", "2.0× rate, σ = 12.6°", "Outward aim of each eye: small angles converge for forward binocular stereo (+30% range); wide angles watch flanks/rear with a frontal blind spot."],
      ["ScentProfile", "0.15 – 0.85", "0.00 – 1.00", "2.0× rate, σ = 0.08", "Passive body odor blend across Phero 1 (1−p, teal) and Phero 2 (p, pink): total encodes proximity, ratio encodes lineage identity."],
      ["ColorR / G / B", "0.15 – 0.85 each", "0.00 – 1.00 each", "2.0× rate, σ = 0.08", "Heritable cuticle RGB reflectance evolving independently of diet — enabling crypsis against sunlit seasonal ground, mimicry, or signaling."],
      ["Herbivory / Carrion / Carnivory", "0.72 / 0.15 / 0.13", "Simplex (H+C+P = 1)", "8× rate (15% big jumps)", "Continuous diet weights driving digestion curves and mandible bite power."],
      ["ReproductionThreshold", "175", "> 0 (scales w/ BodySize^1.3)", "±4% log-normal", "Base energy threshold for asexual division."],
      ["MutationRate", "config (0.02)", "10⁻⁴ – 1.0", "0.5× rate, ±15% log-normal", "Self-evolving evolvability gene bounded only by physical DNA copy noise and probability ≤ 1."],
      ["LearningRate", "0.01", "≥ 0 (uncapped)", "σ = 0.005", "Hebbian plasticity gain with smooth homeostatic synaptic damping."],
      ["ForgetRate", "0.001", "0.00 – 1.00", "σ = 0.001", "Per-tick decay pulling live learned weights back toward inherited BaseWeights."],
      ["Neuron Biases", "±0.35", "Unbounded (tanh saturates)", "3× rate, σ = 0.20", "Per-neuron threshold offsets on hidden & output neurons."],
      ["Brain Topology", "26n (23 in + 3 out)", "Uncapped (natural costs)", "Balanced add/prune + dead-hidden pruning", "Synchronous discrete-time RNN naturally bounded by super-linear upkeep, firing cost, and body-size allometry."],
    ];

    tbody.innerHTML = traits
      .map(
        ([name, init, bounds, mut, desc]) =>
          `<tr>` +
          `<td><strong>${name}</strong></td>` +
          `<td class="mono">${init}</td>` +
          `<td class="mono">${bounds}</td>` +
          `<td class="mono muted">${mut}</td>` +
          `<td class="muted">${desc}</td>` +
          `</tr>`
      )
      .join("");
  }

  // 3B-1. Working Memory: 1-Tick Recurrent Trace vs. Pure Feedforward
  function renderRecurrentChart() {
    const ch = initOrGetChart("ref-chart-recurrent");
    if (!ch) return;

    const pulse = [];
    const feedforward = [];
    const recurrent = [];
    let hRec = 0;

    for (let t = 0; t <= 35; t++) {
      const inp = t >= 4 && t <= 6 ? 1.0 : 0.0;
      const hFF = Math.tanh(1.1 * inp);
      hRec = Math.tanh(0.95 * inp + 0.88 * hRec);
      pulse.push([t, inp]);
      feedforward.push([t, Number(hFF.toFixed(3))]);
      recurrent.push([t, Number(hRec.toFixed(3))]);
    }

    ch.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 46, right: 16, top: 34, bottom: 28 },
      legend: { top: 4, left: 42, textStyle: { color: "#9fb0c7", fontSize: 11 }, itemWidth: 12, itemHeight: 8 },
      tooltip: baseTooltip((params) => {
        if (!params.length) return "";
        const t = params[0].value[0];
        const rows = params.map((p) => `<div style="display:flex;justify-content:space-between;gap:14px"><span>${p.marker}${p.seriesName}</span><strong class="mono">${Number(p.value[1]).toFixed(3)}</strong></div>`);
        return `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1"><strong>Tick +${t}</strong></div>${rows.join("")}`;
      }),
      xAxis: baseAxisStyle({ min: 0, max: 35, splitLine: false, formatter: (v) => `+${v}t` }),
      yAxis: baseAxisStyle({ min: 0, max: 1.08, formatter: (v) => v.toFixed(1) }),
      series: [
        { name: "Brief Sighting Pulse", type: "line", step: "middle", showSymbol: false, data: pulse, lineStyle: { color: "#64748b", width: 1.4, type: "dashed" }, itemStyle: { color: "#64748b" }, areaStyle: { color: "rgba(100, 116, 139, 0.14)" } },
        { name: "Feedforward Neuron (no memory)", type: "line", showSymbol: false, data: feedforward, lineStyle: { color: "#94a3b8", width: 1.6 }, itemStyle: { color: "#94a3b8" } },
        { name: "Recurrent Neuron (w_self = 0.88)", type: "line", showSymbol: false, data: recurrent, lineStyle: { color: "#22d3ee", width: 2.3 }, itemStyle: { color: "#22d3ee" }, areaStyle: { color: "rgba(34, 211, 238, 0.12)" } },
      ],
    });
  }

  // 3B-2. Lifetime Hebbian Plasticity vs. Inherited BaseWeight
  function renderPlasticityChart() {
    const ch = initOrGetChart("ref-chart-plasticity");
    if (!ch) return;

    const baseW = 0.60;
    const lr = 0.04;
    const fr = 0.012;
    let w = baseW;
    let trace = 0;
    const liveW = [];
    const baseLine = [];
    const events = [];

    for (let t = 0; t <= 200; t++) {
      let reward = 0;
      let pre = 0.2;
      let post = 0.2;
      if (t >= 14 && t <= 28) {
        pre = 0.85; post = 0.80; // Approaching food
      }
      if (t >= 20 && t <= 35) {
        reward = 0.85; // Eating food (credits both immediate & approach trace)
      } else if (t >= 106 && t <= 116) {
        pre = 0.85; post = 0.75;
      }
      if (t >= 110 && t <= 122) {
        reward = -0.90; // Bite pain penalty
      }
      trace = 0.90 * trace + 0.20 * pre * post;
      const homeo = 1.0 / (1.0 + 0.05 * w * w);
      w = w + lr * reward * trace * homeo - fr * (w - baseW);
      liveW.push([t, Number(w.toFixed(3))]);
      baseLine.push([t, baseW]);
    }
    events.push([{ xAxis: 20, itemStyle: { color: "rgba(52, 211, 153, 0.12)" }, name: "Food Reward (+)" }, { xAxis: 35 }]);
    events.push([{ xAxis: 110, itemStyle: { color: "rgba(248, 113, 113, 0.14)" }, name: "Hazard Penalty (−)" }, { xAxis: 122 }]);

    ch.setOption({
      animation: false,
      backgroundColor: "transparent",
      grid: { left: 46, right: 16, top: 34, bottom: 28 },
      legend: { top: 4, left: 42, textStyle: { color: "#9fb0c7", fontSize: 11 }, itemWidth: 12, itemHeight: 8 },
      tooltip: baseTooltip((params) => {
        if (!params.length) return "";
        const t = params[0].value[0];
        const live = Number(params[0].value[1]);
        const delta = (live - baseW).toFixed(3);
        return (
          `<div style="margin-bottom:4px;border-bottom:1px solid #273244;padding-bottom:3px;color:#cbd5e1"><strong>Tick +${t}</strong></div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>Live Synapse Weight</span><strong class="mono">${live.toFixed(3)}</strong></div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>Inherited BaseWeight</span><strong class="mono">${baseW.toFixed(3)}</strong></div>` +
          `<div style="display:flex;justify-content:space-between;gap:14px"><span>Learned Δ (not inherited)</span><strong class="mono">${Number(delta) >= 0 ? "+" : ""}${delta}</strong></div>`
        );
      }),
      xAxis: baseAxisStyle({ min: 0, max: 200, splitLine: false, formatter: (v) => `+${v}t` }),
      yAxis: baseAxisStyle({ min: 0.25, max: 1.05, formatter: (v) => v.toFixed(2) }),
      series: [
        {
          name: "Live Synapse Weight w(t)",
          type: "line",
          showSymbol: false,
          data: liveW,
          lineStyle: { color: "#facc15", width: 2.3 },
          itemStyle: { color: "#facc15" },
          markArea: {
            silent: true,
            label: { show: true, position: "insideTop", color: "#94a3b8", fontSize: 10 },
            data: events,
          },
        },
        {
          name: "Inherited BaseWeight (Genome)",
          type: "line",
          showSymbol: false,
          data: baseLine,
          lineStyle: { color: "#94a3b8", width: 1.5, type: "dashed" },
          itemStyle: { color: "#94a3b8" },
        },
      ],
    });
  }

  function render(cfg) {
    const rc = resolveConfig(cfg);
    const key = JSON.stringify(rc);
    renderBanner(rc);
    renderTraitsTable();

    if (typeof window.echarts === "undefined") return;
    if (lastRenderedCfgKey === key && Object.keys(refCharts).length > 0) {
      resize();
      return;
    }
    lastRenderedCfgKey = key;

    renderAnnualClimateChart(rc);
    renderDayNightChart(rc);
    renderEnergyLifespanChart(rc);
    renderLifecycleChart();
    renderBodySizeChart();
    renderDietChart();
    renderVisionChart(rc);
    renderRecurrentChart();
    renderPlasticityChart();
    resize();
  }

  function resize() {
    for (const ch of Object.values(refCharts)) {
      if (ch) ch.resize();
    }
  }

  window.addEventListener("resize", resize);
  window.PrimordialReference = { render, resize };
})();
