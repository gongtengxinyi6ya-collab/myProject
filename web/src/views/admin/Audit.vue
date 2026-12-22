<template>
  <div>
    <el-alert type="info" :closable="false" show-icon style="margin-bottom: 14px; border-radius: 10px">
      <template #title>审核队列：教师/学生上传的资源默认待审核，审核通过后才会出现在公开检索与首页中；审核结果通过 NATS 事件实时通知上传者。</template>
    </el-alert>
    <el-card shadow="never" style="border-radius: 14px">
      <div style="display: flex; gap: 10px; margin-bottom: 14px">
        <el-input v-model="q" placeholder="按标题或上传者搜索" clearable style="max-width: 280px" @keyup.enter="load" />
        <el-button type="primary" :icon="Search" @click="load">搜索</el-button>
        <div style="flex: 1"></div>
        <el-tag type="warning">待审核 {{ pendingCount }} 条</el-tag>
      </div>
      <el-table :data="items" v-loading="loading" style="width: 100%">
        <el-table-column prop="id" label="ID" width="64" />
        <el-table-column label="资源" min-width="280">
          <template #default="{ row }">
            <b>{{ row.title }}</b>
            <div style="font-size: 12px; color: #94a3b8; margin-top: 2px">{{ row.description }}</div>
          </template>
        </el-table-column>
        <el-table-column label="分类" width="150">
          <template #default="{ row }">{{ typeMeta(row.type).label }} · {{ row.subject }} · {{ row.grade }}</template>
        </el-table-column>
        <el-table-column prop="owner_name" label="上传者" width="110" />
        <el-table-column label="文件" width="130">
          <template #default="{ row }">{{ row.format?.toUpperCase() }} / {{ formatSize(row.file_size) }}</template>
        </el-table-column>
        <el-table-column label="上传时间" width="150">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="210" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="success" @click="audit(row, 'approve')">通过</el-button>
            <el-button size="small" type="danger" @click="audit(row, 'reject')">驳回</el-button>
            <el-button size="small" text type="primary" @click="router.push(`/resources/${row.id}`)">详情</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && !items.length" description="审核队列已清空，暂无待审核资源" />
    </el-card>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search } from '@element-plus/icons-vue'
import { api } from '../../api'
import { formatSize, formatTime, typeMeta } from '../../format'

const router = useRouter()
const loading = ref(true)
const items = ref([])
const pendingCount = ref(0)
const q = ref('')

async function load() {
  loading.value = true
  try {
    const d = await api.adminResources({ status: 'pending', q: q.value, pageSize: 100 })
    items.value = d.items || []
    pendingCount.value = d.total || 0
  } finally {
    loading.value = false
  }
}

async function audit(row, action) {
  let reason = action === 'approve' ? '内容符合教学规范' : ''
  if (action === 'reject') {
    const r = await ElMessageBox.prompt(`请填写驳回《${row.title}》的原因`, '驳回', {
      confirmButtonText: '确认驳回',
      cancelButtonText: '取消',
      inputPlaceholder: '例如：涉嫌版权问题 / 内容不完整',
      inputValidator: (v) => (v && v.trim() ? true : '请填写驳回原因'),
    })
    reason = r.value
  } else {
    await ElMessageBox.confirm(`确认通过审核并发布《${row.title}》？`, '审核通过', { type: 'success' })
  }
  await api.auditResource(row.id, { action, reason })
  ElMessage.success(action === 'approve' ? '已通过并发布' : '已驳回')
  load()
}

onMounted(load)
</script>
