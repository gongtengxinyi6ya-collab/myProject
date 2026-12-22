import { defineStore } from 'pinia'
import { api } from './api'

export const useAuthStore = defineStore('auth', {
  state: () => ({
    token: localStorage.getItem('educloud_token') || '',
    user: JSON.parse(localStorage.getItem('educloud_user') || 'null'),
    unread: 0,
  }),
  getters: {
    isLogin: (s) => !!s.token,
    isAdmin: (s) => s.user?.role === 'admin',
    roleLabel: (s) => ({ student: '学生', teacher: '教师', admin: '管理员' }[s.user?.role] || ''),
  },
  actions: {
    setSession({ token, user }) {
      this.token = token
      this.user = user
      localStorage.setItem('educloud_token', token)
      localStorage.setItem('educloud_user', JSON.stringify(user))
    },
    // 修改密码后旧 token 立即失效，后端会返回新 token：只替换 token，保持当前会话
    setToken(token) {
      this.token = token
      localStorage.setItem('educloud_token', token)
    },
    setUser(user) {
      this.user = user
      localStorage.setItem('educloud_user', JSON.stringify(user))
    },
    logout() {
      this.token = ''
      this.user = null
      this.unread = 0
      localStorage.removeItem('educloud_token')
      localStorage.removeItem('educloud_user')
    },
    async refreshUnread() {
      if (!this.token) return
      try {
        const d = await api.unreadCount()
        this.unread = d.count || 0
      } catch { /* ignore */ }
    },
  },
})
