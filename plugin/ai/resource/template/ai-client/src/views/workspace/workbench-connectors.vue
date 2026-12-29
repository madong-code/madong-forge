<script setup lang="ts">
import type { AiAgent, AiDomain, AiMcpConnector } from '../../api'
import { Sparkles, UserRound } from 'lucide-vue-next'
import { t } from '../../composables/use-i18n'
import WorkbenchMcpConnectors from '../../components/workbench-mcp-connectors.vue'

export type DiscoverTab = 'experts' | 'skills' | 'connectors'

const props = defineProps<{
  tab: DiscoverTab
  agents: AiAgent[]
  domains: AiDomain[]
  connectors: AiMcpConnector[]
  selectedConnectorIds: string[]
}>()

const emit = defineEmits<{
  'update:selectedConnectorIds': [value: string[]]
  'select-agent': [id: string]
  'select-domain': [key: string]
  change: []
}>()
</script>

<template>
  <div class="lk-discover">
    <div class="lk-discover-inner">
      <section v-if="props.tab === 'connectors'" class="lk-discover-panel">
        <WorkbenchMcpConnectors
          :connectors="props.connectors"
          :selected-ids="props.selectedConnectorIds"
          @update:selected-ids="emit('update:selectedConnectorIds', $event)"
          @change="emit('change')"
        />
      </section>

      <section v-else-if="props.tab === 'experts'" class="lk-discover-panel">
        <div v-if="!props.agents.length" class="lk-discover-empty">{{ t('common.no_data') }}</div>
        <div v-else class="lk-discover-grid">
          <button
            v-for="agent in props.agents"
            :key="agent.id"
            type="button"
            class="lk-discover-card"
            @click="emit('select-agent', String(agent.id))"
          >
            <span class="lk-discover-avatar">
              <img v-if="agent.avatar" :src="agent.avatar" alt="" />
              <UserRound v-else :size="20" />
            </span>
            <strong>{{ agent.name }}</strong>
            <small>{{ agent.description || agent.greeting || '' }}</small>
          </button>
        </div>
      </section>

      <section v-else class="lk-discover-panel">
        <div v-if="!props.domains.length" class="lk-discover-empty">{{ t('common.no_data') }}</div>
        <div v-else class="lk-discover-grid">
          <button
            v-for="d in props.domains"
            :key="d.key"
            type="button"
            class="lk-discover-card"
            @click="emit('select-domain', d.key)"
          >
            <span class="lk-discover-avatar skill"><Sparkles :size="20" /></span>
            <strong>{{ d.label }}</strong>
            <small>{{ d.description || d.suggestions?.[0]?.prompt || '' }}</small>
          </button>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped>
.lk-discover {
  min-height: 100%;
  background: var(--lk-bg);
}
.lk-discover-inner {
  width: 100%;
  max-width: 1180px;
  margin: 0 auto;
  padding: 18px 28px 36px;
}
.lk-discover-panel {
  padding-top: 18px;
}
.lk-discover-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
  gap: 12px;
}
.lk-discover-card {
  display: flex;
  min-height: 132px;
  flex-direction: column;
  align-items: flex-start;
  gap: 6px;
  padding: 14px;
  border: 1px solid var(--lk-border);
  border-radius: 12px;
  background: var(--lk-surface);
  color: var(--lk-text);
  cursor: pointer;
  text-align: left;
  transition: border-color 0.15s, box-shadow 0.15s, transform 0.15s;
}
.lk-discover-card:hover {
  border-color: rgb(99 102 241 / 40%);
  box-shadow: 0 6px 18px rgb(15 23 42 / 6%);
  transform: translateY(-1px);
}
.lk-discover-card strong {
  font-size: 13px;
  font-weight: 600;
}
.lk-discover-card small {
  display: -webkit-box;
  overflow: hidden;
  color: var(--lk-text-muted);
  font-size: 11px;
  line-height: 1.5;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}
.lk-discover-avatar {
  display: inline-flex;
  width: 38px;
  height: 38px;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border-radius: 10px;
  background: rgb(99 102 241 / 10%);
  color: var(--lk-accent);
}
.lk-discover-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.lk-discover-avatar.skill {
  background: rgb(16 185 129 / 10%);
  color: #10b981;
}
.lk-discover-empty {
  padding: 32px 0;
  color: var(--lk-text-muted);
  font-size: 12px;
  text-align: center;
}
@media (max-width: 640px) {
  .lk-discover-inner {
    padding: 8px 14px 24px;
  }
}
</style>
