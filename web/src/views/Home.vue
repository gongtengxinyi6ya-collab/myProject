<template>
  <div>
    <section class="hero">
      <h1>智慧教育资源共享平台</h1>
      <p>汇聚师生共建的优质课件、视频、文档与音频资源，支持多维检索、在线预览与一键下载。</p>
      <el-input v-model="kw" size="large" placeholder="搜索课程、课件、知识点，例如：线性代数 / 数据结构" clearable @keyup.enter="goSearch">
        <template #append>
          <el-button :icon="Search" @click="goSearch">搜索</el-button>
        </template>
      </el-input>
      <div class="hero-stats" style="margin-top: 24px">
        <div class="hero-stat"><b>{{ facetsTotal }}</b><span>在架资源</span></div>
        <div class="hero-stat"><b>{{ subjects.length }}</b><span>覆盖学科</span></div>
        <div class="hero-stat"><b>{{ grades.length }}</b><span>适用学段</span></div>
        <div class="hero-stat"><b>5</b><span>微服务节点</span></div>
      </div>
    </section>

    <div class="section-title">
      <h2><el-icon color="#f97316"><TrendCharts /></el-icon> 热门资源</h2>
      <router-link to="/resources?sort=hot" class="more">查看全部 →</router-link>
    </div>
    <div v-loading="loadingHot" class="res-grid">
      <ResourceCard v-for="it in hot" :key="it.id" :item="it" />
    </div>
    <div v-if="!loadingHot && !hot.length" class="panel" style="text-align: center; color: #94a3b8">暂无资源数据</div>

    <div class="section-title">
      <h2><el-icon color="#2563eb"><Collection /></el-icon> 按学科浏览</h2>
      <router-link to="/resources" class="more">进入资源检索 →</router-link>
    </div>
    <div class="filter-chips" style="margin-bottom: 18px">
      <span v-for="s in subjects" :key="s.key" class="chip" @click="router.push({ path: '/resources', query: { subject: s.key } })">
        {{ s.key }} · {{ s.count }}
      </span>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Search } from '@element-plus/icons-vue'
import { api } from '../api'
import ResourceCard from '../components/ResourceCard.vue'

const router = useRouter()
const kw = ref('')
const hot = ref([])
const loadingHot = ref(true)
const facets = ref({ types: [], subjects: [], grades: [] })

const subjects = computed(() => facets.value.subjects || [])
const grades = computed(() => facets.value.grades || [])
const facetsTotal = computed(() => subjects.value.reduce((a, b) => a + b.count, 0))

function goSearch() {
  router.push({ path: '/resources', query: kw.value ? { q: kw.value } : {} })
}

onMounted(async () => {
  try {
    const [h, f] = await Promise.all([api.hot(8), api.facets()])
    hot.value = h.items || []
    facets.value = f
  } finally {
    loadingHot.value = false
  }
})
</script>
