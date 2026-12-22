<template>
  <div class="panel" style="margin-top: 0">
    <h2 style="margin: 0 0 6px; font-size: 21px">上传教学资源</h2>
    <p style="color: #64748b; font-size: 14px; margin: 0 0 22px">
      文件将通过预签名 URL 直传对象存储（MinIO），上传后由管理员审核并发布，审核结果会通过站内信通知。
    </p>

    <el-steps :active="step" align-center style="margin-bottom: 26px">
      <el-step title="选择文件并直传对象存储" />
      <el-step title="填写资源信息" />
      <el-step title="提交审核" />
    </el-steps>

    <el-form ref="formRef" :model="form" :rules="rules" label-width="92px" size="large">
      <el-form-item label="资源文件" required>
        <div style="display: flex; align-items: center; gap: 12px; flex-wrap: wrap">
          <input ref="fileInput" type="file" style="display: none" @change="onFileChange" />
          <el-button :icon="UploadFilled" :loading="uploading" @click="fileInput.click()">
            {{ file ? '重新选择文件' : '选择文件' }}
          </el-button>
          <span v-if="file" style="font-size: 13px; color: #475569">
            {{ file.name }}（{{ formatSize(file.size) }}）
            <el-tag v-if="objectKey" type="success" size="small" style="margin-left: 6px">已上传</el-tag>
            <el-tag v-else-if="uploading" type="warning" size="small" style="margin-left: 6px">上传中...</el-tag>
          </span>
          <el-progress v-if="uploading" :percentage="uploadPercent" :indeterminate="uploadPercent === 0" :show-text="uploadPercent > 0" style="width: 180px" />
        </div>
      </el-form-item>

      <el-form-item label="资源标题" prop="title">
        <el-input v-model="form.title" maxlength="100" show-word-limit placeholder="如：线性代数第一章课件" />
      </el-form-item>
      <el-form-item label="资源简介" prop="description">
        <el-input v-model="form.description" type="textarea" :rows="3" maxlength="500" show-word-limit placeholder="介绍资源内容、适用对象与学习收获" />
      </el-form-item>
      <el-form-item label="资源类型" prop="type">
        <el-radio-group v-model="form.type">
          <el-radio-button v-for="(m, k) in TYPE_META" :key="k" :value="k">{{ m.label }}</el-radio-button>
        </el-radio-group>
      </el-form-item>
      <el-form-item label="学科" prop="subject">
        <el-select v-model="form.subject" filterable allow-create default-first-option placeholder="选择或输入学科" style="width: 220px">
          <el-option v-for="s in subjectOptions" :key="s" :label="s" :value="s" />
        </el-select>
      </el-form-item>
      <el-form-item label="适用学段" prop="grade">
        <el-select v-model="form.grade" filterable allow-create default-first-option placeholder="选择或输入学段" style="width: 220px">
          <el-option v-for="g in gradeOptions" :key="g" :label="g" :value="g" />
        </el-select>
      </el-form-item>
      <el-form-item label="标签">
        <el-input v-model="form.tags" placeholder="多个标签用英文逗号分隔，如：线性代数,矩阵" />
      </el-form-item>
      <el-form-item>
        <el-button type="primary" :loading="submitting" :disabled="!objectKey" @click="submit">提交审核</el-button>
        <el-button @click="router.back()">取消</el-button>
        <span v-if="!objectKey" style="margin-left: 12px; font-size: 13px; color: #94a3b8">请先选择文件完成上传</span>
      </el-form-item>
    </el-form>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { UploadFilled } from '@element-plus/icons-vue'
import { api, putToPresigned } from '../api'
import { TYPE_META, formatSize } from '../format'

const router = useRouter()
const formRef = ref()
const fileInput = ref()
const file = ref(null)
const objectKey = ref('')
const uploading = ref(false)
const uploadPercent = ref(0)
const submitting = ref(false)
const step = ref(0)
const MAX_FILE_SIZE = 512 * 1024 * 1024 // 与后端 maxFileSize 保持一致

const subjectOptions = ref(['数学', '计算机', '外语', '物理', '化学', '生物', '历史', '地理', '语文', '艺术'])
const gradeOptions = ref(['初一', '初二', '初三', '高一', '高二', '高三', '大一', '大二', '大三', '大四', '研究生'])

const form = reactive({
  title: '', description: '', type: 'courseware', subject: '', grade: '', tags: '',
  file_name: '', file_size: 0, format: '',
})

const rules = {
  title: [{ required: true, message: '请输入资源标题', trigger: 'blur' }],
  description: [{ required: true, message: '请输入资源简介', trigger: 'blur' }],
  type: [{ required: true, message: '请选择资源类型', trigger: 'change' }],
  subject: [{ required: true, message: '请选择学科', trigger: 'change' }],
  grade: [{ required: true, message: '请选择学段', trigger: 'change' }],
}

onMounted(async () => {
  try {
    const f = await api.facets()
    const extra = (arr) => arr.map((x) => x.key)
    subjectOptions.value = [...new Set([...subjectOptions.value, ...extra(f.subjects || [])])]
    gradeOptions.value = [...new Set([...gradeOptions.value, ...extra(f.grades || [])])]
  } catch { /* ignore */ }
})

async function onFileChange(e) {
  const f = e.target.files?.[0]
  e.target.value = ''
  if (!f) return
  if (f.size > MAX_FILE_SIZE) {
    ElMessage.error(`文件大小不能超过 ${MAX_FILE_SIZE >> 20} MB`)
    return
  }
  file.value = f
  objectKey.value = ''
  step.value = 0
  uploading.value = true
  uploadPercent.value = 0
  try {
    const d = await api.uploadURL({
      file_name: f.name,
      file_type: f.type || 'application/octet-stream',
      file_size: f.size,
    })
    await putToPresigned(d.upload_url, f, (p) => { uploadPercent.value = p })
    objectKey.value = d.object_key
    const ext = (f.name.includes('.') ? f.name.split('.').pop() : '').toLowerCase()
    Object.assign(form, {
      file_name: f.name,
      file_size: f.size,
      format: ext || 'file',
    })
    if (!form.title) form.title = f.name.replace(/\.[^.]+$/, '')
    step.value = 1
    ElMessage.success('文件已直传至对象存储')
  } catch (err) {
    // uploadURL 失败已由拦截器提示；直传失败在此提示
    if (err?.message?.startsWith('上传')) ElMessage.error(err.message)
    objectKey.value = ''
    step.value = 0
  } finally {
    uploading.value = false
  }
}

async function submit() {
  await formRef.value.validate()
  if (!objectKey.value) { ElMessage.warning('请先上传文件'); return }
  submitting.value = true
  try {
    const r = await api.createResource({ ...form, object_key: objectKey.value })
    step.value = 2
    ElMessage.success(r.status === 'approved' ? '资源已发布' : '提交成功，等待管理员审核')
    router.push(`/resources/${r.id}`)
  } finally {
    submitting.value = false
  }
}
</script>
