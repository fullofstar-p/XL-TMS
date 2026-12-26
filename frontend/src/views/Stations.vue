<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, MapPin, Trash2, Radio, Clock, Truck } from 'lucide-vue-next'
import { api } from '@/api/client'
import { loadAMap, AMAP_DEFAULT_CENTER } from '@/utils/amap'
import { STATION_TYPE_META, fmtDuration, shortTime } from '@/utils/format'

const mapEl = ref<HTMLDivElement | null>(null)
let map: any = null
let AMapRef: any = null
let overlays: any[] = []

const stations = ref<any[]>([])
const selected = ref<any | null>(null)
const stops = ref<any[]>([])
const pickingOnMap = ref(false)
const dialogVisible = ref(false)

const form = ref({
  name: '',
  station_type: 'delivery',
  address: '',
  district: '',
  lng: AMAP_DEFAULT_CENTER[0],
  lat: AMAP_DEFAULT_CENTER[1],
  fence_radius_m: 350,
  dwell_threshold_min: 120,
  contact_name: '',
  contact_phone: '',
})

async function loadStations() {
  stations.value = await api.getStations()
  if (stations.value.length && !selected.value) selectStation(stations.value[0])
  else renderMap()
}

async function selectStation(s: any) {
  selected.value = s
  stops.value = await api.getStationStops(s.id)
  renderMap()
  if (map) {
    map.setZoomAndCenter(14, [s.lng, s.lat])
  }
}

function renderMap() {
  if (!map || !AMapRef) return
  if (overlays.length) {
    map.remove(overlays)
    overlays = []
  }

  stations.value.forEach(s => {
    const meta = STATION_TYPE_META[s.station_type] || STATION_TYPE_META.delivery
    const isSel = selected.value?.id === s.id

    const circle = new AMapRef.Circle({
      center: [s.lng, s.lat],
      radius: s.fence_radius_m || 300,
      strokeColor: meta.color,
      strokeWeight: isSel ? 2.5 : 1.5,
      strokeOpacity: isSel ? 0.95 : 0.45,
      fillColor: meta.color,
      fillOpacity: isSel ? 0.2 : 0.08,
      zIndex: isSel ? 60 : 30,
    })
    overlays.push(circle)

    const mk = new AMapRef.Marker({
      position: [s.lng, s.lat],
      content: `<div class="xl-station-marker ${meta.cls}" style="${isSel ? 'transform:scale(1.1);outline:3px solid rgba(220,38,38,0.28);' : ''}">${s.station_type === 'hub' ? '★ ' : ''}${s.name}</div>`,
      anchor: 'bottom-center',
      zIndex: isSel ? 120 : 80,
    })
    mk.on('click', () => selectStation(s))
    overlays.push(mk)
  })

  if (overlays.length) map.add(overlays)
}

function startPick() {
  pickingOnMap.value = true
  ElMessage.info('请在右侧高德地图上点击以拾取新站点坐标')
}

async function submitStation() {
  if (!form.value.name.trim()) {
    ElMessage.warning('请输入站点名称')
    return
  }
  await api.createStation(form.value)
  ElMessage.success('配送站点已新增')
  dialogVisible.value = false
  form.value.name = ''
  await loadStations()
}

async function removeStation(s: any) {
  await ElMessageBox.confirm(`确认删除站点「${s.name}」？`, '删除确认', { type: 'warning' })
  await api.deleteStation(s.id)
  ElMessage.success('已删除')
  if (selected.value?.id === s.id) {
    selected.value = null
    stops.value = []
  }
  await loadStations()
}

onMounted(async () => {
  try {
    AMapRef = await loadAMap()
    if (mapEl.value) {
      map = new AMapRef.Map(mapEl.value, {
        zoom: 11,
        center: AMAP_DEFAULT_CENTER,
        mapStyle: 'amap://styles/whitesmoke',
        resizeEnable: true,
      })
      map.addControl(new AMapRef.Scale())
      map.addControl(new AMapRef.ToolBar({ position: { right: '16px', top: '16px' } }))
      map.on('click', (e: any) => {
        if (!pickingOnMap.value) return
        form.value.lng = Number(e.lnglat.getLng().toFixed(6))
        form.value.lat = Number(e.lnglat.getLat().toFixed(6))
        pickingOnMap.value = false
        dialogVisible.value = true
      })
    }
  } catch {}
  await loadStations()
})

onBeforeUnmount(() => map?.destroy())
</script>

<template>
  <div class="h-full flex overflow-hidden">
    <!-- Left Station List -->
    <div class="w-[348px] shrink-0 bg-white border-r border-[#e5e8ef] flex flex-col min-h-0">
      <div class="p-3.5 border-b border-[#eef0f5] flex items-center justify-between gap-2">
        <div>
          <h3 class="text-[14px] font-bold text-slate-900">站点与电子围栏 ({{ stations.length }})</h3>
          <p class="text-[11px] text-slate-400">停留热点聚类发现 + 手动选点维护</p>
        </div>
        <div class="flex gap-1.5">
          <el-button size="small" @click="startPick">选点</el-button>
          <el-button type="primary" size="small" @click="dialogVisible = true">
            <Plus class="w-3.5 h-3.5" />
          </el-button>
        </div>
      </div>

      <div class="flex-1 overflow-y-auto custom-scroll p-2.5 space-y-2">
        <div
          v-for="s in stations"
          :key="s.id"
          @click="selectStation(s)"
          :class="[
            'p-3 rounded-xl border cursor-pointer transition-all space-y-1.5',
            selected?.id === s.id ? 'border-red-500 bg-red-50/40 shadow-xs' : 'border-slate-200/80 hover:border-slate-300',
          ]"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-1.5 min-w-0">
              <span
                class="text-[10px] font-bold px-1.5 py-0.5 rounded text-white shrink-0"
                :style="{ backgroundColor: STATION_TYPE_META[s.station_type]?.color || '#0f172a' }"
              >
                {{ STATION_TYPE_META[s.station_type]?.label || '网点' }}
              </span>
              <span class="font-bold text-[12.5px] text-slate-900 truncate">{{ s.name }}</span>
            </div>
            <button class="p-1 rounded hover:bg-red-100 text-slate-400 hover:text-red-600 cursor-pointer" @click.stop="removeStation(s)">
              <Trash2 class="w-3.5 h-3.5" />
            </button>
          </div>
          <div class="text-[11px] text-slate-500 truncate flex items-center gap-1">
            <MapPin class="w-3 h-3 shrink-0 text-slate-400" /> {{ s.address }}
          </div>
          <div class="flex items-center justify-between text-[11px] text-slate-500 pt-1 border-t border-slate-100">
            <span class="flex items-center gap-1"><Radio class="w-3 h-3 text-blue-500" /> 围栏 {{ s.fence_radius_m }}m</span>
            <span class="flex items-center gap-1"><Truck class="w-3 h-3 text-emerald-500" /> {{ s.vehicle_count }}车 / {{ s.visit_count }}次</span>
            <span class="flex items-center gap-1"><Clock class="w-3 h-3 text-amber-500" /> 均{{ fmtDuration(s.avg_dwell_min) }}</span>
          </div>
        </div>
      </div>
    </div>

    <!-- Map + Stop Detail Drawer -->
    <div class="flex-1 flex flex-col min-w-0 overflow-hidden">
      <div class="flex-1 relative bg-slate-100 min-h-0">
        <div ref="mapEl" class="w-full h-full" />
        <div
          v-if="pickingOnMap"
          class="absolute top-4 left-1/2 -translate-x-1/2 z-20 bg-red-600 text-white px-4 py-2 rounded-full shadow-lg text-[12.5px] font-bold"
        >
          正在地图选点模式：请点击目标位置
        </div>
      </div>

      <!-- Recent Visits Panel -->
      <div v-if="selected" class="h-[220px] shrink-0 bg-white border-t border-[#e5e8ef] p-4 flex flex-col">
        <div class="flex items-center justify-between mb-2">
          <div class="font-bold text-[13.5px] text-slate-900">
            {{ selected.name }} · 最近进站停留明细 ({{ stops.length }})
          </div>
          <div class="text-[11.5px] text-slate-500">
            坐标：<span class="font-mono">{{ selected.lng }}, {{ selected.lat }}</span> · 联系人：{{ selected.contact_name }} {{ selected.contact_phone }}
          </div>
        </div>
        <div class="flex-1 overflow-y-auto custom-scroll">
          <el-table :data="stops" size="small" stripe>
            <el-table-column prop="plate_no" label="车牌号" width="110" />
            <el-table-column label="进站时间" width="140">
              <template #default="{ row }">{{ shortTime(row.start_time) }}</template>
            </el-table-column>
            <el-table-column label="出站时间" width="140">
              <template #default="{ row }">{{ shortTime(row.end_time) }}</template>
            </el-table-column>
            <el-table-column label="停留时长" width="120">
              <template #default="{ row }"><span class="font-semibold text-amber-700">{{ fmtDuration(row.duration_min) }}</span></template>
            </el-table-column>
            <el-table-column prop="point_count" label="采样点" width="85" />
            <el-table-column prop="address" label="具体位置" min-width="220" show-overflow-tooltip />
          </el-table>
        </div>
      </div>
    </div>

    <el-dialog v-model="dialogVisible" title="新增配送站点 / 电子围栏" width="460px">
      <el-form label-width="92px">
        <el-form-item label="站点名称"><el-input v-model="form.name" placeholder="例：顺义空港前置仓" /></el-form-item>
        <el-form-item label="站点类型">
          <el-select v-model="form.station_type" class="w-full">
            <el-option value="hub" label="核心枢纽" />
            <el-option value="transfer" label="中转分拨" />
            <el-option value="delivery" label="配送网点" />
          </el-select>
        </el-form-item>
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="经度(GCJ)"><el-input-number v-model="form.lng" :precision="6" :controls="false" class="w-full" /></el-form-item>
          <el-form-item label="纬度(GCJ)"><el-input-number v-model="form.lat" :precision="6" :controls="false" class="w-full" /></el-form-item>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="围栏半径(m)"><el-input-number v-model="form.fence_radius_m" :min="100" :max="5000" :step="50" class="w-full" /></el-form-item>
          <el-form-item label="超时阈值(分)"><el-input-number v-model="form.dwell_threshold_min" :min="15" :max="1440" class="w-full" /></el-form-item>
        </div>
        <el-form-item label="详细地址"><el-input v-model="form.address" /></el-form-item>
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="联系人"><el-input v-model="form.contact_name" /></el-form-item>
          <el-form-item label="电话"><el-input v-model="form.contact_phone" /></el-form-item>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submitStation">保存站点</el-button>
      </template>
    </el-dialog>
  </div>
</template>
