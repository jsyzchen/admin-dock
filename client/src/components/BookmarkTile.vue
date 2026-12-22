<script setup>
import { computed } from 'vue'
import AppIcon from './AppIcon.vue'
import SvgIcon from './SvgIcon.vue'

const props = defineProps({
  bookmark: { type: Object, required: true },
  managing: { type: Boolean, default: false },
})

const emit = defineEmits(['edit', 'delete', 'inspect'])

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

const tags = computed(() => Array.isArray(props.bookmark.tags) ? props.bookmark.tags : [])
const visibleTags = computed(() => tags.value.slice(0, 2))
const extraTagCount = computed(() => Math.max(0, tags.value.length - 2))
const allTagsTitle = computed(() => tags.value.join(' · '))

const hasCredentials = computed(() => Boolean(props.bookmark.username || props.bookmark.password))
const hasDetails = computed(() => Boolean(hasCredentials.value || props.bookmark.notes))

function onOpen(event) {
  if (!props.managing) return
  event.preventDefault()
  emit('edit', props.bookmark)
}
</script>

<template>
  <article
    class="launch-tile"
    :class="{
      'launch-tile--managing': managing,
      'launch-tile--has-tags': visibleTags.length > 0,
    }"
  >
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
      <div v-if="visibleTags.length" class="tile-tags" :title="allTagsTitle">
        <span v-for="tag in visibleTags" :key="tag" class="tile-tag">{{ tag }}</span>
        <span v-if="extraTagCount" class="tile-tag tile-tag--more">+{{ extraTagCount }}</span>
      </div>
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

    <button
      v-else-if="hasDetails"
      type="button"
      class="tile-info-button"
      :aria-label="hasCredentials ? `查看 ${bookmark.title} 的账号与备注` : `查看 ${bookmark.title} 的备注`"
      :title="hasCredentials ? '查看账号与备注' : '查看备注'"
      @click="emit('inspect', bookmark)"
    >
      <SvgIcon :name="hasCredentials ? 'key' : 'note'" :size="14" />
    </button>
  </article>
</template>
