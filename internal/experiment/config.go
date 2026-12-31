package experiment

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

const (
	defaultExperimentID              = "exp-001"
	fallbackExperimentID             = "exp-default"
	defaultSeed                      = 42
	defaultWorldWidth                = 520.0
	defaultWorldHeight               = 320.0
	defaultFoodDensity               = 0.14
	defaultFoodEnergy                = 12.0
	defaultFoodRegrowthRate          = 0.0030
	defaultDayCycleTicks             = 400
	defaultSeasonCycleTicks          = 32000 // 80 days/year = 20 days (8,000 ticks) per season
	defaultSummerGrowthBonus         = 0.45  // Peak Summer regrowth = 1.45x
	defaultWinterGrowthDrop          = 0.85  // Deep Winter regrowth = 0.15x
	defaultCorpseFullRotTicks        = 300   // Decay units for fresh kill -> full carrion (~100t Summer, ~300t Winter)
	defaultCorpseDecayTicks          = 14400 // Decay units before uneaten carcass decomposes into soil (~4,800t Summer, ~14,400t frozen Winter)
	maxSummerGrowthBonus             = 2.0
	maxWinterGrowthDrop              = 0.95
	defaultFoodZoneCount             = 8
	defaultSafeZoneCount             = 36
	defaultObstacleCount             = 10
	defaultRidgeShare                = 0.40
	defaultAmbientLightScale         = 1.0
	defaultInitialPopSize            = 800
	defaultInitialEnergy             = 220.0
	defaultMaxEnergy                 = 500.0
	defaultReproThreshold            = 320.0
	defaultVisionRange               = 28.0
	defaultMaxSpeed                  = 2.0
	defaultMutationRate              = 0.02
	defaultInitialNeurons            = 31
	defaultCheckpointIntervalSeconds = 300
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
	Width              float64 `json:"width"`
	Height             float64 `json:"height"`
	FoodDensity        float64 `json:"food_density"`
	FoodEnergy         float64 `json:"food_energy,omitempty"`
	FoodRegrowthRate   float64 `json:"food_regrowth_rate,omitempty"`
	DayCycleTicks      uint64  `json:"day_cycle_ticks,omitempty"`
	SeasonCycleTicks   uint64  `json:"season_cycle_ticks,omitempty"`
	SummerGrowthBonus  float64 `json:"summer_growth_bonus,omitempty"`
	WinterGrowthDrop   float64 `json:"winter_growth_drop,omitempty"`
	CorpseFullRotTicks uint16  `json:"corpse_full_rot_ticks,omitempty"`
	CorpseDecayTicks   uint16  `json:"corpse_decay_ticks,omitempty"`
	FoodZoneCount      int     `json:"food_zone_count,omitempty"`
	SafeZoneCount      int     `json:"safe_zone_count,omitempty"`
	ObstacleCount      int     `json:"obstacle_count,omitempty"`
	RidgeShare         float64 `json:"ridge_share,omitempty"`
	ThermalGradient    float64 `json:"thermal_gradient,omitempty"`
	AmbientLightScale  float64 `json:"ambient_light_scale,omitempty"`
}

// PopulationConfig defines organism counts and lifecycle bounds.
type PopulationConfig struct {
	InitialSize    int     `json:"initial_size"`
	MaximumSize    int     `json:"maximum_size,omitempty"` // 0 = unlimited (nature enforces carrying capacity)
	InitialEnergy  float64 `json:"initial_energy,omitempty"`
	MaxEnergy      float64 `json:"max_energy,omitempty"`
	ReproThreshold float64 `json:"repro_threshold,omitempty"`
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
}

// PersistenceConfig defines checkpointing and backup settings.
type PersistenceConfig struct {
	CheckpointIntervalSeconds int  `json:"checkpoint_interval_seconds"`
	DriveBackupEnabled        bool `json:"drive_backup_enabled"`
}

// DefaultConfig returns a complete baseline configuration with tuned defaults.
func DefaultConfig() Config {
	cfg := Config{
		ExperimentID: defaultExperimentID,
		Seed:         defaultSeed,
		World: WorldConfig{
			Width:       defaultWorldWidth,
			Height:      defaultWorldHeight,
			FoodDensity: defaultFoodDensity,
		},
		Population: PopulationConfig{
			InitialSize: defaultInitialPopSize,
		},
		Evolution: EvolutionConfig{
			MutationRate: defaultMutationRate,
		},
		Brain: BrainConfig{
			InitialNeurons:       defaultInitialNeurons,
			RecurrentConnections: true,
			PlasticityEnabled:    true,
		},
		Persistence: PersistenceConfig{
			CheckpointIntervalSeconds: defaultCheckpointIntervalSeconds,
			DriveBackupEnabled:        false,
		},
	}
	cfg.ApplyDefaults()
	return cfg
}

// ApplyDefaults fills any omitted optional fields with deterministic defaults.
func (c *Config) ApplyDefaults() {
	if c.ExperimentID == "" {
		c.ExperimentID = fallbackExperimentID
	}
	if c.World.FoodEnergy <= 0 {
		c.World.FoodEnergy = defaultFoodEnergy
	}
	if c.World.FoodRegrowthRate <= 0 {
		c.World.FoodRegrowthRate = defaultFoodRegrowthRate
	}
	if c.World.DayCycleTicks == 0 {
		c.World.DayCycleTicks = defaultDayCycleTicks
	}
	if c.World.SeasonCycleTicks == 0 {
		c.World.SeasonCycleTicks = defaultSeasonCycleTicks
	}
	if c.World.SummerGrowthBonus == 0 {
		c.World.SummerGrowthBonus = defaultSummerGrowthBonus
	}
	if c.World.WinterGrowthDrop == 0 {
		c.World.WinterGrowthDrop = defaultWinterGrowthDrop
	}
	if c.World.CorpseFullRotTicks == 0 {
		c.World.CorpseFullRotTicks = defaultCorpseFullRotTicks
	}
	if c.World.CorpseDecayTicks == 0 {
		c.World.CorpseDecayTicks = defaultCorpseDecayTicks
	}
	if c.World.FoodZoneCount == 0 {
		c.World.FoodZoneCount = defaultFoodZoneCount
	}
	if c.World.SafeZoneCount == 0 {
		c.World.SafeZoneCount = defaultSafeZoneCount
	}
	if c.World.ObstacleCount == 0 {
		c.World.ObstacleCount = defaultObstacleCount
	}
	if c.World.RidgeShare == 0 {
		c.World.RidgeShare = defaultRidgeShare
	}
	if c.World.AmbientLightScale == 0 {
		c.World.AmbientLightScale = defaultAmbientLightScale
	}
	if c.Population.InitialEnergy <= 0 {
		c.Population.InitialEnergy = defaultInitialEnergy
	}
	if c.Population.MaxEnergy <= 0 {
		c.Population.MaxEnergy = defaultMaxEnergy
	}
	if c.Population.ReproThreshold <= 0 {
		c.Population.ReproThreshold = defaultReproThreshold
	}
	if c.Population.VisionRange <= 0 {
		c.Population.VisionRange = defaultVisionRange
	}
	if c.Population.MaxSpeed <= 0 {
		c.Population.MaxSpeed = defaultMaxSpeed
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
	if c.World.FoodZoneCount < 0 || c.World.SafeZoneCount < 0 || c.World.ObstacleCount < 0 {
		return errors.New("world zone and obstacle counts must be >= 0")
	}
	if c.World.RidgeShare < 0 || c.World.RidgeShare > 1 {
		return errors.New("world ridge_share must be in [0, 1]")
	}
	if c.World.SummerGrowthBonus < 0 || c.World.SummerGrowthBonus > maxSummerGrowthBonus {
		return fmt.Errorf("world summer_growth_bonus must be in [0, %.2f]", maxSummerGrowthBonus)
	}
	if c.World.WinterGrowthDrop < 0 || c.World.WinterGrowthDrop > maxWinterGrowthDrop {
		return fmt.Errorf("world winter_growth_drop must be in [0, %.2f]", maxWinterGrowthDrop)
	}
	if c.World.CorpseFullRotTicks == 0 {
		return errors.New("world corpse_full_rot_ticks must be > 0")
	}
	if c.World.CorpseDecayTicks < c.World.CorpseFullRotTicks {
		return errors.New("world corpse_decay_ticks must be >= corpse_full_rot_ticks")
	}
	if c.World.ThermalGradient < 0 || c.World.ThermalGradient > 1 {
		return errors.New("world thermal_gradient must be in [0, 1]")
	}
	if c.World.AmbientLightScale <= 0 || c.World.AmbientLightScale > 1 {
		return errors.New("world ambient_light_scale must be in (0, 1]")
	}
	if c.Population.InitialSize < 0 {
		return errors.New("population initial_size must be non-negative")
	}
	if c.Population.MaximumSize < 0 {
		return errors.New("population maximum_size must be non-negative (0 for unlimited)")
	}
	if c.Population.MaximumSize > 0 && c.Population.InitialSize > c.Population.MaximumSize {
		return errors.New("population initial_size must not exceed maximum_size")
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
