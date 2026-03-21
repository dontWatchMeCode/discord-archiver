import { defineConfig } from 'orval'

export default defineConfig({
  api: {
    input: {
      target: 'http://localhost:8080/api/openapi.json',
    },
    output: {
      target: './src/shared/api/generated',
      client: 'axios',
      clean: true,
      mode: 'split',
    },
  },
})
