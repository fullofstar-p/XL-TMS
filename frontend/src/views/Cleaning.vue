<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Sparkles, PlayCircle, CheckCircle2, Layers } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { loadAMap, AMAP_DEFAULT_CENTER } from '@/utils/amap'
import { FILTER_REASON_META, fmtNum, shortTime } from '@/utils/format'

const app = useAppStore()
const mapEl = ref<HTMLDivElement | null>(null)
let map: any = null
let AMapRef: any = null
let layers: any[] = []

const vehicleId = ref<number>(0)
const selectedJobId = ref<number | undefined>(undefined)
const loading = ref(false)
const running = ref(false)

const showRaw = ref(true)
const showClean = ref(true)
const showRemoved = ref(true)
const showReupload = ref(true)

const params = ref({
  dedup_enabled: true,
  reorder_enabled: true,
  coord_filter: true,
  max_jump_speed_kmh: 135,
  drift_radius_m: 25,
  drift_speed_kmh: 2,
  simplify_tolerance_m: 0,
  keep_reupload: true,
})

const jobs = ref<any[]>([])
const compare = ref<any>({
  total_raw: 0,
  kept_count: 0,
  removed_count: 0,
  reupload_count: 0,
  reason_counts: {},
  raw_points: [],
  clean_points: [],
  removed_points: [],
})

const vehicleOptions = computed(() => {
  const list = app.globalFleetId
    ? app.vehicles.filter((v: any) => v.fleet_id === app.globalFleetId)
    : app.vehicles
  return [...list].sort((a: any, b: any) => b.raw_point_count - a.raw_point_count)
})

const removedRate = computed(() => {
  if (!compare.value.total_raw) return 0
  return Math.round((compare.value.removed_count / compare.value.total_raw) * 1000) / 10
})

async function loadJobs() {
  jobs.value = await api.getCleanJobs()
}

async function loadCompare() {
  if (!vehicleId.value) return
  loading.value = true
  try {
    compare.value = await api.getCleaningCompare({
      vehicle_id: vehicleId.value,
      job_id: selectedJobId.value,
      max_points: 2500,
    })
    renderMap()
  } finally {
    loading.value = false
  }
}

async function runCustomClean() {
  if (!vehicleId.value) return
  running.value = true
  try {
    const v = app.vehicles.find((x: any) => x.id === vehicleId.value)
    const res = await api.runCleaning({
      name: `${v?.plate_no || '车辆'} 清洗任务`,
      vehicle_id: vehicleId.value,
      params: { ...params.value },
    })
    ElMessage.success(`清洗完成：保留 ${res.stats.Kept} 点，剔除 ${res.stats.Removed} 点（耗时 ${res.ms} ms）`)
    await loadJobs()
    selectedJobId.value = res.job_id
    await loadCompare()
  } catch (e: any) {
    ElMessage.error(e?.response?.data?.error || '清洗失败')
  } finally {
    running.value = false
  }
}

function clearLayers() {
  if (map && layers.length) {
    map.remove(layers)
  }
  layers = []
}

function renderMap() {
  if (!map || !AMapRef) return
  clearLayers()

  const fitTargets: any[] = []
  if (showRaw.value && compare.value.raw_points?.length > 1) {
    const rawLine = new AMapRef.Polyline({
      path: compare.value.raw_points.map((p: any) => [p.lng, p.lat]),
      strokeColor: '#dc2626',
      strokeWeight: 3,
      strokeOpacity: 0.72,
      strokeStyle: 'dashed',
      zIndex: 30,
    })
    layers.push(rawLine)
    fitTargets.push(rawLine)
  }

  if (showClean.value && compare.value.clean_points?.length > 1) {
    const cleanLine = new AMapRef.Polyline({
      path: compare.value.clean_points.map((p: any) => [p.lng, p.lat]),
      strokeColor: '#2563eb',
      strokeWeight: 4.5,
      strokeOpacity: 0.92,
      lineJoin: 'round',
      zIndex: 50,
    })
    layers.push(cleanLine)
    fitTargets.push(cleanLine)
  }

  if (showRemoved.value && compare.value.removed_points?.length) {
    compare.value.removed_points.slice(0, 450).forEach((p: any) => {
      const meta = FILTER_REASON_META[p.filter_reason] || { label: p.filter_reason, color: '#64748b' }
      const mk = new AMapRef.CircleMarker({
        center: [p.lng, p.lat],
        radius: p.filter_reason === 'speed_jump' || p.filter_reason === 'coord_invalid' ? 6 : 4,
        fillColor: meta.color,
        fillOpacity: 0.85,
        strokeColor: '#fff',
        strokeWeight: 1,
        zIndex: 70,
      })
      mk.on('click', () => {
        new AMapRef.InfoWindow({
          content: `<div style="font-size:12px;line-height:1.6;">
            <div style="font-weight:700;color:${meta.color};">剔除原因：${meta.label}</div>
            <div>时间：${p.device_time}</div>
            <div>速度：${p.speed} km/h</div>
            <div style="color:#64748b;max-width:220px;">${p.address || '-'}</div>
          </div>`,
        }).open(map, [p.lng, p.lat])
      })
      layers.push(mk)
    })
  }

  if (showReupload.value && compare.value.raw_points?.length) {
    compare.value.raw_points
      .filter((p: any) => p.is_reupload === 1)
      .slice(0, 200)
      .forEach((p: any) => {
        layers.push(
          new AMapRef.CircleMarker({
            center: [p.lng, p.lat],
            radius: 4.5,
            fillColor: '#f59e0b',
            fillOpacity: 0.9,
            strokeColor: '#78350f',
            strokeWeight: 1,
            zIndex: 80,
          })
        )
      })
  }

  if (layers.length) map.add(layers)
  if (fitTargets.length) map.setFitView(fitTargets, false, [50, 50, 50, 50], 14)
}

watch(vehicleId, () => {
  selectedJobId.value = undefined
  loadCompare()
})
watch([showRaw, showClean, showRemoved, showReupload], () => renderMap())

onMounted(async () => {
  if (!app.vehicles.length) await app.loadMeta()
  await loadJobs()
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
      map.addControl(new AMapRef.ToolBar({ position: { right: '16px', top: '16px' } }))
    }
  } catch {}
  if (vehicleId.value) await loadCompare()
})

onBeforeUnmount(() => map?.destroy())
</script>

<template>
  <div class="h-full flex overflow-hidden">
    <!-- Left Rule Config Panel -->
    <div class="w-[332px] shrink-0 bg-white border-r border-[#e5e8ef] flex flex-col min-h-0">
      <div class="p-4 border-b border-[#eef0f5] space-y-3 overflow-y-auto custom-scroll flex-1">
        <div>
          <label class="text-[11.5px] font-semibold text-slate-500 block mb-1">治理目标车辆</label>
          <el-select v-model="vehicleId" filterable class="w-full" placeholder="选择车辆">
            <el-option
              v-for="v in vehicleOptions"
              :key="v.id"
              :value="v.id"
              :label="`${v.plate_no} · 原始 ${fmtNum(v.raw_point_count)} 点`"
            />
          </el-select>
        </div>

        <div class="pt-1 border-t border-slate-100 space-y-2.5">
          <div class="text-[12px] font-bold text-slate-800 flex items-center gap-1.5">
            <Sparkles class="w-3.5 h-3.5 text-red-600" />
            清洗规则链配置
          </div>

          <div class="grid grid-cols-2 gap-2 text-[12px]">
            <label class="flex items-center justify-between bg-slate-50 px-2.5 py-2 rounded-lg cursor-pointer">
              <span>重复点去重</span>
              <el-switch v-model="params.dedup_enabled" size="small" />
            </label>
            <label class="flex items-center justify-between bg-slate-50 px-2.5 py-2 rounded-lg cursor-pointer">
              <span>时间乱序重排</span>
              <el-switch v-model="params.reorder_enabled" size="small" />
            </label>
            <label class="flex items-center justify-between bg-slate-50 px-2.5 py-2 rounded-lg cursor-pointer">
              <span>坐标越界剔除</span>
              <el-switch v-model="params.coord_filter" size="small" />
            </label>
            <label class="flex items-center justify-between bg-slate-50 px-2.5 py-2 rounded-lg cursor-pointer">
              <span>保留补传点</span>
              <el-switch v-model="params.keep_reupload" size="small" />
            </label>
          </div>

          <div class="space-y-1">
            <div class="flex justify-between text-[11.5px]">
              <span class="text-slate-600">瞬移/速度突变阈值</span>
              <span class="font-bold text-red-600">{{ params.max_jump_speed_kmh }} km/h</span>
            </div>
            <el-slider v-model="params.max_jump_speed_kmh" :min="80" :max="200" :step="5" />
          </div>

          <div class="space-y-1">
            <div class="flex justify-between text-[11.5px]">
              <span class="text-slate-600">静止漂移聚合半径</span>
              <span class="font-bold text-blue-600">{{ params.drift_radius_m }} m</span>
            </div>
            <el-slider v-model="params.drift_radius_m" :min="0" :max="100" :step="5" />
          </div>

          <div class="space-y-1">
            <div class="flex justify-between text-[11.5px]">
              <span class="text-slate-600">Douglas-Peucker 抽稀</span>
              <span class="font-bold text-slate-800">{{ params.simplify_tolerance_m === 0 ? '关闭' : `${params.simplify_tolerance_m} m` }}</span>
            </div>
            <el-slider v-model="params.simplify_tolerance_m" :min="0" :max="50" :step="2" />
          </div>

          <button
            class="w-full h-10 rounded-xl bg-red-600 hover:bg-red-700 disabled:opacity-60 text-white text-[13px] font-bold flex items-center justify-center gap-1.5 shadow-sm shadow-red-600/25 cursor-pointer transition-all"
            :disabled="running || !vehicleId"
            @click="runCustomClean"
          >
            <PlayCircle class="w-4 h-4" />
            {{ running ? '正在执行规则清洗...' : '执行自定义清洗并对比' }}
          </button>
        </div>

        <!-- Job History -->
        <div class="pt-3 border-t border-slate-100 space-y-2">
          <div class="text-[12px] font-bold text-slate-800">历史清洗任务 ({{ jobs.length }})</div>
          <div
            v-for="j in jobs"
            :key="j.id"
            @click="selectedJobId = j.id; if (j.vehicle_id) vehicleId = j.vehicle_id; loadCompare()"
            :class="[
              'p-2.5 rounded-xl border text-[11.5px] cursor-pointer transition-all',
              selectedJobId === j.id ? 'border-blue-500 bg-blue-50/40' : 'border-slate-200/80 hover:border-slate-300',
            ]"
          >
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-slate-800 truncate flex items-center gap-1">
                <CheckCircle2 class="w-3.5 h-3.5 text-emerald-500 shrink-0" />
                {{ j.name }}
              </span>
              <span class="font-mono text-[10px] text-slate-400 shrink-0">{{ j.duration_ms }}ms</span>
            </div>
            <div class="flex justify-between text-slate-500 mt-1">
              <span>原始 {{ fmtNum(j.total_raw_points) }} · 留 {{ fmtNum(j.kept_points) }} · 剔 {{ fmtNum(j.removed_points) }}</span>
              <span class="text-[10.5px] text-slate-400">{{ shortTime(j.created_at) }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Right Comparison Area -->
    <div class="flex-1 flex flex-col min-w-0 overflow-hidden">
      <!-- Stats Banner -->
      <div class="bg-white border-b border-[#e5e8ef] p-4 space-y-3 shrink-0">
        <div class="grid grid-cols-2 lg:grid-cols-5 gap-3">
          <div class="rounded-xl bg-slate-50 border border-slate-200/70 px-3.5 py-2.5">
            <div class="text-[11px] text-slate-500">原始轨迹点数</div>
            <div class="text-[20px] font-extrabold text-slate-900 mt-0.5">{{ fmtNum(compare.total_raw) }}</div>
          </div>
          <div class="rounded-xl bg-blue-50/70 border border-blue-200/70 px-3.5 py-2.5">
            <div class="text-[11px] text-blue-600">清洗保留点数</div>
            <div class="text-[20px] font-extrabold text-blue-700 mt-0.5">{{ fmtNum(compare.kept_count) }}</div>
          </div>
          <div class="rounded-xl bg-red-50/70 border border-red-200/70 px-3.5 py-2.5">
            <div class="text-[11px] text-red-600">剔除异常/漂移</div>
            <div class="text-[20px] font-extrabold text-red-700 mt-0.5">{{ fmtNum(compare.removed_count) }}</div>
          </div>
          <div class="rounded-xl bg-slate-50 border border-slate-200/70 px-3.5 py-2.5">
            <div class="text-[11px] text-slate-500">压缩 / 剔除率</div>
            <div class="text-[20px] font-extrabold text-slate-900 mt-0.5">{{ removedRate }}%</div>
          </div>
          <div class="rounded-xl bg-amber-50/70 border border-amber-200/70 px-3.5 py-2.5">
            <div class="text-[11px] text-amber-700">盲区补传标记</div>
            <div class="text-[20px] font-extrabold text-amber-700 mt-0.5">{{ fmtNum(compare.reupload_count) }}</div>
          </div>
        </div>

        <!-- Reason breakdown + Layer switches -->
        <div class="flex items-center justify-between flex-wrap gap-2">
          <div class="flex items-center gap-2 flex-wrap">
            <span class="text-[11.5px] font-semibold text-slate-500">剔除构成：</span>
            <span
              v-for="(cnt, key) in compare.reason_counts"
              :key="key"
              class="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-[11px] font-semibold bg-slate-100 text-slate-700"
            >
              <i class="w-2 h-2 rounded-full" :style="{ backgroundColor: FILTER_REASON_META[String(key)]?.color || '#64748b' }" />
              {{ FILTER_REASON_META[String(key)]?.label || key }}: {{ fmtNum(Number(cnt)) }}
            </span>
          </div>

          <div class="flex items-center gap-3 text-[12px] text-slate-600">
            <Layers class="w-3.5 h-3.5 text-slate-400" />
            <label class="flex items-center gap-1 cursor-pointer select-none">
              <input v-model="showRaw" type="checkbox" class="accent-red-600" />
              <span class="text-red-600 font-semibold">原始虚线</span>
            </label>
            <label class="flex items-center gap-1 cursor-pointer select-none">
              <input v-model="showClean" type="checkbox" class="accent-blue-600" />
              <span class="text-blue-600 font-semibold">清洗实线</span>
            </label>
            <label class="flex items-center gap-1 cursor-pointer select-none">
              <input v-model="showRemoved" type="checkbox" class="accent-slate-600" />
              <span>剔除点</span>
            </label>
            <label class="flex items-center gap-1 cursor-pointer select-none">
              <input v-model="showReupload" type="checkbox" class="accent-amber-500" />
              <span class="text-amber-600 font-semibold">补传点</span>
            </label>
          </div>
        </div>
      </div>

      <!-- Dual-Track Map -->
      <div class="flex-1 relative bg-slate-100 min-h-0" v-loading="loading">
        <div ref="mapEl" class="w-full h-full" />
        <div class="absolute bottom-3 left-3 z-10 bg-white/95 backdrop-blur border border-slate-200 rounded-xl shadow-sm px-3 py-1.5 text-[11px] text-slate-500">
          提示：点击地图上彩色圆点可查看该点被剔除的具体原因、速度与时间
        </div>
      </div>
    </div>
  </div>
</template>
