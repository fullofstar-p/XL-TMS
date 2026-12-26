<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  LayoutDashboard,
  Radio,
  Truck,
  Route,
  MapPin,
  Navigation,
  Sparkles,
  AlertTriangle,
  Gift,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  CalendarClock,
} from 'lucide-vue-next'
import { useAppStore } from '@/stores/app'

const route = useRoute()
const router = useRouter()
const app = useAppStore()

const navGroups: Array<{ label: string; items: Array<{ path: string; label: string; icon: any; badge?: boolean }> }> = [
  {
    label: '指挥监控',
    items: [
      { path: '/dashboard', label: '工作看板', icon: LayoutDashboard },
      { path: '/dispatch', label: '实时调度', icon: Radio },
    ],
  },
  {
    label: '运力与网络',
    items: [
      { path: '/fleet', label: '车队管理', icon: Truck },
      { path: '/routes', label: '线路管理', icon: Route },
      { path: '/stations', label: '配送站点', icon: MapPin },
    ],
  },
  {
    label: '轨迹与治理',
    items: [
      { path: '/trajectory', label: '车辆轨迹', icon: Navigation },
      { path: '/cleaning', label: '轨迹清洗', icon: Sparkles },
    ],
  },
  {
    label: '风控与运营增长',
    items: [
      { path: '/alerts', label: '司机告警', icon: AlertTriangle, badge: true },
      { path: '/marketing', label: '画像与套餐', icon: Gift },
    ],
  },
]

const currentTitle = computed(() => (route.meta?.title as string) || '祥龙物流 TMS')
const currentSubtitle = computed(() => (route.meta?.subtitle as string) || '')

function onGlobalSearch() {
  if (!app.searchQuery.trim()) return
  const q = app.searchQuery.trim()
  const hit = app.vehicles.find((v: any) => v.plate_no.includes(q) || v.driver_name.includes(q))
  if (hit) {
    app.selectedVehicleId = hit.id
    router.push('/trajectory')
  } else {
    router.push('/fleet')
  }
}

onMounted(() => {
  app.loadMeta().catch(() => {})
})
</script>

<template>
  <div class="h-screen w-screen flex overflow-hidden bg-[#f3f5f8]">
    <!-- Sidebar -->
    <aside
      :class="[
        'flex flex-col bg-white border-r border-[#e5e8ef] transition-all duration-200 shrink-0 z-20',
        app.sidebarCollapsed ? 'w-[72px]' : 'w-[232px]',
      ]"
    >
      <!-- Brand header -->
      <div class="h-[64px] px-4 flex items-center gap-3 border-b border-[#eef0f5] shrink-0">
        <div class="w-10 h-10 rounded-xl bg-gradient-to-br from-red-50 to-orange-50 border border-red-100 flex items-center justify-center overflow-hidden shrink-0 shadow-xs">
          <img src="/logo.png" alt="祥龙物流" class="w-9 h-9 object-contain" />
        </div>
        <div v-show="!app.sidebarCollapsed" class="min-w-0">
          <div class="font-bold text-[15px] tracking-tight text-slate-900 leading-tight truncate">祥龙物流 TMS</div>
          <div class="text-[11px] font-medium text-red-600/90 mt-0.5 truncate">红龙疾行 · 智慧运输</div>
        </div>
      </div>

      <!-- Nav groups -->
      <nav class="flex-1 overflow-y-auto custom-scroll py-3 px-2.5 space-y-5">
        <div v-for="group in navGroups" :key="group.label">
          <div
            v-show="!app.sidebarCollapsed"
            class="px-2.5 mb-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-400"
          >
            {{ group.label }}
          </div>
          <div class="space-y-1">
            <router-link
              v-for="item in group.items"
              :key="item.path"
              :to="item.path"
              :class="[
                'group flex items-center gap-2.5 px-2.5 py-2 rounded-xl text-[13.5px] font-medium transition-all relative',
                route.path === item.path
                  ? 'bg-red-600 text-white shadow-sm shadow-red-600/25'
                  : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
                app.sidebarCollapsed ? 'justify-center px-0' : '',
              ]"
              :title="app.sidebarCollapsed ? item.label : undefined"
            >
              <component :is="item.icon" class="w-[18px] h-[18px] shrink-0" />
              <span v-show="!app.sidebarCollapsed" class="truncate flex-1">{{ item.label }}</span>
              <span
                v-if="item.badge && app.pendingAlertCount > 0 && !app.sidebarCollapsed"
                :class="[
                  'text-[11px] font-semibold px-1.5 py-0.5 rounded-full leading-none',
                  route.path === item.path ? 'bg-white text-red-600' : 'bg-red-100 text-red-600',
                ]"
              >
                {{ app.pendingAlertCount > 99 ? '99+' : app.pendingAlertCount }}
              </span>
              <span
                v-if="item.badge && app.pendingAlertCount > 0 && app.sidebarCollapsed"
                class="w-2 h-2 rounded-full bg-red-500 absolute top-1.5 right-1.5 ring-2 ring-white"
              />
            </router-link>
          </div>
        </div>
      </nav>

      <!-- Bottom status / collapse -->
      <div class="border-t border-[#eef0f5] p-3 shrink-0 space-y-2.5">
        <div
          v-show="!app.sidebarCollapsed"
          class="rounded-xl bg-slate-50 border border-slate-200/70 p-2.5 flex items-center gap-2.5"
        >
          <div class="w-8 h-8 rounded-full bg-red-600 text-white text-xs font-bold flex items-center justify-center shrink-0">
            调
          </div>
          <div class="min-w-0 flex-1">
            <div class="text-[12.5px] font-semibold text-slate-800 truncate">马驹桥调度中心</div>
            <div class="text-[11px] text-emerald-600 flex items-center gap-1">
              <span class="w-1.5 h-1.5 rounded-full bg-emerald-500 inline-block" />
              {{ app.vehicles.length || 52 }} 台车已接入
            </div>
          </div>
        </div>
        <button
          class="w-full flex items-center justify-center gap-1.5 h-8 rounded-lg text-xs text-slate-500 hover:bg-slate-100 hover:text-slate-800 transition-colors cursor-pointer"
          @click="app.sidebarCollapsed = !app.sidebarCollapsed"
        >
          <PanelLeftOpen v-if="app.sidebarCollapsed" class="w-4 h-4" />
          <PanelLeftClose v-else class="w-4 h-4" />
          <span v-show="!app.sidebarCollapsed">收起侧栏</span>
        </button>
      </div>
    </aside>

    <!-- Main column -->
    <div class="flex-1 flex flex-col min-w-0 overflow-hidden">
      <!-- Topbar -->
      <header class="h-[64px] bg-white border-b border-[#e5e8ef] px-5 flex items-center justify-between gap-4 shrink-0 z-10">
        <div class="min-w-0">
          <div class="flex items-center gap-2.5">
            <h1 class="text-[17px] font-bold text-slate-900 tracking-tight truncate">{{ currentTitle }}</h1>
            <span class="hidden md:inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-emerald-50 text-emerald-700 text-[11px] font-medium border border-emerald-200/70">
              <span class="w-1.5 h-1.5 rounded-full bg-emerald-500 animate-pulse" />
              高德地图 GCJ-02
            </span>
          </div>
          <p class="text-[12px] text-slate-500 truncate mt-0.5">{{ currentSubtitle }}</p>
        </div>

        <div class="flex items-center gap-2.5 shrink-0">
          <!-- Global search -->
          <div class="relative hidden sm:block">
            <Search class="w-3.5 h-3.5 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
            <input
              v-model="app.searchQuery"
              type="text"
              placeholder="搜车牌 / 司机，回车定位轨迹"
              class="h-9 w-[220px] pl-8 pr-3 rounded-xl border border-slate-200 bg-slate-50 text-[12.5px] text-slate-800 placeholder:text-slate-400 focus:outline-none focus:border-red-400 focus:bg-white transition-all"
              @keyup.enter="onGlobalSearch"
            />
          </div>

          <!-- Global fleet filter -->
          <el-select
            v-model="app.globalFleetId"
            class="w-[155px]"
            placeholder="全部车队"
            size="default"
          >
            <el-option :value="0" label="全部车队 (4)" />
            <el-option
              v-for="f in app.fleets"
              :key="f.id"
              :value="f.id"
              :label="`${f.name} (${f.vehicle_count})`"
            />
          </el-select>

          <!-- Data window chip -->
          <div class="hidden xl:flex items-center gap-1.5 h-9 px-3 rounded-xl bg-slate-50 border border-slate-200 text-[12px] text-slate-600 font-medium">
            <CalendarClock class="w-3.5 h-3.5 text-red-500" />
            <span>2026.01.01 - 01.07</span>
          </div>
        </div>
      </header>

      <!-- Route view -->
      <main class="flex-1 min-h-0 overflow-hidden relative">
        <router-view />
      </main>
    </div>
  </div>
</template>
