<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  Play,
  Pause,
  Search,
  Navigation,
  Sparkles,
  AlertTriangle,
  MapPin,
  Gauge,
  Clock,
  LocateFixed,
  X,
} from 'lucide-vue-next'
import dayjs from 'dayjs'
import { api } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { loadAMap, AMAP_DEFAULT_CENTER } from '@/utils/amap'
import { STATE_META, fmtNum } from '@/utils/format'

const router = useRouter()
const app = useAppStore()

const mapEl = ref<HTMLDivElement | null>(null)
let map: any = null
let AMapRef: any = null
let markerMap = new Map<number, any>()
let stationMarkers: any[] = []
let ws: WebSocket | null = null
let fallbackTimer: any = null

const mapReady = ref(false)
const mapError = ref('')
const showStations = ref(true)
const stateFilter = ref('all')
const searchText = ref('')
const vehicles = ref<any[]>([])
const stations = ref<any[]>([])
const selected = ref<any | null>(null)

const minTimeStr = ref('2026-01-01 00:00:00')
const maxTimeStr = ref('2026-01-07 23:59:59')
const currentTimeStr = ref('2026-01-01 08:30:00')
const playing = ref(false)
const speed = ref(60)
const summary = ref({ total: 0, moving: 0, idle: 0, parked: 0, alarm: 0 })
const wsConnected = ref(false)

const minEpoch = computed(() => dayjs(minTimeStr.value).valueOf())
const maxEpoch = computed(() => dayjs(maxTimeStr.value).valueOf())
const currentEpoch = computed({
  get: () => dayjs(currentTimeStr.value).valueOf(),
  set: (v: number) => {
    currentTimeStr.value = dayjs(v).format('YYYY-MM-DD HH:mm:ss')
  },
})

const filteredVehicles = computed(() => {
  const q = searchText.value.trim().toLowerCase()
  return vehicles.value.filter(v => {
    if (stateFilter.value !== 'all' && v.state !== stateFilter.value) return false
    if (q && !v.plate_no.toLowerCase().includes(q) && !v.driver_name.toLowerCase().includes(q) && !v.address.toLowerCase().includes(q)) {
      return false
    }
    return true
  })
})

function buildTruckContent(v: any, isSelected: boolean) {
  const meta = STATE_META[v.state] || STATE_META.parked
  const border = isSelected ? '#0f172a' : meta.color
  const ring = isSelected ? 'box-shadow: 0 0 0 4px rgba(220,38,38,0.28), 0 4px 12px rgba(15,23,42,0.28);' : ''
  return `
    <div style="display:flex;flex-direction:column;align-items:center;cursor:pointer;">
      <div style="width:28px;height:28px;border-radius:999px;background:#fff;border:2.5px solid ${border};display:flex;align-items:center;justify-content:center;transform:rotate(${v.heading || 0}deg);${ring}">
        <div style="width:0;height:0;border-left:5px solid transparent;border-right:5px solid transparent;border-bottom:11px solid ${meta.color};margin-top:-2px;"></div>
      </div>
      <div style="margin-top:2px;padding:1px 6px;border-radius:6px;background:${isSelected ? '#0f172a' : 'rgba(255,255,255,0.95)'};color:${isSelected ? '#fff' : '#0f172a'};font-size:10px;font-weight:700;white-space:nowrap;border:1px solid ${isSelected ? '#0f172a' : '#e2e8f0'};box-shadow:0 2px 6px rgba(15,23,42,0.12);">
        ${v.plate_no}${v.speed > 2 ? ` · ${Math.round(v.speed)}` : ''}
      </div>
    </div>`
}

function syncMarkers() {
  if (!map || !AMapRef) return
  const visibleIds = new Set<number>()
  for (const v of filteredVehicles.value) {
    if (!v.lng || !v.lat || v.lng < 70) continue
    visibleIds.add(v.vehicle_id)
    const isSel = selected.value?.vehicle_id === v.vehicle_id
    const existing = markerMap.get(v.vehicle_id)
    if (existing) {
      existing.setPosition([v.lng, v.lat])
      existing.setContent(buildTruckContent(v, isSel))
      existing.setzIndex(isSel ? 300 : v.state === 'alarm' ? 220 : v.state === 'moving' ? 160 : 100)
    } else {
      const mk = new AMapRef.Marker({
        position: [v.lng, v.lat],
        content: buildTruckContent(v, isSel),
        anchor: 'center',
        zIndex: isSel ? 300 : 120,
      })
      mk.on('click', () => selectVehicle(v, false))
      map.add(mk)
      markerMap.set(v.vehicle_id, mk)
    }
  }
  for (const [id, mk] of markerMap.entries()) {
    if (!visibleIds.has(id)) {
      map.remove(mk)
      markerMap.delete(id)
    }
  }
  if (selected.value) {
    const updated = vehicles.value.find(v => v.vehicle_id === selected.value.vehicle_id)
    if (updated) selected.value = updated
  }
}

function renderStationMarkers() {
  if (!map || !AMapRef) return
  if (stationMarkers.length) {
    map.remove(stationMarkers)
    stationMarkers = []
  }
  if (!showStations.value) return
  for (const st of stations.value) {
    const cls = st.station_type === 'hub' ? 'hub' : st.station_type === 'transfer' ? 'transfer' : ''
    const mk = new AMapRef.Marker({
      position: [st.lng, st.lat],
      content: `<div class="xl-station-marker ${cls}">${st.station_type === 'hub' ? '★ ' : ''}${st.name}</div>`,
      anchor: 'bottom-center',
      zIndex: 60,
    })
    stationMarkers.push(mk)
    map.add(mk)
  }
}

function selectVehicle(v: any, pan = true) {
  selected.value = v
  syncMarkers()
  if (pan && map && v.lng > 70) {
    map.setZoomAndCenter(13, [v.lng, v.lat])
  }
}

function fitAllVehicles() {
  if (!map || !markerMap.size) return
  const mks = Array.from(markerMap.values())
  map.setFitView(mks, false, [80, 80, 120, 80], 13)
}

function sendWS(payload: any) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(payload))
    return true
  }
  return false
}

async function fetchSnapshot(at?: string) {
  try {
    const res = await api.getDispatchSnapshot({
      at: at || currentTimeStr.value,
      fleet_id: app.globalFleetId || undefined,
    })
    minTimeStr.value = res.min_time || minTimeStr.value
    maxTimeStr.value = res.max_time || maxTimeStr.value
    currentTimeStr.value = res.at || currentTimeStr.value
    summary.value = res.summary || summary.value
    vehicles.value = res.vehicles || []
    syncMarkers()
  } catch (e: any) {
    ElMessage.error('获取调度快照失败：' + (e?.message || '未知错误'))
  }
}

function connectWS() {
  const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
  const url = `${proto}//${location.host}/ws/replay`
  try {
    ws = new WebSocket(url)
    ws.onopen = () => {
      wsConnected.value = true
      sendWS({ action: 'fleet', fleet_id: app.globalFleetId || 0 })
    }
    ws.onmessage = ev => {
      try {
        const frame = JSON.parse(ev.data)
        if (frame.type === 'frame') {
          minTimeStr.value = frame.min_time || minTimeStr.value
          maxTimeStr.value = frame.max_time || maxTimeStr.value
          currentTimeStr.value = frame.at || currentTimeStr.value
          playing.value = !!frame.playing
          speed.value = frame.speed || speed.value
          summary.value = frame.summary || summary.value
          vehicles.value = frame.vehicles || []
          syncMarkers()
        }
      } catch {}
    }
    ws.onclose = () => {
      wsConnected.value = false
    }
    ws.onerror = () => {
      wsConnected.value = false
    }
  } catch {
    wsConnected.value = false
  }
}

function togglePlay() {
  const next = !playing.value
  playing.value = next
  if (!sendWS({ action: next ? 'play' : 'pause' })) {
    if (next) {
      fallbackTimer = setInterval(() => {
        const nxt = dayjs(currentTimeStr.value).add(speed.value, 'second')
        currentTimeStr.value = nxt.isAfter(dayjs(maxTimeStr.value)) ? minTimeStr.value : nxt.format('YYYY-MM-DD HH:mm:ss')
        fetchSnapshot(currentTimeStr.value)
      }, 1000)
    } else if (fallbackTimer) {
      clearInterval(fallbackTimer)
      fallbackTimer = null
    }
  }
}

function changeSpeed(val: number) {
  speed.value = val
  sendWS({ action: 'speed', speed: val })
}

function onSeek(val: number) {
  const at = dayjs(val).format('YYYY-MM-DD HH:mm:ss')
  currentTimeStr.value = at
  if (!sendWS({ action: 'seek', at })) {
    fetchSnapshot(at)
  }
}

function jumpToTrajectory(v: any) {
  app.selectedVehicleId = v.vehicle_id
  router.push('/trajectory')
}

function jumpToCleaning(v: any) {
  app.selectedVehicleId = v.vehicle_id
  router.push('/cleaning')
}

function jumpToAlerts(v: any) {
  app.selectedVehicleId = v.vehicle_id
  router.push('/alerts')
}

watch(() => app.globalFleetId, fid => {
  if (!sendWS({ action: 'fleet', fleet_id: fid || 0 })) {
    fetchSnapshot(currentTimeStr.value)
  }
})

watch([stateFilter, searchText], () => syncMarkers())
watch(showStations, () => renderStationMarkers())

onMounted(async () => {
  try {
    stations.value = await api.getStations()
  } catch {}
  await fetchSnapshot()

  try {
    AMapRef = await loadAMap()
    if (!mapEl.value) return
    map = new AMapRef.Map(mapEl.value, {
      zoom: 11,
      center: AMAP_DEFAULT_CENTER,
      mapStyle: 'amap://styles/whitesmoke',
      resizeEnable: true,
    })
    map.addControl(new AMapRef.Scale())
    map.addControl(new AMapRef.ToolBar({ position: { right: '18px', top: '80px' } }))
    mapReady.value = true
    renderStationMarkers()
    syncMarkers()
    setTimeout(() => fitAllVehicles(), 250)
  } catch (e: any) {
    mapError.value = e?.message || '高德地图加载失败，请检查 Key 与网络连接'
  }

  connectWS()
})

onBeforeUnmount(() => {
  if (fallbackTimer) clearInterval(fallbackTimer)
  if (ws) {
    ws.close()
    ws = null
  }
  if (map) {
    map.destroy()
    map = null
  }
})
</script>

<template>
  <div class="h-full flex overflow-hidden">
    <!-- Left Vehicle List Panel -->
    <div class="w-[336px] shrink-0 bg-white border-r border-[#e5e8ef] flex flex-col min-h-0">
      <!-- Filter bar -->
      <div class="p-3.5 border-b border-[#eef0f5] space-y-2.5">
        <div class="relative">
          <Search class="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            v-model="searchText"
            type="text"
            placeholder="筛选车牌 / 司机 / 位置"
            class="w-full h-9 pl-8 pr-3 rounded-xl border border-slate-200 bg-slate-50 text-[12.5px] focus:outline-none focus:border-red-400 focus:bg-white"
          />
        </div>
        <div class="grid grid-cols-5 gap-1">
          <button
            v-for="tab in [
              { k: 'all', l: '全部', c: summary.total },
              { k: 'moving', l: '行驶', c: summary.moving },
              { k: 'idle', l: '怠速', c: summary.idle },
              { k: 'parked', l: '停放', c: summary.parked },
              { k: 'alarm', l: '告警', c: summary.alarm },
            ]"
            :key="tab.k"
            @click="stateFilter = tab.k"
            :class="[
              'py-1.5 rounded-lg text-[11px] font-semibold transition-all cursor-pointer flex flex-col items-center',
              stateFilter === tab.k
                ? 'bg-red-600 text-white shadow-xs'
                : 'bg-slate-50 text-slate-600 hover:bg-slate-100',
            ]"
          >
            <span>{{ tab.l }}</span>
            <span class="text-[12px] font-bold leading-tight mt-0.5">{{ tab.c }}</span>
          </button>
        </div>
      </div>

      <!-- Scrollable list -->
      <div class="flex-1 overflow-y-auto custom-scroll p-2.5 space-y-2">
        <div
          v-for="v in filteredVehicles"
          :key="v.vehicle_id"
          @click="selectVehicle(v, true)"
          :class="[
            'p-3 rounded-xl border cursor-pointer transition-all',
            selected?.vehicle_id === v.vehicle_id
              ? 'border-red-500 bg-red-50/40 shadow-xs'
              : 'border-slate-200/80 bg-white hover:border-slate-300 hover:shadow-xs',
          ]"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2 min-w-0">
              <span
                class="w-2.5 h-2.5 rounded-full shrink-0"
                :style="{ backgroundColor: STATE_META[v.state]?.color || '#64748b' }"
              />
              <span class="font-bold text-[13.5px] text-slate-900">{{ v.plate_no }}</span>
              <span class="text-[11px] text-slate-400 truncate">{{ v.driver_name }}</span>
            </div>
            <span
              class="text-[11px] font-semibold px-2 py-0.5 rounded-full shrink-0"
              :style="{
                backgroundColor: STATE_META[v.state]?.bg,
                color: STATE_META[v.state]?.text,
              }"
            >
              {{ v.speed > 2 ? `${fmtNum(v.speed, 1)} km/h` : STATE_META[v.state]?.label }}
            </span>
          </div>
          <div class="mt-1.5 flex items-center justify-between text-[11px] text-slate-500">
            <span class="px-1.5 py-0.5 rounded bg-slate-100 text-slate-600 font-medium">{{ v.fleet_name }}</span>
            <span class="font-mono text-[10.5px] text-slate-400">{{ v.device_time?.slice(5, 16) }}</span>
          </div>
          <div class="mt-1.5 text-[11.5px] text-slate-500 truncate flex items-center gap-1">
            <MapPin class="w-3 h-3 shrink-0 text-slate-400" />
            <span class="truncate">{{ v.address || '暂无定位地址' }}</span>
          </div>
        </div>

        <div v-if="filteredVehicles.length === 0" class="py-12 text-center text-xs text-slate-400">
          当前筛选条件下无车辆
        </div>
      </div>
    </div>

    <!-- Map Area -->
    <div class="flex-1 relative bg-slate-100 min-w-0">
      <div ref="mapEl" class="w-full h-full" />

      <!-- Map Error Fallback -->
      <div v-if="mapError" class="absolute inset-0 flex items-center justify-center bg-slate-50/95 p-6 z-20">
        <div class="saas-card p-6 max-w-md text-center space-y-2">
          <div class="text-red-600 font-bold text-base">高德地图加载异常</div>
          <p class="text-xs text-slate-500 leading-relaxed">{{ mapError }}</p>
        </div>
      </div>

      <!-- Top-left floating toolbar -->
      <div class="absolute top-4 left-4 z-10 flex items-center gap-2 flex-wrap">
        <div class="bg-white/95 backdrop-blur border border-slate-200 rounded-xl shadow-sm px-3 py-1.5 flex items-center gap-3 text-[12px]">
          <span class="flex items-center gap-1.5 font-semibold text-slate-700">
            <span :class="['w-2 h-2 rounded-full', wsConnected ? 'bg-emerald-500 animate-pulse' : 'bg-amber-400']" />
            {{ wsConnected ? 'WS 实时回放通道已连接' : 'REST 快照模式' }}
          </span>
          <span class="h-3.5 w-px bg-slate-200" />
          <label class="flex items-center gap-1.5 cursor-pointer text-slate-600 select-none">
            <input v-model="showStations" type="checkbox" class="accent-red-600" />
            <span>显示配送站点</span>
          </label>
          <span class="h-3.5 w-px bg-slate-200" />
          <button
            class="flex items-center gap-1 text-red-600 font-semibold hover:text-red-700 cursor-pointer"
            @click="fitAllVehicles"
          >
            <LocateFixed class="w-3.5 h-3.5" />
            全景视野
          </button>
        </div>
      </div>

      <!-- Floating Selected Vehicle Detail Card -->
      <div
        v-if="selected"
        class="absolute top-4 right-14 z-10 w-[310px] bg-white/98 backdrop-blur border border-slate-200 rounded-2xl shadow-lg p-4 space-y-3"
      >
        <div class="flex items-start justify-between gap-2">
          <div>
            <div class="flex items-center gap-2">
              <span class="text-[17px] font-extrabold text-slate-900">{{ selected.plate_no }}</span>
              <span
                class="text-[11px] font-semibold px-2 py-0.5 rounded-full"
                :style="{
                  backgroundColor: STATE_META[selected.state]?.bg,
                  color: STATE_META[selected.state]?.text,
                }"
              >
                {{ STATE_META[selected.state]?.label }}
              </span>
            </div>
            <div class="text-[12px] text-slate-500 mt-0.5">{{ selected.fleet_name }} · 司机 {{ selected.driver_name || '未绑定' }}</div>
          </div>
          <button class="p-1 rounded-lg hover:bg-slate-100 text-slate-400 cursor-pointer" @click="selected = null; syncMarkers()">
            <X class="w-4 h-4" />
          </button>
        </div>

        <div class="grid grid-cols-2 gap-2">
          <div class="bg-slate-50 rounded-xl p-2.5">
            <div class="text-[11px] text-slate-400 flex items-center gap-1"><Gauge class="w-3 h-3" /> 当前速度</div>
            <div class="text-[16px] font-bold text-slate-900 mt-0.5">{{ fmtNum(selected.speed, 1) }} <span class="text-[11px] font-normal text-slate-500">km/h</span></div>
          </div>
          <div class="bg-slate-50 rounded-xl p-2.5">
            <div class="text-[11px] text-slate-400 flex items-center gap-1"><Navigation class="w-3 h-3" /> 总里程表</div>
            <div class="text-[16px] font-bold text-slate-900 mt-0.5">{{ fmtNum(selected.mileage, 1) }} <span class="text-[11px] font-normal text-slate-500">km</span></div>
          </div>
        </div>

        <div class="space-y-1.5 text-[12px]">
          <div class="flex items-start gap-1.5 text-slate-600">
            <MapPin class="w-3.5 h-3.5 text-red-500 shrink-0 mt-0.5" />
            <span class="leading-snug">{{ selected.address || '无详细地址' }}</span>
          </div>
          <div class="flex items-center gap-1.5 text-slate-500">
            <Clock class="w-3.5 h-3.5 text-slate-400 shrink-0" />
            <span class="font-mono text-[11.5px]">{{ selected.device_time }}</span>
          </div>
          <div v-if="selected.status_text" class="text-[11px] bg-amber-50 border border-amber-200/70 text-amber-800 px-2.5 py-1.5 rounded-lg">
            {{ selected.status_text }}
          </div>
        </div>

        <div class="grid grid-cols-3 gap-1.5 pt-1">
          <button
            class="h-8 rounded-lg bg-red-600 hover:bg-red-700 text-white text-[12px] font-semibold flex items-center justify-center gap-1 cursor-pointer"
            @click="jumpToTrajectory(selected)"
          >
            <Navigation class="w-3.5 h-3.5" /> 轨迹
          </button>
          <button
            class="h-8 rounded-lg bg-blue-50 hover:bg-blue-100 text-blue-700 text-[12px] font-semibold flex items-center justify-center gap-1 cursor-pointer"
            @click="jumpToCleaning(selected)"
          >
            <Sparkles class="w-3.5 h-3.5" /> 清洗
          </button>
          <button
            class="h-8 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-[12px] font-semibold flex items-center justify-center gap-1 cursor-pointer"
            @click="jumpToAlerts(selected)"
          >
            <AlertTriangle class="w-3.5 h-3.5" /> 告警
          </button>
        </div>
      </div>

      <!-- Bottom Replay Timeline Control Bar -->
      <div class="absolute bottom-4 left-4 right-4 z-10 flex justify-center pointer-events-none">
        <div class="pointer-events-auto w-full max-w-[820px] bg-white/96 backdrop-blur border border-slate-200 rounded-2xl shadow-xl px-4 py-3 flex items-center gap-3.5">
          <button
            class="w-10 h-10 rounded-xl bg-red-600 hover:bg-red-700 text-white flex items-center justify-center shrink-0 shadow-sm shadow-red-600/30 cursor-pointer transition-all"
            @click="togglePlay"
          >
            <Pause v-if="playing" class="w-4 h-4" />
            <Play v-else class="w-4 h-4 ml-0.5" />
          </button>

          <div class="shrink-0 w-[142px]">
            <div class="text-[10.5px] font-medium text-slate-400">调度回放时钟</div>
            <div class="font-mono text-[13px] font-bold text-slate-900">{{ currentTimeStr.slice(5) }}</div>
          </div>

          <div class="flex-1 min-w-0 px-2">
            <el-slider
              v-model="currentEpoch"
              :min="minEpoch"
              :max="maxEpoch"
              :step="60000"
              :show-tooltip="false"
              @change="onSeek"
            />
            <div class="flex justify-between text-[10px] text-slate-400 font-mono -mt-1.5">
              <span>{{ minTimeStr.slice(5, 16) }}</span>
              <span>{{ maxTimeStr.slice(5, 16) }}</span>
            </div>
          </div>

          <div class="flex items-center gap-1 bg-slate-100 p-1 rounded-xl shrink-0">
            <button
              v-for="sp in [10, 60, 300, 600]"
              :key="sp"
              @click="changeSpeed(sp)"
              :class="[
                'px-2 py-1 rounded-lg text-[11px] font-bold transition-all cursor-pointer',
                speed === sp ? 'bg-white text-red-600 shadow-xs' : 'text-slate-500 hover:text-slate-800',
              ]"
            >
              {{ sp }}x
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
