<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Plus,
  Trash2,
  Route as RouteIcon,
  ArrowRight,
  Gauge,
  ShieldAlert,
  Sparkles,
  RefreshCw,
  CheckCircle2,
  Loader2,
} from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { loadAMap, AMAP_DEFAULT_CENTER, planDrivingRoute } from '@/utils/amap'
import { fmtDuration, fmtNum } from '@/utils/format'

const app = useAppStore()
const mapEl = ref<HTMLDivElement | null>(null)
let map: any = null
let AMapRef: any = null
let overlays: any[] = []

const routes = ref<any[]>([])
const stations = ref<any[]>([])
const selected = ref<any | null>(null)
const dialogVisible = ref(false)
const planning = ref(false)
const saving = ref(false)
const replanning = ref(false)
const plannedPath = ref<[number, number][]>([])
const planTip = ref('')
const planStatus = ref<'idle' | 'ok' | 'fallback'>('idle')

const form = ref({
  name: '',
  fleet_id: undefined as number | undefined,
  origin_station_id: undefined as number | undefined,
  dest_station_id: undefined as number | undefined,
  distance_km: 0,
  est_duration_min: 0,
  speed_limit_kmh: 80,
  deviation_tolerance_m: 500,
})

const originStation = computed(() => stations.value.find(s => s.id === form.value.origin_station_id))
const destStation = computed(() => stations.value.find(s => s.id === form.value.dest_station_id))

async function loadAll(selectId?: number) {
  const [rt, st] = await Promise.all([api.getRoutes(), api.getStations()])
  routes.value = rt
  stations.value = st
  if (selectId) {
    const hit = rt.find((x: any) => x.id === selectId)
    if (hit) {
      selectRoute(hit)
      return
    }
  }
  if (rt.length && !selected.value) selectRoute(rt[0])
  else renderMap()
}

function selectRoute(r: any) {
  selected.value = r
  renderMap()
}

function renderMap() {
  if (!map || !AMapRef) return
  if (overlays.length) {
    map.remove(overlays)
    overlays = []
  }

  let fitTarget: any[] = []
  routes.value.forEach(r => {
    let pts: [number, number][] = []
    try {
      pts = JSON.parse(r.polyline_json || '[]')
    } catch {}
    if (pts.length < 2) return
    const isSel = selected.value?.id === r.id
    const poly = new AMapRef.Polyline({
      path: pts,
      strokeColor: isSel ? '#dc2626' : r.fleet_color || '#64748b',
      strokeWeight: isSel ? 6 : 3,
      strokeOpacity: isSel ? 0.96 : 0.35,
      lineJoin: 'round',
      showDir: isSel,
      zIndex: isSel ? 80 : 30,
    })
    poly.on('click', () => selectRoute(r))
    overlays.push(poly)

    if (isSel) {
      fitTarget = [poly]
      const start = pts[0]
      const end = pts[pts.length - 1]
      overlays.push(
        new AMapRef.Marker({
          position: start,
          content: `<div class="xl-station-marker hub">起 · ${r.origin_name || '起点'}</div>`,
          anchor: 'bottom-center',
          zIndex: 110,
        }),
        new AMapRef.Marker({
          position: end,
          content: `<div class="xl-station-marker transfer">终 · ${r.dest_name || '终点'}</div>`,
          anchor: 'bottom-center',
          zIndex: 110,
        })
      )
    }
  })

  if (overlays.length) map.add(overlays)
  if (fitTarget.length) map.setFitView(fitTarget, false, [80, 80, 80, 80], 13)
}

function openCreateDialog() {
  form.value = {
    name: '',
    fleet_id: app.fleets[0]?.id,
    origin_station_id: undefined,
    dest_station_id: undefined,
    distance_km: 0,
    est_duration_min: 0,
    speed_limit_kmh: 80,
    deviation_tolerance_m: 500,
  }
  plannedPath.value = []
  planTip.value = ''
  planStatus.value = 'idle'
  dialogVisible.value = true
}

function shortName(n: string) {
  return (n || '').replace('北京祥龙物流', '').replace('网点', '')
}

async function autoPlanForForm(): Promise<boolean> {
  const orig = originStation.value
  const dest = destStation.value
  if (!orig || !dest) return false
  if (orig.id === dest.id) {
    ElMessage.warning('起点与终点站点不能相同')
    return false
  }
  if (!form.value.name.trim()) {
    form.value.name = `${shortName(orig.name)} → ${shortName(dest.name)}`
  }

  planning.value = true
  planTip.value = '正在调用高德地图自动规划驾车路径...'
  planStatus.value = 'idle'
  try {
    if (!AMapRef) AMapRef = await loadAMap()
    const res = await planDrivingRoute(AMapRef, [orig.lng, orig.lat], [dest.lng, dest.lat])
    plannedPath.value = res.path
    form.value.distance_km = res.distanceKm
    form.value.est_duration_min = res.durationMin
    planStatus.value = 'ok'
    planTip.value = `高德已自动规划：${res.distanceKm} km · 预计 ${fmtDuration(res.durationMin)}（${res.path.length} 个路网节点）`
    return true
  } catch (e: any) {
    plannedPath.value = [
      [orig.lng, orig.lat],
      [dest.lng, dest.lat],
    ]
    planStatus.value = 'fallback'
    planTip.value = `路径规划服务暂不可用（${e?.message || '已回退直线连接'}），可稍后点击“重新规划”`
    return false
  } finally {
    planning.value = false
  }
}

watch(
  () => [form.value.origin_station_id, form.value.dest_station_id],
  ([o, d]) => {
    if (dialogVisible.value && o && d && o !== d) {
      autoPlanForForm()
    }
  }
)

async function submitRoute() {
  const orig = originStation.value
  const dest = destStation.value
  if (!orig || !dest) {
    ElMessage.warning('请选择起点和终点站点')
    return
  }
  if (orig.id === dest.id) {
    ElMessage.warning('起点与终点站点不能相同')
    return
  }
  if (!form.value.name.trim()) {
    form.value.name = `${shortName(orig.name)} → ${shortName(dest.name)}`
  }

  saving.value = true
  try {
    // Ensure route is planned before saving
    if (plannedPath.value.length < 2) {
      await autoPlanForForm()
    }
    const created = await api.createRoute({
      ...form.value,
      polyline_json: JSON.stringify(plannedPath.value),
    })
    ElMessage.success(
      planStatus.value === 'ok'
        ? `线路已创建并完成自动路径规划（${form.value.distance_km} km）`
        : '线路已创建'
    )
    dialogVisible.value = false
    await loadAll(created?.id)
  } finally {
    saving.value = false
  }
}

async function replanSelectedRoute() {
  const r = selected.value
  if (!r) return
  const orig = stations.value.find(s => s.id === r.origin_station_id)
  const dest = stations.value.find(s => s.id === r.dest_station_id)
  if (!orig || !dest) {
    ElMessage.warning('该线路缺少关联的起终点站点坐标')
    return
  }
  replanning.value = true
  try {
    if (!AMapRef) AMapRef = await loadAMap()
    const res = await planDrivingRoute(AMapRef, [orig.lng, orig.lat], [dest.lng, dest.lat])
    await api.updateRoute(r.id, {
      ...r,
      distance_km: res.distanceKm,
      est_duration_min: res.durationMin,
      polyline_json: JSON.stringify(res.path),
    })
    ElMessage.success(`已重新规划：${res.distanceKm} km · 预计 ${fmtDuration(res.durationMin)}`)
    await loadAll(r.id)
  } catch (e: any) {
    ElMessage.error(`重新规划失败：${e?.message || '未知错误'}`)
  } finally {
    replanning.value = false
  }
}

async function removeRoute(r: any) {
  await ElMessageBox.confirm(`确认删除线路「${r.name}」？`, '删除确认', { type: 'warning' })
  await api.deleteRoute(r.id)
  ElMessage.success('已删除')
  if (selected.value?.id === r.id) selected.value = null
  await loadAll()
}

onMounted(async () => {
  if (!app.fleets.length) await app.loadMeta()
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
  await loadAll()
})

onBeforeUnmount(() => map?.destroy())
</script>

<template>
  <div class="h-full flex overflow-hidden">
    <!-- Left Route List -->
    <div class="w-[360px] shrink-0 bg-white border-r border-[#e5e8ef] flex flex-col min-h-0">
      <div class="p-3.5 border-b border-[#eef0f5] flex items-center justify-between">
        <div>
          <h3 class="text-[14px] font-bold text-slate-900">干配线路库 ({{ routes.length }})</h3>
          <p class="text-[11px] text-slate-400">支持轨迹提取与高德路网自动规划</p>
        </div>
        <el-button type="primary" size="small" @click="openCreateDialog">
          <Plus class="w-3.5 h-3.5 mr-1" /> 新建
        </el-button>
      </div>

      <div class="flex-1 overflow-y-auto custom-scroll p-2.5 space-y-2">
        <div
          v-for="r in routes"
          :key="r.id"
          @click="selectRoute(r)"
          :class="[
            'p-3 rounded-xl border cursor-pointer transition-all space-y-2',
            selected?.id === r.id ? 'border-red-500 bg-red-50/40 shadow-xs' : 'border-slate-200/80 hover:border-slate-300',
          ]"
        >
          <div class="flex items-start justify-between gap-2">
            <div class="min-w-0">
              <div class="flex items-center gap-1.5">
                <RouteIcon class="w-3.5 h-3.5 text-red-600 shrink-0" />
                <span class="font-bold text-[13px] text-slate-900 truncate">{{ r.name }}</span>
              </div>
              <div class="text-[11px] text-slate-400 font-mono mt-0.5">
                {{ r.code }} · {{ r.source === 'extracted' ? '轨迹自动提取' : '高德路网规划' }}
              </div>
            </div>
            <button
              class="p-1 rounded hover:bg-red-100 text-slate-400 hover:text-red-600 cursor-pointer"
              @click.stop="removeRoute(r)"
            >
              <Trash2 class="w-3.5 h-3.5" />
            </button>
          </div>

          <div class="flex items-center gap-1 text-[11.5px] text-slate-600 bg-slate-50 px-2 py-1 rounded-lg">
            <span class="truncate flex-1">{{ r.origin_name }}</span>
            <ArrowRight class="w-3 h-3 shrink-0 text-slate-400" />
            <span class="truncate flex-1 text-right">{{ r.dest_name }}</span>
          </div>

          <div class="flex items-center justify-between text-[11px] text-slate-500">
            <span>里程 <b class="text-slate-800">{{ fmtNum(r.distance_km, 1) }} km</b></span>
            <span>预计 <b class="text-slate-800">{{ fmtDuration(r.est_duration_min) }}</b></span>
            <span>频次 <b class="text-blue-600">{{ r.trip_count }} 次</b></span>
          </div>
        </div>
      </div>
    </div>

    <!-- Map Canvas -->
    <div class="flex-1 relative bg-slate-100 min-w-0">
      <div ref="mapEl" class="w-full h-full" />

      <div
        v-if="selected"
        class="absolute top-4 left-4 z-10 bg-white/95 backdrop-blur border border-slate-200 rounded-2xl shadow-lg p-4 w-[320px] space-y-2.5"
      >
        <div class="flex items-start justify-between gap-2">
          <div class="min-w-0">
            <div class="font-extrabold text-[15px] text-slate-900 truncate">{{ selected.name }}</div>
            <div class="text-[12px] text-slate-500 mt-0.5">绑定车队：{{ selected.fleet_name || '通用' }}</div>
          </div>
          <button
            class="px-2.5 py-1 rounded-lg bg-red-50 hover:bg-red-100 text-red-600 text-[11px] font-semibold flex items-center gap-1 shrink-0 cursor-pointer disabled:opacity-60"
            :disabled="replanning"
            @click="replanSelectedRoute"
          >
            <RefreshCw :class="['w-3 h-3', replanning ? 'animate-spin' : '']" />
            {{ replanning ? '规划中' : '重新规划' }}
          </button>
        </div>

        <div class="grid grid-cols-2 gap-2 text-[12px]">
          <div class="bg-slate-50 rounded-xl p-2">
            <div class="text-[10.5px] text-slate-400">规划里程 / 时长</div>
            <div class="font-bold text-slate-900 mt-0.5">
              {{ fmtNum(selected.distance_km, 1) }} km · {{ fmtDuration(selected.est_duration_min) }}
            </div>
          </div>
          <div class="bg-slate-50 rounded-xl p-2">
            <div class="text-[10.5px] text-slate-400 flex items-center gap-1"><Gauge class="w-3 h-3" /> 限速 / 偏航</div>
            <div class="font-bold text-red-600 mt-0.5 flex items-center gap-1">
              <span>{{ selected.speed_limit_kmh }} km/h</span>
              <span class="text-slate-300">|</span>
              <span><ShieldAlert class="w-3 h-3 inline -mt-0.5" /> {{ selected.deviation_tolerance_m }}m</span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <el-dialog v-model="dialogVisible" title="新建运输线路（高德自动路径规划）" width="490px">
      <el-form label-width="96px">
        <el-form-item label="起点站点" required>
          <el-select v-model="form.origin_station_id" filterable class="w-full" placeholder="选择起点后自动规划路线">
            <el-option v-for="s in stations" :key="s.id" :value="s.id" :label="s.name" />
          </el-select>
        </el-form-item>
        <el-form-item label="终点站点" required>
          <el-select v-model="form.dest_station_id" filterable class="w-full" placeholder="选择终点后自动规划路线">
            <el-option v-for="s in stations" :key="s.id" :value="s.id" :label="s.name" />
          </el-select>
        </el-form-item>

        <!-- Auto Plan Status Banner -->
        <div
          v-if="planning || planTip"
          :class="[
            'mb-4 px-3 py-2.5 rounded-xl text-[12px] flex items-center gap-2 border',
            planning
              ? 'bg-blue-50 border-blue-200 text-blue-700'
              : planStatus === 'ok'
                ? 'bg-emerald-50 border-emerald-200 text-emerald-700'
                : 'bg-amber-50 border-amber-200 text-amber-700',
          ]"
        >
          <Loader2 v-if="planning" class="w-4 h-4 shrink-0 animate-spin" />
          <CheckCircle2 v-else-if="planStatus === 'ok'" class="w-4 h-4 shrink-0" />
          <Sparkles v-else class="w-4 h-4 shrink-0" />
          <span class="flex-1 leading-snug">{{ planTip }}</span>
          <button
            v-if="!planning && originStation && destStation"
            type="button"
            class="text-[11px] font-bold underline shrink-0 cursor-pointer"
            @click="autoPlanForForm"
          >
            重算
          </button>
        </div>

        <el-form-item label="线路名称">
          <el-input v-model="form.name" placeholder="选起终点后自动生成，也可自定义" />
        </el-form-item>
        <el-form-item label="主力车队">
          <el-select v-model="form.fleet_id" class="w-full">
            <el-option v-for="f in app.fleets" :key="f.id" :value="f.id" :label="f.name" />
          </el-select>
        </el-form-item>
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="里程(km)">
            <el-input-number v-model="form.distance_km" :min="0" :precision="1" class="w-full" />
          </el-form-item>
          <el-form-item label="预计(分钟)">
            <el-input-number v-model="form.est_duration_min" :min="0" class="w-full" />
          </el-form-item>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="限速(km/h)">
            <el-input-number v-model="form.speed_limit_kmh" :min="40" :max="120" class="w-full" />
          </el-form-item>
          <el-form-item label="偏航容差(m)">
            <el-input-number v-model="form.deviation_tolerance_m" :min="100" :max="3000" :step="100" class="w-full" />
          </el-form-item>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving || planning" @click="submitRoute">
          创建并应用规划路线
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>
