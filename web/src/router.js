import { createRouter, createWebHistory } from 'vue-router'
import { useAuthStore } from './store'
import UserLayout from './layouts/UserLayout.vue'
import AdminLayout from './layouts/AdminLayout.vue'

const routes = [
  {
    path: '/login',
    name: 'login',
    component: () => import('./views/Login.vue'),
    meta: { title: '登录 / 注册' },
  },
  {
    path: '/',
    component: UserLayout,
    children: [
      { path: '', name: 'home', component: () => import('./views/Home.vue'), meta: { title: '首页' } },
      { path: 'resources', name: 'resources', component: () => import('./views/ResourceList.vue'), meta: { title: '资源检索' } },
      { path: 'resources/:id', name: 'detail', component: () => import('./views/ResourceDetail.vue'), meta: { title: '资源详情' } },
      { path: 'upload', name: 'upload', component: () => import('./views/Upload.vue'), meta: { title: '上传资源', auth: true } },
      { path: 'my/resources', name: 'myResources', component: () => import('./views/MyResources.vue'), meta: { title: '我的资源', auth: true } },
      { path: 'my/favorites', name: 'myFavorites', component: () => import('./views/MyFavorites.vue'), meta: { title: '我的收藏', auth: true } },
      { path: 'notifications', name: 'notifications', component: () => import('./views/Notifications.vue'), meta: { title: '消息通知', auth: true } },
    ],
  },
  {
    path: '/admin',
    component: AdminLayout,
    meta: { auth: true, admin: true },
    children: [
      { path: '', redirect: '/admin/dashboard' },
      { path: 'dashboard', name: 'adminDashboard', component: () => import('./views/admin/Dashboard.vue'), meta: { title: '监控看板' } },
      { path: 'audit', name: 'adminAudit', component: () => import('./views/admin/Audit.vue'), meta: { title: '资源审核' } },
      { path: 'resources', name: 'adminResources', component: () => import('./views/admin/Resources.vue'), meta: { title: '资源管理' } },
      { path: 'users', name: 'adminUsers', component: () => import('./views/admin/Users.vue'), meta: { title: '用户管理' } },
      { path: 'audit-logs', name: 'adminAuditLogs', component: () => import('./views/admin/AuditLogs.vue'), meta: { title: '审核记录' } },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
  scrollBehavior: () => ({ top: 0 }),
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  document.title = `${to.meta.title || '首页'} · EduCloud 智慧教育资源共享平台`
  if (to.meta.auth && !auth.isLogin) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  if (to.meta.admin && !auth.isAdmin) {
    return { path: '/' }
  }
  if (auth.isLogin) auth.refreshUnread()
  return true
})

export default router
