<script setup lang="ts">
import { ref } from 'vue'

const drawerOpen = ref(false)
</script>

<template>
  <div class="drawer lg:drawer-open">
    <input 
      id="main-drawer" 
      type="checkbox" 
      class="drawer-toggle" 
      v-model="drawerOpen"
    />
    <div class="drawer-content flex flex-col min-h-screen bg-base-200">
      <div class="navbar bg-base-100 shadow lg:hidden">
        <div class="flex-none">
          <label for="main-drawer" class="btn btn-square btn-ghost">
            <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" class="w-6 h-6 stroke-current">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 6h16M4 12h16M4 18h16"></path>
            </svg>
          </label>
        </div>
        <div class="flex-1">
          <span class="text-xl font-bold">Discord Archiver</span>
        </div>
      </div>

      <main class="flex-1 p-4 lg:p-8">
        <div class="max-w-6xl mx-auto">
          <router-view />
        </div>
      </main>

      <footer class="footer footer-center p-4 bg-base-100 text-base-content border-t border-base-300">
        <aside>
          <p>Discord Archiver</p>
        </aside>
      </footer>
    </div>

    <div class="drawer-side">
      <label for="main-drawer" class="drawer-overlay"></label>
      <aside class="bg-base-100 w-64 min-h-screen border-r border-base-300">
        <div class="p-4 border-b border-base-300">
          <router-link to="/" class="text-xl font-bold text-base-content hover:text-primary">
            Discord Archiver
          </router-link>
        </div>
        <ul class="menu p-4">
          <li>
            <router-link to="/" active-class="active" @click="drawerOpen = false">
              <svg xmlns="http://www.w3.org/2000/svg" class="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M3 12l2-2m0 0l7-7 7 7M5 10v10a1 1 0 001 1h3m10-11l2 2m-2-2v10a1 1 0 01-1 1h-3m-6 0a1 1 0 001-1v-4a1 1 0 011-1h2a1 1 0 011 1v4a1 1 0 001 1m-6 0h6" />
              </svg>
              Home
            </router-link>
          </li>
          <li>
            <router-link to="/channels" active-class="active" @click="drawerOpen = false">
              <svg xmlns="http://www.w3.org/2000/svg" class="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 20l4-16m2 16l4-16M6 9h14M4 15h14" />
              </svg>
              Channels
            </router-link>
          </li>
          <li>
            <router-link to="/search" active-class="active" @click="drawerOpen = false">
              <svg xmlns="http://www.w3.org/2000/svg" class="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
              </svg>
              Search
            </router-link>
          </li>
        </ul>
        <div class="p-4 mt-auto border-t border-base-300">
          <a 
            href="/api/docs" 
            class="link link-hover text-sm text-base-content/70"
            target="_blank"
          >
            API Documentation
          </a>
        </div>
      </aside>
    </div>
  </div>
</template>
