<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { previewBookmark } from '../api.js'
import AppIcon from './AppIcon.vue'
import SvgIcon from './SvgIcon.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  bookmark: { type: Object, default: null },
  saving: { type: Boolean, default: false },
  availableTags: { type: Array, default: () => [] },
})

const emit = defineEmits(['close', 'submit', 'error'])
const urlInput = ref(null)
const fileInput = ref(null)
const tagInput = ref(null)
const previewState = ref('idle')
const titleTouched = ref(false)
const iconData = ref('')
const iconMime = ref('')
const clearCustomIcon = ref(false)
const tagDraft = ref('')
const showPassword = ref(false)
let previewTimer
let previewRequest = 0

const form = reactive({
  url: '',
  title: '',
  environment: 'prod',
  iconUrl: '',
  tags: [],
  username: '',
  password: '',
  notes: '',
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

const suggestedTags = computed(() => {
  const selected = new Set(form.tags.map((tag) => tag.toLocaleLowerCase('zh-CN')))
  const keyword = tagDraft.value.trim().toLocaleLowerCase('zh-CN')
  return props.availableTags
    .filter((tag) => {
      const lower = tag.toLocaleLowerCase('zh-CN')
      if (selected.has(lower)) return false
      return !keyword || lower.includes(keyword)
    })
    .slice(0, 12)
})

function resetForm() {
  const bookmark = props.bookmark
  form.url = bookmark?.url || ''
  form.title = bookmark?.title || ''
  form.environment = bookmark?.environment || 'prod'
  form.iconUrl = bookmark?.iconUrl || ''
  form.tags = Array.isArray(bookmark?.tags) ? [...bookmark.tags] : []
  form.username = bookmark?.username || ''
  form.password = bookmark?.password || ''
  form.notes = bookmark?.notes || ''
  tagDraft.value = ''
  showPassword.value = false
  titleTouched.value = Boolean(bookmark?.title)
  iconData.value = ''
  iconMime.value = ''
  clearCustomIcon.value = false
  previewState.value = 'idle'
}

watch(() => props.open, async (open) => {
  if (open) {
    resetForm()
    await nextTick()
    urlInput.value?.focus()
  } else {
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

function addTagsFromText(rawText) {
  const parts = String(rawText || '').split(/[,，]+/)
  const selected = new Set(form.tags.map((tag) => tag.toLocaleLowerCase('zh-CN')))
  for (const part of parts) {
    const tag = part.trim()
    if (!tag) continue
    if (Array.from(tag).length > 30) {
      emit('error', '每个标签不能超过 30 个字符')
      return false
    }
    const lower = tag.toLocaleLowerCase('zh-CN')
    if (selected.has(lower)) continue
    if (form.tags.length >= 10) {
      emit('error', '最多添加 10 个标签')
      return false
    }
    form.tags.push(tag)
    selected.add(lower)
  }
  return true
}

function onTagKeydown(event) {
  if (event.isComposing || event.keyCode === 229) return
  if (event.key === 'Enter' || event.key === ',' || event.key === '，') {
    event.preventDefault()
    if (tagDraft.value.trim()) {
      if (addTagsFromText(tagDraft.value)) tagDraft.value = ''
    }
    return
  }
  if (event.key === 'Backspace' && !tagDraft.value && form.tags.length) {
    form.tags.pop()
  }
}

function onTagBlur() {
  if (!tagDraft.value.trim()) return
  if (addTagsFromText(tagDraft.value)) tagDraft.value = ''
}

function pickSuggestedTag(tag) {
  if (addTagsFromText(tag)) {
    tagDraft.value = ''
    tagInput.value?.focus()
  }
}

function removeTag(index) {
  form.tags.splice(index, 1)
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
  if (tagDraft.value.trim()) {
    if (!addTagsFromText(tagDraft.value)) return
    tagDraft.value = ''
  }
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
    tags: [...form.tags],
    username: form.username.trim(),
    password: form.password,
    notes: form.notes.trim(),
  })
}

function onKeydown(event) {
  if (props.open && event.key === 'Escape') close()
}

onMounted(() => document.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => {
  document.removeEventListener('keydown', onKeydown)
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

            <div class="form-field">
              <label for="bookmark-tags">
                标签
                <span>可选，回车或逗号添加多个，最多 10 个</span>
              </label>
              <div class="tag-editor" @click="tagInput?.focus()">
                <SvgIcon name="tag" :size="16" class="tag-editor-icon" />
                <span v-for="(tag, index) in form.tags" :key="tag" class="tag-chip">
                  {{ tag }}
                  <button
                    type="button"
                    class="tag-chip-remove"
                    :aria-label="`移除标签 ${tag}`"
                    @click.stop="removeTag(index)"
                  >
                    <SvgIcon name="close" :size="11" />
                  </button>
                </span>
                <input
                  id="bookmark-tags"
                  ref="tagInput"
                  v-model="tagDraft"
                  type="text"
                  maxlength="30"
                  autocomplete="off"
                  :disabled="form.tags.length >= 10"
                  :placeholder="form.tags.length ? '继续输入标签…' : '例如：监控、运维、数据库'"
                  @keydown="onTagKeydown"
                  @blur="onTagBlur"
                />
              </div>
              <div v-if="suggestedTags.length && form.tags.length < 10" class="tag-suggestions">
                <span class="tag-suggestions-label">常用标签：</span>
                <button
                  v-for="tag in suggestedTags"
                  :key="tag"
                  type="button"
                  class="tag-suggestion-pill"
                  @mousedown.prevent="pickSuggestedTag(tag)"
                >
                  + {{ tag }}
                </button>
              </div>
            </div>

            <div class="form-field credential-grid">
              <div class="credential-col">
                <label for="bookmark-username">
                  用户名
                  <span>可选</span>
                </label>
                <div class="input-shell">
                  <SvgIcon name="user" :size="17" />
                  <input
                    id="bookmark-username"
                    v-model="form.username"
                    type="text"
                    maxlength="120"
                    autocomplete="off"
                    placeholder="例如：admin"
                  />
                </div>
              </div>

              <div class="credential-col">
                <label for="bookmark-password">
                  密码
                  <span>可选</span>
                </label>
                <div class="input-shell">
                  <SvgIcon name="lock" :size="17" />
                  <input
                    id="bookmark-password"
                    v-model="form.password"
                    :type="showPassword ? 'text' : 'password'"
                    maxlength="256"
                    autocomplete="new-password"
                    placeholder="用于卡片快捷复制"
                  />
                  <button
                    type="button"
                    class="input-action-button"
                    :aria-label="showPassword ? '隐藏密码' : '显示密码'"
                    @click="showPassword = !showPassword"
                  >
                    <SvgIcon :name="showPassword ? 'eye-off' : 'eye'" :size="15" />
                  </button>
                </div>
              </div>
            </div>

            <div class="form-field">
              <label for="bookmark-notes">
                备注
                <span>可选，支持多行说明</span>
              </label>
              <div class="textarea-shell">
                <textarea
                  id="bookmark-notes"
                  v-model="form.notes"
                  rows="2"
                  maxlength="1000"
                  placeholder="例如：需连接内网 VPN，或记录环境用途与注意事项"
                />
              </div>
            </div>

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
