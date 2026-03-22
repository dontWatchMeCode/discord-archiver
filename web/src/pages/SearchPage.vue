<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, type SearchMessageResult } from '@/shared/api'
import { authorDisplayName, buildMessageAuthorLookup, messageFragments } from '@/shared/messageMentions'
import MessageAttachments from '@/shared/components/MessageAttachments.vue'
import MessageLinkPreviews from '@/shared/components/MessageLinkPreviews.vue'
import { DM_GUILD_ID } from '@/shared/composables/useArchiveData'

const router = useRouter()
const query = ref('')
const results = ref<SearchMessageResult[]>([])
const loading = ref(false)
const error = ref<string | null>(null)
const searched = ref(false)
const includeGuilds = ref(true)
const includeDMs = ref(true)
let searchDebounce: ReturnType<typeof setTimeout> | null = null
let previewRefreshTimer: ReturnType<typeof setTimeout> | null = null

const authorLookup = computed(() => buildMessageAuthorLookup(results.value.map((result) => result.message)))
const filteredResults = computed(() => results.value.filter((result) => {
  if (result.guild && includeGuilds.value) {
    return true
  }

  if (!result.guild && includeDMs.value) {
    return true
  }

  return false
}))

function fragmentsForResult(result: SearchMessageResult) {
  return messageFragments(result.message.content, authorLookup.value)
}

function resultHasPendingPreview(result: SearchMessageResult) {
  return Boolean(result.message.link_previews?.some((preview) => !preview.image_url))
}

function schedulePreviewRefresh() {
  if (previewRefreshTimer) {
    clearTimeout(previewRefreshTimer)
    previewRefreshTimer = null
  }

  if (!query.value.trim() || loading.value || document.visibilityState !== 'visible') {
    return
  }

  if (!results.value.some(resultHasPendingPreview)) {
    return
  }

  previewRefreshTimer = setTimeout(() => {
    void refreshPendingPreviews()
  }, 5000)
}

async function refreshPendingPreviews() {
  const trimmedQuery = query.value.trim()
  if (!trimmedQuery || document.visibilityState !== 'visible') {
    return
  }

  try {
    const response = await api.searchMessages({
      query: trimmedQuery,
      limit: 50,
    })
    const refreshedById = new Map((response.data.results ?? []).map((result) => [result.message.id, result]))
    results.value = results.value.map((result) => {
      const refreshed = refreshedById.get(result.message.id)
      return refreshed
        ? { ...result, message: { ...result.message, link_previews: refreshed.message.link_previews ?? [] } }
        : result
    })
  } catch {
    // Ignore transient preview refresh failures.
  } finally {
    schedulePreviewRefresh()
  }
}

function openResultChannel(result: SearchMessageResult) {
  void router.push({
    name: 'channels',
    params: {
      guildId: result.guild?.id ?? result.message.guild_id ?? DM_GUILD_ID,
      channelId: result.channel.id,
    },
    query: {
      messageId: result.message.id,
    },
  })
}

async function handleSearch() {
  if (!query.value.trim()) return
  
  loading.value = true
  error.value = null
  searched.value = true
  
  try {
    const response = await api.searchMessages({
      query: query.value,
      limit: 50,
    })
    results.value = response.data.results ?? []
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Search failed'
  } finally {
    loading.value = false
  }
}

onBeforeUnmount(() => {
  if (searchDebounce) {
    clearTimeout(searchDebounce)
  }

  if (previewRefreshTimer) {
    clearTimeout(previewRefreshTimer)
  }

  document.removeEventListener('visibilitychange', schedulePreviewRefresh)
})

watch(query, (value) => {
  if (searchDebounce) {
    clearTimeout(searchDebounce)
  }

  if (!value.trim()) {
    results.value = []
    searched.value = false
    loading.value = false
    return
  }

  searchDebounce = setTimeout(() => {
    void handleSearch()
  }, 250)
})

watch(results, () => {
  schedulePreviewRefresh()
}, { deep: true })

document.addEventListener('visibilitychange', schedulePreviewRefresh)
</script>

<template>
  <section class="flex h-full min-h-0 flex-1 flex-col overflow-hidden">
    <header class="sticky top-0 z-20 shrink-0 border-b border-white/5 bg-[#313338] px-5 py-4">
      <p class="text-xs font-semibold uppercase tracking-[0.28em] text-[#949ba4]">Search Archive</p>
      <div class="mt-2 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold text-white">Search everything</h1>
          <p class="mt-1 text-sm text-[#949ba4]">Search across all archived guilds and DMs, then toggle which results stay visible.</p>
        </div>
        <div class="inline-flex gap-1 rounded-xl border border-white/[0.08] bg-[#232428] p-1">
          <button
            class="rounded-lg px-3 py-1.5 text-sm font-medium transition"
            :class="includeGuilds ? 'bg-[#5865f2] text-white' : 'text-[#949ba4] hover:text-white'"
            @click="includeGuilds = !includeGuilds"
          >
            Guilds
          </button>
          <button
            class="rounded-lg px-3 py-1.5 text-sm font-medium transition"
            :class="includeDMs ? 'bg-[#5865f2] text-white' : 'text-[#949ba4] hover:text-white'"
            @click="includeDMs = !includeDMs"
          >
            DMs
          </button>
        </div>
      </div>
    </header>

    <div class="archive-scroll min-h-0 flex-1 overflow-y-auto px-4 py-5 sm:px-6">
      <div class="space-y-5">
        <div class="rounded-[24px] p-1">
          <div class="flex flex-col gap-3 lg:flex-row lg:items-start">
            <label class="group relative flex-1 overflow-hidden rounded-[20px] border border-white/[0.08] bg-[#232428] transition focus-within:border-[#5865f2]/70 focus-within:bg-[#26282d]">
              <span class="pointer-events-none absolute inset-y-0 left-0 flex items-center pl-4 text-[#7f8794] transition group-focus-within:text-[#c9cdfa]">
                <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" class="h-5 w-5 stroke-current">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-4.35-4.35m1.85-5.15a7 7 0 11-14 0 7 7 0 0114 0z" />
                </svg>
              </span>
              <input
                v-model="query"
                type="text"
                placeholder="Search archived messages"
                class="w-full bg-transparent py-4 pl-[52px] pr-4 text-[15px] text-white outline-none placeholder:text-[#6f7682]"
                @keydown.enter.prevent="handleSearch"
              />
            </label>
          </div>
        </div>

        <div v-if="error" class="rounded-2xl border border-red-400/20 bg-red-500/10 px-4 py-3 text-sm text-red-100">
          {{ error }}
        </div>

        <div v-else-if="searched && !filteredResults.length" class="rounded-[28px] border border-dashed border-white/10 bg-black/10 px-6 py-10 text-center text-sm text-[#949ba4]">
          No messages found matching your query.
        </div>

        <div v-else class="flex flex-col gap-1">
          <div
            v-for="result in filteredResults"
            :key="result.message.id"
            class="group grid grid-cols-[44px_minmax(0,1fr)] gap-4 rounded-2xl px-3 py-3 transition hover:bg-white/[0.03]"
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
              <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                <span class="font-medium text-[#f2f3f5]">{{ authorDisplayName(result.message.author) }}</span>
                <span class="text-xs text-[#949ba4]">{{ new Date(result.message.created_at).toLocaleString() }}</span>
              </div>
              <div class="mt-1 flex flex-wrap items-center gap-2 text-xs text-[#949ba4]">
                <span
                  class="rounded-full bg-white/5 px-2 py-1 text-[#b5bac1]"
                  :class="{ hidden: !result.guild }"
                >
                  #{{ result.channel.name ?? result.channel.id }}
                </span>
                <span v-if="result.guild" class="rounded-full border border-white/10 px-2 py-1 text-[#b5bac1]">
                  {{ result.guild.name ?? result.guild.id }}
                </span>
                <span v-else class="rounded-full border border-white/10 px-2 py-1 text-[#b5bac1]">
                  DMs
                </span>
                <button
                  type="button"
                  class="rounded-full border border-white/10 px-2 py-1 text-[#b5bac1] transition hover:border-[#5865f2]/50 hover:bg-[#5865f2]/10 hover:text-white"
                  @click="openResultChannel(result)"
                >
                  Go to channel
                </button>
              </div>
              <p v-if="fragmentsForResult(result).length" class="mt-2 whitespace-pre-wrap break-words text-[15px] leading-6 text-[#dbdee1]">
                <template v-for="(fragment, index) in fragmentsForResult(result)" :key="`${result.message.id}-${index}`">
                  <span v-if="fragment.type === 'text'">{{ fragment.value }}</span>
                  <a
                    v-else-if="fragment.type === 'link'"
                    :href="fragment.href"
                    target="_blank"
                    rel="noreferrer noopener"
                    class="text-[#7cb3ff] underline decoration-[#7cb3ff]/50 underline-offset-2 transition hover:text-[#9bc5ff]"
                  >
                    {{ fragment.value }}
                  </a>
                  <span
                    v-else
                    class="mx-0.5 inline rounded-md bg-[#3b4281]/35 pl-1 pr-1.25 py-[0.1rem] font-medium text-[#c9cdfb]"
                  >@{{ fragment.value }}</span>
                </template>
              </p>
              <MessageLinkPreviews :previews="result.message.link_previews" />
              <MessageAttachments :attachments="result.message.attachments" />
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
