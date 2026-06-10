import { createRouter, createWebHistory } from 'vue-router'

const routes = [
  { path: '/login', component: () => import('./views/Login.vue'), meta: { public: true } },
  { path: '/', component: () => import('./views/Dashboard.vue') },
  { path: '/servers', component: () => import('./views/Servers.vue') },
  { path: '/servers/:id', component: () => import('./views/ServerDetail.vue') },
  { path: '/repos', component: () => import('./views/Repos.vue') },
  { path: '/projects', component: () => import('./views/Projects.vue') },
  { path: '/projects/:id', component: () => import('./views/ProjectDetail.vue') },
  { path: '/templates', component: () => import('./views/Templates.vue') },
  { path: '/monitor', component: () => import('./views/Monitor.vue') },
  { path: '/terminal', component: () => import('./views/Terminal.vue') },
  { path: '/settings', component: () => import('./views/Settings.vue') },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

export default router
