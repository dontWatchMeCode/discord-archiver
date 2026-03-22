<template>
  <section class="flex h-full min-h-0 flex-1 flex-col overflow-hidden bg-[#313338]">
    <header class="sticky top-0 z-20 shrink-0 border-b border-white/5 bg-[#313338] px-5 py-4">
      <p class="text-xs font-semibold uppercase tracking-[0.28em] text-[#949ba4]">API Docs</p>
      <div class="mt-2 flex items-center justify-between gap-4">
        <div>
          <h1 class="text-2xl font-semibold text-white">Embedded API reference</h1>
          <p class="mt-1 text-sm text-[#949ba4]">Browse the backend documentation without leaving the app.</p>
        </div>
        <a
          href="/api/openapi.yaml"
          target="_blank"
          rel="noreferrer"
          class="rounded-xl border border-white/[0.08] bg-[#232428] px-4 py-2 text-sm font-medium text-[#f2f3f5] transition hover:border-white/[0.14] hover:bg-[#2a2c31]"
        >
          Open YAML
        </a>
      </div>
    </header>

    <div class="min-h-0 flex-1">
      <iframe
        src="/docs/embed"
        title="Discord Archiver API documentation"
        class="h-full w-full border-0 bg-[#313338]"
      ></iframe>
    </div>
  </section>
</template>
