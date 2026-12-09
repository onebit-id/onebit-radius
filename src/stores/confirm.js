import { defineStore } from 'pinia'
import { ref } from 'vue'

export const useConfirmStore = defineStore('confirm', () => {
  const open = ref(false)
  const title = ref('Konfirmasi')
  const message = ref('')
  const confirmText = ref('Ya, Lanjutkan')
  const cancelText = ref('Batal')
  const variant = ref('danger') // 'danger' | 'primary'

  let resolver = null

  function ask(options = {}) {
    title.value = options.title ?? 'Konfirmasi'
    message.value = options.message ?? 'Apakah Anda yakin ingin melanjutkan?'
    confirmText.value = options.confirmText ?? 'Ya, Lanjutkan'
    cancelText.value = options.cancelText ?? 'Batal'
    variant.value = options.variant ?? 'danger'
    open.value = true

    return new Promise((resolve) => {
      resolver = resolve
    })
  }

  function resolveWith(value) {
    open.value = false
    if (resolver) {
      resolver(value)
      resolver = null
    }
  }

  return {
    open,
    title,
    message,
    confirmText,
    cancelText,
    variant,
    ask,
    confirm: () => resolveWith(true),
    cancel: () => resolveWith(false),
  }
})
