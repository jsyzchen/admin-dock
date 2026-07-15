<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { previewBookmark } from '../api.js'
import AppIcon from './AppIcon.vue'
import SvgIcon from './SvgIcon.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  bookmark: { type: Object, default: null },
  saving: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'submit', 'error'])
const urlInput = ref(null)
const fileInput = ref(null)
const previewState = ref('idle')
const titleTouched = ref(false)
const iconData = ref('')
const iconMime = ref('')
const clearCustomIcon = ref(false)
let previewTimer
let previewRequest = 0

const form = reactive({
  url: '',
  title: '',
  environment: 'prod',
  iconUrl: '',
})

const isEditing = computed(() => Boolean(props.bookmark))
const modalTitle = computed(() => isEditing.value ? '编辑后台' : '添加后台')
const customIconDataUrl = computed(() => iconData.value
  ? `data:${iconMime.value};base64,${iconData.value}`
  : '')
const existingIconURL = computed(() => props.bookmark?.hasCustomIcon && !clearCustomIcon.value
  ? `/api/bookmarks/${props.bookmark.id}/icon?v=${encodeURIComponent(props.bookmark.updatedAt)}`
  : '')
const iconPreview = computed(() => customIconDataUrl.value || existingIconURL.value || form.iconUrl)
const hasCustomIcon = computed(() => Boolean(iconData.value || existingIconURL.value))
const previewMessage = computed(() => ({
  idle: form.url ? '输入完整网址后会自动读取' : '将自动获取网页标题和站点图标',
  loading: '正在读取网页标题和站点图标…',
  success: '已读取网页标题和站点图标',
  error: '暂时无法识别，可继续手动填写',
}[previewState.value]))

function resetForm() {
  const bookmark = props.bookmark
  form.url = bookmark?.url || ''
  form.title = bookmark?.title || ''
  form.environment = bookmark?.environment || 'prod'
  form.iconUrl = bookmark?.iconUrl || ''
  titleTouched.value = Boolean(bookmark?.title)
  iconData.value = ''
  iconMime.value = ''
  clearCustomIcon.value = false
  previewState.value = 'idle'
}

watch(() => props.open, async (open) => {
  if (open) {
    resetForm()
    document.body.classList.add('modal-open')
    await nextTick()
    urlInput.value?.focus()
  } else {
    document.body.classList.remove('modal-open')
    clearTimeout(previewTimer)
  }
})

watch(() => props.bookmark, () => {
  if (props.open) resetForm()
})

watch(() => form.url, (value, oldValue) => {
  if (!props.open || value === oldValue) return
  previewState.value = 'idle'
  clearTimeout(previewTimer)
  if (value.trim().length < 4) return
  previewTimer = setTimeout(() => runPreview(false), 650)
})

async function runPreview(normalizeURL = true) {
  clearTimeout(previewTimer)
  const rawURL = form.url.trim()
  if (!rawURL) return
  const requestID = ++previewRequest
  previewState.value = 'loading'
  try {
    const preview = await previewBookmark(rawURL)
    if (requestID !== previewRequest) return
    if (normalizeURL) form.url = preview.url
    form.iconUrl = preview.iconUrl
    if (!titleTouched.value || !form.title.trim()) form.title = preview.title
    previewState.value = 'success'
  } catch {
    if (requestID !== previewRequest) return
    previewState.value = 'error'
  }
}

function onTitleInput() {
  titleTouched.value = true
}

async function onFileChange(event) {
  const [file] = event.target.files || []
  event.target.value = ''
  if (!file) return
  const allowed = ['image/png', 'image/jpeg', 'image/webp', 'image/gif', 'image/svg+xml']
  if (!allowed.includes(file.type)) {
    emit('error', '图标仅支持 PNG、JPG、WebP、GIF 或 SVG')
    return
  }
  if (file.size > 2 * 1024 * 1024) {
    emit('error', '图标不能超过 2 MB')
    return
  }
  const dataURL = await readFile(file)
  iconData.value = dataURL.split(',')[1] || ''
  iconMime.value = file.type
  clearCustomIcon.value = false
}

function readFile(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result || ''))
    reader.onerror = () => reject(reader.error)
    reader.readAsDataURL(file)
  })
}

function restoreWebsiteIcon() {
  iconData.value = ''
  iconMime.value = ''
  clearCustomIcon.value = true
  if (!form.iconUrl && form.url) runPreview(false)
}

function close() {
  if (!props.saving) emit('close')
}

async function submit() {
  if (!form.url.trim()) {
    emit('error', '请填写网址')
    urlInput.value?.focus()
    return
  }
  if (!form.title.trim()) {
    emit('error', '请填写标题')
    return
  }
  if (previewState.value !== 'loading' && !form.iconUrl) await runPreview(true)
  emit('submit', {
    url: form.url.trim(),
    title: form.title.trim(),
    environment: form.environment,
    iconUrl: form.iconUrl,
    iconData: iconData.value,
    iconMime: iconMime.value,
    clearCustomIcon: clearCustomIcon.value,
  })
}

function onKeydown(event) {
  if (props.open && event.key === 'Escape') close()
}

onMounted(() => document.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
  document.body.classList.remove('modal-open')
  clearTimeout(previewTimer)
})
</script>

<template>
  <Teleport to="body">
    <Transition name="modal-fade">
      <div v-if="open" class="modal-overlay" @mousedown.self="close">
        <section
          class="modal-card bookmark-modal"
          role="dialog"
          aria-modal="true"
          :aria-labelledby="'bookmark-modal-title'"
        >
          <header class="modal-head">
            <div>
              <span class="modal-eyebrow">{{ isEditing ? 'Manage bookmark' : 'New bookmark' }}</span>
              <h2 id="bookmark-modal-title">{{ modalTitle }}</h2>
              <p>{{ isEditing ? '更新后会立即同步到启动台。' : '保存后会显示在你的后台导航首页。' }}</p>
            </div>
            <button type="button" class="icon-button close-button" aria-label="关闭" @click="close">
              <SvgIcon name="close" :size="18" />
            </button>
          </header>

          <form class="modal-body" @submit.prevent="submit">
            <div class="form-field">
              <label for="bookmark-url">网址</label>
              <div class="input-shell">
                <SvgIcon name="globe" :size="18" />
                <input
                  id="bookmark-url"
                  ref="urlInput"
                  v-model="form.url"
                  type="text"
                  inputmode="url"
                  autocomplete="url"
                  placeholder="https://grafana.company.com"
                  @blur="runPreview(true)"
                />
              </div>
              <div class="field-status" :class="`field-status--${previewState}`">
                <span class="status-dot" />
                {{ previewMessage }}
              </div>
            </div>

            <div class="form-field">
              <label for="bookmark-title">
                标题
                <span>可修改自动识别结果</span>
              </label>
              <div class="input-shell">
                <SvgIcon name="type" :size="18" />
                <input
                  id="bookmark-title"
                  v-model="form.title"
                  maxlength="120"
                  autocomplete="off"
                  placeholder="例如：Grafana 监控"
                  @input="onTitleInput"
                />
              </div>
            </div>

            <fieldset class="form-field environment-field">
              <legend>
                环境
                <span>默认生产环境</span>
              </legend>
              <div class="environment-select">
                <label v-for="item in [
                  { value: 'prod', label: '生产环境', short: 'Prod' },
                  { value: 'test', label: '测试环境', short: 'Test' },
                  { value: 'dev', label: '开发环境', short: 'Dev' },
                ]" :key="item.value" class="environment-option" :class="[item.value, { selected: form.environment === item.value }]">
                  <input v-model="form.environment" type="radio" name="environment" :value="item.value" />
                  <span class="environment-radio" />
                  <span class="environment-copy">
                    <strong>{{ item.label }}</strong>
                    <small>{{ item.short }}</small>
                  </span>
                </label>
              </div>
            </fieldset>

            <div class="form-field icon-field">
              <label>
                图标
                <span>默认使用网站 favicon</span>
              </label>
              <div class="icon-upload">
                <AppIcon :src="iconPreview" :label="form.title || form.url" size="medium" />
                <div class="icon-upload-copy">
                  <strong>{{ hasCustomIcon ? '正在使用自定义图标' : '正在使用网站图标' }}</strong>
                  <span>推荐 1:1 图片，最大 2 MB</span>
                </div>
                <div class="icon-upload-actions">
                  <button type="button" class="small-button" @click="fileInput?.click()">
                    <SvgIcon name="upload" :size="15" />
                    自定义上传
                  </button>
                  <button v-if="hasCustomIcon" type="button" class="text-button" @click="restoreWebsiteIcon">
                    恢复默认
                  </button>
                </div>
                <input
                  ref="fileInput"
                  class="visually-hidden"
                  type="file"
                  accept="image/png,image/jpeg,image/webp,image/gif,image/svg+xml"
                  @change="onFileChange"
                />
              </div>
            </div>

            <footer class="modal-actions">
              <button type="button" class="secondary-button" :disabled="saving" @click="close">取消</button>
              <button type="submit" class="primary-button" :disabled="saving">
                <span v-if="saving" class="button-spinner" />
                <SvgIcon v-else :name="isEditing ? 'check' : 'plus'" :size="18" />
                {{ saving ? '保存中…' : (isEditing ? '保存修改' : '添加后台') }}
              </button>
            </footer>
          </form>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
