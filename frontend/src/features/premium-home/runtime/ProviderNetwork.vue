<template>
  <div class="provider-network globe-network" role="group" aria-label="全球 AI 连接网络">
    <div class="network-grid" aria-hidden="true"></div>
    <div class="gateway-globe-stage">
      <div class="network-caption"><span class="signal-dot"></span> ONE API. MORE POSSIBILITIES.</div>
      <div class="gateway-globe-aura" aria-hidden="true"></div>
      <ProviderGlobe :is-dark="isDark" :site-logo="siteLogo" />
    </div>
    <div class="network-request" aria-hidden="true"><span class="request-method">POST</span><code>/v1/chat/completions</code><Icon name="arrowRight" size="sm" class="request-spark" /></div>
    <div class="network-footnote">UNIFIED ACCESS <span>·</span> BUILT FOR CREATORS</div>
  </div>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'
import ProviderGlobe from './ProviderGlobe.vue'

defineProps<{ isDark: boolean; siteLogo?: string }>()
</script>
