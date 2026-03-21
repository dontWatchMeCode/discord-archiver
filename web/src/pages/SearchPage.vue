<script setup lang="ts">
import { ref } from 'vue'
import { api, type SearchMessageResult } from '@/shared/api'

const query = ref('')
const results = ref<SearchMessageResult[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
const searched = ref(false)

async function handleSearch() {
  if (!query.value.trim()) return
  
  loading.value = true
  error.value = null
  searched.value = true
  
  try {
    const response = await api.searchMessages({ query: query.value, limit: 50 })
    results.value = response.data.results ?? []
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Search failed'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="space-y-6">
    <h1 class="text-2xl font-bold text-base-content">Search Messages</h1>

    <div class="join w-full">
      <input 
        v-model="query"
        type="text" 
        placeholder="Search message content..." 
        class="input input-bordered join-item flex-1"
        @keyup.enter="handleSearch"
      />
      <button 
        class="btn btn-primary join-item"
        @click="handleSearch"
        :disabled="loading || !query.trim()"
      >
        <span v-if="loading" class="loading loading-spinner loading-sm"></span>
        <span v-else>Search</span>
      </button>
    </div>

    <div v-if="error" class="alert alert-error">
      <span>{{ error }}</span>
    </div>

    <div v-else-if="searched && results.length === 0" class="text-center text-base-content/50 py-8">
      No messages found matching your query.
    </div>

    <div v-else class="space-y-4">
      <div 
        v-for="result in results" 
        :key="result.message.id" 
        class="card bg-base-100 shadow"
      >
        <div class="card-body p-4">
          <div class="flex items-center justify-between text-sm text-base-content/70 mb-2">
            <div class="flex items-center gap-2">
              <span class="font-medium">{{ result.message.author?.username ?? 'Unknown' }}</span>
              <span>in</span>
              <span class="badge badge-sm">#{{ result.channel.name ?? result.channel.id }}</span>
              <span v-if="result.guild" class="badge badge-sm badge-outline">{{ result.guild.name ?? result.guild.id }}</span>
            </div>
            <span>{{ new Date(result.message.created_at).toLocaleString() }}</span>
          </div>
          <p class="text-base-content whitespace-pre-wrap">{{ result.message.content }}</p>
        </div>
      </div>
    </div>
  </div>
</template>
