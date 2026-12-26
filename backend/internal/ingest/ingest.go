package ingest

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"xl-tms/internal/alert"
	"xl-tms/internal/cleaning"
	"xl-tms/internal/db"
	"xl-tms/internal/geo"
	"xl-tms/internal/model"
)

const timeLayout = "2006-01-02 15:04:05"

var fleetMeta = map[string]struct {
	Color       string
	VehicleType string
	Desc        string
}{
	"新能源厢式":    {Color: "#10B981", VehicleType: "纯电动厢式货车", Desc: "城市绿色低碳配送主力车队"},
	"祥龙大件牵引":   {Color: "#DC2626", VehicleType: "大件特种牵引车", Desc: "超限重型装备与特种干线牵引"},
	"配送厢式":     {Color: "#F59E0B", VehicleType: "城配厢式货车", Desc: "京津冀区域商超及门店短驳配送"},
	"配送重型半挂牵引": {Color: "#2563EB", VehicleType: "重型半挂牵引车", Desc: "跨省干线与大宗仓间运输主力"},
}

var demoSurnames = []string{"张", "王", "李", "赵", "刘", "陈", "杨", "黄", "周", "吴", "徐", "孙", "马", "朱", "胡", "林", "郭", "何", "高", "罗"}
var demoGiven = []string{"建国", "志强", "明辉", "海峰", "军", "伟", "磊", "勇", "鹏飞", "浩然", "国强", "文博", "晓东", "德明", "超", "凯", "翔", "涛", "刚", "杰", "振华", "长青"}

type Options struct {
	DB           *sql.DB
	TrackDir     string
	StagingDir   string
	CoordSystem  string // "wgs84" or "gcj02"
	ScriptPath   string
	ResetExisting bool
}

type parsedRow struct {
	seqNo         int
	plateNo       string
	customer      string
	serverTime    string
	deviceTime    string
	parsedDevTime time.Time
	vehicleStatus string
	deviceCode    string
	simCard       string
	speed         float64
	direction     string
	heading       float64
	mileage       float64
	temp1         string
	humidity1     string
	fuel1         float64
	fuel2         float64
	address       string
	remark        string
	rawLng        float64
	rawLat        float64
	gcjLng        float64
	gcjLat        float64
	statusText    string
	alarmText     string
	isReupload    int
}

func RunImport(opts Options) error {
	start := time.Now()
	if opts.CoordSystem == "" {
		opts.CoordSystem = "wgs84"
	}

	if opts.ResetExisting {
		log.Println("[import] Clearing existing data...")
		tables := []string{
			"track_points_clean", "clean_jobs", "track_points_raw",
			"stop_events", "alerts", "daily_vehicle_stats",
			"dispatch_orders", "route_stations", "routes",
			"stations", "vehicles", "drivers", "fleets", "import_logs",
		}
		for _, t := range tables {
			if _, err := opts.DB.Exec("DELETE FROM " + t); err != nil {
				return fmt.Errorf("clear %s: %w", t, err)
			}
		}
	}

	// Ensure OLE2 .xls files are converted to staging CSVs if needed.
	files, err := collectTrackFiles(opts.TrackDir)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("no track files found in %s", opts.TrackDir)
	}

	needConvert := false
	for _, f := range files {
		if f.Format == "xls" {
			csvPath := filepath.Join(opts.StagingDir, f.Fleet, f.Stem+".csv")
			if _, err := os.Stat(csvPath); os.IsNotExist(err) {
				needConvert = true
				break
			}
		}
	}
	if needConvert {
		log.Printf("[import] Converting OLE2 .xls files via %s ...", opts.ScriptPath)
		cmd := exec.Command("python", opts.ScriptPath, opts.TrackDir, opts.StagingDir)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("convert_xls.py failed: %w", err)
		}
	}

	// Seed fleets
	fleetIDs := map[string]int64{}
	for name, meta := range fleetMeta {
		id, err := upsertFleet(opts.DB, name, meta.VehicleType, meta.Color, meta.Desc)
		if err != nil {
			return err
		}
		fleetIDs[name] = id
	}

	defaultParams := cleaning.DefaultParams()
	paramsJSON, _ := json.Marshal(defaultParams)

	var totalRawAll, totalKeptAll, totalAlertsAll int
	var cleanJobID int64

	// Create one global baseline clean job record
	res, err := opts.DB.Exec(
		`INSERT INTO clean_jobs (name, vehicle_id, params_json, status) VALUES (?, NULL, ?, 'running')`,
		"初始化全车队基线清洗", string(paramsJSON),
	)
	if err != nil {
		return err
	}
	cleanJobID, _ = res.LastInsertId()

	var aggStats cleaning.CleanStats
	cleanStart := time.Now()

	for idx, f := range files {
		fileStart := time.Now()
		fid, ok := fleetIDs[f.Fleet]
		if !ok {
			fid, err = upsertFleet(opts.DB, f.Fleet, f.Fleet, "#64748B", "导入车队")
			if err != nil {
				return err
			}
			fleetIDs[f.Fleet] = fid
		}

		var rows []parsedRow
		if f.Format == "xlsx" {
			rows, err = parseXLSX(f.Path, opts.CoordSystem)
		} else {
			csvPath := filepath.Join(opts.StagingDir, f.Fleet, f.Stem+".csv")
			rows, err = parseCSV(csvPath, opts.CoordSystem)
		}
		if err != nil {
			log.Printf("[import][ERROR] %s/%s: %v", f.Fleet, f.Name, err)
			_, _ = opts.DB.Exec(
				`INSERT INTO import_logs (file_path, plate_no, fleet_name, format, row_count, status, message, duration_ms) VALUES (?,?,?,?,?,?,?,?)`,
				f.Path, f.Stem, f.Fleet, f.Format, 0, "error", err.Error(), time.Since(fileStart).Milliseconds(),
			)
			continue
		}
		if len(rows) == 0 {
			log.Printf("[import][WARN] %s/%s has 0 rows", f.Fleet, f.Name)
			continue
		}

		plateNo := rows[0].plateNo
		if plateNo == "" {
			plateNo = f.Stem
		}
		customer := rows[0].customer
		deviceCode := rows[0].deviceCode
		simCard := rows[0].simCard
		if customer != "" {
			_, _ = opts.DB.Exec(`UPDATE fleets SET customer_label=? WHERE id=? AND customer_label=''`, customer, fid)
		}

		// Create a demo driver bound to this vehicle
		driverID, err := createDemoDriver(opts.DB, idx, f.Fleet, fleetMeta[f.Fleet].Color)
		if err != nil {
			return err
		}

		// Compute baseline vehicle metrics from raw rows
		last := rows[len(rows)-1]
		var maxSpd, movingSpdSum, minMileage, maxMileage float64
		var movingCount int
		minMileage = -1
		for _, r := range rows {
			if r.speed > maxSpd {
				maxSpd = r.speed
			}
			if r.speed > 2 {
				movingCount++
				movingSpdSum += r.speed
			}
			if r.mileage > 0 {
				if minMileage < 0 || r.mileage < minMileage {
					minMileage = r.mileage
				}
				if r.mileage > maxMileage {
					maxMileage = r.mileage
				}
			}
		}
		avgMoving := 0.0
		if movingCount > 0 {
			avgMoving = math.Round((movingSpdSum/float64(movingCount))*10) / 10
		}
		periodMileage := 0.0
		if minMileage >= 0 && maxMileage >= minMileage {
			periodMileage = math.Round((maxMileage-minMileage)*10) / 10
		}
		state := "parked"
		if last.speed > 2 {
			state = "moving"
		} else if strings.Contains(last.statusText, "ACC点火") {
			state = "idle"
		}

		vRes, err := opts.DB.Exec(`
			INSERT INTO vehicles (
				fleet_id, driver_id, plate_no, vehicle_category, device_code, sim_card,
				source_file, source_format, total_mileage_km, period_mileage_km,
				raw_point_count, moving_point_count, max_speed, avg_moving_speed,
				last_lng, last_lat, last_speed, last_direction, last_address,
				last_status_text, last_seen_at, current_state, fuel_level
			) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			fid, driverID, plateNo, customer, deviceCode, simCard,
			f.Path, f.Format, maxMileage, periodMileage,
			len(rows), movingCount, math.Round(maxSpd*10)/10, avgMoving,
			last.gcjLng, last.gcjLat, last.speed, last.direction, last.address,
			strings.TrimSpace(last.statusText), last.deviceTime, state, last.fuel1,
		)
		if err != nil {
			return fmt.Errorf("insert vehicle %s: %w", plateNo, err)
		}
		vehicleID, _ := vRes.LastInsertId()

		// Batch insert raw track points and capture inserted IDs
		rawPoints, err := insertRawPoints(opts.DB, vehicleID, rows)
		if err != nil {
			return fmt.Errorf("insert raw points for %s: %w", plateNo, err)
		}

		// Run trajectory cleaning
		cleanRes, cStats := cleaning.Run(rawPoints, defaultParams)
		aggStats.TotalRaw += cStats.TotalRaw
		aggStats.Kept += cStats.Kept
		aggStats.Removed += cStats.Removed
		aggStats.DedupRemoved += cStats.DedupRemoved
		aggStats.CoordRemoved += cStats.CoordRemoved
		aggStats.JumpRemoved += cStats.JumpRemoved
		aggStats.DriftRemoved += cStats.DriftRemoved
		aggStats.ReorderCount += cStats.ReorderCount
		aggStats.ReuploadCount += cStats.ReuploadCount
		aggStats.RawDistanceKm += cStats.RawDistanceKm
		aggStats.CleanDistanceKm += cStats.CleanDistanceKm

		if err := insertCleanPoints(opts.DB, cleanJobID, vehicleID, cleanRes); err != nil {
			return fmt.Errorf("insert clean points for %s: %w", plateNo, err)
		}

		// If period mileage was 0, fall back to clean distance
		if periodMileage == 0 && cStats.CleanDistanceKm > 0 {
			periodMileage = math.Round(cStats.CleanDistanceKm*10) / 10
		}
		_, _ = opts.DB.Exec(
			`UPDATE vehicles SET clean_point_count=?, period_mileage_km=? WHERE id=?`,
			cStats.Kept, periodMileage, vehicleID,
		)

		// Extract stop events (>= 15 min)
		stops := cleaning.ExtractStops(vehicleID, cleanRes, 15.0, 200.0)
		if err := insertStops(opts.DB, stops); err != nil {
			return fmt.Errorf("insert stops for %s: %w", plateNo, err)
		}

		// Extract driver alerts
		alerts := alert.ExtractAlerts(vehicleID, &driverID, rawPoints, f.Fleet)
		if err := insertAlerts(opts.DB, alerts); err != nil {
			return fmt.Errorf("insert alerts for %s: %w", plateNo, err)
		}

		// Adjust driver safety score slightly based on critical/warning alerts
		critCount, warnCount := 0, 0
		for _, a := range alerts {
			if a.Severity == "critical" {
				critCount++
			} else if a.Severity == "warning" {
				warnCount++
			}
		}
		score := math.Max(68, 99.0-float64(critCount)*3.2-float64(warnCount)*0.8)
		_, _ = opts.DB.Exec(`UPDATE drivers SET safety_score=? WHERE id=?`, math.Round(score*10)/10, driverID)

		// Compute daily stats for dashboard
		if err := computeDailyStats(opts.DB, vehicleID, rawPoints, alerts, stops); err != nil {
			return fmt.Errorf("daily stats for %s: %w", plateNo, err)
		}

		totalRawAll += len(rows)
		totalKeptAll += cStats.Kept
		totalAlertsAll += len(alerts)

		_, _ = opts.DB.Exec(
			`INSERT INTO import_logs (file_path, plate_no, fleet_name, format, row_count, status, message, duration_ms) VALUES (?,?,?,?,?,?,?,?)`,
			f.Path, plateNo, f.Fleet, f.Format, len(rows), "ok",
			fmt.Sprintf("kept=%d removed=%d alerts=%d stops=%d", cStats.Kept, cStats.Removed, len(alerts), len(stops)),
			time.Since(fileStart).Milliseconds(),
		)
		log.Printf("[%2d/%d] %-8s %-10s (%s) raw=%6d kept=%6d alerts=%3d stops=%2d in %s",
			idx+1, len(files), plateNo, f.Fleet, f.Format, len(rows), cStats.Kept, len(alerts), len(stops),
			time.Since(fileStart).Round(time.Millisecond))
	}

	// Update baseline clean job summary
	_, _ = opts.DB.Exec(`
		UPDATE clean_jobs SET
			total_raw_points=?, kept_points=?, removed_points=?,
			dedup_removed=?, coord_removed=?, jump_removed=?, drift_removed=?,
			reorder_count=?, reupload_count=?, raw_distance_km=?, clean_distance_km=?,
			status='done', duration_ms=?
		WHERE id=?`,
		aggStats.TotalRaw, aggStats.Kept, aggStats.Removed,
		aggStats.DedupRemoved, aggStats.CoordRemoved, aggStats.JumpRemoved, aggStats.DriftRemoved,
		aggStats.ReorderCount, aggStats.ReuploadCount,
		math.Round(aggStats.RawDistanceKm*100)/100, math.Round(aggStats.CleanDistanceKm*100)/100,
		time.Since(cleanStart).Milliseconds(), cleanJobID,
	)

	// Cluster delivery stations from stop events
	log.Println("[import] Clustering delivery stations from stop hotspots...")
	if err := clusterStations(opts.DB); err != nil {
		return fmt.Errorf("cluster stations: %w", err)
	}

	// Extract common routes from vehicle trips between stations
	log.Println("[import] Extracting common routes from trajectories...")
	if err := extractRoutes(opts.DB, cleanJobID); err != nil {
		return fmt.Errorf("extract routes: %w", err)
	}

	// Seed realistic dispatch orders for the Kanban board
	log.Println("[import] Seeding dispatch orders for work dashboard...")
	if err := seedDispatchOrders(opts.DB); err != nil {
		return fmt.Errorf("seed dispatch orders: %w", err)
	}

	// Pre-aggregate hourly fleet activity stats for fast dashboard loading
	log.Println("[import] Computing hourly fleet activity stats...")
	if err := db.RefreshHourlyStats(opts.DB); err != nil {
		return fmt.Errorf("refresh hourly stats: %w", err)
	}

	// Mark a realistic subset of historical alerts as processed/resolved so dashboard looks alive
	_, _ = opts.DB.Exec(`
		UPDATE alerts SET status='resolved', handled_by='值班调度员', handle_note='已电话确认并记录归档',
			handled_at=datetime(occurred_at, '+45 minutes')
		WHERE id % 5 = 0`)
	_, _ = opts.DB.Exec(`
		UPDATE alerts SET status='processing', handled_by='安全员', handle_note='已推送司机语音提醒，持续观察中',
			handled_at=datetime(occurred_at, '+15 minutes')
		WHERE id % 7 = 0 AND status='pending'`)

	log.Printf("[import] DONE in %s! Total raw=%d, kept=%d, alerts=%d",
		time.Since(start).Round(time.Millisecond), totalRawAll, totalKeptAll, totalAlertsAll)
	return nil
}

type trackFile struct {
	Path   string
	Name   string
	Stem   string
	Fleet  string
	Format string // "xlsx" or "xls"
}

func collectTrackFiles(trackDir string) ([]trackFile, error) {
	var files []trackFile
	err := filepath.Walk(trackDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		ext := strings.ToLower(filepath.Ext(info.Name()))
		if ext != ".xlsx" && ext != ".xls" {
			return nil
		}
		format, err := detectExcelFormat(path)
		if err != nil {
			return err
		}
		fleet := filepath.Base(filepath.Dir(path))
		stem := strings.TrimSuffix(info.Name(), filepath.Ext(info.Name()))
		files = append(files, trackFile{
			Path:   path,
			Name:   info.Name(),
			Stem:   stem,
			Fleet:  fleet,
			Format: format,
		})
		return nil
	})
	sort.Slice(files, func(i, j int) bool {
		if files[i].Fleet != files[j].Fleet {
			return files[i].Fleet < files[j].Fleet
		}
		return files[i].Stem < files[j].Stem
	})
	return files, err
}

func detectExcelFormat(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]byte, 4)
	if _, err := io.ReadFull(f, buf); err != nil {
		return "", err
	}
	if buf[0] == 0x50 && buf[1] == 0x4B && buf[2] == 0x03 && buf[3] == 0x04 {
		return "xlsx", nil
	}
	if buf[0] == 0xD0 && buf[1] == 0xCF && buf[2] == 0x11 && buf[3] == 0xE0 {
		return "xls", nil
	}
	return "", fmt.Errorf("unknown format magic %x for %s", buf, path)
}

func parseXLSX(path string, coordSys string) ([]parsedRow, error) {
	wb, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}
	defer wb.Close()

	sheets := wb.GetSheetList()
	if len(sheets) == 0 {
		return nil, nil
	}
	rowsIter, err := wb.Rows(sheets[0])
	if err != nil {
		return nil, err
	}
	defer rowsIter.Close()

	var out []parsedRow
	lineNo := 0
	for rowsIter.Next() {
		cols, err := rowsIter.Columns()
		if err != nil {
			continue
		}
		lineNo++
		if lineNo == 1 {
			continue // header
		}
		if len(cols) < 25 {
			continue
		}
		r, ok := rowFromSlice(cols, coordSys)
		if ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func parseCSV(path string, coordSys string) ([]parsedRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	var out []parsedRow
	lineNo := 0
	for {
		cols, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		lineNo++
		if lineNo == 1 {
			continue
		}
		if len(cols) < 25 {
			continue
		}
		r, ok := rowFromSlice(cols, coordSys)
		if ok {
			out = append(out, r)
		}
	}
	return out, nil
}

func getCol(cols []string, i int) string {
	if i < len(cols) {
		return strings.TrimSpace(cols[i])
	}
	return ""
}

func rowFromSlice(cols []string, coordSys string) (parsedRow, bool) {
	devTimeStr := getCol(cols, 4)
	srvTimeStr := getCol(cols, 3)
	dt, err := parseExcelTime(devTimeStr)
	if err != nil {
		dt, err = parseExcelTime(srvTimeStr)
		if err != nil {
			return parsedRow{}, false
		}
	}
	sdt, err := parseExcelTime(srvTimeStr)
	if err != nil {
		sdt = dt
	}

	seq, _ := strconv.Atoi(getCol(cols, 0))
	spd, _ := strconv.ParseFloat(getCol(cols, 8), 64)
	dir := getCol(cols, 9)
	mil, _ := strconv.ParseFloat(getCol(cols, 10), 64)
	fuel1, _ := strconv.ParseFloat(getCol(cols, 19), 64)
	fuel2, _ := strconv.ParseFloat(getCol(cols, 20), 64)
	rawLng, _ := strconv.ParseFloat(getCol(cols, 23), 64)
	rawLat, _ := strconv.ParseFloat(getCol(cols, 24), 64)

	gcjLng, gcjLat := rawLng, rawLat
	if coordSys == "wgs84" && geo.IsValidCoord(rawLng, rawLat) {
		gcjLng, gcjLat = geo.WGS84ToGCJ02(rawLng, rawLat)
	}

	statusText := getCol(cols, 25)
	alarmText := getCol(cols, 26)
	isReupload := 0
	if strings.Contains(statusText, "补传") {
		isReupload = 1
	}

	return parsedRow{
		seqNo:         seq,
		plateNo:       getCol(cols, 1),
		customer:      getCol(cols, 2),
		serverTime:    sdt.Format(timeLayout),
		deviceTime:    dt.Format(timeLayout),
		parsedDevTime: dt,
		vehicleStatus: getCol(cols, 5),
		deviceCode:    getCol(cols, 6),
		simCard:       getCol(cols, 7),
		speed:         math.Round(spd*10) / 10,
		direction:     dir,
		heading:       geo.DirectionToAngle(dir),
		mileage:       math.Round(mil*100) / 100,
		temp1:         getCol(cols, 11),
		humidity1:     getCol(cols, 15),
		fuel1:         fuel1,
		fuel2:         fuel2,
		address:       getCol(cols, 21),
		remark:        getCol(cols, 22),
		rawLng:        rawLng,
		rawLat:        rawLat,
		gcjLng:        gcjLng,
		gcjLat:        gcjLat,
		statusText:    statusText,
		alarmText:     alarmText,
		isReupload:    isReupload,
	}, true
}

var timeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006/01/02 15:04:05",
	"2006/01/02 15:04",
	"1/2/2006 15:04:05",
	"1/2/2006 15:04",
	"01-02-06 15:04",
	"1/2/06 15:04",
	"2006-1-2 15:04:05",
	"2006-1-2 15:04",
	"2006/1/2 15:04:05",
	"2006/1/2 15:04",
}

func parseExcelTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("empty time")
	}
	for _, layout := range timeLayouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	// Try Excel serial number (days since 1899-12-30)
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 20000 && f < 80000 {
		epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.Local)
		sec := int64(math.Round(f * 86400))
		return epoch.Add(time.Duration(sec) * time.Second), nil
	}
	return time.Time{}, fmt.Errorf("unrecognized time: %q", s)
}

func upsertFleet(db *sql.DB, name, vType, color, desc string) (int64, error) {
	_, err := db.Exec(`INSERT OR IGNORE INTO fleets (name, vehicle_type, color, description) VALUES (?,?,?,?)`,
		name, vType, color, desc)
	if err != nil {
		return 0, err
	}
	var id int64
	err = db.QueryRow(`SELECT id FROM fleets WHERE name=?`, name).Scan(&id)
	return id, err
}

func createDemoDriver(db *sql.DB, idx int, fleetName, color string) (int64, error) {
	name := demoSurnames[idx%len(demoSurnames)] + demoGiven[(idx*3+1)%len(demoGiven)]
	phone := fmt.Sprintf("13%d%08d", (idx%9)+1, 81000000+idx*1379)
	licType := "A2"
	if strings.Contains(fleetName, "厢式") {
		licType = "B2"
	}
	licNo := fmt.Sprintf("11011219%02d%02d%02d%04d", 75+(idx%22), (idx%12)+1, (idx%28)+1, 1000+idx*17)
	exp := 4 + (idx % 14)
	res, err := db.Exec(`INSERT INTO drivers (name, phone, license_no, license_type, experience_years, status, avatar_color) VALUES (?,?,?,?,?,'active',?)`,
		name, phone, licNo, licType, exp, color)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func insertRawPoints(db *sql.DB, vehicleID int64, rows []parsedRow) ([]cleaning.RawPoint, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	stmt, err := tx.Prepare(`
		INSERT INTO track_points_raw (
			vehicle_id, seq_no, server_time, device_time, vehicle_status,
			speed, direction, heading, mileage, temp1, humidity1,
			fuel1, fuel2, address, remark,
			raw_lng, raw_lat, gcj_lng, gcj_lat,
			status_text, alarm_text, is_reupload
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	defer stmt.Close()

	rawPts := make([]cleaning.RawPoint, len(rows))
	for i, r := range rows {
		res, err := stmt.Exec(
			vehicleID, r.seqNo, r.serverTime, r.deviceTime, r.vehicleStatus,
			r.speed, r.direction, r.heading, r.mileage, r.temp1, r.humidity1,
			r.fuel1, r.fuel2, r.address, r.remark,
			r.rawLng, r.rawLat, r.gcjLng, r.gcjLat,
			r.statusText, r.alarmText, r.isReupload,
		)
		if err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		id, _ := res.LastInsertId()
		rawPts[i] = cleaning.RawPoint{
			ID:         id,
			VehicleID:  vehicleID,
			DeviceTime: r.deviceTime,
			Time:       r.parsedDevTime,
			RawLng:     r.rawLng,
			RawLat:     r.rawLat,
			Lng:        r.gcjLng,
			Lat:        r.gcjLat,
			Speed:      r.speed,
			Heading:    r.heading,
			Mileage:    r.mileage,
			Address:    r.address,
			StatusText: r.statusText,
			AlarmText:  r.alarmText,
			IsReupload: r.isReupload,
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return rawPts, nil
}

func insertCleanPoints(db *sql.DB, jobID, vehicleID int64, points []cleaning.CleanPointResult) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`
		INSERT INTO track_points_clean (
			job_id, vehicle_id, raw_id, device_time, lng, lat, speed, heading,
			mileage, address, status_text, is_reupload, is_kept, filter_reason
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()

	for _, p := range points {
		kept := 0
		if p.IsKept {
			kept = 1
		}
		if _, err := stmt.Exec(
			jobID, vehicleID, p.Raw.ID, p.Raw.DeviceTime, p.Raw.Lng, p.Raw.Lat,
			p.Raw.Speed, p.Raw.Heading, p.Raw.Mileage, p.Raw.Address, p.Raw.StatusText,
			p.Raw.IsReupload, kept, p.FilterReason,
		); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func insertStops(db *sql.DB, stops []model.StopEvent) error {
	if len(stops) == 0 {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`
		INSERT INTO stop_events (vehicle_id, start_time, end_time, duration_min, lng, lat, address, point_count, acc_off)
		VALUES (?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, s := range stops {
		if _, err := stmt.Exec(s.VehicleID, s.StartTime, s.EndTime, s.DurationMin, s.Lng, s.Lat, s.Address, s.PointCount, s.AccOff); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func insertAlerts(db *sql.DB, alerts []model.Alert) error {
	if len(alerts) == 0 {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`
		INSERT INTO alerts (vehicle_id, driver_id, category, severity, title, content, source, occurred_at, lng, lat, address, speed, status)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, a := range alerts {
		if _, err := stmt.Exec(a.VehicleID, a.DriverID, a.Category, a.Severity, a.Title, a.Content, a.Source, a.OccurredAt, a.Lng, a.Lat, a.Address, a.Speed, a.Status); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func computeDailyStats(db *sql.DB, vehicleID int64, raw []cleaning.RawPoint, alerts []model.Alert, stops []model.StopEvent) error {
	type agg struct {
		points      int
		moving      int
		minMil      float64
		maxMil      float64
		maxSpd      float64
		movSpdSum   float64
		distKm      float64
		alerts      int
		stops       int
	}
	byDate := map[string]*agg{}
	var prev *cleaning.RawPoint
	for i := range raw {
		p := &raw[i]
		if len(p.DeviceTime) < 10 {
			continue
		}
		d := p.DeviceTime[:10]
		a := byDate[d]
		if a == nil {
			a = &agg{minMil: -1}
			byDate[d] = a
		}
		a.points++
		if p.Speed > 2 {
			a.moving++
			a.movSpdSum += p.Speed
		}
		if p.Speed > a.maxSpd {
			a.maxSpd = p.Speed
		}
		if p.Mileage > 0 {
			if a.minMil < 0 || p.Mileage < a.minMil {
				a.minMil = p.Mileage
			}
			if p.Mileage > a.maxMil {
				a.maxMil = p.Mileage
			}
		}
		if prev != nil && geo.IsValidCoord(p.Lng, p.Lat) && geo.IsValidCoord(prev.Lng, prev.Lat) {
			dm := geo.HaversineMeters(prev.Lng, prev.Lat, p.Lng, p.Lat)
			if dm < 30000 {
				a.distKm += dm / 1000.0
			}
		}
		prev = p
	}
	for _, al := range alerts {
		if len(al.OccurredAt) >= 10 {
			d := al.OccurredAt[:10]
			if byDate[d] != nil {
				byDate[d].alerts++
			}
		}
	}
	for _, st := range stops {
		if len(st.StartTime) >= 10 {
			d := st.StartTime[:10]
			if byDate[d] != nil {
				byDate[d].stops++
			}
		}
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`
		INSERT OR REPLACE INTO daily_vehicle_stats
		(vehicle_id, stat_date, point_count, moving_points, distance_km, max_speed, avg_speed, alert_count, stop_count, active_hours)
		VALUES (?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for d, a := range byDate {
		dist := a.distKm
		if a.minMil >= 0 && a.maxMil > a.minMil {
			dist = a.maxMil - a.minMil
		}
		avgSpd := 0.0
		if a.moving > 0 {
			avgSpd = a.movSpdSum / float64(a.moving)
		}
		activeHrs := math.Round(float64(a.moving)*0.015*10) / 10
		if activeHrs > 18 {
			activeHrs = 18
		}
		if _, err := stmt.Exec(vehicleID, d, a.points, a.moving, math.Round(dist*10)/10, math.Round(a.maxSpd*10)/10, math.Round(avgSpd*10)/10, a.alerts, a.stops, activeHrs); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

var districtRe = regexp.MustCompile(`([^\s]+?[市县])\s+([^\s]+?[区县市])`)

func clusterStations(db *sql.DB) error {
	rows, err := db.Query(`SELECT id, vehicle_id, lng, lat, duration_min, address FROM stop_events`)
	if err != nil {
		return err
	}
	type stopRow struct {
		id        int64
		vehicleID int64
		lng       float64
		lat       float64
		dur       float64
		addr      string
	}
	var all []stopRow
	for rows.Next() {
		var s stopRow
		if err := rows.Scan(&s.id, &s.vehicleID, &s.lng, &s.lat, &s.dur, &s.addr); err == nil {
			all = append(all, s)
		}
	}
	rows.Close()

	if len(all) == 0 {
		return nil
	}

	// Greedy radius clustering (radius = 600m)
	type cluster struct {
		lngSum    float64
		latSum    float64
		count     int
		durSum    float64
		vehicles  map[int64]bool
		addresses map[string]int
		stopIDs   []int64
	}
	var clusters []*cluster

	for _, s := range all {
		var matched *cluster
		for _, c := range clusters {
			clng := c.lngSum / float64(c.count)
			clat := c.latSum / float64(c.count)
			if geo.HaversineMeters(clng, clat, s.lng, s.lat) <= 600 {
				matched = c
				break
			}
		}
		if matched == nil {
			matched = &cluster{
				vehicles:  map[int64]bool{},
				addresses: map[string]int{},
			}
			clusters = append(clusters, matched)
		}
		matched.lngSum += s.lng
		matched.latSum += s.lat
		matched.count++
		matched.durSum += s.dur
		matched.vehicles[s.vehicleID] = true
		if s.addr != "" {
			matched.addresses[s.addr]++
		}
		matched.stopIDs = append(matched.stopIDs, s.id)
	}

	// Sort by vehicle coverage then visit count
	sort.Slice(clusters, func(i, j int) bool {
		if len(clusters[i].vehicles) != len(clusters[j].vehicles) {
			return len(clusters[i].vehicles) > len(clusters[j].vehicles)
		}
		return clusters[i].count > clusters[j].count
	})

	// Take top 24 meaningful clusters (min 2 visits or hub)
	maxStations := 24
	seq := 0
	for _, c := range clusters {
		if seq >= maxStations {
			break
		}
		if seq > 0 && c.count < 2 && c.durSum < 120 {
			continue
		}
		seq++
		clng := math.Round((c.lngSum/float64(c.count))*1e6) / 1e6
		clat := math.Round((c.latSum/float64(c.count))*1e6) / 1e6
		bestAddr := mostCommon(c.addresses)
		stationType := "delivery"
		radius := 350
		name := shortStationName(bestAddr, seq)
		if strings.Contains(bestAddr, "祥龙物流") || seq == 1 {
			stationType = "hub"
			radius = 500
			if strings.Contains(bestAddr, "祥龙物流") {
				name = "北京祥龙物流马驹桥枢纽"
			}
		} else if len(c.vehicles) >= 3 || c.count >= 8 {
			stationType = "transfer"
			radius = 400
		}
		district := extractDistrict(bestAddr)
		avgDwell := math.Round((c.durSum/float64(c.count))*10) / 10
		code := fmt.Sprintf("XL-ST-%03d", seq)
		contact := demoSurnames[seq%len(demoSurnames)] + "站长"
		phone := fmt.Sprintf("139%08d", 10240000+seq*773)

		res, err := db.Exec(`
			INSERT INTO stations (name, code, station_type, address, district, lng, lat, fence_radius_m, dwell_threshold_min, visit_count, vehicle_count, avg_dwell_min, contact_name, contact_phone, source, status)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,'clustered','active')`,
			name, code, stationType, bestAddr, district, clng, clat, radius, 120,
			c.count, len(c.vehicles), avgDwell, contact, phone,
		)
		if err != nil {
			continue
		}
		sid, _ := res.LastInsertId()
		for _, stopID := range c.stopIDs {
			_, _ = db.Exec(`UPDATE stop_events SET station_id=? WHERE id=?`, sid, stopID)
		}
	}
	return nil
}

func extractRoutes(db *sql.DB, cleanJobID int64) error {
	// Load stations for name lookup
	stMap := map[int64]model.Station{}
	stRows, err := db.Query(`SELECT id, name, lng, lat FROM stations`)
	if err != nil {
		return err
	}
	for stRows.Next() {
		var s model.Station
		if err := stRows.Scan(&s.ID, &s.Name, &s.Lng, &s.Lat); err == nil {
			stMap[s.ID] = s
		}
	}
	stRows.Close()

	// Find OD pairs from consecutive stop_events of the same vehicle where station_id differs
	rows, err := db.Query(`
		SELECT s.vehicle_id, v.fleet_id, s.station_id, s.start_time, s.end_time
		FROM stop_events s
		JOIN vehicles v ON v.id = s.vehicle_id
		WHERE s.station_id IS NOT NULL
		ORDER BY s.vehicle_id, s.start_time`)
	if err != nil {
		return err
	}
	type odKey struct{ orig, dest int64 }
	type odInfo struct {
		count     int
		fleetID   int64
		vehicleID int64
		startT    string
		endT      string
		distKm    float64
		durMin    int
	}
	pairs := map[odKey]*odInfo{}
	var prevV int64
	var prevSt int64
	var prevEnd string
	for rows.Next() {
		var vid, fid, sid int64
		var st, et string
		if err := rows.Scan(&vid, &fid, &sid, &st, &et); err != nil {
			continue
		}
		if vid == prevV && prevSt != 0 && prevSt != sid {
			a, okA := stMap[prevSt]
			b, okB := stMap[sid]
			if okA && okB {
				d := geo.HaversineMeters(a.Lng, a.Lat, b.Lng, b.Lat) / 1000.0
				if d >= 2.0 {
					key := odKey{orig: prevSt, dest: sid}
					info := pairs[key]
					if info == nil {
						t1, _ := time.ParseInLocation(timeLayout, prevEnd, time.Local)
						t2, _ := time.ParseInLocation(timeLayout, st, time.Local)
						dur := int(t2.Sub(t1).Minutes())
						if dur < 15 || dur > 2880 {
							dur = int(math.Max(20, d*1.6))
						}
						info = &odInfo{fleetID: fid, vehicleID: vid, startT: prevEnd, endT: st, distKm: d, durMin: dur}
						pairs[key] = info
					}
					info.count++
				}
			}
		}
		prevV = vid
		prevSt = sid
		prevEnd = et
	}
	rows.Close()

	type pairEntry struct {
		key  odKey
		info *odInfo
	}
	var list []pairEntry
	for k, v := range pairs {
		list = append(list, pairEntry{k, v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].info.count != list[j].info.count {
			return list[i].info.count > list[j].info.count
		}
		return list[i].info.distKm > list[j].info.distKm
	})

	if len(list) > 15 {
		list = list[:15]
	}

	for idx, item := range list {
		a := stMap[item.key.orig]
		b := stMap[item.key.dest]
		// Sample actual clean trajectory polyline between prevEnd and startT
		poly := sampleRoutePolyline(db, cleanJobID, item.info.vehicleID, item.info.startT, item.info.endT, a, b)
		polyDist := polylineDistanceKm(poly)
		if polyDist < item.info.distKm {
			polyDist = item.info.distKm * 1.18
		}
		polyBytes, _ := json.Marshal(poly)
		name := fmt.Sprintf("%s → %s", shortLabel(a.Name), shortLabel(b.Name))
		code := fmt.Sprintf("XL-RT-%03d", idx+1)
		res, err := db.Exec(`
			INSERT INTO routes (name, code, fleet_id, origin_station_id, dest_station_id, distance_km, est_duration_min, speed_limit_kmh, deviation_tolerance_m, polyline_json, trip_count, status, source)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,'active','extracted')`,
			name, code, item.info.fleetID, a.ID, b.ID,
			math.Round(polyDist*10)/10, item.info.durMin, 80, 500, string(polyBytes), item.info.count,
		)
		if err != nil {
			continue
		}
		rid, _ := res.LastInsertId()
		_, _ = db.Exec(`INSERT INTO route_stations (route_id, station_id, seq, eta_offset_min) VALUES (?,?,1,0)`, rid, a.ID)
		_, _ = db.Exec(`INSERT INTO route_stations (route_id, station_id, seq, eta_offset_min) VALUES (?,?,2,?)`, rid, b.ID, item.info.durMin)
	}
	return nil
}

func sampleRoutePolyline(db *sql.DB, jobID, vehicleID int64, startT, endT string, a, b model.Station) [][2]float64 {
	rows, err := db.Query(`
		SELECT lng, lat FROM track_points_clean
		WHERE job_id=? AND vehicle_id=? AND is_kept=1 AND device_time >= ? AND device_time <= ?
		ORDER BY device_time`, jobID, vehicleID, startT, endT)
	var pts [][2]float64
	if err == nil {
		for rows.Next() {
			var lng, lat float64
			if err := rows.Scan(&lng, &lat); err == nil {
				pts = append(pts, [2]float64{lng, lat})
			}
		}
		rows.Close()
	}
	if len(pts) < 2 {
		return [][2]float64{{a.Lng, a.Lat}, {b.Lng, b.Lat}}
	}
	// Downsample to <= 120 points for snappy map rendering
	if len(pts) > 120 {
		step := float64(len(pts)-1) / 119.0
		sampled := make([][2]float64, 0, 120)
		for i := 0; i < 120; i++ {
			idx := int(math.Round(float64(i) * step))
			if idx >= len(pts) {
				idx = len(pts) - 1
			}
			sampled = append(sampled, pts[idx])
		}
		return sampled
	}
	return pts
}

func polylineDistanceKm(pts [][2]float64) float64 {
	sum := 0.0
	for i := 1; i < len(pts); i++ {
		sum += geo.HaversineMeters(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1]) / 1000.0
	}
	return sum
}

func seedDispatchOrders(db *sql.DB) error {
	// Load vehicles & routes
	type vInfo struct {
		id       int64
		driverID int64
		plateNo  string
	}
	vRows, err := db.Query(`SELECT id, COALESCE(driver_id,0), plate_no FROM vehicles ORDER BY period_mileage_km DESC LIMIT 20`)
	if err != nil {
		return err
	}
	var vehicles []vInfo
	for vRows.Next() {
		var v vInfo
		if err := vRows.Scan(&v.id, &v.driverID, &v.plateNo); err == nil {
			vehicles = append(vehicles, v)
		}
	}
	vRows.Close()

	type rInfo struct {
		id     int64
		origin string
		dest   string
	}
	rRows, err := db.Query(`
		SELECT r.id, COALESCE(s1.name,'北京祥龙物流马驹桥枢纽'), COALESCE(s2.name,'配送站点')
		FROM routes r
		LEFT JOIN stations s1 ON s1.id = r.origin_station_id
		LEFT JOIN stations s2 ON s2.id = r.dest_station_id
		ORDER BY r.trip_count DESC`)
	if err != nil {
		return err
	}
	var routes []rInfo
	for rRows.Next() {
		var r rInfo
		if err := rRows.Scan(&r.id, &r.origin, &r.dest); err == nil {
			routes = append(routes, r)
		}
	}
	rRows.Close()
	if len(vehicles) == 0 {
		return nil
	}

	cargos := []string{"汽车精密配件", "新能源电池包", "大型工程构件", "商超生鲜干货", "机电设备整机", "工业钢材卷料", "电商快消托盘", "冷链配套耗材"}
	statuses := []string{"pending", "pending", "pending", "pending", "in_transit", "in_transit", "in_transit", "in_transit", "in_transit", "delivered", "delivered", "delivered", "delivered", "exception", "exception", "in_transit"}
	priorities := []string{"high", "normal", "normal", "urgent", "normal", "high"}
	remarks := []string{
		"按时抵达枢纽装卸月台",
		"重点保障客户，全程轨迹跟踪",
		"需双人核对回单与铅封",
		"注意限高与大件护送路线",
		"途径京沪高速，关注拥堵预警",
		"站点排队较长，已通知调度协调",
	}

	for i := 0; i < len(statuses); i++ {
		v := vehicles[i%len(vehicles)]
		var routeID any = nil
		orig := "北京祥龙物流马驹桥枢纽"
		dest := "华北区域配送中心"
		if len(routes) > 0 {
			r := routes[i%len(routes)]
			routeID = r.id
			orig = r.origin
			dest = r.dest
		}
		st := statuses[i]
		prog := 0
		if st == "in_transit" {
			prog = 25 + (i*13)%65
		} else if st == "delivered" {
			prog = 100
		} else if st == "exception" {
			prog = 40 + (i*11)%40
		}
		dep := fmt.Sprintf("2026-01-%02d %02d:30:00", 1+(i%6), 6+(i%12))
		arr := fmt.Sprintf("2026-01-%02d %02d:00:00", 2+(i%6), 8+(i%12))
		orderNo := fmt.Sprintf("XL202601%02d-%03d", 1+(i%7), i+1)
		weight := math.Round((4.5+float64(i%7)*3.8)*10) / 10
		_, err := db.Exec(`
			INSERT OR IGNORE INTO dispatch_orders
			(order_no, vehicle_id, driver_id, route_id, origin_name, dest_name, cargo_name, weight_tons, status, priority, planned_departure, planned_arrival, progress_pct, remark)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			orderNo, v.id, v.driverID, routeID, orig, dest,
			cargos[i%len(cargos)], weight, st, priorities[i%len(priorities)],
			dep, arr, prog, remarks[i%len(remarks)],
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func mostCommon(m map[string]int) string {
	best := ""
	bestC := -1
	for k, c := range m {
		if c > bestC {
			bestC = c
			best = k
		}
	}
	return best
}

func extractDistrict(addr string) string {
	if m := districtRe.FindStringSubmatch(addr); len(m) == 3 {
		return m[1] + " " + m[2]
	}
	parts := strings.Fields(addr)
	if len(parts) >= 2 {
		return parts[0] + " " + parts[1]
	}
	return addr
}

func shortStationName(addr string, seq int) string {
	parts := strings.Fields(addr)
	if len(parts) >= 4 {
		// e.g. 北京市 通州区 马驹桥镇 融商六路5号
		return parts[1] + parts[2] + "网点"
	}
	if len(parts) >= 2 {
		return parts[0] + parts[1] + "站点"
	}
	return fmt.Sprintf("聚类配送站点#%d", seq)
}

func shortLabel(name string) string {
	name = strings.ReplaceAll(name, "北京祥龙物流", "祥龙")
	runes := []rune(name)
	if len(runes) > 8 {
		return string(runes[:8])
	}
	return name
}
