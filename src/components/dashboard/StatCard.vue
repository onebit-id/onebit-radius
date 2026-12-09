<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'

const props = defineProps({
  title: { type: String, required: true },
  value: { type: String, required: true },
  subtext: { type: String, default: '' },
  dotColor: { type: String, default: 'neutral' }, // neutral | emerald | rose | amber
  icon: { type: [Object, Function], required: true },
  to: { type: String, default: '' },
})

const router = useRouter()

const dotClass = computed(() => {
  switch (props.dotColor) {
    case 'emerald':
      return 'bg-emerald-500'
    case 'rose':
      return 'bg-rose-500'
    case 'amber':
      return 'bg-amber-500'
    default:
      return 'bg-zinc-400'
  }
})

function handleClick() {
  if (props.to) {
    router.push(props.to)
  }
}
</script>

<template>
  <div
    @click="handleClick"
    class="bg-white rounded-lg border border-zinc-200 p-4 flex flex-col justify-between transition-colors"
    :class="to ? 'cursor-pointer hover:bg-zinc-50' : ''"
  >
    <div class="flex items-center justify-between gap-2">
      <span class="text-xs font-medium text-zinc-500 truncate">{{ title }}</span>
      <component :is="icon" class="w-4 h-4 text-zinc-400 shrink-0" :stroke-width="1.6" />
    </div>

    <div class="my-2.5 text-2xl font-semibold text-zinc-900 tracking-tight leading-none tabular-nums">
      {{ value }}
    </div>

    <div class="flex items-center gap-1.5 text-[11px] text-zinc-500">
      <span class="w-1.5 h-1.5 rounded-full shrink-0" :class="dotClass"></span>
      <span class="truncate tabular-nums">{{ subtext || 'Status langsung' }}</span>
    </div>
  </div>
</template>
