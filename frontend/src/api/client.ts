import axios from 'axios'

export const http = axios.create({
  baseURL: '/api',
  timeout: 30000,
})

export const api = {
  // Dashboard
  getDashboardOverview: (fleetId?: number) =>
    http.get('/dashboard/overview', { params: fleetId ? { fleet_id: fleetId } : {} }).then(r => r.data),

  // Fleets & Vehicles & Drivers
  getFleets: () => http.get('/fleets').then(r => r.data),
  getVehicles: (params?: { fleet_id?: number; state?: string; q?: string }) =>
    http.get('/vehicles', { params }).then(r => r.data),
  getVehicleDetail: (id: number) => http.get(`/vehicles/${id}`).then(r => r.data),
  createVehicle: (data: any) => http.post('/vehicles', data).then(r => r.data),
  updateVehicle: (id: number, data: any) => http.put(`/vehicles/${id}`, data).then(r => r.data),

  getDrivers: (q?: string) => http.get('/drivers', { params: q ? { q } : {} }).then(r => r.data),
  createDriver: (data: any) => http.post('/drivers', data).then(r => r.data),
  updateDriver: (id: number, data: any) => http.put(`/drivers/${id}`, data).then(r => r.data),

  // Dispatch orders & live snapshot
  getOrders: (status?: string) =>
    http.get('/dispatch/orders', { params: status ? { status } : {} }).then(r => r.data),
  createOrder: (data: any) => http.post('/dispatch/orders', data).then(r => r.data),
  updateOrder: (id: number, data: any) => http.put(`/dispatch/orders/${id}`, data).then(r => r.data),
  deleteOrder: (id: number) => http.delete(`/dispatch/orders/${id}`).then(r => r.data),
  getDispatchTimeRange: () => http.get('/dispatch/time-range').then(r => r.data),
  getDispatchSnapshot: (params: { at?: string; fleet_id?: number }) =>
    http.get('/dispatch/snapshot', { params }).then(r => r.data),

  // Stations
  getStations: () => http.get('/stations').then(r => r.data),
  createStation: (data: any) => http.post('/stations', data).then(r => r.data),
  updateStation: (id: number, data: any) => http.put(`/stations/${id}`, data).then(r => r.data),
  deleteStation: (id: number) => http.delete(`/stations/${id}`).then(r => r.data),
  getStationStops: (id: number) => http.get(`/stations/${id}/stops`).then(r => r.data),

  // Routes
  getRoutes: () => http.get('/routes').then(r => r.data),
  createRoute: (data: any) => http.post('/routes', data).then(r => r.data),
  updateRoute: (id: number, data: any) => http.put(`/routes/${id}`, data).then(r => r.data),
  deleteRoute: (id: number) => http.delete(`/routes/${id}`).then(r => r.data),

  // Trajectory
  getVehicleTrajectory: (
    id: number,
    params?: { start?: string; end?: string; mode?: 'clean' | 'raw'; job_id?: number; max_points?: number }
  ) => http.get(`/trajectory/vehicles/${id}`, { params }).then(r => r.data),

  // Cleaning
  getCleanJobs: () => http.get('/cleaning/jobs').then(r => r.data),
  getCleaningCompare: (params: { vehicle_id: number; job_id?: number; start?: string; end?: string; max_points?: number }) =>
    http.get('/cleaning/compare', { params }).then(r => r.data),
  runCleaning: (data: { name?: string; vehicle_id: number; params: any }) =>
    http.post('/cleaning/run', data).then(r => r.data),

  // Alerts
  getAlerts: (params?: any) => http.get('/alerts', { params }).then(r => r.data),
  getAlertStats: () => http.get('/alerts/stats').then(r => r.data),
  handleAlert: (id: number, data: { status: string; handle_note: string; handled_by?: string }) =>
    http.put(`/alerts/${id}/handle`, data).then(r => r.data),

  // Import logs
  getImportLogs: () => http.get('/import/logs').then(r => r.data),

  // Marketing / Driver Profiling & Package Recommendations
  getMarketingOverview: () => http.get('/marketing/overview').then(r => r.data),
  getDriverProfiles: (params?: { fleet_id?: number; energy_type?: string; tier?: string; q?: string }) =>
    http.get('/marketing/profiles', { params }).then(r => r.data),
  getPackages: () => http.get('/marketing/packages').then(r => r.data),
  createPackage: (data: any) => http.post('/marketing/packages', data).then(r => r.data),
  getRecommendations: (params?: { status?: string; package_id?: number; fleet_id?: number; vehicle_id?: number; q?: string }) =>
    http.get('/marketing/recommendations', { params }).then(r => r.data),
  updateRecommendationStatus: (id: number, data: { status: string; note?: string }) =>
    http.put(`/marketing/recommendations/${id}/status`, data).then(r => r.data),
  recomputeMarketing: () => http.post('/marketing/recompute').then(r => r.data),
}
