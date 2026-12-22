package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/simulation"
)

func main() {
	configPath := flag.String("config", "configs/baseline.json", "Path to experiment JSON config")
	ticks := flag.Uint64("ticks", 1000, "Number of simulation ticks to execute")
	reportEvery := flag.Uint64("report", 100, "Print progress stats every N ticks (0 to disable)")
	savePath := flag.String("save", "", "Optional path to save final simulation state")
	loadPath := flag.String("load", "", "Optional path to resume simulation state from")
	flag.Parse()

	cfg, err := experiment.LoadConfig(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	engine, err := simulation.New(cfg)
	if err != nil {
		log.Fatalf("failed to initialize simulation: %v", err)
	}

	if *loadPath != "" {
		if err := engine.Load(*loadPath); err != nil {
			log.Fatalf("failed to load state from %s: %v", *loadPath, err)
		}
		fmt.Printf("resumed experiment=%s at tick=%d\n", engine.Config().ExperimentID, engine.Tick())
	} else {
		fmt.Printf("started experiment=%s seed=%d world=%.0fx%.0f pop=%d\n",
			cfg.ExperimentID, cfg.Seed, cfg.World.Width, cfg.World.Height, cfg.Population.InitialSize)
	}

	start := time.Now()
	for i := uint64(1); i <= *ticks; i++ {
		engine.Step()
		if *reportEvery > 0 && i%*reportEvery == 0 {
			snap := engine.Snapshot()
			s := snap.Stats
			topInfo := "-"
			if len(s.TopLineages) > 0 {
				top := s.TopLineages[0]
				role := ""
				if top.Predator {
					role = "P"
				} else if top.Scavenger {
					role = "S"
				}
				topInfo = fmt.Sprintf("#%d%s(%.1f%%,g%d)", top.LineageID, role, top.Share*100, top.MaxGeneration)
			}
			phaseTag := "D"
			if snap.IsNight {
				phaseTag = "N"
			}
			fmt.Printf("tick=%-6d %s%-3d prey=%-4d pred=%-3d(%2dc) scav=%-3d food=%d/%d gen=%-3d fov=%.0f/%.0f/%.0f lin=%-3d top=%s\n",
				snap.Tick, phaseTag, snap.DayNumber, s.PreyCount, s.PredatorCount, s.PredatorsInCaves, s.ScavengerCount,
				s.FoodCount, s.CorpseCount, s.MaxGeneration,
				s.AvgPreyVisionDeg, s.AvgPredVisionDeg, s.AvgScavVisionDeg, s.DistinctLineages, topInfo)
		}
	}
	elapsed := time.Since(start)
	tps := float64(*ticks) / elapsed.Seconds()

	finalSnap := engine.Snapshot()
	fmt.Printf("completed %d ticks in %s (%.1f ticks/sec) | final pop=%d max_gen=%d lineages=%d\n",
		*ticks, elapsed.Round(time.Millisecond), tps,
		finalSnap.Stats.Population, finalSnap.Stats.MaxGeneration, finalSnap.Stats.DistinctLineages)

	if *savePath != "" {
		if err := engine.Save(*savePath); err != nil {
			log.Fatalf("failed to save state to %s: %v", *savePath, err)
		}
		fmt.Printf("saved state to %s\n", *savePath)
	}
}
