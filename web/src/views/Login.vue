<template>
  <div class="auth-wrap">
    <div class="auth-side">
      <div class="brand" style="color: #fff; margin-bottom: 34px">
        <span class="brand-mark"><el-icon><School /></el-icon></span>
        EduCloud · 智慧教育资源共享平台
      </div>
      <h1>让优质教学资源<br />流动到每一间教室</h1>
      <p>基于云原生微服务架构打造的智慧教育资源共享平台：对象存储直传、容器化弹性伸缩、消息驱动通知，师生共建共享课件、视频、文档与音频资源。</p>
      <div class="auth-feats">
        <div class="auth-feat"><el-icon :size="18"><UploadFilled /></el-icon><span>预签名直传 MinIO 对象存储，大文件不占服务带宽</span></div>
        <div class="auth-feat"><el-icon :size="18"><Search /></el-icon><span>关键字 + 学科/年级/类型多维检索与热门排行</span></div>
        <div class="auth-feat"><el-icon :size="18"><CircleCheck /></el-icon><span>教师上传 · 管理员审核 · 平台消息实时通知</span></div>
        <div class="auth-feat"><el-icon :size="18"><Monitor /></el-icon><span>网关统一鉴权、限流与 TraceId 全链路追踪</span></div>
      </div>
    </div>
    <div class="auth-main">
      <div class="auth-card">
        <el-tabs v-model="tab" stretch>
          <el-tab-pane label="账号登录" name="login">
            <p class="sub">欢迎回来，登录后即可上传、收藏与评论资源</p>
            <el-form ref="loginRef" :model="loginForm" :rules="rules" label-position="top" size="large" @keyup.enter="doLogin">
              <el-form-item label="用户名" prop="username">
                <el-input v-model="loginForm.username" placeholder="请输入用户名" :prefix-icon="User" />
              </el-form-item>
              <el-form-item label="密码" prop="password">
                <el-input v-model="loginForm.password" type="password" show-password placeholder="请输入密码" :prefix-icon="Lock" />
              </el-form-item>
              <el-button type="primary" size="large" style="width: 100%" :loading="loading" @click="doLogin">登 录</el-button>
            </el-form>
            <div class="demo-tip">
              演示账号：管理员 <code>admin / admin123</code><br />
              教师 <code>demo_teacher_wang / demo123456</code><br />
              学生 <code>demo_student_chen / demo123456</code>
            </div>
          </el-tab-pane>

          <el-tab-pane label="注册账号" name="register">
            <p class="sub">加入 EduCloud，成为教育资源共享者</p>
            <el-form ref="regRef" :model="regForm" :rules="rules" label-position="top" size="large" @keyup.enter="doRegister">
              <el-form-item label="用户名" prop="username">
                <el-input v-model="regForm.username" placeholder="3-32 位字母/数字/下划线" />
              </el-form-item>
              <el-form-item label="昵称">
                <el-input v-model="regForm.nickname" placeholder="如：张老师 / 李同学" />
              </el-form-item>
              <el-form-item label="身份" prop="role">
                <el-radio-group v-model="regForm.role">
                  <el-radio-button value="student">我是学生</el-radio-button>
                  <el-radio-button value="teacher">我是教师</el-radio-button>
                </el-radio-group>
              </el-form-item>
              <el-form-item label="学校">
                <el-input v-model="regForm.school" placeholder="所在学校（选填）" />
              </el-form-item>
              <el-form-item label="密码" prop="password">
                <el-input v-model="regForm.password" type="password" show-password placeholder="至少 6 位" />
              </el-form-item>
              <el-button type="primary" size="large" style="width: 100%" :loading="loading" @click="doRegister">注 册</el-button>
            </el-form>
          </el-tab-pane>
        </el-tabs>
      </div>
    </div>
  </div>
</template>

<script setup>
import { reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { User, Lock } from '@element-plus/icons-vue'
import { api } from '../api'
import { useAuthStore } from '../store'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const tab = ref(route.query.tab === 'register' ? 'register' : 'login')
const loading = ref(false)
const loginRef = ref()
const regRef = ref()

watch(() => route.query.tab, (v) => { if (v) tab.value = v })

const loginForm = reactive({ username: '', password: '' })
const regForm = reactive({ username: '', password: '', nickname: '', role: 'student', school: '' })

const rules = {
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }, { min: 6, message: '密码至少 6 位', trigger: 'blur' }],
  role: [{ required: true, message: '请选择身份', trigger: 'change' }],
}

async function afterLogin(data) {
  auth.setSession(data)
  await auth.refreshUnread()
  ElMessage.success(`欢迎，${data.user.nickname || data.user.username}`)
  const target = route.query.redirect || (data.user.role === 'admin' ? '/admin/dashboard' : '/')
  router.push(target)
}

async function doLogin() {
  await loginRef.value.validate()
  loading.value = true
  try {
    const data = await api.login({ username: loginForm.username, password: loginForm.password })
    await afterLogin(data)
  } finally {
    loading.value = false
  }
}

async function doRegister() {
  await regRef.value.validate()
  loading.value = true
  try {
    const data = await api.register(regForm)
    ElMessage.success('注册成功')
    await afterLogin(data)
  } finally {
    loading.value = false
  }
}
</script>

<style scoped>
.auth-card :deep(.el-tabs__item) { font-size: 16px; }
.auth-card :deep(.el-form-item) { margin-bottom: 16px; }
</style>
