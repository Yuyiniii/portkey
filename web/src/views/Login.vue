<script setup>
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { api } from '../api.js'

const router = useRouter()
const password = ref('')
const error = ref('')
const loading = ref(false)

async function submit() {
  error.value = ''
  loading.value = true
  try {
    await api.post('/api/auth/login', { password: password.value })
    router.push('/')
  } catch (e) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div style="display:flex;align-items:center;justify-content:center;height:100vh">
    <div class="card" style="width:340px">
      <h1 style="margin:0 0 4px">Port<span style="color:var(--accent)">key</span></h1>
      <p class="muted" style="margin:0 0 20px">轻量级 SSH 自动部署平台</p>
      <form @submit.prevent="submit">
        <label>登录密码</label>
        <input type="password" v-model="password" autofocus />
        <p v-if="error" class="error">{{ error }}</p>
        <button class="btn" style="width:100%;margin-top:16px" :disabled="loading">
          {{ loading ? '登录中…' : '登录' }}
        </button>
      </form>
    </div>
  </div>
</template>
