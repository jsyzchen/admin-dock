<script setup>
import { nextTick, onMounted, ref } from 'vue'
import { login } from '../api.js'
import SvgIcon from './SvgIcon.vue'

const emit = defineEmits(['authenticated'])

const usernameInput = ref(null)
const username = ref('')
const password = ref('')
const showPassword = ref(false)
const submitting = ref(false)
const errorMessage = ref('')

async function submit() {
  errorMessage.value = ''
  const trimmedUsername = username.value.trim()
  if (!trimmedUsername) {
    errorMessage.value = '请输入用户名'
    usernameInput.value?.focus()
    return
  }
  if (!password.value) {
    errorMessage.value = '请输入密码'
    return
  }

  submitting.value = true
  try {
    const result = await login(trimmedUsername, password.value)
    password.value = ''
    emit('authenticated', result)
  } catch (error) {
    errorMessage.value = error.message || '登录失败，请稍后重试'
  } finally {
    submitting.value = false
  }
}

onMounted(async () => {
  await nextTick()
  usernameInput.value?.focus()
})
</script>

<template>
  <main class="login-stage" aria-label="登录后台导航">
    <section class="login-card">
      <div class="login-brand">
        <span class="brand-mark"><i /><i /><i /><i /></span>
        <div class="brand-copy">
          <strong>后台导航</strong>
          <small>Admin Dock</small>
        </div>
      </div>

      <div class="login-head">
        <h1>请先登录</h1>
        <p>已启用访问保护，验证后即可查看和管理常用后台。</p>
      </div>

      <form class="login-form" @submit.prevent="submit">
        <div class="form-field">
          <label for="login-username">用户名</label>
          <div class="input-shell">
            <SvgIcon name="user" :size="18" />
            <input
              id="login-username"
              ref="usernameInput"
              v-model="username"
              type="text"
              autocomplete="username"
              placeholder="默认 admin"
            />
          </div>
        </div>

        <div class="form-field">
          <label for="login-password">密码</label>
          <div class="input-shell">
            <SvgIcon name="lock" :size="18" />
            <input
              id="login-password"
              v-model="password"
              :type="showPassword ? 'text' : 'password'"
              autocomplete="current-password"
              placeholder="输入登录密码"
            />
            <button
              type="button"
              class="input-action-button"
              :aria-label="showPassword ? '隐藏密码' : '显示密码'"
              @click="showPassword = !showPassword"
            >
              <SvgIcon :name="showPassword ? 'eye-off' : 'eye'" :size="16" />
            </button>
          </div>
        </div>

        <p v-if="errorMessage" class="login-error" role="alert">
          {{ errorMessage }}
        </p>

        <button type="submit" class="primary-button login-submit" :disabled="submitting">
          <span v-if="submitting" class="button-spinner" />
          <SvgIcon v-else name="lock" :size="17" />
          {{ submitting ? '登录中…' : '进入启动台' }}
        </button>
      </form>
    </section>
  </main>
</template>
