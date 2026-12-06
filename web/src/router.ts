import { createRouter, createWebHashHistory } from 'vue-router'

const router = createRouter({
  history: createWebHashHistory(),
  routes: [
    { path: '/', name: 'home', component: () => import('@/views/Home.vue') },
    { path: '/new', name: 'new', component: () => import('@/views/New.vue') },
    { path: '/project/:id', name: 'project', component: () => import('@/views/Project.vue'), props: true },
    { path: '/:pathMatch(.*)*', redirect: '/' }
  ]
})

export default router
