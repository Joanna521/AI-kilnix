import { createRouter, createWebHashHistory } from 'vue-router'
import { useAuthStore } from '@/stores/auth'

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/login', name: 'login', component: () => import('@/views/Login.vue') },
    { path: '/', name: 'home', component: () => import('@/views/Home.vue') },
    { path: '/new', name: 'new', component: () => import('@/views/New.vue') },
    { path: '/accounts', name: 'accounts', component: () => import('@/views/Accounts.vue') },
    { path: '/project/:id', name: 'project', component: () => import('@/views/Project.vue'), props: true },
    {
      path: '/system/config',
      name: 'system-config',
      component: () => import('@/views/SystemConfig.vue'),
      meta: { superAdmin: true }
    },
    {
      path: '/system/upgrade',
      name: 'system-upgrade',
      component: () => import('@/views/SelfDev.vue'),
      meta: { superAdmin: true }
    },
    { path: '/:pathMatch(.*)*', redirect: '/' }
  ]
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (to.path === '/login') {
    if (auth.token) return '/'
    return true
  }
  if (!auth.token) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  if (!auth.user) {
    await auth.loadMe()
  }
  if (!auth.token) return '/login'
  if (to.meta.superAdmin && !auth.isSuperAdmin) return '/'
  return true
})

export default router
