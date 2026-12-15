<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted } from 'vue'
import { notice, closeNotice } from '../utils/notice'
import { locale } from '../utils/i18n'

const text = (zh: string, en: string) => locale.value === 'zh' ? zh : en
const lines = computed(() => notice.message.split('\n').map(s => s.trim()).filter(Boolean))

function onKey(e: KeyboardEvent) {
  if (notice.open && (e.key === 'Escape' || e.key === 'Enter')) closeNotice()
}
onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <Transition name="notice">
    <div v-if="notice.open" class="notice-backdrop" @click.self="closeNotice">
      <div class="notice-card" role="alertdialog" aria-modal="true" :aria-label="notice.title">
        <div class="notice-accent"></div>
        <div class="notice-head">
          <div class="notice-badge"><i class="bi bi-exclamation-lg"></i></div>
          <div class="flex-grow-1">
            <div class="notice-kicker">{{ text('提示', 'Notice') }}</div>
            <h5 class="notice-title">{{ notice.title }}</h5>
          </div>
          <button class="btn-close" type="button" :aria-label="text('关闭', 'Close')" @click="closeNotice"></button>
        </div>
        <div class="notice-body">
          <div v-for="(line, i) in lines" :key="i" class="notice-line" :class="{ 'notice-line-sub': i > 0 && /^\(|^·|^-/.test(line) }">
            {{ line }}
          </div>
        </div>
        <div class="notice-foot">
          <button class="btn btn-warning notice-ok" type="button" @click="closeNotice">
            <i class="bi bi-check2 me-1"></i>{{ text('知道了', 'Got it') }}
          </button>
        </div>
      </div>
    </div>
  </Transition>
</template>

<style scoped>
.notice-backdrop {
  position: fixed; inset: 0; z-index: 2000;
  background: rgba(15, 23, 42, .45);
  backdrop-filter: blur(2px);
  display: flex; align-items: center; justify-content: center;
  padding: 1rem;
}
.notice-card {
  position: relative; overflow: hidden;
  width: min(560px, 100%); max-height: 80vh;
  display: flex; flex-direction: column;
  background: #fff; border-radius: 14px;
  box-shadow: 0 20px 50px rgba(15, 23, 42, .28), 0 2px 6px rgba(15, 23, 42, .12);
  font-family: inherit;
}
.notice-accent {
  position: absolute; left: 0; top: 0; bottom: 0; width: 5px;
  background: linear-gradient(180deg, #fbbf24, #f59e0b);
}
.notice-head {
  display: flex; align-items: center; gap: .9rem;
  padding: 1.1rem 1.25rem .6rem 1.4rem;
}
.notice-badge {
  flex: 0 0 auto; width: 40px; height: 40px; border-radius: 50%;
  display: flex; align-items: center; justify-content: center;
  background: #fef3c7; color: #b45309; font-size: 1.2rem;
}
.notice-kicker {
  font-size: .72rem; letter-spacing: .08em; text-transform: uppercase;
  color: #94a3b8; font-weight: 600;
}
.notice-title {
  margin: 0; font-size: 1.05rem; font-weight: 650; color: #0f172a; line-height: 1.35;
}
.notice-body {
  padding: .4rem 1.25rem .9rem 1.4rem; overflow: auto;
}
.notice-line {
  font-size: .92rem; line-height: 1.6; color: #334155; margin-bottom: .45rem;
  word-break: break-word;
}
.notice-line:first-child { color: #0f172a; font-weight: 500; }
.notice-line-sub {
  margin-left: .9rem; padding: .35rem .6rem;
  background: #f8fafc; border-left: 3px solid #e2e8f0; border-radius: 6px;
  font-size: .86rem; color: #475569;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
.notice-foot {
  display: flex; justify-content: flex-end; padding: .8rem 1.25rem 1.1rem 1.4rem;
  border-top: 1px solid #f1f5f9; background: #fcfcfd;
}
.notice-ok { border-radius: 999px; padding: .4rem 1.2rem; font-weight: 600; }

.notice-enter-active, .notice-leave-active { transition: opacity .18s ease; }
.notice-enter-active .notice-card, .notice-leave-active .notice-card {
  transition: transform .2s cubic-bezier(.2, .8, .2, 1), opacity .18s ease;
}
.notice-enter-from, .notice-leave-to { opacity: 0; }
.notice-enter-from .notice-card, .notice-leave-to .notice-card { transform: translateY(10px) scale(.97); opacity: 0; }
</style>
