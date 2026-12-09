<script setup>
import { CheckCircle2, AlertCircle, AlertTriangle, Info, X } from '@lucide/vue'
import { useToastStore } from '../../stores/toast.js'

const toastStore = useToastStore()

const styles = {
  success: {
    icon: CheckCircle2,
    wrap: 'bg-white border-emerald-200 text-slate-800',
    iconClass: 'text-emerald-500',
    accent: 'bg-emerald-500',
  },
  error: {
    icon: AlertCircle,
    wrap: 'bg-white border-rose-200 text-slate-800',
    iconClass: 'text-rose-500',
    accent: 'bg-rose-500',
  },
  warning: {
    icon: AlertTriangle,
    wrap: 'bg-white border-amber-200 text-slate-800',
    iconClass: 'text-amber-500',
    accent: 'bg-amber-500',
  },
  info: {
    icon: Info,
    wrap: 'bg-white border-blue-200 text-slate-800',
    iconClass: 'text-blue-500',
    accent: 'bg-blue-500',
  },
}
</script>

<template>
  <div class="fixed bottom-4 right-4 z-[100] flex flex-col gap-2.5 w-full max-w-sm pointer-events-none px-4 sm:px-0">
    <TransitionGroup
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="translate-y-2 opacity-0 scale-95"
      enter-to-class="translate-y-0 opacity-100 scale-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="translate-y-0 opacity-100 scale-100"
      leave-to-class="translate-y-2 opacity-0 scale-95"
    >
      <div
        v-for="t in toastStore.toasts"
        :key="t.id"
        class="pointer-events-auto relative overflow-hidden rounded-lg border shadow-lg p-3 pl-3.5 flex items-start gap-2.5"
        :class="styles[t.type]?.wrap ?? styles.info.wrap"
      >
        <div class="absolute left-0 top-0 bottom-0 w-1" :class="styles[t.type]?.accent ?? styles.info.accent"></div>
        <component
          :is="styles[t.type]?.icon ?? styles.info.icon"
          class="w-5 h-5 shrink-0 mt-0.5"
          :class="styles[t.type]?.iconClass ?? styles.info.iconClass"
        />
        <div class="flex-1 min-w-0">
          <p v-if="t.title" class="text-sm font-semibold text-slate-900 leading-snug">{{ t.title }}</p>
          <p v-if="t.message" class="text-xs text-slate-600 mt-0.5 leading-relaxed">{{ t.message }}</p>
        </div>
        <button
          class="p-1 rounded-md text-slate-400 hover:text-slate-600 hover:bg-slate-100 transition-colors shrink-0"
          @click="toastStore.remove(t.id)"
        >
          <X class="w-4 h-4" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
