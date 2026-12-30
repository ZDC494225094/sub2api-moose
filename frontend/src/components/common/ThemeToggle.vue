<template>
  <button
    type="button"
    :aria-label="label"
    :title="label"
    @click="setMode(isDark ? 'light' : 'dark')"
  >
    <Icon :name="isDark ? 'sun' : 'moon'" size="md" aria-hidden="true" />
  </button>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useThemeMode } from '@/extensions/modules/console-theme/themeMode'

const { t } = useI18n()
const { isDark, setMode } = useThemeMode()
const label = computed(() => t(isDark.value ? 'home.switchToLight' : 'home.switchToDark'))
</script>
