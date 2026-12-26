package replay

import (
	"database/sql"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"xl-tms/internal/model"
)

const timeLayout = "2006-01-02 15:04:05"

type ClientMsg struct {
	Action  string `json:"action"` // play, pause, seek, speed, fleet
	At      string `json:"at"`
	Speed   int    `json:"speed"`
	FleetID int64  `json:"fleet_id"`
}

type FrameMsg struct {
	Type       string                      `json:"type"`
	At         string                      `json:"at"`
	Playing    bool                        `json:"playing"`
	Speed      int                         `json:"speed"`
	MinTime    string                      `json:"min_time"`
	MaxTime    string                      `json:"max_time"`
	Vehicles   []model.ReplaySnapshotPoint `json:"vehicles"`
	Summary    map[string]int              `json:"summary"`
}

type Hub struct {
	db      *sql.DB
	mu      sync.Mutex
	clients map[*websocket.Conn]int64 // conn -> fleetFilter
	playing bool
	speed   int // simulated seconds per tick
	current time.Time
	minTime time.Time
	maxTime time.Time
	stopCh  chan struct{}
}

func NewHub(db *sql.DB) *Hub {
	h := &Hub{
		db:      db,
		clients: map[*websocket.Conn]int64{},
		speed:   60,
		stopCh:  make(chan struct{}),
	}
	h.RefreshBounds()
	go h.loop()
	return h
}

func (h *Hub) RefreshBounds() {
	var minS, maxS sql.NullString
	_ = h.db.QueryRow(`SELECT MIN(device_time), MAX(device_time) FROM track_points_raw`).Scan(&minS, &maxS)
	if minS.Valid && maxS.Valid {
		if t1, err := time.ParseInLocation(timeLayout, minS.String, time.Local); err == nil {
			h.minTime = t1
			if h.current.IsZero() {
				// Start at a lively morning hour (day 1, 08:30)
				h.current = time.Date(t1.Year(), t1.Month(), t1.Day(), 8, 30, 0, 0, time.Local)
				if h.current.Before(t1) {
					h.current = t1
				}
			}
		}
		if t2, err := time.ParseInLocation(timeLayout, maxS.String, time.Local); err == nil {
			h.maxTime = t2
		}
	}
}

func (h *Hub) Bounds() (string, string, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.minTime.IsZero() {
		return "2026-01-01 00:00:00", "2026-01-07 23:59:59", "2026-01-01 08:30:00"
	}
	return h.minTime.Format(timeLayout), h.maxTime.Format(timeLayout), h.current.Format(timeLayout)
}

func (h *Hub) SnapshotAt(at string, fleetID int64) ([]model.ReplaySnapshotPoint, map[string]int, error) {
	if at == "" {
		h.mu.Lock()
		at = h.current.Format(timeLayout)
		h.mu.Unlock()
	}

	// Fast correlated subquery using idx_raw_vehicle_time
	query := `
		SELECT v.id, v.plate_no, v.fleet_id, f.name, f.color, COALESCE(d.name,''),
			COALESCE(tp.gcj_lng, v.last_lng), COALESCE(tp.gcj_lat, v.last_lat),
			COALESCE(tp.speed, 0), COALESCE(tp.heading, 0), COALESCE(tp.mileage, v.total_mileage_km),
			COALESCE(tp.address, v.last_address), COALESCE(tp.status_text, v.last_status_text),
			COALESCE(tp.device_time, v.last_seen_at),
			CASE WHEN COALESCE(tp.alarm_text,'') != '' THEN 1 ELSE 0 END AS has_alarm
		FROM vehicles v
		JOIN fleets f ON f.id = v.fleet_id
		LEFT JOIN drivers d ON d.id = v.driver_id
		LEFT JOIN track_points_raw tp ON tp.id = (
			SELECT id FROM track_points_raw r
			WHERE r.vehicle_id = v.id AND r.device_time <= ?
			ORDER BY r.device_time DESC LIMIT 1
		)`
	args := []any{at}
	if fleetID > 0 {
		query += ` WHERE v.fleet_id = ?`
		args = append(args, fleetID)
	}
	query += ` ORDER BY f.id, v.plate_no`

	rows, err := h.db.Query(query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	pts := make([]model.ReplaySnapshotPoint, 0, 64)
	summary := map[string]int{"total": 0, "moving": 0, "idle": 0, "parked": 0, "alarm": 0}
	for rows.Next() {
		var p model.ReplaySnapshotPoint
		var hasAlarm int
		if err := rows.Scan(
			&p.VehicleID, &p.PlateNo, &p.FleetID, &p.FleetName, &p.FleetColor, &p.DriverName,
			&p.Lng, &p.Lat, &p.Speed, &p.Heading, &p.Mileage, &p.Address, &p.StatusText, &p.DeviceTime, &hasAlarm,
		); err != nil {
			continue
		}
		if hasAlarm == 1 {
			p.State = "alarm"
		} else if p.Speed > 2 {
			p.State = "moving"
		} else if containsIdle(p.StatusText) {
			p.State = "idle"
		} else {
			p.State = "parked"
		}
		summary["total"]++
		summary[p.State]++
		pts = append(pts, p)
	}
	return pts, summary, nil
}

func containsIdle(s string) bool {
	for i := 0; i+len("ACC点火") <= len(s); i++ {
		if s[i:i+len("ACC点火")] == "ACC点火" {
			return true
		}
	}
	return false
}

func (h *Hub) HandleConn(conn *websocket.Conn) {
	defer func() {
		h.mu.Lock()
		delete(h.clients, conn)
		h.mu.Unlock()
		_ = conn.Close()
	}()

	h.mu.Lock()
	h.clients[conn] = 0
	h.mu.Unlock()

	h.pushTo(conn, 0)

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var msg ClientMsg
		if err := json.Unmarshal(data, &msg); err != nil {
			continue
		}
		h.mu.Lock()
		switch msg.Action {
		case "play":
			h.playing = true
		case "pause":
			h.playing = false
		case "speed":
			if msg.Speed >= 1 && msg.Speed <= 3600 {
				h.speed = msg.Speed
			}
		case "seek":
			if t, err := time.ParseInLocation(timeLayout, msg.At, time.Local); err == nil {
				h.current = t
			}
		case "fleet":
			h.clients[conn] = msg.FleetID
		}
		fid := h.clients[conn]
		h.mu.Unlock()
		h.pushTo(conn, fid)
	}
}

func (h *Hub) loop() {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-h.stopCh:
			return
		case <-ticker.C:
			h.mu.Lock()
			if !h.playing || len(h.clients) == 0 || h.minTime.IsZero() {
				h.mu.Unlock()
				continue
			}
			h.current = h.current.Add(time.Duration(h.speed) * time.Second)
			if h.current.After(h.maxTime) {
				h.current = h.minTime
			}
			conns := make(map[*websocket.Conn]int64, len(h.clients))
			for c, f := range h.clients {
				conns[c] = f
			}
			h.mu.Unlock()

			for c, f := range conns {
				h.pushTo(c, f)
			}
		}
	}
}

func (h *Hub) pushTo(conn *websocket.Conn, fleetID int64) {
	h.mu.Lock()
	at := h.current.Format(timeLayout)
	playing := h.playing
	spd := h.speed
	minS := h.minTime.Format(timeLayout)
	maxS := h.maxTime.Format(timeLayout)
	h.mu.Unlock()

	pts, summary, err := h.SnapshotAt(at, fleetID)
	if err != nil {
		log.Printf("[replay] snapshot error: %v", err)
		return
	}
	frame := FrameMsg{
		Type:     "frame",
		At:       at,
		Playing:  playing,
		Speed:    spd,
		MinTime:  minS,
		MaxTime:  maxS,
		Vehicles: pts,
		Summary:  summary,
	}
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = conn.WriteJSON(frame)
}
