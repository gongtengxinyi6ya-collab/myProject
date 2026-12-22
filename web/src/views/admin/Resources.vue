<template>
  <div>
    <el-card shadow="never" style="border-radius: 14px">
      <div style="display: flex; gap: 10px; margin-bottom: 14px; flex-wrap: wrap">
        <el-radio-group v-model="status" @change="load">
          <el-radio-button value="">全部</el-radio-button>
          <el-radio-button value="approved">已通过</el-radio-button>
          <el-radio-button value="pending">待审核</el-radio-button>
          <el-radio-button value="rejected">已驳回</el-radio-button>
          <el-radio-button value="offline">已下架</el-radio-button>
        </el-radio-group>
        <el-input v-model="q" placeholder="按标题或上传者搜索" clearable style="max-width: 260px" @keyup.enter="load" />
        <el-button type="primary" :icon="Search" @click="load">搜索</el-button>
      </div>
      <el-table :data="items" v-loading="loading" style="width: 100%">
        <el-table-column prop="id" label="ID" width="64" />
        <el-table-column label="资源" min-width="260">
          <template #default="{ row }">
            <router-link :to="`/resources/${row.id}`" style="color: #2563eb; font-weight: 500">{{ row.title }}</router-link>
            <div style="font-size: 12px; color: #94a3b8">{{ row.subject }} · {{ row.grade }} · {{ typeMeta(row.type).label }}</div>
          </template>
        </el-table-column>
        <el-table-column prop="owner_name" label="上传者" width="110" />
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="STATUS_META[row.status]?.type" size="small">{{ STATUS_META[row.status]?.label }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="浏览 / 下载" width="120">
          <template #default="{ row }">{{ row.view_count }} / {{ row.download_count }}</template>
        </el-table-column>
        <el-table-column label="文件" width="120">
          <template #default="{ row }">{{ formatSize(row.file_size) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="170" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.status === 'pending'" size="small" type="success" @click="doAudit(row, 'approve')">通过</el-button>
            <el-button v-if="row.status === 'approved'" size="small" type="warning" @click="doAudit(row, 'offline')">下架</el-button>
            <el-button size="small" text type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && !items.length" description="暂无资源" />
      <div style="display: flex; justify-content: flex-end; margin-top: 14px">
        <el-pagination v-model:current-page="page" :page-size="pageSize" :total="total" layout="total, prev, pager, next" background @current-change="load" />
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search } from '@element-plus/icons-vue'
import { api } from '../../api'
import { STATUS_META, formatSize, typeMeta } from '../../format'

const loading = ref(true)
const items = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const status = ref('')
const q = ref('')

async function load() {
  loading.value = true
  try {
    const d = await api.adminResources({ status: status.value, q: q.value, page: page.value, pageSize })
    items.value = d.items || []
    total.value = d.total || 0
  } finally {
    loading.value = false
  }
}

async function doAudit(row, action) {
  if (action === 'approve') {
    await ElMessageBox.confirm(`确认通过《${row.title}》？`, '审核通过', { type: 'success' })
    await api.auditResource(row.id, { action, reason: '内容符合教学规范' })
    ElMessage.success('已通过')
  } else {
    const r = await ElMessageBox.prompt(`请填写下架《${row.title}》的原因`, '下架资源', {
      inputValidator: (v) => (v && v.trim() ? true : '请填写原因'),
      inputPlaceholder: '例如：内容过时 / 存在错误',
    })
    await api.auditResource(row.id, { action, reason: r.value })
    ElMessage.success('已下架')
  }
  load()
}

async function remove(row) {
  await ElMessageBox.confirm(`确定删除资源《${row.title}》吗？该操作不可恢复。`, '删除确认', { type: 'warning' })
  await api.deleteResource(row.id)
  ElMessage.success('已删除')
  load()
}

onMounted(load)
</script>
