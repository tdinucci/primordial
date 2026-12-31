package cluster

import (
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/tdinucci/primordial/internal/simulation"
)

func TestGossipMergeAndExpiry(t *testing.T) {
	node := NewNode(Config{
		NodeName:    "pi0",
		Environment: "twilight-cavern",
		HTTPPort:    8080,
		ClusterPort: 0,
	}, nil)

	// Simulate receiving a beacon from pi1 that also gossips about pi3.
	pkt := beaconPacket{
		Magic:       beaconMagic,
		NodeID:      "pi1",
		InstanceID:  "pi1-aaa11111",
		Environment: "canyon-maze",
		HTTPPort:    8080,
		Pop:         400,
		Tick:        12000,
		Hardship:    0.35,
		Peers: []PeerInfo{
			{
				NodeID:      "pi3",
				InstanceID:  "pi3-bbb22222",
				Addr:        "192.168.0.103:8080",
				Environment: "desert-oases",
				Pop:         650,
				Tick:        90000,
				Hardship:    0.62,
				SeenSecAgo:  5,
			},
			{
				// Self echo should be ignored
				NodeID:     "pi0",
				InstanceID: node.instanceID,
				Addr:       "192.168.0.102:8080",
				SeenSecAgo: 1,
			},
		},
	}
	data, err := node.buildBeaconBytes()
	if err != nil || len(data) == 0 {
		t.Fatalf("buildBeaconBytes failed: %v", err)
	}

	raw, err := json.Marshal(pkt)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	node.handleBeacon(raw, net.ParseIP("192.168.0.101"))

	peers := node.LivePeers()
	if len(peers) != 2 {
		t.Fatalf("expected 2 live peers (direct pi1 + gossiped pi3), got %d: %+v", len(peers), peers)
	}
	if peers[0].NodeID != "pi1" || peers[0].Addr != "192.168.0.101:8080" {
		t.Fatalf("unexpected direct peer: %+v", peers[0])
	}
	if peers[1].NodeID != "pi3" || peers[1].Addr != "192.168.0.103:8080" {
		t.Fatalf("unexpected gossiped peer: %+v", peers[1])
	}

	// Expire pi3 past TTL and verify automatic cleanup.
	node.mu.Lock()
	node.peers["pi3-bbb22222"].lastSeen = time.Now().Add(-defaultPeerTTL - 5*time.Second)
	node.mu.Unlock()
	peers = node.LivePeers()
	if len(peers) != 1 || peers[0].NodeID != "pi1" {
		t.Fatalf("expected expired pi3 to be pruned, got %+v", peers)
	}
}

func TestHardshipIncreasesMigrationRate(t *testing.T) {
	runTrials := func(hardship float64) (triggers int, totalCount int) {
		node := NewNode(Config{
			NodeName:          "pi0",
			Environment:       "twilight-cavern",
			HTTPPort:          8080,
			MigrateEveryYears: 2.0,
			MigrateCount:      6,
		}, nil)
		node.mu.Lock()
		node.peers["pi3"] = &PeerInfo{NodeID: "pi3", Addr: "192.168.0.103:8080", Environment: "desert-oases", lastSeen: time.Now()}
		node.mu.Unlock()

		const dayCycle = 400
		const seasonCycle = 32000
		for tick := uint64(dayCycle); tick <= seasonCycle*40; tick += dayCycle {
			if ok, cnt := node.ShouldMigrate(tick, dayCycle, seasonCycle, simulation.HardshipMetrics{Hardship: hardship}); ok {
				triggers++
				totalCount += cnt
				node.EndMigration(tick, true)
			}
		}
		return triggers, totalCount
	}

	calmTriggers, calmCount := runTrials(0.05)
	harshTriggers, harshCount := runTrials(0.90)
	if harshTriggers <= calmTriggers {
		t.Fatalf("expected harsh conditions to trigger more migrations than calm: harsh=%d calm=%d", harshTriggers, calmTriggers)
	}
	if harshCount <= calmCount*2 {
		t.Fatalf("expected harsh conditions to emigrate significantly more organisms: harsh=%d calm=%d", harshCount, calmCount)
	}
}
