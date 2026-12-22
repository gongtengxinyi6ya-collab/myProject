<template>
  <div class="res-card" @click="router.push(`/resources/${item.id}`)">
    <div class="res-cover" :style="{ background: meta.color }">
      <el-icon :size="42"><component :is="meta.icon" /></el-icon>
      <span class="fmt">{{ item.format || meta.label }}</span>
    </div>
    <div class="res-body">
      <div class="res-title">{{ item.title }}</div>
      <div class="res-desc">{{ item.description || '暂无简介' }}</div>
      <div class="res-meta">
        <el-tag size="small" class="tag" effect="plain">{{ item.subject || '综合' }}</el-tag>
        <span>{{ item.grade }}</span>
        <span>{{ meta.label }}</span>
      </div>
      <div class="res-foot">
        <span>{{ item.owner_name }}</span>
        <span>
          <el-icon><View /></el-icon> {{ item.view_count }}
          &nbsp;
          <el-icon><Download /></el-icon> {{ item.download_count }}
        </span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { typeMeta } from '../format'

const props = defineProps({ item: { type: Object, required: true } })
const router = useRouter()
const meta = computed(() => typeMeta(props.item.type))
</script>
