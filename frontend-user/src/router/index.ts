import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { internalRedirect } from '@/utils/navigation'

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/',
      redirect: '/home'
    },
    {
      path: '/home',
      name: 'Home',
      component: () => import('@/views/HomeView.vue'),
      meta: { public: true, title: '首页' }
    },
    {
      path: '/login',
      name: 'Login',
      component: () => import('@/views/LoginView.vue'),
      meta: { public: true, title: '登录' }
    },
    {
      path: '/register',
      name: 'Register',
      component: () => import('@/views/RegisterView.vue'),
      meta: { public: true, title: '注册' }
    },
    {
      path: '/dashboard',
      name: 'Dashboard',
      component: () => import('@/views/DashboardView.vue'),
      meta: { title: '仪表盘' }
    },
    {
      path: '/keys',
      name: 'Keys',
      component: () => import('@/views/KeysView.vue'),
      meta: { title: 'API 密钥' }
    },
    {
      path: '/usage',
      name: 'Usage',
      component: () => import('@/views/UsageView.vue'),
      meta: { title: '使用记录' }
    },
    {
      path: '/announcements',
      name: 'Announcements',
      component: () => import('@/views/AnnouncementsView.vue'),
      meta: { title: '公告' }
    },
    {
      path: '/profile',
      name: 'Profile',
      component: () => import('@/views/ProfileView.vue'),
      meta: { title: '个人资料' }
    },
    {
      path: '/recharge',
      name: 'Recharge',
      component: () => import('@/views/RechargeView.vue'),
      meta: { title: '充值' }
    },
    {
      path: '/plans',
      name: 'Plans',
      component: () => import('@/views/PlansView.vue'),
      meta: { title: '套餐中心' }
    },
    {
      path: '/wallet',
      name: 'Wallet',
      component: () => import('@/views/WalletView.vue'),
      meta: { title: '资金钱包' }
    },
    {
      path: '/trading',
      name: 'Trading',
      component: () => import('@/views/TradingView.vue'),
      meta: { title: '交易市场' }
    },
    {
      path: '/organizations',
      name: 'Organizations',
      component: () => import('@/views/OrganizationsView.vue'),
      meta: { title: '企业空间' }
    },
    {
      path: '/organizations/invitations/:token',
      name: 'OrganizationInvitation',
      component: () => import('@/views/OrganizationInvitationView.vue'),
      meta: { title: '加入企业' }
    },
    {
      path: '/organizations/:organizationId/recharge',
      name: 'OrganizationRecharge',
      component: () => import('@/views/RechargeView.vue'),
      meta: { title: '企业充值' }
    },
    ...['dashboard', 'members', 'keys', 'usage', 'billing', 'audit', 'settings'].map((section) => ({
      path: `/organizations/:organizationId/${section}`,
      name: `Organization${section.slice(0, 1).toUpperCase()}${section.slice(1)}`,
      component: () => import('@/views/OrganizationWorkspaceView.vue'),
      props: { section },
      meta: { title: `企业${section}` }
    })),
    {
      path: '/:pathMatch(.*)*',
      name: 'NotFound',
      component: () => import('@/views/NotFoundView.vue'),
      meta: { public: true, title: '页面不存在' }
    }
  ],
  scrollBehavior() {
    return { top: 0 }
  }
})

router.beforeEach((to) => {
  const auth = useAuthStore()
  auth.restore()
  document.title = `${String(to.meta.title || '用户端')} - ${auth.siteName}`
  if (to.meta.public) {
    if (auth.isAuthenticated && (to.path === '/login' || to.path === '/register')) {
      return internalRedirect(to.query.redirect)
    }
    return true
  }
  if (!auth.isAuthenticated) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  return true
})

export default router
