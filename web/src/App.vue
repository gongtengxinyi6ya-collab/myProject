<template>
  <router-view />
</template>

<script setup>
import { onMounted, onUnmounted } from 'vue'
import { useAuthStore } from './store'

// 登录后每 30s 轮询一次未读通知数（配合审核事件写入的站内信，无需手动刷新页面）
const auth = useAuthStore()
let timer = null
onMounted(() => {
  timer = setInterval(() => {
    if (auth.isLogin && !document.hidden) auth.refreshUnread()
  }, 30000)
})
onUnmounted(() => clearInterval(timer))
</script>
