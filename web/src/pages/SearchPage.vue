<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, type SearchMessageResult } from '@/shared/api'
import { authorDisplayName, buildMessageAuthorLookup, mentionAvatarUrl, mentionInitial, messageFragments } from '@/shared/messageMentions'
import MessageAttachments from '@/shared/components/MessageAttachments.vue'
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
      </div>
    </header>

    <div class="archive-scroll min-h-0 flex-1 overflow-y-auto px-4 py-5 sm:px-6">
      <div class="space-y-5">
        <div class="rounded-[28px] border border-white/5 bg-[#232428] p-4 shadow-[0_20px_70px_rgba(0,0,0,0.2)]">
          <div class="flex flex-col gap-3 lg:flex-row lg:items-center">
            <input
              v-model="query"
              type="text"
              placeholder="Search archived message content..."
              class="flex-1 rounded-2xl border border-white/10 bg-black/10 px-4 py-3 text-sm text-white outline-none transition placeholder:text-[#949ba4] focus:border-[#5865f2]"
            />
            <button
              class="rounded-2xl bg-[#5865f2] px-5 py-3 text-sm font-medium text-white transition hover:bg-[#6d78f7] disabled:cursor-not-allowed disabled:bg-[#4d5570]"
              @click="handleSearch"
              :disabled="loading || !query.trim()"
            >
              <span v-if="loading" class="loading loading-spinner loading-sm"></span>
              <span v-else>Search</span>
            </button>
            <div class="flex flex-wrap gap-2 lg:ml-auto">
              <button
                class="rounded-2xl border px-4 py-3 text-sm font-medium transition"
                :class="includeGuilds ? 'border-[#5865f2] bg-[#5865f2]/15 text-white' : 'border-white/10 bg-black/10 text-[#949ba4]'"
                @click="includeGuilds = !includeGuilds"
              >
                Guilds
              </button>
              <button
                class="rounded-2xl border px-4 py-3 text-sm font-medium transition"
                :class="includeDMs ? 'border-[#5865f2] bg-[#5865f2]/15 text-white' : 'border-white/10 bg-black/10 text-[#949ba4]'"
                @click="includeDMs = !includeDMs"
              >
                DMs
              </button>
            </div>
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
                <span class="rounded-full bg-white/5 px-2 py-1 text-[#b5bac1]">
                  {{ result.guild ? '#' : '@' }}{{ result.channel.name ?? result.channel.id }}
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
                  <span
                    v-else
                    class="mx-0.5 inline-flex items-center gap-1 rounded-full border border-[#3f4552] bg-[#2b3242] px-2 py-0.5 align-text-bottom text-[13px] font-medium text-[#f2f3f5]"
                  >
                    <img
                      v-if="mentionAvatarUrl(fragment)"
                      :src="mentionAvatarUrl(fragment)"
                      :alt="fragment.value"
                      class="h-4 w-4 rounded-full object-cover"
                      loading="lazy"
                      referrerpolicy="no-referrer"
                    />
                    <span
                      v-else
                      class="flex h-4 w-4 items-center justify-center rounded-full bg-[#5865f2] text-[10px] font-bold text-white"
                    >
                      {{ mentionInitial(fragment) }}
                    </span>
                    <span>{{ fragment.value }}</span>
                  </span>
                </template>
              </p>
              <MessageAttachments :attachments="result.message.attachments" />
            </div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>
