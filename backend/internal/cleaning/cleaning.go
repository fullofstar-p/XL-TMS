package cleaning

import (
	"math"
	"sort"
	"strings"
	"time"

	"xl-tms/internal/geo"
	"xl-tms/internal/model"
)

const timeLayout = "2006-01-02 15:04:05"

type RawPoint struct {
	ID         int64
	VehicleID  int64
	DeviceTime string
	Time       time.Time
	RawLng     float64
	RawLat     float64
	Lng        float64
	Lat        float64
	Speed      float64
	Heading    float64
	Mileage    float64
	Address    string
	StatusText string
	AlarmText  string
	IsReupload int
}

type CleanPointResult struct {
	Raw          RawPoint
	IsKept       bool
	FilterReason string
}

type CleanStats struct {
	TotalRaw        int
	Kept            int
	Removed         int
	DedupRemoved    int
	CoordRemoved    int
	JumpRemoved     int
	DriftRemoved    int
	ReorderCount    int
	ReuploadCount   int
	RawDistanceKm   float64
	CleanDistanceKm float64
}

func DefaultParams() model.CleanParams {
	return model.CleanParams{
		DedupEnabled:      true,
		ReorderEnabled:    true,
		CoordFilter:       true,
		MaxJumpSpeedKmh:   135.0,
		DriftRadiusM:      25.0,
		DriftSpeedKmh:     2.0,
		SimplifyTolerance: 0,
		KeepReupload:      true,
	}
}

// Run cleans a single vehicle's raw trajectory points using the configured rule chain.
func Run(points []RawPoint, p model.CleanParams) ([]CleanPointResult, CleanStats) {
	stats := CleanStats{TotalRaw: len(points)}
	if len(points) == 0 {
		return nil, stats
	}

	// Copy and parse times if missing.
	work := make([]RawPoint, len(points))
	copy(work, points)
	for i := range work {
		if work[i].Time.IsZero() {
			if t, err := time.ParseInLocation(timeLayout, work[i].DeviceTime, time.Local); err == nil {
				work[i].Time = t
			}
		}
		if work[i].IsReupload == 1 {
			stats.ReuploadCount++
		}
		if i > 0 && work[i].Time.Before(work[i-1].Time) {
			stats.ReorderCount++
		}
		if i > 0 && geo.IsValidCoord(work[i].Lng, work[i].Lat) && geo.IsValidCoord(work[i-1].Lng, work[i-1].Lat) {
			d := geo.HaversineMeters(work[i-1].Lng, work[i-1].Lat, work[i].Lng, work[i].Lat)
			if d < 50000 { // ignore crazy teleport for baseline reporting
				stats.RawDistanceKm += d / 1000.0
			}
		}
	}

	if p.ReorderEnabled {
		sort.SliceStable(work, func(i, j int) bool {
			return work[i].Time.Before(work[j].Time)
		})
	}

	results := make([]CleanPointResult, len(work))
	var lastKept *RawPoint
	var lastKeptIdx = -1

	for i := range work {
		pt := work[i]
		res := CleanPointResult{Raw: pt, IsKept: true}

		// Rule 1: Coordinate validity (China bounds + non-zero)
		if p.CoordFilter && !geo.IsValidCoord(pt.Lng, pt.Lat) {
			res.IsKept = false
			res.FilterReason = "coord_invalid"
			stats.CoordRemoved++
			results[i] = res
			continue
		}

		// Rule 2: Reupload filter (optional)
		if !p.KeepReupload && pt.IsReupload == 1 {
			res.IsKept = false
			res.FilterReason = "reupload_filtered"
			stats.DedupRemoved++
			results[i] = res
			continue
		}

		if lastKept != nil {
			dt := pt.Time.Sub(lastKept.Time).Seconds()
			dist := geo.HaversineMeters(lastKept.Lng, lastKept.Lat, pt.Lng, pt.Lat)

			// Rule 3: Duplicate timestamp & nearly identical coord
			if p.DedupEnabled && dt <= 0 && dist < 3 {
				res.IsKept = false
				res.FilterReason = "duplicate"
				stats.DedupRemoved++
				results[i] = res
				continue
			}

			// Rule 4: Jump / GPS spike filter (implied speed > MaxJumpSpeedKmh)
			if p.MaxJumpSpeedKmh > 0 && dt > 0 && dist > 100 {
				impliedKmh := (dist / 1000.0) / (dt / 3600.0)
				if impliedKmh > p.MaxJumpSpeedKmh {
					res.IsKept = false
					res.FilterReason = "speed_jump"
					stats.JumpRemoved++
					results[i] = res
					continue
				}
			}

			// Rule 5: Stationary drift aggregation
			// Keep the anchor point and periodic heartbeat (every 10 min) or state change so timeline stays accurate.
			if p.DriftRadiusM > 0 && pt.Speed <= p.DriftSpeedKmh && lastKept.Speed <= p.DriftSpeedKmh && dist <= p.DriftRadiusM {
				sameState := pt.StatusText == lastKept.StatusText
				if dt < 600 && sameState && i != len(work)-1 {
					res.IsKept = false
					res.FilterReason = "stationary_drift"
					stats.DriftRemoved++
					results[i] = res
					continue
				}
			}
		}

		// Compute heading if missing and moving
		if lastKept != nil && pt.Speed > 3 && geo.HaversineMeters(lastKept.Lng, lastKept.Lat, pt.Lng, pt.Lat) > 5 {
			results[i].Raw.Heading = math.Round(geo.BearingDegrees(lastKept.Lng, lastKept.Lat, pt.Lng, pt.Lat)*10) / 10
		}

		results[i] = res
		lastKept = &results[i].Raw
		lastKeptIdx = i
		_ = lastKeptIdx
	}

	// Optional Rule 6: Douglas-Peucker simplification on kept points (while preserving moving/stop transitions)
	if p.SimplifyTolerance > 0 {
		var keptIndices []int
		for i := range results {
			if results[i].IsKept {
				keptIndices = append(keptIndices, i)
			}
		}
		if len(keptIndices) > 2 {
			keepMap := make([]bool, len(keptIndices))
			keepMap[0] = true
			keepMap[len(keptIndices)-1] = true
			douglasPeucker(results, keptIndices, 0, len(keptIndices)-1, p.SimplifyTolerance, keepMap)
			for k, idx := range keptIndices {
				if !keepMap[k] {
					results[idx].IsKept = false
					results[idx].FilterReason = "simplified"
					stats.DriftRemoved++
				}
			}
		}
	}

	// Compute final stats & clean distance.
	var prev *RawPoint
	for i := range results {
		if results[i].IsKept {
			stats.Kept++
			if prev != nil {
				d := geo.HaversineMeters(prev.Lng, prev.Lat, results[i].Raw.Lng, results[i].Raw.Lat)
				stats.CleanDistanceKm += d / 1000.0
			}
			prev = &results[i].Raw
		} else {
			stats.Removed++
		}
	}

	stats.RawDistanceKm = math.Round(stats.RawDistanceKm*100) / 100
	stats.CleanDistanceKm = math.Round(stats.CleanDistanceKm*100) / 100
	return results, stats
}

func douglasPeucker(results []CleanPointResult, idxs []int, start, end int, tolM float64, keep []bool) {
	if end <= start+1 {
		return
	}
	a := results[idxs[start]].Raw
	b := results[idxs[end]].Raw
	maxDist := -1.0
	maxIdx := -1
	for i := start + 1; i < end; i++ {
		c := results[idxs[i]].Raw
		d := pointLineDistanceMeters(c.Lng, c.Lat, a.Lng, a.Lat, b.Lng, b.Lat)
		if d > maxDist {
			maxDist = d
			maxIdx = i
		}
	}
	if maxDist > tolM && maxIdx != -1 {
		keep[maxIdx] = true
		douglasPeucker(results, idxs, start, maxIdx, tolM, keep)
		douglasPeucker(results, idxs, maxIdx, end, tolM, keep)
	}
}

func pointLineDistanceMeters(px, py, ax, ay, bx, by float64) float64 {
	// Local equirectangular projection around A.
	latScale := 111320.0
	lngScale := 111320.0 * math.Cos(ay*math.Pi/180.0)
	pxm := (px - ax) * lngScale
	pym := (py - ay) * latScale
	bxm := (bx - ax) * lngScale
	bym := (by - ay) * latScale
	lenSq := bxm*bxm + bym*bym
	if lenSq == 0 {
		return math.Hypot(pxm, pym)
	}
	t := math.Max(0, math.Min(1, (pxm*bxm+pym*bym)/lenSq))
	projX := t * bxm
	projY := t * bym
	return math.Hypot(pxm-projX, pym-projY)
}

// ExtractStops identifies continuous parking/dwell segments from kept points.
func ExtractStops(vehicleID int64, points []CleanPointResult, minDurationMin float64, radiusM float64) []model.StopEvent {
	var stops []model.StopEvent
	var startIdx = -1
	var anchorLng, anchorLat float64
	var lastIdx = -1
	var count int
	var accOff bool
	var bestAddr string

	flush := func() {
		if startIdx == -1 || lastIdx == -1 {
			return
		}
		st := points[startIdx].Raw.Time
		et := points[lastIdx].Raw.Time
		dur := et.Sub(st).Minutes()
		if dur >= minDurationMin {
			acc := 0
			if accOff {
				acc = 1
			}
			stops = append(stops, model.StopEvent{
				VehicleID:   vehicleID,
				StartTime:   st.Format(timeLayout),
				EndTime:     et.Format(timeLayout),
				DurationMin: math.Round(dur*10) / 10,
				Lng:         anchorLng,
				Lat:         anchorLat,
				Address:     bestAddr,
				PointCount:  count,
				AccOff:      acc,
			})
		}
		startIdx = -1
		lastIdx = -1
		count = 0
		accOff = false
		bestAddr = ""
	}

	for i := range points {
		if !points[i].IsKept {
			continue
		}
		pt := points[i].Raw
		if pt.Speed <= 2.0 {
			if startIdx == -1 {
				startIdx = i
				lastIdx = i
				anchorLng = pt.Lng
				anchorLat = pt.Lat
				count = 1
				bestAddr = pt.Address
				accOff = strings.Contains(pt.StatusText, "熄火")
			} else {
				d := geo.HaversineMeters(anchorLng, anchorLat, pt.Lng, pt.Lat)
				if d <= radiusM {
					lastIdx = i
					count++
					if bestAddr == "" && pt.Address != "" {
						bestAddr = pt.Address
					}
					if strings.Contains(pt.StatusText, "熄火") {
						accOff = true
					}
				} else {
					flush()
					startIdx = i
					lastIdx = i
					anchorLng = pt.Lng
					anchorLat = pt.Lat
					count = 1
					bestAddr = pt.Address
					accOff = strings.Contains(pt.StatusText, "熄火")
				}
			}
		} else {
			flush()
		}
	}
	flush()
	return stops
}
