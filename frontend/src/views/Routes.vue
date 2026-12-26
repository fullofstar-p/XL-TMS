<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Trash2, Route as RouteIcon, ArrowRight, Gauge, ShieldAlert } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { loadAMap, AMAP_DEFAULT_CENTER } from '@/utils/amap'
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
const form = ref({
  name: '',
  fleet_id: undefined as number | undefined,
  origin_station_id: undefined as number | undefined,
  dest_station_id: undefined as number | undefined,
  distance_km: 35,
  est_duration_min: 60,
  speed_limit_kmh: 80,
  deviation_tolerance_m: 500,
})

async function loadAll() {
  const [rt, st] = await Promise.all([api.getRoutes(), api.getStations()])
  routes.value = rt
  stations.value = st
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

async function submitRoute() {
  if (!form.value.name.trim()) {
    ElMessage.warning('请输入线路名称')
    return
  }
  const orig = stations.value.find(s => s.id === form.value.origin_station_id)
  const dest = stations.value.find(s => s.id === form.value.dest_station_id)
  const poly = orig && dest ? [[orig.lng, orig.lat], [dest.lng, dest.lat]] : []
  await api.createRoute({ ...form.value, polyline_json: JSON.stringify(poly) })
  ElMessage.success('线路已创建')
  dialogVisible.value = false
  form.value.name = ''
  await loadAll()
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
          <p class="text-[11px] text-slate-400">基于真实车辆起止停留对自动提取</p>
        </div>
        <el-button type="primary" size="small" @click="dialogVisible = true">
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
              <div class="text-[11px] text-slate-400 font-mono mt-0.5">{{ r.code }} · {{ r.source === 'extracted' ? '轨迹自动提取' : '手动规划' }}</div>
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
        class="absolute top-4 left-4 z-10 bg-white/95 backdrop-blur border border-slate-200 rounded-2xl shadow-lg p-4 w-[310px] space-y-2.5"
      >
        <div class="font-extrabold text-[15px] text-slate-900">{{ selected.name }}</div>
        <div class="text-[12px] text-slate-500">绑定车队：{{ selected.fleet_name || '通用' }}</div>
        <div class="grid grid-cols-2 gap-2 text-[12px]">
          <div class="bg-slate-50 rounded-xl p-2">
            <div class="text-[10.5px] text-slate-400 flex items-center gap-1"><Gauge class="w-3 h-3" /> 限速阈值</div>
            <div class="font-bold text-slate-900 mt-0.5">{{ selected.speed_limit_kmh }} km/h</div>
          </div>
          <div class="bg-slate-50 rounded-xl p-2">
            <div class="text-[10.5px] text-slate-400 flex items-center gap-1"><ShieldAlert class="w-3 h-3" /> 偏航容差</div>
            <div class="font-bold text-red-600 mt-0.5">{{ selected.deviation_tolerance_m }} m</div>
          </div>
        </div>
      </div>
    </div>

    <el-dialog v-model="dialogVisible" title="新建运输线路" width="460px">
      <el-form label-width="96px">
        <el-form-item label="线路名称"><el-input v-model="form.name" placeholder="例：马驹桥 → 昌平分拨" /></el-form-item>
        <el-form-item label="主力车队">
          <el-select v-model="form.fleet_id" class="w-full">
            <el-option v-for="f in app.fleets" :key="f.id" :value="f.id" :label="f.name" />
          </el-select>
        </el-form-item>
        <el-form-item label="起点站点">
          <el-select v-model="form.origin_station_id" filterable class="w-full">
            <el-option v-for="s in stations" :key="s.id" :value="s.id" :label="s.name" />
          </el-select>
        </el-form-item>
        <el-form-item label="终点站点">
          <el-select v-model="form.dest_station_id" filterable class="w-full">
            <el-option v-for="s in stations" :key="s.id" :value="s.id" :label="s.name" />
          </el-select>
        </el-form-item>
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="限速(km/h)"><el-input-number v-model="form.speed_limit_kmh" :min="40" :max="120" class="w-full" /></el-form-item>
          <el-form-item label="偏航容差(m)"><el-input-number v-model="form.deviation_tolerance_m" :min="100" :max="3000" :step="100" class="w-full" /></el-form-item>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submitRoute">创建线路</el-button>
      </template>
    </el-dialog>
  </div>
</template>
