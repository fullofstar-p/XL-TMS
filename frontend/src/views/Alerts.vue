<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Search, Navigation, ShieldAlert, CheckCircle2 } from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { ALERT_CAT_META, ALERT_STATUS_META, SEVERITY_META, fmtNum, shortTime } from '@/utils/format'

const router = useRouter()
const app = useAppStore()

const loading = ref(false)
const items = ref<any[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const statusFilter = ref('all')
const severityFilter = ref('all')
const categoryFilter = ref('all')
const searchQ = ref('')

const stats = ref<any>({ status_counts: {}, severity_counts: {}, driver_ranking: [] })

const handleVisible = ref(false)
const currentAlert = ref<any | null>(null)
const handleForm = ref({ status: 'resolved', handle_note: '已联系司机核实并完成安全宣贯', handled_by: '值班调度员' })

async function loadStats() {
  stats.value = await api.getAlertStats()
}

async function loadAlerts() {
  loading.value = true
  try {
    const res = await api.getAlerts({
      status: statusFilter.value,
      severity: severityFilter.value,
      category: categoryFilter.value,
      fleet_id: app.globalFleetId || undefined,
      vehicle_id: app.selectedVehicleId || undefined,
      q: searchQ.value.trim() || undefined,
      page: page.value,
      page_size: pageSize.value,
    })
    items.value = res.items || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

function openHandle(row: any) {
  currentAlert.value = row
  handleForm.value.status = row.status === 'pending' ? 'resolved' : row.status
  handleForm.value.handle_note = row.handle_note || '已电话联系司机确认，风险解除'
  handleVisible.value = true
}

async function submitHandle() {
  if (!currentAlert.value) return
  await api.handleAlert(currentAlert.value.id, handleForm.value)
  ElMessage.success('告警处置状态已更新')
  handleVisible.value = false
  await Promise.all([loadAlerts(), loadStats(), app.refreshAlertBadge()])
}

function locateOnMap(row: any) {
  app.selectedVehicleId = row.vehicle_id
  app.focusAlertCoords = { lng: row.lng, lat: row.lat, vehicle_id: row.vehicle_id, occurred_at: row.occurred_at, title: row.title }
  router.push('/trajectory')
}

watch([statusFilter, severityFilter, categoryFilter, () => app.globalFleetId], () => {
  page.value = 1
  loadAlerts()
})

onMounted(() => {
  loadStats()
  loadAlerts()
})
</script>

<template>
  <div class="h-full overflow-y-auto custom-scroll p-5 space-y-5">
    <!-- Top Stats Cards -->
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-4">
      <div class="saas-card p-4 cursor-pointer" @click="statusFilter = 'pending'">
        <div class="text-[12px] text-slate-500">待处理告警</div>
        <div class="text-[28px] font-extrabold text-red-600 mt-1">{{ fmtNum(stats.status_counts?.pending) }}</div>
        <div class="text-[11px] text-slate-400 mt-1">严重 {{ fmtNum(stats.severity_counts?.critical) }} · 警告 {{ fmtNum(stats.severity_counts?.warning) }}</div>
      </div>
      <div class="saas-card p-4 cursor-pointer" @click="statusFilter = 'processing'">
        <div class="text-[12px] text-slate-500">处置跟进中</div>
        <div class="text-[28px] font-extrabold text-amber-600 mt-1">{{ fmtNum(stats.status_counts?.processing) }}</div>
        <div class="text-[11px] text-slate-400 mt-1">需持续关注司机响应</div>
      </div>
      <div class="saas-card p-4 cursor-pointer" @click="statusFilter = 'resolved'">
        <div class="text-[12px] text-slate-500">已闭环归档</div>
        <div class="text-[28px] font-extrabold text-emerald-600 mt-1">{{ fmtNum(stats.status_counts?.resolved) }}</div>
        <div class="text-[11px] text-slate-400 mt-1">含处置记录与责任人</div>
      </div>
      <div class="saas-card p-4 cursor-pointer" @click="statusFilter = 'all'">
        <div class="text-[12px] text-slate-500">全部告警总量</div>
        <div class="text-[28px] font-extrabold text-slate-900 mt-1">
          {{ fmtNum((stats.status_counts?.pending || 0) + (stats.status_counts?.processing || 0) + (stats.status_counts?.resolved || 0) + (stats.status_counts?.ignored || 0)) }}
        </div>
        <div class="text-[11px] text-slate-400 mt-1">融合原生报警与规则引擎</div>
      </div>
    </div>

    <div class="grid grid-cols-1 xl:grid-cols-12 gap-4">
      <!-- Alert List -->
      <div class="saas-card p-4 xl:col-span-9 space-y-3" v-loading="loading">
        <div class="flex items-center justify-between flex-wrap gap-2">
          <div class="flex items-center gap-2 flex-wrap">
            <el-select v-model="statusFilter" class="w-[115px]" size="default">
              <el-option value="all" label="全部状态" />
              <el-option value="pending" label="待处理" />
              <el-option value="processing" label="处理中" />
              <el-option value="resolved" label="已闭环" />
              <el-option value="ignored" label="已忽略" />
            </el-select>
            <el-select v-model="severityFilter" class="w-[110px]" size="default">
              <el-option value="all" label="全部级别" />
              <el-option value="critical" label="严重" />
              <el-option value="warning" label="警告" />
              <el-option value="info" label="提示" />
            </el-select>
            <el-select v-model="categoryFilter" class="w-[135px]" size="default">
              <el-option value="all" label="全部类型" />
              <el-option v-for="(label, key) in ALERT_CAT_META" :key="key" :value="key" :label="label" />
            </el-select>
            <button
              v-if="app.selectedVehicleId"
              class="text-[11.5px] px-2.5 py-1 rounded-lg bg-red-50 text-red-600 font-semibold cursor-pointer"
              @click="app.selectedVehicleId = 0; loadAlerts()"
            >
              清除车辆过滤 ×
            </button>
          </div>
          <div class="relative">
            <Search class="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
            <input
              v-model="searchQ"
              type="text"
              placeholder="搜车牌 / 司机 / 地址"
              class="h-9 w-[200px] pl-8 pr-3 rounded-xl border border-slate-200 bg-slate-50 text-[12.5px] focus:outline-none focus:border-red-400 focus:bg-white"
              @keyup.enter="page = 1; loadAlerts()"
            />
          </div>
        </div>

        <el-table :data="items" stripe size="small">
          <el-table-column label="级别" width="72">
            <template #default="{ row }">
              <span
                class="px-2 py-0.5 rounded text-[11px] font-bold"
                :style="{ backgroundColor: SEVERITY_META[row.severity]?.bg, color: SEVERITY_META[row.severity]?.color }"
              >
                {{ SEVERITY_META[row.severity]?.label }}
              </span>
            </template>
          </el-table-column>
          <el-table-column label="车牌 / 司机" width="135">
            <template #default="{ row }">
              <div class="font-bold text-slate-900">{{ row.plate_no }}</div>
              <div class="text-[11px] text-slate-400">{{ row.driver_name }} · {{ row.fleet_name }}</div>
            </template>
          </el-table-column>
          <el-table-column label="告警类型与内容" min-width="240">
            <template #default="{ row }">
              <div class="font-semibold text-slate-800">{{ row.title }}</div>
              <div class="text-[11px] text-slate-500 truncate">{{ row.content }}</div>
            </template>
          </el-table-column>
          <el-table-column label="发生时间" width="120">
            <template #default="{ row }"><span class="font-mono text-[11.5px]">{{ shortTime(row.occurred_at) }}</span></template>
          </el-table-column>
          <el-table-column label="状态" width="84">
            <template #default="{ row }">
              <el-tag :type="ALERT_STATUS_META[row.status]?.type as any" size="small">
                {{ ALERT_STATUS_META[row.status]?.label || row.status }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="操作" width="140" fixed="right">
            <template #default="{ row }">
              <div class="flex items-center gap-2">
                <button class="text-blue-600 hover:text-blue-700 font-semibold text-[12px] flex items-center gap-0.5 cursor-pointer" @click="locateOnMap(row)">
                  <Navigation class="w-3 h-3" /> 定位
                </button>
                <button class="text-red-600 hover:text-red-700 font-semibold text-[12px] flex items-center gap-0.5 cursor-pointer" @click="openHandle(row)">
                  <CheckCircle2 class="w-3 h-3" /> 处置
                </button>
              </div>
            </template>
          </el-table-column>
        </el-table>

        <div class="flex justify-end pt-2">
          <el-pagination
            v-model:current-page="page"
            :page-size="pageSize"
            :total="total"
            layout="total, prev, pager, next"
            background
            @current-change="loadAlerts"
          />
        </div>
      </div>

      <!-- Driver Ranking -->
      <div class="saas-card p-4 xl:col-span-3 space-y-3">
        <div class="flex items-center gap-1.5">
          <ShieldAlert class="w-4 h-4 text-red-600" />
          <h3 class="text-[14px] font-bold text-slate-900">车辆/司机告警排行</h3>
        </div>
        <div class="space-y-2">
          <div
            v-for="(it, idx) in stats.driver_ranking"
            :key="it.vehicle_id"
            @click="app.selectedVehicleId = it.vehicle_id; page = 1; loadAlerts()"
            class="p-2.5 rounded-xl bg-slate-50 hover:bg-red-50/50 border border-slate-200/70 cursor-pointer transition-all flex items-center gap-2.5"
          >
            <span
              :class="[
                'w-6 h-6 rounded-lg text-[11px] font-extrabold flex items-center justify-center shrink-0',
                idx < 3 ? 'bg-red-600 text-white' : 'bg-slate-200 text-slate-600',
              ]"
            >
              {{ idx + 1 }}
            </span>
            <div class="min-w-0 flex-1">
              <div class="font-bold text-[12.5px] text-slate-900 truncate">{{ it.plate_no }} · {{ it.driver_name }}</div>
              <div class="text-[10.5px] text-slate-400 truncate">{{ it.fleet_name }} · 安全分 {{ fmtNum(it.safety_score, 1) }}</div>
            </div>
            <div class="text-right shrink-0">
              <div class="text-[13px] font-extrabold text-red-600">{{ it.total }}</div>
              <div class="text-[10px] text-slate-400">严{{ it.critical }}</div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <el-dialog v-model="handleVisible" title="告警处置闭环" width="440px">
      <div v-if="currentAlert" class="space-y-3 mb-4 bg-slate-50 p-3 rounded-xl text-[12px]">
        <div class="font-bold text-slate-900">{{ currentAlert.plate_no }} · {{ currentAlert.title }}</div>
        <div class="text-slate-500">{{ currentAlert.content }}</div>
        <div class="text-slate-400 font-mono">{{ currentAlert.occurred_at }} · {{ currentAlert.address }}</div>
      </div>
      <el-form label-width="80px">
        <el-form-item label="处置状态">
          <el-select v-model="handleForm.status" class="w-full">
            <el-option value="processing" label="处理中" />
            <el-option value="resolved" label="已闭环" />
            <el-option value="ignored" label="误报 / 忽略" />
          </el-select>
        </el-form-item>
        <el-form-item label="处置人">
          <el-input v-model="handleForm.handled_by" />
        </el-form-item>
        <el-form-item label="处置说明">
          <el-input v-model="handleForm.handle_note" type="textarea" :rows="3" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="handleVisible = false">取消</el-button>
        <el-button type="primary" @click="submitHandle">提交处置</el-button>
      </template>
    </el-dialog>
  </div>
</template>
