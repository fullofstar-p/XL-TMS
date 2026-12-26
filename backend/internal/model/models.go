package model

type Fleet struct {
	ID            int64   `json:"id"`
	Name          string  `json:"name"`
	CustomerLabel string  `json:"customer_label"`
	VehicleType   string  `json:"vehicle_type"`
	Color         string  `json:"color"`
	Description   string  `json:"description"`
	VehicleCount  int     `json:"vehicle_count"`
	MovingCount   int     `json:"moving_count"`
	ParkedCount   int     `json:"parked_count"`
	AlertCount    int     `json:"alert_count"`
	TotalMileage  float64 `json:"total_mileage"`
	PeriodMileage float64 `json:"period_mileage"`
}

type Driver struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Phone           string  `json:"phone"`
	LicenseNo       string  `json:"license_no"`
	LicenseType     string  `json:"license_type"`
	ExperienceYears int     `json:"experience_years"`
	Status          string  `json:"status"`
	SafetyScore     float64 `json:"safety_score"`
	AvatarColor     string  `json:"avatar_color"`
	PlateNo         string  `json:"plate_no,omitempty"`
	FleetName       string  `json:"fleet_name,omitempty"`
	AlertCount      int     `json:"alert_count"`
}

type Vehicle struct {
	ID               int64   `json:"id"`
	FleetID          int64   `json:"fleet_id"`
	FleetName        string  `json:"fleet_name"`
	FleetColor       string  `json:"fleet_color"`
	DriverID         *int64  `json:"driver_id"`
	DriverName       string  `json:"driver_name"`
	DriverPhone      string  `json:"driver_phone"`
	PlateNo          string  `json:"plate_no"`
	VehicleCategory  string  `json:"vehicle_category"`
	DeviceCode       string  `json:"device_code"`
	SimCard          string  `json:"sim_card"`
	SourceFormat     string  `json:"source_format"`
	TotalMileageKm   float64 `json:"total_mileage_km"`
	PeriodMileageKm  float64 `json:"period_mileage_km"`
	RawPointCount    int     `json:"raw_point_count"`
	CleanPointCount  int     `json:"clean_point_count"`
	MovingPointCount int     `json:"moving_point_count"`
	MaxSpeed         float64 `json:"max_speed"`
	AvgMovingSpeed   float64 `json:"avg_moving_speed"`
	LastLng          float64 `json:"last_lng"`
	LastLat          float64 `json:"last_lat"`
	LastSpeed        float64 `json:"last_speed"`
	LastDirection    string  `json:"last_direction"`
	LastAddress      string  `json:"last_address"`
	LastStatusText   string  `json:"last_status_text"`
	LastSeenAt       string  `json:"last_seen_at"`
	CurrentState     string  `json:"current_state"`
	FuelLevel        float64 `json:"fuel_level"`
	PendingAlerts    int     `json:"pending_alerts"`
}

type TrackPoint struct {
	ID           int64   `json:"id"`
	RawID        int64   `json:"raw_id,omitempty"`
	DeviceTime   string  `json:"device_time"`
	ServerTime   string  `json:"server_time,omitempty"`
	Lng          float64 `json:"lng"`
	Lat          float64 `json:"lat"`
	RawLng       float64 `json:"raw_lng,omitempty"`
	RawLat       float64 `json:"raw_lat,omitempty"`
	Speed        float64 `json:"speed"`
	Heading      float64 `json:"heading"`
	Direction    string  `json:"direction,omitempty"`
	Mileage      float64 `json:"mileage"`
	Address      string  `json:"address"`
	StatusText   string  `json:"status_text"`
	AlarmText    string  `json:"alarm_text,omitempty"`
	IsReupload   int     `json:"is_reupload"`
	IsKept       int     `json:"is_kept"`
	FilterReason string  `json:"filter_reason,omitempty"`
}

type StopEvent struct {
	ID          int64   `json:"id"`
	VehicleID   int64   `json:"vehicle_id"`
	PlateNo     string  `json:"plate_no,omitempty"`
	StationID   *int64  `json:"station_id"`
	StationName string  `json:"station_name,omitempty"`
	StartTime   string  `json:"start_time"`
	EndTime     string  `json:"end_time"`
	DurationMin float64 `json:"duration_min"`
	Lng         float64 `json:"lng"`
	Lat         float64 `json:"lat"`
	Address     string  `json:"address"`
	PointCount  int     `json:"point_count"`
	AccOff      int     `json:"acc_off"`
}

type Station struct {
	ID                int64   `json:"id"`
	Name              string  `json:"name"`
	Code              string  `json:"code"`
	StationType       string  `json:"station_type"`
	Address           string  `json:"address"`
	District          string  `json:"district"`
	Lng               float64 `json:"lng"`
	Lat               float64 `json:"lat"`
	FenceRadiusM      int     `json:"fence_radius_m"`
	FencePolygonJSON  string  `json:"fence_polygon_json"`
	DwellThresholdMin int     `json:"dwell_threshold_min"`
	VisitCount        int     `json:"visit_count"`
	VehicleCount      int     `json:"vehicle_count"`
	AvgDwellMin       float64 `json:"avg_dwell_min"`
	ContactName       string  `json:"contact_name"`
	ContactPhone      string  `json:"contact_phone"`
	Source            string  `json:"source"`
	Status            string  `json:"status"`
	CreatedAt         string  `json:"created_at"`
}

type Route struct {
	ID                  int64       `json:"id"`
	Name                string      `json:"name"`
	Code                string      `json:"code"`
	FleetID             *int64      `json:"fleet_id"`
	FleetName           string      `json:"fleet_name"`
	FleetColor          string      `json:"fleet_color"`
	OriginStationID     *int64      `json:"origin_station_id"`
	OriginName          string      `json:"origin_name"`
	DestStationID       *int64      `json:"dest_station_id"`
	DestName            string      `json:"dest_name"`
	DistanceKm          float64     `json:"distance_km"`
	EstDurationMin      int         `json:"est_duration_min"`
	SpeedLimitKmh       float64     `json:"speed_limit_kmh"`
	DeviationToleranceM int         `json:"deviation_tolerance_m"`
	PolylineJSON        string      `json:"polyline_json"`
	TripCount           int         `json:"trip_count"`
	Status              string      `json:"status"`
	Source              string      `json:"source"`
	CreatedAt           string      `json:"created_at"`
	Stations            []StationRef `json:"stations,omitempty"`
}

type StationRef struct {
	StationID    int64   `json:"station_id"`
	Name         string  `json:"name"`
	Seq          int     `json:"seq"`
	EtaOffsetMin int     `json:"eta_offset_min"`
	Lng          float64 `json:"lng"`
	Lat          float64 `json:"lat"`
}

type DispatchOrder struct {
	ID               int64   `json:"id"`
	OrderNo          string  `json:"order_no"`
	VehicleID        *int64  `json:"vehicle_id"`
	PlateNo          string  `json:"plate_no"`
	FleetName        string  `json:"fleet_name"`
	DriverID         *int64  `json:"driver_id"`
	DriverName       string  `json:"driver_name"`
	RouteID          *int64  `json:"route_id"`
	RouteName        string  `json:"route_name"`
	OriginName       string  `json:"origin_name"`
	DestName         string  `json:"dest_name"`
	CargoName        string  `json:"cargo_name"`
	WeightTons       float64 `json:"weight_tons"`
	Status           string  `json:"status"`
	Priority         string  `json:"priority"`
	PlannedDeparture string  `json:"planned_departure"`
	PlannedArrival   string  `json:"planned_arrival"`
	ProgressPct      int     `json:"progress_pct"`
	Remark           string  `json:"remark"`
	CreatedAt        string  `json:"created_at"`
}

type CleanParams struct {
	DedupEnabled      bool    `json:"dedup_enabled"`
	ReorderEnabled    bool    `json:"reorder_enabled"`
	CoordFilter       bool    `json:"coord_filter"`
	MaxJumpSpeedKmh   float64 `json:"max_jump_speed_kmh"`
	DriftRadiusM      float64 `json:"drift_radius_m"`
	DriftSpeedKmh     float64 `json:"drift_speed_kmh"`
	SimplifyTolerance float64 `json:"simplify_tolerance_m"` // 0 = disabled
	KeepReupload      bool    `json:"keep_reupload"`
}

type CleanJob struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	VehicleID       *int64  `json:"vehicle_id"`
	PlateNo         string  `json:"plate_no,omitempty"`
	ParamsJSON      string  `json:"params_json"`
	TotalRawPoints  int     `json:"total_raw_points"`
	KeptPoints      int     `json:"kept_points"`
	RemovedPoints   int     `json:"removed_points"`
	DedupRemoved    int     `json:"dedup_removed"`
	CoordRemoved    int     `json:"coord_removed"`
	JumpRemoved     int     `json:"jump_removed"`
	DriftRemoved    int     `json:"drift_removed"`
	ReorderCount    int     `json:"reorder_count"`
	ReuploadCount   int     `json:"reupload_count"`
	RawDistanceKm   float64 `json:"raw_distance_km"`
	CleanDistanceKm float64 `json:"clean_distance_km"`
	Status          string  `json:"status"`
	DurationMs      int64   `json:"duration_ms"`
	CreatedAt       string  `json:"created_at"`
}

type Alert struct {
	ID         int64   `json:"id"`
	VehicleID  int64   `json:"vehicle_id"`
	PlateNo    string  `json:"plate_no"`
	FleetName  string  `json:"fleet_name"`
	FleetColor string  `json:"fleet_color"`
	DriverID   *int64  `json:"driver_id"`
	DriverName string  `json:"driver_name"`
	Category   string  `json:"category"`
	Severity   string  `json:"severity"`
	Title      string  `json:"title"`
	Content    string  `json:"content"`
	Source     string  `json:"source"`
	OccurredAt string  `json:"occurred_at"`
	Lng        float64 `json:"lng"`
	Lat        float64 `json:"lat"`
	Address    string  `json:"address"`
	Speed      float64 `json:"speed"`
	Status     string  `json:"status"`
	HandleNote string  `json:"handle_note"`
	HandledBy  string  `json:"handled_by"`
	HandledAt  string  `json:"handled_at"`
}

type ReplaySnapshotPoint struct {
	VehicleID  int64   `json:"vehicle_id"`
	PlateNo    string  `json:"plate_no"`
	FleetID    int64   `json:"fleet_id"`
	FleetName  string  `json:"fleet_name"`
	FleetColor string  `json:"fleet_color"`
	DriverName string  `json:"driver_name"`
	Lng        float64 `json:"lng"`
	Lat        float64 `json:"lat"`
	Speed      float64 `json:"speed"`
	Heading    float64 `json:"heading"`
	Mileage    float64 `json:"mileage"`
	Address    string  `json:"address"`
	StatusText string  `json:"status_text"`
	DeviceTime string  `json:"device_time"`
	State      string  `json:"state"` // moving / idle / parked / alarm
}
