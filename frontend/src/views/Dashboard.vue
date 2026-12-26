<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import * as echarts from 'echarts'
import { ElMessage } from 'element-plus'
import {
  Truck,
  Route as RouteIcon,
  MapPin,
  AlertTriangle,
  Sparkles,
  Gauge,
  Plus,
  ArrowRight,
  ChevronRight,
} from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { ALERT_CAT_META, ORDER_STATUS_META, SEVERITY_META, fmtNum, shortTime } from '@/utils/format'

const router = useRouter()
const app = useAppStore()

const loading = ref(false)
const overview = ref<any>({
  kpi: {},
  fleets: [],
  daily_trend: [],
  hourly: [],
  order_counts: {},
  alert_cats: [],
  recent_alerts: [],
})
const orders = ref<any[]>([])

const trendChartEl = ref<HTMLDivElement | null>(null)
const hourlyChartEl = ref<HTMLDivElement | null>(null)
const fleetChartEl = ref<HTMLDivElement | null>(null)
let trendChart: echarts.ECharts | null = null
let hourlyChart: echarts.ECharts | null = null
let fleetChart: echarts.ECharts | null = null

const orderDialogVisible = ref(false)
const newOrder = ref({
  vehicle_id: undefined as number | undefined,
  origin_name: '北京祥龙物流马驹桥枢纽',
  dest_name: '',
  cargo_name: '',
  weight_tons: 8.5,
  priority: 'normal',
  status: 'pending',
  remark: '',
})

const kanbanCols = [
  { key: 'pending', title: '待派发', accent: '#64748b' },
  { key: 'in_transit', title: '运输中', accent: '#2563eb' },
  { key: 'delivered', title: '已到达', accent: '#059669' },
  { key: 'exception', title: '异常预警', accent: '#dc2626' },
]

const ordersByCol = computed(() => {
  const m: Record<string, any[]> = { pending: [], in_transit: [], delivered: [], exception: [] }
  for (const o of orders.value) {
    if (!m[o.status]) m[o.status] = []
    m[o.status].push(o)
  }
  return m
})

async function loadData() {
  loading.value = true
  try {
    const [ov, od] = await Promise.all([
      api.getDashboardOverview(app.globalFleetId || undefined),
      api.getOrders(),
    ])
    overview.value = ov
    orders.value = od
    await nextTick()
    renderCharts()
  } finally {
    loading.value = false
  }
}

function renderCharts() {
  // 1. Daily trend chart (Mileage + Alerts)
  if (trendChartEl.value) {
    if (!trendChart) trendChart = echarts.init(trendChartEl.value)
    const dates = overview.value.daily_trend.map((d: any) => d.date.slice(5))
    const dist = overview.value.daily_trend.map((d: any) => d.distance_km)
    const alerts = overview.value.daily_trend.map((d: any) => d.alert_count)
    trendChart.setOption({
      tooltip: { trigger: 'axis', backgroundColor: '#0f172a', borderWidth: 0, textStyle: { color: '#fff', fontSize: 12 } },
      legend: { right: 8, top: 0, textStyle: { fontSize: 11, color: '#64748b' } },
      grid: { left: 48, right: 42, top: 30, bottom: 26 },
      xAxis: { type: 'category', data: dates, axisLine: { lineStyle: { color: '#e2e8f0' } }, axisLabel: { color: '#64748b', fontSize: 11 } },
      yAxis: [
        { type: 'value', name: 'km', nameTextStyle: { color: '#94a3b8', fontSize: 10 }, splitLine: { lineStyle: { color: '#f1f5f9' } }, axisLabel: { color: '#64748b', fontSize: 10 } },
        { type: 'value', name: '告警', nameTextStyle: { color: '#94a3b8', fontSize: 10 }, splitLine: { show: false }, axisLabel: { color: '#94a3b8', fontSize: 10 } },
      ],
      series: [
        {
          name: '日行驶里程 (km)',
          type: 'bar',
          barMaxWidth: 26,
          data: dist,
          itemStyle: { borderRadius: [6, 6, 0, 0], color: '#dc2626' },
        },
        {
          name: '告警次数',
          type: 'line',
          yAxisIndex: 1,
          data: alerts,
          smooth: true,
          symbolSize: 6,
          lineStyle: { width: 2.5, color: '#f59e0b' },
          itemStyle: { color: '#f59e0b' },
        },
      ],
    })
  }

  // 2. Hourly active vehicles
  if (hourlyChartEl.value) {
    if (!hourlyChart) hourlyChart = echarts.init(hourlyChartEl.value)
    const hrs = overview.value.hourly.map((h: any) => h.hour)
    const acts = overview.value.hourly.map((h: any) => h.active)
    hourlyChart.setOption({
      tooltip: { trigger: 'axis', backgroundColor: '#0f172a', borderWidth: 0, textStyle: { color: '#fff', fontSize: 12 } },
      grid: { left: 36, right: 16, top: 24, bottom: 26 },
      xAxis: { type: 'category', data: hrs, axisLine: { lineStyle: { color: '#e2e8f0' } }, axisLabel: { color: '#64748b', fontSize: 10 } },
      yAxis: { type: 'value', splitLine: { lineStyle: { color: '#f1f5f9' } }, axisLabel: { color: '#64748b', fontSize: 10 } },
      series: [
        {
          name: '活跃出车数',
          type: 'line',
          data: acts,
          smooth: 0.35,
          symbol: 'none',
          lineStyle: { width: 2.5, color: '#2563eb' },
          areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
              { offset: 0, color: 'rgba(37,99,235,0.22)' },
              { offset: 1, color: 'rgba(37,99,235,0.01)' },
            ]),
          },
        },
      ],
    })
  }

  // 3. Fleet mileage donut
  if (fleetChartEl.value) {
    if (!fleetChart) fleetChart = echarts.init(fleetChartEl.value)
    const data = overview.value.fleets.map((f: any) => ({
      name: f.name,
      value: Math.round(f.period_mileage),
      itemStyle: { color: f.color },
    }))
    fleetChart.setOption({
      tooltip: { trigger: 'item', formatter: '{b}: {c} km ({d}%)', backgroundColor: '#0f172a', borderWidth: 0, textStyle: { color: '#fff', fontSize: 12 } },
      legend: { bottom: 0, itemWidth: 10, itemHeight: 10, textStyle: { fontSize: 11, color: '#475569' } },
      series: [
        {
          name: '周里程',
          type: 'pie',
          radius: ['48%', '74%'],
          center: ['50%', '43%'],
          label: { show: false },
          itemStyle: { borderColor: '#fff', borderWidth: 2 },
          data,
        },
      ],
    })
  }
}

async function advanceOrder(o: any) {
  const nextMap: Record<string, string> = { pending: 'in_transit', in_transit: 'delivered', exception: 'in_transit' }
  const next = nextMap[o.status]
  if (!next) return
  await api.updateOrder(o.id, { ...o, status: next, progress_pct: next === 'delivered' ? 100 : Math.max(o.progress_pct, 45) })
  ElMessage.success(`运单 ${o.order_no} 已流转至「${ORDER_STATUS_META[next]?.label}」`)
  loadData()
}

async function submitOrder() {
  if (!newOrder.value.dest_name || !newOrder.value.cargo_name) {
    ElMessage.warning('请填写目的地与货物名称')
    return
  }
  await api.createOrder(newOrder.value)
  ElMessage.success('已创建调度运单')
  orderDialogVisible.value = false
  newOrder.value.dest_name = ''
  newOrder.value.cargo_name = ''
  loadData()
}

function goAlert(a: any) {
  app.selectedVehicleId = a.vehicle_id
  app.focusAlertCoords = { lng: a.lng, lat: a.lat, vehicle_id: a.vehicle_id, occurred_at: a.occurred_at, title: a.title }
  router.push('/trajectory')
}

function onResize() {
  trendChart?.resize()
  hourlyChart?.resize()
  fleetChart?.resize()
}

watch(() => app.globalFleetId, () => loadData())

onMounted(() => {
  loadData()
  window.addEventListener('resize', onResize)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  trendChart?.dispose()
  hourlyChart?.dispose()
  fleetChart?.dispose()
})
</script>

<template>
  <div class="h-full overflow-y-auto custom-scroll p-5 space-y-5" v-loading="loading">
    <!-- KPI Row -->
    <div class="grid grid-cols-2 lg:grid-cols-3 xl:grid-cols-6 gap-4">
      <div class="saas-card saas-card-hover p-4 cursor-pointer" @click="router.push('/fleet')">
        <div class="flex items-center justify-between">
          <span class="text-[12px] font-medium text-slate-500">接入车辆总数</span>
          <div class="w-8 h-8 rounded-lg bg-red-50 text-red-600 flex items-center justify-center"><Truck class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-slate-900 mt-2 leading-none">{{ fmtNum(overview.kpi.total_vehicles) }}</div>
        <div class="text-[11px] text-slate-400 mt-2">
          行驶 <b class="text-emerald-600">{{ overview.kpi.moving_vehicles || 0 }}</b> · 停放 {{ overview.kpi.parked_vehicles || 0 }}
        </div>
      </div>

      <div class="saas-card saas-card-hover p-4 cursor-pointer" @click="router.push('/dispatch')">
        <div class="flex items-center justify-between">
          <span class="text-[12px] font-medium text-slate-500">周期总里程</span>
          <div class="w-8 h-8 rounded-lg bg-blue-50 text-blue-600 flex items-center justify-center"><Gauge class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-slate-900 mt-2 leading-none">{{ fmtNum(overview.kpi.total_period_mileage, 0) }}</div>
        <div class="text-[11px] text-slate-400 mt-2">单位 km · 均速 {{ fmtNum(overview.kpi.avg_moving_speed, 1) }} km/h</div>
      </div>

      <div class="saas-card saas-card-hover p-4 cursor-pointer" @click="router.push('/cleaning')">
        <div class="flex items-center justify-between">
          <span class="text-[12px] font-medium text-slate-500">轨迹清洗保留率</span>
          <div class="w-8 h-8 rounded-lg bg-emerald-50 text-emerald-600 flex items-center justify-center"><Sparkles class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-slate-900 mt-2 leading-none">{{ overview.kpi.clean_keep_rate || 0 }}%</div>
        <div class="text-[11px] text-slate-400 mt-2">原始 {{ fmtNum(overview.kpi.total_raw_points) }} 点</div>
      </div>

      <div class="saas-card saas-card-hover p-4 cursor-pointer" @click="router.push('/stations')">
        <div class="flex items-center justify-between">
          <span class="text-[12px] font-medium text-slate-500">配送枢纽/站点</span>
          <div class="w-8 h-8 rounded-lg bg-indigo-50 text-indigo-600 flex items-center justify-center"><MapPin class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-slate-900 mt-2 leading-none">{{ fmtNum(overview.kpi.total_stations) }}</div>
        <div class="text-[11px] text-slate-400 mt-2">由停留热点自动聚类生成</div>
      </div>

      <div class="saas-card saas-card-hover p-4 cursor-pointer" @click="router.push('/routes')">
        <div class="flex items-center justify-between">
          <span class="text-[12px] font-medium text-slate-500">活跃干配线路</span>
          <div class="w-8 h-8 rounded-lg bg-amber-50 text-amber-600 flex items-center justify-center"><RouteIcon class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-slate-900 mt-2 leading-none">{{ fmtNum(overview.kpi.total_routes) }}</div>
        <div class="text-[11px] text-slate-400 mt-2">支持偏航容差与限速监测</div>
      </div>

      <div class="saas-card saas-card-hover p-4 cursor-pointer" @click="router.push('/alerts')">
        <div class="flex items-center justify-between">
          <span class="text-[12px] font-medium text-slate-500">待处置司机告警</span>
          <div class="w-8 h-8 rounded-lg bg-rose-50 text-rose-600 flex items-center justify-center"><AlertTriangle class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-red-600 mt-2 leading-none">{{ fmtNum(overview.kpi.pending_alerts) }}</div>
        <div class="text-[11px] text-slate-400 mt-2">严重告警 <b class="text-red-600">{{ overview.kpi.critical_alerts || 0 }}</b> 条</div>
      </div>
    </div>

    <!-- Charts Row -->
    <div class="grid grid-cols-1 xl:grid-cols-12 gap-4">
      <div class="saas-card p-4 xl:col-span-5">
        <div class="flex items-center justify-between mb-1">
          <div>
            <h3 class="text-[14.5px] font-bold text-slate-900">每日行驶里程与告警趋势</h3>
            <p class="text-[11.5px] text-slate-400">2026.01.01 - 01.07 运营活跃度</p>
          </div>
        </div>
        <div ref="trendChartEl" class="h-[240px] w-full" />
      </div>

      <div class="saas-card p-4 xl:col-span-4">
        <div class="mb-1">
          <h3 class="text-[14.5px] font-bold text-slate-900">24 小时活跃出车分布</h3>
          <p class="text-[11.5px] text-slate-400">按小时统计速度 &gt; 2 km/h 车辆数</p>
        </div>
        <div ref="hourlyChartEl" class="h-[240px] w-full" />
      </div>

      <div class="saas-card p-4 xl:col-span-3">
        <div class="mb-1">
          <h3 class="text-[14.5px] font-bold text-slate-900">车队里程贡献占比</h3>
          <p class="text-[11.5px] text-slate-400">四大车队周累计里程对比</p>
        </div>
        <div ref="fleetChartEl" class="h-[240px] w-full" />
      </div>
    </div>

    <!-- Kanban + Recent Alerts Row -->
    <div class="grid grid-cols-1 xl:grid-cols-12 gap-4">
      <!-- Dispatch Kanban -->
      <div class="saas-card p-4 xl:col-span-8 flex flex-col">
        <div class="flex items-center justify-between mb-3">
          <div>
            <h3 class="text-[14.5px] font-bold text-slate-900">运单调度工作看板</h3>
            <p class="text-[11.5px] text-slate-400">点击卡片操作按钮快速流转运单状态</p>
          </div>
          <el-button type="primary" size="small" @click="orderDialogVisible = true">
            <Plus class="w-3.5 h-3.5 mr-1" /> 新建运单
          </el-button>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-3 flex-1">
          <div
            v-for="col in kanbanCols"
            :key="col.key"
            class="bg-slate-50/90 border border-slate-200/70 rounded-xl p-2.5 flex flex-col gap-2 min-h-[280px]"
          >
            <div class="flex items-center justify-between px-1">
              <span class="text-[12px] font-bold text-slate-700 flex items-center gap-1.5">
                <i class="w-2 h-2 rounded-full" :style="{ backgroundColor: col.accent }" />
                {{ col.title }}
              </span>
              <span class="text-[11px] font-bold text-slate-500 bg-white px-2 py-0.5 rounded-full border border-slate-200">
                {{ ordersByCol[col.key]?.length || 0 }}
              </span>
            </div>

            <div class="space-y-2 overflow-y-auto custom-scroll max-h-[340px] pr-0.5">
              <div
                v-for="o in ordersByCol[col.key]"
                :key="o.id"
                class="bg-white rounded-xl border border-slate-200/80 p-2.5 shadow-2xs hover:border-red-300 transition-all space-y-1.5"
              >
                <div class="flex items-center justify-between gap-1">
                  <span class="font-mono text-[10.5px] font-bold text-slate-500">{{ o.order_no }}</span>
                  <span
                    v-if="o.priority === 'urgent' || o.priority === 'high'"
                    :class="['text-[10px] font-bold px-1.5 py-0.5 rounded', o.priority === 'urgent' ? 'bg-red-100 text-red-600' : 'bg-amber-100 text-amber-700']"
                  >
                    {{ o.priority === 'urgent' ? '加急' : '优先' }}
                  </span>
                </div>
                <div class="text-[12px] font-bold text-slate-900 leading-snug">{{ o.cargo_name }} · {{ o.weight_tons }}t</div>
                <div class="text-[11px] text-slate-500 flex items-center gap-1 truncate">
                  <span class="truncate">{{ o.origin_name.replace('北京祥龙物流', '祥龙') }}</span>
                  <ArrowRight class="w-3 h-3 shrink-0 text-slate-300" />
                  <span class="truncate">{{ o.dest_name }}</span>
                </div>
                <div class="flex items-center justify-between text-[11px] pt-1 border-t border-slate-100">
                  <span class="font-semibold text-slate-700">{{ o.plate_no || '待指派' }}</span>
                  <button
                    v-if="o.status !== 'delivered'"
                    class="text-red-600 hover:text-red-700 font-semibold flex items-center gap-0.5 cursor-pointer"
                    @click="advanceOrder(o)"
                  >
                    {{ o.status === 'pending' ? '发车' : o.status === 'exception' ? '恢复' : '签收' }}
                    <ChevronRight class="w-3 h-3" />
                  </button>
                  <span v-else class="text-emerald-600 font-semibold">已完成</span>
                </div>
                <el-progress
                  v-if="o.status === 'in_transit'"
                  :percentage="o.progress_pct"
                  :stroke-width="4"
                  :show-text="false"
                  color="#2563eb"
                />
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Recent Alerts Stream -->
      <div class="saas-card p-4 xl:col-span-4 flex flex-col">
        <div class="flex items-center justify-between mb-3">
          <div>
            <h3 class="text-[14.5px] font-bold text-slate-900">最新司机告警流</h3>
            <p class="text-[11.5px] text-slate-400">点击直达对应车辆轨迹与位置</p>
          </div>
          <button class="text-[12px] font-semibold text-red-600 hover:text-red-700 cursor-pointer" @click="router.push('/alerts')">
            查看全部 →
          </button>
        </div>

        <div class="space-y-2.5 overflow-y-auto custom-scroll max-h-[380px]">
          <div
            v-for="a in overview.recent_alerts"
            :key="a.id"
            @click="goAlert(a)"
            class="p-3 rounded-xl border border-slate-200/80 hover:border-red-300 hover:bg-red-50/30 cursor-pointer transition-all"
          >
            <div class="flex items-center justify-between gap-2">
              <div class="flex items-center gap-1.5 min-w-0">
                <span
                  class="text-[10.5px] font-bold px-1.5 py-0.5 rounded shrink-0"
                  :style="{ backgroundColor: SEVERITY_META[a.severity]?.bg, color: SEVERITY_META[a.severity]?.color }"
                >
                  {{ SEVERITY_META[a.severity]?.label }}
                </span>
                <span class="font-bold text-[12.5px] text-slate-900">{{ a.plate_no }}</span>
                <span class="text-[11px] text-slate-400 truncate">{{ a.driver_name }}</span>
              </div>
              <span class="text-[10.5px] font-mono text-slate-400 shrink-0">{{ shortTime(a.occurred_at) }}</span>
            </div>
            <div class="text-[12px] font-medium text-slate-700 mt-1">{{ a.title }}</div>
            <div class="text-[11px] text-slate-400 truncate mt-0.5">{{ ALERT_CAT_META[a.category] || a.category }} · {{ a.address }}</div>
          </div>
          <div v-if="!overview.recent_alerts?.length" class="py-12 text-center text-xs text-slate-400">暂无待处理告警</div>
        </div>
      </div>
    </div>

    <!-- New Order Dialog -->
    <el-dialog v-model="orderDialogVisible" title="新建调度运单" width="460px">
      <el-form label-width="82px" size="default">
        <el-form-item label="指派车辆">
          <el-select v-model="newOrder.vehicle_id" filterable class="w-full" placeholder="选择车辆">
            <el-option v-for="v in app.vehicles" :key="v.id" :value="v.id" :label="`${v.plate_no} (${v.driver_name})`" />
          </el-select>
        </el-form-item>
        <el-form-item label="始发枢纽">
          <el-input v-model="newOrder.origin_name" />
        </el-form-item>
        <el-form-item label="目的地">
          <el-input v-model="newOrder.dest_name" placeholder="例：天津港保税区配送仓" />
        </el-form-item>
        <el-form-item label="货物名称">
          <el-input v-model="newOrder.cargo_name" placeholder="例：新能源电池模组" />
        </el-form-item>
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="载重(吨)">
            <el-input-number v-model="newOrder.weight_tons" :min="0.5" :max="120" :step="0.5" class="w-full" />
          </el-form-item>
          <el-form-item label="优先级">
            <el-select v-model="newOrder.priority" class="w-full">
              <el-option value="normal" label="普通" />
              <el-option value="high" label="优先" />
              <el-option value="urgent" label="加急" />
            </el-select>
          </el-form-item>
        </div>
        <el-form-item label="备注">
          <el-input v-model="newOrder.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="orderDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submitOrder">确认创建</el-button>
      </template>
    </el-dialog>
  </div>
</template>
