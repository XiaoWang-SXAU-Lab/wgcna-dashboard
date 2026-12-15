<script setup lang="ts">
import type { EChartsOption } from 'echarts'
import EChart from './EChart.vue'
import FigureFrame from './FigureFrame.vue'
import { t } from '../utils/i18n'

defineProps<{ option: EChartsOption }>()
const emit = defineEmits<{ (e: 'chart-click', params: unknown): void }>()
</script>

<template>
  <div>
    <FigureFrame>
      <div
        class="border rounded bg-white p-1"
        style="resize: both; overflow: auto; height: 460px; min-height: 300px; min-width: 320px; max-width: 100%"
      >
        <EChart :option="option" height="100%" @chart-click="(p: unknown) => emit('chart-click', p)" />
      </div>
    </FigureFrame>
    <div class="text-muted small mt-1">
      <i class="bi bi-arrows-angle-expand me-1"></i>{{ t('comp.resize') }}
    </div>
  </div>
</template>
