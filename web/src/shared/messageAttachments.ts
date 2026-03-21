import type { AttachmentSummary } from '@/shared/api'

export type MessageAttachmentKind = 'image' | 'video' | 'audio' | 'file'

export interface ResolvedMessageAttachment {
  id: string
  kind: MessageAttachmentKind
  url: string
  filename: string
  contentType?: string
}

function isMediaType(contentType: string | undefined, prefix: string) {
  return Boolean(contentType?.toLowerCase().startsWith(prefix))
}

function fallbackKindFromFilename(filename: string | undefined): MessageAttachmentKind {
  const normalized = filename?.toLowerCase() ?? ''

  if (/\.(avif|gif|jpe?g|png|svg|webp)$/.test(normalized)) {
    return 'image'
  }

  if (/\.(m4v|mov|mp4|mpeg|ogv|webm)$/.test(normalized)) {
    return 'video'
  }

  if (/\.(aac|flac|m4a|mp3|ogg|wav)$/.test(normalized)) {
    return 'audio'
  }

  return 'file'
}

export function attachmentUrl(attachment: AttachmentSummary) {
  if (attachment.local_path) {
    return `/media/${attachment.local_path}`
  }

  return attachment.proxy_url ?? attachment.url
}

export function attachmentKind(attachment: AttachmentSummary): MessageAttachmentKind {
  if (isMediaType(attachment.content_type, 'image/')) {
    return 'image'
  }

  if (isMediaType(attachment.content_type, 'video/')) {
    return 'video'
  }

  if (isMediaType(attachment.content_type, 'audio/')) {
    return 'audio'
  }

  return fallbackKindFromFilename(attachment.filename)
}

export function resolveMessageAttachments(attachments: AttachmentSummary[] | null | undefined): ResolvedMessageAttachment[] {
  return (attachments ?? []).map((attachment) => ({
    id: attachment.id,
    kind: attachmentKind(attachment),
    url: attachmentUrl(attachment),
    filename: attachment.filename ?? 'Attachment',
    contentType: attachment.content_type,
  }))
}
