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
          <el-tag type="success" effect="plain" size="small">5 个微服务在线</el-tag>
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
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../store'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()

function logout() {
  auth.logout()
  router.push('/login')
}
</script>
