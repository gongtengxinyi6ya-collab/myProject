<template>
  <div class="admin-layout">
    <aside class="admin-side">
      <div class="admin-brand">
        <span class="brand-mark" style="width:30px;height:30px;font-size:15px;border-radius:8px;display:grid;place-items:center;background:linear-gradient(135deg,#2563eb,#06b6d4)">
          <el-icon><Setting /></el-icon>
        </span>
        EduCloud 管理后台
      </div>
      <nav class="admin-menu">
        <router-link to="/admin/dashboard" :class="{ active: route.name === 'adminDashboard' }">
          <el-icon><DataAnalysis /></el-icon> 监控看板
        </router-link>
        <router-link to="/admin/audit" :class="{ active: route.name === 'adminAudit' }">
          <el-icon><Checked /></el-icon> 资源审核
        </router-link>
        <router-link to="/admin/resources" :class="{ active: route.name === 'adminResources' }">
          <el-icon><Files /></el-icon> 资源管理
        </router-link>
        <router-link to="/admin/users" :class="{ active: route.name === 'adminUsers' }">
          <el-icon><User /></el-icon> 用户管理
        </router-link>
        <router-link to="/admin/audit-logs" :class="{ active: route.name === 'adminAuditLogs' }">
          <el-icon><Tickets /></el-icon> 审核记录
        </router-link>
        <router-link to="/">
          <el-icon><House /></el-icon> 返回用户端
        </router-link>
      </nav>
    </aside>
    <div class="admin-main">
      <div class="admin-top">
        <div style="font-weight: 600; display: flex; align-items: center; gap: 8px">
          <el-icon color="#2563eb"><Odometer /></el-icon> {{ route.meta.title }}
        </div>
        <div style="display: flex; align-items: center; gap: 12px">
          <el-tooltip :content="healthTip" placement="bottom">
            <el-tag :type="healthTagType" effect="plain" size="small">{{ healthText }}</el-tag>
          </el-tooltip>
          <span style="font-size: 13px; color: #64748b">{{ auth.user?.nickname || auth.user?.username }}</span>
          <el-button size="small" text type="danger" @click="logout">退出</el-button>
        </div>
      </div>
      <div class="admin-content">
        <router-view />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import { useAuthStore } from '../store'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

// 微服务在线状态：每 10s 调网关聚合健康接口实时探测（不再是静态标签）
const health = ref({ online: null, total: 5, services: {} })
let timer = null

const NAMES = { gateway: '网关', auth: '认证', resource: '资源', search: '检索', notification: '通知' }
const healthText = computed(() => {
  if (health.value.online === null) return '服务状态检测中…'
  return `${health.value.online}/${health.value.total} 微服务在线`
})
const healthTagType = computed(() => {
  if (health.value.online === null) return 'info'
  return health.value.online === health.value.total ? 'success' : 'danger'
})
const healthTip = computed(() => {
  const s = health.value.services || {}
  const parts = Object.keys(NAMES).map((k) => `${NAMES[k]}：${s[k] === 'ok' ? '在线' : s[k] ? '异常' : '未知'}`)
  return parts.join('　') + '（每 10 秒自动刷新）'
})

async function loadHealth() {
  try {
    const d = await api.healthServices()
    health.value = { online: d.online, total: d.total, services: d.services || {} }
  } catch {
    health.value = { online: 0, total: health.value.total, services: {} }
  }
}

onMounted(() => {
  loadHealth()
  timer = setInterval(() => { if (!document.hidden) loadHealth() }, 10000)
})
onUnmounted(() => clearInterval(timer))

function logout() {
  auth.logout()
  router.push('/login')
}
</script>
