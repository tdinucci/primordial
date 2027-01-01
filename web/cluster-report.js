(() => {
  const WORLD_COLORS = [
    "#38bdf8", // sky
    "#34d399", // emerald
    "#f59e0b", // amber
    "#ec4899", // pink
    "#a78bfa", // violet
    "#2dd4bf", // teal
    "#fb7185", // rose
    "#facc15", // yellow
  ];

  const NICHE_COLORS = {
    herbivore: "#34d399",
    scavenger: "#f59e0b",
    predator: "#ec4899",
    omnivore: "#a78bfa",
  };

  let state = {
    loaded: false,
    loading: false,
    proxyMode: "auto", // "auto" | "proxy" | "direct"
    nodes: [],         // [{ node_id, environment, addr, baseURL, isSelf, color, peerInfo, snapshot, cluster, runs, detail, error, detailLoading }]
    nicheChartMode: "abs",   // "abs" | "pct"
    traitChartMode: "brain", // "brain" | "combat" | "phys" | "hw"
    timelineMetric: "pop",   // "pop" | "predators" | "herbivores" | "avg_hidden" | "avg_recurrent" | "avg_armor" | "avg_body_size" | "max_gen"
    timelineXAxis: "years",  // "years" | "pct"
    timelineScale: "lin",    // "lin" | "log"
    lineageNiche: "all",
    lineageSort: "hops",     // "hops" | "pop" | "gen" | "hidden"
    autoRefresh: false,
    autoTimer: null,
    lastUpdated: null,
    loadSeq: 0,
  };

  let charts = {
    niches: null,
    traits: null,
    timeline: null,
  };

  function elById(id) {
    return document.getElementById(id);
  }

  function escapeHTML(str) {
    return String(str == null ? "" : str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function fmtInt(n) {
    return Number(n || 0).toLocaleString();
  }

  function fmtYears(ticks, seasonCycle) {
    const cyc = seasonCycle || 32000;
    return (Number(ticks || 0) / cyc).toFixed(1);
  }

  function speciesMap(snap) {
    const out = { herbivore: 0, scavenger: 0, predator: 0, omnivore: 0, births: {}, deaths: {} };
    const list = (snap && snap.stats && snap.stats.species) || [];
    for (const s of list) {
      if (s && s.niche in out) {
        out[s.niche] = s.count || 0;
        out.births[s.niche] = s.total_births || 0;
        out.deaths[s.niche] = s.deaths_by_cause || {};
      }
    }
    return out;
  }

  async function fetchWithTimeout(url, timeoutMs = 10000) {
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), timeoutMs);
    try {
      const res = await fetch(url, { cache: "no-store", signal: ctrl.signal });
      return res;
    } finally {
      clearTimeout(timer);
    }
  }

  async function fetchNodeJSON(node, apiPath, timeoutMs = 10000) {
    if (node.isSelf) {
      const res = await fetchWithTimeout(apiPath, timeoutMs);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      return await res.json();
    }

    const proxyURL = `/api/cluster/proxy?addr=${encodeURIComponent(node.addr)}&path=${encodeURIComponent(apiPath)}`;
    const directURL = `${node.baseURL}${apiPath}`;

    // Prefer same-origin proxy first (zero CORS console noise against remote peers),
    // automatically falling back to direct fetch if proxy endpoint isn't present.
    if (state.proxyMode !== "direct") {
      try {
        const res = await fetchWithTimeout(proxyURL, timeoutMs);
        if (res.ok) {
          state.proxyMode = "proxy";
          return await res.json();
        }
        if (res.status === 404) {
          // Local server might not have /api/cluster/proxy yet; try direct CORS fetch.
          const text = await res.text().catch(() => "");
          if (text.includes("404 page not found")) {
            state.proxyMode = "direct";
          } else {
            throw new Error(`Proxy HTTP ${res.status}: ${text.trim()}`);
          }
        } else {
          throw new Error(`Proxy HTTP ${res.status}`);
        }
      } catch (err) {
        if (state.proxyMode === "proxy") throw err;
        // Fall through to direct fetch when mode is auto/direct.
      }
    }

    const res = await fetchWithTimeout(directURL, timeoutMs);
    if (!res.ok) throw new Error(`Direct HTTP ${res.status}`);
    return await res.json();
  }

  function ensureChart(key, domId) {
    if (typeof window.echarts === "undefined") return null;
    const dom = elById(domId);
    if (!dom) return null;
    if (!charts[key]) {
      charts[key] = window.echarts.init(dom, null, { renderer: "canvas" });
    }
    return charts[key];
  }

  async function load(force = false) {
    if (state.loading && !force) return;
    const seq = ++state.loadSeq;
    state.loading = true;
    setLoadingUI(true);

    try {
      // 1. Discover local node + all live LAN gossip peers
      let localCluster = null;
      try {
        const res = await fetchWithTimeout("/api/cluster", 5000);
        if (res.ok) localCluster = await res.json();
      } catch (_) {}

      const discovered = [];
      const localNodeID = (localCluster && localCluster.node_id) || window.location.hostname || "local";
      const localEnv = (localCluster && localCluster.environment) || "";
      discovered.push({
        node_id: localNodeID,
        environment: localEnv,
        addr: window.location.host,
        baseURL: window.location.origin,
        isSelf: true,
        peerInfo: null,
      });

      const peers = (localCluster && Array.isArray(localCluster.peers) ? localCluster.peers : [])
        .slice()
        .sort((a, b) => String(a.node_id || a.addr).localeCompare(String(b.node_id || b.addr)));

      const seenAddrs = new Set([window.location.host]);
      for (const p of peers) {
        if (!p || !p.addr || seenAddrs.has(p.addr)) continue;
        seenAddrs.add(p.addr);
        discovered.push({
          node_id: p.node_id || p.addr,
          environment: p.environment || "",
          addr: p.addr,
          baseURL: `http://${p.addr}`,
          isSelf: false,
          peerInfo: p,
        });
      }

      // Preserve prior detail data during refresh to avoid flicker
      const prevByAddr = new Map(state.nodes.map((n) => [n.addr, n]));
      state.nodes = discovered.map((d, idx) => {
        const prev = prevByAddr.get(d.addr);
        return {
          ...d,
          color: WORLD_COLORS[idx % WORLD_COLORS.length],
          snapshot: prev ? prev.snapshot : null,
          cluster: d.isSelf ? localCluster : (prev ? prev.cluster : null),
          runs: prev ? prev.runs : null,
          detail: prev ? prev.detail : null,
          error: null,
          detailLoading: true,
        };
      });

      // Stage 1: Fetch live snapshot + cluster + runs list in parallel across all discovered nodes
      await Promise.all(
        state.nodes.map(async (node) => {
          const [snapRes, clRes, runsRes] = await Promise.allSettled([
            fetchNodeJSON(node, "/api/snapshot", 8000),
            node.isSelf && localCluster ? Promise.resolve(localCluster) : fetchNodeJSON(node, "/api/cluster", 6000),
            fetchNodeJSON(node, "/api/runs", 8000),
          ]);
          if (seq !== state.loadSeq) return;

          if (snapRes.status === "fulfilled") {
            node.snapshot = snapRes.value;
            if (node.snapshot.node_id) node.node_id = node.snapshot.node_id;
            const exp = node.snapshot.experiment_id || (node.snapshot.config && node.snapshot.config.experiment_id);
            if (exp) node.environment = exp;
          } else {
            node.error = snapRes.reason ? String(snapRes.reason.message || snapRes.reason) : "unreachable";
          }

          if (clRes.status === "fulfilled") {
            node.cluster = clRes.value;
          }
          if (runsRes.status === "fulfilled") {
            node.runs = (runsRes.value && runsRes.value.runs) || [];
          }
        })
      );

      if (seq !== state.loadSeq) return;
      state.loaded = true;
      state.lastUpdated = new Date();
      renderAll();

      // Stage 2: Fetch downsampled telemetry + events for each world's active/latest run
      await Promise.all(
        state.nodes.map(async (node) => {
          const runs = node.runs || [];
          const active = runs.find((r) => r.status === "running") || runs[0];
          if (!active || !active.id) {
            node.detailLoading = false;
            return;
          }
          try {
            const detail = await fetchNodeJSON(
              node,
              `/api/runs/detail?id=${encodeURIComponent(active.id)}&max_points=450`,
              14000
            );
            if (seq !== state.loadSeq) return;
            node.detail = detail;
          } catch (_) {
            // Keep live snapshot data even if run detail is slow/unavailable
          } finally {
            node.detailLoading = false;
          }
        })
      );

      if (seq !== state.loadSeq) return;
      renderAll();
    } finally {
      if (seq === state.loadSeq) {
        state.loading = false;
        setLoadingUI(false);
      }
    }
  }

  function setLoadingUI(isLoading) {
    const statusEl = elById("cluster-sync-status");
    if (!statusEl) return;
    if (isLoading) {
      statusEl.textContent = "Discovering & syncing worlds…";
    } else if (state.lastUpdated) {
      const online = state.nodes.filter((n) => n.snapshot).length;
      const modeLabel = state.proxyMode === "proxy" ? "via cluster proxy" : state.proxyMode === "direct" ? "direct CORS" : "local";
      statusEl.textContent = `${online}/${state.nodes.length} worlds live (${modeLabel}) · updated ${state.lastUpdated.toLocaleTimeString()}`;
    }
  }

  function renderAll() {
    renderCORSNotice();
    renderSummaryCards();
    renderWorldsTable();
    renderNicheChart();
    renderTraitsChart();
    renderTimelineChart();
    renderMigrationMatrix();
    renderMigrationFeed();
    renderDynastiesAndLineages();
    setLoadingUI(state.loading);
  }

  function renderCORSNotice() {
    const banner = elById("cluster-cors-banner");
    if (!banner) return;
    const blockedPeers = state.nodes.filter((n) => !n.isSelf && !n.snapshot && n.error);
    if (blockedPeers.length === 0) {
      banner.classList.add("hidden");
      banner.innerHTML = "";
      return;
    }
    const names = blockedPeers.map((n) => `<code>${escapeHTML(n.node_id)}</code>`).join(", ");
    banner.classList.remove("hidden");
    banner.innerHTML = `
      <strong>Partial peer access:</strong> Discovered ${names} via LAN gossip, but could not fetch their detailed APIs
      (<code>${escapeHTML(blockedPeers[0].error)}</code>). Gossip metrics (pop, tick, hardship) and direct links are still shown below.
      Update this observer to enable <code>/api/cluster/proxy</code> and CORS so it can pull full peer details without restarting remote peers.
    `;
  }

  function renderSummaryCards() {
    const container = elById("cluster-summary-cards");
    if (!container) return;

    const nodes = state.nodes;
    const online = nodes.filter((n) => n.snapshot);
    let totalPop = 0;
    let totalH = 0, totalS = 0, totalP = 0, totalO = 0;
    let totalFood = 0, totalCorpses = 0;
    let maxGen = 0, maxGenNode = "—";
    let maxHid = 0, maxHidNode = "—";
    let totalLineages = 0, totalMigrantLin = 0;
    let totalSent = 0, totalRecv = 0;
    let totalTPS = 0;
    let temps = [];
    let cpus = [];
    let maxHops = 0, maxHopsLabel = "—";

    for (const n of nodes) {
      if (n.snapshot && n.snapshot.stats) {
        const st = n.snapshot.stats;
        const sp = speciesMap(n.snapshot);
        totalPop += st.population || 0;
        totalH += sp.herbivore;
        totalS += sp.scavenger;
        totalP += sp.predator;
        totalO += sp.omnivore;
        totalFood += st.food_count || 0;
        totalCorpses += st.corpse_count || 0;
        totalLineages += st.distinct_lineages || 0;
        totalMigrantLin += st.migrant_lineages || 0;
        if ((st.max_generation || 0) > maxGen) {
          maxGen = st.max_generation;
          maxGenNode = n.node_id;
        }
        if ((st.avg_hidden_neurons || 0) > maxHid) {
          maxHid = st.avg_hidden_neurons;
          maxHidNode = n.node_id;
        }
        for (const l of (st.top_lineages || [])) {
          const hops = Array.isArray(l.migration_path) ? l.migration_path.length : 0;
          if (hops > maxHops) {
            maxHops = hops;
            maxHopsLabel = `${n.node_id} L#${l.lineage_id} (${l.niche})`;
          }
        }
        totalTPS += n.snapshot.actual_tps || 0;
        if (n.snapshot.cpu_temp_c > 0) temps.push({ node: n.node_id, temp: n.snapshot.cpu_temp_c });
        if (n.snapshot.cpu_pct > 0) cpus.push(n.snapshot.cpu_pct);
      } else if (n.peerInfo) {
        totalPop += n.peerInfo.pop || 0;
      }
      if (n.cluster) {
        totalSent += n.cluster.total_sent || 0;
        totalRecv += n.cluster.total_received || 0;
      }
    }

    const avgCPU = cpus.length > 0 ? (cpus.reduce((a, b) => a + b, 0) / cpus.length).toFixed(0) : "—";
    let tempRange = "—";
    if (temps.length > 0) {
      temps.sort((a, b) => a.temp - b.temp);
      const lo = temps[0];
      const hi = temps[temps.length - 1];
      tempRange = `${lo.temp.toFixed(0)}–${hi.temp.toFixed(0)}°C (${hi.node} peak)`;
    }

    const envList = nodes.map((n) => n.environment || n.node_id).slice(0, 5).join(" · ");
    const migShare = totalLineages > 0 ? Math.round((totalMigrantLin / totalLineages) * 100) : 0;

    container.innerHTML = `
      <div class="summary-card">
        <span class="k">Discovered Worlds</span>
        <span class="big mono">${online.length} / ${nodes.length} online</span>
        <span class="sub">${escapeHTML(envList || "Local node only")}</span>
      </div>
      <div class="summary-card">
        <span class="k">Cluster Population</span>
        <span class="big mono">${fmtInt(totalPop)}</span>
        <div class="niche-mini-list">
          <span class="niche-pill herbivore">H ${fmtInt(totalH)}</span>
          <span class="niche-pill predator">P ${fmtInt(totalP)}</span>
          ${totalS > 0 ? `<span class="niche-pill scavenger">S ${fmtInt(totalS)}</span>` : ""}
          ${totalO > 0 ? `<span class="niche-pill omnivore">O ${fmtInt(totalO)}</span>` : ""}
        </div>
        <span class="sub mono">${fmtInt(totalFood)} plants · ${fmtInt(totalCorpses)} corpses</span>
      </div>
      <div class="summary-card">
        <span class="k">Evolutionary Frontier</span>
        <span class="big mono">Gen ${fmtInt(maxGen)}</span>
        <span class="sub">Lead: <strong>${escapeHTML(maxGenNode)}</strong> · Deepest brains: <strong>${maxHid.toFixed(1)}h</strong> (${escapeHTML(maxHidNode)})</span>
      </div>
      <div class="summary-card">
        <span class="k">Cross-World Gene Flow</span>
        <span class="big mono">↑${fmtInt(totalSent)} / ↓${fmtInt(totalRecv)}</span>
        <span class="sub">${totalMigrantLin}/${totalLineages} migrant clades (${migShare}%) · Longest: <strong>${maxHops > 0 ? `${maxHops} hops` : "—"}</strong>${maxHops > 0 ? ` (${escapeHTML(maxHopsLabel)})` : ""}</span>
      </div>
      <div class="summary-card">
        <span class="k">Fleet Compute &amp; Thermals</span>
        <span class="big mono">${totalTPS.toFixed(0)} TPS</span>
        <span class="sub">Avg CPU ${avgCPU}% · Temp ${escapeHTML(tempRange)}</span>
      </div>
    `;
  }

  function renderWorldsTable() {
    const tbody = elById("cluster-worlds-tbody");
    if (!tbody) return;
    tbody.innerHTML = "";

    for (const n of state.nodes) {
      const tr = document.createElement("tr");
      const snap = n.snapshot;
      const st = snap && snap.stats;
      const cl = n.cluster;
      const detail = n.detail;
      const sp = speciesMap(snap);

      const dotStyle = `background:${n.color}`;
      const selfTag = n.isSelf ? ` <span class="badge mono">local</span>` : "";
      const liveHref = n.isSelf ? "/" : `${n.baseURL}/`;
      const reportHref = n.isSelf ? "/report.html" : `${n.baseURL}/report.html`;

      const worldCell = `
        <div class="cluster-world-cell">
          <div class="cluster-world-title">
            <span class="cluster-peer-dot" style="${dotStyle}"></span>
            <strong>${escapeHTML(n.node_id)}</strong>${selfTag}
          </div>
          <div class="cluster-world-sub">
            <span class="mono muted">${escapeHTML(n.environment || "—")}</span>
            <span class="cluster-world-links">
              <a href="${escapeHTML(liveHref)}" target="_blank" rel="noopener">Live ↗</a>
              <a href="${escapeHTML(reportHref)}" class="cluster-open-report" data-device-id="${escapeHTML(n.node_id)}" title="Open full Run Report for ${escapeHTML(n.node_id)} in this tab">Report</a>
            </span>
          </div>
        </div>
      `;

      if (!snap || !st) {
        // Fallback row using gossip PeerInfo only
        const p = n.peerInfo || {};
        const years = fmtYears(p.tick || 0, 32000);
        tr.innerHTML = `
          <td>${worldCell}</td>
          <td class="mono">${years}y<div class="muted" style="font-size:0.72rem">${fmtInt(p.tick || 0)}t</div></td>
          <td class="mono"><strong>${fmtInt(p.pop || 0)}</strong> <span class="muted">(gossip)</span></td>
          <td class="muted" colspan="4">${escapeHTML(n.error || "Loading…")}</td>
          <td class="mono">${((p.hardship || 0) * 100).toFixed(0)}%</td>
          <td class="muted">—</td>
        `;
        tbody.appendChild(tr);
        continue;
      }

      const seasonCycle = (snap.config && snap.config.world && snap.config.world.season_cycle_ticks) || 32000;
      const years = fmtYears(snap.tick, seasonCycle);
      const dayIcon = snap.is_night ? "🌙" : "☀";

      // Population stacked bar
      const pop = Math.max(0, st.population || 0);
      const pH = pop > 0 ? (sp.herbivore / pop) * 100 : 0;
      const pP = pop > 0 ? (sp.predator / pop) * 100 : 0;
      const pS = pop > 0 ? (sp.scavenger / pop) * 100 : 0;
      const pO = pop > 0 ? (sp.omnivore / pop) * 100 : 0;
      const popBar = `
        <div class="cluster-pop-bar" title="H:${sp.herbivore} P:${sp.predator} S:${sp.scavenger} O:${sp.omnivore}">
          <span style="width:${pH.toFixed(1)}%;background:${NICHE_COLORS.herbivore}"></span>
          <span style="width:${pP.toFixed(1)}%;background:${NICHE_COLORS.predator}"></span>
          <span style="width:${pS.toFixed(1)}%;background:${NICHE_COLORS.scavenger}"></span>
          <span style="width:${pO.toFixed(1)}%;background:${NICHE_COLORS.omnivore}"></span>
        </div>
      `;

      // Run history highlights (from detail if loaded, otherwise snapshot cumulative stats)
      const totalBirths = st.total_births || 0;
      const predDeaths = (st.deaths_by_cause && st.deaths_by_cause.predation) || 0;
      const totalDeaths = st.total_deaths || 0;
      const predShare = totalDeaths > 0 ? Math.round((predDeaths / totalDeaths) * 100) : 0;
      let peakPredStr = "";
      if (detail && detail.analysis && Array.isArray(detail.analysis.niches)) {
        const pn = detail.analysis.niches.find((x) => x.niche === "predator");
        if (pn && pn.peak_count > 0) {
          peakPredStr = ` · peak P ${fmtInt(pn.peak_count)}`;
        }
      }

      // Traits summary (from last telemetry row if available, else weighted from species)
      const lastTel = detail && detail.telemetry && detail.telemetry.length > 0
        ? detail.telemetry[detail.telemetry.length - 1]
        : null;
      const avgArmor = lastTel ? lastTel.avg_armor : weightedSpeciesAvg(st.species, "avg_armor");
      const avgSize = lastTel ? lastTel.avg_body_size : weightedSpeciesAvg(st.species, "avg_body_size");
      const avgJaw = lastTel ? lastTel.avg_jaw_power : null;
      const avgSpeed = lastTel ? lastTel.avg_speed : null;

      // Brains
      const avgHid = st.avg_hidden_neurons || 0;
      const avgConns = st.avg_connections || 0;
      const avgRec = st.avg_recurrent || 0;

      // Hardship + Migration
      const hObj = (cl && cl.hardship) || {};
      const hardship = hObj.hardship || 0;
      const hunger = hObj.hunger || 0;
      const scarcity = hObj.scarcity || 0;
      const chill = hObj.chill || 0;
      const sent = (cl && cl.total_sent) || 0;
      const recv = (cl && cl.total_received) || 0;
      const hColor = hardship >= 0.65 ? "#f87171" : hardship >= 0.4 ? "#f59e0b" : "#34d399";
      const stressTip = `Hardship ${(hardship * 100).toFixed(0)}% = 45% Hunger (${(hunger * 100).toFixed(0)}%) + 35% Scarcity (${(scarcity * 100).toFixed(0)}%) + 20% Chill (${(chill * 100).toFixed(0)}%)\nHigher stress increases emigration rate (up to 3×).\nMigration flow: ↑${fmtInt(sent)} emigrated / ↓${fmtInt(recv)} immigrated`;

      // Hardware / Auto-TPS
      const atps = (snap.actual_tps || 0).toFixed(1);
      const ttps = snap.target_tps || 0;
      const autoBadge = snap.auto_tps ? `<span class="cluster-auto-tag">Auto</span>` : "";
      const cpuStr = `${(snap.cpu_pct || 0).toFixed(0)}%`;
      const tempStr = snap.cpu_temp_c > 0 ? `${snap.cpu_temp_c.toFixed(0)}°C` : "—";
      const tempClass = snap.cpu_temp_c >= 65 ? "hot" : snap.cpu_temp_c >= 55 ? "warm" : "cool";

      tr.innerHTML = `
        <td>${worldCell}</td>
        <td class="mono">
          <strong>${years}y</strong> <span class="muted">${dayIcon} ${escapeHTML(snap.season || "")}</span>
          <div class="muted" style="font-size:0.72rem">${fmtInt(snap.tick)}t · Day ${fmtInt(snap.day)}</div>
        </td>
        <td class="mono">
          <div><strong>${fmtInt(pop)}</strong> <span class="muted">(H ${sp.herbivore} · P ${sp.predator}${sp.scavenger ? ` · S ${sp.scavenger}` : ""}${sp.omnivore ? ` · O ${sp.omnivore}` : ""})</span></div>
          ${popBar}
        </td>
        <td class="mono">
          <div><strong>${fmtInt(totalBirths)}</strong> births</div>
          <div class="muted" style="font-size:0.72rem">${predShare}% pred kills${escapeHTML(peakPredStr)}</div>
        </td>
        <td class="mono">
          <div>Arm <strong>${Math.round((avgArmor || 0) * 100)}%</strong> · Sz <strong>${(avgSize || 0).toFixed(2)}×</strong></div>
          <div class="muted" style="font-size:0.72rem">${avgJaw != null ? `Jaw ${Math.round(avgJaw * 100)}%` : ""}${avgSpeed != null ? ` · Spd ${avgSpeed.toFixed(2)}` : ""}</div>
        </td>
        <td class="mono">
          <div><strong>${avgHid.toFixed(1)}h</strong> · ${avgConns.toFixed(0)} syn · <strong>${avgRec.toFixed(1)}↻</strong></div>
          <div class="muted" style="font-size:0.72rem">Gen ${fmtInt(st.max_generation)} · ${st.distinct_lineages || 0} lin (${st.migrant_lineages || 0} mig)</div>
        </td>
        <td class="mono" title="${escapeHTML(stressTip)}">
          <div class="cluster-hardship-row">
            <div class="cluster-hardship-bar"><span style="width:${Math.min(100, hardship * 100).toFixed(0)}%;background:${hColor}"></span></div>
            <span>${(hardship * 100).toFixed(0)}%</span>
          </div>
          <div class="muted" style="font-size:0.72rem">↑${fmtInt(sent)} / ↓${fmtInt(recv)}</div>
        </td>
        <td class="mono">
          <div><strong>${atps}</strong>/${ttps} ${autoBadge}</div>
          <div class="muted" style="font-size:0.72rem">CPU ${cpuStr} · <span class="cluster-temp ${tempClass}">${tempStr}</span></div>
        </td>
      `;
      tbody.appendChild(tr);
    }
  }

  function weightedSpeciesAvg(speciesList, field) {
    if (!Array.isArray(speciesList)) return 0;
    let sum = 0, w = 0;
    for (const s of speciesList) {
      if ((s.count || 0) > 0 && typeof s[field] === "number") {
        sum += s[field] * s.count;
        w += s.count;
      }
    }
    return w > 0 ? sum / w : 0;
  }

  function renderNicheChart() {
    const ch = ensureChart("niches", "cluster-chart-niches");
    if (!ch) return;

    const nodes = state.nodes.filter((n) => n.snapshot && n.snapshot.stats);
    const labels = nodes.map((n) => `${n.node_id}\n(${n.environment || "?"})`);
    const isPct = state.nicheChartMode === "pct";

    const seriesFor = (niche, name) => ({
      name,
      type: "bar",
      stack: "pop",
      barMaxWidth: 44,
      itemStyle: { color: NICHE_COLORS[niche] },
      data: nodes.map((n) => {
        const sp = speciesMap(n.snapshot);
        const val = sp[niche] || 0;
        if (!isPct) return val;
        const tot = Math.max(1, n.snapshot.stats.population || 0);
        return Number(((val / tot) * 100).toFixed(1));
      }),
    });

    ch.setOption({
      backgroundColor: "transparent",
      tooltip: {
        trigger: "axis",
        axisPointer: { type: "shadow" },
        backgroundColor: "#111827",
        borderColor: "#334155",
        textStyle: { color: "#e2e8f0", fontSize: 12 },
        valueFormatter: (v) => isPct ? `${v}%` : fmtInt(v),
      },
      legend: {
        top: 0,
        textStyle: { color: "#94a3b8", fontSize: 11 },
      },
      grid: { left: 48, right: 16, top: 34, bottom: 44 },
      xAxis: {
        type: "category",
        data: labels,
        axisLabel: { color: "#cbd5e1", fontSize: 11, lineHeight: 14 },
        axisLine: { lineStyle: { color: "#334155" } },
      },
      yAxis: {
        type: "value",
        max: isPct ? 100 : undefined,
        axisLabel: {
          color: "#94a3b8",
          fontSize: 11,
          formatter: (v) => isPct ? `${v}%` : v,
        },
        splitLine: { lineStyle: { color: "rgba(51,65,85,0.4)" } },
      },
      series: [
        seriesFor("herbivore", "Herbivore"),
        seriesFor("predator", "Predator"),
        seriesFor("scavenger", "Scavenger"),
        seriesFor("omnivore", "Omnivore"),
      ],
    }, true);
  }

  function renderTraitsChart() {
    const ch = ensureChart("traits", "cluster-chart-traits");
    if (!ch) return;

    const nodes = state.nodes.filter((n) => n.snapshot && n.snapshot.stats);
    const labels = nodes.map((n) => n.node_id);

    const lastTel = (n) => (n.detail && n.detail.telemetry && n.detail.telemetry.length > 0)
      ? n.detail.telemetry[n.detail.telemetry.length - 1]
      : null;

    let series = [];
    let yLeftName = "";
    let yRightName = "";

    if (state.traitChartMode === "brain") {
      yLeftName = "Neurons / Loops";
      yRightName = "Synapses";
      series = [
        {
          name: "Avg Hidden",
          type: "bar",
          barMaxWidth: 26,
          itemStyle: { color: "#38bdf8" },
          data: nodes.map((n) => Number((n.snapshot.stats.avg_hidden_neurons || 0).toFixed(2))),
        },
        {
          name: "Avg Recurrent",
          type: "bar",
          barMaxWidth: 26,
          itemStyle: { color: "#a78bfa" },
          data: nodes.map((n) => Number((n.snapshot.stats.avg_recurrent || 0).toFixed(2))),
        },
        {
          name: "Avg Synapses",
          type: "line",
          yAxisIndex: 1,
          symbolSize: 8,
          itemStyle: { color: "#34d399" },
          lineStyle: { width: 2 },
          data: nodes.map((n) => Number((n.snapshot.stats.avg_connections || 0).toFixed(1))),
        },
      ];
    } else if (state.traitChartMode === "combat") {
      yLeftName = "Trait %";
      yRightName = "";
      series = [
        {
          name: "Avg Armor %",
          type: "bar",
          barMaxWidth: 24,
          itemStyle: { color: "#94a3b8" },
          data: nodes.map((n) => {
            const t = lastTel(n);
            const v = t ? t.avg_armor : weightedSpeciesAvg(n.snapshot.stats.species, "avg_armor");
            return Number(((v || 0) * 100).toFixed(1));
          }),
        },
        {
          name: "Avg Jaw Power %",
          type: "bar",
          barMaxWidth: 24,
          itemStyle: { color: "#ec4899" },
          data: nodes.map((n) => {
            const t = lastTel(n);
            return Number((((t && t.avg_jaw_power) || 0) * 100).toFixed(1));
          }),
        },
        {
          name: "Avg Insulation %",
          type: "bar",
          barMaxWidth: 24,
          itemStyle: { color: "#38bdf8" },
          data: nodes.map((n) => {
            const t = lastTel(n);
            return Number((((t && t.avg_insulation) || 0) * 100).toFixed(1));
          }),
        },
      ];
    } else if (state.traitChartMode === "phys") {
      yLeftName = "Size (×) / Speed";
      yRightName = "Vision (°)";
      series = [
        {
          name: "Avg Body Size ×",
          type: "bar",
          barMaxWidth: 24,
          itemStyle: { color: "#34d399" },
          data: nodes.map((n) => {
            const t = lastTel(n);
            const v = t ? t.avg_body_size : weightedSpeciesAvg(n.snapshot.stats.species, "avg_body_size");
            return Number((v || 0).toFixed(2));
          }),
        },
        {
          name: "Avg Speed u/t",
          type: "bar",
          barMaxWidth: 24,
          itemStyle: { color: "#c084fc" },
          data: nodes.map((n) => {
            const t = lastTel(n);
            return Number(((t && t.avg_speed) || 0).toFixed(2));
          }),
        },
        {
          name: "Avg Vision °",
          type: "line",
          yAxisIndex: 1,
          symbolSize: 8,
          itemStyle: { color: "#f59e0b" },
          lineStyle: { width: 2 },
          data: nodes.map((n) => {
            const t = lastTel(n);
            const v = t ? t.avg_vision_deg : weightedSpeciesAvg(n.snapshot.stats.species, "avg_vision_deg");
            return Number((v || 0).toFixed(1));
          }),
        },
      ];
    } else {
      yLeftName = "TPS";
      yRightName = "CPU % / Temp °C";
      series = [
        {
          name: "Actual TPS",
          type: "bar",
          barMaxWidth: 26,
          itemStyle: { color: "#34d399" },
          data: nodes.map((n) => Number((n.snapshot.actual_tps || 0).toFixed(1))),
        },
        {
          name: "CPU %",
          type: "line",
          yAxisIndex: 1,
          symbolSize: 8,
          itemStyle: { color: "#38bdf8" },
          lineStyle: { width: 2 },
          data: nodes.map((n) => Number((n.snapshot.cpu_pct || 0).toFixed(1))),
        },
        {
          name: "Temp °C",
          type: "line",
          yAxisIndex: 1,
          symbolSize: 8,
          itemStyle: { color: "#fb923c" },
          lineStyle: { width: 2, type: "dashed" },
          data: nodes.map((n) => Number((n.snapshot.cpu_temp_c || 0).toFixed(1))),
        },
      ];
    }

    const yAxes = [
      {
        type: "value",
        name: yLeftName,
        nameTextStyle: { color: "#94a3b8", fontSize: 10 },
        axisLabel: { color: "#94a3b8", fontSize: 11 },
        splitLine: { lineStyle: { color: "rgba(51,65,85,0.4)" } },
      },
    ];
    if (yRightName) {
      yAxes.push({
        type: "value",
        name: yRightName,
        nameTextStyle: { color: "#94a3b8", fontSize: 10 },
        axisLabel: { color: "#94a3b8", fontSize: 11 },
        splitLine: { show: false },
      });
    }

    ch.setOption({
      backgroundColor: "transparent",
      tooltip: {
        trigger: "axis",
        axisPointer: { type: "shadow" },
        backgroundColor: "#111827",
        borderColor: "#334155",
        textStyle: { color: "#e2e8f0", fontSize: 12 },
      },
      legend: { top: 0, textStyle: { color: "#94a3b8", fontSize: 11 } },
      grid: { left: 48, right: yRightName ? 48 : 16, top: 34, bottom: 32 },
      xAxis: {
        type: "category",
        data: labels,
        axisLabel: { color: "#cbd5e1", fontSize: 11 },
        axisLine: { lineStyle: { color: "#334155" } },
      },
      yAxis: yAxes,
      series,
    }, true);
  }

  function renderTimelineChart() {
    const ch = ensureChart("timeline", "cluster-chart-timeline");
    const statusEl = elById("cluster-timeline-status");
    if (!ch) return;

    const pending = state.nodes.filter((n) => n.detailLoading).length;
    const withTel = state.nodes.filter((n) => n.detail && Array.isArray(n.detail.telemetry) && n.detail.telemetry.length > 1);
    if (statusEl) {
      statusEl.textContent = pending > 0
        ? `Loading run histories (${withTel.length}/${state.nodes.length})…`
        : `${withTel.length} world timelines loaded · drag slider below to zoom`;
    }

    const metricCfg = {
      pop: { label: "Population", fn: (r) => r.pop || 0 },
      predators: { label: "Predators", fn: (r) => r.predators || 0 },
      herbivores: { label: "Herbivores", fn: (r) => r.herbivores || 0 },
      avg_hidden: { label: "Avg Hidden Neurons", fn: (r) => Number((r.avg_hidden || 0).toFixed(2)) },
      avg_recurrent: { label: "Avg Recurrent Loops", fn: (r) => Number((r.avg_recurrent || 0).toFixed(2)) },
      avg_armor: { label: "Avg Armor %", fn: (r) => Number(((r.avg_armor || 0) * 100).toFixed(1)) },
      avg_body_size: { label: "Avg Body Size ×", fn: (r) => Number((r.avg_body_size || 0).toFixed(2)) },
      max_gen: { label: "Max Generation", fn: (r) => r.max_gen || 0 },
    }[state.timelineMetric] || { label: "Population", fn: (r) => r.pop || 0 };

    const isPctX = state.timelineXAxis === "pct";
    const isLog = state.timelineScale === "log";

    const series = withTel.map((n) => {
      const rows = n.detail.telemetry;
      const seasonCycle = (n.detail.meta && n.detail.meta.config && n.detail.meta.config.world && n.detail.meta.config.world.season_cycle_ticks) || 32000;
      const maxTick = Math.max(1, rows[rows.length - 1].tick || 1);
      const pts = rows.map((r) => {
        const x = isPctX
          ? Number(((r.tick / maxTick) * 100).toFixed(2))
          : Number((r.tick / seasonCycle).toFixed(2));
        let y = metricCfg.fn(r);
        if (isLog && y <= 0) y = null;
        return [x, y];
      });
      return {
        name: `${n.node_id} (${n.environment || "?"})`,
        type: "line",
        showSymbol: false,
        smooth: 0.15,
        lineStyle: { width: 2, color: n.color },
        itemStyle: { color: n.color },
        data: pts,
      };
    });

    ch.setOption({
      backgroundColor: "transparent",
      tooltip: {
        trigger: "axis",
        backgroundColor: "#111827",
        borderColor: "#334155",
        textStyle: { color: "#e2e8f0", fontSize: 12 },
        axisPointer: { type: "cross", lineStyle: { color: "#475569" } },
      },
      legend: {
        top: 0,
        textStyle: { color: "#cbd5e1", fontSize: 11 },
      },
      grid: { left: 54, right: 20, top: 36, bottom: 56 },
      dataZoom: [
        { type: "inside", xAxisIndex: 0 },
        {
          type: "slider",
          xAxisIndex: 0,
          height: 20,
          bottom: 8,
          borderColor: "#334155",
          fillerColor: "rgba(56, 189, 248, 0.18)",
          textStyle: { color: "#94a3b8", fontSize: 10 },
        },
      ],
      xAxis: {
        type: "value",
        name: isPctX ? "Run Progress (%)" : "Simulated Years",
        nameLocation: "middle",
        nameGap: 22,
        nameTextStyle: { color: "#94a3b8", fontSize: 11 },
        max: isPctX ? 100 : undefined,
        axisLabel: {
          color: "#94a3b8",
          fontSize: 11,
          formatter: (v) => isPctX ? `${v}%` : `${v}y`,
        },
        splitLine: { lineStyle: { color: "rgba(51,65,85,0.35)" } },
      },
      yAxis: {
        type: isLog ? "log" : "value",
        name: metricCfg.label,
        nameTextStyle: { color: "#94a3b8", fontSize: 11 },
        axisLabel: { color: "#94a3b8", fontSize: 11 },
        splitLine: { lineStyle: { color: "rgba(51,65,85,0.4)" } },
      },
      series,
    }, true);
  }

  function renderMigrationMatrix() {
    const wrap = elById("cluster-mig-matrix");
    if (!wrap) return;

    // Aggregate from->to counts from each world's active run migration_out events (authoritative),
    // falling back to live recent_events if detail hasn't loaded yet.
    const counts = new Map(); // "src->dst" => count
    const deviceSet = new Set(state.nodes.map((n) => n.node_id));
    let usingFullHistory = false;

    for (const n of state.nodes) {
      const events = n.detail && Array.isArray(n.detail.events) ? n.detail.events : null;
      if (events) {
        usingFullHistory = true;
        for (const ev of events) {
          if (ev.type === "migration_out" && ev.details) {
            const dst = ev.details.target_device || ev.details.to_device;
            const cnt = Number(ev.details.sent || ev.details.removed || 0);
            if (dst && cnt > 0) {
              deviceSet.add(dst);
              const k = `${n.node_id}→${dst}`;
              counts.set(k, (counts.get(k) || 0) + cnt);
            }
          }
        }
      }
    }

    if (!usingFullHistory) {
      for (const n of state.nodes) {
        const recents = (n.cluster && n.cluster.recent_events) || [];
        for (const ev of recents) {
          if (ev.direction === "out" && ev.peer_device && ev.count > 0) {
            deviceSet.add(ev.peer_device);
            const k = `${n.node_id}→${ev.peer_device}`;
            counts.set(k, (counts.get(k) || 0) + ev.count);
          }
        }
      }
    }

    const devices = Array.from(deviceSet).sort();
    let maxVal = 0;
    for (const v of counts.values()) {
      if (v > maxVal) maxVal = v;
    }

    if (devices.length < 2 || maxVal === 0) {
      wrap.innerHTML = `<div class="muted" style="padding:0.75rem 0;">No cross-world migrations recorded yet in active runs.</div>`;
      return;
    }

    const colTotals = {};
    for (const d of devices) colTotals[d] = 0;
    let grandTotal = 0;

    let head = `<tr><th>From \\ To</th>${devices.map((d) => `<th class="mono">${escapeHTML(d)}</th>`).join("")}<th class="mono">Total Out</th></tr>`;
    let rows = "";
    for (const src of devices) {
      let rowTotal = 0;
      let cells = "";
      for (const dst of devices) {
        if (src === dst) {
          cells += `<td class="mig-self">—</td>`;
          continue;
        }
        const v = counts.get(`${src}→${dst}`) || 0;
        rowTotal += v;
        colTotals[dst] += v;
        grandTotal += v;
        const alpha = v > 0 ? (0.1 + 0.55 * (v / maxVal)).toFixed(2) : 0;
        const bg = v > 0 ? `style="background:rgba(56,189,248,${alpha})"` : "";
        cells += `<td class="mono mig-cell" ${bg}>${v > 0 ? fmtInt(v) : `<span class="muted">0</span>`}</td>`;
      }
      rows += `<tr><th class="mono">${escapeHTML(src)}</th>${cells}<td class="mono mig-total">${fmtInt(rowTotal)}</td></tr>`;
    }
    const foot = `<tr><th>Total In</th>${devices.map((d) => `<td class="mono mig-total">${fmtInt(colTotals[d])}</td>`).join("")}<td class="mono mig-grand">${fmtInt(grandTotal)}</td></tr>`;

    const badge = elById("cluster-mig-scope");
    if (badge) {
      badge.textContent = usingFullHistory ? "Active runs total" : "Recent waves";
    }

    wrap.innerHTML = `<table class="report-table cluster-mig-matrix"><thead>${head}</thead><tbody>${rows}${foot}</tbody></table>`;
  }

  function renderMigrationFeed() {
    const feed = elById("cluster-mig-feed");
    if (!feed) return;

    const waves = [];
    for (const n of state.nodes) {
      const recents = (n.cluster && n.cluster.recent_events) || [];
      for (const ev of recents) {
        if (ev.direction === "out") {
          waves.push({
            at: ev.at || "",
            from: n.node_id,
            fromEnv: n.environment,
            to: ev.peer_device,
            toEnv: ev.peer_environment,
            count: ev.count,
            hardship: ev.hardship,
            tick: ev.tick,
          });
        }
      }
    }

    waves.sort((a, b) => String(b.at).localeCompare(String(a.at)));
    const top = waves.slice(0, 18);
    if (top.length === 0) {
      feed.innerHTML = `<div class="muted" style="padding:0.75rem 0;">No recent migration waves reported by live nodes yet.</div>`;
      return;
    }

    feed.innerHTML = top.map((w) => {
      const timeStr = w.at ? new Date(w.at).toLocaleTimeString() : "—";
      const hStr = typeof w.hardship === "number" ? ` · stress ${(w.hardship * 100).toFixed(0)}%` : "";
      return `
        <div class="cluster-wave-item">
          <div class="cluster-wave-route mono">
            <strong>${escapeHTML(w.from)}</strong> <span class="muted">→</span> <strong>${escapeHTML(w.to)}</strong>
            <span class="badge mono">${fmtInt(w.count)} orgs</span>
          </div>
          <div class="cluster-wave-meta muted mono">
            ${escapeHTML(timeStr)} · t=${fmtInt(w.tick)}${escapeHTML(hStr)}
          </div>
        </div>
      `;
    }).join("");
  }

  function renderDynastiesAndLineages() {
    const dynWrap = elById("cluster-dynasties");
    const tbody = elById("cluster-lineages-tbody");
    if (!dynWrap || !tbody) return;

    const allLineages = [];
    for (const n of state.nodes) {
      const list = (n.snapshot && n.snapshot.stats && n.snapshot.stats.top_lineages) || [];
      for (const l of list) {
        const path = Array.isArray(l.migration_path) ? l.migration_path : [];
        allLineages.push({
          node: n,
          lineage: l,
          hops: path.length,
          path,
        });
      }
    }

    // Group by founding root (first 1–2 hops if migrated, else native node + lineage)
    const rootGroups = new Map();
    for (const item of allLineages) {
      const { path, node, lineage } = item;
      let rootKey = `${node.node_id} (native)`;
      let rootLabel = `${node.node_id} native`;
      if (path.length >= 2) {
        const h0 = path[0];
        const h1 = path[1];
        rootKey = `${h0.device}@g${h0.generation || 0}->${h1.device}@g${h1.generation || 0}`;
        rootLabel = `${h0.device} (g${h0.generation || 0}) → ${h1.device} (g${h1.generation || 0})`;
      } else if (path.length === 1) {
        rootKey = `${path[0].device}@g${path[0].generation || 0}`;
        rootLabel = `${path[0].device} (g${path[0].generation || 0})`;
      }
      if (!rootGroups.has(rootKey)) {
        rootGroups.set(rootKey, { label: rootLabel, worlds: new Set(), pop: 0, lineages: 0, maxHops: 0, niches: new Set() });
      }
      const g = rootGroups.get(rootKey);
      g.worlds.add(node.node_id);
      g.pop += lineage.count || 0;
      g.lineages += 1;
      g.maxHops = Math.max(g.maxHops, item.hops);
      if (lineage.niche) g.niches.add(lineage.niche);
    }

    const sortedDynasties = Array.from(rootGroups.values())
      .sort((a, b) => (b.worlds.size - a.worlds.size) || (b.pop - a.pop))
      .slice(0, 4);

    if (sortedDynasties.length > 0) {
      dynWrap.innerHTML = sortedDynasties.map((g) => {
        const worldsList = Array.from(g.worlds).sort().join(", ");
        const nicheBadges = Array.from(g.niches).map((nc) => `<span class="niche-pill ${escapeHTML(nc)}">${escapeHTML(nc)}</span>`).join(" ");
        return `
          <div class="cluster-dynasty-card">
            <div class="cluster-dynasty-head">
              <span class="mono"><strong>${escapeHTML(g.label)}</strong></span>
              <span class="badge mono">${g.worlds.size} world${g.worlds.size === 1 ? "" : "s"}</span>
            </div>
            <div class="cluster-dynasty-meta muted mono">
              ${fmtInt(g.pop)} orgs · ${g.lineages} clade${g.lineages === 1 ? "" : "s"} · up to ${g.maxHops} hops · [${escapeHTML(worldsList)}]
            </div>
            <div class="niche-mini-list">${nicheBadges}</div>
          </div>
        `;
      }).join("");
    } else {
      dynWrap.innerHTML = `<div class="muted">No active lineages loaded yet.</div>`;
    }

    // Filter & sort lineage table
    let filtered = allLineages.filter((x) => state.lineageNiche === "all" || x.lineage.niche === state.lineageNiche);
    filtered.sort((a, b) => {
      if (state.lineageSort === "pop") return (b.lineage.count || 0) - (a.lineage.count || 0);
      if (state.lineageSort === "gen") return (b.lineage.max_generation || 0) - (a.lineage.max_generation || 0);
      if (state.lineageSort === "hidden") return ((b.lineage.avg_neurons || 0) - (a.lineage.avg_neurons || 0));
      return (b.hops - a.hops) || ((b.lineage.count || 0) - (a.lineage.count || 0));
    });

    const nodeColorMap = new Map(state.nodes.map((n) => [n.node_id, n.color]));

    tbody.innerHTML = "";
    for (const item of filtered.slice(0, 30)) {
      const { node, lineage: l, hops, path } = item;
      const tr = document.createElement("tr");
      const hid = Math.max(0, (l.avg_neurons || 31) - 31);
      const rec = l.avg_recurrent || 0;
      const trailHTML = path.length > 0
        ? path.map((h, i) => {
            const c = nodeColorMap.get(h.device) || "#94a3b8";
            const sep = i > 0 ? `<span class="hop-arrow">→</span>` : "";
            const genTxt = h.generation ? `<span class="muted">g${h.generation}</span>` : "";
            return `${sep}<span class="hop-chip mono" style="border-color:${c}" title="${escapeHTML(h.device)} (${escapeHTML(h.environment || "")})">${escapeHTML(h.device)} ${genTxt}</span>`;
          }).join("")
        : `<span class="muted">${escapeHTML(l.detail || l.origin || "native")}</span>`;

      tr.innerHTML = `
        <td class="mono">
          <span class="cluster-peer-dot" style="background:${node.color}"></span>
          <strong>${escapeHTML(node.node_id)}</strong>
          <span class="muted">#${l.lineage_id}</span>
        </td>
        <td><span class="niche-pill ${escapeHTML(l.niche || "")}">${escapeHTML(l.niche || "—")}</span></td>
        <td class="mono"><strong>${fmtInt(l.count)}</strong> <span class="muted">(${Math.round((l.share || 0) * 100)}%)</span></td>
        <td class="mono">${fmtInt(l.max_generation)}</td>
        <td class="mono">Sz ${(l.avg_body_size || 0).toFixed(2)}× · Arm ${Math.round((l.avg_armor || 0) * 100)}% · ${Math.round(l.avg_vision_deg || 0)}°</td>
        <td class="mono">${hid.toFixed(1)}h · ${rec.toFixed(1)}↻</td>
        <td class="mono">${hops > 0 ? `<strong>${hops}</strong>` : "—"}</td>
        <td><div class="cluster-hop-trail">${trailHTML}</div></td>
      `;
      tbody.appendChild(tr);
    }

    if (filtered.length === 0) {
      tbody.innerHTML = `<tr><td colspan="8" class="muted" style="text-align:center;padding:1rem;">No active lineages match this filter.</td></tr>`;
    }
  }

  function bindControls() {
    const nicheTabs = elById("cluster-niche-mode-tabs");
    if (nicheTabs) {
      nicheTabs.addEventListener("click", (evt) => {
        const btn = evt.target.closest("[data-mode]");
        if (!btn) return;
        state.nicheChartMode = btn.dataset.mode;
        for (const b of nicheTabs.querySelectorAll(".tab-btn")) b.classList.toggle("active", b === btn);
        renderNicheChart();
      });
    }

    const traitTabs = elById("cluster-trait-mode-tabs");
    if (traitTabs) {
      traitTabs.addEventListener("click", (evt) => {
        const btn = evt.target.closest("[data-mode]");
        if (!btn) return;
        state.traitChartMode = btn.dataset.mode;
        for (const b of traitTabs.querySelectorAll(".tab-btn")) b.classList.toggle("active", b === btn);
        renderTraitsChart();
      });
    }

    const tlMetricTabs = elById("cluster-tl-metric-tabs");
    if (tlMetricTabs) {
      tlMetricTabs.addEventListener("click", (evt) => {
        const btn = evt.target.closest("[data-metric]");
        if (!btn) return;
        state.timelineMetric = btn.dataset.metric;
        for (const b of tlMetricTabs.querySelectorAll(".tab-btn")) b.classList.toggle("active", b === btn);
        renderTimelineChart();
      });
    }

    const tlXTabs = elById("cluster-tl-x-tabs");
    if (tlXTabs) {
      tlXTabs.addEventListener("click", (evt) => {
        const btn = evt.target.closest("[data-x]");
        if (!btn) return;
        state.timelineXAxis = btn.dataset.x;
        for (const b of tlXTabs.querySelectorAll(".tab-btn")) b.classList.toggle("active", b === btn);
        renderTimelineChart();
      });
    }

    const tlScaleTabs = elById("cluster-tl-scale-tabs");
    if (tlScaleTabs) {
      tlScaleTabs.addEventListener("click", (evt) => {
        const btn = evt.target.closest("[data-scale]");
        if (!btn) return;
        state.timelineScale = btn.dataset.scale;
        for (const b of tlScaleTabs.querySelectorAll(".tab-btn")) b.classList.toggle("active", b === btn);
        renderTimelineChart();
      });
    }

    const linFilter = elById("cluster-lineage-niche-tabs");
    if (linFilter) {
      linFilter.addEventListener("click", (evt) => {
        const btn = evt.target.closest("[data-niche]");
        if (!btn) return;
        state.lineageNiche = btn.dataset.niche;
        for (const b of linFilter.querySelectorAll(".tab-btn")) b.classList.toggle("active", b === btn);
        renderDynastiesAndLineages();
      });
    }

    const linSort = elById("cluster-lineage-sort");
    if (linSort) {
      linSort.addEventListener("change", () => {
        state.lineageSort = linSort.value;
        renderDynastiesAndLineages();
      });
    }

    const autoBtn = elById("btn-cluster-auto");
    if (autoBtn) {
      autoBtn.addEventListener("click", () => {
        setAutoRefresh(!state.autoRefresh);
      });
    }

    const worldsTbody = elById("cluster-worlds-tbody");
    if (worldsTbody) {
      worldsTbody.addEventListener("click", (evt) => {
        const link = evt.target.closest(".cluster-open-report");
        if (!link) return;
        if (evt.metaKey || evt.ctrlKey || evt.shiftKey || evt.button !== 0) return;
        const devID = link.dataset.deviceId;
        if (devID && window.PrimordialReport && window.PrimordialReport.selectDevice) {
          evt.preventDefault();
          window.PrimordialReport.selectDevice(devID);
        }
      });
    }

    window.addEventListener("resize", resize);
  }

  function setAutoRefresh(enabled) {
    state.autoRefresh = !!enabled;
    const autoBtn = elById("btn-cluster-auto");
    if (autoBtn) {
      autoBtn.classList.toggle("active", state.autoRefresh);
      autoBtn.textContent = state.autoRefresh ? "Auto 15s: On" : "Auto 15s: Off";
    }
    if (state.autoTimer) {
      clearInterval(state.autoTimer);
      state.autoTimer = null;
    }
    if (state.autoRefresh) {
      state.autoTimer = setInterval(() => {
        const view = elById("report-cluster-view");
        if (view && !view.classList.contains("hidden")) {
          load(false);
        }
      }, 15000);
    }
  }

  function resize() {
    for (const key of Object.keys(charts)) {
      if (charts[key]) charts[key].resize();
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", bindControls);
  } else {
    bindControls();
  }

  window.PrimordialClusterReport = {
    load,
    refresh: () => load(true),
    resize,
    setAutoRefresh,
  };
})();
