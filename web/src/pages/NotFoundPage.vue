<script setup lang="ts">
</script>

<template>
  <div class="flex min-h-[calc(100vh-65px)] items-center justify-center px-6 lg:min-h-screen">
    <div class="rounded-[28px] border border-white/5 bg-[#232428] px-8 py-10 text-center shadow-[0_24px_80px_rgba(0,0,0,0.25)]">
      <p class="text-xs font-semibold uppercase tracking-[0.28em] text-[#949ba4]">404</p>
      <h1 class="mt-3 text-3xl font-semibold text-white">This route is not in the archive</h1>
      <p class="mt-3 text-sm text-[#b5bac1]">Jump back into the chat layout to keep browsing archived conversations.</p>
      <router-link to="/" class="mt-6 inline-flex rounded-2xl bg-[#5865f2] px-5 py-3 text-sm font-medium text-white transition hover:bg-[#6d78f7]">
        Open Archive
      </router-link>
    </div>
  </div>
</template>
