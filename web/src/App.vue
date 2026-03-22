<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { DM_GUILD_ID, useArchiveData } from '@/shared/composables/useArchiveData'

const drawerOpen = ref(false)
const route = useRoute()
const router = useRouter()

const {
  guildItems,
  loading,
  error,
  ensureArchiveData,
  channelsForGuild,
  channelDisplayIconUrl,
  channelDisplayName,
  getGuildById,
} = useArchiveData()

const currentGuildId = computed(() => {
  const guildId = route.params.guildId
  return typeof guildId === 'string' ? guildId : DM_GUILD_ID
})

const currentGuild = computed(() => getGuildById(currentGuildId.value))
const currentChannels = computed(() => channelsForGuild(currentGuildId.value))
const currentChannelId = computed(() => {
  const channelId = route.params.channelId
  return typeof channelId === 'string' ? channelId : null
})

const isUtilityRoute = computed(() => route.name === 'search' || route.name === 'media' || route.name === 'docs')

function guildBadgeLabel(name: string) {
  return name
    .split(/\s+/)
    .map((part) => part[0])
    .join('')
    .slice(0, 2)
    .toUpperCase()
}

function closeDrawer() {
  drawerOpen.value = false
}

function openGuild(guildId: string) {
  const firstChannel = channelsForGuild(guildId)[0]

  if (firstChannel) {
    router.push({
      name: 'channels',
      params: {
        guildId,
        channelId: firstChannel.id,
      },
    })
  } else {
    router.push({
      name: 'guild-home',
      params: { guildId },
    })
  }

  closeDrawer()
}

function openChannel(channelId: string) {
  router.push({
    name: 'channels',
    params: {
      guildId: currentGuildId.value,
      channelId,
    },
  })

  closeDrawer()
}

function openSearch() {
  router.push({
    name: 'search',
    params: {
      guildId: currentGuildId.value,
    },
  })

  closeDrawer()
}

function openMedia() {
  router.push({
    name: 'media',
    params: {
      guildId: currentGuildId.value,
    },
  })

  closeDrawer()
}

function openDocs() {
  router.push({
    name: 'docs',
    params: {
      guildId: currentGuildId.value,
    },
  })

  closeDrawer()
}

onMounted(async () => {
  await ensureArchiveData()

  if (route.path === '/') {
    openGuild(DM_GUILD_ID)
  }
})

watch(currentGuildId, (guildId) => {
  if (!getGuildById(guildId)) {
    openGuild(DM_GUILD_ID)
  }
})
</script>

<template>
  <div class="drawer lg:drawer-open app-shell">
    <input id="main-drawer" v-model="drawerOpen" type="checkbox" class="drawer-toggle" />

    <div class="drawer-content h-screen overflow-hidden bg-[#313338] text-[#dbdee1]">
      <header class="sticky top-0 z-30 flex shrink-0 items-center gap-3 border-b border-white/5 bg-[#1e1f22] px-4 py-3 lg:hidden">
        <label for="main-drawer" class="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-white/5 text-[#f2f3f5]">
          <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" class="h-5 w-5 stroke-current">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6h16M4 12h16M4 18h16" />
          </svg>
        </label>
        <div class="min-w-0">
          <p class="text-xs uppercase tracking-[0.3em] text-[#949ba4]">Discord Archiver</p>
          <p class="truncate text-sm font-semibold text-white">{{ currentGuild?.name ?? 'Archive' }}</p>
        </div>
      </header>

      <div class="flex h-[calc(100vh-65px)] min-h-0 lg:h-screen">
        <aside class="archive-scroll hidden w-[72px] shrink-0 overflow-y-auto border-r border-white/5 bg-[#1e1f22] lg:flex lg:flex-col lg:items-center lg:gap-3 lg:px-3 lg:py-4">
          <div class="flex w-full flex-col items-center gap-3">
            <button
              v-for="guild in guildItems"
              :key="guild.id"
              class="guild-rail-button"
              :class="{ 'is-active': guild.id === currentGuildId }"
              :title="guild.name"
              @click="openGuild(guild.id)"
            >
              <img v-if="guild.iconUrl" :src="guild.iconUrl" :alt="guild.name" class="h-full w-full rounded-[18px] object-cover" />
              <span v-else class="text-sm font-bold">{{ guild.isDMs ? 'DM' : guildBadgeLabel(guild.name) }}</span>
            </button>
          </div>

          <div class="mt-auto flex w-full flex-col items-center gap-3 pb-2 pt-3">
            <button class="guild-rail-button is-utility" title="Search" @click="openSearch">
              <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" class="h-5 w-5 stroke-current">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-4.35-4.35m1.85-5.15a7 7 0 11-14 0 7 7 0 0114 0z" />
              </svg>
            </button>
            <button class="guild-rail-button is-utility" title="Media" @click="openMedia">
              <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" class="h-5 w-5 stroke-current">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M3.75 7.5A2.25 2.25 0 016 5.25h12A2.25 2.25 0 0120.25 7.5v9A2.25 2.25 0 0118 18.75H6a2.25 2.25 0 01-2.25-2.25v-9z" />
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7.5 15l3.2-3.2a1.5 1.5 0 012.121 0L16.5 15.5m-7.5-5.75h.008v.008H9V9.75z" />
              </svg>
            </button>
            <button class="guild-rail-button is-utility" title="API Docs" @click="openDocs">
              <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" class="h-5 w-5 stroke-current">
                <path
                  stroke-linecap="round"
                  stroke-linejoin="round"
                  stroke-width="2"
                  d="M16 3.75H8A2.25 2.25 0 005.75 6v12A2.25 2.25 0 008 20.25h8A2.25 2.25 0 0018.25 18V6A2.25 2.25 0 0016 3.75zM8.75 8.25h6.5m-6.5 3.5h6.5m-6.5 3.5h4"
                />
              </svg>
            </button>
          </div>
        </aside>

        <section class="flex min-w-0 flex-1 overflow-hidden">
          <aside v-if="!isUtilityRoute" class="hidden min-h-0 w-[280px] shrink-0 overflow-hidden border-r border-white/5 bg-[#2b2d31] lg:flex lg:flex-col">
            <div class="sticky top-0 z-20 shrink-0 border-b border-white/5 bg-[#2b2d31] px-4 py-4 shadow-[0_1px_0_rgba(255,255,255,0.03)]">
              <p class="text-[11px] font-semibold uppercase tracking-[0.28em] text-[#949ba4]">Workspace</p>
              <div class="mt-2">
                <div>
                  <h1 class="text-base font-semibold text-white">{{ currentGuild?.name ?? 'Archive' }}</h1>
                  <p class="text-sm text-[#949ba4]">{{ currentChannels.length }} archived channels</p>
                </div>
              </div>
            </div>

            <div class="archive-scroll min-h-0 flex-1 overflow-y-auto px-2 py-4">
              <div v-if="loading" class="px-3 py-6 text-sm text-[#949ba4]">Loading archive...</div>
              <div v-else-if="error" class="mx-2 rounded-2xl border border-red-400/20 bg-red-500/10 px-3 py-4 text-sm text-red-100">
                {{ error }}
              </div>
              <template v-else>
                <div class="px-3 pb-2 text-[11px] font-semibold uppercase tracking-[0.26em] text-[#949ba4]">Text Channels</div>
                <button
                  v-for="channel in currentChannels"
                  :key="channel.id"
                  class="channel-row"
                  :class="{ 'is-active': currentChannelId === channel.id && !isUtilityRoute }"
                  @click="openChannel(channel.id)"
                >
                  <img
                    v-if="channelDisplayIconUrl(channel)"
                    :src="channelDisplayIconUrl(channel)"
                    :alt="channelDisplayName(channel)"
                    class="h-5 w-5 rounded-full object-cover"
                    loading="lazy"
                    referrerpolicy="no-referrer"
                  />
                  <span v-else class="text-lg text-[#949ba4]">{{ channel.guild_id ? '#' : '@' }}</span>
                  <span class="truncate">{{ channelDisplayName(channel) }}</span>
                </button>

                <div v-if="!currentChannels.length" class="mx-2 mt-2 rounded-2xl border border-white/5 bg-black/10 px-4 py-5 text-sm text-[#949ba4]">
                  No archived channels found for this guild yet.
                </div>
              </template>
            </div>
          </aside>

          <main class="flex min-w-0 flex-1 flex-col overflow-hidden">
            <router-view />
          </main>
        </section>
      </div>
    </div>

    <div class="drawer-side z-20 lg:hidden">
      <label for="main-drawer" class="drawer-overlay"></label>
      <aside class="flex h-screen w-[92vw] max-w-[360px] overflow-hidden bg-[#1e1f22] text-[#dbdee1]">
        <div class="archive-scroll flex w-[76px] shrink-0 flex-col items-center gap-3 overflow-y-auto border-r border-white/5 px-3 py-4">
          <button
            v-for="guild in guildItems"
            :key="guild.id"
            class="guild-rail-button"
            :class="{ 'is-active': guild.id === currentGuildId }"
            @click="openGuild(guild.id)"
          >
            <img v-if="guild.iconUrl" :src="guild.iconUrl" :alt="guild.name" class="h-full w-full rounded-[18px] object-cover" />
            <span v-else class="text-sm font-bold">{{ guild.isDMs ? 'DM' : guildBadgeLabel(guild.name) }}</span>
          </button>
        </div>

        <div class="flex min-w-0 flex-1 flex-col overflow-hidden bg-[#2b2d31]">
          <div class="shrink-0 border-b border-white/5 bg-[#2b2d31] px-4 py-4">
            <p class="truncate text-base font-semibold text-white">{{ currentGuild?.name ?? 'Archive' }}</p>
            <div class="mt-3 flex gap-2">
              <button class="rounded-xl bg-white/5 px-3 py-2 text-xs font-medium text-[#f2f3f5]" @click="openSearch">Search</button>
              <button class="rounded-xl bg-white/5 px-3 py-2 text-xs font-medium text-[#f2f3f5]" @click="openMedia">Media</button>
              <button class="rounded-xl bg-white/5 px-3 py-2 text-xs font-medium text-[#f2f3f5]" @click="openDocs">API Docs</button>
            </div>
          </div>

          <div class="archive-scroll min-h-0 flex-1 overflow-y-auto px-2 py-4">
            <button
              v-for="channel in currentChannels"
              :key="channel.id"
              class="channel-row"
               :class="{ 'is-active': currentChannelId === channel.id && !isUtilityRoute }"
               @click="openChannel(channel.id)"
             >
              <img
                v-if="channelDisplayIconUrl(channel)"
                :src="channelDisplayIconUrl(channel)"
                :alt="channelDisplayName(channel)"
                class="h-5 w-5 rounded-full object-cover"
                loading="lazy"
                referrerpolicy="no-referrer"
              />
              <span v-else class="text-lg text-[#949ba4]">{{ channel.guild_id ? '#' : '@' }}</span>
              <span class="truncate">{{ channelDisplayName(channel) }}</span>
            </button>
          </div>
        </div>
      </aside>
    </div>
  </div>
</template>
