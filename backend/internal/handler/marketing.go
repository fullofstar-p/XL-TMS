package handler

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"xl-tms/internal/marketing"
)

func (s *Server) RegisterMarketing(api *gin.RouterGroup) {
	m := api.Group("/marketing")
	{
		m.GET("/overview", s.MarketingOverview)
		m.GET("/profiles", s.ListDriverProfiles)
		m.GET("/packages", s.ListPackages)
		m.POST("/packages", s.CreatePackage)
		m.GET("/recommendations", s.ListRecommendations)
		m.PUT("/recommendations/:id/status", s.UpdateRecommendationStatus)
		m.POST("/recompute", s.RecomputeMarketing)
	}
}

func (s *Server) MarketingOverview(c *gin.Context) {
	var totalProfiles, highValueCount, fuelCount, evCount int
	var totalMonthlyEnergyCost float64
	_ = s.DB.QueryRow(`
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN value_tier IN ('S','A') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN energy_type='fuel' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN energy_type='electric' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(est_monthly_energy_cost), 0)
		FROM driver_profiles`).Scan(&totalProfiles, &highValueCount, &fuelCount, &evCount, &totalMonthlyEnergyCost)

	var totalRecs, pendingRecs, pushedRecs, convertedRecs, ignoredRecs int
	var totalEstSaving float64
	_ = s.DB.QueryRow(`
		SELECT COUNT(*),
			COALESCE(SUM(CASE WHEN status='pending' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status='pushed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status='converted' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status='ignored' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status!='ignored' THEN est_monthly_saving ELSE 0 END), 0)
		FROM package_recommendations`).Scan(&totalRecs, &pendingRecs, &pushedRecs, &convertedRecs, &ignoredRecs, &totalEstSaving)

	// Tier distribution
	tierMap := map[string]int{"S": 0, "A": 0, "B": 0, "C": 0}
	tRows, _ := s.DB.Query(`SELECT value_tier, COUNT(*) FROM driver_profiles GROUP BY value_tier`)
	if tRows != nil {
		for tRows.Next() {
			var k string
			var v int
			if err := tRows.Scan(&k, &v); err == nil {
				tierMap[k] = v
			}
		}
		tRows.Close()
	}

	// Package stats
	pRows, _ := s.DB.Query(`
		SELECT p.id, p.code, p.name, p.category, p.energy_scope, p.color,
			COUNT(r.id),
			COALESCE(SUM(CASE WHEN r.status='pushed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN r.status='converted' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(r.est_monthly_saving), 0)
		FROM package_catalog p
		LEFT JOIN package_recommendations r ON r.package_id = p.id
		GROUP BY p.id
		ORDER BY COUNT(r.id) DESC`)
	pkgStats := make([]gin.H, 0)
	if pRows != nil {
		for pRows.Next() {
			var id int64
			var code, name, cat, energy, color string
			var total, pushed, conv int
			var sav float64
			if err := pRows.Scan(&id, &code, &name, &cat, &energy, &color, &total, &pushed, &conv, &sav); err == nil {
				pkgStats = append(pkgStats, gin.H{
					"id": id, "code": code, "name": name, "category": cat, "energy_scope": energy, "color": color,
					"matched_count": total, "pushed_count": pushed, "converted_count": conv,
					"est_monthly_saving": math.Round(sav),
				})
			}
		}
		pRows.Close()
	}

	// Top hotspot cities across all profiles
	cityCount := map[string]int{}
	cRows, _ := s.DB.Query(`SELECT top_cities FROM driver_profiles WHERE top_cities != ''`)
	if cRows != nil {
		for cRows.Next() {
			var cs string
			if err := cRows.Scan(&cs); err == nil {
				for _, city := range strings.Split(cs, "、") {
					city = strings.TrimSpace(city)
					if city != "" {
						cityCount[city]++
					}
				}
			}
		}
		cRows.Close()
	}
	type kv struct {
		Name  string `json:"name"`
		Value int    `json:"value"`
	}
	var cities []kv
	for k, v := range cityCount {
		cities = append(cities, kv{k, v})
	}
	sort.Slice(cities, func(i, j int) bool { return cities[i].Value > cities[j].Value })
	if len(cities) > 8 {
		cities = cities[:8]
	}

	convRate := 0.0
	if pushedRecs+convertedRecs > 0 {
		convRate = math.Round((float64(convertedRecs)/float64(pushedRecs+convertedRecs))*1000) / 10
	}

	c.JSON(http.StatusOK, gin.H{
		"kpi": gin.H{
			"total_profiles":           totalProfiles,
			"high_value_count":         highValueCount,
			"fuel_count":               fuelCount,
			"ev_count":                 evCount,
			"est_monthly_energy_cost":  math.Round(totalMonthlyEnergyCost),
			"total_recs":               totalRecs,
			"pending_recs":             pendingRecs,
			"pushed_recs":              pushedRecs,
			"converted_recs":           convertedRecs,
			"ignored_recs":             ignoredRecs,
			"conversion_rate":          convRate,
			"total_est_monthly_saving": math.Round(totalEstSaving),
		},
		"tiers":         tierMap,
		"package_stats": pkgStats,
		"top_cities":    cities,
	})
}

func (s *Server) ListDriverProfiles(c *gin.Context) {
	where := []string{"1=1"}
	args := []any{}
	if fid := queryInt64(c, "fleet_id"); fid > 0 {
		where = append(where, "dp.fleet_id = ?")
		args = append(args, fid)
	}
	if en := c.Query("energy_type"); en != "" && en != "all" {
		where = append(where, "dp.energy_type = ?")
		args = append(args, en)
	}
	if tier := c.Query("tier"); tier != "" && tier != "all" {
		where = append(where, "dp.value_tier = ?")
		args = append(args, tier)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		where = append(where, "(v.plate_no LIKE ? OR COALESCE(d.name,'') LIKE ? OR dp.top_cities LIKE ? OR dp.tags_json LIKE ?)")
		args = append(args, like, like, like, like)
	}

	rows, err := s.DB.Query(`
		SELECT dp.vehicle_id, v.plate_no, dp.driver_id, COALESCE(d.name,''), COALESCE(d.phone,''),
			dp.fleet_id, f.name, f.color, dp.energy_type,
			dp.period_mileage_km, dp.avg_daily_km, dp.est_monthly_km, dp.active_days,
			dp.moving_points, dp.night_moving_points, dp.night_ratio_pct, dp.idle_hours,
			dp.overspeed_count, dp.fatigue_count, dp.parking_timeout_count, dp.total_alerts,
			dp.safety_score, dp.top_cities, dp.est_monthly_energy_cost,
			dp.value_tier, dp.value_score, dp.tags_json,
			(SELECT COUNT(*) FROM package_recommendations r WHERE r.vehicle_id = dp.vehicle_id)
		FROM driver_profiles dp
		JOIN vehicles v ON v.id = dp.vehicle_id
		JOIN fleets f ON f.id = dp.fleet_id
		LEFT JOIN drivers d ON d.id = dp.driver_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY dp.value_score DESC`, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	out := make([]gin.H, 0)
	for rows.Next() {
		var vid, fid int64
		var did *int64
		var plate, dname, dphone, fname, fcolor, energy, cities, tier, tagsJSON string
		var pKm, avgD, estM, nightR, idleH, safety, estCost, valScore float64
		var actDays, movP, nightP, overC, fatC, parkC, totAl, recCnt int
		if err := rows.Scan(&vid, &plate, &did, &dname, &dphone, &fid, &fname, &fcolor, &energy,
			&pKm, &avgD, &estM, &actDays, &movP, &nightP, &nightR, &idleH,
			&overC, &fatC, &parkC, &totAl, &safety, &cities, &estCost,
			&tier, &valScore, &tagsJSON, &recCnt); err != nil {
			continue
		}
		var tags []string
		_ = json.Unmarshal([]byte(tagsJSON), &tags)
		out = append(out, gin.H{
			"vehicle_id": vid, "plate_no": plate, "driver_id": did, "driver_name": dname, "driver_phone": dphone,
			"fleet_id": fid, "fleet_name": fname, "fleet_color": fcolor, "energy_type": energy,
			"period_mileage_km": pKm, "avg_daily_km": avgD, "est_monthly_km": estM, "active_days": actDays,
			"moving_points": movP, "night_moving_points": nightP, "night_ratio_pct": nightR, "idle_hours": idleH,
			"overspeed_count": overC, "fatigue_count": fatC, "parking_timeout_count": parkC, "total_alerts": totAl,
			"safety_score": safety, "top_cities": cities, "est_monthly_energy_cost": estCost,
			"value_tier": tier, "value_score": valScore, "tags": tags, "rec_count": recCnt,
		})
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) ListPackages(c *gin.Context) {
	rows, err := s.DB.Query(`
		SELECT p.id, p.code, p.name, p.category, p.energy_scope, p.price_label,
			p.discount_desc, p.benefit_highlights, p.color, p.status,
			COUNT(r.id),
			COALESCE(SUM(CASE WHEN r.status='pushed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN r.status='converted' THEN 1 ELSE 0 END), 0)
		FROM package_catalog p
		LEFT JOIN package_recommendations r ON r.package_id = p.id
		GROUP BY p.id
		ORDER BY COUNT(r.id) DESC, p.id`)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()
	out := make([]gin.H, 0)
	for rows.Next() {
		var id int64
		var code, name, cat, energy, price, disc, hl, color, status string
		var total, pushed, conv int
		if err := rows.Scan(&id, &code, &name, &cat, &energy, &price, &disc, &hl, &color, &status, &total, &pushed, &conv); err == nil {
			out = append(out, gin.H{
				"id": id, "code": code, "name": name, "category": cat, "energy_scope": energy,
				"price_label": price, "discount_desc": disc, "benefit_highlights": hl,
				"color": color, "status": status,
				"matched_count": total, "pushed_count": pushed, "converted_count": conv,
			})
		}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) CreatePackage(c *gin.Context) {
	var body struct {
		Code              string `json:"code"`
		Name              string `json:"name"`
		Category          string `json:"category"`
		EnergyScope       string `json:"energy_scope"`
		PriceLabel        string `json:"price_label"`
		DiscountDesc      string `json:"discount_desc"`
		BenefitHighlights string `json:"benefit_highlights"`
		Color             string `json:"color"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "套餐名称不能为空"})
		return
	}
	if body.Code == "" {
		body.Code = fmt.Sprintf("PKG-%d", time.Now().Unix()%100000)
	}
	if body.EnergyScope == "" {
		body.EnergyScope = "all"
	}
	if body.Category == "" {
		body.Category = "other"
	}
	if body.Color == "" {
		body.Color = "#dc2626"
	}
	res, err := s.DB.Exec(`
		INSERT INTO package_catalog (code, name, category, energy_scope, price_label, discount_desc, benefit_highlights, color, status)
		VALUES (?,?,?,?,?,?,?,?,'active')`,
		body.Code, body.Name, body.Category, body.EnergyScope, body.PriceLabel, body.DiscountDesc, body.BenefitHighlights, body.Color)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	id, _ := res.LastInsertId()
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) ListRecommendations(c *gin.Context) {
	where := []string{"1=1"}
	args := []any{}
	if st := c.Query("status"); st != "" && st != "all" {
		where = append(where, "r.status = ?")
		args = append(args, st)
	}
	if pid := queryInt64(c, "package_id"); pid > 0 {
		where = append(where, "r.package_id = ?")
		args = append(args, pid)
	}
	if vid := queryInt64(c, "vehicle_id"); vid > 0 {
		where = append(where, "r.vehicle_id = ?")
		args = append(args, vid)
	}
	if fid := queryInt64(c, "fleet_id"); fid > 0 {
		where = append(where, "v.fleet_id = ?")
		args = append(args, fid)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		where = append(where, "(v.plate_no LIKE ? OR COALESCE(d.name,'') LIKE ? OR p.name LIKE ? OR r.reason LIKE ?)")
		args = append(args, like, like, like, like)
	}

	rows, err := s.DB.Query(`
		SELECT r.id, r.vehicle_id, v.plate_no, f.name, f.color,
			r.driver_id, COALESCE(d.name,''), COALESCE(d.phone,''),
			r.package_id, p.name, p.code, p.category, p.color, p.price_label,
			r.priority_score, r.est_monthly_saving, r.reason, r.status, r.note, r.updated_at,
			COALESCE(dp.value_tier,'B'), COALESCE(dp.energy_type,'fuel')
		FROM package_recommendations r
		JOIN vehicles v ON v.id = r.vehicle_id
		JOIN fleets f ON f.id = v.fleet_id
		JOIN package_catalog p ON p.id = r.package_id
		LEFT JOIN drivers d ON d.id = r.driver_id
		LEFT JOIN driver_profiles dp ON dp.vehicle_id = r.vehicle_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY CASE r.status WHEN 'pending' THEN 1 WHEN 'pushed' THEN 2 WHEN 'converted' THEN 3 ELSE 4 END, r.priority_score DESC, r.est_monthly_saving DESC`, args...)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer rows.Close()

	out := make([]gin.H, 0)
	for rows.Next() {
		var id, vid, pid int64
		var did *int64
		var plate, fname, fcolor, dname, dphone, pname, pcode, pcat, pcolor, price, reason, status, note, upd, tier, energy string
		var score, saving float64
		if err := rows.Scan(&id, &vid, &plate, &fname, &fcolor, &did, &dname, &dphone,
			&pid, &pname, &pcode, &pcat, &pcolor, &price,
			&score, &saving, &reason, &status, &note, &upd, &tier, &energy); err == nil {
			out = append(out, gin.H{
				"id": id, "vehicle_id": vid, "plate_no": plate, "fleet_name": fname, "fleet_color": fcolor,
				"driver_id": did, "driver_name": dname, "driver_phone": dphone,
				"package_id": pid, "package_name": pname, "package_code": pcode, "package_category": pcat,
				"package_color": pcolor, "price_label": price,
				"priority_score": score, "est_monthly_saving": saving,
				"reason": reason, "status": status, "note": note, "updated_at": upd,
				"value_tier": tier, "energy_type": energy,
			})
		}
	}
	c.JSON(http.StatusOK, out)
}

func (s *Server) UpdateRecommendationStatus(c *gin.Context) {
	id := paramInt64(c, "id")
	var body struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	now := time.Now().Format("2006-01-02 15:04:05")
	_, err := s.DB.Exec(`UPDATE package_recommendations SET status=?, note=?, updated_at=? WHERE id=?`,
		body.Status, body.Note, now, id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "updated_at": now})
}

func (s *Server) RecomputeMarketing(c *gin.Context) {
	start := time.Now()
	stats, err := marketing.RecomputeAll(s.DB)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":    true,
		"stats": stats,
		"ms":    time.Since(start).Milliseconds(),
	})
}
