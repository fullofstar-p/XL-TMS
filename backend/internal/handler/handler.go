package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"

	"xl-tms/internal/cleaning"
	"xl-tms/internal/model"
	"xl-tms/internal/replay"
)

type Server struct {
	DB       *sql.DB
	Hub      *replay.Hub
	Upgrader websocket.Upgrader
}

func NewServer(db *sql.DB, hub *replay.Hub) *Server {
	return &Server{
		DB:  db,
		Hub: hub,
		Upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (s *Server) Register(r *gin.Engine) {
	api := r.Group("/api")
	{
		api.GET("/health", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "service": "xl-tms"})
		})

		api.GET("/dashboard/overview", s.DashboardOverview)

		api.GET("/fleets", s.ListFleets)
		api.GET("/vehicles", s.ListVehicles)
		api.GET("/vehicles/:id", s.GetVehicle)
		api.POST("/vehicles", s.CreateVehicle)
		api.PUT("/vehicles/:id", s.UpdateVehicle)

		api.GET("/drivers", s.ListDrivers)
		api.POST("/drivers", s.CreateDriver)
		api.PUT("/drivers/:id", s.UpdateDriver)

		api.GET("/dispatch/orders", s.ListOrders)
		api.POST("/dispatch/orders", s.CreateOrder)
		api.PUT("/dispatch/orders/:id", s.UpdateOrder)
		api.DELETE("/dispatch/orders/:id", s.DeleteOrder)
		api.GET("/dispatch/snapshot", s.DispatchSnapshot)
		api.GET("/dispatch/time-range", s.DispatchTimeRange)

		api.GET("/stations", s.ListStations)
		api.POST("/stations", s.CreateStation)
		api.PUT("/stations/:id", s.UpdateStation)
		api.DELETE("/stations/:id", s.DeleteStation)
		api.GET("/stations/:id/stops", s.StationStops)

		api.GET("/routes", s.ListRoutes)
		api.POST("/routes", s.CreateRoute)
		api.PUT("/routes/:id", s.UpdateRoute)
		api.DELETE("/routes/:id", s.DeleteRoute)

		api.GET("/trajectory/vehicles/:id", s.VehicleTrajectory)

		api.GET("/cleaning/jobs", s.ListCleanJobs)
		api.GET("/cleaning/jobs/:id", s.GetCleanJob)
		api.GET("/cleaning/compare", s.CleaningCompare)
		api.POST("/cleaning/run", s.RunCleaning)

		api.GET("/alerts", s.ListAlerts)
		api.GET("/alerts/stats", s.AlertStats)
		api.PUT("/alerts/:id/handle", s.HandleAlert)

		api.GET("/import/logs", s.ListImportLogs)

		s.RegisterMarketing(api)
	}
	r.GET("/ws/replay", s.WSReplay)
}

func (s *Server) WSReplay(c *gin.Context) {
	conn, err := s.Upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	s.Hub.HandleConn(conn)
}

func (s *Server) DashboardOverview(c *gin.Context) {
	fleetID := queryInt64(c, "fleet_id")
	fleetFilterV := ""
	args := []any{}
	if fleetID > 0 {
		fleetFilterV = " WHERE v.fleet_id = ?"
		args = append(args, fleetID)
	}

	var totalVehicles, movingVehicles, idleVehicles, parkedVehicles int
	var totalRawPts, totalCleanPts int64
	var totalPeriodMileage, avgMovingSpeed float64
	_ = s.DB.QueryRow(`
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN current_state='moving' THEN 1 ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN current_state='idle' THEN 1 ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN current_state='parked' THEN 1 ELSE 0 END),0),
			COALESCE(SUM(raw_point_count),0),
			COALESCE(SUM(clean_point_count),0),
			COALESCE(SUM(period_mileage_km),0),
			COALESCE(AVG(NULLIF(avg_moving_speed,0)),0)
		FROM vehicles v`+fleetFilterV, args...).Scan(
		&totalVehicles, &movingVehicles, &idleVehicles, &parkedVehicles,
		&totalRawPts, &totalCleanPts, &totalPeriodMileage, &avgMovingSpeed,
	)

	var totalStations, totalRoutes, pendingAlerts, criticalAlerts, totalAlerts int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM stations`).Scan(&totalStations)
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM routes`).Scan(&totalRoutes)
	_ = s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(CASE WHEN status='pending' THEN 1 ELSE 0 END),0), COALESCE(SUM(CASE WHEN severity='critical' AND status='pending' THEN 1 ELSE 0 END),0) FROM alerts`).
		Scan(&totalAlerts, &pendingAlerts, &criticalAlerts)

	// Fleet breakdown
	fleets, _ := s.fetchFleets()

	// Daily trend
	trendRows, err := s.DB.Query(`
		SELECT d.stat_date,
			ROUND(SUM(d.distance_km),1),
			SUM(d.alert_count),
			SUM(d.moving_points),
			COUNT(DISTINCT CASE WHEN d.moving_points > 0 THEN d.vehicle_id END)
		FROM daily_vehicle_stats d
		JOIN vehicles v ON v.id = d.vehicle_id` + fleetFilterV + `
		GROUP BY d.stat_date
		ORDER BY d.stat_date`, args...)
	type dailyPoint struct {
		Date           string  `json:"date"`
		DistanceKm     float64 `json:"distance_km"`
		AlertCount     int     `json:"alert_count"`
		MovingPoints   int     `json:"moving_points"`
		ActiveVehicles int     `json:"active_vehicles"`
	}
	daily := make([]dailyPoint, 0)
	if err == nil {
		for trendRows.Next() {
			var p dailyPoint
			if err := trendRows.Scan(&p.Date, &p.DistanceKm, &p.AlertCount, &p.MovingPoints, &p.ActiveVehicles); err == nil {
				daily = append(daily, p)
			}
		}
		trendRows.Close()
	}

	// Order status counts
	orderCounts := map[string]int{"pending": 0, "in_transit": 0, "delivered": 0, "exception": 0}
	oRows, err := s.DB.Query(`SELECT status, COUNT(*) FROM dispatch_orders GROUP BY status`)
	if err == nil {
		for oRows.Next() {
			var st string
			var cnt int
			if err := oRows.Scan(&st, &cnt); err == nil {
				orderCounts[st] = cnt
			}
		}
		oRows.Close()
	}

	// Alert category breakdown
	catRows, err := s.DB.Query(`SELECT category, COUNT(*) FROM alerts GROUP BY category ORDER BY COUNT(*) DESC`)
	type kv struct {
		Name  string `json:"name"`
		Value int    `json:"value"`
	}
	alertCats := make([]kv, 0)
	if err == nil {
		for catRows.Next() {
			var item kv
			if err := catRows.Scan(&item.Name, &item.Value); err == nil {
				alertCats = append(alertCats, item)
			}
		}
		catRows.Close()
	}

	// Hourly active vehicle curve from pre-aggregated hourly_fleet_stats (< 1ms instead of full 963k-row scan)
	hourlyQuery := `
		SELECT hour, SUM(active_vehicles), SUM(point_count)
		FROM hourly_fleet_stats`
	hArgs := []any{}
	if fleetID > 0 {
		hourlyQuery += ` WHERE fleet_id = ?`
		hArgs = append(hArgs, fleetID)
	}
	hourlyQuery += ` GROUP BY hour ORDER BY hour`
	hourRows, err := s.DB.Query(hourlyQuery, hArgs...)
	type hourPt struct {
		Hour   string `json:"hour"`
		Active int    `json:"active"`
		Points int    `json:"points"`
	}
	hourly := make([]hourPt, 0)
	if err == nil {
		for hourRows.Next() {
			var h int
			var act, pts int
			if err := hourRows.Scan(&h, &act, &pts); err == nil {
				hourly = append(hourly, hourPt{Hour: fmt.Sprintf("%02d:00", h), Active: act, Points: pts})
			}
		}
		hourRows.Close()
	}

	// Recent pending/critical alerts
	recentAlerts, _ := s.queryAlerts(`a.status IN ('pending','processing')`, nil, 8, 0)

	// Clean rate
	cleanRate := 0.0
	if totalRawPts > 0 {
		cleanRate = math.Round((float64(totalCleanPts)/float64(totalRawPts))*1000) / 10
	}

	c.JSON(http.StatusOK, gin.H{
		"kpi": gin.H{
			"total_vehicles":       totalVehicles,
			"moving_vehicles":      movingVehicles,
			"idle_vehicles":        idleVehicles,
			"parked_vehicles":      parkedVehicles,
			"total_raw_points":     totalRawPts,
			"total_clean_points":   totalCleanPts,
			"clean_keep_rate":      cleanRate,
			"total_period_mileage": math.Round(totalPeriodMileage*10) / 10,
			"avg_moving_speed":     math.Round(avgMovingSpeed*10) / 10,
			"total_stations":       totalStations,
			"total_routes":         totalRoutes,
			"total_alerts":         totalAlerts,
			"pending_alerts":       pendingAlerts,
			"critical_alerts":      criticalAlerts,
		},
		"fleets":        fleets,
		"daily_trend":   daily,
		"hourly":        hourly,
		"order_counts":  orderCounts,
		"alert_cats":    alertCats,
		"recent_alerts": recentAlerts,
	})
}

func (s *Server) fetchFleets() ([]model.Fleet, error) {
	rows, err := s.DB.Query(`
		SELECT f.id, f.name, f.customer_label, f.vehicle_type, f.color, f.description,
			COUNT(v.id),
			COALESCE(SUM(CASE WHEN v.current_state='moving' THEN 1 ELSE 0 END),0),
			COALESCE(SUM(CASE WHEN v.current_state!='moving' THEN 1 ELSE 0 END),0),
			COALESCE(SUM(v.total_mileage_km),0),
			COALESCE(SUM(v.period_mileage_km),0),
			(SELECT COUNT(*) FROM alerts a JOIN vehicles av ON av.id=a.vehicle_id WHERE av.fleet_id=f.id AND a.status='pending')
		FROM fleets f
		LEFT JOIN vehicles v ON v.fleet_id = f.id
		GROUP BY f.id
		ORDER BY f.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Fleet, 0)
	for rows.Next() {
		var f model.Fleet
		if err := rows.Scan(&f.ID, &f.Name, &f.CustomerLabel, &f.VehicleType, &f.Color, &f.Description,
			&f.VehicleCount, &f.MovingCount, &f.ParkedCount, &f.TotalMileage, &f.PeriodMileage, &f.AlertCount); err == nil {
			f.TotalMileage = math.Round(f.TotalMileage*10) / 10
			f.PeriodMileage = math.Round(f.PeriodMileage*10) / 10
			out = append(out, f)
		}
	}
	return out, nil
}

func (s *Server) ListFleets(c *gin.Context) {
	fleets, err := s.fetchFleets()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, fleets)
}

func (s *Server) ListVehicles(c *gin.Context) {
	where := []string{"1=1"}
	args := []any{}
	if fid := queryInt64(c, "fleet_id"); fid > 0 {
		where = append(where, "v.fleet_id = ?")
		args = append(args, fid)
	}
	if st := strings.TrimSpace(c.Query("state")); st != "" && st != "all" {
		where = append(where, "v.current_state = ?")
		args = append(args, st)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		where = append(where, "(v.plate_no LIKE ? OR d.name LIKE ? OR v.last_address LIKE ? OR v.device_code LIKE ?)")
		args = append(args, like, like, like, like)
	}

	sqlStr := `
		SELECT v.id, v.fleet_id, f.name, f.color, v.driver_id, COALESCE(d.name,''), COALESCE(d.phone,''),
			v.plate_no, v.vehicle_category, v.device_code, v.sim_card, v.source_format,
			v.total_mileage_km, v.period_mileage_km, v.raw_point_count, v.clean_point_count,
			v.moving_point_count, v.max_speed, v.avg_moving_speed,
			v.last_lng, v.last_lat, v.last_speed, v.last_direction, v.last_address,
			v.last_status_text, v.last_seen_at, v.current_state, v.fuel_level,
			(SELECT COUNT(*) FROM alerts a WHERE a.vehicle_id=v.id AND a.status='pending')
		FROM vehicles v
		JOIN fleets f ON f.id = v.fleet_id
		LEFT JOIN drivers d ON d.id = v.driver_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY f.id, v.period_mileage_km DESC`

	rows, err := s.DB.Query(sqlStr, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	out := make([]model.Vehicle, 0)
	for rows.Next() {
		var v model.Vehicle
		if err := rows.Scan(
			&v.ID, &v.FleetID, &v.FleetName, &v.FleetColor, &v.DriverID, &v.DriverName, &v.DriverPhone,
			&v.PlateNo, &v.VehicleCategory, &v.DeviceCode, &v.SimCard, &v.SourceFormat,
			&v.TotalMileageKm, &v.PeriodMileageKm, &v.RawPointCount, &v.CleanPointCount,
			&v.MovingPointCount, &v.MaxSpeed, &v.AvgMovingSpeed,
			&v.LastLng, &v.LastLat, &v.LastSpeed, &v.LastDirection, &v.LastAddress,
			&v.LastStatusText, &v.LastSeenAt, &v.CurrentState, &v.FuelLevel, &v.PendingAlerts,
		); err == nil {
			out = append(out, v)
		}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) GetVehicle(c *gin.Context) {
	id := paramInt64(c, "id")
	var v model.Vehicle
	err := s.DB.QueryRow(`
		SELECT v.id, v.fleet_id, f.name, f.color, v.driver_id, COALESCE(d.name,''), COALESCE(d.phone,''),
			v.plate_no, v.vehicle_category, v.device_code, v.sim_card, v.source_format,
			v.total_mileage_km, v.period_mileage_km, v.raw_point_count, v.clean_point_count,
			v.moving_point_count, v.max_speed, v.avg_moving_speed,
			v.last_lng, v.last_lat, v.last_speed, v.last_direction, v.last_address,
			v.last_status_text, v.last_seen_at, v.current_state, v.fuel_level,
			(SELECT COUNT(*) FROM alerts a WHERE a.vehicle_id=v.id AND a.status='pending')
		FROM vehicles v
		JOIN fleets f ON f.id = v.fleet_id
		LEFT JOIN drivers d ON d.id = v.driver_id
		WHERE v.id = ?`, id).Scan(
		&v.ID, &v.FleetID, &v.FleetName, &v.FleetColor, &v.DriverID, &v.DriverName, &v.DriverPhone,
		&v.PlateNo, &v.VehicleCategory, &v.DeviceCode, &v.SimCard, &v.SourceFormat,
		&v.TotalMileageKm, &v.PeriodMileageKm, &v.RawPointCount, &v.CleanPointCount,
		&v.MovingPointCount, &v.MaxSpeed, &v.AvgMovingSpeed,
		&v.LastLng, &v.LastLat, &v.LastSpeed, &v.LastDirection, &v.LastAddress,
		&v.LastStatusText, &v.LastSeenAt, &v.CurrentState, &v.FuelLevel, &v.PendingAlerts,
	)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "vehicle not found"})
		return
	}

	// Daily stats for this vehicle
	dRows, _ := s.DB.Query(`
		SELECT stat_date, point_count, moving_points, distance_km, max_speed, avg_speed, alert_count, stop_count, active_hours
		FROM daily_vehicle_stats WHERE vehicle_id=? ORDER BY stat_date`, id)
	daily := make([]gin.H, 0)
	if dRows != nil {
		for dRows.Next() {
			var dt string
			var pc, mp, ac, sc int
			var dist, mx, av, hrs float64
			if err := dRows.Scan(&dt, &pc, &mp, &dist, &mx, &av, &ac, &sc, &hrs); err == nil {
				daily = append(daily, gin.H{
					"stat_date": dt, "point_count": pc, "moving_points": mp,
					"distance_km": dist, "max_speed": mx, "avg_speed": av,
					"alert_count": ac, "stop_count": sc, "active_hours": hrs,
				})
			}
		}
		dRows.Close()
	}

	alerts, _ := s.queryAlerts("a.vehicle_id = ?", []any{id}, 15, 0)
	c.JSON(http.StatusOK, gin.H{"vehicle": v, "daily_stats": daily, "recent_alerts": alerts})
}

func (s *Server) CreateVehicle(c *gin.Context) {
	var body struct {
		FleetID         int64  `json:"fleet_id"`
		DriverID        *int64 `json:"driver_id"`
		PlateNo         string `json:"plate_no"`
		VehicleCategory string `json:"vehicle_category"`
		DeviceCode      string `json:"device_code"`
		SimCard         string `json:"sim_card"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.PlateNo) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "车牌号不能为空"})
		return
	}
	res, err := s.DB.Exec(`
		INSERT INTO vehicles (fleet_id, driver_id, plate_no, vehicle_category, device_code, sim_card, source_format, current_state, last_lng, last_lat)
		VALUES (?,?,?,?,?,?,'manual','parked',116.575,39.757)`,
		body.FleetID, body.DriverID, strings.TrimSpace(body.PlateNo), body.VehicleCategory, body.DeviceCode, body.SimCard)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) UpdateVehicle(c *gin.Context) {
	id := paramInt64(c, "id")
	var body struct {
		FleetID         int64  `json:"fleet_id"`
		DriverID        *int64 `json:"driver_id"`
		VehicleCategory string `json:"vehicle_category"`
		DeviceCode      string `json:"device_code"`
		SimCard         string `json:"sim_card"`
		CurrentState    string `json:"current_state"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_, err := s.DB.Exec(`
		UPDATE vehicles SET fleet_id=?, driver_id=?, vehicle_category=?, device_code=?, sim_card=?, current_state=COALESCE(NULLIF(?,''),current_state)
		WHERE id=?`,
		body.FleetID, body.DriverID, body.VehicleCategory, body.DeviceCode, body.SimCard, body.CurrentState, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) ListDrivers(c *gin.Context) {
	q := strings.TrimSpace(c.Query("q"))
	sqlStr := `
		SELECT d.id, d.name, d.phone, d.license_no, d.license_type, d.experience_years,
			d.status, d.safety_score, d.avatar_color,
			COALESCE(v.plate_no,''), COALESCE(f.name,''),
			(SELECT COUNT(*) FROM alerts a WHERE a.driver_id=d.id)
		FROM drivers d
		LEFT JOIN vehicles v ON v.driver_id = d.id
		LEFT JOIN fleets f ON f.id = v.fleet_id`
	args := []any{}
	if q != "" {
		sqlStr += ` WHERE d.name LIKE ? OR d.phone LIKE ? OR COALESCE(v.plate_no,'') LIKE ?`
		like := "%" + q + "%"
		args = append(args, like, like, like)
	}
	sqlStr += ` ORDER BY d.safety_score DESC, d.id`
	rows, err := s.DB.Query(sqlStr, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := make([]model.Driver, 0)
	for rows.Next() {
		var d model.Driver
		if err := rows.Scan(&d.ID, &d.Name, &d.Phone, &d.LicenseNo, &d.LicenseType, &d.ExperienceYears,
			&d.Status, &d.SafetyScore, &d.AvatarColor, &d.PlateNo, &d.FleetName, &d.AlertCount); err == nil {
			out = append(out, d)
		}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) CreateDriver(c *gin.Context) {
	var d model.Driver
	if err := c.ShouldBindJSON(&d); err != nil || strings.TrimSpace(d.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "司机姓名不能为空"})
		return
	}
	if d.LicenseType == "" {
		d.LicenseType = "A2"
	}
	if d.Status == "" {
		d.Status = "active"
	}
	if d.AvatarColor == "" {
		d.AvatarColor = "#DC2626"
	}
	res, err := s.DB.Exec(`
		INSERT INTO drivers (name, phone, license_no, license_type, experience_years, status, safety_score, avatar_color)
		VALUES (?,?,?,?,?,?,95.0,?)`,
		d.Name, d.Phone, d.LicenseNo, d.LicenseType, d.ExperienceYears, d.Status, d.AvatarColor)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) UpdateDriver(c *gin.Context) {
	id := paramInt64(c, "id")
	var d model.Driver
	if err := c.ShouldBindJSON(&d); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_, err := s.DB.Exec(`
		UPDATE drivers SET name=?, phone=?, license_no=?, license_type=?, experience_years=?, status=?, safety_score=?
		WHERE id=?`, d.Name, d.Phone, d.LicenseNo, d.LicenseType, d.ExperienceYears, d.Status, d.SafetyScore, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) ListOrders(c *gin.Context) {
	where := "1=1"
	args := []any{}
	if st := strings.TrimSpace(c.Query("status")); st != "" && st != "all" {
		where = "o.status = ?"
		args = append(args, st)
	}
	rows, err := s.DB.Query(`
		SELECT o.id, o.order_no, o.vehicle_id, COALESCE(v.plate_no,''), COALESCE(f.name,''),
			o.driver_id, COALESCE(d.name,''), o.route_id, COALESCE(r.name,''),
			o.origin_name, o.dest_name, o.cargo_name, o.weight_tons,
			o.status, o.priority, o.planned_departure, o.planned_arrival, o.progress_pct, o.remark, o.created_at
		FROM dispatch_orders o
		LEFT JOIN vehicles v ON v.id = o.vehicle_id
		LEFT JOIN fleets f ON f.id = v.fleet_id
		LEFT JOIN drivers d ON d.id = o.driver_id
		LEFT JOIN routes r ON r.id = o.route_id
		WHERE `+where+`
		ORDER BY CASE o.status WHEN 'exception' THEN 1 WHEN 'in_transit' THEN 2 WHEN 'pending' THEN 3 ELSE 4 END, o.id DESC`, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := make([]model.DispatchOrder, 0)
	for rows.Next() {
		var o model.DispatchOrder
		if err := rows.Scan(&o.ID, &o.OrderNo, &o.VehicleID, &o.PlateNo, &o.FleetName,
			&o.DriverID, &o.DriverName, &o.RouteID, &o.RouteName,
			&o.OriginName, &o.DestName, &o.CargoName, &o.WeightTons,
			&o.Status, &o.Priority, &o.PlannedDeparture, &o.PlannedArrival, &o.ProgressPct, &o.Remark, &o.CreatedAt); err == nil {
			out = append(out, o)
		}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) CreateOrder(c *gin.Context) {
	var o model.DispatchOrder
	if err := c.ShouldBindJSON(&o); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if o.OrderNo == "" {
		o.OrderNo = fmt.Sprintf("XL%s", time.Now().Format("20060102150405"))
	}
	if o.Status == "" {
		o.Status = "pending"
	}
	if o.Priority == "" {
		o.Priority = "normal"
	}
	res, err := s.DB.Exec(`
		INSERT INTO dispatch_orders
		(order_no, vehicle_id, driver_id, route_id, origin_name, dest_name, cargo_name, weight_tons, status, priority, planned_departure, planned_arrival, progress_pct, remark)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		o.OrderNo, o.VehicleID, o.DriverID, o.RouteID, o.OriginName, o.DestName, o.CargoName, o.WeightTons, o.Status, o.Priority, o.PlannedDeparture, o.PlannedArrival, o.ProgressPct, o.Remark)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{"id": id, "order_no": o.OrderNo})
}

func (s *Server) UpdateOrder(c *gin.Context) {
	id := paramInt64(c, "id")
	var o model.DispatchOrder
	if err := c.ShouldBindJSON(&o); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if o.Status == "delivered" && o.ProgressPct < 100 {
		o.ProgressPct = 100
	}
	_, err := s.DB.Exec(`
		UPDATE dispatch_orders SET status=?, priority=?, progress_pct=?, vehicle_id=?, driver_id=?, remark=?
		WHERE id=?`, o.Status, o.Priority, o.ProgressPct, o.VehicleID, o.DriverID, o.Remark, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) DeleteOrder(c *gin.Context) {
	id := paramInt64(c, "id")
	_, _ = s.DB.Exec(`DELETE FROM dispatch_orders WHERE id=?`, id)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) DispatchTimeRange(c *gin.Context) {
	minS, maxS, curS := s.Hub.Bounds()
	c.JSON(http.StatusOK, gin.H{"min_time": minS, "max_time": maxS, "current_time": curS})
}

func (s *Server) DispatchSnapshot(c *gin.Context) {
	at := c.Query("at")
	fleetID := queryInt64(c, "fleet_id")
	pts, summary, err := s.Hub.SnapshotAt(at, fleetID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	minS, maxS, curS := s.Hub.Bounds()
	if at == "" {
		at = curS
	}
	c.JSON(http.StatusOK, gin.H{
		"at":       at,
		"min_time": minS,
		"max_time": maxS,
		"summary":  summary,
		"vehicles": pts,
	})
}

func (s *Server) ListStations(c *gin.Context) {
	rows, err := s.DB.Query(`
		SELECT id, name, code, station_type, address, district, lng, lat, fence_radius_m,
			fence_polygon_json, dwell_threshold_min, visit_count, vehicle_count, avg_dwell_min,
			contact_name, contact_phone, source, status, created_at
		FROM stations
		ORDER BY CASE station_type WHEN 'hub' THEN 1 WHEN 'transfer' THEN 2 ELSE 3 END, visit_count DESC`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := make([]model.Station, 0)
	for rows.Next() {
		var st model.Station
		if err := rows.Scan(&st.ID, &st.Name, &st.Code, &st.StationType, &st.Address, &st.District,
			&st.Lng, &st.Lat, &st.FenceRadiusM, &st.FencePolygonJSON, &st.DwellThresholdMin,
			&st.VisitCount, &st.VehicleCount, &st.AvgDwellMin, &st.ContactName, &st.ContactPhone,
			&st.Source, &st.Status, &st.CreatedAt); err == nil {
			out = append(out, st)
		}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) CreateStation(c *gin.Context) {
	var st model.Station
	if err := c.ShouldBindJSON(&st); err != nil || strings.TrimSpace(st.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "站点名称不能为空"})
		return
	}
	if st.Code == "" {
		st.Code = fmt.Sprintf("XL-ST-%d", time.Now().Unix()%10000)
	}
	if st.StationType == "" {
		st.StationType = "delivery"
	}
	if st.FenceRadiusM <= 0 {
		st.FenceRadiusM = 300
	}
	if st.DwellThresholdMin <= 0 {
		st.DwellThresholdMin = 120
	}
	res, err := s.DB.Exec(`
		INSERT INTO stations (name, code, station_type, address, district, lng, lat, fence_radius_m, fence_polygon_json, dwell_threshold_min, contact_name, contact_phone, source, status)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,'manual','active')`,
		st.Name, st.Code, st.StationType, st.Address, st.District, st.Lng, st.Lat, st.FenceRadiusM, st.FencePolygonJSON, st.DwellThresholdMin, st.ContactName, st.ContactPhone)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) UpdateStation(c *gin.Context) {
	id := paramInt64(c, "id")
	var st model.Station
	if err := c.ShouldBindJSON(&st); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_, err := s.DB.Exec(`
		UPDATE stations SET name=?, station_type=?, address=?, district=?, lng=?, lat=?, fence_radius_m=?, fence_polygon_json=?, dwell_threshold_min=?, contact_name=?, contact_phone=?, status=?
		WHERE id=?`,
		st.Name, st.StationType, st.Address, st.District, st.Lng, st.Lat, st.FenceRadiusM, st.FencePolygonJSON, st.DwellThresholdMin, st.ContactName, st.ContactPhone, st.Status, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) DeleteStation(c *gin.Context) {
	id := paramInt64(c, "id")
	_, _ = s.DB.Exec(`DELETE FROM stations WHERE id=?`, id)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) StationStops(c *gin.Context) {
	id := paramInt64(c, "id")
	rows, err := s.DB.Query(`
		SELECT s.id, s.vehicle_id, v.plate_no, s.station_id, s.start_time, s.end_time,
			s.duration_min, s.lng, s.lat, s.address, s.point_count, s.acc_off
		FROM stop_events s
		JOIN vehicles v ON v.id = s.vehicle_id
		WHERE s.station_id = ?
		ORDER BY s.start_time DESC LIMIT 50`, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := make([]model.StopEvent, 0)
	for rows.Next() {
		var st model.StopEvent
		if err := rows.Scan(&st.ID, &st.VehicleID, &st.PlateNo, &st.StationID, &st.StartTime, &st.EndTime,
			&st.DurationMin, &st.Lng, &st.Lat, &st.Address, &st.PointCount, &st.AccOff); err == nil {
			out = append(out, st)
		}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) ListRoutes(c *gin.Context) {
	rows, err := s.DB.Query(`
		SELECT r.id, r.name, r.code, r.fleet_id, COALESCE(f.name,''), COALESCE(f.color,'#DC2626'),
			r.origin_station_id, COALESCE(s1.name,''), r.dest_station_id, COALESCE(s2.name,''),
			r.distance_km, r.est_duration_min, r.speed_limit_kmh, r.deviation_tolerance_m,
			r.polyline_json, r.trip_count, r.status, r.source, r.created_at
		FROM routes r
		LEFT JOIN fleets f ON f.id = r.fleet_id
		LEFT JOIN stations s1 ON s1.id = r.origin_station_id
		LEFT JOIN stations s2 ON s2.id = r.dest_station_id
		ORDER BY r.trip_count DESC, r.id`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := make([]model.Route, 0)
	for rows.Next() {
		var rt model.Route
		if err := rows.Scan(&rt.ID, &rt.Name, &rt.Code, &rt.FleetID, &rt.FleetName, &rt.FleetColor,
			&rt.OriginStationID, &rt.OriginName, &rt.DestStationID, &rt.DestName,
			&rt.DistanceKm, &rt.EstDurationMin, &rt.SpeedLimitKmh, &rt.DeviationToleranceM,
			&rt.PolylineJSON, &rt.TripCount, &rt.Status, &rt.Source, &rt.CreatedAt); err == nil {
			out = append(out, rt)
		}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) CreateRoute(c *gin.Context) {
	var rt model.Route
	if err := c.ShouldBindJSON(&rt); err != nil || strings.TrimSpace(rt.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "线路名称不能为空"})
		return
	}
	if rt.Code == "" {
		rt.Code = fmt.Sprintf("XL-RT-%d", time.Now().Unix()%10000)
	}
	if rt.PolylineJSON == "" {
		rt.PolylineJSON = "[]"
	}
	if rt.SpeedLimitKmh <= 0 {
		rt.SpeedLimitKmh = 80
	}
	if rt.DeviationToleranceM <= 0 {
		rt.DeviationToleranceM = 500
	}
	res, err := s.DB.Exec(`
		INSERT INTO routes (name, code, fleet_id, origin_station_id, dest_station_id, distance_km, est_duration_min, speed_limit_kmh, deviation_tolerance_m, polyline_json, source, status)
		VALUES (?,?,?,?,?,?,?,?,?,?,'manual','active')`,
		rt.Name, rt.Code, rt.FleetID, rt.OriginStationID, rt.DestStationID, rt.DistanceKm, rt.EstDurationMin, rt.SpeedLimitKmh, rt.DeviationToleranceM, rt.PolylineJSON)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) UpdateRoute(c *gin.Context) {
	id := paramInt64(c, "id")
	var rt model.Route
	if err := c.ShouldBindJSON(&rt); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_, err := s.DB.Exec(`
		UPDATE routes SET name=?, fleet_id=?, origin_station_id=?, dest_station_id=?, distance_km=?, est_duration_min=?, speed_limit_kmh=?, deviation_tolerance_m=?, polyline_json=?, status=?
		WHERE id=?`,
		rt.Name, rt.FleetID, rt.OriginStationID, rt.DestStationID, rt.DistanceKm, rt.EstDurationMin, rt.SpeedLimitKmh, rt.DeviationToleranceM, rt.PolylineJSON, rt.Status, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) DeleteRoute(c *gin.Context) {
	id := paramInt64(c, "id")
	_, _ = s.DB.Exec(`DELETE FROM routes WHERE id=?`, id)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) latestJobIDForVehicle(vehicleID int64) int64 {
	var jobID int64
	err := s.DB.QueryRow(`
		SELECT job_id FROM track_points_clean
		WHERE vehicle_id = ?
		ORDER BY job_id DESC LIMIT 1`, vehicleID).Scan(&jobID)
	if err != nil {
		return 0
	}
	return jobID
}

func (s *Server) VehicleTrajectory(c *gin.Context) {
	vehicleID := paramInt64(c, "id")
	startT := c.Query("start")
	endT := c.Query("end")
	mode := c.DefaultQuery("mode", "clean")
	maxPts := int(queryInt64(c, "max_points"))
	if maxPts <= 0 || maxPts > 10000 {
		maxPts = 3500
	}

	var pts []model.TrackPoint
	var totalCount int
	if mode == "raw" {
		where := "vehicle_id = ?"
		args := []any{vehicleID}
		if startT != "" {
			where += " AND device_time >= ?"
			args = append(args, startT)
		}
		if endT != "" {
			where += " AND device_time <= ?"
			args = append(args, endT)
		}
		rows, err := s.DB.Query(`
			SELECT id, device_time, server_time, gcj_lng, gcj_lat, raw_lng, raw_lat,
				speed, heading, direction, mileage, address, status_text, alarm_text, is_reupload
			FROM track_points_raw WHERE `+where+` ORDER BY device_time`, args...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		for rows.Next() {
			var p model.TrackPoint
			p.IsKept = 1
			if err := rows.Scan(&p.ID, &p.DeviceTime, &p.ServerTime, &p.Lng, &p.Lat, &p.RawLng, &p.RawLat,
				&p.Speed, &p.Heading, &p.Direction, &p.Mileage, &p.Address, &p.StatusText, &p.AlarmText, &p.IsReupload); err == nil {
				pts = append(pts, p)
			}
		}
		rows.Close()
		totalCount = len(pts)
	} else {
		jobID := queryInt64(c, "job_id")
		if jobID == 0 {
			jobID = s.latestJobIDForVehicle(vehicleID)
		}
		where := "job_id = ? AND vehicle_id = ? AND is_kept = 1"
		args := []any{jobID, vehicleID}
		if startT != "" {
			where += " AND device_time >= ?"
			args = append(args, startT)
		}
		if endT != "" {
			where += " AND device_time <= ?"
			args = append(args, endT)
		}
		rows, err := s.DB.Query(`
			SELECT id, raw_id, device_time, lng, lat, speed, heading, mileage, address, status_text, is_reupload, is_kept, filter_reason
			FROM track_points_clean WHERE `+where+` ORDER BY device_time`, args...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		for rows.Next() {
			var p model.TrackPoint
			if err := rows.Scan(&p.ID, &p.RawID, &p.DeviceTime, &p.Lng, &p.Lat, &p.Speed, &p.Heading,
				&p.Mileage, &p.Address, &p.StatusText, &p.IsReupload, &p.IsKept, &p.FilterReason); err == nil {
				pts = append(pts, p)
			}
		}
		rows.Close()
		totalCount = len(pts)
	}

	sampled := downsamplePoints(pts, maxPts)

	// Stops in range
	stopWhere := "s.vehicle_id = ?"
	stopArgs := []any{vehicleID}
	if startT != "" {
		stopWhere += " AND s.end_time >= ?"
		stopArgs = append(stopArgs, startT)
	}
	if endT != "" {
		stopWhere += " AND s.start_time <= ?"
		stopArgs = append(stopArgs, endT)
	}
	sRows, _ := s.DB.Query(`
		SELECT s.id, s.vehicle_id, s.station_id, COALESCE(st.name,''), s.start_time, s.end_time,
			s.duration_min, s.lng, s.lat, s.address, s.point_count, s.acc_off
		FROM stop_events s
		LEFT JOIN stations st ON st.id = s.station_id
		WHERE `+stopWhere+` ORDER BY s.start_time`, stopArgs...)
	stops := make([]model.StopEvent, 0)
	if sRows != nil {
		for sRows.Next() {
			var st model.StopEvent
			if err := sRows.Scan(&st.ID, &st.VehicleID, &st.StationID, &st.StationName, &st.StartTime, &st.EndTime,
				&st.DurationMin, &st.Lng, &st.Lat, &st.Address, &st.PointCount, &st.AccOff); err == nil {
				stops = append(stops, st)
			}
		}
		sRows.Close()
	}

	// Alerts in range
	alertWhere := "a.vehicle_id = ?"
	alertArgs := []any{vehicleID}
	if startT != "" {
		alertWhere += " AND a.occurred_at >= ?"
		alertArgs = append(alertArgs, startT)
	}
	if endT != "" {
		alertWhere += " AND a.occurred_at <= ?"
		alertArgs = append(alertArgs, endT)
	}
	alerts, _ := s.queryAlerts(alertWhere, alertArgs, 100, 0)

	var maxSpd, minMil, maxMil, movSum float64
	var movCnt int
	minMil = -1
	for _, p := range pts {
		if p.Speed > maxSpd {
			maxSpd = p.Speed
		}
		if p.Speed > 2 {
			movCnt++
			movSum += p.Speed
		}
		if p.Mileage > 0 {
			if minMil < 0 || p.Mileage < minMil {
				minMil = p.Mileage
			}
			if p.Mileage > maxMil {
				maxMil = p.Mileage
			}
		}
	}
	avgSpd := 0.0
	if movCnt > 0 {
		avgSpd = math.Round((movSum/float64(movCnt))*10) / 10
	}
	distKm := 0.0
	if minMil >= 0 && maxMil > minMil {
		distKm = math.Round((maxMil-minMil)*10) / 10
	}

	c.JSON(http.StatusOK, gin.H{
		"vehicle_id":  vehicleID,
		"mode":        mode,
		"total_count": totalCount,
		"returned":    len(sampled),
		"summary": gin.H{
			"distance_km": distKm,
			"max_speed":   maxSpd,
			"avg_speed":   avgSpd,
			"stop_count":  len(stops),
			"alert_count": len(alerts),
		},
		"points": sampled,
		"stops":  stops,
		"alerts": alerts,
	})
}

func downsamplePoints(pts []model.TrackPoint, maxPts int) []model.TrackPoint {
	if len(pts) <= maxPts || maxPts <= 2 {
		return pts
	}
	out := make([]model.TrackPoint, 0, maxPts)
	step := float64(len(pts)-1) / float64(maxPts-1)
	for i := 0; i < maxPts; i++ {
		idx := int(math.Round(float64(i) * step))
		if idx >= len(pts) {
			idx = len(pts) - 1
		}
		out = append(out, pts[idx])
	}
	return out
}

func (s *Server) ListCleanJobs(c *gin.Context) {
	rows, err := s.DB.Query(`
		SELECT j.id, j.name, j.vehicle_id, COALESCE(v.plate_no,'全车队'), j.params_json,
			j.total_raw_points, j.kept_points, j.removed_points,
			j.dedup_removed, j.coord_removed, j.jump_removed, j.drift_removed,
			j.reorder_count, j.reupload_count, j.raw_distance_km, j.clean_distance_km,
			j.status, j.duration_ms, j.created_at
		FROM clean_jobs j
		LEFT JOIN vehicles v ON v.id = j.vehicle_id
		ORDER BY j.id DESC LIMIT 50`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := make([]model.CleanJob, 0)
	for rows.Next() {
		var j model.CleanJob
		if err := rows.Scan(&j.ID, &j.Name, &j.VehicleID, &j.PlateNo, &j.ParamsJSON,
			&j.TotalRawPoints, &j.KeptPoints, &j.RemovedPoints,
			&j.DedupRemoved, &j.CoordRemoved, &j.JumpRemoved, &j.DriftRemoved,
			&j.ReorderCount, &j.ReuploadCount, &j.RawDistanceKm, &j.CleanDistanceKm,
			&j.Status, &j.DurationMs, &j.CreatedAt); err == nil {
			out = append(out, j)
		}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) GetCleanJob(c *gin.Context) {
	id := paramInt64(c, "id")
	var j model.CleanJob
	err := s.DB.QueryRow(`
		SELECT j.id, j.name, j.vehicle_id, COALESCE(v.plate_no,'全车队'), j.params_json,
			j.total_raw_points, j.kept_points, j.removed_points,
			j.dedup_removed, j.coord_removed, j.jump_removed, j.drift_removed,
			j.reorder_count, j.reupload_count, j.raw_distance_km, j.clean_distance_km,
			j.status, j.duration_ms, j.created_at
		FROM clean_jobs j
		LEFT JOIN vehicles v ON v.id = j.vehicle_id
		WHERE j.id = ?`, id).Scan(&j.ID, &j.Name, &j.VehicleID, &j.PlateNo, &j.ParamsJSON,
		&j.TotalRawPoints, &j.KeptPoints, &j.RemovedPoints,
		&j.DedupRemoved, &j.CoordRemoved, &j.JumpRemoved, &j.DriftRemoved,
		&j.ReorderCount, &j.ReuploadCount, &j.RawDistanceKm, &j.CleanDistanceKm,
		&j.Status, &j.DurationMs, &j.CreatedAt)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job not found"})
		return
	}
	c.JSON(http.StatusOK, j)
}

func (s *Server) CleaningCompare(c *gin.Context) {
	vehicleID := queryInt64(c, "vehicle_id")
	if vehicleID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "vehicle_id is required"})
		return
	}
	jobID := queryInt64(c, "job_id")
	if jobID == 0 {
		jobID = s.latestJobIDForVehicle(vehicleID)
	}
	startT := c.Query("start")
	endT := c.Query("end")
	maxPts := int(queryInt64(c, "max_points"))
	if maxPts <= 0 || maxPts > 6000 {
		maxPts = 2500
	}

	where := "job_id = ? AND vehicle_id = ?"
	args := []any{jobID, vehicleID}
	if startT != "" {
		where += " AND device_time >= ?"
		args = append(args, startT)
	}
	if endT != "" {
		where += " AND device_time <= ?"
		args = append(args, endT)
	}

	rows, err := s.DB.Query(`
		SELECT id, raw_id, device_time, lng, lat, speed, heading, mileage, address, status_text, is_reupload, is_kept, filter_reason
		FROM track_points_clean WHERE `+where+` ORDER BY device_time`, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	var rawAll, keptAll, removedAll []model.TrackPoint
	reasonCounts := map[string]int{}
	for rows.Next() {
		var p model.TrackPoint
		if err := rows.Scan(&p.ID, &p.RawID, &p.DeviceTime, &p.Lng, &p.Lat, &p.Speed, &p.Heading,
			&p.Mileage, &p.Address, &p.StatusText, &p.IsReupload, &p.IsKept, &p.FilterReason); err != nil {
			continue
		}
		rawAll = append(rawAll, p)
		if p.IsKept == 1 {
			keptAll = append(keptAll, p)
		} else {
			removedAll = append(removedAll, p)
			reasonCounts[p.FilterReason]++
		}
	}

	// Calculate job-specific vehicle stats
	reuploadCnt := 0
	for _, p := range rawAll {
		if p.IsReupload == 1 {
			reuploadCnt++
		}
	}
	removedSample := downsamplePoints(removedAll, 600)
	c.JSON(http.StatusOK, gin.H{
		"job_id":        jobID,
		"vehicle_id":    vehicleID,
		"total_raw":     len(rawAll),
		"kept_count":    len(keptAll),
		"removed_count": len(removedAll),
		"reupload_count": reuploadCnt,
		"reason_counts": reasonCounts,
		"raw_points":    downsamplePoints(rawAll, maxPts),
		"clean_points":  downsamplePoints(keptAll, maxPts),
		"removed_points": removedSample,
	})
}

func (s *Server) RunCleaning(c *gin.Context) {
	var body struct {
		Name      string            `json:"name"`
		VehicleID int64             `json:"vehicle_id"`
		Params    model.CleanParams `json:"params"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.VehicleID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要清洗的车辆"})
		return
	}
	if body.Name == "" {
		body.Name = fmt.Sprintf("自定义清洗 %s", time.Now().Format("01-02 15:04:05"))
	}
	paramsBytes, _ := json.Marshal(body.Params)

	start := time.Now()
	rows, err := s.DB.Query(`
		SELECT id, vehicle_id, device_time, raw_lng, raw_lat, gcj_lng, gcj_lat,
			speed, heading, mileage, address, status_text, alarm_text, is_reupload
		FROM track_points_raw WHERE vehicle_id = ? ORDER BY id`, body.VehicleID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var rawPts []cleaning.RawPoint
	for rows.Next() {
		var p cleaning.RawPoint
		if err := rows.Scan(&p.ID, &p.VehicleID, &p.DeviceTime, &p.RawLng, &p.RawLat, &p.Lng, &p.Lat,
			&p.Speed, &p.Heading, &p.Mileage, &p.Address, &p.StatusText, &p.AlarmText, &p.IsReupload); err == nil {
			rawPts = append(rawPts, p)
		}
	}
	rows.Close()

	cleanRes, stats := cleaning.Run(rawPts, body.Params)
	durMs := time.Since(start).Milliseconds()

	res, err := s.DB.Exec(`
		INSERT INTO clean_jobs (
			name, vehicle_id, params_json,
			total_raw_points, kept_points, removed_points,
			dedup_removed, coord_removed, jump_removed, drift_removed,
			reorder_count, reupload_count, raw_distance_km, clean_distance_km,
			status, duration_ms
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,'done',?)`,
		body.Name, body.VehicleID, string(paramsBytes),
		stats.TotalRaw, stats.Kept, stats.Removed,
		stats.DedupRemoved, stats.CoordRemoved, stats.JumpRemoved, stats.DriftRemoved,
		stats.ReorderCount, stats.ReuploadCount, stats.RawDistanceKm, stats.CleanDistanceKm, durMs)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	jobID, _ := res.LastInsertId()

	tx, err := s.DB.Begin()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	stmt, err := tx.Prepare(`
		INSERT INTO track_points_clean (
			job_id, vehicle_id, raw_id, device_time, lng, lat, speed, heading,
			mileage, address, status_text, is_reupload, is_kept, filter_reason
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for _, p := range cleanRes {
		kept := 0
		if p.IsKept {
			kept = 1
		}
		if _, err := stmt.Exec(jobID, body.VehicleID, p.Raw.ID, p.Raw.DeviceTime, p.Raw.Lng, p.Raw.Lat,
			p.Raw.Speed, p.Raw.Heading, p.Raw.Mileage, p.Raw.Address, p.Raw.StatusText,
			p.Raw.IsReupload, kept, p.FilterReason); err != nil {
			_ = tx.Rollback()
			stmt.Close()
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	_, _ = s.DB.Exec(`UPDATE vehicles SET clean_point_count=? WHERE id=?`, stats.Kept, body.VehicleID)

	c.JSON(http.StatusOK, gin.H{
		"job_id": jobID,
		"stats":  stats,
		"ms":     durMs,
	})
}

func (s *Server) queryAlerts(where string, args []any, limit, offset int) ([]model.Alert, error) {
	if where == "" {
		where = "1=1"
	}
	sqlStr := `
		SELECT a.id, a.vehicle_id, v.plate_no, f.name, f.color,
			a.driver_id, COALESCE(d.name,''), a.category, a.severity, a.title, a.content,
			a.source, a.occurred_at, a.lng, a.lat, a.address, a.speed,
			a.status, a.handle_note, a.handled_by, a.handled_at
		FROM alerts a
		JOIN vehicles v ON v.id = a.vehicle_id
		JOIN fleets f ON f.id = v.fleet_id
		LEFT JOIN drivers d ON d.id = a.driver_id
		WHERE ` + where + `
		ORDER BY a.occurred_at DESC
		LIMIT ? OFFSET ?`
	qArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.DB.Query(sqlStr, qArgs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Alert, 0)
	for rows.Next() {
		var a model.Alert
		if err := rows.Scan(&a.ID, &a.VehicleID, &a.PlateNo, &a.FleetName, &a.FleetColor,
			&a.DriverID, &a.DriverName, &a.Category, &a.Severity, &a.Title, &a.Content,
			&a.Source, &a.OccurredAt, &a.Lng, &a.Lat, &a.Address, &a.Speed,
			&a.Status, &a.HandleNote, &a.HandledBy, &a.HandledAt); err == nil {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *Server) ListAlerts(c *gin.Context) {
	where := []string{"1=1"}
	args := []any{}
	if st := c.Query("status"); st != "" && st != "all" {
		where = append(where, "a.status = ?")
		args = append(args, st)
	}
	if sev := c.Query("severity"); sev != "" && sev != "all" {
		where = append(where, "a.severity = ?")
		args = append(args, sev)
	}
	if cat := c.Query("category"); cat != "" && cat != "all" {
		where = append(where, "a.category = ?")
		args = append(args, cat)
	}
	if vid := queryInt64(c, "vehicle_id"); vid > 0 {
		where = append(where, "a.vehicle_id = ?")
		args = append(args, vid)
	}
	if fid := queryInt64(c, "fleet_id"); fid > 0 {
		where = append(where, "v.fleet_id = ?")
		args = append(args, fid)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		where = append(where, "(v.plate_no LIKE ? OR COALESCE(d.name,'') LIKE ? OR a.title LIKE ? OR a.address LIKE ?)")
		args = append(args, like, like, like, like)
	}
	page := int(queryInt64(c, "page"))
	if page < 1 {
		page = 1
	}
	pageSize := int(queryInt64(c, "page_size"))
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 30
	}
	whereStr := strings.Join(where, " AND ")

	var total int
	_ = s.DB.QueryRow(`
		SELECT COUNT(*) FROM alerts a
		JOIN vehicles v ON v.id = a.vehicle_id
		LEFT JOIN drivers d ON d.id = a.driver_id
		WHERE `+whereStr, args...).Scan(&total)

	items, err := s.queryAlerts(whereStr, args, pageSize, (page-1)*pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "page": page, "page_size": pageSize, "items": items})
}

func (s *Server) AlertStats(c *gin.Context) {
	statusCounts := map[string]int{"pending": 0, "processing": 0, "resolved": 0, "ignored": 0}
	rows, _ := s.DB.Query(`SELECT status, COUNT(*) FROM alerts GROUP BY status`)
	if rows != nil {
		for rows.Next() {
			var k string
			var v int
			if err := rows.Scan(&k, &v); err == nil {
				statusCounts[k] = v
			}
		}
		rows.Close()
	}
	sevCounts := map[string]int{"critical": 0, "warning": 0, "info": 0}
	rows, _ = s.DB.Query(`SELECT severity, COUNT(*) FROM alerts GROUP BY severity`)
	if rows != nil {
		for rows.Next() {
			var k string
			var v int
			if err := rows.Scan(&k, &v); err == nil {
				sevCounts[k] = v
			}
		}
		rows.Close()
	}
	type rankItem struct {
		VehicleID  int64   `json:"vehicle_id"`
		PlateNo    string  `json:"plate_no"`
		DriverName string  `json:"driver_name"`
		FleetName  string  `json:"fleet_name"`
		Total      int     `json:"total"`
		Critical   int     `json:"critical"`
		Score      float64 `json:"safety_score"`
	}
	topRows, _ := s.DB.Query(`
		SELECT v.id, v.plate_no, COALESCE(d.name,''), f.name,
			COUNT(a.id),
			COALESCE(SUM(CASE WHEN a.severity='critical' THEN 1 ELSE 0 END),0),
			COALESCE(d.safety_score, 95)
		FROM alerts a
		JOIN vehicles v ON v.id = a.vehicle_id
		JOIN fleets f ON f.id = v.fleet_id
		LEFT JOIN drivers d ON d.id = a.driver_id
		GROUP BY v.id
		ORDER BY COUNT(a.id) DESC LIMIT 10`)
	ranking := make([]rankItem, 0)
	if topRows != nil {
		for topRows.Next() {
			var it rankItem
			if err := topRows.Scan(&it.VehicleID, &it.PlateNo, &it.DriverName, &it.FleetName, &it.Total, &it.Critical, &it.Score); err == nil {
				ranking = append(ranking, it)
			}
		}
		topRows.Close()
	}
	c.JSON(http.StatusOK, gin.H{
		"status_counts":   statusCounts,
		"severity_counts": sevCounts,
		"driver_ranking":  ranking,
	})
}

func (s *Server) HandleAlert(c *gin.Context) {
	id := paramInt64(c, "id")
	var body struct {
		Status     string `json:"status"`
		HandleNote string `json:"handle_note"`
		HandledBy  string `json:"handled_by"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if body.HandledBy == "" {
		body.HandledBy = "值班调度员"
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	_, err := s.DB.Exec(`UPDATE alerts SET status=?, handle_note=?, handled_by=?, handled_at=? WHERE id=?`,
		body.Status, body.HandleNote, body.HandledBy, now, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "handled_at": now})
}

func (s *Server) ListImportLogs(c *gin.Context) {
	rows, err := s.DB.Query(`
		SELECT id, file_path, plate_no, fleet_name, format, row_count, status, message, duration_ms, created_at
		FROM import_logs ORDER BY id DESC LIMIT 100`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id, dur int64
		var fp, pl, fl, fm, st, msg, ca string
		var rc int
		if err := rows.Scan(&id, &fp, &pl, &fl, &fm, &rc, &st, &msg, &dur, &ca); err == nil {
			out = append(out, gin.H{
				"id": id, "file_path": fp, "plate_no": pl, "fleet_name": fl,
				"format": fm, "row_count": rc, "status": st, "message": msg,
				"duration_ms": dur, "created_at": ca,
			})
		}
	}
	c.JSON(http.StatusOK, out)
}

func queryInt64(c *gin.Context, key string) int64 {
	v, _ := strconv.ParseInt(c.Query(key), 10, 64)
	return v
}

func paramInt64(c *gin.Context, key string) int64 {
	v, _ := strconv.ParseInt(c.Param(key), 10, 64)
	return v
}
