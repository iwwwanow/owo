<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useData } from 'vitepress'

interface RedocModule {
  init: (
    specOrSpecUrl: string | Record<string, unknown>,
    options?: Record<string, unknown>,
    element?: Element | null
  ) => unknown
}

const container = ref<HTMLDivElement | null>(null)
const error = ref('')
const { site } = useData()

onMounted(async () => {
  if (!container.value) return
  const base = site.value.base || '/'
  try {
    const redoc = (await import(
      /* @vite-ignore */ `${base}redoc.standalone.js`
    )) as RedocModule
    redoc.init(
      `${base}openapi.json`,
      { disableTelemetry: true },
      container.value
    )
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
})
</script>

<template>
  <div class="redoc-wrap">
    <div v-if="error" class="redoc-error">
      Failed to load API reference: {{ error }}
    </div>
    <div ref="container" class="redoc-container"></div>
  </div>
</template>

<style scoped>
.redoc-wrap {
  width: 100%;
}

.redoc-container {
  width: 100%;
  min-height: 80vh;
}

.redoc-error {
  padding: 16px;
  color: var(--vp-c-danger-1);
}
</style>
