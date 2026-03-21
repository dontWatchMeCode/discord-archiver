<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api, type SearchMessageResult } from '@/shared/api'
import { DM_GUILD_ID, useArchiveData } from '@/shared/composables/useArchiveData'

const route = useRoute()
const query = ref('')
const results = ref<SearchMessageResult[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
const searched = ref(false)

const { getGuildById } = useArchiveData()

const guildId = computed(() => typeof route.params.guildId === 'string' ? route.params.guildId : DM_GUILD_ID)
const guild = computed(() => getGuildById(guildId.value))

async function handleSearch() {
  if (!query.value.trim()) return
  
  loading.value = true
  error.value = null
  searched.value = true
  
  try {
    const response = await api.searchMessages({
      query: query.value,
      limit: 50,
      guild_id: guildId.value === DM_GUILD_ID ? undefined : guildId.value,
    })
    results.value = response.data.results ?? []
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Search failed'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <section class="flex h-full min-h-0 flex-1 flex-col overflow-hidden">
    <header class="sticky top-0 z-20 shrink-0 border-b border-white/5 bg-[#313338] px-5 py-4">
      <p class="text-xs font-semibold uppercase tracking-[0.28em] text-[#949ba4]">Search Archive</p>
      <div class="mt-2 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold text-white">Search {{ guild?.name ?? 'Archive' }}</h1>
          <p class="mt-1 text-sm text-[#949ba4]">Find archived messages across the current guild or DM bucket.</p>
        </div>
      </div>
    </header>

    <div class="archive-scroll min-h-0 flex-1 overflow-y-auto px-4 py-5 sm:px-6">
      <div class="mx-auto max-w-4xl space-y-5">
        <div class="rounded-[28px] border border-white/5 bg-[#232428] p-4 shadow-[0_20px_70px_rgba(0,0,0,0.2)]">
          <div class="flex flex-col gap-3 sm:flex-row">
            <input
              v-model="query"
              type="text"
              placeholder="Search archived message content..."
              class="flex-1 rounded-2xl border border-white/10 bg-black/10 px-4 py-3 text-sm text-white outline-none transition placeholder:text-[#949ba4] focus:border-[#5865f2]"
              @keyup.enter="handleSearch"
            />
            <button
              class="rounded-2xl bg-[#5865f2] px-5 py-3 text-sm font-medium text-white transition hover:bg-[#6d78f7] disabled:cursor-not-allowed disabled:bg-[#4d5570]"
              @click="handleSearch"
              :disabled="loading || !query.trim()"
            >
              <span v-if="loading" class="loading loading-spinner loading-sm"></span>
              <span v-else>Search</span>
            </button>
          </div>
        </div>

        <div v-if="error" class="rounded-2xl border border-red-400/20 bg-red-500/10 px-4 py-3 text-sm text-red-100">
          {{ error }}
        </div>

        <div v-else-if="searched && results.length === 0" class="rounded-[28px] border border-dashed border-white/10 bg-black/10 px-6 py-10 text-center text-sm text-[#949ba4]">
          No messages found matching your query.
        </div>

        <div v-else class="space-y-3">
          <div
            v-for="result in results"
            :key="result.message.id"
            class="grid grid-cols-[44px_minmax(0,1fr)] gap-4 rounded-[24px] border border-white/5 bg-[#232428] p-4 shadow-[0_12px_40px_rgba(0,0,0,0.16)]"
          >
            <div class="flex h-11 w-11 items-center justify-center rounded-full bg-linear-to-br from-[#5865f2] to-[#8892ff] text-sm font-bold text-white">
              <img
                v-if="result.message.author?.avatar_url"
                :src="result.message.author.avatar_url"
                :alt="result.message.author?.username ?? 'Unknown user'"
                class="h-full w-full rounded-full object-cover"
                loading="lazy"
                referrerpolicy="no-referrer"
              />
              <span v-else>{{ (result.message.author?.username ?? 'U').slice(0, 1).toUpperCase() }}</span>
            </div>
            <div class="min-w-0">
              <div class="flex flex-wrap items-center justify-between gap-3 text-sm text-[#949ba4]">
                <div class="flex min-w-0 flex-wrap items-center gap-2">
                  <span class="font-medium text-[#f2f3f5]">{{ result.message.author?.username ?? 'Unknown' }}</span>
                  <span class="rounded-full bg-white/5 px-2 py-1 text-xs text-[#b5bac1]">#{{ result.channel.name ?? result.channel.id }}</span>
                  <span v-if="result.guild" class="rounded-full border border-white/10 px-2 py-1 text-xs text-[#b5bac1]">{{ result.guild.name ?? result.guild.id }}</span>
                </div>
                <span class="text-xs">{{ new Date(result.message.created_at).toLocaleString() }}</span>
              </div>
              <p class="mt-3 whitespace-pre-wrap break-words text-[15px] leading-6 text-[#dbdee1]">{{ result.message.content }}</p>
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
