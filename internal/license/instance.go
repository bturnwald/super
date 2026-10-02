package license

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

// InstanceConfig is persisted to config/instance.json on first boot and never regenerated.
type InstanceConfig struct {
	InstanceID  string    `json:"instance_id"`
	GeneratedAt time.Time `json:"generated_at"`
	Nickname    string    `json:"nickname,omitempty"`
	Address     string    `json:"address,omitempty"`
}

// LoadOrCreateInstance reads configDir/instance.json, creating a new UUID v4 instance
// if the file does not exist. The directory is created if needed.
func LoadOrCreateInstance(configDir string) (*InstanceConfig, error) {
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(configDir, "instance.json")
	data, err := os.ReadFile(path)
	if err == nil {
		var cfg InstanceConfig
		if jsonErr := json.Unmarshal(data, &cfg); jsonErr == nil && cfg.InstanceID != "" {
			return &cfg, nil
		}
	}
	cfg := &InstanceConfig{
		InstanceID:  uuid.New().String(),
		GeneratedAt: time.Now().UTC(),
	}
	return cfg, SaveInstance(configDir, cfg)
}

// SaveInstance persists cfg to configDir/instance.json atomically.
func SaveInstance(configDir string, cfg *InstanceConfig) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(filepath.Join(configDir, "instance.json"), data)
}
