import { nextTick, type Ref } from 'vue'
import { getTooltipPosition } from '@/utils/floatingPanel'

// 浮层默认放在图标右侧，放不下时翻到左侧或贴视口边缘（见 getTooltipPosition）
export const placeUsageTooltip = async (
  rect: DOMRect,
  tipEl: Ref<HTMLElement | null>,
  position: Ref<{ x: number; y: number }>
) => {
  // 先放在左上角渲染，测量时宽度不受右侧剩余空间挤压
  position.value = { x: 0, y: 0 }
  await nextTick()
  if (!tipEl.value) return
  const { width, height } = tipEl.value.getBoundingClientRect()
  const { left, top } = getTooltipPosition(
    rect,
    { width, height },
    document.documentElement.clientWidth || window.innerWidth,
    window.innerHeight,
    'right'
  )
  position.value = { x: left, y: top }
}
