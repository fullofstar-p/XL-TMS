import AMapLoader from '@amap/amap-jsapi-loader'

let amapPromise: Promise<any> | null = null

export const AMAP_DEFAULT_CENTER: [number, number] = [116.575, 39.757] // 北京祥龙物流马驹桥枢纽 (GCJ-02)

export function loadAMap(): Promise<any> {
  if (amapPromise) return amapPromise

  const key = import.meta.env.VITE_AMAP_KEY
  const securityJsCode = import.meta.env.VITE_AMAP_SECURITY_JS_CODE

  if (!key) {
    return Promise.reject(new Error('未配置高德地图 Key，请在 frontend/.env.local 中设置 VITE_AMAP_KEY 与 VITE_AMAP_SECURITY_JS_CODE'))
  }

  // Must be set before AMap JS API script loads (per official JS API v2 doc)
  if (securityJsCode) {
    window._AMapSecurityConfig = {
      securityJsCode,
    }
  }

  amapPromise = AMapLoader.load({
    key,
    version: '2.0',
    plugins: [
      'AMap.Scale',
      'AMap.ToolBar',
      'AMap.ControlBar',
      'AMap.PolylineEditor',
      'AMap.CircleEditor',
      'AMap.MoveAnimation',
      'AMap.AutoComplete',
      'AMap.PlaceSearch',
      'AMap.Geocoder',
      'AMap.Driving',
    ],
  }).catch((err: any) => {
    amapPromise = null
    throw err
  })

  return amapPromise
}

export interface PlannedRouteResult {
  path: [number, number][]
  distanceKm: number
  durationMin: number
}

export function planDrivingRoute(
  AMap: any,
  origin: [number, number],
  dest: [number, number],
  maxPoints = 240
): Promise<PlannedRouteResult> {
  return new Promise((resolve, reject) => {
    const run = () => {
      try {
        const driving = new AMap.Driving({
          policy: AMap.DrivingPolicy?.LEAST_TIME ?? 0,
          extensions: 'base',
        })
        driving.search(origin, dest, (status: string, result: any) => {
          if (status !== 'complete' || !result?.routes?.length) {
            reject(new Error(result?.info || '高德驾车路径规划未返回有效结果'))
            return
          }
          const route = result.routes[0]
          const rawPath: [number, number][] = []
          for (const step of route.steps || []) {
            for (const pt of step.path || []) {
              const lng = Number((typeof pt.getLng === 'function' ? pt.getLng() : pt.lng).toFixed(6))
              const lat = Number((typeof pt.getLat === 'function' ? pt.getLat() : pt.lat).toFixed(6))
              if (
                rawPath.length === 0 ||
                rawPath[rawPath.length - 1][0] !== lng ||
                rawPath[rawPath.length - 1][1] !== lat
              ) {
                rawPath.push([lng, lat])
              }
            }
          }
          if (rawPath.length < 2) {
            rawPath.splice(0, rawPath.length, origin, dest)
          }
          let path = rawPath
          if (rawPath.length > maxPoints) {
            const step = (rawPath.length - 1) / (maxPoints - 1)
            path = []
            for (let i = 0; i < maxPoints; i++) {
              const idx = Math.min(rawPath.length - 1, Math.round(i * step))
              path.push(rawPath[idx])
            }
          }
          resolve({
            path,
            distanceKm: Math.round(((route.distance || 0) / 1000) * 10) / 10,
            durationMin: Math.max(1, Math.round((route.time || 0) / 60)),
          })
        })
      } catch (e: any) {
        reject(e)
      }
    }

    if (AMap.Driving) {
      run()
    } else if (AMap.plugin) {
      AMap.plugin(['AMap.Driving'], run)
    } else {
      reject(new Error('高德驾车规划插件未加载'))
    }
  })
}

export interface PlaceSuggestion {
  value: string
  name: string
  district: string
  address: string
  lng: number
  lat: number
}

export function searchPlaces(AMap: any, keyword: string): Promise<PlaceSuggestion[]> {
  const q = keyword.trim()
  if (!q) return Promise.resolve([])

  return new Promise(resolve => {
    const fallbackPlaceSearch = () => {
      try {
        const ps = new AMap.PlaceSearch({ city: '全国', pageSize: 10 })
        ps.search(q, (status: string, result: any) => {
          if (status !== 'complete' || !result?.poiList?.pois?.length) {
            resolve([])
            return
          }
          const items: PlaceSuggestion[] = result.poiList.pois
            .filter((p: any) => p.location)
            .map((p: any) => {
              const lng = Number((typeof p.location.getLng === 'function' ? p.location.getLng() : p.location.lng).toFixed(6))
              const lat = Number((typeof p.location.getLat === 'function' ? p.location.getLat() : p.location.lat).toFixed(6))
              const district = [p.pname, p.cityname, p.adname].filter(Boolean).join('')
              const addr = p.address && typeof p.address === 'string' ? p.address : ''
              return {
                value: p.name,
                name: p.name,
                district,
                address: addr ? `${district}${addr}` : district || p.name,
                lng,
                lat,
              }
            })
          resolve(items)
        })
      } catch {
        resolve([])
      }
    }

    const runAuto = () => {
      try {
        const ac = new AMap.AutoComplete({ city: '全国' })
        ac.search(q, (status: string, result: any) => {
          if (status !== 'complete' || !result?.tips?.length) {
            fallbackPlaceSearch()
            return
          }
          const items: PlaceSuggestion[] = result.tips
            .filter((t: any) => t.location && t.name)
            .slice(0, 10)
            .map((t: any) => {
              const loc = t.location
              const lng = Number((typeof loc.getLng === 'function' ? loc.getLng() : loc.lng).toFixed(6))
              const lat = Number((typeof loc.getLat === 'function' ? loc.getLat() : loc.lat).toFixed(6))
              const district = typeof t.district === 'string' ? t.district : ''
              const rawAddr = typeof t.address === 'string' ? t.address : ''
              const fullAddr = rawAddr ? (district && !rawAddr.startsWith(district) ? `${district}${rawAddr}` : rawAddr) : `${district}${t.name}`
              return {
                value: t.name,
                name: t.name,
                district,
                address: fullAddr || t.name,
                lng,
                lat,
              }
            })
          if (items.length > 0) {
            resolve(items)
          } else {
            fallbackPlaceSearch()
          }
        })
      } catch {
        fallbackPlaceSearch()
      }
    }

    if (AMap.AutoComplete) {
      runAuto()
    } else if (AMap.plugin) {
      AMap.plugin(['AMap.AutoComplete', 'AMap.PlaceSearch'], runAuto)
    } else {
      resolve([])
    }
  })
}

export function reverseGeocode(
  AMap: any,
  lng: number,
  lat: number
): Promise<{ address: string; district: string } | null> {
  return new Promise(resolve => {
    const run = () => {
      try {
        const geocoder = new AMap.Geocoder({ radius: 500 })
        geocoder.getAddress([lng, lat], (status: string, result: any) => {
          if (status === 'complete' && result?.regeocode) {
            const comp = result.regeocode.addressComponent || {}
            const district = [comp.province, comp.city, comp.district].filter(Boolean).join('')
            resolve({
              address: result.regeocode.formattedAddress || '',
              district,
            })
          } else {
            resolve(null)
          }
        })
      } catch {
        resolve(null)
      }
    }
    if (AMap.Geocoder) {
      run()
    } else if (AMap.plugin) {
      AMap.plugin(['AMap.Geocoder'], run)
    } else {
      resolve(null)
    }
  })
}

export function speedColor(speed: number): string {
  if (speed >= 80) return '#dc2626'
  if (speed >= 60) return '#f97316'
  if (speed >= 30) return '#2563eb'
  if (speed > 2) return '#10b981'
  return '#64748b'
}
