package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPPort                  string
	DatabaseDriver            string
	DatabaseDSN               string
	CORSAllowedOrigins        []string
	CalculationHistoryEnabled bool
	MaxSubnetResults          int
}

func Load() Config {
	return Config{
		HTTPPort:                  env("HTTP_PORT", "8080"),
		DatabaseDriver:            env("DATABASE_DRIVER", "sqlite"),
		DatabaseDSN:               env("DATABASE_DSN", "ipcalc.db"),
		CORSAllowedOrigins:        splitCSV(env("CORS_ALLOWED_ORIGINS", "http://localhost:5173")),
		CalculationHistoryEnabled: envBool("CALCULATION_HISTORY_ENABLED", true),
		MaxSubnetResults:          envInt("MAX_SUBNET_RESULTS", 1024),
	}
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
