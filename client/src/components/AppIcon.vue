<script setup>
import { computed, ref, watch } from 'vue'

const props = defineProps({
  src: { type: String, default: '' },
  label: { type: String, default: '' },
  size: { type: String, default: 'large' },
})

const failed = ref(false)
watch(() => props.src, () => { failed.value = false })

const gradients = [
  ['#ff9c45', '#e9512c'],
  ['#ffb253', '#ec6b25'],
  ['#7769ee', '#4a43c8'],
  ['#4ecac0', '#1a8e98'],
  ['#48a9f8', '#3264d7'],
  ['#dd62ac', '#8f397c'],
  ['#45bb84', '#147653'],
  ['#df6b76', '#89364d'],
]

const initial = computed(() => {
  const value = props.label.trim()
  return value ? Array.from(value)[0].toUpperCase() : 'A'
})

const background = computed(() => {
  let hash = 0
  for (const character of props.label) hash = ((hash << 5) - hash) + character.charCodeAt(0)
  const colors = gradients[Math.abs(hash) % gradients.length]
  return `linear-gradient(145deg, ${colors[0]}, ${colors[1]})`
})
</script>

<template>
  <span class="app-icon" :class="`app-icon--${size}`" :style="{ background }" aria-hidden="true">
    <img v-if="src && !failed" :src="src" alt="" @error="failed = true" />
    <span v-else>{{ initial }}</span>
  </span>
</template>

