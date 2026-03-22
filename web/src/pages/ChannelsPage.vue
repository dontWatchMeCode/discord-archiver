<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api, type ChannelSummary, type MessageSummary } from '@/shared/api'
import { useArchiveData } from '@/shared/composables/useArchiveData'
import { authorDisplayName, buildMessageAuthorLookup, messageFragments } from '@/shared/messageMentions'
import MessageAttachments from '@/shared/components/MessageAttachments.vue'
import MessageLinkPreviews from '@/shared/components/MessageLinkPreviews.vue'

const PAGE_SIZE = 50

const route = useRoute()
const router = useRouter()
const messages = ref<MessageSummary[]>([])
const loadingMessages = ref(false)
const loadingMoreMessages = ref(false)
const hasMoreMessages = ref(false)
const nextCursorCreatedAt = ref<string | undefined>(undefined)
const nextCursorId = ref<string | undefined>(undefined)
const error = ref<string | null>(null)
const selectedChannel = ref<ChannelSummary | null>(null)
const messagesScrollContainer = ref<HTMLElement | null>(null)
const activeMessageId = ref<string | null>(null)
let previewRefreshTimer: ReturnType<typeof setTimeout> | null = null

let highlightTimeout: ReturnType<typeof setTimeout> | null = null
let scrollSyncFrame: number | null = null
const syncedScrollMessageId = ref<string | null>(null)

onBeforeUnmount(() => {
  if (highlightTimeout) {
    clearTimeout(highlightTimeout)
  }

  if (scrollSyncFrame !== null) {
    cancelAnimationFrame(scrollSyncFrame)
  }

  if (previewRefreshTimer) {
    clearTimeout(previewRefreshTimer)
  }

  document.removeEventListener('visibilitychange', schedulePreviewRefresh)
})

const { channelDisplayName, getChannelById } = useArchiveData()

const selectedChannelId = computed(() => {
  const channelId = route.params.channelId
  return typeof channelId === 'string' ? channelId : null
})

const targetMessageId = computed(() => {
  const messageId = route.query.messageId
  return typeof messageId === 'string' ? messageId : null
})

const displayedMessages = computed(() => [...messages.value].reverse())
const authorLookup = computed(() => buildMessageAuthorLookup(messages.value))

function fragmentsForMessage(message: MessageSummary) {
  return messageFragments(message.content, authorLookup.value)
}

function messageHasPendingPreview(message: MessageSummary) {
  return Boolean(message.link_previews?.some((preview) => !preview.image_url))
}

function schedulePreviewRefresh() {
  if (previewRefreshTimer) {
    clearTimeout(previewRefreshTimer)
    previewRefreshTimer = null
  }

  if (!selectedChannelId.value || loadingMessages.value || loadingMoreMessages.value || document.visibilityState !== 'visible') {
    return
  }

  if (!messages.value.some(messageHasPendingPreview)) {
    return
  }

  previewRefreshTimer = setTimeout(() => {
    void refreshPendingPreviews()
  }, 5000)
}

async function refreshPendingPreviews() {
  const channelId = selectedChannelId.value
  if (!channelId || !messages.value.length || document.visibilityState !== 'visible') {
    return
  }

  try {
    const response = await api.listChannelMessages(channelId, {
      limit: Math.min(messages.value.length, 200),
    })
    const refreshedById = new Map((response.data.messages ?? []).map((message) => [message.id, message]))
    messages.value = messages.value.map((message) => {
      const refreshed = refreshedById.get(message.id)
      return refreshed ? { ...message, link_previews: refreshed.link_previews ?? [] } : message
    })
  } catch {
    // Ignore transient preview refresh failures.
  } finally {
    schedulePreviewRefresh()
  }
}

function updatePaginationState(nextCreatedAt?: string, nextId?: string) {
  nextCursorCreatedAt.value = nextCreatedAt
  nextCursorId.value = nextId
  hasMoreMessages.value = Boolean(nextCreatedAt && nextId)
}

async function maybeFillViewport() {
  await nextTick()

  const container = messagesScrollContainer.value
  if (!container || !hasMoreMessages.value || loadingMoreMessages.value) {
    return
  }

  if (container.scrollHeight <= container.clientHeight + 48) {
    await loadMoreMessages()
  }
}

async function scrollMessagesToBottom() {
  await nextTick()

  const container = messagesScrollContainer.value
  if (container) {
    container.scrollTop = container.scrollHeight
  }
}

function isNearBottom(threshold = 96) {
  const container = messagesScrollContainer.value
  if (!container) {
    return false
  }

  return container.scrollHeight - container.clientHeight - container.scrollTop <= threshold
}

function handleMessageContentResize() {
  if (!isNearBottom()) {
    return
  }

  void scrollMessagesToBottom()
}

function currentViewportMessageId() {
  const container = messagesScrollContainer.value
  if (!container) {
    return null
  }

  const entries = Array.from(container.querySelectorAll<HTMLElement>('[data-message-id]'))
  if (!entries.length) {
    return null
  }

  const containerRect = container.getBoundingClientRect()
  const viewportCenter = containerRect.top + containerRect.height / 2

  let bestMessageId: string | null = null
  let bestDistance = Number.POSITIVE_INFINITY

  for (const entry of entries) {
    const rect = entry.getBoundingClientRect()
    const overlapsViewport = rect.bottom >= containerRect.top && rect.top <= containerRect.bottom
    if (!overlapsViewport) {
      continue
    }

    const entryCenter = rect.top + rect.height / 2
    const distance = Math.abs(entryCenter - viewportCenter)
    if (distance < bestDistance) {
      bestDistance = distance
      bestMessageId = entry.dataset.messageId ?? null
    }
  }

  return bestMessageId
}

async function syncScrollMessageId() {
  const messageId = currentViewportMessageId()
  if (!messageId || messageId === targetMessageId.value) {
    return
  }

  syncedScrollMessageId.value = messageId
  await router.replace({
    query: {
      ...route.query,
      messageId,
    },
  })
}

async function loadInitialMessages(channelId: string) {
  loadingMessages.value = true

  try {
    const response = await api.listChannelMessages(channelId, { limit: PAGE_SIZE })
    messages.value = response.data.messages ?? []
    updatePaginationState(response.data.next_cursor_created_at, response.data.next_cursor_id)
    loadingMessages.value = false
    await scrollMessagesToBottom()
    await maybeFillViewport()
    await scrollMessagesToBottom()
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Failed to load messages'
  } finally {
    loadingMessages.value = false
  }
}

async function loadMessagesUntilFound(channelId: string, messageId: string) {
  while (!messages.value.some((message) => message.id === messageId) && hasMoreMessages.value) {
    await loadMoreMessages(channelId)
  }
}

async function scrollToMessage(messageId: string) {
  await nextTick()

  const container = messagesScrollContainer.value
  const target = container?.querySelector<HTMLElement>(`[data-message-id="${messageId}"]`)
  if (!container || !target) {
    return
  }

  target.scrollIntoView({ block: 'center', behavior: 'smooth' })
  activeMessageId.value = messageId

  if (highlightTimeout) {
    clearTimeout(highlightTimeout)
  }

  highlightTimeout = setTimeout(() => {
    if (activeMessageId.value === messageId) {
      activeMessageId.value = null
    }
  }, 2500)
}

async function revealTargetMessage(channelId: string, messageId: string) {
  await loadMessagesUntilFound(channelId, messageId)

  if (messages.value.some((message) => message.id === messageId)) {
    await scrollToMessage(messageId)
  }
}

async function loadMoreMessages(channelId = selectedChannelId.value) {
  if (!channelId || !hasMoreMessages.value || loadingMessages.value || loadingMoreMessages.value) {
    return
  }

  loadingMoreMessages.value = true
  const container = messagesScrollContainer.value
  const previousScrollHeight = container?.scrollHeight ?? 0
  const previousScrollTop = container?.scrollTop ?? 0

  try {
    const response = await api.listChannelMessages(channelId, {
      limit: PAGE_SIZE,
      cursor_created_at: nextCursorCreatedAt.value,
      cursor_id: nextCursorId.value,
    })

    messages.value = messages.value.concat(response.data.messages ?? [])
    updatePaginationState(response.data.next_cursor_created_at, response.data.next_cursor_id)
    await nextTick()

    if (container) {
      container.scrollTop = container.scrollHeight - previousScrollHeight + previousScrollTop
    }

    await maybeFillViewport()
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Failed to load more messages'
  } finally {
    loadingMoreMessages.value = false
  }
}

function handleMessageScroll(event: Event) {
  const target = event.target as HTMLElement
  if (target.scrollTop <= 320) {
    void loadMoreMessages()
  }

  if (scrollSyncFrame !== null) {
    cancelAnimationFrame(scrollSyncFrame)
  }

  scrollSyncFrame = requestAnimationFrame(() => {
    scrollSyncFrame = null
    void syncScrollMessageId()
  })
}

watch(selectedChannelId, async (newId) => {
  error.value = null
  selectedChannel.value = getChannelById(newId)
  messages.value = []
  updatePaginationState(undefined, undefined)
  activeMessageId.value = null

  if (!newId) {
    return
  }

  await loadInitialMessages(newId)

  if (targetMessageId.value) {
    await revealTargetMessage(newId, targetMessageId.value)
  }
}, { immediate: true })

watch(targetMessageId, async (messageId) => {
  if (messageId && messageId === syncedScrollMessageId.value) {
    syncedScrollMessageId.value = null
    return
  }

  if (!messageId || !selectedChannelId.value || loadingMessages.value) {
    return
  }

  await revealTargetMessage(selectedChannelId.value, messageId)
})

watch(messages, () => {
  schedulePreviewRefresh()
}, { deep: true })

document.addEventListener('visibilitychange', schedulePreviewRefresh)
</script>

<template>
  <section class="flex h-full min-h-0 flex-1 flex-col overflow-hidden">
    <header class="sticky top-0 z-20 flex shrink-0 items-center justify-between gap-4 border-b border-white/5 bg-[#313338] px-5 py-4">
      <div class="min-w-0">
        <div class="flex items-center gap-2 text-[#f2f3f5]">
          <span class="text-xl text-[#949ba4]">{{ selectedChannel?.guild_id ? '#' : '@' }}</span>
          <h1 class="truncate text-base font-semibold">{{ channelDisplayName(selectedChannel) || 'Select a channel' }}</h1>
        </div>
        <p class="mt-1 truncate text-sm text-[#949ba4]">
          {{ selectedChannel?.topic ?? 'Browse archived messages in a familiar Discord-style layout.' }}
        </p>
      </div>
    </header>

    <div v-if="error" class="m-4 shrink-0 rounded-2xl border border-red-400/20 bg-red-500/10 px-4 py-3 text-sm text-red-100">
      {{ error }}
    </div>

    <div v-if="!selectedChannelId" class="flex min-h-0 flex-1 items-center justify-center px-6">
      <div class="max-w-md rounded-[28px] border border-white/5 bg-[#232428] px-8 py-10 text-center shadow-[0_24px_80px_rgba(0,0,0,0.25)]">
        <div class="mx-auto flex h-16 w-16 items-center justify-center rounded-2xl bg-white/5 text-2xl text-[#f2f3f5]">#</div>
        <h2 class="mt-5 text-2xl font-semibold text-white">Pick a conversation</h2>
        <p class="mt-3 text-sm leading-6 text-[#b5bac1]">
          Choose a channel from the sidebar to open the archived message history for that guild.
        </p>
      </div>
    </div>

    <div v-else-if="loadingMessages" class="flex min-h-0 flex-1 items-center justify-center">
      <span class="loading loading-spinner loading-lg text-[#f2f3f5]"></span>
    </div>

    <div
      v-else
      ref="messagesScrollContainer"
      class="archive-scroll min-h-0 flex-1 overflow-y-auto px-3 py-6 sm:px-6"
      @scroll.passive="handleMessageScroll"
    >
      <div class="flex min-h-full flex-col justify-end gap-1">
        <div v-if="messages.length && !hasMoreMessages" class="py-6 text-center text-xs uppercase tracking-[0.24em] text-[#949ba4]">
          Beginning of archived messages
        </div>

        <div v-else-if="loadingMoreMessages" class="flex items-center justify-center py-6">
          <span class="loading loading-spinner loading-md text-[#f2f3f5]"></span>
        </div>

        <div
          v-for="msg in displayedMessages"
          :key="msg.id"
          :data-message-id="msg.id"
          :class="{ 'is-target-message': activeMessageId === msg.id }"
          class="group grid grid-cols-[44px_minmax(0,1fr)] gap-4 rounded-2xl px-3 py-3 transition hover:bg-white/[0.03]"
        >
          <div class="flex h-11 w-11 items-center justify-center rounded-full bg-linear-to-br from-[#5865f2] to-[#8892ff] text-sm font-bold text-white">
            <img
              v-if="msg.author?.avatar_url"
              :src="msg.author.avatar_url"
              :alt="msg.author?.username ?? 'Unknown user'"
              class="h-full w-full rounded-full object-cover"
              loading="lazy"
              referrerpolicy="no-referrer"
            />
            <span v-else>{{ (msg.author?.username ?? 'U').slice(0, 1).toUpperCase() }}</span>
          </div>

          <div class="min-w-0">
            <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1">
              <span class="font-medium text-[#f2f3f5]">{{ authorDisplayName(msg.author) }}</span>
              <span v-if="msg.author?.global_name" class="text-sm text-[#949ba4]">{{ msg.author.global_name }}</span>
              <span class="text-xs text-[#949ba4]">{{ new Date(msg.created_at).toLocaleString() }}</span>
            </div>
            <p v-if="fragmentsForMessage(msg).length" class="mt-1 whitespace-pre-wrap break-words text-[15px] leading-6 text-[#dbdee1]">
              <template v-for="(fragment, index) in fragmentsForMessage(msg)" :key="`${msg.id}-${index}`">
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
                  class="mx-0.5 inline rounded-md bg-[#3b4281]/35 pl-1 pr-1.25 py-[0.1rem] font-medium text-[#c9cdfb] transition group-hover:bg-[#434a92]/45"
                >@{{ fragment.value }}</span>
              </template>
            </p>
            <MessageLinkPreviews :previews="msg.link_previews" />
            <MessageAttachments :attachments="msg.attachments" @content-resize="handleMessageContentResize" />
          </div>
        </div>

        <div v-if="!messages.length" class="rounded-[28px] border border-dashed border-white/10 bg-black/10 px-6 py-10 text-center text-sm text-[#949ba4]">
          No archived messages found for this channel.
        </div>
      </div>
    </div>
  </section>
</template>
