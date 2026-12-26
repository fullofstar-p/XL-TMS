<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Search, Plus, Navigation, Sparkles, Phone, ShieldCheck, FileSpreadsheet } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { STATE_META, fmtNum, shortTime } from '@/utils/format'

const router = useRouter()
const app = useAppStore()

const activeTab = ref<'vehicles' | 'drivers' | 'imports'>('vehicles')
const fleets = ref<any[]>([])
const vehicles = ref<any[]>([])
const drivers = ref<any[]>([])
const importLogs = ref<any[]>([])
const loading = ref(false)
const searchQ = ref('')
const selectedFleet = ref<number>(0)

const addVehVisible = ref(false)
const newVeh = ref({ fleet_id: 1, plate_no: '', vehicle_category: '', device_code: '', sim_card: '' })

const addDrvVisible = ref(false)
const newDrv = ref({ name: '', phone: '', license_no: '', license_type: 'A2', experience_years: 6 })

const filteredVehicles = computed(() => {
  const q = searchQ.value.trim().toLowerCase()
  return vehicles.value.filter(v => {
    if (selectedFleet.value && v.fleet_id !== selectedFleet.value) return false
    if (q && !v.plate_no.toLowerCase().includes(q) && !v.driver_name.toLowerCase().includes(q) && !v.device_code.includes(q)) return false
    return true
  })
})

const filteredDrivers = computed(() => {
  const q = searchQ.value.trim().toLowerCase()
  return drivers.value.filter(d => !q || d.name.toLowerCase().includes(q) || d.phone.includes(q) || (d.plate_no || '').toLowerCase().includes(q))
})

async function loadAll() {
  loading.value = true
  try {
    const [fl, ve, dr, lg] = await Promise.all([
      api.getFleets(),
      api.getVehicles(),
      api.getDrivers(),
      api.getImportLogs(),
    ])
    fleets.value = fl
    vehicles.value = ve
    drivers.value = dr
    importLogs.value = lg
    if (fl.length && !newVeh.value.fleet_id) newVeh.value.fleet_id = fl[0].id
  } finally {
    loading.value = false
  }
}

async function submitVehicle() {
  if (!newVeh.value.plate_no.trim()) {
    ElMessage.warning('请输入车牌号码')
    return
  }
  await api.createVehicle(newVeh.value)
  ElMessage.success('已添加车辆')
  addVehVisible.value = false
  newVeh.value.plate_no = ''
  await loadAll()
  app.loadMeta()
}

async function submitDriver() {
  if (!newDrv.value.name.trim()) {
    ElMessage.warning('请输入司机姓名')
    return
  }
  await api.createDriver(newDrv.value)
  ElMessage.success('已添加司机档案')
  addDrvVisible.value = false
  newDrv.value.name = ''
  await loadAll()
}

function goTrack(v: any) {
  app.selectedVehicleId = v.id
  router.push('/trajectory')
}

function goClean(v: any) {
  app.selectedVehicleId = v.id
  router.push('/cleaning')
}

watch(() => app.globalFleetId, v => {
  selectedFleet.value = v
})

onMounted(() => {
  selectedFleet.value = app.globalFleetId
  loadAll()
})
</script>

<template>
  <div class="h-full overflow-y-auto custom-scroll p-5 space-y-5" v-loading="loading">
    <!-- Fleet Cards -->
    <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-4">
      <div
        v-for="f in fleets"
        :key="f.id"
        @click="selectedFleet = selectedFleet === f.id ? 0 : f.id"
        :class="[
          'saas-card saas-card-hover p-4 cursor-pointer relative overflow-hidden',
          selectedFleet === f.id ? 'ring-2 ring-red-500 border-red-300' : '',
        ]"
      >
        <div class="absolute top-0 left-0 right-0 h-1" :style="{ backgroundColor: f.color }" />
        <div class="flex items-start justify-between gap-2">
          <div>
            <h3 class="text-[15px] font-extrabold text-slate-900">{{ f.name }}</h3>
            <p class="text-[11.5px] text-slate-500 mt-0.5">{{ f.vehicle_type }}</p>
          </div>
          <span class="px-2.5 py-1 rounded-full text-[12px] font-bold bg-slate-100 text-slate-800">{{ f.vehicle_count }} 辆</span>
        </div>
        <div class="grid grid-cols-3 gap-2 mt-4 pt-3 border-t border-slate-100 text-center">
          <div>
            <div class="text-[10.5px] text-slate-400">周期里程</div>
            <div class="text-[13.5px] font-bold text-slate-900 mt-0.5">{{ fmtNum(f.period_mileage, 0) }}</div>
          </div>
          <div>
            <div class="text-[10.5px] text-slate-400">待办告警</div>
            <div class="text-[13.5px] font-bold text-red-600 mt-0.5">{{ f.alert_count }}</div>
          </div>
          <div>
            <div class="text-[10.5px] text-slate-400">行驶中</div>
            <div class="text-[13.5px] font-bold text-emerald-600 mt-0.5">{{ f.moving_count }}</div>
          </div>
        </div>
      </div>
    </div>

    <!-- Main Table Card -->
    <div class="saas-card p-4 space-y-4">
      <div class="flex items-center justify-between flex-wrap gap-3">
        <div class="flex items-center gap-1 bg-slate-100 p-1 rounded-xl">
          <button
            @click="activeTab = 'vehicles'"
            :class="['px-3.5 py-1.5 rounded-lg text-[12.5px] font-semibold cursor-pointer transition-all', activeTab === 'vehicles' ? 'bg-white text-red-600 shadow-xs' : 'text-slate-600']"
          >
            车辆台账 ({{ filteredVehicles.length }})
          </button>
          <button
            @click="activeTab = 'drivers'"
            :class="['px-3.5 py-1.5 rounded-lg text-[12.5px] font-semibold cursor-pointer transition-all', activeTab === 'drivers' ? 'bg-white text-red-600 shadow-xs' : 'text-slate-600']"
          >
            司机档案 ({{ filteredDrivers.length }})
          </button>
          <button
            @click="activeTab = 'imports'"
            :class="['px-3.5 py-1.5 rounded-lg text-[12.5px] font-semibold cursor-pointer transition-all flex items-center gap-1', activeTab === 'imports' ? 'bg-white text-red-600 shadow-xs' : 'text-slate-600']"
          >
            <FileSpreadsheet class="w-3.5 h-3.5" /> 数据导入日志 ({{ importLogs.length }})
          </button>
        </div>

        <div class="flex items-center gap-2.5">
          <div class="relative">
            <Search class="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
            <input
              v-model="searchQ"
              type="text"
              placeholder="搜索车牌 / 司机 / 设备号"
              class="h-9 w-[220px] pl-8 pr-3 rounded-xl border border-slate-200 bg-slate-50 text-[12.5px] focus:outline-none focus:border-red-400 focus:bg-white"
            />
          </div>
          <el-button v-if="activeTab === 'vehicles'" type="primary" @click="addVehVisible = true">
            <Plus class="w-3.5 h-3.5 mr-1" /> 新增车辆
          </el-button>
          <el-button v-if="activeTab === 'drivers'" type="primary" @click="addDrvVisible = true">
            <Plus class="w-3.5 h-3.5 mr-1" /> 新增司机
          </el-button>
        </div>
      </div>

      <!-- Vehicles Table -->
      <el-table v-if="activeTab === 'vehicles'" :data="filteredVehicles" stripe size="small" class="w-full">
        <el-table-column prop="plate_no" label="车牌号" width="115" fixed>
          <template #default="{ row }">
            <span class="font-bold text-slate-900">{{ row.plate_no }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="fleet_name" label="所属车队" width="150">
          <template #default="{ row }">
            <span class="inline-flex items-center gap-1.5 text-[12px]">
              <i class="w-2 h-2 rounded-full" :style="{ backgroundColor: row.fleet_color }" />
              {{ row.fleet_name }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="96">
          <template #default="{ row }">
            <span
              class="px-2 py-0.5 rounded-full text-[11px] font-semibold"
              :style="{ backgroundColor: STATE_META[row.current_state]?.bg, color: STATE_META[row.current_state]?.text }"
            >
              {{ STATE_META[row.current_state]?.label || row.current_state }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="driver_name" label="绑定司机" width="95" />
        <el-table-column prop="period_mileage_km" label="周期里程(km)" width="115" sortable>
          <template #default="{ row }">{{ fmtNum(row.period_mileage_km, 1) }}</template>
        </el-table-column>
        <el-table-column prop="total_mileage_km" label="总里程表(km)" width="115" sortable>
          <template #default="{ row }">{{ fmtNum(row.total_mileage_km, 1) }}</template>
        </el-table-column>
        <el-table-column prop="max_speed" label="最高速" width="85" sortable>
          <template #default="{ row }">{{ fmtNum(row.max_speed, 1) }}</template>
        </el-table-column>
        <el-table-column label="轨迹点(留/原)" width="120">
          <template #default="{ row }">
            <span class="font-mono text-[11.5px]">{{ fmtNum(row.clean_point_count) }} / {{ fmtNum(row.raw_point_count) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="源格式" width="76">
          <template #default="{ row }">
            <span :class="['text-[10.5px] font-bold uppercase px-1.5 py-0.5 rounded', row.source_format === 'xls' ? 'bg-amber-50 text-amber-700' : 'bg-slate-100 text-slate-600']">
              {{ row.source_format }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="last_address" label="最新定位" min-width="220" show-overflow-tooltip />
        <el-table-column prop="pending_alerts" label="待处理告警" width="95" sortable>
          <template #default="{ row }">
            <span :class="row.pending_alerts > 0 ? 'font-bold text-red-600' : 'text-slate-400'">{{ row.pending_alerts }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="150" fixed="right">
          <template #default="{ row }">
            <div class="flex items-center gap-2">
              <button class="text-red-600 hover:text-red-700 font-semibold text-[12px] flex items-center gap-0.5 cursor-pointer" @click="goTrack(row)">
                <Navigation class="w-3 h-3" /> 轨迹
              </button>
              <button class="text-blue-600 hover:text-blue-700 font-semibold text-[12px] flex items-center gap-0.5 cursor-pointer" @click="goClean(row)">
                <Sparkles class="w-3 h-3" /> 清洗
              </button>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <!-- Drivers Table -->
      <el-table v-else-if="activeTab === 'drivers'" :data="filteredDrivers" stripe size="small" class="w-full">
        <el-table-column label="司机" width="140">
          <template #default="{ row }">
            <div class="flex items-center gap-2">
              <span class="w-7 h-7 rounded-full text-white text-[11px] font-bold flex items-center justify-center shrink-0" :style="{ backgroundColor: row.avatar_color }">
                {{ row.name?.slice(0, 1) }}
              </span>
              <span class="font-bold text-slate-900">{{ row.name }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="联系电话" width="135">
          <template #default="{ row }">
            <span class="font-mono text-[12px] flex items-center gap-1"><Phone class="w-3 h-3 text-slate-400" /> {{ row.phone }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="license_type" label="准驾车型" width="85" />
        <el-table-column prop="experience_years" label="驾龄(年)" width="85" />
        <el-table-column prop="plate_no" label="默认车辆" width="115">
          <template #default="{ row }"><span class="font-semibold">{{ row.plate_no || '未绑定' }}</span></template>
        </el-table-column>
        <el-table-column prop="fleet_name" label="所属车队" width="150" />
        <el-table-column prop="safety_score" label="安全评分" width="140" sortable>
          <template #default="{ row }">
            <div class="flex items-center gap-2">
              <ShieldCheck :class="['w-4 h-4', row.safety_score >= 90 ? 'text-emerald-500' : row.safety_score >= 80 ? 'text-amber-500' : 'text-red-500']" />
              <span class="font-bold">{{ fmtNum(row.safety_score, 1) }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="alert_count" label="累计告警" width="95" sortable />
        <el-table-column prop="license_no" label="从业/驾驶证号" min-width="180">
          <template #default="{ row }"><span class="font-mono text-[11.5px] text-slate-500">{{ row.license_no }}</span></template>
        </el-table-column>
      </el-table>

      <!-- Import Logs Table -->
      <el-table v-else :data="importLogs" stripe size="small" class="w-full">
        <el-table-column prop="plate_no" label="车牌号" width="110" />
        <el-table-column prop="fleet_name" label="车队" width="145" />
        <el-table-column prop="format" label="检测格式" width="90">
          <template #default="{ row }">
            <span :class="['text-[10.5px] font-bold uppercase px-1.5 py-0.5 rounded', row.format === 'xls' ? 'bg-amber-50 text-amber-700' : 'bg-blue-50 text-blue-700']">
              {{ row.format === 'xls' ? 'OLE2 XLS' : 'OOXML XLSX' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="row_count" label="解析行数" width="95" sortable />
        <el-table-column prop="status" label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.status === 'ok' ? 'success' : 'danger'" size="small">{{ row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="duration_ms" label="耗时(ms)" width="90" />
        <el-table-column prop="message" label="清洗与事件摘要" min-width="220" />
        <el-table-column prop="created_at" label="导入时间" width="120">
          <template #default="{ row }">{{ shortTime(row.created_at) }}</template>
        </el-table-column>
      </el-table>
    </div>

    <!-- Add Vehicle Dialog -->
    <el-dialog v-model="addVehVisible" title="新增车辆档案" width="420px">
      <el-form label-width="84px">
        <el-form-item label="所属车队">
          <el-select v-model="newVeh.fleet_id" class="w-full">
            <el-option v-for="f in fleets" :key="f.id" :value="f.id" :label="f.name" />
          </el-select>
        </el-form-item>
        <el-form-item label="车牌号码"><el-input v-model="newVeh.plate_no" placeholder="例：京A88888" /></el-form-item>
        <el-form-item label="车型描述"><el-input v-model="newVeh.vehicle_category" placeholder="例：新能源厢式货车" /></el-form-item>
        <el-form-item label="终端编码"><el-input v-model="newVeh.device_code" /></el-form-item>
        <el-form-item label="流量卡号"><el-input v-model="newVeh.sim_card" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="addVehVisible = false">取消</el-button>
        <el-button type="primary" @click="submitVehicle">保存</el-button>
      </template>
    </el-dialog>

    <!-- Add Driver Dialog -->
    <el-dialog v-model="addDrvVisible" title="新增司机档案" width="420px">
      <el-form label-width="84px">
        <el-form-item label="姓名"><el-input v-model="newDrv.name" /></el-form-item>
        <el-form-item label="联系电话"><el-input v-model="newDrv.phone" /></el-form-item>
        <el-form-item label="准驾车型">
          <el-select v-model="newDrv.license_type" class="w-full">
            <el-option value="A2" label="A2 牵引车" />
            <el-option value="B2" label="B2 大型货车" />
            <el-option value="C1" label="C1 轻型货车" />
          </el-select>
        </el-form-item>
        <el-form-item label="驾龄(年)"><el-input-number v-model="newDrv.experience_years" :min="1" :max="40" class="w-full" /></el-form-item>
        <el-form-item label="驾驶证号"><el-input v-model="newDrv.license_no" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="addDrvVisible = false">取消</el-button>
        <el-button type="primary" @click="submitDriver">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>
