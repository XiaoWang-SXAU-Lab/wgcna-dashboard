import { reactive } from 'vue'

export const notice = reactive({ open: false, title: '', message: '' })

export function showNotice(title: string, message: string) {
  notice.title = title
  notice.message = message
  notice.open = true
}

export function closeNotice() {
  notice.open = false
}
