<script setup>
import { computed } from 'vue'
import { Bar } from 'vue-chartjs'
import {
  Chart as ChartJS,
  Title,
  Tooltip,
  Legend,
  BarElement,
  BarController,
  CategoryScale,
  LinearScale,
  LineElement,
  LineController,
  PointElement,
} from 'chart.js'
import { useThemeStore } from '../../stores/theme.js'

ChartJS.register(
  Title,
  Tooltip,
  Legend,
  BarElement,
  BarController,
  CategoryScale,
  LinearScale,
  LineElement,
  LineController,
  PointElement,
)

const props = defineProps({
  dailySales: {
    type: Array,
    default: () => [],
  },
})

const theme = useThemeStore()
const defaultLabels = ['Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab', 'Min']

const chartData = computed(() => {
  const labels = props.dailySales?.length ? props.dailySales.map((d) => d.dayName) : defaultLabels
  const amounts = props.dailySales?.length ? props.dailySales.map((d) => d.amount) : [0, 0, 0, 0, 0, 0, 0]

  const total = amounts.reduce((acc, curr) => acc + curr, 0)
  const avg = amounts.length ? total / amounts.length : 0

  return {
    labels,
    datasets: [
      {
        type: 'bar',
        label: 'Pendapatan',
        data: amounts,
        backgroundColor: '#009CDC',
        hoverBackgroundColor: '#0060B6',
        borderRadius: 4,
        barThickness: 14,
      },
      {
        type: 'line',
        label: 'Rata-rata',
        data: amounts.map(() => avg),
        borderColor: theme.isDark ? '#475569' : '#94A3B8',
        borderDash: [3, 3],
        pointRadius: 0,
        borderWidth: 1,
      },
    ],
  }
})

const chartOptions = computed(() => ({
  responsive: true,
  maintainAspectRatio: false,
  plugins: {
    legend: { display: false },
    tooltip: {
      backgroundColor: theme.isDark ? '#18181C' : '#09090B',
      titleColor: '#FAFAFA',
      bodyColor: '#E4E4E7',
      borderColor: theme.isDark ? 'rgba(255,255,255,0.1)' : '#27272A',
      borderWidth: 1,
      padding: 8,
      cornerRadius: 6,
      callbacks: {
        label: (context) => {
          const val = context.raw || 0
          return ` ${new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', minimumFractionDigits: 0 }).format(val)}`
        },
      },
    },
  },
  scales: {
    y: {
      beginAtZero: true,
      border: { display: false },
      ticks: {
        color: '#71717A',
        font: { size: 10 },
        callback: (value) => {
          if (value >= 1000000) return (value / 1000000).toFixed(1) + 'M'
          if (value >= 1000) return (value / 1000).toFixed(0) + 'k'
          return value
        },
      },
      grid: {
        color: theme.isDark ? 'rgba(148, 163, 184, 0.12)' : '#F1F5F9',
      },
    },
    x: {
      border: { display: false },
      ticks: {
        color: '#71717A',
        font: { size: 10 },
      },
      grid: { display: false },
    },
  },
}))
</script>

<template>
  <div class="h-36">
    <Bar :data="chartData" :options="chartOptions" />
  </div>
</template>
