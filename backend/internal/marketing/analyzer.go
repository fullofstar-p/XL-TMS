package marketing

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"
)

type PackageDef struct {
	Code       string
	Name       string
	Category   string
	Energy     string // fuel, electric, all
	PriceLabel string
	Discount   string
	Highlights string
	Color      string
}

var defaultPackages = []PackageDef{
	{
		Code:       "PKG-FUEL-PRO",
		Name:       "干线柴油尊享加油卡",
		Category:   "fuel",
		Energy:     "fuel",
		PriceLabel: "预充 ¥5,000 起",
		Discount:   "中石化/中石油挂牌直降 ¥0.35~0.50/L",
		Highlights: "全国干线油站通用 · 阶梯返现 · 月度对账开票",
		Color:      "#dc2626",
	},
	{
		Code:       "PKG-EV-CHARGE",
		Name:       "新能源谷电畅充卡",
		Category:   "charging",
		Energy:     "electric",
		PriceLabel: "¥199/月 会员价",
		Discount:   "夜间谷电服务费 6.5 折 · 享充电排队优先",
		Highlights: "覆盖特来电/星星充电 · 直流快充 · 电池健康月报",
		Color:      "#10b981",
	},
	{
		Code:       "PKG-ETC-LONG",
		Name:       "跨省干线 ETC 折扣包",
		Category:   "etc",
		Energy:     "fuel",
		PriceLabel: "¥99/季 权益包",
		Discount:   "高速通行费 9.5 折 + 异常账单智能申诉",
		Highlights: "先通后付周结账期 · 电子发票自动归集",
		Color:      "#2563eb",
	},
	{
		Code:       "PKG-REST-CARE",
		Name:       "服务区安眠与护航包",
		Category:   "care",
		Energy:     "all",
		PriceLabel: "¥89/月",
		Discount:   "全国 1,200+ 服务区免费淋浴/热水/快餐券",
		Highlights: "夜间疲劳驾驶提醒 · 司机意外险赠送",
		Color:      "#f59e0b",
	},
	{
		Code:       "PKG-MAINT-HVY",
		Name:       "重卡/大件保养轮胎年卡",
		Category:   "maintenance",
		Energy:     "fuel",
		PriceLabel: "¥2,680/年",
		Discount:   "含 2 次全车保养 + 制动检查 + 轮胎换位补贴",
		Highlights: "24h 干线道路救援 · 异地维修直赔",
		Color:      "#7c3aed",
	},
	{
		Code:       "PKG-INS-SAFE",
		Name:       "UBI 安全驾驶车险优惠",
		Category:   "insurance",
		Energy:     "all",
		PriceLabel: "保费最高省 12%",
		Discount:   "基于安全评分享续保折扣 + 货物险附加",
		Highlights: "零严重违章返券 · 理赔绿色通道",
		Color:      "#0891b2",
	},
	{
		Code:       "PKG-CITY-PLUS",
		Name:       "城配省心养车洗护包",
		Category:   "city",
		Energy:     "all",
		PriceLabel: "¥129/月",
		Discount:   "月度精洗 2 次 + 违章提醒代办 + 城区快修 85 折",
		Highlights: "适配新能源与厢式城配 · 夜间驻点上门检测",
		Color:      "#ec4899",
	},
	{
		Code:       "PKG-FUEL-SAVE",
		Name:       "节油诊断与怠速优化包",
		Category:   "eco",
		Energy:     "fuel",
		PriceLabel: "¥49/月",
		Discount:   "怠速超时预警 + 驾驶习惯周报（预计省油 4%）",
		Highlights: "针对高频原地 ACC 点火车型定制",
		Color:      "#ea580c",
	},
}

var cityRe = regexp.MustCompile(`([^\s]{2,6}?市)`)

// EnsureCatalog inserts default packages if they do not exist yet.
func EnsureCatalog(db *sql.DB) error {
	for _, p := range defaultPackages {
		_, err := db.Exec(`
			INSERT OR IGNORE INTO package_catalog
			(code, name, category, energy_scope, price_label, discount_desc, benefit_highlights, color, status)
			VALUES (?,?,?,?,?,?,?,?,'active')`,
			p.Code, p.Name, p.Category, p.Energy, p.PriceLabel, p.Discount, p.Highlights, p.Color,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// EnsureProfiles runs initial profiling once if driver_profiles is empty and vehicles exist.
func EnsureProfiles(db *sql.DB) error {
	if err := EnsureCatalog(db); err != nil {
		return err
	}
	var pCnt, vCnt int
	_ = db.QueryRow(`SELECT COUNT(*) FROM driver_profiles`).Scan(&pCnt)
	if pCnt > 0 {
		return nil
	}
	_ = db.QueryRow(`SELECT COUNT(*) FROM vehicles`).Scan(&vCnt)
	if vCnt == 0 {
		return nil
	}
	_, err := RecomputeAll(db)
	return err
}

// RecomputeAll analyzes real vehicle trajectories, stop events, and alerts to refresh driver_profiles and package_recommendations.
func RecomputeAll(db *sql.DB) (map[string]int, error) {
	if err := EnsureCatalog(db); err != nil {
		return nil, err
	}

	// Load package code -> id map
	pkgIDs := map[string]int64{}
	pRows, err := db.Query(`SELECT id, code FROM package_catalog WHERE status='active'`)
	if err != nil {
		return nil, err
	}
	for pRows.Next() {
		var id int64
		var code string
		if err := pRows.Scan(&id, &code); err == nil {
			pkgIDs[code] = id
		}
	}
	pRows.Close()

	// Preserve existing outreach statuses keyed by (vehicle_id, package_id)
	type existingRec struct {
		status string
		note   string
	}
	existing := map[string]existingRec{}
	eRows, _ := db.Query(`SELECT vehicle_id, package_id, status, note FROM package_recommendations`)
	if eRows != nil {
		for eRows.Next() {
			var vid, pid int64
			var st, nt string
			if err := eRows.Scan(&vid, &pid, &st, &nt); err == nil {
				existing[fmt.Sprintf("%d:%d", vid, pid)] = existingRec{status: st, note: nt}
			}
		}
		eRows.Close()
	}

	// 1. Pre-aggregate moving & night moving points from track_points_raw (one fast single pass!)
	type trackAgg struct {
		movingPts int
		nightPts  int
		idlePts   int
	}
	trackMap := map[int64]*trackAgg{}
	tRows, err := db.Query(`
		SELECT vehicle_id,
			COALESCE(SUM(CASE WHEN speed > 2 THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN speed > 2 AND (CAST(strftime('%H', device_time) AS INTEGER) >= 22 OR CAST(strftime('%H', device_time) AS INTEGER) < 6) THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN speed = 0 AND status_text LIKE '%ACC点火%' THEN 1 ELSE 0 END), 0)
		FROM track_points_raw
		GROUP BY vehicle_id`)
	if err == nil {
		for tRows.Next() {
			var vid int64
			var a trackAgg
			if err := tRows.Scan(&vid, &a.movingPts, &a.nightPts, &a.idlePts); err == nil {
				trackMap[vid] = &a
			}
		}
		tRows.Close()
	}

	// 2. Active days from daily_vehicle_stats
	activeDaysMap := map[int64]int{}
	dRows, err := db.Query(`
		SELECT vehicle_id, COUNT(DISTINCT stat_date)
		FROM daily_vehicle_stats
		WHERE moving_points > 0 OR distance_km > 1
		GROUP BY vehicle_id`)
	if err == nil {
		for dRows.Next() {
			var vid int64
			var days int
			if err := dRows.Scan(&vid, &days); err == nil {
				activeDaysMap[vid] = days
			}
		}
		dRows.Close()
	}

	// 3. Alert counts by vehicle & category
	type alertAgg struct {
		total     int
		overspeed int
		fatigue   int
		parking   int
		idle      int
	}
	alertMap := map[int64]*alertAgg{}
	aRows, err := db.Query(`
		SELECT vehicle_id, category, COUNT(*)
		FROM alerts
		GROUP BY vehicle_id, category`)
	if err == nil {
		for aRows.Next() {
			var vid int64
			var cat string
			var cnt int
			if err := aRows.Scan(&vid, &cat, &cnt); err != nil {
				continue
			}
			aa := alertMap[vid]
			if aa == nil {
				aa = &alertAgg{}
				alertMap[vid] = aa
			}
			aa.total += cnt
			switch cat {
			case "overspeed":
				aa.overspeed += cnt
			case "fatigue":
				aa.fatigue += cnt
			case "parking_timeout":
				aa.parking += cnt
			case "idle_acc_on":
				aa.idle += cnt
			}
		}
		aRows.Close()
	}

	// 4. Top cities per vehicle from stop_events
	cityFreqMap := map[int64]map[string]int{}
	sRows, err := db.Query(`SELECT vehicle_id, address FROM stop_events WHERE address != ''`)
	if err == nil {
		for sRows.Next() {
			var vid int64
			var addr string
			if err := sRows.Scan(&vid, &addr); err != nil {
				continue
			}
			city := extractCity(addr)
			if city == "" {
				continue
			}
			if cityFreqMap[vid] == nil {
				cityFreqMap[vid] = map[string]int{}
			}
			cityFreqMap[vid][city]++
		}
		sRows.Close()
	}

	// 5. Load vehicles + fleets + drivers
	type vInfo struct {
		id         int64
		driverID   *int64
		fleetID    int64
		fleetName  string
		plateNo    string
		periodKm   float64
		totalKm    float64
		safety     float64
		avgMoving  float64
	}
	vRows, err := db.Query(`
		SELECT v.id, v.driver_id, v.fleet_id, f.name, v.plate_no,
			v.period_mileage_km, v.total_mileage_km, COALESCE(d.safety_score, 95), v.avg_moving_speed
		FROM vehicles v
		JOIN fleets f ON f.id = v.fleet_id
		LEFT JOIN drivers d ON d.id = v.driver_id`)
	if err != nil {
		return nil, err
	}
	var vehicles []vInfo
	for vRows.Next() {
		var v vInfo
		if err := vRows.Scan(&v.id, &v.driverID, &v.fleetID, &v.fleetName, &v.plateNo,
			&v.periodKm, &v.totalKm, &v.safety, &v.avgMoving); err == nil {
			vehicles = append(vehicles, v)
		}
	}
	vRows.Close()

	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	_, _ = tx.Exec(`DELETE FROM driver_profiles`)
	_, _ = tx.Exec(`DELETE FROM package_recommendations`)

	profStmt, err := tx.Prepare(`
		INSERT INTO driver_profiles (
			vehicle_id, driver_id, fleet_id, energy_type,
			period_mileage_km, avg_daily_km, est_monthly_km, active_days,
			moving_points, night_moving_points, night_ratio_pct, idle_hours,
			overspeed_count, fatigue_count, parking_timeout_count, total_alerts,
			safety_score, top_cities, est_monthly_energy_cost,
			value_tier, value_score, tags_json
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	defer profStmt.Close()

	recStmt, err := tx.Prepare(`
		INSERT INTO package_recommendations
		(vehicle_id, driver_id, package_id, priority_score, est_monthly_saving, reason, status, note)
		VALUES (?,?,?,?,?,?,?,?)`)
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	defer recStmt.Close()

	profileCount := 0
	recCount := 0

	for _, v := range vehicles {
		energy := "fuel"
		if strings.Contains(v.fleetName, "新能源") {
			energy = "electric"
		}
		isHeavy := strings.Contains(v.fleetName, "半挂") || strings.Contains(v.fleetName, "大件")
		isCity := strings.Contains(v.fleetName, "厢式")

		ta := trackMap[v.id]
		if ta == nil {
			ta = &trackAgg{}
		}
		aa := alertMap[v.id]
		if aa == nil {
			aa = &alertAgg{}
		}
		days := activeDaysMap[v.id]
		if days == 0 && v.periodKm > 10 {
			days = 1
		}

		// Estimate daily & monthly mileage (from 7-day sample window)
		avgDaily := math.Round((v.periodKm/7.0)*10) / 10
		estMonthly := math.Round((v.periodKm/7.0*30.0)*10) / 10

		nightRatio := 0.0
		if ta.movingPts > 0 {
			nightRatio = math.Round((float64(ta.nightPts)/float64(ta.movingPts))*1000) / 10
		}
		// Approximate idle hours (avg reporting interval ~1-3 min when ACC on; cap sensibly)
		idleHrs := math.Round(math.Min(42, float64(ta.idlePts)*0.02)*10) / 10

		// Estimated monthly energy cost (CNY)
		costPerKm := 1.0
		if energy == "electric" {
			costPerKm = 0.48
		} else if isHeavy {
			costPerKm = 2.75
		}
		estEnergyCost := math.Round(estMonthly * costPerKm)

		topCitiesList := topCities(cityFreqMap[v.id], 3)
		topCitiesStr := strings.Join(topCitiesList, "、")

		// Build persona tags
		var tags []string
		if energy == "electric" {
			tags = append(tags, "纯电车型")
		} else if isHeavy {
			tags = append(tags, "重型燃油")
		} else {
			tags = append(tags, "城配燃油")
		}
		if estMonthly >= 6000 {
			tags = append(tags, "超高里程")
		} else if estMonthly >= 2500 {
			tags = append(tags, "高频活跃")
		} else if estMonthly < 300 {
			tags = append(tags, "低频待唤醒")
		}
		if len(topCitiesList) >= 2 && !(len(topCitiesList) == 1 && topCitiesList[0] == "北京市") {
			tags = append(tags, "跨省干线")
		} else if isCity {
			tags = append(tags, "同城配送")
		}
		if nightRatio >= 22 {
			tags = append(tags, "夜驶偏好")
		}
		if aa.fatigue > 0 {
			tags = append(tags, "易疲劳关注")
		}
		if idleHrs >= 3.0 || aa.idle >= 3 {
			tags = append(tags, "怠速偏高")
		}
		if v.safety >= 92 && aa.overspeed == 0 {
			tags = append(tags, "安全标兵")
		} else if aa.overspeed >= 3 {
			tags = append(tags, "超速偏多")
		}
		tagsBytes, _ := json.Marshal(tags)

		// Compute commercial value score (0-100) and tier (S/A/B/C)
		valScore := math.Min(55, estMonthly/160.0) +
			math.Min(20, float64(days)*3.0) +
			math.Min(15, estEnergyCost/1800.0) +
			math.Min(10, v.safety*0.1)
		valScore = math.Round(valScore*10) / 10
		tier := "C"
		if valScore >= 72 || estMonthly >= 6000 {
			tier = "S"
		} else if valScore >= 46 || estMonthly >= 2200 {
			tier = "A"
		} else if valScore >= 24 || estMonthly >= 500 {
			tier = "B"
		}

		if _, err := profStmt.Exec(
			v.id, v.driverID, v.fleetID, energy,
			v.periodKm, avgDaily, estMonthly, days,
			ta.movingPts, ta.nightPts, nightRatio, idleHrs,
			aa.overspeed, aa.fatigue, aa.parking, aa.total,
			v.safety, topCitiesStr, estEnergyCost,
			tier, valScore, string(tagsBytes),
		); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
		profileCount++

		// Helper to emit a recommendation while preserving status
		emitRec := func(code string, score float64, saving float64, reason string) {
			pid, ok := pkgIDs[code]
			if !ok {
				return
			}
			key := fmt.Sprintf("%d:%d", v.id, pid)
			st := "pending"
			note := ""
			if prev, found := existing[key]; found {
				st = prev.status
				note = prev.note
			}
			if _, err := recStmt.Exec(v.id, v.driverID, pid, math.Round(score*10)/10, math.Round(saving), reason, st, note); err == nil {
				recCount++
			}
		}

		// Recommendation rules strictly aligned with energy type & real metrics
		if energy == "fuel" && estMonthly >= 800 {
			saving := math.Max(180, estEnergyCost*0.055)
			reason := fmt.Sprintf("本周实跑 %.1f km（折合月均约 %.0f km），预估月燃油费 ¥%.0f，办卡享直降返现约省 ¥%.0f/月", v.periodKm, estMonthly, estEnergyCost, saving)
			emitRec("PKG-FUEL-PRO", 95+math.Min(5, estMonthly/2000), saving, reason)
		}

		if energy == "electric" && estMonthly >= 300 {
			saving := math.Max(90, estEnergyCost*0.18)
			reason := fmt.Sprintf("纯电厢式车，本周实跑 %.1f km（月均约 %.0f km，夜驶比 %.1f%%），谷电快充预计月省 ¥%.0f", v.periodKm, estMonthly, nightRatio, saving)
			emitRec("PKG-EV-CHARGE", 92+math.Min(8, estMonthly/1000), saving, reason)
		}

		if energy == "fuel" && isHeavy && estMonthly >= 1800 {
			saving := estMonthly * 0.09
			reason := fmt.Sprintf("重型/大件干线主力（常经 %s），月均约 %.0f km，ETC 通行折扣预计月省 ¥%.0f", fallbackStr(topCitiesStr, "跨省高速"), estMonthly, saving)
			emitRec("PKG-ETC-LONG", 86, saving, reason)
		}

		if nightRatio >= 18 || aa.fatigue > 0 {
			saving := 160 + float64(aa.fatigue)*45
			reason := fmt.Sprintf("夜间行驶占比 %.1f%%，周期内触发疑似疲劳告警 %d 次，建议配置服务区休整与意外保障包", nightRatio, aa.fatigue)
			emitRec("PKG-REST-CARE", 82+math.Min(15, nightRatio*0.3+float64(aa.fatigue)*4), saving, reason)
		}

		if energy == "fuel" && (isHeavy || v.totalKm >= 40000) && estMonthly >= 1000 {
			saving := 280.0
			reason := fmt.Sprintf("当前总里程表 %.0f km 且处于高频干线强度，年度保养与救援包可显著降低异地抛锚停运损失", v.totalKm)
			emitRec("PKG-MAINT-HVY", 74, saving, reason)
		}

		if energy == "fuel" && (idleHrs >= 2.5 || aa.idle >= 2) {
			saving := math.Max(120, idleHrs*38)
			reason := fmt.Sprintf("检测到怠速未熄火约 %.1f 小时（提醒 %d 次），建议启用节油诊断优化油耗", idleHrs, aa.idle)
			emitRec("PKG-FUEL-SAVE", 76, saving, reason)
		}

		if v.safety >= 90 && estMonthly >= 600 {
			saving := 220.0
			reason := fmt.Sprintf("司机安全评分高达 %.1f 分（超速 %d 次），符合 UBI 安全驾驶续保优惠条件", v.safety, aa.overspeed)
			emitRec("PKG-INS-SAFE", 68+v.safety*0.1, saving, reason)
		}

		if isCity {
			saving := 150.0
			reason := fmt.Sprintf("城配厢式车型（常驻 %s），适合打包月度精洗、违章提醒与城区快修权益", fallbackStr(topCitiesStr, "北京市"))
			emitRec("PKG-CITY-PLUS", 70, saving, reason)
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]int{"profiles": profileCount, "recommendations": recCount}, nil
}

func extractCity(addr string) string {
	if m := cityRe.FindString(addr); m != "" {
		return m
	}
	parts := strings.Fields(addr)
	if len(parts) > 0 {
		return parts[0]
	}
	return ""
}

func topCities(m map[string]int, limit int) []string {
	type kv struct {
		k string
		v int
	}
	var list []kv
	for k, v := range m {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].v > list[j].v })
	var out []string
	for i := 0; i < len(list) && i < limit; i++ {
		out = append(out, list[i].k)
	}
	return out
}

func fallbackStr(s, fb string) string {
	if strings.TrimSpace(s) == "" {
		return fb
	}
	return s
}
