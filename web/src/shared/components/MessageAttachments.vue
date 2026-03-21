<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import type { AttachmentSummary } from '@/shared/api'
import { resolveMessageAttachments } from '@/shared/messageAttachments'

const props = defineProps<{
  attachments?: AttachmentSummary[] | null
}>()

const resolvedAttachments = computed(() => resolveMessageAttachments(props.attachments))
const activeImage = ref<{ url: string; filename: string } | null>(null)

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
        @click="openLightbox(attachment.url, attachment.filename)"
      >
        <img :src="attachment.url" :alt="attachment.filename" loading="lazy" />
      </button>

      <div v-else-if="attachment.kind === 'video'" class="message-attachment-media">
        <video :src="attachment.url" controls preload="metadata" />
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
