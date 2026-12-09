import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  // Keep the tracked placeholder so a clean checkout can build the Go binary.
  build: { emptyOutDir: false },
})
