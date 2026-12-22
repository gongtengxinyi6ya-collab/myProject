<template>
  <el-dialog v-model="visible" title="账号设置" width="460px" :close-on-click-modal="false">
    <el-tabs v-model="tab">
      <el-tab-pane label="个人资料" name="profile">
        <el-form ref="profileRef" :model="profile" :rules="profileRules" label-position="top">
          <el-form-item label="用户名">
            <el-input :model-value="auth.user?.username" disabled />
          </el-form-item>
          <el-form-item label="昵称" prop="nickname">
            <el-input v-model="profile.nickname" maxlength="64" show-word-limit placeholder="显示在资源上传者与评论中" />
          </el-form-item>
          <el-form-item label="学校">
            <el-input v-model="profile.school" maxlength="128" placeholder="所在学校（选填）" />
          </el-form-item>
          <el-button type="primary" :loading="saving" @click="saveProfile">保存资料</el-button>
        </el-form>
      </el-tab-pane>
      <el-tab-pane label="修改密码" name="password">
        <el-form ref="pwdRef" :model="pwd" :rules="pwdRules" label-position="top">
          <el-form-item label="当前密码" prop="old_password">
            <el-input v-model="pwd.old_password" type="password" show-password placeholder="请输入当前密码" />
          </el-form-item>
          <el-form-item label="新密码" prop="new_password">
            <el-input v-model="pwd.new_password" type="password" show-password placeholder="至少 6 位" />
          </el-form-item>
          <el-form-item label="确认新密码" prop="confirm">
            <el-input v-model="pwd.confirm" type="password" show-password placeholder="再次输入新密码" />
          </el-form-item>
          <el-alert type="warning" :closable="false" show-icon style="margin-bottom: 14px"
            title="修改密码后，其他设备上的登录状态将立即失效，当前页面会自动续用新凭证。" />
          <el-button type="primary" :loading="saving" @click="savePassword">确认修改</el-button>
        </el-form>
      </el-tab-pane>
    </el-tabs>
  </el-dialog>
</template>

<script setup>
import { reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { api } from '../api'
import { useAuthStore } from '../store'

const props = defineProps({ modelValue: Boolean })
const emit = defineEmits(['update:modelValue'])
const auth = useAuthStore()

const visible = ref(false)
watch(() => props.modelValue, (v) => {
  visible.value = v
  if (v) {
    tab.value = 'profile'
    profile.nickname = auth.user?.nickname || ''
    profile.school = auth.user?.school || ''
    pwd.old_password = ''
    pwd.new_password = ''
    pwd.confirm = ''
  }
})
watch(visible, (v) => emit('update:modelValue', v))

const tab = ref('profile')
const saving = ref(false)
const profileRef = ref()
const pwdRef = ref()

const profile = reactive({ nickname: '', school: '' })
const pwd = reactive({ old_password: '', new_password: '', confirm: '' })

const profileRules = {
  nickname: [{ required: true, message: '请输入昵称', trigger: 'blur' }],
}
const pwdRules = {
  old_password: [{ required: true, message: '请输入当前密码', trigger: 'blur' }],
  new_password: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 6, message: '密码至少 6 位', trigger: 'blur' },
  ],
  confirm: [
    { required: true, message: '请再次输入新密码', trigger: 'blur' },
    { validator: (_r, v, cb) => (v === pwd.new_password ? cb() : cb(new Error('两次输入的新密码不一致'))), trigger: 'blur' },
  ],
}

async function saveProfile() {
  await profileRef.value.validate()
  saving.value = true
  try {
    const u = await api.updateProfile({ nickname: profile.nickname, school: profile.school })
    auth.setUser(u)
    ElMessage.success('资料已更新')
    visible.value = false
  } finally {
    saving.value = false
  }
}

async function savePassword() {
  await pwdRef.value.validate()
  saving.value = true
  try {
    const d = await api.changePassword({ old_password: pwd.old_password, new_password: pwd.new_password })
    // 旧 token 已失效：使用后端返回的新 token 保持当前登录态
    auth.setToken(d.token)
    if (d.user) auth.setUser(d.user)
    ElMessage.success('密码已修改，其他设备需重新登录')
    visible.value = false
  } finally {
    saving.value = false
  }
}
</script>
