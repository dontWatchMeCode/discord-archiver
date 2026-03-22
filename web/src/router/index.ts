import { createRouter, createWebHistory } from 'vue-router'
import type { RouteRecordRaw } from 'vue-router'

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    redirect: '/guilds/@me',
  },
  {
    path: '/guilds/:guildId',
    name: 'guild-home',
    component: () => import('@/pages/ChannelsPage.vue'),
  },
  {
    path: '/guilds/:guildId/channels/:channelId?',
    name: 'channels',
    component: () => import('@/pages/ChannelsPage.vue'),
  },
  {
    path: '/guilds/:guildId/search',
    name: 'search',
    component: () => import('@/pages/SearchPage.vue'),
  },
  {
    path: '/guilds/:guildId/media',
    name: 'media',
    component: () => import('@/pages/MediaPage.vue'),
  },
  {
    path: '/guilds/:guildId/docs',
    name: 'docs',
    component: () => import('@/pages/DocsPage.vue'),
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'not-found',
    component: () => import('@/pages/NotFoundPage.vue'),
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

export default router
