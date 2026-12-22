<template>
  <div>
    <div class="section-title"><h2>我的资源（{{ items.length }}）</h2></div>
    <el-card shadow="never" style="border-radius: 14px">
      <el-table :data="items" v-loading="loading" style="width: 100%">
        <el-table-column label="标题" min-width="240">
          <template #default="{ row }">
            <router-link :to="`/resources/${row.id}`" style="color: #2563eb; font-weight: 500">{{ row.title }}</router-link>
            <div style="font-size: 12px; color: #94a3b8">{{ row.subject }} · {{ row.grade }} · {{ formatSize(row.file_size) }}</div>
          </template>
        </el-table-column>
        <el-table-column label="类型" width="90">
          <template #default="{ row }">{{ typeMeta(row.type).label }}</template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tooltip v-if="row.status === 'rejected'" content="可在管理后台「审核记录」查看驳回原因" placement="top">
              <el-tag :type="STATUS_META[row.status]?.type" size="small">{{ STATUS_META[row.status]?.label }}</el-tag>
            </el-tooltip>
            <el-tag v-else :type="STATUS_META[row.status]?.type" size="small">{{ STATUS_META[row.status]?.label }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="浏览 / 下载" width="120">
          <template #default="{ row }">{{ row.view_count }} / {{ row.download_count }}</template>
        </el-table-column>
        <el-table-column label="上传时间" width="160">
          <template #default="{ row }">{{ formatTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="150">
          <template #default="{ row }">
            <el-button size="small" text type="primary" @click="openEdit(row)">编辑</el-button>
            <el-button size="small" text type="danger" @click="remove(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty v-if="!loading && !items.length" description="你还没有上传过资源">
        <el-button type="primary" @click="router.push('/upload')">去上传资源</el-button>
      </el-empty>
    </el-card>

    <el-dialog v-model="editVisible" title="编辑资源信息" width="560px">
      <el-form :model="editForm" label-width="88px">
        <el-form-item label="资源标题" required>
          <el-input v-model="editForm.title" maxlength="100" show-word-limit />
        </el-form-item>
        <el-form-item label="资源简介">
          <el-input v-model="editForm.description" type="textarea" :rows="3" maxlength="500" show-word-limit />
        </el-form-item>
        <el-form-item label="资源类型">
          <el-radio-group v-model="editForm.type">
            <el-radio-button v-for="(m, k) in TYPE_META" :key="k" :value="k">{{ m.label }}</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="学科">
          <el-input v-model="editForm.subject" placeholder="如：数学" />
        </el-form-item>
        <el-form-item label="适用学段">
          <el-input v-model="editForm.grade" placeholder="如：大一" />
        </el-form-item>
        <el-form-item label="标签">
          <el-input v-model="editForm.tags" placeholder="多个标签用英文逗号分隔" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="saveEdit">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '../api'
import { STATUS_META, TYPE_META, formatSize, formatTime, typeMeta } from '../format'

const router = useRouter()
const loading = ref(true)
const items = ref([])
const editVisible = ref(false)
const saving = ref(false)
const editingId = ref(null)
const editForm = reactive({ title: '', description: '', type: '', subject: '', grade: '', tags: '' })

async function load() {
  loading.value = true
  try {
    const d = await api.myResources()
    items.value = d.items || []
  } finally {
    loading.value = false
  }
}

function openEdit(row) {
  editingId.value = row.id
  Object.assign(editForm, {
    title: row.title, description: row.description, type: row.type,
    subject: row.subject, grade: row.grade, tags: row.tags,
  })
  editVisible.value = true
}

async function saveEdit() {
  if (!editForm.title.trim()) { ElMessage.warning('请输入资源标题'); return }
  saving.value = true
  try {
    await api.updateResource(editingId.value, { ...editForm })
    ElMessage.success('已保存')
    editVisible.value = false
    load()
  } finally {
    saving.value = false
  }
}

async function remove(row) {
  await ElMessageBox.confirm(`确定删除资源《${row.title}》吗？`, '删除确认', { type: 'warning' })
  await api.deleteResource(row.id)
  ElMessage.success('已删除')
  load()
}

onMounted(load)
</script>
