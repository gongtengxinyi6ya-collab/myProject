import axios from 'axios'
import { ElMessage } from 'element-plus'

const http = axios.create({ baseURL: '/api/v1', timeout: 20000 })

// 登录态失效（token 过期/被禁用/版本变更）：清除本地会话并跳转登录页，登录后回到原页面
let redirecting = false
function handleUnauthorized() {
  localStorage.removeItem('educloud_token')
  localStorage.removeItem('educloud_user')
  if (redirecting || window.location.pathname.startsWith('/login')) return
  redirecting = true
  const redirect = encodeURIComponent(window.location.pathname + window.location.search)
  window.location.assign(`/login?redirect=${redirect}`)
}

http.interceptors.request.use((cfg) => {
  const token = localStorage.getItem('educloud_token')
  if (token) cfg.headers.Authorization = `Bearer ${token}`
  return cfg
})

http.interceptors.response.use(
  (res) => {
    const body = res.data
    if (body && typeof body.code !== 'undefined' && body.code !== 0) {
      if (body.code === 40100) handleUnauthorized()
      if (!res.config?.silent) ElMessage.error(body.message || '请求失败')
      return Promise.reject(new Error(body.message || '请求失败'))
    }
    return body ? body.data : res.data
  },
  (err) => {
    const body = err.response?.data
    const msg = body?.message || err.message || '网络异常'
    if (err.response?.status === 401) handleUnauthorized()
    if (!err.config?.silent) ElMessage.error(msg)
    return Promise.reject(new Error(msg))
  },
)

export const api = {
  // auth
  register: (p) => http.post('/auth/register', p),
  login: (p) => http.post('/auth/login', p),
  me: () => http.get('/auth/me'),
  changePassword: (p) => http.put('/auth/password', p),
  updateProfile: (p) => http.put('/auth/profile', p),
  healthServices: () => http.get('/health/services', { silent: true }),
  // resources
  listResources: (params) => http.get('/resources', { params }),
  getResource: (id) => http.get(`/resources/${id}`),
  downloadURL: (id) => http.get(`/resources/${id}/download-url`),
  previewURL: (id) => http.get(`/resources/${id}/preview-url`),
  uploadURL: (p) => http.post('/resources/upload-url', p),
  createResource: (p) => http.post('/resources', p),
  updateResource: (id, p) => http.put(`/resources/${id}`, p),
  deleteResource: (id) => http.delete(`/resources/${id}`),
  toggleFavorite: (id) => http.post(`/resources/${id}/favorite`),
  myFavorites: () => http.get('/my/favorites'),
  myResources: () => http.get('/my/resources'),
  listComments: (id) => http.get(`/resources/${id}/comments`),
  addComment: (id, content) => http.post(`/resources/${id}/comments`, { content }),
  // search
  search: (params) => http.get('/search/resources', { params }),
  hot: (limit = 8) => http.get('/search/hot', { params: { limit } }),
  facets: () => http.get('/search/facets'),
  // notifications
  notifications: () => http.get('/notifications'),
  unreadCount: () => http.get('/notifications/unread-count', { silent: true }),
  readNotification: (id) => http.post(`/notifications/${id}/read`),
  readAllNotifications: () => http.post('/notifications/read-all'),
  // admin
  adminUsers: (params) => http.get('/admin/users', { params }),
  setUserStatus: (id, status) => http.put(`/admin/users/${id}/status`, { status }),
  adminResources: (params) => http.get('/admin/resources', { params }),
  auditResource: (id, p) => http.post(`/admin/resources/${id}/audit`, p),
  adminStats: () => http.get('/admin/stats'),
  adminAudits: (params) => http.get('/admin/audits', { params }),
}

// 预签名直传 MinIO：PUT 二进制到 upload_url，onProgress 回调上传百分比
export function putToPresigned(url, file, onProgress) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest()
    xhr.open('PUT', url)
    xhr.setRequestHeader('Content-Type', file.type || 'application/octet-stream')
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && onProgress) onProgress(Math.round((e.loaded / e.total) * 100))
    }
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) resolve()
      else reject(new Error(`上传失败 (${xhr.status})`))
    }
    xhr.onerror = () => reject(new Error('上传失败：网络异常'))
    xhr.onabort = () => reject(new Error('上传已取消'))
    xhr.send(file)
  })
}
