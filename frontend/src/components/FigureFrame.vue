<script setup lang="ts">
import { ref } from 'vue'
import * as echarts from 'echarts'
import type { EChartsOption } from 'echarts'
import { openFigureViewer } from '../utils/viewer'
import { showNotice } from '../utils/notice'
import { locale } from '../utils/i18n'

const props = withDefaults(defineProps<{ title?: string; filename?: string }>(), {
  title: '',
  filename: 'figure.png',
})

const text = (zh: string, en: string) => locale.value === 'zh' ? zh : en
const root = ref<HTMLElement>()

// Prefer a high-resolution export so zooming stays sharp: ECharts instances are
// re-rendered at 3x; plain images and canvases fall back to their own pixels.
function captureSource(el: HTMLElement): string | null {
  const chartDom = el.querySelector<HTMLElement>('[_echarts_instance_]')
  if (chartDom) {
    const chart = echarts.getInstanceByDom(chartDom)
    if (chart) return chart.getDataURL({ type: 'png', pixelRatio: 3, backgroundColor: '#ffffff' })
  }
  const img = el.querySelector<HTMLImageElement>('img')
  if (img && img.naturalWidth > 0 && img.src) return img.src
  const canvas = el.querySelector<HTMLCanvasElement>('canvas')
  if (canvas && canvas.width > 0) return canvas.toDataURL('image/png')
  const svg = el.querySelector<SVGSVGElement>('svg')
  if (svg) {
    const xml = new XMLSerializer().serializeToString(svg)
    return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(xml)}`
  }
  return null
}

// The live option lets the viewer re-draw the chart interactively (hover, zoom,
// legend) instead of showing a frozen picture.
function liveOption(el: HTMLElement): EChartsOption | null {
  const chartDom = el.querySelector<HTMLElement>('[_echarts_instance_]')
  const chart = chartDom ? echarts.getInstanceByDom(chartDom) : undefined
  return chart ? (chart.getOption() as EChartsOption) : null
}

function expand() {
  if (!root.value) return
  const option = liveOption(root.value)
  const src = captureSource(root.value) ?? ''
  if (!option && !src) {
    showNotice(text('无法预览', 'Cannot preview'), text('这张图还没有渲染完成，稍等片刻再试。', 'This figure has not rendered yet. Try again in a moment.'))
    return
  }
  openFigureViewer(src, props.title, props.filename, option)
}
</script>

<template>
  <div ref="root" class="figure-frame">
    <slot />
    <button class="figure-expand" type="button" :title="text('放大查看', 'Enlarge')" :aria-label="text('放大查看', 'Enlarge')" @click="expand">
      <i class="bi bi-arrows-fullscreen"></i>
    </button>
  </div>
</template>

<style scoped>
.figure-frame { position: relative; }
.figure-expand {
  position: absolute; top: 8px; right: 8px; z-index: 5;
  width: 32px; height: 32px; border-radius: 8px;
  display: flex; align-items: center; justify-content: center;
  background: rgba(255, 255, 255, .92); color: #0f766e;
  border: 1px solid #cbd5e1; box-shadow: 0 1px 4px rgba(15, 23, 42, .15);
  cursor: pointer; font-size: 1rem; opacity: .85;
  transition: opacity .15s ease, transform .15s ease, background .15s ease;
}
.figure-expand:hover { opacity: 1; background: #fff; transform: scale(1.06); }
</style>
