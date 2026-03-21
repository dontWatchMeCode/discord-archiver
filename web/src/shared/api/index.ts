export * from './generated/discordArchiverAPI.schemas'
export { getDiscordArchiverAPI } from './generated/discordArchiverAPI'
export type {
  ListChannelsResult,
  ListChannelMessagesResult,
  ListGuildsResult,
  HealthResult,
  SearchMessagesResult,
  GetMessageResult,
  GetStatsResult,
} from './generated/discordArchiverAPI'
export { apiClient, configureApiDefaults } from './client'

import { getDiscordArchiverAPI } from './generated/discordArchiverAPI'
import './client'

export const api = getDiscordArchiverAPI()
