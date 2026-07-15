<script setup>
import { onBeforeUnmount, onMounted } from 'vue'
import SvgIcon from './SvgIcon.vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '' },
  busy: { type: Boolean, default: false },
})

const emit = defineEmits(['close', 'confirm'])

function close() {
  if (!props.busy) emit('close')
}

function onKeydown(event) {
  if (props.open && event.key === 'Escape') close()
}

onMounted(() => document.addEventListener('keydown', onKeydown))
onBeforeUnmount(() => document.removeEventListener('keydown', onKeydown))
</script>

<template>
  <Teleport to="body">
    <Transition name="modal-fade">
      <div v-if="open" class="modal-overlay confirm-overlay" @mousedown.self="close">
        <section class="modal-card confirm-dialog" role="alertdialog" aria-modal="true" aria-labelledby="confirm-title">
          <div class="danger-icon"><SvgIcon name="trash" :size="22" /></div>
          <h2 id="confirm-title">删除“{{ title }}”？</h2>
          <p>删除后无法恢复，但不会影响后台站点本身。</p>
          <div class="confirm-actions">
            <button type="button" class="secondary-button" :disabled="busy" @click="close">取消</button>
            <button type="button" class="danger-button" :disabled="busy" @click="emit('confirm')">
              <span v-if="busy" class="button-spinner" />
              {{ busy ? '删除中…' : '确认删除' }}
            </button>
          </div>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

