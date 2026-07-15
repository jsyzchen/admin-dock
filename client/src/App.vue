<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { createBookmark, deleteBookmark, listBookmarks, updateBookmark } from './api.js'
import BookmarkModal from './components/BookmarkModal.vue'
import BookmarkTile from './components/BookmarkTile.vue'
import ConfirmDialog from './components/ConfirmDialog.vue'
import SvgIcon from './components/SvgIcon.vue'

const bookmarks = ref([])
const loading = ref(true)
const query = ref('')
const environment = ref('all')
const managing = ref(false)
const modalOpen = ref(false)
const editingBookmark = ref(null)
const saving = ref(false)
const deleting = ref(false)
const pendingDelete = ref(null)
const searchInput = ref(null)
const toast = ref(null)
let toastTimer

const environmentOptions = [
  { value: 'all', label: '全部' },
  { value: 'prod', label: '生产' },
  { value: 'test', label: '测试' },
  { value: 'dev', label: '开发' },
]

const counts = computed(() => bookmarks.value.reduce((result, bookmark) => {
  result.all += 1
  result[bookmark.environment] += 1
  return result
}, { all: 0, prod: 0, test: 0, dev: 0 }))

const filteredBookmarks = computed(() => {
  const keyword = query.value.trim().toLocaleLowerCase('zh-CN')
  return bookmarks.value.filter((bookmark) => {
    const matchesEnvironment = environment.value === 'all' || bookmark.environment === environment.value
    const haystack = `${bookmark.title} ${bookmark.url} ${bookmark.environment}`.toLocaleLowerCase('zh-CN')
    return matchesEnvironment && (!keyword || haystack.includes(keyword))
  })
})

const isFiltered = computed(() => environment.value !== 'all' || query.value.trim())

async function loadBookmarks() {
  loading.value = true
  try {
    const response = await listBookmarks()
    bookmarks.value = response.bookmarks
    if (!bookmarks.value.length) managing.value = false
  } catch (error) {
    showToast(error.message || '读取后台列表失败', 'error')
  } finally {
    loading.value = false
  }
}

function openCreate() {
  editingBookmark.value = null
  modalOpen.value = true
}

function openEdit(bookmark) {
  editingBookmark.value = bookmark
  modalOpen.value = true
}

function closeModal() {
  modalOpen.value = false
  editingBookmark.value = null
}

async function saveBookmark(payload) {
  saving.value = true
  try {
    const editing = editingBookmark.value
    if (editing) {
      await updateBookmark(editing.id, payload)
      showToast('后台信息已更新')
    } else {
      await createBookmark(payload)
      showToast('后台已添加到启动台')
    }
    closeModal()
    await loadBookmarks()
  } catch (error) {
    showToast(error.message || '保存失败，请稍后重试', 'error')
  } finally {
    saving.value = false
  }
}

function askDelete(bookmark) {
  pendingDelete.value = bookmark
}

async function confirmDelete() {
  if (!pendingDelete.value) return
  deleting.value = true
  const title = pendingDelete.value.title
  try {
    await deleteBookmark(pendingDelete.value.id)
    pendingDelete.value = null
    showToast(`“${title}”已删除`)
    await loadBookmarks()
  } catch (error) {
    showToast(error.message || '删除失败，请稍后重试', 'error')
  } finally {
    deleting.value = false
  }
}

function resetFilters() {
  query.value = ''
  environment.value = 'all'
  nextTick(() => searchInput.value?.focus())
}

function showToast(message, type = 'success') {
  clearTimeout(toastTimer)
  toast.value = { message, type }
  toastTimer = setTimeout(() => { toast.value = null }, 3200)
}

function onGlobalKeydown(event) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    searchInput.value?.focus()
  }
}

onMounted(() => {
  loadBookmarks()
  document.addEventListener('keydown', onGlobalKeydown)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onGlobalKeydown)
  clearTimeout(toastTimer)
})
</script>

<template>
  <svg class="icon-sprite" aria-hidden="true">
    <symbol id="icon-search" viewBox="0 0 24 24"><circle cx="11" cy="11" r="6.5"/><path d="m16 16 4 4"/></symbol>
    <symbol id="icon-plus" viewBox="0 0 24 24"><path d="M12 5v14M5 12h14"/></symbol>
    <symbol id="icon-settings" viewBox="0 0 24 24"><circle cx="12" cy="12" r="3"/><path d="M19 12a7 7 0 0 0-.1-1l2-1.5-2-3.4-2.4 1a8 8 0 0 0-1.7-1L14.5 3h-5l-.4 3.1a8 8 0 0 0-1.7 1l-2.4-1-2 3.4L5.1 11a7 7 0 0 0 0 2L3 14.5l2 3.4 2.4-1a8 8 0 0 0 1.7 1l.4 3.1h5l.4-3.1a8 8 0 0 0 1.7-1l2.4 1 2 3.4-2.1-1.5a7 7 0 0 0 .1-1Z"/></symbol>
    <symbol id="icon-check" viewBox="0 0 24 24"><path d="m5 12 4.5 4.5L19 7"/></symbol>
    <symbol id="icon-arrow-up-right" viewBox="0 0 24 24"><path d="M7 17 17 7M9 7h8v8"/></symbol>
    <symbol id="icon-edit" viewBox="0 0 24 24"><path d="m14.5 5.5 4 4M4 20l1-5L15.5 4.5a2.1 2.1 0 0 1 3 3L8 18l-4 2Z"/></symbol>
    <symbol id="icon-trash" viewBox="0 0 24 24"><path d="M4 7h16M9 3h6l1 4H8l1-4ZM7 7l1 14h8l1-14M10 11v6M14 11v6"/></symbol>
    <symbol id="icon-close" viewBox="0 0 24 24"><path d="m7 7 10 10M17 7 7 17"/></symbol>
    <symbol id="icon-globe" viewBox="0 0 24 24"><circle cx="12" cy="12" r="8"/><path d="M4 12h16M12 4c2.2 2.2 3.2 4.9 3.2 8S14.2 17.8 12 20c-2.2-2.2-3.2-4.9-3.2-8S9.8 6.2 12 4Z"/></symbol>
    <symbol id="icon-type" viewBox="0 0 24 24"><path d="M5 6V4h14v2M9 20h6M12 4v16"/></symbol>
    <symbol id="icon-upload" viewBox="0 0 24 24"><path d="M12 16V5M8 9l4-4 4 4"/><path d="M5 14v5h14v-5"/></symbol>
    <symbol id="icon-refresh" viewBox="0 0 24 24"><path d="M20 7v5h-5M4 17v-5h5"/><path d="M6.1 9a7 7 0 0 1 11.6-2L20 9M4 15l2.3 2a7 7 0 0 0 11.6-2"/></symbol>
  </svg>

  <div class="app-shell">
    <div class="ambient ambient--left" />
    <div class="ambient ambient--right" />

    <header class="site-header">
      <a class="brand" href="/" aria-label="后台导航首页">
        <span class="brand-mark"><i /><i /><i /><i /></span>
        <span class="brand-copy">
          <strong>后台导航</strong>
          <small>Admin Dock</small>
        </span>
      </a>

      <div class="header-actions">
        <button
          type="button"
          class="manage-button"
          :class="{ active: managing }"
          :disabled="!bookmarks.length"
          :aria-pressed="managing"
          @click="managing = !managing"
        >
          <SvgIcon :name="managing ? 'check' : 'settings'" :size="16" />
          {{ managing ? '完成' : '管理' }}
        </button>
        <button type="button" class="primary-button header-add" @click="openCreate">
          <SvgIcon name="plus" :size="18" />
          添加后台
        </button>
      </div>
    </header>

    <main class="main-content">
      <section class="hero" aria-label="搜索后台">
        <label class="search-box">
          <SvgIcon name="search" :size="23" />
          <input
            ref="searchInput"
            v-model="query"
            type="search"
            autocomplete="off"
            aria-label="搜索后台"
            placeholder="搜索 GitLab、Grafana、Sentry…"
          />
          <span v-if="query" class="search-count">{{ filteredBookmarks.length }} 个结果</span>
          <kbd>⌘ K</kbd>
        </label>
      </section>

      <section class="bookmark-section" aria-label="后台站点">
        <div class="filter-row">
          <nav class="environment-filters" aria-label="按环境筛选">
            <button
              v-for="option in environmentOptions"
              :key="option.value"
              type="button"
              :class="{ active: environment === option.value }"
              @click="environment = option.value"
            >
              {{ option.label }}
              <span>{{ counts[option.value] }}</span>
            </button>
          </nav>
          <span v-if="!loading" class="site-total">
            <i />
            {{ counts.all }} 个常用站点
          </span>
        </div>

        <div v-if="managing" class="manage-notice" role="status">
          <span><SvgIcon name="settings" :size="15" />管理模式</span>
          点击卡片即可编辑，也可以使用右上角操作按钮。
        </div>

        <div v-if="loading" class="launch-grid" aria-label="正在加载">
          <div v-for="index in 12" :key="index" class="launch-tile skeleton-tile">
            <span class="skeleton skeleton-icon" />
            <span class="skeleton skeleton-title" />
            <span class="skeleton skeleton-domain" />
          </div>
        </div>

        <div v-else-if="filteredBookmarks.length" class="launch-grid">
          <BookmarkTile
            v-for="bookmark in filteredBookmarks"
            :key="bookmark.id"
            :bookmark="bookmark"
            :managing="managing"
            @edit="openEdit"
            @delete="askDelete"
          />
        </div>

        <div v-else class="empty-state">
          <div class="empty-illustration">
            <span class="mini-tile mini-tile--one" />
            <span class="mini-tile mini-tile--two" />
            <span class="mini-tile mini-tile--three" />
            <span class="empty-plus"><SvgIcon :name="isFiltered ? 'search' : 'plus'" :size="24" /></span>
          </div>
          <template v-if="isFiltered">
            <h2>没有找到匹配的后台</h2>
            <p>换个关键词或环境试试。</p>
            <button type="button" class="secondary-button" @click="resetFilters">清除筛选</button>
          </template>
          <template v-else>
            <h2>添加你的第一个后台</h2>
            <p>把常用站点放在一个页面，之后打开会快很多。</p>
            <button type="button" class="primary-button" @click="openCreate">
              <SvgIcon name="plus" :size="18" />添加后台
            </button>
          </template>
        </div>

        <div v-if="bookmarks.length" class="environment-legend" aria-label="环境颜色说明">
          <span><i class="prod" />绿色 · 生产</span>
          <b />
          <span><i class="test" />橙色 · 测试</span>
          <b />
          <span><i class="dev" />紫色 · 开发</span>
        </div>
      </section>
    </main>
  </div>

  <BookmarkModal
    :open="modalOpen"
    :bookmark="editingBookmark"
    :saving="saving"
    @close="closeModal"
    @submit="saveBookmark"
    @error="(message) => showToast(message, 'error')"
  />

  <ConfirmDialog
    :open="Boolean(pendingDelete)"
    :title="pendingDelete?.title || ''"
    :busy="deleting"
    @close="pendingDelete = null"
    @confirm="confirmDelete"
  />

  <Transition name="toast-slide">
    <div v-if="toast" class="toast" :class="`toast--${toast.type}`" role="status">
      <span class="toast-icon">
        <SvgIcon :name="toast.type === 'error' ? 'close' : 'check'" :size="15" />
      </span>
      {{ toast.message }}
    </div>
  </Transition>
</template>
