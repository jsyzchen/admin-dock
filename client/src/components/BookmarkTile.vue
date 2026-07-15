<script setup>
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'
import SvgIcon from './SvgIcon.vue'

const props = defineProps({
  bookmark: { type: Object, required: true },
  managing: { type: Boolean, default: false },
})

const emit = defineEmits(['edit', 'delete'])

const environment = computed(() => ({
  prod: { label: 'Prod', name: '生产环境' },
  test: { label: 'Test', name: '测试环境' },
  dev: { label: 'Dev', name: '开发环境' },
}[props.bookmark.environment]))

const domain = computed(() => {
  try {
    const url = new URL(props.bookmark.url)
    return url.port ? url.host : url.hostname
  } catch {
    return props.bookmark.url
  }
})

const iconSrc = computed(() => props.bookmark.hasCustomIcon
  ? `/api/bookmarks/${props.bookmark.id}/icon?v=${encodeURIComponent(props.bookmark.updatedAt)}`
  : props.bookmark.iconUrl)

function onOpen(event) {
  if (!props.managing) return
  event.preventDefault()
  emit('edit', props.bookmark)
}
</script>

<template>
  <article class="launch-tile" :class="{ 'launch-tile--managing': managing }">
    <a
      class="tile-link"
      :href="bookmark.url"
      :target="managing ? undefined : '_blank'"
      :rel="managing ? undefined : 'noreferrer noopener'"
      :aria-label="managing ? `编辑 ${bookmark.title}` : `打开 ${bookmark.title}`"
      @click="onOpen"
    >
      <span class="env-mini" :class="bookmark.environment" :title="environment.name">
        {{ environment.label }}
      </span>
      <AppIcon :src="iconSrc" :label="bookmark.title" />
      <strong>{{ bookmark.title }}</strong>
      <small :title="bookmark.url">{{ domain }}</small>
      <span class="open-indicator">
        {{ managing ? '编辑站点' : '打开站点' }}
        <SvgIcon :name="managing ? 'edit' : 'arrow-up-right'" :size="14" />
      </span>
    </a>

    <div v-if="managing" class="tile-actions">
      <button type="button" :aria-label="`编辑 ${bookmark.title}`" @click="emit('edit', bookmark)">
        <SvgIcon name="edit" :size="15" />
      </button>
      <button
        type="button"
        class="danger-action"
        :aria-label="`删除 ${bookmark.title}`"
        @click="emit('delete', bookmark)"
      >
        <SvgIcon name="trash" :size="15" />
      </button>
    </div>
  </article>
</template>

