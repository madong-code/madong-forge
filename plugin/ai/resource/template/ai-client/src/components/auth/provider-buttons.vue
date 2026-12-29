<script setup lang="ts">
import { computed } from 'vue'
import { Icon } from '@iconify/vue'

import type { ThirdPartyProvider } from '../../api/auth-third-party'

const props = defineProps<{
  items: ThirdPartyProvider[]
  authorizing?: string
}>()

const emit = defineEmits<{
  (event: 'select', item: ThirdPartyProvider): void
}>()

const visibleItems = computed(() =>
  props.items.filter(
    (item) =>
      item.available === 1 &&
      (item.web_visible === undefined || item.web_visible === 1),
  ),
)
</script>

<template>
  <div v-if="visibleItems.length" class="lk-provider-buttons">
    <button
      v-for="item in visibleItems"
      :key="item.type"
      type="button"
      class="lk-provider-button"
      :style="{ background: item.color || '#909399' }"
      :disabled="authorizing === item.type"
      :aria-label="item.title || item.name"
      :title="item.title || item.name"
      @click="emit('select', item)"
    >
      <span v-if="authorizing === item.type" class="lk-provider-spinner" />
      <Icon
        v-else
        :icon="item.icon || 'ri:links-fill'"
        :width="20"
        :height="20"
        color="#fff"
      />
    </button>
  </div>
</template>

<style scoped>
.lk-provider-buttons {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 14px;
}
.lk-provider-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  padding: 0;
  border: 0;
  border-radius: 50%;
  color: #fff;
  cursor: pointer;
  box-shadow: 0 2px 8px rgb(0 0 0 / 12%);
  transition: transform 0.18s ease, box-shadow 0.18s ease, filter 0.18s ease;
}
.lk-provider-button:hover:not(:disabled) {
  transform: translateY(-2px);
  box-shadow: 0 6px 14px rgb(0 0 0 / 18%);
  filter: brightness(1.08);
}
.lk-provider-button:disabled {
  opacity: 0.45;
  filter: grayscale(1);
  cursor: not-allowed;
  box-shadow: none;
}
.lk-provider-spinner {
  width: 14px;
  height: 14px;
  border: 2px solid rgb(255 255 255 / 35%);
  border-top-color: #fff;
  border-radius: 50%;
  animation: lk-provider-spin 0.8s linear infinite;
}
@keyframes lk-provider-spin {
  to { transform: rotate(360deg); }
}
</style>
