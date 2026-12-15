import { markRaw, reactive } from 'vue'
import type { EChartsOption } from 'echarts'

export const viewer = reactive({
  open: false,
  src: '',
  title: '',
  downloadName: 'figure.png',
  option: null as EChartsOption | null,
})

export function openFigureViewer(src: string, title = '', downloadName = 'figure.png', option: EChartsOption | null = null) {
  viewer.src = src
  viewer.title = title
  viewer.downloadName = downloadName
  viewer.option = option ? markRaw(option) : null
  viewer.open = true
}

export function closeFigureViewer() {
  viewer.open = false
  viewer.option = null
}
