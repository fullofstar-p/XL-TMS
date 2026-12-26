<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts'
import { Play, Pause, RotateCcw, MapPin, AlertTriangle, Clock, Navigation } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { loadAMap, AMAP_DEFAULT_CENTER, speedColor } from '@/utils/amap'
import { ALERT_CAT_META, fmtDuration, fmtNum, shortTime } from '@/utils/format'

const app = useAppStore()

const mapEl = ref<HTMLDivElement | null>(null)
const chartEl = ref<HTMLDivElement | null>(null)
let map: any = null
let AMapRef: any = null
let chart: echarts.ECharts | null = null
let overlays: any[] = []
let truckMarker: any = null
let playTimer: any = null

const vehicleId = ref<number>(0)
const mode = ref<'clean' | 'raw'>('clean')
const dayFilter = ref<string>('all')
const loading = ref(false)
const followCamera = ref(false)

const trackPoints = ref<any[]>([])
const stops = ref<any[]>([])
const alerts = ref<any[]>([])
const summary = ref<any>({ distance_km: 0, max_speed: 0, avg_speed: 0, stop_count: 0, alert_count: 0 })
const totalCount = ref(0)

const playing = ref(false)
const playIndex = ref(0)
const playSpeed = ref(5) // points per tick
const activeTab = ref<'stops' | 'alerts'>('stops')

const days = ['2026-01-01', '2026-01-02', '2026-01-03', '2026-01-04', '2026-01-05', '2026-01-06', '2026-01-07']

const currentPoint = computed(() => trackPoints.value[playIndex.value] || null)
const selectedVehicle = computed(() => app.vehicles.find((v: any) => v.id === vehicleId.value) || null)

const vehicleOptions = computed(() => {
  const list = app.globalFleetId
    ? app.vehicles.filter((v: any) => v.fleet_id === app.globalFleetId)
    : app.vehicles
  return [...list].sort((a: any, b: any) => b.period_mileage_km - a.period_mileage_km)
})

async function loadTrajectory() {
  if (!vehicleId.value) return
  stopPlay()
  loading.value = true
  try {
    const params: any = { mode: mode.value, max_points: 3500 }
    if (dayFilter.value !== 'all') {
      params.start = `${dayFilter.value} 00:00:00`
      params.end = `${dayFilter.value} 23:59:59`
    }
    const res = await api.getVehicleTrajectory(vehicleId.value, params)
    trackPoints.value = res.points || []
    stops.value = res.stops || []
    alerts.value = res.alerts || []
    summary.value = res.summary || summary.value
    totalCount.value = res.total_count || 0
    playIndex.value = 0
    renderMap()
    renderChart()
  } finally {
    loading.value = false
  }
}

function clearOverlays() {
  if (map && overlays.length) {
    map.remove(overlays)
  }
  overlays = []
  if (map && truckMarker) {
    map.remove(truckMarker)
    truckMarker = null
  }
}

function renderMap() {
  if (!map || !AMapRef) return
  clearOverlays()
  const pts = trackPoints.value
  if (!pts.length) return

  // Segment polylines by speed color band
  let segCoords: [number, number][] = [[pts[0].lng, pts[0].lat]]
  let segColor = speedColor(pts[0].speed)

  const flushSeg = () => {
    if (segCoords.length >= 2) {
      const poly = new AMapRef.Polyline({
        path: segCoords,
        strokeColor: segColor,
        strokeWeight: 5,
        strokeOpacity: 0.9,
        lineJoin: 'round',
        lineCap: 'round',
        zIndex: 40,
      })
      overlays.push(poly)
    }
  }

  for (let i = 1; i < pts.length; i++) {
    const c = speedColor(pts[i].speed)
    const coord: [number, number] = [pts[i].lng, pts[i].lat]
    if (c === segColor) {
      segCoords.push(coord)
    } else {
      segCoords.push(coord)
      flushSeg()
      segColor = c
      segCoords = [coord]
    }
  }
  flushSeg()

  // Start & end markers
  const startPt = pts[0]
  const endPt = pts[pts.length - 1]
  overlays.push(
    new AMapRef.Marker({
      position: [startPt.lng, startPt.lat],
      content: `<div style="width:26px;height:26px;border-radius:999px;background:#10b981;color:#fff;font-size:12px;font-weight:800;display:flex;align-items:center;justify-content:center;border:2px solid #fff;box-shadow:0 3px 10px rgba(0,0,0,0.22);">起</div>`,
      anchor: 'center',
      zIndex: 120,
    }),
    new AMapRef.Marker({
      position: [endPt.lng, endPt.lat],
      content: `<div style="width:26px;height:26px;border-radius:999px;background:#dc2626;color:#fff;font-size:12px;font-weight:800;display:flex;align-items:center;justify-content:center;border:2px solid #fff;box-shadow:0 3px 10px rgba(0,0,0,0.22);">终</div>`,
      anchor: 'center',
      zIndex: 120,
    })
  )

  // Stop markers
  stops.value.forEach((s, idx) => {
    const mk = new AMapRef.Marker({
      position: [s.lng, s.lat],
      content: `<div style="padding:2px 6px;border-radius:999px;background:#0f172a;color:#fff;font-size:10.5px;font-weight:700;border:1.5px solid #fff;box-shadow:0 2px 8px rgba(0,0,0,0.22);cursor:pointer;">停${idx + 1}</div>`,
      anchor: 'center',
      zIndex: 100,
    })
    mk.on('click', () => {
      const iw = new AMapRef.InfoWindow({
        content: `<div style="padding:4px 2px;font-size:12px;line-height:1.6;">
          <div style="font-weight:700;color:#0f172a;">停留点 #${idx + 1} ${s.station_name ? `(${s.station_name})` : ''}</div>
          <div>时长：<b>${fmtDuration(s.duration_min)}</b></div>
          <div>时段：${shortTime(s.start_time)} ~ ${shortTime(s.end_time)}</div>
          <div style="color:#64748b;max-width:240px;">${s.address}</div>
        </div>`,
      })
      iw.open(map, [s.lng, s.lat])
    })
    overlays.push(mk)
  })

  // Alert markers (show up to 30 key ones)
  alerts.value.slice(0, 30).forEach(al => {
    if (!al.lng || !al.lat) return
    const mk = new AMapRef.Marker({
      position: [al.lng, al.lat],
      content: `<div style="width:14px;height:14px;border-radius:999px;background:${al.severity === 'critical' ? '#dc2626' : '#f59e0b'};border:2px solid #fff;box-shadow:0 2px 6px rgba(0,0,0,0.25);cursor:pointer;"></div>`,
      anchor: 'center',
      zIndex: 110,
    })
    mk.on('click', () => {
      const iw = new AMapRef.InfoWindow({
        content: `<div style="padding:4px 2px;font-size:12px;line-height:1.6;">
          <div style="font-weight:700;color:#dc2626;">${al.title}</div>
          <div>时间：${al.occurred_at}</div>
          <div>速度：${al.speed} km/h</div>
          <div style="color:#64748b;max-width:240px;">${al.content}</div>
        </div>`,
      })
      iw.open(map, [al.lng, al.lat])
    })
    overlays.push(mk)
  })

  map.add(overlays)

  // Moving truck marker
  truckMarker = new AMapRef.Marker({
    position: [startPt.lng, startPt.lat],
    content: `<div style="width:32px;height:32px;border-radius:999px;background:#fff;border:2.5px solid #dc2626;display:flex;align-items:center;justify-content:center;box-shadow:0 4px 12px rgba(220,38,38,0.35);transform:rotate(${startPt.heading || 0}deg);">
      <div style="width:0;height:0;border-left:5px solid transparent;border-right:5px solid transparent;border-bottom:12px solid #dc2626;margin-top:-2px;"></div>
    </div>`,
    anchor: 'center',
    zIndex: 250,
  })
  map.add(truckMarker)

  map.setFitView(overlays, false, [60, 60, 60, 60], 14)

  // If navigated from an alert, focus on it
  if (app.focusAlertCoords && app.focusAlertCoords.vehicle_id === vehicleId.value) {
    const { lng, lat } = app.focusAlertCoords
    map.setZoomAndCenter(15, [lng, lat])
    app.focusAlertCoords = null
  }
}

function updateTruckPos(idx: number) {
  const pt = trackPoints.value[idx]
  if (!pt || !truckMarker) return
  truckMarker.setPosition([pt.lng, pt.lat])
  truckMarker.setContent(
    `<div style="width:32px;height:32px;border-radius:999px;background:#fff;border:2.5px solid #dc2626;display:flex;align-items:center;justify-content:center;box-shadow:0 4px 12px rgba(220,38,38,0.35);transform:rotate(${pt.heading || 0}deg);">
      <div style="width:0;height:0;border-left:5px solid transparent;border-right:5px solid transparent;border-bottom:12px solid #dc2626;margin-top:-2px;"></div>
    </div>`
  )
  if (followCamera.value && map) {
    map.panTo([pt.lng, pt.lat])
  }
}

function renderChart() {
  if (!chartEl.value) return
  if (!chart) {
    chart = echarts.init(chartEl.value)
    chart.on('click', (params: any) => {
      if (typeof params.dataIndex === 'number') {
        playIndex.value = params.dataIndex
        updateTruckPos(playIndex.value)
      }
    })
  }
  const times = trackPoints.value.map(p => shortTime(p.device_time))
  const speeds = trackPoints.value.map(p => p.speed)
  chart.setOption({
    grid: { left: 42, right: 18, top: 20, bottom: 26 },
    tooltip: {
      trigger: 'axis',
      backgroundColor: '#0f172a',
      borderWidth: 0,
      textStyle: { color: '#fff', fontSize: 12 },
    },
    xAxis: {
      type: 'category',
      data: times,
      axisLine: { lineStyle: { color: '#e2e8f0' } },
      axisLabel: { color: '#64748b', fontSize: 10 },
    },
    yAxis: {
      type: 'value',
      name: 'km/h',
      nameTextStyle: { color: '#94a3b8', fontSize: 10 },
      splitLine: { lineStyle: { color: '#f1f5f9' } },
      axisLabel: { color: '#64748b', fontSize: 10 },
    },
    series: [
      {
        name: '速度 (km/h)',
        type: 'line',
        data: speeds,
        smooth: 0.2,
        symbol: 'none',
        lineStyle: { width: 2, color: '#dc2626' },
        areaStyle: {
          color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
            { offset: 0, color: 'rgba(220,38,38,0.22)' },
            { offset: 1, color: 'rgba(220,38,38,0.01)' },
          ]),
        },
      },
    ],
  })
}

function togglePlay() {
  if (!trackPoints.value.length) return
  if (playing.value) {
    stopPlay()
  } else {
    if (playIndex.value >= trackPoints.value.length - 1) playIndex.value = 0
    playing.value = true
    playTimer = setInterval(() => {
      const next = playIndex.value + playSpeed.value
      if (next >= trackPoints.value.length - 1) {
        playIndex.value = trackPoints.value.length - 1
        updateTruckPos(playIndex.value)
        stopPlay()
      } else {
        playIndex.value = next
        updateTruckPos(playIndex.value)
      }
    }, 80)
  }
}

function stopPlay() {
  playing.value = false
  if (playTimer) {
    clearInterval(playTimer)
    playTimer = null
  }
}

function resetPlay() {
  stopPlay()
  playIndex.value = 0
  updateTruckPos(0)
}

function focusPoint(lng: number, lat: number) {
  if (map && lng > 70) {
    map.setZoomAndCenter(15, [lng, lat])
  }
}

function handleResize() {
  chart?.resize()
}

watch([vehicleId, mode, dayFilter], () => loadTrajectory())
watch(playIndex, val => updateTruckPos(val))

onMounted(async () => {
  if (!app.vehicles.length) {
    await app.loadMeta()
  }
  vehicleId.value = app.selectedVehicleId || vehicleOptions.value[0]?.id || 0

  try {
    AMapRef = await loadAMap()
    if (mapEl.value) {
      map = new AMapRef.Map(mapEl.value, {
        zoom: 10,
        center: AMAP_DEFAULT_CENTER,
        mapStyle: 'amap://styles/whitesmoke',
        resizeEnable: true,
      })
      map.addControl(new AMapRef.Scale())
      map.addControl(new AMapRef.ToolBar({ position: { right: '18px', top: '18px' } }))
    }
  } catch {}

  await nextTick()
  window.addEventListener('resize', handleResize)
  if (vehicleId.value) await loadTrajectory()
})

onBeforeUnmount(() => {
  stopPlay()
  window.removeEventListener('resize', handleResize)
  chart?.dispose()
  map?.destroy()
})
</script>

<template>
  <div class="h-full flex overflow-hidden">
    <!-- Left Control Panel -->
    <div class="w-[318px] shrink-0 bg-white border-r border-[#e5e8ef] flex flex-col min-h-0">
      <div class="p-3.5 border-b border-[#eef0f5] space-y-3">
        <div>
          <label class="text-[11px] font-semibold text-slate-500 block mb-1">选择车辆</label>
          <el-select v-model="vehicleId" filterable class="w-full" placeholder="搜索车牌或司机">
            <el-option
              v-for="v in vehicleOptions"
              :key="v.id"
              :value="v.id"
              :label="`${v.plate_no} · ${v.fleet_name} (${fmtNum(v.period_mileage_km, 0)}km)`"
            />
          </el-select>
        </div>

        <div class="flex items-center justify-between gap-2">
          <span class="text-[11px] font-semibold text-slate-500">轨迹数据源</span>
          <div class="bg-slate-100 p-0.5 rounded-lg flex text-[11.5px] font-semibold">
            <button
              @click="mode = 'clean'"
              :class="['px-2.5 py-1 rounded-md cursor-pointer transition-all', mode === 'clean' ? 'bg-white text-blue-600 shadow-xs' : 'text-slate-500']"
            >
              清洗后轨迹
            </button>
            <button
              @click="mode = 'raw'"
              :class="['px-2.5 py-1 rounded-md cursor-pointer transition-all', mode === 'raw' ? 'bg-white text-red-600 shadow-xs' : 'text-slate-500']"
            >
              原始轨迹
            </button>
          </div>
        </div>

        <div>
          <div class="text-[11px] font-semibold text-slate-500 mb-1.5">日期筛选</div>
          <div class="flex flex-wrap gap-1.5">
            <button
              @click="dayFilter = 'all'"
              :class="['px-2 py-1 rounded-lg text-[11px] font-semibold cursor-pointer', dayFilter === 'all' ? 'bg-red-600 text-white' : 'bg-slate-100 text-slate-600 hover:bg-slate-200']"
            >
              全部7天
            </button>
            <button
              v-for="d in days"
              :key="d"
              @click="dayFilter = d"
              :class="['px-2 py-1 rounded-lg text-[11px] font-semibold cursor-pointer', dayFilter === d ? 'bg-red-600 text-white' : 'bg-slate-100 text-slate-600 hover:bg-slate-200']"
            >
              {{ d.slice(5) }}
            </button>
          </div>
        </div>

        <!-- Mini KPI grid -->
        <div class="grid grid-cols-3 gap-2 pt-1">
          <div class="bg-slate-50 rounded-xl p-2 text-center">
            <div class="text-[10.5px] text-slate-400">区间里程</div>
            <div class="text-[13.5px] font-bold text-slate-900 mt-0.5">{{ fmtNum(summary.distance_km, 1) }}</div>
            <div class="text-[10px] text-slate-400">km</div>
          </div>
          <div class="bg-slate-50 rounded-xl p-2 text-center">
            <div class="text-[10.5px] text-slate-400">最高时速</div>
            <div class="text-[13.5px] font-bold text-red-600 mt-0.5">{{ fmtNum(summary.max_speed, 1) }}</div>
            <div class="text-[10px] text-slate-400">km/h</div>
          </div>
          <div class="bg-slate-50 rounded-xl p-2 text-center">
            <div class="text-[10.5px] text-slate-400">行驶均速</div>
            <div class="text-[13.5px] font-bold text-blue-600 mt-0.5">{{ fmtNum(summary.avg_speed, 1) }}</div>
            <div class="text-[10px] text-slate-400">km/h</div>
          </div>
        </div>
        <div class="text-[11px] text-slate-400 flex items-center justify-between">
          <span>轨迹点数：{{ fmtNum(totalCount) }} 点</span>
          <span v-if="selectedVehicle">{{ selectedVehicle.driver_name }}</span>
        </div>
      </div>

      <!-- Tabs: stops / alerts -->
      <div class="flex border-b border-[#eef0f5] text-[12.5px] font-semibold">
        <button
          @click="activeTab = 'stops'"
          :class="['flex-1 py-2.5 cursor-pointer border-b-2 transition-all', activeTab === 'stops' ? 'border-red-600 text-red-600' : 'border-transparent text-slate-500']"
        >
          停留点 ({{ stops.length }})
        </button>
        <button
          @click="activeTab = 'alerts'"
          :class="['flex-1 py-2.5 cursor-pointer border-b-2 transition-all', activeTab === 'alerts' ? 'border-red-600 text-red-600' : 'border-transparent text-slate-500']"
        >
          途中告警 ({{ alerts.length }})
        </button>
      </div>

      <div class="flex-1 overflow-y-auto custom-scroll p-2.5 space-y-2">
        <template v-if="activeTab === 'stops'">
          <div
            v-for="(s, idx) in stops"
            :key="s.id"
            @click="focusPoint(s.lng, s.lat)"
            class="p-2.5 rounded-xl border border-slate-200/80 hover:border-red-300 hover:bg-red-50/30 cursor-pointer transition-all"
          >
            <div class="flex items-center justify-between">
              <span class="text-[12.5px] font-bold text-slate-800">停{{ idx + 1 }} · {{ s.station_name || '临时停靠' }}</span>
              <span class="text-[11px] font-semibold text-amber-700 bg-amber-50 px-1.5 py-0.5 rounded">{{ fmtDuration(s.duration_min) }}</span>
            </div>
            <div class="text-[11px] text-slate-400 font-mono mt-1 flex items-center gap-1">
              <Clock class="w-3 h-3" /> {{ shortTime(s.start_time) }} → {{ shortTime(s.end_time) }}
            </div>
            <div class="text-[11px] text-slate-500 truncate mt-1 flex items-center gap-1">
              <MapPin class="w-3 h-3 shrink-0" /> {{ s.address }}
            </div>
          </div>
          <div v-if="!stops.length" class="py-10 text-center text-xs text-slate-400">该时段无 ≥15 分钟停留记录</div>
        </template>

        <template v-else>
          <div
            v-for="a in alerts"
            :key="a.id"
            @click="focusPoint(a.lng, a.lat)"
            class="p-2.5 rounded-xl border border-slate-200/80 hover:border-red-300 hover:bg-red-50/30 cursor-pointer transition-all"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="text-[12px] font-bold text-slate-800 flex items-center gap-1 truncate">
                <AlertTriangle class="w-3.5 h-3.5 text-red-500 shrink-0" />
                {{ a.title }}
              </span>
              <span class="text-[10.5px] px-1.5 py-0.5 rounded bg-slate-100 text-slate-600 shrink-0">{{ ALERT_CAT_META[a.category] || a.category }}</span>
            </div>
            <div class="text-[11px] text-slate-400 font-mono mt-1">{{ shortTime(a.occurred_at) }} · {{ a.speed }} km/h</div>
            <div class="text-[11px] text-slate-500 truncate mt-0.5">{{ a.address }}</div>
          </div>
          <div v-if="!alerts.length" class="py-10 text-center text-xs text-slate-400">该时段无告警事件</div>
        </template>
      </div>
    </div>

    <!-- Right Map + Chart -->
    <div class="flex-1 flex flex-col min-w-0 overflow-hidden">
      <div class="flex-1 relative bg-slate-100 min-h-0" v-loading="loading">
        <div ref="mapEl" class="w-full h-full" />

        <!-- Speed Legend -->
        <div class="absolute top-3 left-3 z-10 bg-white/95 backdrop-blur border border-slate-200 rounded-xl shadow-sm px-3 py-2 flex items-center gap-3 text-[11px] font-medium text-slate-600">
          <span class="font-bold text-slate-800">速度分段</span>
          <span class="flex items-center gap-1"><i class="w-3 h-1.5 rounded bg-[#64748b]" />停靠</span>
          <span class="flex items-center gap-1"><i class="w-3 h-1.5 rounded bg-[#10b981]" />2-30</span>
          <span class="flex items-center gap-1"><i class="w-3 h-1.5 rounded bg-[#2563eb]" />30-60</span>
          <span class="flex items-center gap-1"><i class="w-3 h-1.5 rounded bg-[#f97316]" />60-80</span>
          <span class="flex items-center gap-1"><i class="w-3 h-1.5 rounded bg-[#dc2626]" />&gt;80 km/h</span>
        </div>

        <!-- Live moving info pill -->
        <div
          v-if="currentPoint"
          class="absolute bottom-3 left-3 z-10 bg-white/95 backdrop-blur border border-slate-200 rounded-xl shadow-md px-3.5 py-2 flex items-center gap-4 text-[12px]"
        >
          <span class="font-mono font-bold text-slate-900">{{ currentPoint.device_time }}</span>
          <span class="text-red-600 font-bold flex items-center gap-1"><Navigation class="w-3.5 h-3.5" /> {{ fmtNum(currentPoint.speed, 1) }} km/h</span>
          <span class="text-slate-500 hidden lg:inline truncate max-w-[320px]">{{ currentPoint.address }}</span>
        </div>
      </div>

      <!-- Bottom Playback + Speed Chart -->
      <div class="h-[210px] shrink-0 bg-white border-t border-[#e5e8ef] flex flex-col">
        <div class="px-4 py-2 border-b border-[#eef0f5] flex items-center gap-3">
          <button
            class="w-8 h-8 rounded-lg bg-red-600 hover:bg-red-700 text-white flex items-center justify-center cursor-pointer shrink-0"
            @click="togglePlay"
          >
            <Pause v-if="playing" class="w-3.5 h-3.5" />
            <Play v-else class="w-3.5 h-3.5 ml-0.5" />
          </button>
          <button
            class="w-8 h-8 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-600 flex items-center justify-center cursor-pointer shrink-0"
            @click="resetPlay"
          >
            <RotateCcw class="w-3.5 h-3.5" />
          </button>

          <div class="flex-1 px-2">
            <el-slider
              v-model="playIndex"
              :min="0"
              :max="Math.max(0, trackPoints.length - 1)"
              :show-tooltip="false"
            />
          </div>

          <span class="font-mono text-[11.5px] text-slate-500 shrink-0">{{ playIndex + 1 }} / {{ trackPoints.length }}</span>

          <div class="flex items-center gap-1 bg-slate-100 p-0.5 rounded-lg shrink-0">
            <button
              v-for="s in [1, 5, 15, 30]"
              :key="s"
              @click="playSpeed = s"
              :class="['px-2 py-0.5 rounded text-[11px] font-bold cursor-pointer', playSpeed === s ? 'bg-white text-red-600 shadow-xs' : 'text-slate-500']"
            >
              {{ s }}x
            </button>
          </div>

          <label class="flex items-center gap-1 text-[11.5px] text-slate-600 cursor-pointer shrink-0 select-none">
            <input v-model="followCamera" type="checkbox" class="accent-red-600" />
            <span>镜头跟随</span>
          </label>
        </div>

        <div ref="chartEl" class="flex-1 min-h-0 w-full" />
      </div>
    </div>
  </div>
</template>
