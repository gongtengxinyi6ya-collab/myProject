<template>
  <div>
    <el-card shadow="never" style="border-radius: 14px">
      <el-table :data="items" v-loading="loading" style="width: 100%">
        <el-table-column prop="id" label="ID" width="64" />
        <el-table-column label="资源" min-width="240">
          <template #default="{ row }">
            <router-link v-if="row.resource_id" :to="`/resources/${row.resource_id}`" style="color: #2563eb">{{ row.resource_title || `#${row.resource_id}` }}</router-link>
            <span v-else>-</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="110">
          <template #default="{ row }">
            <el-tag :type="{ approve: 'success', reject: 'danger', offline: 'info' }[row.action]" size="small">
              {{ { approve: '审核通过', reject: '驳回', offline: '下架' }[row.action] || row.action }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="reason" label="审核意见" min-width="220" />
        <el-table-column prop="admin_id" label="管理员 ID" width="100" />
        <el-table-column label="审核时间" width="170">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && !items.length" description="暂无审核记录" />
      <div style="display: flex; justify-content: flex-end; margin-top: 14px">
        <el-pagination v-model:current-page="page" :page-size="pageSize" :total="total" layout="total, prev, pager, next" background @current-change="load" />
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { api } from '../../api'
import { formatTime } from '../../format'

const loading = ref(true)
const items = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 20

async function load() {
  loading.value = true
  try {
    const d = await api.adminAudits({ page: page.value, pageSize })
    items.value = d.items || []
    total.value = d.total || 0
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>
