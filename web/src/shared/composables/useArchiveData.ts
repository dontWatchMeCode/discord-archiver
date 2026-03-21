import { computed, ref } from 'vue'
import { api, type ChannelSummary, type GuildSummary } from '@/shared/api'

export const DM_GUILD_ID = '@me'

export type GuildNavItem = {
  id: string
  name: string
  iconUrl?: string
  isDMs: boolean
}

const guilds = ref<GuildSummary[]>([])
const channels = ref<ChannelSummary[]>([])
const loading = ref(false)
const loaded = ref(false)
const error = ref<string | null>(null)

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
    ensureArchiveData,
    channelsForGuild,
    getGuildById,
    getChannelById,
  }
}
