package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

func Open(dbPath string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(10000)&_pragma=foreign_keys(ON)&_pragma=cache_size(-65536)", filepath.ToSlash(dbPath))
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single writer friendliness while supporting concurrent reads in WAL.
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(4)
	if err := Migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func Migrate(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS fleets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE,
			customer_label TEXT NOT NULL DEFAULT '',
			vehicle_type TEXT NOT NULL DEFAULT '',
			color TEXT NOT NULL DEFAULT '#DC2626',
			description TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);`,
		`CREATE TABLE IF NOT EXISTS drivers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			phone TEXT NOT NULL DEFAULT '',
			license_no TEXT NOT NULL DEFAULT '',
			license_type TEXT NOT NULL DEFAULT 'A2',
			experience_years INTEGER NOT NULL DEFAULT 5,
			status TEXT NOT NULL DEFAULT 'active',
			safety_score REAL NOT NULL DEFAULT 95.0,
			avatar_color TEXT NOT NULL DEFAULT '#DC2626',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);`,
		`CREATE TABLE IF NOT EXISTS vehicles (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			fleet_id INTEGER NOT NULL,
			driver_id INTEGER,
			plate_no TEXT NOT NULL UNIQUE,
			vehicle_category TEXT NOT NULL DEFAULT '',
			device_code TEXT NOT NULL DEFAULT '',
			sim_card TEXT NOT NULL DEFAULT '',
			source_file TEXT NOT NULL DEFAULT '',
			source_format TEXT NOT NULL DEFAULT '',
			total_mileage_km REAL NOT NULL DEFAULT 0,
			period_mileage_km REAL NOT NULL DEFAULT 0,
			raw_point_count INTEGER NOT NULL DEFAULT 0,
			clean_point_count INTEGER NOT NULL DEFAULT 0,
			moving_point_count INTEGER NOT NULL DEFAULT 0,
			max_speed REAL NOT NULL DEFAULT 0,
			avg_moving_speed REAL NOT NULL DEFAULT 0,
			last_lng REAL NOT NULL DEFAULT 0,
			last_lat REAL NOT NULL DEFAULT 0,
			last_speed REAL NOT NULL DEFAULT 0,
			last_direction TEXT NOT NULL DEFAULT '',
			last_address TEXT NOT NULL DEFAULT '',
			last_status_text TEXT NOT NULL DEFAULT '',
			last_seen_at TEXT NOT NULL DEFAULT '',
			current_state TEXT NOT NULL DEFAULT 'parked',
			fuel_level REAL NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY(fleet_id) REFERENCES fleets(id),
			FOREIGN KEY(driver_id) REFERENCES drivers(id)
		);`,
		`CREATE TABLE IF NOT EXISTS stations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			code TEXT NOT NULL DEFAULT '',
			station_type TEXT NOT NULL DEFAULT 'delivery',
			address TEXT NOT NULL DEFAULT '',
			district TEXT NOT NULL DEFAULT '',
			lng REAL NOT NULL,
			lat REAL NOT NULL,
			fence_radius_m INTEGER NOT NULL DEFAULT 300,
			fence_polygon_json TEXT NOT NULL DEFAULT '',
			dwell_threshold_min INTEGER NOT NULL DEFAULT 120,
			visit_count INTEGER NOT NULL DEFAULT 0,
			vehicle_count INTEGER NOT NULL DEFAULT 0,
			avg_dwell_min REAL NOT NULL DEFAULT 0,
			contact_name TEXT NOT NULL DEFAULT '',
			contact_phone TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL DEFAULT 'clustered',
			status TEXT NOT NULL DEFAULT 'active',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);`,
		`CREATE TABLE IF NOT EXISTS routes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			code TEXT NOT NULL DEFAULT '',
			fleet_id INTEGER,
			origin_station_id INTEGER,
			dest_station_id INTEGER,
			distance_km REAL NOT NULL DEFAULT 0,
			est_duration_min INTEGER NOT NULL DEFAULT 60,
			speed_limit_kmh REAL NOT NULL DEFAULT 80,
			deviation_tolerance_m INTEGER NOT NULL DEFAULT 500,
			polyline_json TEXT NOT NULL DEFAULT '[]',
			trip_count INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'active',
			source TEXT NOT NULL DEFAULT 'extracted',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY(fleet_id) REFERENCES fleets(id)
		);`,
		`CREATE TABLE IF NOT EXISTS route_stations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			route_id INTEGER NOT NULL,
			station_id INTEGER NOT NULL,
			seq INTEGER NOT NULL,
			eta_offset_min INTEGER NOT NULL DEFAULT 0,
			FOREIGN KEY(route_id) REFERENCES routes(id) ON DELETE CASCADE,
			FOREIGN KEY(station_id) REFERENCES stations(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS dispatch_orders (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			order_no TEXT NOT NULL UNIQUE,
			vehicle_id INTEGER,
			driver_id INTEGER,
			route_id INTEGER,
			origin_name TEXT NOT NULL DEFAULT '',
			dest_name TEXT NOT NULL DEFAULT '',
			cargo_name TEXT NOT NULL DEFAULT '',
			weight_tons REAL NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'pending',
			priority TEXT NOT NULL DEFAULT 'normal',
			planned_departure TEXT NOT NULL DEFAULT '',
			planned_arrival TEXT NOT NULL DEFAULT '',
			progress_pct INTEGER NOT NULL DEFAULT 0,
			remark TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY(vehicle_id) REFERENCES vehicles(id),
			FOREIGN KEY(driver_id) REFERENCES drivers(id),
			FOREIGN KEY(route_id) REFERENCES routes(id)
		);`,
		`CREATE TABLE IF NOT EXISTS track_points_raw (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			vehicle_id INTEGER NOT NULL,
			seq_no INTEGER NOT NULL DEFAULT 0,
			server_time TEXT NOT NULL,
			device_time TEXT NOT NULL,
			vehicle_status TEXT NOT NULL DEFAULT '',
			speed REAL NOT NULL DEFAULT 0,
			direction TEXT NOT NULL DEFAULT '',
			heading REAL NOT NULL DEFAULT 0,
			mileage REAL NOT NULL DEFAULT 0,
			temp1 TEXT NOT NULL DEFAULT '',
			humidity1 TEXT NOT NULL DEFAULT '',
			fuel1 REAL NOT NULL DEFAULT 0,
			fuel2 REAL NOT NULL DEFAULT 0,
			address TEXT NOT NULL DEFAULT '',
			remark TEXT NOT NULL DEFAULT '',
			raw_lng REAL NOT NULL DEFAULT 0,
			raw_lat REAL NOT NULL DEFAULT 0,
			gcj_lng REAL NOT NULL DEFAULT 0,
			gcj_lat REAL NOT NULL DEFAULT 0,
			status_text TEXT NOT NULL DEFAULT '',
			alarm_text TEXT NOT NULL DEFAULT '',
			is_reupload INTEGER NOT NULL DEFAULT 0,
			FOREIGN KEY(vehicle_id) REFERENCES vehicles(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS clean_jobs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			vehicle_id INTEGER,
			params_json TEXT NOT NULL,
			total_raw_points INTEGER NOT NULL DEFAULT 0,
			kept_points INTEGER NOT NULL DEFAULT 0,
			removed_points INTEGER NOT NULL DEFAULT 0,
			dedup_removed INTEGER NOT NULL DEFAULT 0,
			coord_removed INTEGER NOT NULL DEFAULT 0,
			jump_removed INTEGER NOT NULL DEFAULT 0,
			drift_removed INTEGER NOT NULL DEFAULT 0,
			reorder_count INTEGER NOT NULL DEFAULT 0,
			reupload_count INTEGER NOT NULL DEFAULT 0,
			raw_distance_km REAL NOT NULL DEFAULT 0,
			clean_distance_km REAL NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'done',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);`,
		`CREATE TABLE IF NOT EXISTS track_points_clean (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			job_id INTEGER NOT NULL,
			vehicle_id INTEGER NOT NULL,
			raw_id INTEGER NOT NULL,
			device_time TEXT NOT NULL,
			lng REAL NOT NULL,
			lat REAL NOT NULL,
			speed REAL NOT NULL DEFAULT 0,
			heading REAL NOT NULL DEFAULT 0,
			mileage REAL NOT NULL DEFAULT 0,
			address TEXT NOT NULL DEFAULT '',
			status_text TEXT NOT NULL DEFAULT '',
			is_reupload INTEGER NOT NULL DEFAULT 0,
			is_kept INTEGER NOT NULL DEFAULT 1,
			filter_reason TEXT NOT NULL DEFAULT '',
			FOREIGN KEY(job_id) REFERENCES clean_jobs(id) ON DELETE CASCADE,
			FOREIGN KEY(vehicle_id) REFERENCES vehicles(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS stop_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			vehicle_id INTEGER NOT NULL,
			station_id INTEGER,
			start_time TEXT NOT NULL,
			end_time TEXT NOT NULL,
			duration_min REAL NOT NULL DEFAULT 0,
			lng REAL NOT NULL,
			lat REAL NOT NULL,
			address TEXT NOT NULL DEFAULT '',
			point_count INTEGER NOT NULL DEFAULT 0,
			acc_off INTEGER NOT NULL DEFAULT 1,
			FOREIGN KEY(vehicle_id) REFERENCES vehicles(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS alerts (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			vehicle_id INTEGER NOT NULL,
			driver_id INTEGER,
			category TEXT NOT NULL,
			severity TEXT NOT NULL DEFAULT 'warning',
			title TEXT NOT NULL,
			content TEXT NOT NULL DEFAULT '',
			source TEXT NOT NULL DEFAULT 'rule',
			occurred_at TEXT NOT NULL,
			lng REAL NOT NULL DEFAULT 0,
			lat REAL NOT NULL DEFAULT 0,
			address TEXT NOT NULL DEFAULT '',
			speed REAL NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'pending',
			handle_note TEXT NOT NULL DEFAULT '',
			handled_by TEXT NOT NULL DEFAULT '',
			handled_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY(vehicle_id) REFERENCES vehicles(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS daily_vehicle_stats (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			vehicle_id INTEGER NOT NULL,
			stat_date TEXT NOT NULL,
			point_count INTEGER NOT NULL DEFAULT 0,
			moving_points INTEGER NOT NULL DEFAULT 0,
			distance_km REAL NOT NULL DEFAULT 0,
			max_speed REAL NOT NULL DEFAULT 0,
			avg_speed REAL NOT NULL DEFAULT 0,
			alert_count INTEGER NOT NULL DEFAULT 0,
			stop_count INTEGER NOT NULL DEFAULT 0,
			active_hours REAL NOT NULL DEFAULT 0,
			UNIQUE(vehicle_id, stat_date),
			FOREIGN KEY(vehicle_id) REFERENCES vehicles(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS hourly_fleet_stats (
			fleet_id INTEGER NOT NULL,
			hour INTEGER NOT NULL,
			active_vehicles INTEGER NOT NULL DEFAULT 0,
			point_count INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY(fleet_id, hour)
		);`,
		`CREATE TABLE IF NOT EXISTS driver_profiles (
			vehicle_id INTEGER PRIMARY KEY,
			driver_id INTEGER,
			fleet_id INTEGER NOT NULL,
			energy_type TEXT NOT NULL DEFAULT 'fuel',
			period_mileage_km REAL NOT NULL DEFAULT 0,
			avg_daily_km REAL NOT NULL DEFAULT 0,
			est_monthly_km REAL NOT NULL DEFAULT 0,
			active_days INTEGER NOT NULL DEFAULT 0,
			moving_points INTEGER NOT NULL DEFAULT 0,
			night_moving_points INTEGER NOT NULL DEFAULT 0,
			night_ratio_pct REAL NOT NULL DEFAULT 0,
			idle_hours REAL NOT NULL DEFAULT 0,
			overspeed_count INTEGER NOT NULL DEFAULT 0,
			fatigue_count INTEGER NOT NULL DEFAULT 0,
			parking_timeout_count INTEGER NOT NULL DEFAULT 0,
			total_alerts INTEGER NOT NULL DEFAULT 0,
			safety_score REAL NOT NULL DEFAULT 95.0,
			top_cities TEXT NOT NULL DEFAULT '',
			est_monthly_energy_cost REAL NOT NULL DEFAULT 0,
			value_tier TEXT NOT NULL DEFAULT 'C',
			value_score REAL NOT NULL DEFAULT 0,
			tags_json TEXT NOT NULL DEFAULT '[]',
			updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			FOREIGN KEY(vehicle_id) REFERENCES vehicles(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS package_catalog (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			code TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			category TEXT NOT NULL,
			energy_scope TEXT NOT NULL DEFAULT 'all',
			price_label TEXT NOT NULL DEFAULT '',
			discount_desc TEXT NOT NULL DEFAULT '',
			benefit_highlights TEXT NOT NULL DEFAULT '',
			color TEXT NOT NULL DEFAULT '#dc2626',
			status TEXT NOT NULL DEFAULT 'active',
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);`,
		`CREATE TABLE IF NOT EXISTS package_recommendations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			vehicle_id INTEGER NOT NULL,
			driver_id INTEGER,
			package_id INTEGER NOT NULL,
			priority_score REAL NOT NULL DEFAULT 0,
			est_monthly_saving REAL NOT NULL DEFAULT 0,
			reason TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			note TEXT NOT NULL DEFAULT '',
			updated_at TEXT NOT NULL DEFAULT (datetime('now','localtime')),
			UNIQUE(vehicle_id, package_id),
			FOREIGN KEY(vehicle_id) REFERENCES vehicles(id) ON DELETE CASCADE,
			FOREIGN KEY(package_id) REFERENCES package_catalog(id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_rec_status_score ON package_recommendations(status, priority_score DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_rec_package ON package_recommendations(package_id);`,
		`CREATE INDEX IF NOT EXISTS idx_profile_tier ON driver_profiles(value_tier, value_score DESC);`,
		`CREATE TABLE IF NOT EXISTS import_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			file_path TEXT NOT NULL,
			plate_no TEXT NOT NULL DEFAULT '',
			fleet_name TEXT NOT NULL DEFAULT '',
			format TEXT NOT NULL DEFAULT '',
			row_count INTEGER NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'ok',
			message TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL DEFAULT (datetime('now','localtime'))
		);`,
		`CREATE INDEX IF NOT EXISTS idx_raw_vehicle_time ON track_points_raw(vehicle_id, device_time);`,
		`CREATE INDEX IF NOT EXISTS idx_raw_time ON track_points_raw(device_time);`,
		`CREATE INDEX IF NOT EXISTS idx_clean_job_vehicle_time ON track_points_clean(job_id, vehicle_id, device_time);`,
		`CREATE INDEX IF NOT EXISTS idx_clean_vehicle_kept_time ON track_points_clean(vehicle_id, is_kept, device_time);`,
		`CREATE INDEX IF NOT EXISTS idx_stop_vehicle_time ON stop_events(vehicle_id, start_time);`,
		`CREATE INDEX IF NOT EXISTS idx_stop_station ON stop_events(station_id);`,
		`CREATE INDEX IF NOT EXISTS idx_alerts_status_time ON alerts(status, severity, occurred_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_alerts_vehicle_time ON alerts(vehicle_id, occurred_at DESC);`,
		`CREATE INDEX IF NOT EXISTS idx_alerts_category ON alerts(category);`,
		`CREATE INDEX IF NOT EXISTS idx_orders_status ON dispatch_orders(status);`,
		`CREATE INDEX IF NOT EXISTS idx_daily_stats_date ON daily_vehicle_stats(stat_date);`,
	}

	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return fmt.Errorf("migrate stmt failed: %w\nSQL: %s", err, s)
		}
	}
	return nil
}

// RefreshHourlyStats rebuilds the pre-aggregated hourly_fleet_stats table from track_points_raw.
func RefreshHourlyStats(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM hourly_fleet_stats`); err != nil {
		_ = tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`
		INSERT INTO hourly_fleet_stats (fleet_id, hour, active_vehicles, point_count)
		SELECT v.fleet_id,
			CAST(strftime('%H', r.device_time) AS INTEGER) AS hr,
			COUNT(DISTINCT CASE WHEN r.speed > 2 THEN r.vehicle_id END),
			COUNT(*)
		FROM track_points_raw r
		JOIN vehicles v ON v.id = r.vehicle_id
		GROUP BY v.fleet_id, hr`); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// EnsureHourlyStats populates hourly_fleet_stats once if empty and raw track data exists.
func EnsureHourlyStats(db *sql.DB) error {
	var cnt, rawCnt int
	_ = db.QueryRow(`SELECT COUNT(*) FROM hourly_fleet_stats`).Scan(&cnt)
	if cnt > 0 {
		return nil
	}
	_ = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM track_points_raw LIMIT 1)`).Scan(&rawCnt)
	if rawCnt == 0 {
		return nil
	}
	return RefreshHourlyStats(db)
}
