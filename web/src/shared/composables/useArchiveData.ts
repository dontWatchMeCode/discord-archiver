import { computed, ref } from 'vue'
import { api, type ChannelSummary, type GuildSummary, type MessageSummary } from '@/shared/api'

export const DM_GUILD_ID = '@me'

export type GuildNavItem = {
  id: string
  name: string
  iconUrl?: string
  isDMs: boolean
}

const guilds = ref<GuildSummary[]>([])
const channels = ref<ChannelSummary[]>([])
const dmChannelProfiles = ref<Record<string, { name: string; iconUrl?: string }>>({})
const loading = ref(false)
const loaded = ref(false)
const error = ref<string | null>(null)
const selfUserId = ref<string | null>(null)

type DMSummaryUser = {
  id: string
  username?: string
  global_name?: string
  avatar_url?: string
}

async function fetchCurrentUser() {
  const response = await fetch('/api/users/@me')
  if (!response.ok) {
    return null
  }

  return await response.json() as DMSummaryUser
}

async function fetchChannelRecipients(channelId: string) {
  const response = await fetch(`/api/channels/${channelId}/recipients`)
  if (!response.ok) {
    return [] as DMSummaryUser[]
  }

  return await response.json() as DMSummaryUser[]
}

const guildItems = computed<GuildNavItem[]>(() => [
  {
    id: DM_GUILD_ID,
    name: 'DMs',
    isDMs: true,
  },
  ...guilds.value.map((guild) => ({
    id: guild.id,
    name: guild.name ?? guild.id,
    iconUrl: guild.icon_url,
    isDMs: false,
  })),
])

function channelsForGuild(guildId: string | null | undefined) {
  if (!guildId || guildId === DM_GUILD_ID) {
    return channels.value.filter((channel) => !channel.guild_id)
  }

  return channels.value.filter((channel) => channel.guild_id === guildId)
}

function getGuildById(guildId: string | null | undefined) {
  return guildItems.value.find((guild) => guild.id === (guildId || DM_GUILD_ID)) ?? guildItems.value[0]
}

function getChannelById(channelId: string | null | undefined) {
  if (!channelId) {
    return null
  }

  return channels.value.find((channel) => channel.id === channelId) ?? null
}

function channelDisplayName(channel: ChannelSummary | null | undefined) {
  if (!channel) {
    return ''
  }

  if (!channel.guild_id) {
    return dmChannelProfiles.value[channel.id]?.name ?? channel.name ?? channel.id
  }

  return channel.name ?? channel.id
}

function channelDisplayIconUrl(channel: ChannelSummary | null | undefined) {
  if (!channel || channel.guild_id) {
    return undefined
  }

  return dmChannelProfiles.value[channel.id]?.iconUrl
}

function pickDMParticipant(messages: MessageSummary[]) {
  const participantMap = new Map<string, { id: string; name: string; iconUrl?: string; count: number; latestCreatedAt: string }>()

  for (const message of messages) {
    const author = message.author
    if (!author?.id) {
      continue
    }

    if (selfUserId.value && author.id === selfUserId.value) {
      continue
    }

    const existing = participantMap.get(author.id)
    const name = author.global_name || author.username || author.id

    if (!existing) {
      participantMap.set(author.id, {
        id: author.id,
        name,
        iconUrl: author.avatar_url,
        count: 1,
        latestCreatedAt: message.created_at,
      })
      continue
    }

    existing.count += 1
    if (message.created_at > existing.latestCreatedAt) {
      existing.latestCreatedAt = message.created_at
    }
    if (!existing.iconUrl && author.avatar_url) {
      existing.iconUrl = author.avatar_url
    }
    if (!existing.name && name) {
      existing.name = name
    }
  }

  return Array.from(participantMap.values()).sort((left, right) => {
    if (right.count !== left.count) {
      return right.count - left.count
    }

    return right.latestCreatedAt.localeCompare(left.latestCreatedAt)
  })[0]
}

async function loadDMChannelProfiles(channelList: ChannelSummary[]) {
  const dmChannels = channelList.filter((channel) => !channel.guild_id)
  if (!dmChannels.length) {
    dmChannelProfiles.value = {}
    return
  }

  const currentUser = await fetchCurrentUser()
  selfUserId.value = currentUser?.id ?? null

  const profileEntries = await Promise.all(dmChannels.map(async (channel) => {
    try {
      const recipients = await fetchChannelRecipients(channel.id)
      const recipient = recipients.find((item) => item.id && item.id !== selfUserId.value)
      if (recipient) {
        return [channel.id, {
          name: recipient.global_name || recipient.username || recipient.id,
          iconUrl: recipient.avatar_url,
        }] as const
      }

      const response = await api.listChannelMessages(channel.id, { limit: 20 })
      const participant = pickDMParticipant(response.data.messages ?? [])

      return [channel.id, {
        name: participant?.name ?? channel.name ?? channel.id,
        iconUrl: participant?.iconUrl,
      }] as const
    } catch {
      return [channel.id, {
        name: channel.name ?? channel.id,
      }] as const
    }
  }))

  dmChannelProfiles.value = Object.fromEntries(profileEntries)
}

async function ensureArchiveData() {
  if (loading.value || loaded.value) {
    return
  }

  loading.value = true
  error.value = null

  try {
    const [guildsResponse, channelsResponse] = await Promise.all([
      api.listGuilds(),
      api.listChannels({}),
    ])

    guilds.value = guildsResponse.data ?? []
    channels.value = channelsResponse.data ?? []
    await loadDMChannelProfiles(channels.value)
    loaded.value = true
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Failed to load archive navigation'
  } finally {
    loading.value = false
  }
}

export function useArchiveData() {
  return {
    guilds,
    channels,
    guildItems,
    loading,
    loaded,
    error,
    dmChannelProfiles,
    ensureArchiveData,
    channelsForGuild,
    getGuildById,
    getChannelById,
    channelDisplayName,
    channelDisplayIconUrl,
  }
}
