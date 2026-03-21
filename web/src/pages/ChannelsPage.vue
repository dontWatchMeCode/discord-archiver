<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api, type ChannelSummary, type MessageSummary } from '@/shared/api'
import { useArchiveData } from '@/shared/composables/useArchiveData'
import { authorDisplayName, buildMessageAuthorLookup, mentionAvatarUrl, mentionInitial, messageFragments } from '@/shared/messageMentions'
import MessageAttachments from '@/shared/components/MessageAttachments.vue'

const PAGE_SIZE = 50

const route = useRoute()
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

let highlightTimeout: ReturnType<typeof setTimeout> | null = null

onBeforeUnmount(() => {
  if (highlightTimeout) {
    clearTimeout(highlightTimeout)
  }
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

const authorLookup = computed(() => buildMessageAuthorLookup(messages.value))

function fragmentsForMessage(message: MessageSummary) {
  return messageFragments(message.content, authorLookup.value)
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

async function loadInitialMessages(channelId: string) {
  loadingMessages.value = true

  try {
    const response = await api.listChannelMessages(channelId, { limit: PAGE_SIZE })
    messages.value = response.data.messages ?? []
    updatePaginationState(response.data.next_cursor_created_at, response.data.next_cursor_id)
    await nextTick()
    messagesScrollContainer.value?.scrollTo({ top: 0 })
    await maybeFillViewport()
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

  try {
    const response = await api.listChannelMessages(channelId, {
      limit: PAGE_SIZE,
      cursor_created_at: nextCursorCreatedAt.value,
      cursor_id: nextCursorId.value,
    })

    messages.value = messages.value.concat(response.data.messages ?? [])
    updatePaginationState(response.data.next_cursor_created_at, response.data.next_cursor_id)
    await maybeFillViewport()
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'Failed to load more messages'
  } finally {
    loadingMoreMessages.value = false
  }
}

function handleMessageScroll(event: Event) {
  const target = event.target as HTMLElement
  if (target.scrollTop + target.clientHeight >= target.scrollHeight - 320) {
    void loadMoreMessages()
  }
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
  if (!messageId || !selectedChannelId.value || loadingMessages.value) {
    return
  }

  await revealTargetMessage(selectedChannelId.value, messageId)
})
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
      <div class="flex flex-col gap-1">
        <div
          v-for="msg in messages"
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
            <MessageAttachments :attachments="msg.attachments" />
          </div>
        </div>

        <div v-if="!messages.length" class="rounded-[28px] border border-dashed border-white/10 bg-black/10 px-6 py-10 text-center text-sm text-[#949ba4]">
          No archived messages found for this channel.
        </div>

        <div v-else-if="loadingMoreMessages" class="flex items-center justify-center py-6">
          <span class="loading loading-spinner loading-md text-[#f2f3f5]"></span>
        </div>

        <div v-else-if="!hasMoreMessages" class="py-6 text-center text-xs uppercase tracking-[0.24em] text-[#949ba4]">
          Reached the oldest archived messages
        </div>
      </div>
    </div>
  </section>
</template>
