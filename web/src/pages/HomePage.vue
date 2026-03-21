<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { api, type GuildSummary, type ChannelSummary } from '@/shared/api'

const messageCount = ref<number | null>(null)
const guilds = ref<GuildSummary[]>([])
const channels = ref<ChannelSummary[]>([])
const loading = ref(true)
const error = ref<string | null>(null)

onMounted(async () => {
  try {
    const [statsResponse, guildsResponse, channelsResponse] = await Promise.all([
      api.getStats(),
      api.listGuilds(),
      api.listChannels({}),
    ])
    messageCount.value = statsResponse.data.message_count
    guilds.value = guildsResponse.data ?? []
    channels.value = channelsResponse.data ?? []
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Failed to load data'
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="space-y-6">
    <div class="text-center">
      <h1 class="text-3xl font-bold text-base-content">Discord Archiver</h1>
      <p class="text-base-content/70 mt-2">Browse and search your archived Discord messages</p>
    </div>

    <div v-if="loading" class="text-center py-8">
      <span class="loading loading-spinner loading-lg text-primary"></span>
    </div>

    <div v-else-if="error" class="alert alert-error">
      <span>{{ error }}</span>
    </div>

    <template v-else>
      <div class="stats shadow bg-base-100">
        <div class="stat">
          <div class="stat-figure text-primary">
            <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" class="w-8 h-8 stroke-current">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M8 10h.01M12 10h.01M16 10h.01M9 16H5a2 2 0 01-2-2V6a2 2 0 012-2h14a2 2 0 012 2v8a2 2 0 01-2 2h-5l-5 5v-5z"></path>
            </svg>
          </div>
          <div class="stat-title">Archived Messages</div>
          <div class="stat-value text-primary">{{ messageCount?.toLocaleString() ?? 0 }}</div>
        </div>
        <div class="stat">
          <div class="stat-figure text-secondary">
            <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" class="w-8 h-8 stroke-current">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 21V5a2 2 0 00-2-2H7a2 2 0 00-2 2v16m14 0h2m-2 0h-5m-9 0H3m2 0h5M9 7h1m-1 4h1m4-4h1m-1 4h1m-5 10v-5a1 1 0 011-1h2a1 1 0 011 1v5m-4 0h4"></path>
            </svg>
          </div>
          <div class="stat-title">Servers</div>
          <div class="stat-value text-secondary">{{ guilds.length }}</div>
        </div>
        <div class="stat">
          <div class="stat-figure text-accent">
            <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" class="w-8 h-8 stroke-current">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 20l4-16m2 16l4-16M6 9h14M4 15h14"></path>
            </svg>
          </div>
          <div class="stat-title">Channels</div>
          <div class="stat-value text-accent">{{ channels.length }}</div>
        </div>
      </div>

      <div class="grid md:grid-cols-2 gap-4">
        <div class="card bg-base-100 shadow">
          <div class="card-body">
            <h2 class="card-title">Browse Channels</h2>
            <p class="text-base-content/70">Navigate through archived channels to view message history.</p>
            <div class="card-actions justify-end">
              <router-link to="/channels" class="btn btn-primary">View Channels</router-link>
            </div>
          </div>
        </div>

        <div class="card bg-base-100 shadow">
          <div class="card-body">
            <h2 class="card-title">Search Messages</h2>
            <p class="text-base-content/70">Search across all archived messages by content.</p>
            <div class="card-actions justify-end">
              <router-link to="/search" class="btn btn-primary">Search</router-link>
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>
