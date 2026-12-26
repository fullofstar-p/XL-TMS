import { defineStore } from 'pinia'
import { api } from '@/api/client'

export const useAppStore = defineStore('app', {
  state: () => ({
    sidebarCollapsed: false,
    globalFleetId: 0 as number,
    fleets: [] as any[],
    vehicles: [] as any[],
    pendingAlertCount: 0,
    searchQuery: '',
    selectedVehicleId: 0 as number,
    focusAlertCoords: null as null | { lng: number; lat: number; vehicle_id: number; occurred_at: string; title: string },
  }),
  actions: {
    async loadMeta() {
      const [fleets, vehicles, alertStats] = await Promise.all([
        api.getFleets(),
        api.getVehicles(),
        api.getAlertStats(),
      ])
      this.fleets = fleets
      this.vehicles = vehicles
      this.pendingAlertCount = alertStats?.status_counts?.pending ?? 0
    },
    async refreshVehicles() {
      this.vehicles = await api.getVehicles(this.globalFleetId ? { fleet_id: this.globalFleetId } : undefined)
    },
    async refreshAlertBadge() {
      const stats = await api.getAlertStats()
      this.pendingAlertCount = stats?.status_counts?.pending ?? 0
    },
  },
})
