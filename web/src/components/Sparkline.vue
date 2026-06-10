<script setup>
import { computed } from 'vue'

// 纯 SVG 自绘迷你折线图，无第三方依赖。
const props = defineProps({
  data: { type: Array, default: () => [] }, // 数值序列（旧→新）
  max: { type: Number, default: 100 },      // 纵轴上限（如 CPU 用 100，内存用总量）
  color: { type: String, default: 'var(--accent)' },
  width: { type: Number, default: 240 },
  height: { type: Number, default: 48 },
})

const points = computed(() => {
  const d = props.data
  if (!d.length) return ''
  const max = props.max > 0 ? props.max : 1
  const n = d.length
  const stepX = n > 1 ? props.width / (n - 1) : props.width
  return d.map((v, i) => {
    const x = i * stepX
    const clamped = Math.max(0, Math.min(v, max))
    const y = props.height - (clamped / max) * props.height
    return `${x.toFixed(1)},${y.toFixed(1)}`
  }).join(' ')
})

// 填充区域：折线 + 底边闭合。
const area = computed(() => {
  if (!points.value) return ''
  return `${points.value} ${props.width},${props.height} 0,${props.height}`
})
</script>

<template>
  <svg :width="width" :height="height" :viewBox="`0 0 ${width} ${height}`" class="sparkline" preserveAspectRatio="none">
    <polygon v-if="area" :points="area" :fill="color" opacity="0.12" />
    <polyline v-if="points" :points="points" :stroke="color" fill="none" stroke-width="1.5" stroke-linejoin="round" />
  </svg>
</template>

<style scoped>
.sparkline { display: block; width: 100%; }
</style>
