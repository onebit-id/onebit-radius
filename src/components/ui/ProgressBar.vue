<script setup>
defineProps({
  percent: { type: Number, required: true },
  trackClass: { type: String, default: 'bg-white/20' },
  fillClass: { type: String, default: 'bg-white' },
})
</script>

<template>
  <div class="w-full h-1.5 rounded-full overflow-hidden" :class="trackClass">
    <div
      class="h-full rounded-full"
      :class="fillClass"
      :style="{ width: `${Math.min(100, Math.max(0, percent))}%` }"
    />
  </div>
</template>
