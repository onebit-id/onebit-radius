<script setup>
defineProps({
  variant: { type: String, default: 'neutral' }, // neutral | success | danger | warning | info
  dot: { type: Boolean, default: true },
})

const variantClasses = {
  neutral: 'bg-slate-100 text-slate-700 border border-slate-200 dark:bg-white/[0.06] dark:text-slate-300 dark:border-white/10',
  success: 'bg-emerald-500/10 text-emerald-700 border border-emerald-500/20 dark:text-emerald-400',
  danger: 'bg-rose-500/10 text-rose-700 border border-rose-500/20 dark:text-rose-400',
  warning: 'bg-amber-500/10 text-amber-700 border border-amber-500/20 dark:text-amber-400',
  info: 'bg-[#009CDC]/10 text-[#0077B6] border border-[#009CDC]/25 dark:text-[#38BDF8]',
}

const dotClasses = {
  neutral: 'bg-slate-500',
  success: 'bg-emerald-500',
  danger: 'bg-rose-500',
  warning: 'bg-amber-500',
  info: 'bg-[#009CDC]',
}
</script>

<template>
  <span
    class="inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-[11px] font-medium"
    :class="variantClasses[variant] || variantClasses.neutral"
  >
    <span v-if="dot" class="w-1.5 h-1.5 rounded-full shrink-0" :class="dotClasses[variant] || dotClasses.neutral"></span>
    <slot />
  </span>
</template>
