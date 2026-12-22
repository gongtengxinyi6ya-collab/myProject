<template>
  <div v-loading="loading">
    <div v-if="res" class="detail-hero">
      <div class="detail-cover" :style="{ background: meta.color }">
        <el-icon :size="56"><component :is="meta.icon" /></el-icon>
      </div>
      <div class="detail-info" style="flex: 1; min-width: 0">
        <div style="display: flex; align-items: center; gap: 10px; margin-bottom: 6px; flex-wrap: wrap">
          <el-tag :type="STATUS_META[res.status]?.type" effect="dark" size="small">{{ STATUS_META[res.status]?.label }}</el-tag>
          <el-tag effect="plain" size="small">{{ meta.label }}</el-tag>
          <el-tag effect="plain" size="small" type="info">{{ res.subject || '综合' }}</el-tag>
          <el-tag effect="plain" size="small" type="info">{{ res.grade }}</el-tag>
        </div>
        <h1>{{ res.title }}</h1>
        <div class="detail-desc">{{ res.description || '暂无简介' }}</div>
        <div class="detail-stats">
          <span><el-icon><User /></el-icon> {{ res.owner_name }}</span>
          <span><el-icon><View /></el-icon> {{ res.view_count }} 次浏览</span>
          <span><el-icon><Download /></el-icon> {{ res.download_count }} 次下载</span>
          <span><el-icon><Clock /></el-icon> {{ formatTime(res.created_at) }}</span>
          <span v-if="res.file_size"><el-icon><Document /></el-icon> {{ formatSize(res.file_size) }}</span>
        </div>
        <div style="display: flex; gap: 10px; flex-wrap: wrap">
          <el-button type="primary" size="large" :icon="Download" :loading="downloading" @click="download">下载资源</el-button>
          <el-button size="large" :icon="res._fav ? StarFilled : Star" :type="res._fav ? 'warning' : 'default'" @click="toggleFav">
            {{ res._fav ? '已收藏' : '收藏' }}
          </el-button>
        </div>
        <div v-if="res.tags" style="margin-top: 14px; display: flex; gap: 8px; flex-wrap: wrap">
          <el-tag v-for="t in res.tags.split(/[,，]/)" :key="t" size="small" type="info" effect="plain" round># {{ t }}</el-tag>
        </div>
      </div>
    </div>

    <div v-if="res" class="panel">
      <h3><el-icon><ChatDotRound /></el-icon> 评论区（{{ comments.length }}）</h3>
      <div v-if="auth.isLogin" style="display: flex; gap: 10px; margin-bottom: 16px">
        <el-input v-model="commentText" type="textarea" :rows="2" maxlength="1000" show-word-limit placeholder="写下你的学习心得..." />
        <el-button type="primary" :disabled="!commentText.trim()" @click="submitComment">发表</el-button>
      </div>
      <el-alert v-else type="info" :closable="false" show-icon style="margin-bottom: 14px">
        <template #title>
          <router-link :to="{ path: '/login', query: { redirect: route.fullPath } }" style="color: #2563eb">登录</router-link>
          后即可收藏、评论与下载资源
        </template>
      </el-alert>
      <div v-for="c in comments" :key="c.id" class="comment-item">
        <div class="comment-head">
          <el-avatar :size="22" style="background: #94a3b8">{{ (c.username || 'U').slice(0, 1).toUpperCase() }}</el-avatar>
          <b style="color: #334155">{{ c.username }}</b>
          <span>{{ formatTime(c.created_at) }}</span>
        </div>
        <div style="padding-left: 32px; line-height: 1.7; font-size: 14px">{{ c.content }}</div>
      </div>
      <el-empty v-if="!comments.length" description="还没有评论，来抢沙发吧" :image-size="70" />
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Download, Star, StarFilled } from '@element-plus/icons-vue'
import { api } from '../api'
import { STATUS_META, formatSize, formatTime, typeMeta } from '../format'
import { useAuthStore } from '../store'

const route = useRoute()
const auth = useAuthStore()
const loading = ref(true)
const downloading = ref(false)
const res = ref(null)
const comments = ref([])
const commentText = ref('')

const meta = computed(() => typeMeta(res.value?.type))

async function load() {
  loading.value = true
  try {
    // 后端返回 { resource, favorited }，收藏状态随详情一次返回，无需再拉取全量收藏列表
    const d = await api.getResource(route.params.id)
    res.value = { ...(d.resource || d), _fav: !!d.favorited }
    const c = await api.listComments(route.params.id)
    comments.value = c.items || []
  } finally {
    loading.value = false
  }
}

async function download() {
  downloading.value = true
  try {
    const d = await api.downloadURL(res.value.id)
    window.open(d.download_url, '_blank')
    res.value.download_count++
  } finally {
    downloading.value = false
  }
}

async function toggleFav() {
  if (!auth.isLogin) { ElMessage.warning('请先登录'); return }
  const d = await api.toggleFavorite(res.value.id)
  res.value._fav = d.favorited
  ElMessage.success(d.favorited ? '已加入收藏' : '已取消收藏')
}

async function submitComment() {
  if (!commentText.value.trim()) return
  await api.addComment(res.value.id, commentText.value.trim())
  commentText.value = ''
  ElMessage.success('评论发表成功')
  const c = await api.listComments(res.value.id)
  comments.value = c.items || []
}

onMounted(load)
</script>
