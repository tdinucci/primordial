package experiment

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// Config defines all parameters needed to reproducibly run an experiment.
type Config struct {
	ExperimentID string            `json:"experiment_id"`
	Seed         uint64            `json:"seed"`
	World        WorldConfig       `json:"world"`
	Population   PopulationConfig  `json:"population"`
	Evolution    EvolutionConfig   `json:"evolution"`
	Brain        BrainConfig       `json:"brain"`
	Persistence  PersistenceConfig `json:"persistence"`
}

// WorldConfig defines 2D environment dimensions and resource dynamics.
type WorldConfig struct {
	Width            float64 `json:"width"`
	Height           float64 `json:"height"`
	FoodDensity      float64 `json:"food_density"`
	FoodEnergy       float64 `json:"food_energy,omitempty"`
	FoodRegrowthRate float64 `json:"food_regrowth_rate,omitempty"`
	DayCycleTicks    uint64  `json:"day_cycle_ticks,omitempty"`
	SeasonCycleTicks uint64  `json:"season_cycle_ticks,omitempty"`
}

// PopulationConfig defines organism counts and lifecycle bounds.
type PopulationConfig struct {
	InitialSize    int     `json:"initial_size"`
	MaximumSize    int     `json:"maximum_size"`
	StartMode      string  `json:"start_mode,omitempty"` // "primordial" (default) or "seeded"
	PredatorRatio  float64 `json:"predator_ratio,omitempty"`
	ScavengerRatio float64 `json:"scavenger_ratio,omitempty"`
	InitialEnergy  float64 `json:"initial_energy,omitempty"`
	MaxEnergy      float64 `json:"max_energy,omitempty"`
	ReproThreshold float64 `json:"repro_threshold,omitempty"`
	MaxAge         uint64  `json:"max_age,omitempty"`
	VisionRange    float64 `json:"vision_range,omitempty"`
	MaxSpeed       float64 `json:"max_speed,omitempty"`
}

// EvolutionConfig defines mutation parameters.
type EvolutionConfig struct {
	MutationRate float64 `json:"mutation_rate"`
}

// BrainConfig defines initial topology and memory features.
type BrainConfig struct {
	InitialNeurons       int  `json:"initial_neurons"`
	RecurrentConnections bool `json:"recurrent_connections"`
	PlasticityEnabled    bool `json:"plasticity_enabled"`
	MaxNeurons           int  `json:"max_neurons,omitempty"`
}

// PersistenceConfig defines checkpointing and backup settings.
type PersistenceConfig struct {
	CheckpointIntervalSeconds int  `json:"checkpoint_interval_seconds"`
	DriveBackupEnabled        bool `json:"drive_backup_enabled"`
}

// DefaultConfig returns a complete baseline configuration with tuned defaults.
func DefaultConfig() Config {
	cfg := Config{
		ExperimentID: "exp-001",
		Seed:         42,
		World: WorldConfig{
			Width:       400,
			Height:      400,
			FoodDensity: 0.10,
		},
		Population: PopulationConfig{
			InitialSize: 800,
			MaximumSize: 2500,
			StartMode:   "primordial",
		},
		Evolution: EvolutionConfig{
			MutationRate: 0.02,
		},
		Brain: BrainConfig{
			InitialNeurons:       28,
			RecurrentConnections: true,
			PlasticityEnabled:    false,
		},
		Persistence: PersistenceConfig{
			CheckpointIntervalSeconds: 300,
			DriveBackupEnabled:        false,
		},
	}
	cfg.ApplyDefaults()
	return cfg
}

// ApplyDefaults fills any omitted optional fields with deterministic defaults.
func (c *Config) ApplyDefaults() {
	if c.ExperimentID == "" {
		c.ExperimentID = "exp-default"
	}
	if c.World.FoodEnergy <= 0 {
		c.World.FoodEnergy = 10.0
	}
	if c.World.FoodRegrowthRate <= 0 {
		c.World.FoodRegrowthRate = 0.008
	}
	if c.World.DayCycleTicks == 0 {
		c.World.DayCycleTicks = 400
	}
	if c.World.SeasonCycleTicks == 0 {
		c.World.SeasonCycleTicks = 16000 // 40 days/year = 10 days per season
	}
	if c.Population.StartMode == "" {
		c.Population.StartMode = "primordial"
	}
	if c.Population.InitialEnergy <= 0 {
		c.Population.InitialEnergy = 75.0
	}
	if c.Population.PredatorRatio <= 0 {
		c.Population.PredatorRatio = 0.05
	}
	if c.Population.ScavengerRatio <= 0 {
		c.Population.ScavengerRatio = 0.10
	}
	if c.Population.MaxEnergy <= 0 {
		c.Population.MaxEnergy = 200.0
	}
	if c.Population.ReproThreshold <= 0 {
		c.Population.ReproThreshold = 130.0
	}
	if c.Population.MaxAge == 0 {
		c.Population.MaxAge = 2400
	}
	if c.Population.VisionRange <= 0 {
		c.Population.VisionRange = 28.0
	}
	if c.Population.MaxSpeed <= 0 {
		c.Population.MaxSpeed = 2.0
	}
	if c.Brain.MaxNeurons <= 0 {
		c.Brain.MaxNeurons = 64
	}
}

// Validate checks that configuration values are within valid bounds.
func (c Config) Validate() error {
	if c.ExperimentID == "" {
		return errors.New("experiment_id must not be empty")
	}
	if c.World.Width <= 0 || c.World.Height <= 0 {
		return errors.New("world width and height must be positive")
	}
	if c.World.FoodDensity < 0 || c.World.FoodDensity > 1 {
		return errors.New("world food_density must be in [0, 1]")
	}
	if c.Population.InitialSize < 0 {
		return errors.New("population initial_size must be non-negative")
	}
	if c.Population.MaximumSize <= 0 {
		return errors.New("population maximum_size must be positive")
	}
	if c.Population.InitialSize > c.Population.MaximumSize {
		return errors.New("population initial_size must not exceed maximum_size")
	}
	if c.Population.StartMode != "primordial" && c.Population.StartMode != "seeded" {
		return errors.New("population start_mode must be \"primordial\" or \"seeded\"")
	}
	if c.Evolution.MutationRate < 0 || c.Evolution.MutationRate > 1 {
		return errors.New("evolution mutation_rate must be in [0, 1]")
	}
	if c.Brain.InitialNeurons < 0 {
		return errors.New("brain initial_neurons must be non-negative")
	}
	if c.Population.ReproThreshold > c.Population.MaxEnergy {
		return errors.New("population repro_threshold must not exceed max_energy")
	}
	return nil
}

// LoadConfig reads, decodes, applies defaults to, and validates a JSON config file.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid config %q: %w", path, err)
	}
	return cfg, nil
}
