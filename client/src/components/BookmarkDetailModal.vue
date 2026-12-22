<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { copyText } from '../utils/clipboard.js'
import AppIcon from './AppIcon.vue'
import SvgIcon from './SvgIcon.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  bookmark: { type: Object, default: null },
})

const emit = defineEmits(['close', 'edit', 'copied', 'error'])

const showPassword = ref(false)
const copiedField = ref('')
let copiedTimer

const environment = computed(() => ({
  prod: { label: 'Prod', name: '生产环境' },
  test: { label: 'Test', name: '测试环境' },
  dev: { label: 'Dev', name: '开发环境' },
}[props.bookmark?.environment || 'prod']))

const domain = computed(() => {
  if (!props.bookmark?.url) return ''
  try {
    const url = new URL(props.bookmark.url)
    return url.port ? url.host : url.hostname
  } catch {
    return props.bookmark.url
  }
})

const iconSrc = computed(() => {
  if (!props.bookmark) return ''
  return props.bookmark.hasCustomIcon
    ? `/api/bookmarks/${props.bookmark.id}/icon?v=${encodeURIComponent(props.bookmark.updatedAt)}`
    : props.bookmark.iconUrl
})

watch(() => [props.open, props.bookmark?.id], () => {
  showPassword.value = false
  copiedField.value = ''
  clearTimeout(copiedTimer)
})

async function handleCopy(field, value, label) {
  const ok = await copyText(value)
  if (!ok) {
    emit('error', `复制${label}失败，请手动复制`)
    return
  }
  copiedField.value = field
  clearTimeout(copiedTimer)
  copiedTimer = setTimeout(() => { copiedField.value = '' }, 1600)
  emit('copied', `${label}已复制`)
}

function onKeydown(event) {
  if (props.open && event.key === 'Escape') emit('close')
}

onMounted(() => document.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
  clearTimeout(copiedTimer)
})
</script>

<template>
  <Teleport to="body">
    <Transition name="modal-fade">
      <div v-if="open && bookmark" class="modal-overlay detail-overlay" @mousedown.self="emit('close')">
        <section
          class="modal-card detail-modal"
          role="dialog"
          aria-modal="true"
          aria-labelledby="detail-modal-title"
        >
          <header class="detail-head">
            <div class="detail-identity">
              <AppIcon :src="iconSrc" :label="bookmark.title" size="medium" />
              <div class="detail-identity-copy">
                <div class="detail-title-row">
                  <h2 id="detail-modal-title">{{ bookmark.title }}</h2>
                  <span class="env-mini env-mini--inline" :class="bookmark.environment" :title="environment.name">
                    {{ environment.label }}
                  </span>
                </div>
                <p :title="bookmark.url">{{ domain }}</p>
              </div>
            </div>
            <button type="button" class="icon-button close-button" aria-label="关闭" @click="emit('close')">
              <SvgIcon name="close" :size="18" />
            </button>
          </header>

          <div class="detail-body">
            <div v-if="bookmark.username" class="detail-row">
              <div class="detail-row-head">
                <span class="detail-label"><SvgIcon name="user" :size="14" />用户名</span>
                <button
                  type="button"
                  class="detail-action-btn"
                  :class="{ copied: copiedField === 'username' }"
                  @click="handleCopy('username', bookmark.username, '用户名')"
                >
                  <SvgIcon :name="copiedField === 'username' ? 'check' : 'copy'" :size="14" />
                  {{ copiedField === 'username' ? '已复制' : '复制' }}
                </button>
              </div>
              <div class="detail-value detail-value--mono">{{ bookmark.username }}</div>
            </div>

            <div v-if="bookmark.password" class="detail-row">
              <div class="detail-row-head">
                <span class="detail-label"><SvgIcon name="lock" :size="14" />密码</span>
                <div class="detail-row-actions">
                  <button
                    type="button"
                    class="detail-action-btn"
                    :aria-label="showPassword ? '隐藏密码' : '显示密码'"
                    @click="showPassword = !showPassword"
                  >
                    <SvgIcon :name="showPassword ? 'eye-off' : 'eye'" :size="14" />
                    {{ showPassword ? '隐藏' : '显示' }}
                  </button>
                  <button
                    type="button"
                    class="detail-action-btn"
                    :class="{ copied: copiedField === 'password' }"
                    @click="handleCopy('password', bookmark.password, '密码')"
                  >
                    <SvgIcon :name="copiedField === 'password' ? 'check' : 'copy'" :size="14" />
                    {{ copiedField === 'password' ? '已复制' : '复制' }}
                  </button>
                </div>
              </div>
              <div class="detail-value detail-value--mono" :class="{ 'detail-value--masked': !showPassword }">
                {{ showPassword ? bookmark.password : '••••••••••••' }}
              </div>
            </div>

            <div v-if="bookmark.notes" class="detail-row">
              <div class="detail-row-head">
                <span class="detail-label"><SvgIcon name="note" :size="14" />备注</span>
                <button
                  type="button"
                  class="detail-action-btn"
                  :class="{ copied: copiedField === 'notes' }"
                  @click="handleCopy('notes', bookmark.notes, '备注')"
                >
                  <SvgIcon :name="copiedField === 'notes' ? 'check' : 'copy'" :size="14" />
                  {{ copiedField === 'notes' ? '已复制' : '复制' }}
                </button>
              </div>
              <p class="detail-notes">{{ bookmark.notes }}</p>
            </div>

            <div v-if="bookmark.tags?.length" class="detail-tags">
              <span v-for="tag in bookmark.tags" :key="tag" class="detail-tag-pill">
                <SvgIcon name="tag" :size="12" />{{ tag }}
              </span>
            </div>
          </div>

          <footer class="detail-actions">
            <button type="button" class="secondary-button" @click="emit('edit', bookmark)">
              <SvgIcon name="edit" :size="15" />
              编辑
            </button>
            <a
              class="primary-button detail-open-link"
              :href="bookmark.url"
              target="_blank"
              rel="noreferrer noopener"
            >
              打开站点
              <SvgIcon name="arrow-up-right" :size="16" />
            </a>
          </footer>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
