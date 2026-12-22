<template>
  <div>
    <div class="filter-bar">
      <div class="filter-row">
        <span class="filter-label">关键字</span>
        <el-input v-model="query.q" placeholder="搜索标题、简介、标签、上传者" clearable style="max-width: 360px" @keyup.enter="apply()" />
        <el-button type="primary" :icon="Search" @click="apply()">搜索</el-button>
        <el-button text @click="reset">重置</el-button>
        <div style="flex: 1"></div>
        <el-select v-model="query.sort" style="width: 130px" @change="apply()">
          <el-option label="最新发布" value="newest" />
          <el-option label="最热浏览" value="hot" />
          <el-option label="最多下载" value="download" />
        </el-select>
      </div>
      <div class="filter-row">
        <span class="filter-label">类型</span>
        <div class="filter-chips">
          <span class="chip" :class="{ active: !query.type }" @click="setFilter('type', '')">全部</span>
          <span v-for="t in facets.types" :key="t.key" class="chip" :class="{ active: query.type === t.key }" @click="setFilter('type', t.key)">
            {{ typeMeta(t.key).label }} · {{ t.count }}
          </span>
        </div>
      </div>
      <div class="filter-row">
        <span class="filter-label">学科</span>
        <div class="filter-chips">
          <span class="chip" :class="{ active: !query.subject }" @click="setFilter('subject', '')">全部</span>
          <span v-for="s in facets.subjects" :key="s.key" class="chip" :class="{ active: query.subject === s.key }" @click="setFilter('subject', s.key)">{{ s.key }}</span>
        </div>
      </div>
      <div class="filter-row">
        <span class="filter-label">学段</span>
        <div class="filter-chips">
          <span class="chip" :class="{ active: !query.grade }" @click="setFilter('grade', '')">全部</span>
          <span v-for="g in facets.grades" :key="g.key" class="chip" :class="{ active: query.grade === g.key }" @click="setFilter('grade', g.key)">{{ g.key }}</span>
        </div>
      </div>
    </div>

    <div class="section-title">
      <h2>共找到 {{ total }} 个资源</h2>
    </div>

    <div v-loading="loading" class="res-grid">
      <ResourceCard v-for="it in items" :key="it.id" :item="it" />
    </div>
    <el-empty v-if="!loading && !items.length" description="没有符合条件的资源，换个条件试试" />

    <div style="display: flex; justify-content: center; margin-top: 26px">
      <el-pagination
        v-model:current-page="query.page"
        :page-size="query.pageSize"
        :total="total"
        layout="prev, pager, next, total"
        background
        @current-change="load"
      />
    </div>
  </div>
</template>

<script setup>
import { onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Search } from '@element-plus/icons-vue'
import { api } from '../api'
import { typeMeta } from '../format'
import ResourceCard from '../components/ResourceCard.vue'

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const items = ref([])
const total = ref(0)
const facets = ref({ types: [], subjects: [], grades: [] })

const query = reactive({
  q: route.query.q || '',
  type: route.query.type || '',
  subject: route.query.subject || '',
  grade: route.query.grade || '',
  sort: route.query.sort || 'newest',
  page: 1,
  pageSize: 12,
})

async function load() {
  loading.value = true
  try {
    const params = { page: query.page, pageSize: query.pageSize, sort: query.sort }
    for (const k of ['q', 'type', 'subject', 'grade']) if (query[k]) params[k] = query[k]
    const d = await api.search(params)
    items.value = d.items || []
    total.value = d.total || 0
  } finally {
    loading.value = false
  }
}

function apply() {
  query.page = 1
  router.replace({ path: '/resources', query: Object.fromEntries(Object.entries({ q: query.q, type: query.type, subject: query.subject, grade: query.grade, sort: query.sort }).filter(([, v]) => v && !(v === 'newest'))) })
  load()
}

function setFilter(k, v) {
  query[k] = v
  apply()
}

function reset() {
  query.q = query.type = query.subject = query.grade = ''
  query.sort = 'newest'
  apply()
}

watch(() => route.query, (q) => {
  query.q = q.q || ''
  query.type = q.type || ''
  query.subject = q.subject || ''
  query.grade = q.grade || ''
  query.sort = q.sort || 'newest'
  load()
})

onMounted(async () => {
  facets.value = await api.facets()
  await load()
})
</script>
