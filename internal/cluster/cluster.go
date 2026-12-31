// Package cluster implements zero-config UDP LAN discovery + peer gossip and
// hardship-driven stochastic organism migration between Primordial observer nodes.
package cluster

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tdinucci/primordial/internal/simulation"
)

const (
	DefaultClusterPort   = 42420
	DefaultMulticastIP   = "239.255.42.99"
	defaultBeaconEvery   = 10 * time.Second
	defaultPeerTTL       = 45 * time.Second
	defaultHTTPTimeout   = 5 * time.Second
	maxGossipPeersInPkt  = 16
	minCooldownYearFrac  = 0.25 // Minimum 0.25 simulated years between automatic waves
	soReusePortOption    = 15   // SO_REUSEPORT on Linux
	maxRecentMigEvents   = 12
)

// Config configures a Node's LAN gossip and migration behavior.
type Config struct {
	NodeName          string
	Environment       string
	HTTPPort          int
	ClusterPort       int      // UDP discovery/gossip port (0 disables UDP gossip)
	SeedPeers         []string // Optional explicit peer URLs/host:ports (merged with gossip)
	MigrateEveryYears float64  // Mean simulated years between waves at moderate stress (<= 0 disables auto migration)
	MigrateCount      int      // Base organisms per wave (scaled gently by hardship)
}

// PeerInfo describes one live peer discovered via UDP beacon, gossip, or seed URL.
type PeerInfo struct {
	NodeID      string  `json:"node_id"`
	InstanceID  string  `json:"instance_id,omitempty"`
	Addr        string  `json:"addr"` // host:port for HTTP API
	Environment string  `json:"environment"`
	Pop         int     `json:"pop"`
	Tick        uint64  `json:"tick"`
	Hardship    float64 `json:"hardship"`
	TargetTPS   int     `json:"target_tps,omitempty"`
	ActualTPS   float64 `json:"actual_tps,omitempty"`
	Paused      bool    `json:"paused,omitempty"`
	SeenSecAgo  int     `json:"seen_sec_ago"`
	lastSeen    time.Time
}

// MigrationEventSummary records a compact summary of one completed send or receive.
type MigrationEventSummary struct {
	Direction   string  `json:"direction"` // "out" or "in"
	PeerDevice  string  `json:"peer_device"`
	PeerEnv     string  `json:"peer_environment"`
	Count       int     `json:"count"`
	Hardship    float64 `json:"hardship,omitempty"`
	Tick        uint64  `json:"tick"`
	At          string  `json:"at"`
}

// StatusSnapshot is returned by GET /api/cluster and embedded in observer responses.
type StatusSnapshot struct {
	Enabled           bool                    `json:"enabled"`
	NodeID            string                  `json:"node_id"`
	Environment       string                  `json:"environment"`
	HTTPPort          int                     `json:"http_port"`
	ClusterPort       int                     `json:"cluster_port"`
	MigrateEveryYears float64                 `json:"migrate_every_years"`
	MigrateCount      int                     `json:"migrate_count"`
	Hardship          simulation.HardshipMetrics `json:"hardship"`
	TotalSent         int                     `json:"total_sent"`
	TotalReceived     int                     `json:"total_received"`
	Peers             []PeerInfo              `json:"peers"`
	RecentEvents      []MigrationEventSummary `json:"recent_events,omitempty"`
}

type beaconPacket struct {
	Magic       string     `json:"m"`
	NodeID      string     `json:"node_id"`
	InstanceID  string     `json:"instance_id"`
	Environment string     `json:"environment"`
	HTTPPort    int        `json:"http_port"`
	Pop         int        `json:"pop"`
	Tick        uint64     `json:"tick"`
	Hardship    float64    `json:"hardship"`
	TargetTPS   int        `json:"target_tps,omitempty"`
	ActualTPS   float64    `json:"actual_tps,omitempty"`
	Paused      bool       `json:"paused,omitempty"`
	Peers       []PeerInfo `json:"peers,omitempty"`
}

const beaconMagic = "primordial-v1"

// StateProvider supplies live local world metrics for outgoing gossip beacons.
type StateProvider func() (env string, hardship simulation.HardshipMetrics)

// PaceProvider supplies live local TPS and pause state for peer-to-peer cluster TPS sync.
type PaceProvider func() (targetTPS int, actualTPS float64, paused bool)

// Node manages LAN peer discovery/gossip and hardship-driven migration scheduling.
type Node struct {
	cfg          Config
	instanceID   string
	provider     StateProvider
	paceProvider PaceProvider
	httpClient   *http.Client

	mu            sync.Mutex
	peers         map[string]*PeerInfo // keyed by InstanceID (or Addr for static seeds)
	rng           *rand.Rand
	lastEvalTick  uint64
	lastMigTick   uint64
	hasMigrated   bool
	inFlight      bool
	totalSent     int
	totalReceived int
	recentEvents  []MigrationEventSummary
}

// NewNode constructs a cluster Node ready to be started via Run(ctx).
func NewNode(cfg Config, provider StateProvider) *Node {
	if cfg.MigrateCount <= 0 {
		cfg.MigrateCount = 6
	}
	if cfg.HTTPPort <= 0 {
		cfg.HTTPPort = 8080
	}
	if cfg.NodeName == "" {
		cfg.NodeName = "primordial-node"
	}
	seed := uint64(time.Now().UnixNano())
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	instID := fmt.Sprintf("%s-%08x", cfg.NodeName, r.Uint32())

	n := &Node{
		cfg:        cfg,
		instanceID: instID,
		provider:   provider,
		httpClient: &http.Client{Timeout: defaultHTTPTimeout},
		peers:      make(map[string]*PeerInfo),
		rng:        r,
	}
	for _, raw := range cfg.SeedPeers {
		addr := normalizePeerAddr(raw)
		if addr == "" {
			continue
		}
		n.peers["seed:"+addr] = &PeerInfo{
			NodeID:   addr,
			Addr:     addr,
			lastSeen: time.Now(),
		}
	}
	return n
}

func normalizePeerAddr(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimRight(s, "/")
	if !strings.Contains(s, ":") {
		s += ":8080"
	}
	return s
}

// Run starts UDP LAN discovery/gossip and optional seed HTTP polling until ctx is canceled.
func (n *Node) Run(ctx context.Context) {
	var wg sync.WaitGroup
	if n.cfg.ClusterPort > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n.runUDPGossip(ctx)
		}()
	}
	if len(n.cfg.SeedPeers) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n.runSeedPoller(ctx)
		}()
	}
	wg.Wait()
}

func (n *Node) runSeedPoller(ctx context.Context) {
	ticker := time.NewTicker(defaultBeaconEvery)
	defer ticker.Stop()
	n.pollSeeds(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n.pollSeeds(ctx)
		}
	}
}

func (n *Node) pollSeeds(ctx context.Context) {
	for _, raw := range n.cfg.SeedPeers {
		addr := normalizePeerAddr(raw)
		if addr == "" {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/api/cluster", nil)
		if err != nil {
			continue
		}
		resp, err := n.httpClient.Do(req)
		if err != nil {
			continue
		}
		var st StatusSnapshot
		err = json.NewDecoder(resp.Body).Decode(&st)
		_ = resp.Body.Close()
		if err != nil || st.NodeID == "" {
			continue
		}
		now := time.Now()
		n.mu.Lock()
		// Remove temporary seed placeholder if we learned its real identity.
		delete(n.peers, "seed:"+addr)
		n.upsertPeerLocked(PeerInfo{
			NodeID:      st.NodeID,
			InstanceID:  st.NodeID + "@" + addr,
			Addr:        addr,
			Environment: st.Environment,
			Pop:         st.Hardship.Pop,
			Tick:        st.Hardship.Tick,
			Hardship:    st.Hardship.Hardship,
		}, now)
		for _, gp := range st.Peers {
			if gp.SeenSecAgo < int(defaultPeerTTL.Seconds()) && gp.Addr != "" && gp.NodeID != n.cfg.NodeName {
				n.upsertPeerLocked(gp, now.Add(-time.Duration(gp.SeenSecAgo)*time.Second))
			}
		}
		n.mu.Unlock()
	}
}

func (n *Node) runUDPGossip(ctx context.Context) {
	lc := net.ListenConfig{
		Control: func(network, address string, c syscall.RawConn) error {
			var sockErr error
			if err := c.Control(func(fd uintptr) {
				_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
				_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, soReusePortOption, 1)
				_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
				joinMulticastAllIfaces(int(fd), DefaultMulticastIP)
			}); err != nil {
				return err
			}
			return sockErr
		},
	}

	pc, err := lc.ListenPacket(ctx, "udp4", fmt.Sprintf(":%d", n.cfg.ClusterPort))
	if err != nil {
		log.Printf("cluster: UDP gossip listen on :%d failed (falling back to seeds only): %v", n.cfg.ClusterPort, err)
		return
	}
	defer pc.Close()

	// Close socket on ctx cancellation so ReadFrom unblocks cleanly.
	go func() {
		<-ctx.Done()
		_ = pc.Close()
	}()

	// Periodic beacon broadcaster.
	go func() {
		ticker := time.NewTicker(defaultBeaconEvery)
		defer ticker.Stop()
		n.sendBeacon(pc)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				n.sendBeacon(pc)
			}
		}
	}()

	buf := make([]byte, 8192)
	for {
		nr, remote, err := pc.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			continue
		}
		udpAddr, ok := remote.(*net.UDPAddr)
		if !ok || udpAddr.IP == nil {
			continue
		}
		n.handleBeacon(buf[:nr], udpAddr.IP)
	}
}

func joinMulticastAllIfaces(fd int, mcastIPStr string) {
	mcastIP := net.ParseIP(mcastIPStr).To4()
	if mcastIP == nil {
		return
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return
	}
	joined := false
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagMulticast == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() {
				continue
			}
			var mreq syscall.IPMreq
			copy(mreq.Multiaddr[:], mcastIP)
			copy(mreq.Interface[:], ip4)
			if err := syscall.SetsockoptIPMreq(fd, syscall.IPPROTO_IP, syscall.IP_ADD_MEMBERSHIP, &mreq); err == nil {
				joined = true
			}
		}
	}
	if !joined {
		var mreq syscall.IPMreq
		copy(mreq.Multiaddr[:], mcastIP)
		_ = syscall.SetsockoptIPMreq(fd, syscall.IPPROTO_IP, syscall.IP_ADD_MEMBERSHIP, &mreq)
	}
}

func (n *Node) buildBeaconBytes() ([]byte, error) {
	env, h := n.cfg.Environment, simulation.HardshipMetrics{}
	if n.provider != nil {
		env, h = n.provider()
	}

	var targetTPS int
	var actualTPS float64
	var paused bool
	n.mu.Lock()
	paceFn := n.paceProvider
	n.mu.Unlock()
	if paceFn != nil {
		targetTPS, actualTPS, paused = paceFn()
	}

	n.mu.Lock()
	now := time.Now()
	n.pruneLocked(now)
	peers := make([]PeerInfo, 0, min(len(n.peers), maxGossipPeersInPkt))
	for _, p := range n.peers {
		cp := *p
		cp.SeenSecAgo = int(now.Sub(p.lastSeen).Seconds())
		peers = append(peers, cp)
		if len(peers) >= maxGossipPeersInPkt {
			break
		}
	}
	n.mu.Unlock()

	pkt := beaconPacket{
		Magic:       beaconMagic,
		NodeID:      n.cfg.NodeName,
		InstanceID:  n.instanceID,
		Environment: env,
		HTTPPort:    n.cfg.HTTPPort,
		Pop:         h.Pop,
		Tick:        h.Tick,
		Hardship:    h.Hardship,
		TargetTPS:   targetTPS,
		ActualTPS:   actualTPS,
		Paused:      paused,
		Peers:       peers,
	}
	return json.Marshal(pkt)
}

func (n *Node) sendBeacon(pc net.PacketConn) {
	payload, err := n.buildBeaconBytes()
	if err != nil {
		return
	}
	port := n.cfg.ClusterPort
	targets := make([]*net.UDPAddr, 0, 4)
	if mIP := net.ParseIP(DefaultMulticastIP); mIP != nil {
		targets = append(targets, &net.UDPAddr{IP: mIP, Port: port})
	}
	// Also send directed subnet broadcasts on each active IPv4 interface so Wi-Fi <-> Ethernet bridges work reliably.
	if ifaces, err := net.Interfaces(); err == nil {
		seenIP := make(map[string]struct{})
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ipNet, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				ip4 := ipNet.IP.To4()
				mask := ipNet.Mask
				if ip4 == nil || len(mask) != 4 {
					continue
				}
				bcast := net.IPv4(
					ip4[0]|^mask[0],
					ip4[1]|^mask[1],
					ip4[2]|^mask[2],
					ip4[3]|^mask[3],
				)
				k := bcast.String()
				if _, dup := seenIP[k]; !dup {
					seenIP[k] = struct{}{}
					targets = append(targets, &net.UDPAddr{IP: bcast, Port: port})
				}
			}
		}
	}
	for _, dst := range targets {
		_, _ = pc.WriteTo(payload, dst)
	}
}

func (n *Node) handleBeacon(data []byte, srcIP net.IP) {
	var pkt beaconPacket
	if err := json.Unmarshal(data, &pkt); err != nil || pkt.Magic != beaconMagic {
		return
	}
	if pkt.InstanceID == "" || pkt.InstanceID == n.instanceID {
		return
	}
	if pkt.HTTPPort <= 0 || pkt.HTTPPort > 65535 {
		return
	}

	now := time.Now()
	directAddr := net.JoinHostPort(srcIP.String(), strconv.Itoa(pkt.HTTPPort))

	n.mu.Lock()
	defer n.mu.Unlock()

	n.upsertPeerLocked(PeerInfo{
		NodeID:      pkt.NodeID,
		InstanceID:  pkt.InstanceID,
		Addr:        directAddr,
		Environment: pkt.Environment,
		Pop:         pkt.Pop,
		Tick:        pkt.Tick,
		Hardship:    pkt.Hardship,
		TargetTPS:   pkt.TargetTPS,
		ActualTPS:   pkt.ActualTPS,
		Paused:      pkt.Paused,
	}, now)

	// Merge gossiped peers from the beacon.
	for _, gp := range pkt.Peers {
		if gp.InstanceID == n.instanceID || gp.Addr == "" {
			continue
		}
		if gp.SeenSecAgo < 0 || gp.SeenSecAgo >= int(defaultPeerTTL.Seconds()) {
			continue
		}
		host, _, err := net.SplitHostPort(gp.Addr)
		if err != nil {
			continue
		}
		if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() && !srcIP.IsLoopback() {
			continue
		}
		seenAt := now.Add(-time.Duration(gp.SeenSecAgo) * time.Second)
		n.upsertPeerLocked(gp, seenAt)
	}
	n.pruneLocked(now)
}

func (n *Node) upsertPeerLocked(info PeerInfo, seenAt time.Time) {
	key := info.InstanceID
	if key == "" {
		key = info.Addr
	}
	// Replace any older entry pointing to the exact same Addr (e.g. peer restarted with new InstanceID).
	for k, existing := range n.peers {
		if k != key && existing.Addr == info.Addr {
			if seenAt.After(existing.lastSeen) {
				delete(n.peers, k)
			} else {
				return
			}
		}
	}
	if existing, ok := n.peers[key]; ok && existing.lastSeen.After(seenAt) {
		return
	}
	cp := info
	cp.lastSeen = seenAt
	n.peers[key] = &cp
}

func (n *Node) pruneLocked(now time.Time) {
	for k, p := range n.peers {
		if now.Sub(p.lastSeen) > defaultPeerTTL {
			delete(n.peers, k)
		}
	}
}

// SetPaceProvider registers a callback supplying local target/actual TPS and pause state for beacons.
func (n *Node) SetPaceProvider(fn PaceProvider) {
	n.mu.Lock()
	n.paceProvider = fn
	n.mu.Unlock()
}

// SlowestPeerPace returns the minimum sustainable TPS across all live, unpaused remote peers
// that are reporting TPS. When a peer keeps up (>=85% of target), its target TPS is used so
// synchronized peers do not ratchet downward due to minor tick-rate jitter; when lagging, its
// actual achieved TPS is used.
func (n *Node) SlowestPeerPace() (pace float64, nodeID string, ok bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	n.pruneLocked(now)
	for _, p := range n.peers {
		if p.Paused {
			continue
		}
		var peerPace float64
		switch {
		case p.TargetTPS > 0 && p.ActualTPS >= float64(p.TargetTPS)*0.85:
			peerPace = float64(p.TargetTPS)
		case p.ActualTPS > 0:
			peerPace = p.ActualTPS
		case p.TargetTPS > 0:
			peerPace = float64(p.TargetTPS)
		default:
			continue
		}
		if !ok || peerPace < pace {
			pace = peerPace
			nodeID = p.NodeID
			ok = true
		}
	}
	return pace, nodeID, ok
}

// LivePeers returns a sorted snapshot of currently active remote peers.
func (n *Node) LivePeers() []PeerInfo {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	n.pruneLocked(now)
	out := make([]PeerInfo, 0, len(n.peers))
	for _, p := range n.peers {
		cp := *p
		cp.SeenSecAgo = max(0, int(now.Sub(p.lastSeen).Seconds()))
		out = append(out, cp)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].NodeID != out[j].NodeID {
			return out[i].NodeID < out[j].NodeID
		}
		return out[i].Addr < out[j].Addr
	})
	return out
}

// ShouldMigrate evaluates the daily hardship-driven stochastic dispersal hazard.
// Returns (true, suggestedCount) when a migration wave should fire on this tick.
func (n *Node) ShouldMigrate(tick, dayCycle, seasonCycle uint64, hardship simulation.HardshipMetrics) (bool, int) {
	if n.cfg.MigrateEveryYears <= 0 || dayCycle == 0 || seasonCycle == 0 {
		return false, 0
	}
	n.mu.Lock()
	defer n.mu.Unlock()

	if n.inFlight {
		return false, 0
	}
	// Reset scheduler cursors cleanly if engine restarted back to tick 0.
	if tick < n.lastEvalTick {
		n.lastEvalTick = 0
		n.lastMigTick = 0
		n.hasMigrated = false
	}
	if tick == 0 || tick-n.lastEvalTick < dayCycle {
		return false, 0
	}
	n.lastEvalTick = tick

	minCooldown := uint64(float64(seasonCycle) * minCooldownYearFrac)
	if n.hasMigrated && tick-n.lastMigTick < minCooldown {
		return false, 0
	}
	// Avoid migrating right at tick 400 before anything has evolved; wait at least 0.25 years.
	if !n.hasMigrated && tick < minCooldown {
		return false, 0
	}

	now := time.Now()
	n.pruneLocked(now)
	if len(n.peers) == 0 {
		return false, 0
	}

	daysPerYear := float64(seasonCycle) / float64(dayCycle)
	if daysPerYear <= 0 {
		daysPerYear = 80.0
	}
	baseDailyProb := 1.0 / (n.cfg.MigrateEveryYears * daysPerYear)
	// Hardship scales hazard from 0.5x in lush/calm conditions up to 3.0x in harsh famine/Winter.
	stressMult := 0.5 + 2.5*math.Max(0, math.Min(1, hardship.Hardship))
	prob := math.Min(0.5, baseDailyProb*stressMult)
	if n.rng.Float64() >= prob {
		return false, 0
	}

	// Wave size also scales gently with hardship (0.6x in calm times up to 1.5x during severe stress).
	count := int(math.Round(float64(n.cfg.MigrateCount) * (0.6 + 0.9*hardship.Hardship)))
	if count < 2 {
		count = 2
	}
	return true, count
}

// TryBeginMigration marks a migration wave in flight so concurrent triggers don't overlap.
func (n *Node) TryBeginMigration() bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.inFlight {
		return false
	}
	n.inFlight = true
	return true
}

// EndMigration releases the in-flight lock and records lastMigTick if a wave succeeded.
func (n *Node) EndMigration(tick uint64, succeeded bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.inFlight = false
	if succeeded {
		n.lastMigTick = tick
		n.hasMigrated = true
	}
}

// RankedTargets returns live peers ordered by weighted random preference:
// strongly prefers different environments and slightly prefers healthier (lower hardship) peers.
func (n *Node) RankedTargets(selfEnv string) []PeerInfo {
	peers := n.LivePeers()
	if len(peers) <= 1 {
		return peers
	}
	n.mu.Lock()
	defer n.mu.Unlock()

	weights := make([]float64, len(peers))
	for i, p := range peers {
		w := 1.0
		if p.Environment != "" && p.Environment != selfEnv {
			w *= 2.5
		}
		w *= math.Max(0.4, 1.5-p.Hardship)
		weights[i] = w
	}

	// Weighted sampling without replacement so callers can fall back if the first peer is down.
	remaining := append([]PeerInfo(nil), peers...)
	remW := append([]float64(nil), weights...)
	ordered := make([]PeerInfo, 0, len(peers))
	for len(remaining) > 0 {
		total := 0.0
		for _, w := range remW {
			total += w
		}
		pick := n.rng.Float64() * total
		chosen := len(remaining) - 1
		acc := 0.0
		for i, w := range remW {
			acc += w
			if pick <= acc {
				chosen = i
				break
			}
		}
		ordered = append(ordered, remaining[chosen])
		remaining = append(remaining[:chosen], remaining[chosen+1:]...)
		remW = append(remW[:chosen], remW[chosen+1:]...)
	}
	return ordered
}

// SendBatch delivers a MigrationBatch to peer via POST /api/migrate.
func (n *Node) SendBatch(ctx context.Context, peer PeerInfo, batch simulation.MigrationBatch) (simulation.MigrationImportResult, error) {
	var res simulation.MigrationImportResult
	body, err := json.Marshal(batch)
	if err != nil {
		return res, fmt.Errorf("marshal batch: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+peer.Addr+"/api/migrate", bytes.NewReader(body))
	if err != nil {
		return res, fmt.Errorf("build migrate request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.httpClient.Do(req)
	if err != nil {
		return res, fmt.Errorf("post migrate to %s (%s): %w", peer.NodeID, peer.Addr, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res, fmt.Errorf("peer %s (%s) returned HTTP %d", peer.NodeID, peer.Addr, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return res, fmt.Errorf("decode migrate response from %s: %w", peer.NodeID, err)
	}
	return res, nil
}

// RecordEvent logs a completed send or receive for /api/cluster visibility.
func (n *Node) RecordEvent(direction, peerDevice, peerEnv string, count int, hardship float64, tick uint64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if direction == "out" {
		n.totalSent += count
	} else {
		n.totalReceived += count
	}
	ev := MigrationEventSummary{
		Direction:  direction,
		PeerDevice: peerDevice,
		PeerEnv:    peerEnv,
		Count:      count,
		Hardship:   hardship,
		Tick:       tick,
		At:         time.Now().UTC().Format(time.RFC3339),
	}
	n.recentEvents = append(n.recentEvents, ev)
	if len(n.recentEvents) > maxRecentMigEvents {
		n.recentEvents = append([]MigrationEventSummary(nil), n.recentEvents[len(n.recentEvents)-maxRecentMigEvents:]...)
	}
}

// Status returns the live cluster status snapshot for GET /api/cluster.
func (n *Node) Status() StatusSnapshot {
	env, h := n.cfg.Environment, simulation.HardshipMetrics{}
	if n.provider != nil {
		env, h = n.provider()
	}
	peers := n.LivePeers()
	n.mu.Lock()
	defer n.mu.Unlock()
	events := append([]MigrationEventSummary(nil), n.recentEvents...)
	return StatusSnapshot{
		Enabled:           n.cfg.ClusterPort > 0 || len(n.cfg.SeedPeers) > 0,
		NodeID:            n.cfg.NodeName,
		Environment:       env,
		HTTPPort:          n.cfg.HTTPPort,
		ClusterPort:       n.cfg.ClusterPort,
		MigrateEveryYears: n.cfg.MigrateEveryYears,
		MigrateCount:      n.cfg.MigrateCount,
		Hardship:          h,
		TotalSent:         n.totalSent,
		TotalReceived:     n.totalReceived,
		Peers:             peers,
		RecentEvents:      events,
	}
}
