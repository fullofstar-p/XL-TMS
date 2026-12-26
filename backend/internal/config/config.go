package config

import (
	"os"
	"path/filepath"
)

type Config struct {
	Addr         string
	DBPath       string
	TrackDataDir string
	StagingDir   string
	CoordSystem  string // "wgs84" or "gcj02"
	StaticDir    string
}

func Load() Config {
	root := findRoot()
	return Config{
		Addr:         getEnv("XL_TMS_ADDR", ":8080"),
		DBPath:       getEnv("XL_TMS_DB", filepath.Join(root, "data", "xl_tms.db")),
		TrackDataDir: getEnv("XL_TMS_TRACK_DIR", filepath.Join(root, "track 2026.01.01-2026.01.07")),
		StagingDir:   getEnv("XL_TMS_STAGING_DIR", filepath.Join(root, "data", "staging_csv")),
		CoordSystem:  getEnv("XL_TMS_COORD_SYSTEM", "wgs84"),
		StaticDir:    getEnv("XL_TMS_STATIC_DIR", filepath.Join(root, "frontend", "dist")),
	}
}

func findRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	// If running from backend/, go up one level.
	if filepath.Base(wd) == "backend" {
		return filepath.Dir(wd)
	}
	return wd
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
