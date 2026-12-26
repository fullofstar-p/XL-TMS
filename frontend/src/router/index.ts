import { createRouter, createWebHistory } from 'vue-router'
import MainLayout from '@/layouts/MainLayout.vue'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      component: MainLayout,
      redirect: '/dashboard',
      children: [
        {
          path: 'dashboard',
          name: 'dashboard',
          component: () => import('@/views/Dashboard.vue'),
          meta: { title: '工作看板', subtitle: '全局运营态势与运单执行看板' },
        },
        {
          path: 'dispatch',
          name: 'dispatch',
          component: () => import('@/views/Dispatch.vue'),
          meta: { title: '实时调度', subtitle: '高德地图全车队准实时监控与回放指挥' },
        },
        {
          path: 'fleet',
          name: 'fleet',
          component: () => import('@/views/Fleet.vue'),
          meta: { title: '车队管理', subtitle: '四大车队台账、52 台车辆与司机档案' },
        },
        {
          path: 'routes',
          name: 'routes',
          component: () => import('@/views/Routes.vue'),
          meta: { title: '线路管理', subtitle: '历史轨迹提取线路与偏航规则配置' },
        },
        {
          path: 'stations',
          name: 'stations',
          component: () => import('@/views/Stations.vue'),
          meta: { title: '配送站点', subtitle: '马驹桥枢纽、热点聚类站点与电子围栏' },
        },
        {
          path: 'trajectory',
          name: 'trajectory',
          component: () => import('@/views/Trajectory.vue'),
          meta: { title: '车辆轨迹', subtitle: '分段速度着色、停留气泡与同步回放曲线' },
        },
        {
          path: 'cleaning',
          name: 'cleaning',
          component: () => import('@/views/Cleaning.vue'),
          meta: { title: '轨迹清洗', subtitle: '规则链治理引擎与双轨对比工作台' },
        },
        {
          path: 'alerts',
          name: 'alerts',
          component: () => import('@/views/Alerts.vue'),
          meta: { title: '司机告警', subtitle: '告警规则解析、处置闭环与安全评分排行' },
        },
        {
          path: 'marketing',
          name: 'marketing',
          component: () => import('@/views/Marketing.vue'),
          meta: { title: '司机画像与营销', subtitle: '基于真实轨迹的司机分群画像与加油/充电/权益套餐推荐' },
        },
      ],
    },
  ],
})

export default router
