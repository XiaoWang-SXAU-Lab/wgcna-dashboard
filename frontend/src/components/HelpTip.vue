<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps<{ label?: string }>()
const open = ref(false)

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') open.value = false
}
watch(open, (value) => {
  if (value) window.addEventListener('keydown', onKey)
  else window.removeEventListener('keydown', onKey)
})
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <button type="button" class="ui-help-dot" :aria-label="label || 'Help'" :title="label || 'Help'" @click.prevent.stop="open = true">?</button>
  <Teleport to="body">
    <div v-if="open" class="ui-help-backdrop" @click.self="open = false">
      <div class="ui-help-dialog" role="dialog" aria-modal="true" :aria-label="label || 'Help'">
        <button type="button" class="btn-close ui-help-close" aria-label="Close" @click="open = false"></button>
        <slot />
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.ui-help-dot {
  display: inline-flex; align-items: center; justify-content: center;
  width: 17px; height: 17px; padding: 0; margin-left: .25rem;
  border: 1px solid #94a3b8; border-radius: 50%; background: #fff;
  color: #475569; font-size: 11px; line-height: 1; font-weight: 600; cursor: pointer;
}
.ui-help-dot:hover { border-color: #0f766e; color: #0f766e; }
.ui-help-backdrop { position: fixed; inset: 0; z-index: 2000; background: rgba(15, 23, 42, .45); display: flex; align-items: center; justify-content: center; padding: 24px; }
.ui-help-dialog { position: relative; width: min(720px, 100%); max-height: 86vh; overflow: auto; background: #fff; border-radius: 10px; padding: 22px 26px; box-shadow: 0 20px 50px rgba(15,23,42,.28); font-size: 13px; line-height: 1.65; }
.ui-help-close { position: absolute; top: 12px; right: 12px; }
</style>
