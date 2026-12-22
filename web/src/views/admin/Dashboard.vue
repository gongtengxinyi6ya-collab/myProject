<template>
  <div v-loading="loading">
    <div class="stat-grid">
      <div class="stat-card">
        <span class="icon" style="background: linear-gradient(135deg,#2563eb,#3b82f6)"><el-icon><Files /></el-icon></span>
        <div class="label">资源总数</div>
        <div class="value">{{ totals.resources }}</div>
      </div>
      <div class="stat-card">
        <span class="icon" style="background: linear-gradient(135deg,#10b981,#14b8a6)"><el-icon><View /></el-icon></span>
        <div class="label">累计浏览</div>
        <div class="value">{{ totals.views }}</div>
      </div>
      <div class="stat-card">
        <span class="icon" style="background: linear-gradient(135deg,#f97316,#ef4444)"><el-icon><Download /></el-icon></span>
        <div class="label">累计下载</div>
        <div class="value">{{ totals.downloads }}</div>
      </div>
      <div class="stat-card">
        <span class="icon" style="background: linear-gradient(135deg,#8b5cf6,#a855f7)"><el-icon><ChatDotRound /></el-icon></span>
        <div class="label">评论数</div>
        <div class="value">{{ totals.comments }}</div>
      </div>
      <div class="stat-card">
        <span class="icon" style="background: linear-gradient(135deg,#ec4899,#f43f5e)"><el-icon><Star /></el-icon></span>
        <div class="label">收藏数</div>
        <div class="value">{{ totals.favorites }}</div>
      </div>
    </div>

    <div style="display: grid; grid-template-columns: 1.1fr 1fr; gap: 16px">
      <div class="panel" style="margin-top: 0">
        <h3>资源审核状态分布</h3>
        <div v-for="s in statusList" :key="s.key" style="margin-bottom: 16px">
          <div style="display: flex; justify-content: space-between; font-size: 13px; margin-bottom: 6px">
            <span>{{ STATUS_META[s.key]?.label || s.key }}</span>
            <b>{{ s.count }}（{{ pct(s.count) }}）</b>
          </div>
          <el-progress :percentage="pct(s.count)" :stroke-width="10" :color="statusColor(s.key)" :show-text="false" />
        </div>
        <h3 style="margin-top: 22px">用户角色构成</h3>
        <div style="display: flex; gap: 12px; flex-wrap: wrap">
          <div v-for="r in roles" :key="r.key" class="role-box">
            <div class="role-count">{{ r.count }}</div>
            <div class="role-label">{{ roleLabel(r.key) }}</div>
          </div>
        </div>
      </div>

      <div class="panel" style="margin-top: 0">
        <h3>近 7 天资源发布趋势</h3>
        <div class="trend-wrap">
          <div v-for="d in trendFull" :key="d.day" class="trend-col">
            <div class="trend-val">{{ d.count }}</div>
            <div class="trend-bar" :style="{ height: `${Math.max(6, d.count / maxTrend * 130)}px` }"></div>
            <div class="trend-day">{{ d.day.slice(5) }}</div>
          </div>
        </div>
      </div>
    </div>

    <div class="panel">
      <h3><el-icon><Trophy /></el-icon> 热门资源 TOP 5</h3>
      <el-table :data="top" size="default">
        <el-table-column type="index" label="#" width="50" />
        <el-table-column prop="title" label="资源标题" min-width="220" />
        <el-table-column prop="owner_name" label="上传者" width="130" />
        <el-table-column prop="subject" label="学科" width="90" />
        <el-table-column prop="view_count" label="浏览" width="80" />
        <el-table-column prop="download_count" label="下载" width="80" />
      </el-table>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../../api'
import { STATUS_META } from '../../format'

const loading = ref(true)
const totals = ref({ resources: 0, views: 0, downloads: 0, comments: 0, favorites: 0 })
const statusList = ref([])
const roles = ref([])
const top = ref([])
const trend = ref([])

const maxTrend = computed(() => Math.max(1, ...trend.value.map((d) => d.count)))

function dayStr(d) {
  const p = (x) => String(x).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
}

const trendFull = computed(() => {
  const m = Object.fromEntries(trend.value.map((d) => [d.day, d.count]))
  const out = []
  const now = new Date()
  for (let i = 6; i >= 0; i--) {
    const d = new Date(now)
    d.setDate(now.getDate() - i)
    out.push({ day: dayStr(d), count: m[dayStr(d)] || 0 })
  }
  return out
})

const pct = (n) => {
  const sum = statusList.value.reduce((a, b) => a + b.count, 0) || 1
  return Math.round((n / sum) * 100)
}
const statusColor = (k) => ({ approved: '#10b981', pending: '#f59e0b', rejected: '#ef4444', offline: '#94a3b8' }[k] || '#3b82f6')
const roleLabel = (k) => ({ student: '学生', teacher: '教师', admin: '管理员' }[k] || k)

onMounted(async () => {
  try {
    const d = await api.adminStats()
    totals.value = d.totals || totals.value
    statusList.value = d.resource_status || []
    roles.value = d.user_roles || []
    top.value = d.top_resources || []
    trend.value = d.trend || []
  } finally {
    loading.value = false
  }
})
</script>

<style scoped>
.role-box { flex: 1; min-width: 90px; background: #f8fafc; border-radius: 10px; padding: 14px; text-align: center; }
.role-count { font-size: 22px; font-weight: 700; color: #0f172a; }
.role-label { font-size: 12px; color: #64748b; margin-top: 2px; }
.trend-wrap { display: flex; align-items: flex-end; gap: 10px; height: 200px; padding: 8px 6px 0; }
.trend-col { flex: 1; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; }
.trend-val { font-size: 12px; color: #475569; margin-bottom: 4px; }
.trend-bar { width: 60%; border-radius: 6px 6px 0 0; background: linear-gradient(180deg, #3b82f6, #93c5fd); min-height: 6px; }
.trend-day { font-size: 11px; color: #94a3b8; margin-top: 6px; }
</style>
