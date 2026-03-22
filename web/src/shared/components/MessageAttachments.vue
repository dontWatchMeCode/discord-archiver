<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { AttachmentSummary } from '@/shared/api'
import { resolveMessageAttachments } from '@/shared/messageAttachments'

const props = defineProps<{
  attachments?: AttachmentSummary[] | null
}>()

const emit = defineEmits<{
  contentResize: []
}>()

const resolvedAttachments = computed(() => resolveMessageAttachments(props.attachments))
const activeImage = ref<{ url: string; filename: string } | null>(null)

function previewStyle(kind: 'image' | 'video') {
  return {
    aspectRatio: kind === 'video' ? '16 / 9' : '4 / 3',
  }
}

function notifyContentResize() {
  emit('contentResize')
}

function openLightbox(url: string, filename: string) {
  activeImage.value = { url, filename }
}

function closeLightbox() {
  activeImage.value = null
}

function handleWindowKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && activeImage.value) {
    closeLightbox()
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleWindowKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleWindowKeydown)
})
</script>

<template>
  <div v-if="resolvedAttachments.length" class="message-attachments">
    <template v-for="attachment in resolvedAttachments" :key="attachment.id">
      <button
        v-if="attachment.kind === 'image'"
        type="button"
        class="message-attachment-media"
        :style="previewStyle('image')"
        @click="openLightbox(attachment.url, attachment.filename)"
      >
        <img :src="attachment.url" :alt="attachment.filename" loading="lazy" @load="notifyContentResize" @error="notifyContentResize" />
      </button>

      <div v-else-if="attachment.kind === 'video'" class="message-attachment-media" :style="previewStyle('video')">
        <video :src="attachment.url" controls preload="metadata" @loadedmetadata="notifyContentResize" @error="notifyContentResize" />
      </div>

      <audio
        v-else-if="attachment.kind === 'audio'"
        class="message-attachment-audio"
        :src="attachment.url"
        controls
        preload="metadata"
      />

      <a
        v-else
        :href="attachment.url"
        target="_blank"
        rel="noreferrer"
        class="message-attachment-file"
      >
        <span class="message-attachment-file-name">{{ attachment.filename }}</span>
        <span class="message-attachment-file-meta">Open file</span>
      </a>
    </template>
  </div>

  <Teleport to="body">
    <div v-if="activeImage" class="message-lightbox" role="dialog" aria-modal="true" :aria-label="activeImage.filename" @click.self="closeLightbox">
      <button type="button" class="message-lightbox-close" aria-label="Close image preview" @click="closeLightbox">
        x
      </button>
      <img class="message-lightbox-image" :src="activeImage.url" :alt="activeImage.filename" />
    </div>
  </Teleport>
</template>

<style scoped>
.message-attachments {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  margin-top: 0.75rem;
}

.message-attachment-media {
  position: relative;
  display: block;
  width: min(100%, 26rem);
  overflow: hidden;
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 1rem;
  background:
    linear-gradient(135deg, rgba(88, 101, 242, 0.16), rgba(255, 255, 255, 0.04)),
    rgba(0, 0, 0, 0.18);
}

.message-attachment-media img,
.message-attachment-media video {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.message-attachment-audio {
  width: min(100%, 26rem);
}

.message-attachment-file {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  width: min(100%, 26rem);
  padding: 0.875rem 1rem;
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 1rem;
  background: rgba(255, 255, 255, 0.04);
}

.message-attachment-file-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.message-attachment-file-meta {
  color: #949ba4;
  font-size: 0.875rem;
}

.message-lightbox {
  position: fixed;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 2rem;
  background: rgba(0, 0, 0, 0.82);
  z-index: 60;
}

.message-lightbox-close {
  position: absolute;
  top: 1rem;
  right: 1rem;
  width: 2.5rem;
  height: 2.5rem;
  border-radius: 9999px;
  background: rgba(255, 255, 255, 0.12);
  color: white;
}

.message-lightbox-image {
  max-width: min(92vw, 80rem);
  max-height: 88vh;
  object-fit: contain;
}
</style>
