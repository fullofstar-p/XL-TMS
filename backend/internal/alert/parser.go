package alert

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"xl-tms/internal/cleaning"
	"xl-tms/internal/model"
)

var parkDurationRe = regexp.MustCompile(`停车超时\((?:(\d+)天)?(?:(\d+)时)?(?:(\d+)分)?\)`)

const timeLayout = "2006-01-02 15:04:05"

// ExtractAlerts scans a vehicle's raw trajectory points and generates deduplicated driver alerts.
func ExtractAlerts(vehicleID int64, driverID *int64, points []cleaning.RawPoint, fleetName string) []model.Alert {
	var alerts []model.Alert
	if len(points) == 0 {
		return alerts
	}

	speedLimit := 90.0
	if strings.Contains(fleetName, "大件") || strings.Contains(fleetName, "半挂") {
		speedLimit = 80.0
	} else if strings.Contains(fleetName, "新能源") {
		speedLimit = 85.0
	}

	var lastOverspeed, lastParking, lastReupload, lastAlarm, lastIdle time.Time
	var driveStart time.Time
	var lastDrivePt cleaning.RawPoint
	var lastFatigue time.Time

	for i := range points {
		pt := points[i]
		t := pt.Time
		if t.IsZero() {
			continue
		}

		// 1. Raw device alarm column (highest fidelity)
		if strings.TrimSpace(pt.AlarmText) != "" {
			if lastAlarm.IsZero() || t.Sub(lastAlarm) >= 15*time.Minute {
				sev := "warning"
				if strings.Contains(pt.AlarmText, "超速") || strings.Contains(pt.AlarmText, "紧急") || strings.Contains(pt.AlarmText, "碰撞") || strings.Contains(pt.AlarmText, "疲劳") {
					sev = "critical"
				}
				alerts = append(alerts, model.Alert{
					VehicleID:  vehicleID,
					DriverID:   driverID,
					Category:   "device_alarm",
					Severity:   sev,
					Title:      "终端原生告警",
					Content:    strings.TrimSpace(pt.AlarmText),
					Source:     "device",
					OccurredAt: t.Format(timeLayout),
					Lng:        pt.Lng,
					Lat:        pt.Lat,
					Address:    pt.Address,
					Speed:      pt.Speed,
					Status:     "pending",
				})
				lastAlarm = t
			}
		}

		// 2. Overspeed rule
		if pt.Speed > speedLimit {
			if lastOverspeed.IsZero() || t.Sub(lastOverspeed) >= 20*time.Minute {
				sev := "warning"
				if pt.Speed > speedLimit+15 {
					sev = "critical"
				}
				alerts = append(alerts, model.Alert{
					VehicleID:  vehicleID,
					DriverID:   driverID,
					Category:   "overspeed",
					Severity:   sev,
					Title:      fmt.Sprintf("超速行驶 (%.1f km/h)", pt.Speed),
					Content:    fmt.Sprintf("当前车速 %.1f km/h，超过%s限速阈值 %.0f km/h", pt.Speed, fleetName, speedLimit),
					Source:     "rule",
					OccurredAt: t.Format(timeLayout),
					Lng:        pt.Lng,
					Lat:        pt.Lat,
					Address:    pt.Address,
					Speed:      pt.Speed,
					Status:     "pending",
				})
				lastOverspeed = t
			}
		}

		// 3. Excessive parking timeout parsed from status text (only emit once per 12h per vehicle)
		if m := parkDurationRe.FindStringSubmatch(pt.StatusText); len(m) == 4 {
			days, _ := strconv.Atoi(m[1])
			hours, _ := strconv.Atoi(m[2])
			mins, _ := strconv.Atoi(m[3])
			totalHours := float64(days)*24 + float64(hours) + float64(mins)/60.0
			if totalHours >= 4.0 && (lastParking.IsZero() || t.Sub(lastParking) >= 12*time.Hour) {
				sev := "info"
				if totalHours >= 48 {
					sev = "warning"
				}
				alerts = append(alerts, model.Alert{
					VehicleID:  vehicleID,
					DriverID:   driverID,
					Category:   "parking_timeout",
					Severity:   sev,
					Title:      fmt.Sprintf("停车超时 (%d天%d时)", days, hours),
					Content:    fmt.Sprintf("车辆在当前位置持续停放约 %.1f 小时，状态：%s", totalHours, compactStatus(pt.StatusText)),
					Source:     "status",
					OccurredAt: t.Format(timeLayout),
					Lng:        pt.Lng,
					Lat:        pt.Lat,
					Address:    pt.Address,
					Speed:      pt.Speed,
					Status:     "pending",
				})
				lastParking = t
			}
		}

		// 4. ACC-on idle alert (speed == 0 while ACC点火)
		if pt.Speed == 0 && strings.Contains(pt.StatusText, "ACC点火") && strings.Contains(pt.StatusText, "停车超时") {
			if lastIdle.IsZero() || t.Sub(lastIdle) >= 6*time.Hour {
				alerts = append(alerts, model.Alert{
					VehicleID:  vehicleID,
					DriverID:   driverID,
					Category:   "idle_acc_on",
					Severity:   "warning",
					Title:      "怠速未熄火提醒",
					Content:    "车辆速度为 0 且 ACC 处于点火状态，建议关注能耗与安全",
					Source:     "status",
					OccurredAt: t.Format(timeLayout),
					Lng:        pt.Lng,
					Lat:        pt.Lat,
					Address:    pt.Address,
					Speed:      0,
					Status:     "pending",
				})
				lastIdle = t
			}
		}

		// 5. Reupload / signal recovery
		if pt.IsReupload == 1 && (lastReupload.IsZero() || t.Sub(lastReupload) >= 6*time.Hour) {
			alerts = append(alerts, model.Alert{
				VehicleID:  vehicleID,
				DriverID:   driverID,
				Category:   "signal_reupload",
				Severity:   "info",
				Title:      "盲区补传定位",
				Content:    "检测到终端信号恢复后的补传轨迹点，已自动标记供轨迹清洗核验",
				Source:     "status",
				OccurredAt: t.Format(timeLayout),
				Lng:        pt.Lng,
				Lat:        pt.Lat,
				Address:    pt.Address,
				Speed:      pt.Speed,
				Status:     "pending",
			})
			lastReupload = t
		}

		// 6. Continuous driving >= 3.5h (fatigue warning)
		if pt.Speed > 5 {
			if driveStart.IsZero() || t.Sub(lastDrivePt.Time) > 20*time.Minute {
				driveStart = t
			} else if t.Sub(driveStart) >= 3*time.Hour+30*time.Minute && (lastFatigue.IsZero() || t.Sub(lastFatigue) >= 4*time.Hour) {
				hrs := t.Sub(driveStart).Hours()
				alerts = append(alerts, model.Alert{
					VehicleID:  vehicleID,
					DriverID:   driverID,
					Category:   "fatigue",
					Severity:   "critical",
					Title:      fmt.Sprintf("疑似疲劳驾驶 (连续%.1fh)", hrs),
					Content:    fmt.Sprintf("车辆已连续行驶 %.1f 小时无明显休整（自 %s 起）", hrs, driveStart.Format("01-02 15:04")),
					Source:     "rule",
					OccurredAt: t.Format(timeLayout),
					Lng:        pt.Lng,
					Lat:        pt.Lat,
					Address:    pt.Address,
					Speed:      pt.Speed,
					Status:     "pending",
				})
				lastFatigue = t
			}
			lastDrivePt = pt
		} else if !driveStart.IsZero() && !lastDrivePt.Time.IsZero() && t.Sub(lastDrivePt.Time) >= 20*time.Minute {
			driveStart = time.Time{}
		}
	}

	return alerts
}

func compactStatus(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 96 {
		return s[:96]
	}
	return s
}
