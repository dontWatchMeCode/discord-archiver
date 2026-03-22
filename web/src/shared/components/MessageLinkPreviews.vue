<script setup lang="ts">
import { ref } from 'vue'

type LinkPreview = {
  url: string
  canonical_url?: string | null
  site_name?: string | null
  title?: string | null
  description?: string | null
  image_url?: string | null
}

defineProps<{
  previews?: LinkPreview[] | null
}>()

const hiddenPreviewImages = ref<Record<string, boolean>>({})

function hidePreviewImage(url: string) {
  hiddenPreviewImages.value = {
    ...hiddenPreviewImages.value,
    [url]: true,
  }
}
</script>

<template>
  <div v-if="previews?.length" class="message-link-previews">
    <a
      v-for="preview in previews"
      :key="preview.url"
      :href="preview.url"
      target="_blank"
      rel="noreferrer noopener"
      class="message-link-preview"
    >
      <img
        v-if="preview.image_url && !hiddenPreviewImages[preview.url]"
        :src="preview.image_url"
        :alt="preview.title ?? preview.site_name ?? 'Link preview image'"
        class="message-link-preview-image"
        loading="lazy"
        referrerpolicy="no-referrer"
        @error="hidePreviewImage(preview.url)"
      />
      <div class="message-link-preview-body" :class="{ 'is-full': !preview.image_url || hiddenPreviewImages[preview.url] }">
        <p v-if="preview.site_name" class="message-link-preview-site">{{ preview.site_name }}</p>
        <p v-if="preview.title" class="message-link-preview-title">{{ preview.title }}</p>
        <p v-else class="message-link-preview-title is-fallback">{{ preview.canonical_url ?? preview.url }}</p>
        <p v-if="preview.description" class="message-link-preview-description">{{ preview.description }}</p>
        <p class="message-link-preview-url">{{ preview.canonical_url ?? preview.url }}</p>
      </div>
    </a>
  </div>
</template>

<style scoped>
.message-link-previews {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
  margin-top: 0.75rem;
}

.message-link-preview {
  display: flex;
  gap: 0.875rem;
  width: min(100%, 36rem);
  overflow: hidden;
  border: 1px solid rgba(255, 255, 255, 0.08);
  border-radius: 1rem;
  background: rgba(255, 255, 255, 0.04);
  transition: border-color 120ms ease, background-color 120ms ease;
}

.message-link-preview:hover {
  border-color: rgba(124, 179, 255, 0.35);
  background: rgba(124, 179, 255, 0.08);
}

.message-link-preview-image {
  width: 9rem;
  min-height: 100%;
  object-fit: cover;
  background: rgba(0, 0, 0, 0.2);
}

.message-link-preview-body {
  min-width: 0;
  padding: 0.875rem 0.95rem 0.875rem 0;
}

.message-link-preview-body.is-full {
  padding-left: 0.95rem;
}

.message-link-preview-site {
  color: #949ba4;
  font-size: 0.75rem;
  line-height: 1rem;
  text-transform: uppercase;
  letter-spacing: 0.08em;
}

.message-link-preview-title {
  margin-top: 0.15rem;
  color: #f2f3f5;
  font-size: 0.95rem;
  font-weight: 600;
  line-height: 1.35rem;
}

.message-link-preview-title.is-fallback {
  overflow-wrap: anywhere;
}

.message-link-preview-description {
  margin-top: 0.25rem;
  color: #b5bac1;
  font-size: 0.875rem;
  line-height: 1.25rem;
  display: -webkit-box;
  -webkit-line-clamp: 3;
  -webkit-box-orient: vertical;
  overflow: hidden;
}

.message-link-preview-url {
  margin-top: 0.45rem;
  color: #7cb3ff;
  font-size: 0.8rem;
  line-height: 1.1rem;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

@media (max-width: 640px) {
  .message-link-preview {
    flex-direction: column;
  }

  .message-link-preview-image {
    width: 100%;
    aspect-ratio: 16 / 9;
  }

  .message-link-preview-body {
    padding: 0 0.95rem 0.95rem;
  }
}
</style>
