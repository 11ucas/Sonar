package engine

import "github.com/11ucas/sonar/internal/config"

func clonePolicyConfig(cfg config.PolicyConfig) config.PolicyConfig {
	out := cfg
	if len(cfg.Hosts) > 0 {
		out.Hosts = make([]config.PolicyHostRule, len(cfg.Hosts))
		for i, host := range cfg.Hosts {
			out.Hosts[i] = host
			out.Hosts[i].AllowedRoots = append([]string(nil), host.AllowedRoots...)
		}
	}
	out.DenylistExceptions = append([]string(nil), cfg.DenylistExceptions...)
	out.Exec.AllowedCommands = append([]string(nil), cfg.Exec.AllowedCommands...)
	out.Exec.DeniedPatterns = append([]string(nil), cfg.Exec.DeniedPatterns...)
	return out
}
