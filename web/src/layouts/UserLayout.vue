<template>
  <div>
    <header class="topbar">
      <div class="topbar-inner">
        <router-link to="/" class="brand">
          <span class="brand-mark"><el-icon><School /></el-icon></span>
          EduCloud 智慧教育
        </router-link>
        <nav class="nav-links">
          <router-link to="/" :class="{ active: route.name === 'home' }">首页</router-link>
          <router-link to="/resources" :class="{ active: route.name === 'resources' }">资源检索</router-link>
          <router-link v-if="auth.isLogin" to="/upload" :class="{ active: route.name === 'upload' }">上传资源</router-link>
          <router-link v-if="auth.isLogin" to="/my/resources" :class="{ active: route.name === 'myResources' }">我的资源</router-link>
          <router-link v-if="auth.isLogin" to="/my/favorites" :class="{ active: route.name === 'myFavorites' }">我的收藏</router-link>
          <router-link v-if="auth.isAdmin" to="/admin" :class="{ active: route.path.startsWith('/admin') }">管理后台</router-link>
        </nav>
        <div class="top-actions">
          <template v-if="auth.isLogin">
            <el-badge :value="auth.unread" :hidden="!auth.unread" :max="99">
              <router-link to="/notifications" class="notice-btn" title="消息通知">
                <el-icon :size="20"><Bell /></el-icon>
              </router-link>
            </el-badge>
            <el-dropdown @command="onCommand">
              <span class="user-chip">
                <el-avatar :size="28" style="background: #2563eb">{{ (auth.user?.nickname || auth.user?.username || 'U').slice(0, 1) }}</el-avatar>
                <span>{{ auth.user?.nickname || auth.user?.username }}</span>
                <el-tag size="small" effect="plain">{{ auth.roleLabel }}</el-tag>
              </span>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item command="account">账号设置</el-dropdown-item>
                  <el-dropdown-item command="notifications">消息通知</el-dropdown-item>
                  <el-dropdown-item v-if="auth.isAdmin" command="admin">管理后台</el-dropdown-item>
                  <el-dropdown-item divided command="logout">退出登录</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </template>
          <template v-else>
            <el-button text type="primary" @click="router.push('/login')">登录</el-button>
            <el-button type="primary" round @click="router.push({ path: '/login', query: { tab: 'register' } })">免费注册</el-button>
          </template>
        </div>
      </div>
    </header>
    <main class="page-wrap">
      <router-view />
    </main>
    <AccountDialog v-model="accountOpen" />
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../store'
import AccountDialog from '../components/AccountDialog.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const accountOpen = ref(false)

function onCommand(cmd) {
  if (cmd === 'account') {
    accountOpen.value = true
  } else if (cmd === 'logout') {
    auth.logout()
    router.push('/')
  } else if (cmd === 'admin') {
    router.push('/admin')
  } else if (cmd === 'notifications') {
    router.push('/notifications')
  }
}
</script>

<style scoped>
.notice-btn { display: inline-flex; padding: 6px; border-radius: 8px; color: #475569; }
.notice-btn:hover { background: #eef4ff; color: var(--brand); }
.user-chip { display: flex; align-items: center; gap: 8px; cursor: pointer; font-size: 14px; color: #1f2937; }
</style>
