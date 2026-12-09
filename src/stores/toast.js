import { defineStore } from 'pinia'
import { ref } from 'vue'

let nextId = 1

export const useToastStore = defineStore('toast', () => {
  const toasts = ref([])

  function push({ type = 'info', title = '', message = '', duration = 4000 }) {
    const id = nextId++
    toasts.value.push({ id, type, title, message })
    if (duration > 0) {
      setTimeout(() => remove(id), duration)
    }
    return id
  }

  function remove(id) {
    toasts.value = toasts.value.filter((t) => t.id !== id)
  }

  const success = (message, title = 'Berhasil') => push({ type: 'success', title, message })
  const error = (message, title = 'Terjadi Kesalahan') => push({ type: 'error', title, message, duration: 5500 })
  const warning = (message, title = 'Perhatian') => push({ type: 'warning', title, message })
  const info = (message, title = 'Informasi') => push({ type: 'info', title, message })

  return { toasts, push, remove, success, error, warning, info }
})
