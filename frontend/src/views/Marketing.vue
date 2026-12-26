<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import * as echarts from 'echarts'
import { ElMessage } from 'element-plus'
import {
  Users,
  Crown,
  Gift,
  Wallet,
  TrendingUp,
  RefreshCw,
  Search,
  Send,
  CheckCircle2,
  XCircle,
  Plus,
  Navigation,
  Zap,
  Fuel,
} from 'lucide-vue-next'
import { api } from '@/api/client'
import { useAppStore } from '@/stores/app'
import { fmtNum } from '@/utils/format'

const router = useRouter()
const app = useAppStore()

const loading = ref(false)
const recomputing = ref(false)
const activeTab = ref<'recs' | 'profiles' | 'packages'>('recs')

const overview = ref<any>({ kpi: {}, tiers: {}, package_stats: [], top_cities: [] })
const profiles = ref<any[]>([])
const packages = ref<any[]>([])
const recs = ref<any[]>([])

const statusFilter = ref('all')
const pkgFilter = ref<number>(0)
const tierFilter = ref('all')
const energyFilter = ref('all')
const searchQ = ref('')

const drawerVisible = ref(false)
const selectedProfile = ref<any | null>(null)
const selectedProfileRecs = ref<any[]>([])
const radarChartEl = ref<HTMLDivElement | null>(null)
let radarChart: echarts.ECharts | null = null

const pkgDialogVisible = ref(false)
const newPkg = ref({
  name: '',
  category: 'fuel',
  energy_scope: 'fuel',
  price_label: '',
  discount_desc: '',
  benefit_highlights: '',
  color: '#dc2626',
})

const tierChartEl = ref<HTMLDivElement | null>(null)
const pkgChartEl = ref<HTMLDivElement | null>(null)
const cityChartEl = ref<HTMLDivElement | null>(null)
let tierChart: echarts.ECharts | null = null
let pkgChart: echarts.ECharts | null = null
let cityChart: echarts.ECharts | null = null

const TIER_META: Record<string, { label: string; color: string; bg: string }> = {
  S: { label: 'S 核心高值', color: '#dc2626', bg: '#fef2f2' },
  A: { label: 'A 主力活跃', color: '#ea580c', bg: '#fff7ed' },
  B: { label: 'B 常规运营', color: '#2563eb', bg: '#eff6ff' },
  C: { label: 'C 待唤醒', color: '#64748b', bg: '#f1f5f9' },
}

const REC_STATUS_META: Record<string, { label: string; type: string }> = {
  pending: { label: '待触达', type: 'warning' },
  pushed: { label: '已推送', type: 'primary' },
  converted: { label: '已成交', type: 'success' },
  ignored: { label: '已忽略', type: 'info' },
}

const filteredRecs = computed(() => recs.value)
const filteredProfiles = computed(() => profiles.value)

async function loadAll() {
  loading.value = true
  try {
    const [ov, pf, pk, rc] = await Promise.all([
      api.getMarketingOverview(),
      api.getDriverProfiles({
        fleet_id: app.globalFleetId || undefined,
        energy_type: energyFilter.value !== 'all' ? energyFilter.value : undefined,
        tier: tierFilter.value !== 'all' ? tierFilter.value : undefined,
        q: searchQ.value.trim() || undefined,
      }),
      api.getPackages(),
      api.getRecommendations({
        status: statusFilter.value !== 'all' ? statusFilter.value : undefined,
        package_id: pkgFilter.value || undefined,
        fleet_id: app.globalFleetId || undefined,
        q: searchQ.value.trim() || undefined,
      }),
    ])
    overview.value = ov
    profiles.value = pf
    packages.value = pk
    recs.value = rc
    await nextTick()
    renderCharts()
  } finally {
    loading.value = false
  }
}

function renderCharts() {
  // 1. Tier donut
  if (tierChartEl.value) {
    if (!tierChart) tierChart = echarts.init(tierChartEl.value)
    const t = overview.value.tiers || {}
    tierChart.setOption({
      tooltip: { trigger: 'item', formatter: '{b}: {c} 人 ({d}%)', backgroundColor: '#0f172a', borderWidth: 0, textStyle: { color: '#fff', fontSize: 12 } },
      legend: { bottom: 0, itemWidth: 10, itemHeight: 10, textStyle: { fontSize: 11, color: '#475569' } },
      series: [
        {
          type: 'pie',
          radius: ['46%', '72%'],
          center: ['50%', '43%'],
          label: { show: false },
          itemStyle: { borderColor: '#fff', borderWidth: 2 },
          data: [
            { name: 'S 核心高值', value: t.S || 0, itemStyle: { color: '#dc2626' } },
            { name: 'A 主力活跃', value: t.A || 0, itemStyle: { color: '#ea580c' } },
            { name: 'B 常规运营', value: t.B || 0, itemStyle: { color: '#2563eb' } },
            { name: 'C 待唤醒', value: t.C || 0, itemStyle: { color: '#94a3b8' } },
          ],
        },
      ],
    })
  }

  // 2. Package match & conversion bar
  if (pkgChartEl.value) {
    if (!pkgChart) pkgChart = echarts.init(pkgChartEl.value)
    const list = (overview.value.package_stats || []).slice(0, 8)
    pkgChart.setOption({
      tooltip: { trigger: 'axis', backgroundColor: '#0f172a', borderWidth: 0, textStyle: { color: '#fff', fontSize: 12 } },
      legend: { right: 6, top: 0, textStyle: { fontSize: 11, color: '#64748b' } },
      grid: { left: 10, right: 16, top: 28, bottom: 20, containLabel: true },
      xAxis: { type: 'category', data: list.map((p: any) => p.name.slice(0, 6)), axisLabel: { fontSize: 10, color: '#64748b', interval: 0, rotate: 15 }, axisLine: { lineStyle: { color: '#e2e8f0' } } },
      yAxis: { type: 'value', splitLine: { lineStyle: { color: '#f1f5f9' } }, axisLabel: { fontSize: 10, color: '#64748b' } },
      series: [
        { name: '匹配司机', type: 'bar', barMaxWidth: 18, data: list.map((p: any) => p.matched_count), itemStyle: { borderRadius: [4, 4, 0, 0], color: '#2563eb' } },
        { name: '已推送', type: 'bar', barMaxWidth: 18, data: list.map((p: any) => p.pushed_count), itemStyle: { borderRadius: [4, 4, 0, 0], color: '#f59e0b' } },
        { name: '已成交', type: 'bar', barMaxWidth: 18, data: list.map((p: any) => p.converted_count), itemStyle: { borderRadius: [4, 4, 0, 0], color: '#10b981' } },
      ],
    })
  }

  // 3. Hotspot cities bar
  if (cityChartEl.value) {
    if (!cityChart) cityChart = echarts.init(cityChartEl.value)
    const cs = [...(overview.value.top_cities || [])].reverse()
    cityChart.setOption({
      tooltip: { trigger: 'axis', backgroundColor: '#0f172a', borderWidth: 0, textStyle: { color: '#fff', fontSize: 12 } },
      grid: { left: 8, right: 24, top: 14, bottom: 16, containLabel: true },
      xAxis: { type: 'value', splitLine: { lineStyle: { color: '#f1f5f9' } }, axisLabel: { fontSize: 10, color: '#64748b' } },
      yAxis: { type: 'category', data: cs.map((c: any) => c.name), axisLabel: { fontSize: 11, color: '#334155' }, axisLine: { show: false }, axisTick: { show: false } },
      series: [
        {
          name: '常驻车辆数',
          type: 'bar',
          barMaxWidth: 16,
          data: cs.map((c: any) => c.value),
          itemStyle: { borderRadius: [0, 6, 6, 0], color: '#dc2626' },
        },
      ],
    })
  }
}

async function handleRecStatus(row: any, status: string) {
  const noteMap: Record<string, string> = {
    pushed: '已通过企微/调度台推送优惠方案',
    converted: '司机已确认办理套餐权益',
    ignored: '司机暂无需求，暂缓跟进',
  }
  await api.updateRecommendationStatus(row.id, { status, note: noteMap[status] || '' })
  ElMessage.success(`已更新为「${REC_STATUS_META[status]?.label}」`)
  await loadAll()
}

async function recompute() {
  recomputing.value = true
  try {
    const res = await api.recomputeMarketing()
    ElMessage.success(`重算完成：${res.stats?.profiles || 0} 份司机画像，${res.stats?.recommendations || 0} 条推荐（${res.ms} ms）`)
    await loadAll()
  } finally {
    recomputing.value = false
  }
}

async function openProfileDrawer(p: any) {
  selectedProfile.value = p
  selectedProfileRecs.value = await api.getRecommendations({ vehicle_id: p.vehicle_id })
  drawerVisible.value = true
  await nextTick()
  if (radarChartEl.value) {
    if (!radarChart) radarChart = echarts.init(radarChartEl.value)
    radarChart.setOption({
      radar: {
        indicator: [
          { name: '行驶活跃', max: 100 },
          { name: '安全评分', max: 100 },
          { name: '夜间运行', max: 60 },
          { name: '商业价值', max: 100 },
          { name: '能源潜力', max: 100 },
        ],
        radius: '66%',
        axisName: { color: '#475569', fontSize: 11 },
      },
      series: [
        {
          type: 'radar',
          data: [
            {
              value: [
                Math.min(100, Math.round((p.active_days / 7) * 100)),
                Math.round(p.safety_score),
                Math.min(60, Math.round(p.night_ratio_pct)),
                Math.round(p.value_score),
                Math.min(100, Math.round(p.est_monthly_energy_cost / 250)),
              ],
              areaStyle: { color: 'rgba(220,38,38,0.18)' },
              lineStyle: { color: '#dc2626', width: 2 },
              itemStyle: { color: '#dc2626' },
            },
          ],
        },
      ],
    })
  }
}

async function submitPackage() {
  if (!newPkg.value.name.trim()) {
    ElMessage.warning('请输入套餐名称')
    return
  }
  await api.createPackage(newPkg.value)
  ElMessage.success('套餐已添加至权益库')
  pkgDialogVisible.value = false
  newPkg.value.name = ''
  await loadAll()
}

function goTrack(vehicleId: number) {
  app.selectedVehicleId = vehicleId
  router.push('/trajectory')
}

function onResize() {
  tierChart?.resize()
  pkgChart?.resize()
  cityChart?.resize()
  radarChart?.resize()
}

watch([statusFilter, pkgFilter, tierFilter, energyFilter, () => app.globalFleetId], () => loadAll())

onMounted(() => {
  loadAll()
  window.addEventListener('resize', onResize)
})

onBeforeUnmount(() => {
  window.removeEventListener('resize', onResize)
  tierChart?.dispose()
  pkgChart?.dispose()
  cityChart?.dispose()
  radarChart?.dispose()
})
</script>

<template>
  <div class="h-full overflow-y-auto custom-scroll p-5 space-y-5" v-loading="loading">
    <!-- Top Banner / Actions -->
    <div class="flex items-center justify-between flex-wrap gap-3">
      <div>
        <div class="text-[13px] text-slate-500">
          基于 <b class="text-slate-800">{{ overview.kpi.total_profiles || 0 }}</b> 位司机真实 7 天轨迹、能耗估算（燃油 <b class="text-red-600">{{ overview.kpi.fuel_count || 0 }}</b> / 纯电 <b class="text-emerald-600">{{ overview.kpi.ev_count || 0 }}</b>）与告警行为自动生成的商业营销建议
        </div>
      </div>
      <div class="flex items-center gap-2">
        <el-button @click="pkgDialogVisible = true">
          <Plus class="w-3.5 h-3.5 mr-1" /> 新增套餐
        </el-button>
        <el-button type="primary" :loading="recomputing" @click="recompute">
          <RefreshCw :class="['w-3.5 h-3.5 mr-1', recomputing ? 'animate-spin' : '']" />
          重算画像与推荐
        </el-button>
      </div>
    </div>

    <!-- KPI Row -->
    <div class="grid grid-cols-2 lg:grid-cols-5 gap-4">
      <div class="saas-card p-4">
        <div class="flex items-center justify-between">
          <span class="text-[12px] text-slate-500">已建档司机</span>
          <div class="w-8 h-8 rounded-lg bg-slate-100 text-slate-600 flex items-center justify-center"><Users class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-slate-900 mt-1.5">{{ fmtNum(overview.kpi.total_profiles) }}</div>
        <div class="text-[11px] text-slate-400 mt-1">月均预估能耗 ¥{{ fmtNum(overview.kpi.est_monthly_energy_cost) }}</div>
      </div>

      <div class="saas-card p-4">
        <div class="flex items-center justify-between">
          <span class="text-[12px] text-slate-500">高价值司机 (S/A)</span>
          <div class="w-8 h-8 rounded-lg bg-red-50 text-red-600 flex items-center justify-center"><Crown class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-red-600 mt-1.5">{{ fmtNum(overview.kpi.high_value_count) }}</div>
        <div class="text-[11px] text-slate-400 mt-1">重点跟进干线大客户</div>
      </div>

      <div class="saas-card p-4">
        <div class="flex items-center justify-between">
          <span class="text-[12px] text-slate-500">待触达精准推荐</span>
          <div class="w-8 h-8 rounded-lg bg-amber-50 text-amber-600 flex items-center justify-center"><Gift class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-amber-600 mt-1.5">{{ fmtNum(overview.kpi.pending_recs) }}</div>
        <div class="text-[11px] text-slate-400 mt-1">共匹配 {{ fmtNum(overview.kpi.total_recs) }} 条权益</div>
      </div>

      <div class="saas-card p-4">
        <div class="flex items-center justify-between">
          <span class="text-[12px] text-slate-500">可为司机月省潜力</span>
          <div class="w-8 h-8 rounded-lg bg-emerald-50 text-emerald-600 flex items-center justify-center"><Wallet class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-emerald-600 mt-1.5">¥{{ fmtNum(overview.kpi.total_est_monthly_saving) }}</div>
        <div class="text-[11px] text-slate-400 mt-1">油卡/电卡/ETC/保养等汇总</div>
      </div>

      <div class="saas-card p-4">
        <div class="flex items-center justify-between">
          <span class="text-[12px] text-slate-500">已触达 / 转化率</span>
          <div class="w-8 h-8 rounded-lg bg-blue-50 text-blue-600 flex items-center justify-center"><TrendingUp class="w-4 h-4" /></div>
        </div>
        <div class="text-[26px] font-extrabold text-blue-600 mt-1.5">{{ overview.kpi.conversion_rate || 0 }}%</div>
        <div class="text-[11px] text-slate-400 mt-1">推送 {{ overview.kpi.pushed_recs || 0 }} · 成交 {{ overview.kpi.converted_recs || 0 }}</div>
      </div>
    </div>

    <!-- Charts Row -->
    <div class="grid grid-cols-1 xl:grid-cols-12 gap-4">
      <div class="saas-card p-4 xl:col-span-3">
        <h3 class="text-[14px] font-bold text-slate-900">司机商业价值分层</h3>
        <p class="text-[11px] text-slate-400">基于月均里程、出车天数与安全分</p>
        <div ref="tierChartEl" class="h-[220px] w-full" />
      </div>
      <div class="saas-card p-4 xl:col-span-6">
        <h3 class="text-[14px] font-bold text-slate-900">套餐匹配与转化漏斗</h3>
        <p class="text-[11px] text-slate-400">严禁向纯电车型推荐燃油卡，按车队能源智能分流</p>
        <div ref="pkgChartEl" class="h-[220px] w-full" />
      </div>
      <div class="saas-card p-4 xl:col-span-3">
        <h3 class="text-[14px] font-bold text-slate-900">高频驻留热点城市</h3>
        <p class="text-[11px] text-slate-400">适合定向投放合作油站/充电桩券</p>
        <div ref="cityChartEl" class="h-[220px] w-full" />
      </div>
    </div>

    <!-- Tabs Panel -->
    <div class="saas-card p-4 space-y-4">
      <div class="flex items-center justify-between flex-wrap gap-3">
        <div class="flex items-center gap-1 bg-slate-100 p-1 rounded-xl">
          <button
            @click="activeTab = 'recs'"
            :class="['px-3.5 py-1.5 rounded-lg text-[12.5px] font-semibold cursor-pointer transition-all', activeTab === 'recs' ? 'bg-white text-red-600 shadow-xs' : 'text-slate-600']"
          >
            精准推荐清单 ({{ filteredRecs.length }})
          </button>
          <button
            @click="activeTab = 'profiles'"
            :class="['px-3.5 py-1.5 rounded-lg text-[12.5px] font-semibold cursor-pointer transition-all', activeTab === 'profiles' ? 'bg-white text-red-600 shadow-xs' : 'text-slate-600']"
          >
            司机画像库 ({{ filteredProfiles.length }})
          </button>
          <button
            @click="activeTab = 'packages'"
            :class="['px-3.5 py-1.5 rounded-lg text-[12.5px] font-semibold cursor-pointer transition-all', activeTab === 'packages' ? 'bg-white text-red-600 shadow-xs' : 'text-slate-600']"
          >
            套餐权益库 ({{ packages.length }})
          </button>
        </div>

        <div class="flex items-center gap-2 flex-wrap">
          <template v-if="activeTab === 'recs'">
            <el-select v-model="statusFilter" class="w-[110px]">
              <el-option value="all" label="全部状态" />
              <el-option value="pending" label="待触达" />
              <el-option value="pushed" label="已推送" />
              <el-option value="converted" label="已成交" />
              <el-option value="ignored" label="已忽略" />
            </el-select>
            <el-select v-model="pkgFilter" class="w-[175px]">
              <el-option :value="0" label="全部套餐" />
              <el-option v-for="p in packages" :key="p.id" :value="p.id" :label="`${p.name} (${p.matched_count})`" />
            </el-select>
          </template>
          <template v-else-if="activeTab === 'profiles'">
            <el-select v-model="tierFilter" class="w-[115px]">
              <el-option value="all" label="全部分层" />
              <el-option value="S" label="S 核心高值" />
              <el-option value="A" label="A 主力活跃" />
              <el-option value="B" label="B 常规运营" />
              <el-option value="C" label="C 待唤醒" />
            </el-select>
            <el-select v-model="energyFilter" class="w-[115px]">
              <el-option value="all" label="全部能源" />
              <el-option value="fuel" label="燃油车" />
              <el-option value="electric" label="纯电新能源" />
            </el-select>
          </template>
          <div class="relative">
            <Search class="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
            <input
              v-model="searchQ"
              type="text"
              placeholder="搜车牌 / 司机 / 城市 / 标签"
              class="h-9 w-[200px] pl-8 pr-3 rounded-xl border border-slate-200 bg-slate-50 text-[12.5px] focus:outline-none focus:border-red-400 focus:bg-white"
              @keyup.enter="loadAll"
            />
          </div>
        </div>
      </div>

      <!-- Recommendations Table -->
      <el-table v-if="activeTab === 'recs'" :data="filteredRecs" stripe size="small">
        <el-table-column label="司机 / 车牌" width="150">
          <template #default="{ row }">
            <div class="flex items-center gap-1.5">
              <span
                class="text-[10px] font-extrabold px-1.5 py-0.5 rounded"
                :style="{ backgroundColor: TIER_META[row.value_tier]?.bg, color: TIER_META[row.value_tier]?.color }"
              >
                {{ row.value_tier }}
              </span>
              <span class="font-bold text-slate-900">{{ row.plate_no }}</span>
            </div>
            <div class="text-[11px] text-slate-400 mt-0.5 flex items-center gap-1">
              <span>{{ row.driver_name }}</span>
              <span class="text-slate-300">·</span>
              <Fuel v-if="row.energy_type === 'fuel'" class="w-3 h-3 text-red-500" />
              <Zap v-else class="w-3 h-3 text-emerald-500" />
            </div>
          </template>
        </el-table-column>
        <el-table-column label="推荐套餐" width="190">
          <template #default="{ row }">
            <div class="font-bold text-[12.5px]" :style="{ color: row.package_color }">{{ row.package_name }}</div>
            <div class="text-[10.5px] text-slate-400">{{ row.price_label }}</div>
          </template>
        </el-table-column>
        <el-table-column label="预估月省" width="100" sortable prop="est_monthly_saving">
          <template #default="{ row }">
            <span class="font-extrabold text-emerald-600">¥{{ fmtNum(row.est_monthly_saving) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="轨迹算账与推荐依据" min-width="300">
          <template #default="{ row }">
            <div class="text-[12px] text-slate-700 leading-snug">{{ row.reason }}</div>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="84">
          <template #default="{ row }">
            <el-tag :type="REC_STATUS_META[row.status]?.type as any" size="small">
              {{ REC_STATUS_META[row.status]?.label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="营销闭环操作" width="210" fixed="right">
          <template #default="{ row }">
            <div class="flex items-center gap-2 text-[12px] font-semibold">
              <button
                v-if="row.status === 'pending'"
                class="text-blue-600 hover:text-blue-700 flex items-center gap-0.5 cursor-pointer"
                @click="handleRecStatus(row, 'pushed')"
              >
                <Send class="w-3 h-3" /> 推送
              </button>
              <button
                v-if="row.status !== 'converted'"
                class="text-emerald-600 hover:text-emerald-700 flex items-center gap-0.5 cursor-pointer"
                @click="handleRecStatus(row, 'converted')"
              >
                <CheckCircle2 class="w-3 h-3" /> 成交
              </button>
              <button
                v-if="row.status === 'pending'"
                class="text-slate-400 hover:text-slate-600 flex items-center gap-0.5 cursor-pointer"
                @click="handleRecStatus(row, 'ignored')"
              >
                <XCircle class="w-3 h-3" /> 忽略
              </button>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <!-- Profiles Table -->
      <el-table v-else-if="activeTab === 'profiles'" :data="filteredProfiles" stripe size="small">
        <el-table-column label="分层" width="95">
          <template #default="{ row }">
            <span
              class="px-2 py-0.5 rounded-full text-[11px] font-bold"
              :style="{ backgroundColor: TIER_META[row.value_tier]?.bg, color: TIER_META[row.value_tier]?.color }"
            >
              {{ TIER_META[row.value_tier]?.label }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="车牌 / 司机" width="150">
          <template #default="{ row }">
            <div class="font-bold text-slate-900">{{ row.plate_no }}</div>
            <div class="text-[11px] text-slate-400">{{ row.driver_name }} · {{ row.fleet_name }}</div>
          </template>
        </el-table-column>
        <el-table-column label="能源" width="76">
          <template #default="{ row }">
            <span :class="['text-[11px] font-semibold inline-flex items-center gap-0.5', row.energy_type === 'electric' ? 'text-emerald-600' : 'text-red-600']">
              <Zap v-if="row.energy_type === 'electric'" class="w-3 h-3" />
              <Fuel v-else class="w-3 h-3" />
              {{ row.energy_type === 'electric' ? '纯电' : '燃油' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="est_monthly_km" label="折合月里程" width="105" sortable>
          <template #default="{ row }">{{ fmtNum(row.est_monthly_km, 0) }} km</template>
        </el-table-column>
        <el-table-column prop="est_monthly_energy_cost" label="预估月能耗" width="105" sortable>
          <template #default="{ row }">¥{{ fmtNum(row.est_monthly_energy_cost) }}</template>
        </el-table-column>
        <el-table-column prop="night_ratio_pct" label="夜驶占比" width="85" sortable>
          <template #default="{ row }">{{ row.night_ratio_pct }}%</template>
        </el-table-column>
        <el-table-column prop="safety_score" label="安全分" width="78" sortable />
        <el-table-column prop="top_cities" label="常驻热点城市" width="160" show-overflow-tooltip />
        <el-table-column label="画像标签" min-width="220">
          <template #default="{ row }">
            <div class="flex flex-wrap gap-1">
              <span
                v-for="tag in row.tags"
                :key="tag"
                class="px-2 py-0.5 rounded bg-slate-100 text-slate-600 text-[10.5px] font-medium"
              >
                {{ tag }}
              </span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="110" fixed="right">
          <template #default="{ row }">
            <button class="text-red-600 hover:text-red-700 font-semibold text-[12px] cursor-pointer" @click="openProfileDrawer(row)">
              画像详情 ({{ row.rec_count }})
            </button>
          </template>
        </el-table-column>
      </el-table>

      <!-- Package Catalog Grid -->
      <div v-else class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-4">
        <div
          v-for="p in packages"
          :key="p.id"
          class="rounded-2xl border border-slate-200 p-4 bg-white hover:shadow-md transition-all flex flex-col gap-2.5 relative overflow-hidden"
        >
          <div class="absolute top-0 left-0 right-0 h-1" :style="{ backgroundColor: p.color }" />
          <div class="flex items-start justify-between gap-2">
            <div>
              <div class="font-bold text-[14.5px] text-slate-900">{{ p.name }}</div>
              <div class="text-[11px] font-mono text-slate-400 mt-0.5">{{ p.code }} · {{ p.price_label }}</div>
            </div>
            <span class="px-2 py-0.5 rounded-full text-[10.5px] font-bold bg-slate-100 text-slate-600 shrink-0">
              {{ p.energy_scope === 'electric' ? '纯电' : p.energy_scope === 'fuel' ? '燃油' : '通用' }}
            </span>
          </div>
          <div class="text-[12px] font-semibold" :style="{ color: p.color }">{{ p.discount_desc }}</div>
          <div class="text-[11.5px] text-slate-500 flex-1">{{ p.benefit_highlights }}</div>
          <div class="pt-2.5 border-t border-slate-100 flex items-center justify-between text-[11.5px] text-slate-500">
            <span>匹配 <b class="text-slate-800">{{ p.matched_count }}</b></span>
            <span>已推 <b class="text-amber-600">{{ p.pushed_count }}</b></span>
            <span>成交 <b class="text-emerald-600">{{ p.converted_count }}</b></span>
          </div>
        </div>
      </div>
    </div>

    <!-- Driver Profile Drawer -->
    <el-drawer v-model="drawerVisible" title="司机三维画像与专属推荐" size="460px">
      <div v-if="selectedProfile" class="space-y-4">
        <div class="bg-slate-50 rounded-2xl p-4 flex items-center justify-between">
          <div>
            <div class="flex items-center gap-2">
              <span class="text-[18px] font-extrabold text-slate-900">{{ selectedProfile.plate_no }}</span>
              <span
                class="px-2 py-0.5 rounded-full text-[11px] font-bold"
                :style="{ backgroundColor: TIER_META[selectedProfile.value_tier]?.bg, color: TIER_META[selectedProfile.value_tier]?.color }"
              >
                {{ TIER_META[selectedProfile.value_tier]?.label }}
              </span>
            </div>
            <div class="text-[12px] text-slate-500 mt-1">{{ selectedProfile.driver_name }} · {{ selectedProfile.driver_phone }} · {{ selectedProfile.fleet_name }}</div>
          </div>
          <el-button size="small" type="primary" plain @click="goTrack(selectedProfile.vehicle_id)">
            <Navigation class="w-3.5 h-3.5 mr-1" /> 看轨迹
          </el-button>
        </div>

        <div ref="radarChartEl" class="h-[220px] w-full" />

        <div class="grid grid-cols-3 gap-2 text-center text-[12px]">
          <div class="bg-slate-50 rounded-xl p-2.5">
            <div class="text-[10.5px] text-slate-400">实跑(7天)</div>
            <div class="font-bold text-slate-900 mt-0.5">{{ fmtNum(selectedProfile.period_mileage_km, 1) }} km</div>
          </div>
          <div class="bg-slate-50 rounded-xl p-2.5">
            <div class="text-[10.5px] text-slate-400">折合月能耗</div>
            <div class="font-bold text-red-600 mt-0.5">¥{{ fmtNum(selectedProfile.est_monthly_energy_cost) }}</div>
          </div>
          <div class="bg-slate-50 rounded-xl p-2.5">
            <div class="text-[10.5px] text-slate-400">怠速时长</div>
            <div class="font-bold text-amber-600 mt-0.5">{{ selectedProfile.idle_hours }} h</div>
          </div>
        </div>

        <div class="flex flex-wrap gap-1.5">
          <span v-for="t in selectedProfile.tags" :key="t" class="px-2.5 py-1 rounded-full bg-red-50 text-red-700 text-[11px] font-semibold">
            # {{ t }}
          </span>
        </div>

        <div class="space-y-2.5 pt-2 border-t border-slate-100">
          <div class="font-bold text-[13.5px] text-slate-900">专属推荐套餐 ({{ selectedProfileRecs.length }})</div>
          <div
            v-for="r in selectedProfileRecs"
            :key="r.id"
            class="p-3 rounded-xl border border-slate-200 space-y-1.5"
          >
            <div class="flex items-center justify-between">
              <span class="font-bold text-[13px]" :style="{ color: r.package_color }">{{ r.package_name }}</span>
              <span class="text-[12px] font-extrabold text-emerald-600">省 ¥{{ fmtNum(r.est_monthly_saving) }}/月</span>
            </div>
            <div class="text-[11.5px] text-slate-600 leading-snug">{{ r.reason }}</div>
            <div class="flex items-center justify-between pt-1">
              <el-tag :type="REC_STATUS_META[r.status]?.type as any" size="small">{{ REC_STATUS_META[r.status]?.label }}</el-tag>
              <div class="flex gap-2 text-[11.5px] font-semibold">
                <button v-if="r.status === 'pending'" class="text-blue-600 cursor-pointer" @click="handleRecStatus(r, 'pushed'); openProfileDrawer(selectedProfile)">推送</button>
                <button v-if="r.status !== 'converted'" class="text-emerald-600 cursor-pointer" @click="handleRecStatus(r, 'converted'); openProfileDrawer(selectedProfile)">成交</button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </el-drawer>

    <!-- New Package Dialog -->
    <el-dialog v-model="pkgDialogVisible" title="新增营销套餐权益" width="460px">
      <el-form label-width="88px">
        <el-form-item label="套餐名称"><el-input v-model="newPkg.name" placeholder="例：夏季空调与防冻液养护包" /></el-form-item>
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="适用能源">
            <el-select v-model="newPkg.energy_scope" class="w-full">
              <el-option value="all" label="通用" />
              <el-option value="fuel" label="仅燃油" />
              <el-option value="electric" label="仅纯电" />
            </el-select>
          </el-form-item>
          <el-form-item label="主题色"><el-color-picker v-model="newPkg.color" /></el-form-item>
        </div>
        <el-form-item label="定价文案"><el-input v-model="newPkg.price_label" placeholder="例：¥299/季" /></el-form-item>
        <el-form-item label="核心折扣"><el-input v-model="newPkg.discount_desc" placeholder="例：全国合作油站每升减 ¥0.45" /></el-form-item>
        <el-form-item label="权益亮点"><el-input v-model="newPkg.benefit_highlights" type="textarea" :rows="2" /></el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pkgDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submitPackage">保存套餐</el-button>
      </template>
    </el-dialog>
  </div>
</template>
