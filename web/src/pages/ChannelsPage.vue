<script setup lang="ts">
import { ref, onMounted, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api, type ChannelSummary, type MessageSummary } from '@/shared/api'

const route = useRoute()
const channels = ref<ChannelSummary[]>([])
const selectedChannelId = ref<string | null>(null)
const messages = ref<MessageSummary[]>([])
const loading = ref(true)
const loadingMessages = ref(false)
const error = ref<string | null>(null)

onMounted(async () => {
  try {
    const response = await api.listChannels({})
    channels.value = response.data ?? []
    if (route.params.channelId) {
      selectedChannelId.value = route.params.channelId as string
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Failed to load channels'
  } finally {
    loading.value = false
  }
})

watch(selectedChannelId, async (newId) => {
  if (!newId) {
    messages.value = []
    return
  }
  loadingMessages.value = true
  try {
    const response = await api.listChannelMessages(newId, { limit: 50 })
    messages.value = response.data.messages ?? []
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Failed to load messages'
  } finally {
    loadingMessages.value = false
  }
})
</script>

<template>
  <div class="space-y-6">
    <h1 class="text-2xl font-bold text-base-content">Channels</h1>

    <div v-if="loading" class="text-center py-8">
      <span class="loading loading-spinner loading-lg text-primary"></span>
    </div>

    <div v-else-if="error" class="alert alert-error">
      <span>{{ error }}</span>
    </div>

    <template v-else>
      <div class="grid md:grid-cols-3 gap-4">
        <div class="md:col-span-1">
          <div class="card bg-base-100 shadow h-full">
            <div class="card-body p-4">
              <h2 class="card-title text-sm">Select Channel</h2>
              <ul class="menu menu-sm bg-base-200 rounded-lg p-2">
                <li v-for="channel in channels" :key="channel.id">
                  <a 
                    :class="{ 'active': selectedChannelId === channel.id }"
                    @click="selectedChannelId = channel.id"
                  >
                    # {{ channel.name ?? channel.id }}
                  </a>
                </li>
              </ul>
            </div>
          </div>
        </div>

        <div class="md:col-span-2">
          <div class="card bg-base-100 shadow h-full">
            <div class="card-body">
              <template v-if="!selectedChannelId">
                <div class="text-center text-base-content/50 py-8">
                  Select a channel to view messages
                </div>
              </template>
              <template v-else-if="loadingMessages">
                <div class="text-center py-8">
                  <span class="loading loading-spinner loading-md text-primary"></span>
                </div>
              </template>
              <template v-else>
                <div class="space-y-4 max-h-[60vh] overflow-y-auto">
                  <div 
                    v-for="msg in messages" 
                    :key="msg.id" 
                    class="p-3 bg-base-200 rounded-lg"
                  >
                    <div class="flex items-center gap-2 text-sm text-base-content/70 mb-1">
                      <span class="font-medium">{{ msg.author?.username ?? 'Unknown' }}</span>
                      <span>{{ new Date(msg.created_at).toLocaleString() }}</span>
                    </div>
                    <p class="text-base-content whitespace-pre-wrap">{{ msg.content }}</p>
                  </div>
                </div>
              </template>
            </div>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>
