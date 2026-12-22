<template>
  <div>
    <div class="section-title"><h2>我的收藏（{{ items.length }}）</h2></div>
    <div v-loading="loading" class="res-grid">
      <ResourceCard v-for="it in items" :key="it.id" :item="it" />
    </div>
    <el-empty v-if="!loading && !items.length" description="还没有收藏任何资源">
      <el-button type="primary" @click="router.push('/resources')">去发现资源</el-button>
    </el-empty>
  </div>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api'
import ResourceCard from '../components/ResourceCard.vue'

const router = useRouter()
const loading = ref(true)
const items = ref([])

onMounted(async () => {
  try {
    const d = await api.myFavorites()
    items.value = d.items || []
  } finally {
    loading.value = false
  }
})
</script>
