<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { attachmentKind, attachmentUrl } from '@/shared/messageAttachments'
import { DM_GUILD_ID } from '@/shared/composables/useArchiveData'

type MediaAttachment = {
  id: string
  url: string
  canonical_url: string
  proxy_url?: string
  filename?: string
  content_type?: string
  sha256?: string
  downloaded_at?: string
  download_attempted_at?: string
  local_path?: string
}

type MediaChannel = {
  id: string
  guild_id?: string
  name?: string
}

type MediaGuild = {
  id: string
  name?: string
}

type MediaItem = {
  attachment: MediaAttachment
  message_id: string
  created_at?: string
  channel: MediaChannel
  guild?: MediaGuild
}

type MediaResponse = {
  items: MediaItem[]
  next_cursor_created_at?: string
  next_cursor_message_id?: string
  next_cursor_attachment_id?: string
}

type PreviewSize = 'small' | 'medium' | 'large'

const PREVIEW_SIZE_STORAGE_KEY = 'archive-media-preview-size'
const previewSizeOptions: Array<{ value: PreviewSize; label: string; minWidth: number }> = [
  { value: 'small', label: 'Small', minWidth: 220 },
  { value: 'medium', label: 'Medium', minWidth: 280 },
  { value: 'large', label: 'Large', minWidth: 360 },
]

const route = useRoute()
const router = useRouter()
const items = ref<MediaItem[]>([])
const loading = ref(false)
const loadingMore = ref(false)
const error = ref<string | null>(null)
const nextCursorCreatedAt = ref<string | null>(null)
const nextCursorMessageId = ref<string | null>(null)
const nextCursorAttachmentId = ref<string | null>(null)
const scrollContainer = ref<HTMLElement | null>(null)
const activeMedia = ref<{ type: 'image' | 'video'; url: string; title: string } | null>(null)
const syncedAttachmentId = ref<string | null>(null)
const previewSize = ref<PreviewSize>('medium')
let scrollSyncFrame: number | null = null

const hasMore = computed(() => Boolean(nextCursorCreatedAt.value && nextCursorMessageId.value && nextCursorAttachmentId.value))
const previewGridStyle = computed(() => {
  const option = previewSizeOptions.find((entry) => entry.value === previewSize.value) ?? previewSizeOptions[1]
  return {
    gridTemplateColumns: `repeat(auto-fill, minmax(min(100%, ${option.minWidth}px), 1fr))`,
  }
})
const canDecreasePreviewSize = computed(() => previewSize.value !== previewSizeOptions[0]?.value)
const canIncreasePreviewSize = computed(() => previewSize.value !== previewSizeOptions[previewSizeOptions.length - 1]?.value)
const targetAttachmentId = computed(() => {
  const attachmentId = route.query.attachmentId
  return typeof attachmentId === 'string' ? attachmentId : null
})

function setPreviewSize(size: PreviewSize) {
  previewSize.value = size
  window.localStorage.setItem(PREVIEW_SIZE_STORAGE_KEY, size)
}

function adjustPreviewSize(direction: -1 | 1) {
  const currentIndex = previewSizeOptions.findIndex((option) => option.value === previewSize.value)
  if (currentIndex === -1) {
    return
  }

  const nextOption = previewSizeOptions[currentIndex + direction]
  if (!nextOption) {
    return
  }

  setPreviewSize(nextOption.value)
}

function channelLabel(item: MediaItem) {
  if (!item.guild) {
    return item.channel.name ?? 'DM'
  }

  return `#${item.channel.name ?? item.channel.id}`
}

function mediaHref(item: MediaItem) {
  return attachmentUrl(item.attachment)
}

function mediaKind(item: MediaItem) {
  return attachmentKind(item.attachment)
}

function mediaTitle(item: MediaItem) {
  return item.attachment.filename ?? channelLabel(item)
}

function openLightbox(item: MediaItem) {
  const kind = mediaKind(item)
  if (kind !== 'image' && kind !== 'video') {
    return
  }

  activeMedia.value = {
    type: kind,
    url: mediaHref(item),
    title: mediaTitle(item),
  }
}

function closeLightbox() {
  activeMedia.value = null
}

function handleWindowKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && activeMedia.value) {
    closeLightbox()
  }
}

function currentViewportAttachmentId() {
  const container = scrollContainer.value
  if (!container) {
    return null
  }

  const entries = Array.from(container.querySelectorAll<HTMLElement>('[data-attachment-id]'))
  if (!entries.length) {
    return null
  }

  const containerRect = container.getBoundingClientRect()
  const viewportCenter = containerRect.top + containerRect.height / 2

  let bestAttachmentId: string | null = null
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
      bestAttachmentId = entry.dataset.attachmentId ?? null
    }
  }

  return bestAttachmentId
}

async function syncScrollAttachmentId() {
  const attachmentId = currentViewportAttachmentId()
  if (!attachmentId || attachmentId === targetAttachmentId.value) {
    return
  }

  syncedAttachmentId.value = attachmentId
  await router.replace({
    query: {
      ...route.query,
      attachmentId,
    },
  })
}

async function scrollToAttachment(attachmentId: string) {
  await nextTick()

  const container = scrollContainer.value
  const target = container?.querySelector<HTMLElement>(`[data-attachment-id="${attachmentId}"]`)
  if (!container || !target) {
    return
  }

  target.scrollIntoView({ block: 'center', behavior: 'auto' })
}

async function loadMediaUntilFound(attachmentId: string) {
  while (!items.value.some((item) => item.attachment.id === attachmentId) && hasMore.value) {
    await fetchMedia(true)
  }
}

async function revealTargetAttachment(attachmentId: string) {
  await loadMediaUntilFound(attachmentId)

  if (items.value.some((item) => item.attachment.id === attachmentId)) {
    await scrollToAttachment(attachmentId)
  }
}

function handleScroll() {
  const container = scrollContainer.value
  if (!container) {
    return
  }

  if (hasMore.value && !loading.value && !loadingMore.value) {
    const remaining = container.scrollHeight - container.scrollTop - container.clientHeight
    if (remaining < 720) {
      void fetchMedia(true)
    }
  }

  if (scrollSyncFrame !== null) {
    cancelAnimationFrame(scrollSyncFrame)
  }

  scrollSyncFrame = requestAnimationFrame(() => {
    scrollSyncFrame = null
    void syncScrollAttachmentId()
  })
}

async function fetchMedia(loadMore = false) {
  if (loadMore ? loadingMore.value : loading.value) {
    return
  }

  if (loadMore && !hasMore.value) {
    return
  }

  if (loadMore) {
    loadingMore.value = true
  } else {
    loading.value = true
  }

  error.value = null

  try {
    const params = new URLSearchParams({ limit: '60' })
    if (loadMore && nextCursorCreatedAt.value && nextCursorMessageId.value && nextCursorAttachmentId.value) {
      params.set('cursor_created_at', nextCursorCreatedAt.value)
      params.set('cursor_message_id', nextCursorMessageId.value)
      params.set('cursor_attachment_id', nextCursorAttachmentId.value)
    }

    const response = await fetch(`/api/media?${params.toString()}`)
    if (!response.ok) {
      throw new Error(`Failed to load media (${response.status})`)
    }

    const payload = await response.json() as { items?: MediaItem[]; next_cursor_created_at?: string; next_cursor_message_id?: string; next_cursor_attachment_id?: string; body?: MediaResponse }
    const body = payload.body ?? {
      items: payload.items ?? [],
      next_cursor_created_at: payload.next_cursor_created_at,
      next_cursor_message_id: payload.next_cursor_message_id,
      next_cursor_attachment_id: payload.next_cursor_attachment_id,
    }

    items.value = loadMore ? items.value.concat(body.items) : body.items
    nextCursorCreatedAt.value = body.next_cursor_created_at ?? null
    nextCursorMessageId.value = body.next_cursor_message_id ?? null
    nextCursorAttachmentId.value = body.next_cursor_attachment_id ?? null
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Failed to load media'
  } finally {
    loading.value = false
    loadingMore.value = false
  }
}

function openMessage(item: MediaItem) {
  void router.push({
    name: 'channels',
    params: {
      guildId: item.guild?.id ?? item.channel.guild_id ?? DM_GUILD_ID,
      channelId: item.channel.id,
    },
    query: {
      messageId: item.message_id,
    },
  })
}

onMounted(() => {
  const savedPreviewSize = window.localStorage.getItem(PREVIEW_SIZE_STORAGE_KEY)
  if (savedPreviewSize === 'small' || savedPreviewSize === 'medium' || savedPreviewSize === 'large') {
    previewSize.value = savedPreviewSize
  }

  window.addEventListener('keydown', handleWindowKeydown)
  void (async () => {
    await fetchMedia()
    if (targetAttachmentId.value) {
      await revealTargetAttachment(targetAttachmentId.value)
    }
  })()
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleWindowKeydown)
  if (scrollSyncFrame !== null) {
    cancelAnimationFrame(scrollSyncFrame)
  }
})

watch(targetAttachmentId, async (attachmentId) => {
  if (attachmentId && attachmentId === syncedAttachmentId.value) {
    syncedAttachmentId.value = null
    return
  }

  if (!attachmentId || loading.value) {
    return
  }

  await revealTargetAttachment(attachmentId)
})
</script>

<template>
  <section class="flex h-full min-h-0 flex-1 flex-col overflow-hidden">
    <header class="sticky top-0 z-20 shrink-0 border-b border-white/5 bg-[#313338] px-5 py-4">
      <p class="text-xs font-semibold uppercase tracking-[0.28em] text-[#949ba4]">Archive Media</p>
      <div class="mt-2 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold text-white">All media</h1>
          <p class="mt-1 text-sm text-[#949ba4]">A grid of archived images, videos, and audio attachments.</p>
        </div>
        <div class="inline-flex items-center gap-2 rounded-xl border border-white/[0.08] bg-[#232428] p-1.5" aria-label="Preview size controls">
          <button
            type="button"
            class="inline-flex h-9 w-9 items-center justify-center rounded-lg text-lg font-semibold transition"
            :class="canDecreasePreviewSize ? 'text-white hover:bg-white/8' : 'cursor-not-allowed text-[#5f6671]'"
            :disabled="!canDecreasePreviewSize"
            aria-label="Decrease preview size"
            @click="adjustPreviewSize(-1)"
          >
            -
          </button>
          <span class="min-w-[4.5rem] text-center text-sm font-medium text-[#b5bac1]">{{ previewSize }}</span>
          <button
            type="button"
            class="inline-flex h-9 w-9 items-center justify-center rounded-lg text-lg font-semibold transition"
            :class="canIncreasePreviewSize ? 'text-white hover:bg-white/8' : 'cursor-not-allowed text-[#5f6671]'"
            :disabled="!canIncreasePreviewSize"
            aria-label="Increase preview size"
            @click="adjustPreviewSize(1)"
          >
            +
          </button>
        </div>
      </div>
    </header>

    <div ref="scrollContainer" class="archive-scroll min-h-0 flex-1 overflow-y-auto px-4 py-5 sm:px-6" @scroll.passive="handleScroll">
      <div v-if="error" class="rounded-2xl border border-red-400/20 bg-red-500/10 px-4 py-3 text-sm text-red-100">
        {{ error }}
      </div>

      <div v-else-if="loading" class="flex min-h-[240px] items-center justify-center">
        <span class="loading loading-spinner loading-lg text-[#f2f3f5]"></span>
      </div>

      <div v-else-if="!items.length" class="rounded-[28px] border border-dashed border-white/10 bg-black/10 px-6 py-10 text-center text-sm text-[#949ba4]">
        No archived media found.
      </div>

      <div v-else class="space-y-5">
        <div class="grid gap-4" :style="previewGridStyle">
          <article
            v-for="item in items"
            :key="item.attachment.id"
            :data-attachment-id="item.attachment.id"
            class="overflow-hidden rounded-[22px] border border-white/[0.08] bg-[#232428]"
          >
            <button
              v-if="mediaKind(item) === 'image' || mediaKind(item) === 'video'"
              type="button"
              class="relative block w-full cursor-zoom-in bg-black/20 text-left"
              @click="openLightbox(item)"
            >
              <span
                v-if="mediaKind(item) === 'video'"
                class="pointer-events-none absolute left-3 top-3 z-10 inline-flex h-8 w-8 items-center justify-center rounded-full bg-black/55 text-white shadow-[0_8px_24px_rgba(0,0,0,0.28)]"
              >
                <svg xmlns="http://www.w3.org/2000/svg" fill="currentColor" viewBox="0 0 24 24" class="h-4 w-4">
                  <path d="M8 6.82v10.36c0 .79.87 1.27 1.54.84l8.14-5.18a1 1 0 000-1.68L9.54 5.98A1 1 0 008 6.82z" />
                </svg>
              </span>
              <img
                v-if="mediaKind(item) === 'image'"
                :src="mediaHref(item)"
                :alt="item.attachment.filename ?? 'Archived image'"
                class="aspect-square w-full object-cover"
                loading="lazy"
              />
              <video
                v-else-if="mediaKind(item) === 'video'"
                :src="mediaHref(item)"
                class="aspect-square w-full object-cover"
                muted
                playsinline
                preload="metadata"
              />
            </button>

            <div v-else class="flex aspect-square flex-col justify-between bg-black/20 p-4 text-[#dbdee1]">
              <div class="text-xs font-semibold uppercase tracking-[0.22em] text-[#949ba4]">Audio</div>
              <div>
                <p class="line-clamp-2 text-sm font-medium text-white">{{ item.attachment.filename ?? 'Audio attachment' }}</p>
                <audio class="mt-3 w-full" :src="mediaHref(item)" controls preload="metadata" />
              </div>
            </div>

            <div class="flex items-center justify-between gap-3 p-4">
              <div class="flex min-w-0 flex-wrap items-center gap-2 text-sm text-[#b5bac1]">
                <span class="truncate text-white">{{ channelLabel(item) }}</span>
                <span v-if="item.guild" class="truncate text-[#949ba4]">{{ item.guild.name ?? item.guild.id }}</span>
              </div>
              <button
                type="button"
                class="shrink-0 text-sm font-medium text-[#949ba4] transition hover:text-white"
                @click="openMessage(item)"
              >
                Go to
              </button>
            </div>
          </article>
        </div>

        <div v-if="loadingMore" class="flex justify-center pb-2 pt-1">
          <span class="loading loading-spinner loading-md text-[#f2f3f5]"></span>
        </div>
      </div>
    </div>

    <Teleport to="body">
      <div v-if="activeMedia" class="message-lightbox" role="dialog" aria-modal="true" :aria-label="activeMedia.title" @click.self="closeLightbox">
        <button type="button" class="message-lightbox-close" aria-label="Close media preview" @click="closeLightbox">
          x
        </button>
        <img v-if="activeMedia.type === 'image'" class="message-lightbox-image" :src="activeMedia.url" :alt="activeMedia.title" />
        <video v-else class="message-lightbox-video" :src="activeMedia.url" controls playsinline preload="metadata" />
      </div>
    </Teleport>
  </section>
</template>

<style scoped>
.message-lightbox {
  position: fixed;
  inset: 0;
  z-index: 1000;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: rgba(10, 12, 16, 0.88);
  backdrop-filter: blur(10px);
}

.message-lightbox-image,
.message-lightbox-video {
  display: block;
  max-width: min(100%, 1400px);
  max-height: calc(100vh - 48px);
  border-radius: 20px;
  box-shadow: 0 30px 80px rgba(0, 0, 0, 0.45);
}

.message-lightbox-close {
  position: absolute;
  top: 20px;
  right: 20px;
  display: inline-flex;
  height: 44px;
  width: 44px;
  align-items: center;
  justify-content: center;
  border: 1px solid rgba(255, 255, 255, 0.12);
  border-radius: 999px;
  background: rgba(15, 17, 22, 0.72);
  color: #f2f3f5;
  cursor: pointer;
  font-size: 1.25rem;
  line-height: 1;
}

.message-lightbox-close:hover {
  background: rgba(30, 33, 41, 0.88);
}

@media (max-width: 640px) {
  .message-lightbox {
    padding: 16px;
  }

  .message-lightbox-image,
  .message-lightbox-video {
    max-height: calc(100vh - 32px);
    border-radius: 16px;
  }
}
</style>
