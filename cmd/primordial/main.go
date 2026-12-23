package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/tdinucci/primordial/internal/experiment"
	"github.com/tdinucci/primordial/internal/simulation"
)

const (
	defaultConfigPath  = "configs/baseline.json"
	defaultTicks       = 1000
	defaultReportEvery = 100
	seasonAbbrevLen    = 3
)

func main() {
	configPath := flag.String("config", defaultConfigPath, "Path to experiment JSON config")
	ticks := flag.Uint64("ticks", defaultTicks, "Number of simulation ticks to execute")
	reportEvery := flag.Uint64("report", defaultReportEvery, "Print progress stats every N ticks (0 to disable)")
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
			phaseTag := "D"
			if snap.IsNight {
				phaseTag = "N"
			}
			var hc, sc, pc, oc int
			for _, sp := range s.Species {
				switch sp.Niche {
				case "herbivore":
					hc = sp.Count
				case "scavenger":
					sc = sp.Count
				case "predator":
					pc = sp.Count
				case "omnivore":
					oc = sp.Count
				}
			}
			sexPct := 0.0
			if s.TotalBirths > 0 {
				sexPct = float64(s.SexualBirths) / float64(s.TotalBirths) * 100
			}
			wTag := "Mld"
			if snap.Weather == "Rain" {
				wTag = "Ran"
			} else if snap.Weather == "Drought" {
				wTag = "Dry"
			}
			fmt.Printf("tick=%-6d %s%-2d(%s/%s) H=%-4d S=%-3d P=%-3d O=%-3d diet=%.0f/%.0f/%.0f food=%d/%d gen=%-3d hid=%.2f sex=%.0f%% lin=%-3d\n",
				snap.Tick, phaseTag, snap.DayNumber, snap.Season[:seasonAbbrevLen], wTag, hc, sc, pc, oc,
				s.AvgHerbivory*100, s.AvgCarrion*100, s.AvgCarnivory*100,
				s.FoodCount, s.CorpseCount, s.MaxGeneration, s.AvgHiddenNeurons, sexPct, s.DistinctLineages)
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
