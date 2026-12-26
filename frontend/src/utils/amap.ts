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
    ],
  }).catch((err: any) => {
    amapPromise = null
    throw err
  })

  return amapPromise
}

export function speedColor(speed: number): string {
  if (speed >= 80) return '#dc2626'
  if (speed >= 60) return '#f97316'
  if (speed >= 30) return '#2563eb'
  if (speed > 2) return '#10b981'
  return '#64748b'
}
