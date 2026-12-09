<script setup>
import { AlertTriangle, X } from '@lucide/vue'
import { useConfirmStore } from '../../stores/confirm.js'

const confirmStore = useConfirmStore()
</script>

<template>
  <Transition
    enter-active-class="transition duration-150 ease-out"
    enter-from-class="opacity-0"
    enter-to-class="opacity-100"
    leave-active-class="transition duration-100 ease-in"
    leave-from-class="opacity-100"
    leave-to-class="opacity-0"
  >
    <div
      v-if="confirmStore.open"
      class="fixed inset-0 z-[90] flex items-center justify-center bg-black/45 backdrop-blur-xs px-4"
      @click.self="confirmStore.cancel"
    >
      <div class="w-full max-w-sm rounded-lg bg-white border border-slate-200 shadow-xl p-5">
        <div class="flex items-start gap-3">
          <div
            class="w-9 h-9 rounded-md flex items-center justify-center shrink-0"
            :class="confirmStore.variant === 'danger' ? 'bg-rose-500/10 text-rose-600' : 'bg-zinc-100 text-zinc-700'"
          >
            <AlertTriangle class="w-4 h-4" />
          </div>
          <div class="flex-1 min-w-0">
            <div class="flex items-center justify-between gap-2">
              <h3 class="text-sm font-semibold text-slate-900">{{ confirmStore.title }}</h3>
              <button
                class="p-1 rounded-md text-slate-400 hover:text-slate-700 hover:bg-slate-100 transition-colors"
                @click="confirmStore.cancel"
              >
                <X class="w-4 h-4" />
              </button>
            </div>
            <p class="mt-1 text-xs text-slate-600 leading-relaxed">
              {{ confirmStore.message }}
            </p>
          </div>
        </div>

        <div class="flex justify-end gap-2 mt-5">
          <button
            type="button"
            class="rounded-md px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-100 border border-slate-200 transition-colors"
            @click="confirmStore.cancel"
          >
            {{ confirmStore.cancelText }}
          </button>
          <button
            type="button"
            class="rounded-md px-3.5 py-1.5 text-xs font-semibold transition-colors"
            :class="
              confirmStore.variant === 'danger'
                ? 'bg-rose-600 hover:bg-rose-500 text-white'
                : 'bg-[var(--btn-primary-bg)] hover:bg-[var(--btn-primary-hover)] text-[var(--btn-primary-text)]'
            "
            @click="confirmStore.confirm"
          >
            {{ confirmStore.confirmText }}
          </button>
        </div>
      </div>
    </div>
  </Transition>
</template>
