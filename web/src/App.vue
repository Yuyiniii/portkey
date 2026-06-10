<script setup>
import { useRoute, useRouter } from 'vue-router'
import { api } from './api.js'
import { computed } from 'vue'

const route = useRoute()
const router = useRouter()
const showChrome = computed(() => route.meta.public !== true)

async function logout() {
  try { await api.post('/api/auth/logout') } catch (e) {}
  router.push('/login')
}
</script>

<template>
  <div v-if="showChrome" class="layout">
    <aside class="sidebar">
      <div class="logo">Port<span>key</span></div>
      <nav>
        <router-link to="/">Dashboard</router-link>
        <router-link to="/servers">服务器</router-link>
        <router-link to="/repos">仓库</router-link>
        <router-link to="/projects">项目</router-link>
        <router-link to="/monitor">监控</router-link>
        <router-link to="/templates">模板库</router-link>
        <router-link to="/terminal">终端</router-link>
        <router-link to="/settings">系统设置</router-link>
      </nav>
      <div class="spacer"></div>
      <div class="logout" @click="logout">退出登录</div>
    </aside>
    <main class="main">
      <router-view />
    </main>
  </div>
  <router-view v-else />
</template>
