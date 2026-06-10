<script setup>
import { ref, onMounted } from 'vue'
import { api } from '../api.js'

const d = ref(null)
const error = ref('')

onMounted(async () => {
  try { d.value = await api.get('/api/dashboard') }
  catch (e) { error.value = e.message }
})

function fmtTime(t) {
  if (!t || t.length < 15) return t
  return `${t.slice(0,4)}-${t.slice(4,6)}-${t.slice(6,8)} ${t.slice(9,11)}:${t.slice(11,13)}:${t.slice(13,15)}`
}
</script>

<template>
  <h1 class="page-title">Dashboard</h1>
  <p v-if="error" class="error">{{ error }}</p>
  <div v-if="d">
    <div class="grid cols-5">
      <div class="card stat"><div class="num">{{ d.servers }}</div><div class="label">服务器</div></div>
      <div class="card stat"><div class="num">{{ d.repos }}</div><div class="label">仓库</div></div>
      <div class="card stat"><div class="num">{{ d.projects }}</div><div class="label">项目</div></div>
      <div class="card stat"><div class="num">{{ d.today_deploys }}</div><div class="label">今日部署</div></div>
      <div class="card stat"><div class="num">{{ d.success_rate.toFixed(0) }}%</div><div class="label">成功率</div></div>
    </div>

    <div class="card" style="margin-top:20px">
      <h3 style="margin-top:0">最近活动</h3>
      <table>
        <thead><tr><th>项目</th><th>触发</th><th>时间</th><th>耗时</th><th>状态</th></tr></thead>
        <tbody>
          <tr v-for="(a,i) in d.recent" :key="i">
            <td><router-link :to="`/projects/${a.project_id}`">{{ a.project_name }}</router-link></td>
            <td><span class="tag">{{ a.trigger }}</span></td>
            <td class="muted">{{ fmtTime(a.time) }}</td>
            <td class="muted">{{ a.duration.toFixed(1) }}s</td>
            <td><span class="badge" :class="a.status">{{ a.status }}</span></td>
          </tr>
          <tr v-if="!d.recent || !d.recent.length"><td colspan="5" class="muted">暂无部署记录</td></tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
