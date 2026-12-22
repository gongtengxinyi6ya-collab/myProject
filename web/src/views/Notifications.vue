<template>
  <div>
    <div class="section-title">
      <h2>消息通知 <el-tag v-if="auth.unread" type="danger" size="small" style="margin-left: 8px">{{ auth.unread }} 条未读</el-tag></h2>
      <el-button v-if="auth.unread" size="small" text type="primary" @click="readAll">全部标为已读</el-button>
    </div>
    <div v-loading="loading" class="panel" style="margin-top: 0; padding: 10px 22px">
      <div v-for="n in items" :key="n.id" class="notice-row" :class="{ unread: !n.read }" @click="markRead(n)">
        <div class="notice-icon" :style="{ background: !n.read ? '#e6efff' : '#f1f5f9', color: !n.read ? '#2563eb' : '#94a3b8' }">
          <el-icon :size="18"><BellFilled v-if="!n.read" /><Bell v-else /></el-icon>
        </div>
        <div style="flex: 1; min-width: 0">
          <div class="notice-title">
            {{ n.title }}
            <el-tag v-if="!n.read" size="small" type="danger" effect="plain" style="margin-left: 6px">未读</el-tag>
            <el-tag size="small" type="info" effect="plain" style="margin-left: 6px">审核通知</el-tag>
          </div>
          <div class="notice-content">{{ n.content }}</div>
          <div class="notice-time">{{ formatTime(n.created_at) }}</div>
        </div>
      </div>
      <el-empty v-if="!loading && !items.length" description="暂无通知" :image-size="80" />
    </div>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../api'
import { formatTime } from '../format'
import { useAuthStore } from '../store'

const auth = useAuthStore()
const loading = ref(true)
const items = ref([])

async function load() {
  loading.value = true
  try {
    const d = await api.notifications()
    items.value = d.items || []
  } finally {
    loading.value = false
  }
}

async function markRead(n) {
  if (n.read) return
  await api.readNotification(n.id)
  n.read = true
  auth.refreshUnread()
}

async function readAll() {
  await api.readAllNotifications()
  items.value.forEach((n) => (n.read = true))
  auth.refreshUnread()
}

onMounted(load)
</script>

<style scoped>
.notice-row { display: flex; gap: 14px; padding: 16px 4px; border-bottom: 1px dashed #eef2f7; cursor: pointer; }
.notice-row:last-child { border-bottom: none; }
.notice-row.unread { background: #f8fbff; margin: 0 -18px; padding-left: 22px; padding-right: 22px; }
.notice-icon { width: 38px; height: 38px; border-radius: 10px; display: grid; place-items: center; flex-shrink: 0; }
.notice-title { font-weight: 600; font-size: 14px; color: #0f172a; }
.notice-content { font-size: 13px; color: #475569; margin-top: 4px; line-height: 1.6; }
.notice-time { font-size: 12px; color: #94a3b8; margin-top: 4px; }
</style>
