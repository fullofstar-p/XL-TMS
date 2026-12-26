package main

import (
	"flag"
	"log"
	"path/filepath"

	"xl-tms/internal/config"
	"xl-tms/internal/db"
	"xl-tms/internal/ingest"
)

func main() {
	reset := flag.Bool("reset", true, "clear existing tables before importing")
	coord := flag.String("coord", "", "source coordinate system: wgs84 or gcj02")
	flag.Parse()

	cfg := config.Load()
	if *coord != "" {
		cfg.CoordSystem = *coord
	}

	sqlDB, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer sqlDB.Close()

	scriptPath := filepath.Join(filepath.Dir(cfg.TrackDataDir), "backend", "scripts", "convert_xls.py")
	if err := ingest.RunImport(ingest.Options{
		DB:            sqlDB,
		TrackDir:      cfg.TrackDataDir,
		StagingDir:    cfg.StagingDir,
		CoordSystem:   cfg.CoordSystem,
		ScriptPath:    scriptPath,
		ResetExisting: *reset,
	}); err != nil {
		log.Fatalf("import failed: %v", err)
	}
}
