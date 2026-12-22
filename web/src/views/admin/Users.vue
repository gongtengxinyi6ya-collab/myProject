<template>
  <div>
    <el-card shadow="never" style="border-radius: 14px">
      <div style="display: flex; gap: 10px; margin-bottom: 14px">
        <el-radio-group v-model="role" @change="load">
          <el-radio-button value="">全部角色</el-radio-button>
          <el-radio-button value="student">学生</el-radio-button>
          <el-radio-button value="teacher">教师</el-radio-button>
          <el-radio-button value="admin">管理员</el-radio-button>
        </el-radio-group>
      </div>
      <el-table :data="items" v-loading="loading" style="width: 100%">
        <el-table-column prop="id" label="ID" width="64" />
        <el-table-column prop="username" label="用户名" width="170" />
        <el-table-column prop="nickname" label="昵称" width="130" />
        <el-table-column label="角色" width="100">
          <template #default="{ row }">
            <el-tag :type="{ admin: 'danger', teacher: 'primary', student: 'success' }[row.role]" effect="plain" size="small">
              {{ { admin: '管理员', teacher: '教师', student: '学生' }[row.role] || row.role }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="school" label="学校" min-width="180" />
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">{{ row.status === 'active' ? '正常' : '已禁用' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="注册时间" width="160">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="130" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.role !== 'admin'" size="small" :type="row.status === 'active' ? 'danger' : 'success'" plain @click="toggle(row)">
              {{ row.status === 'active' ? '禁用' : '启用' }}
            </el-button>
            <span v-else style="font-size: 12px; color: #94a3b8">系统内置</span>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../../api'
import { formatTime } from '../../format'

const loading = ref(true)
const items = ref([])
const role = ref('')

async function load() {
  loading.value = true
  try {
    const d = await api.adminUsers({ role: role.value })
    items.value = d.items || []
  } finally {
    loading.value = false
  }
}

async function toggle(row) {
  const next = row.status === 'active' ? 'disabled' : 'active'
  await ElMessageBox.confirm(
    next === 'disabled' ? `禁用后用户 ${row.username} 将无法登录，确认？` : `确认重新启用用户 ${row.username}？`,
    next === 'disabled' ? '禁用用户' : '启用用户',
    { type: 'warning' },
  )
  await api.setUserStatus(row.id, next)
  row.status = next
  ElMessage.success(next === 'disabled' ? '已禁用' : '已启用')
}

onMounted(load)
</script>
