import type { RouteRecordRaw } from 'vue-router'
import { marketingRoutes } from './modules/marketing/routes'
import { requestTraceTitle } from './modules/request-trace/display'

// Host route registration stays one spread, independent of the number of extensions.
export const customExtensionRoutes: RouteRecordRaw[] = [
  {
    path: '/admin/bot-notify',
    name: 'AdminBotNotify',
    component: () => import('./modules/bot-notify/BotNotifyView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: '消息机器人' },
  },
  {
    path: '/admin/gateway-log-archive',
    name: 'AdminGatewayLogArchive',
    component: () => import('./modules/gateway-log-archive/GatewayLogArchiveView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: '网关日志存储' },
  },
  {
    path: '/admin/invoices',
    name: 'AdminInvoices',
    component: () => import('./modules/invoices/AdminInvoiceView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: '发票管理' },
  },
  {
    path: '/invoices',
    name: 'Invoices',
    component: () => import('./modules/invoices/InvoiceView.vue'),
    meta: { requiresAuth: true, requiresAdmin: false, title: '发票管理' },
  },
  {
    path: '/admin/iq-monitor',
    name: 'AdminIQMonitor',
    component: () => import('./modules/iq-monitor/AdminIQMonitorView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: '降智监测' },
  },
  {
    path: '/iq-monitor',
    name: 'IQMonitor',
    component: () => import('./modules/iq-monitor/IQMonitorView.vue'),
    meta: { requiresAuth: true, requiresAdmin: false, title: '降智监测' },
  },
  {
    path: '/admin/request-trace',
    name: 'AdminRequestTrace',
    component: () => import('./modules/request-trace/RequestTraceView.vue'),
    props: { admin: true },
    meta: { requiresAuth: true, requiresAdmin: true, title: requestTraceTitle },
  },
  {
    path: '/request-trace',
    name: 'RequestTrace',
    component: () => import('./modules/request-trace/RequestTraceView.vue'),
    meta: { requiresAuth: true, requiresAdmin: false, title: requestTraceTitle },
  },
  {
    path: '/admin/guide',
    name: 'AdminUserGuide',
    component: () => import('./modules/user-guide/AdminGuideView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: '用户手册' },
  },
  ...marketingRoutes,
  {
    path: '/',
    name: 'PremiumHome',
    component: () => import('@/features/premium-home/runtime/PremiumHomeView.vue'),
    meta: {
      requiresAuth: false,
      title: 'Home'
    }
  },
  {
    path: '/docs',
    name: 'UserGuideDocs',
    component: () => import('./modules/user-guide/GuideView.vue'),
    meta: {
      requiresAuth: false,
      title: '文档中心'
    }
  },
  {
    path: '/playground',
    name: 'Playground',
    component: () => import('@/extensions/modules/playground/PlaygroundView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: false,
      title: 'Playground',
      titleKey: 'playground.title',
      descriptionKey: 'playground.description'
    }
  },
  {
    path: '/recharge-campaigns/:id',
    name: 'RechargeCampaignLanding',
    component: () => import('@/extensions/modules/recharge-campaigns/RechargeCampaignLandingView.vue'),
    meta: { requiresAuth: false, title: '充值活动' }
  },
  {
    path: '/admin/operations',
    name: 'AdminOperations',
    component: () => import('@/extensions/modules/operations-analytics/OperationsFinanceView.vue'),
    meta: {
      requiresAuth: true,
      requiresAdmin: true,
      title: 'Operations Analysis',
      titleKey: 'admin.operations.title',
      descriptionKey: 'admin.operations.description'
    }
  },
  {
    path: '/admin/operations/conversion',
    name: 'AdminOperationsConversion',
    redirect: to => ({ path: '/admin/operations', query: to.query }),
  },
  {
    path: '/admin/orders/campaigns',
    name: 'AdminRechargeCampaigns',
    component: () => import('@/extensions/modules/recharge-campaigns/AdminRechargeCampaignsView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, requiresPayment: true, title: 'Recharge Campaigns', titleKey: 'nav.rechargeCampaigns' }
  },
  {
    path: '/admin/custom-extensions',
    name: 'AdminCustomExtensions',
    component: () => import('./views/CustomExtensionsView.vue'),
    meta: { requiresAuth: true, requiresAdmin: true, title: '二开插件管理' },
  },
]
