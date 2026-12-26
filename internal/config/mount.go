package config

// MountConfig controls the optional native disk mount feature.
type MountConfig struct {
	// Enabled is the user-controlled master switch for native disk mounts.
	// It defaults to false; Windows additionally guides official WinFsp
	// installation when the switch is turned on.
	Enabled bool `toml:"enabled"`
}

// DefaultMountConfig returns the default, disabled mount configuration.
func DefaultMountConfig() MountConfig {
	return MountConfig{Enabled: false}
}
