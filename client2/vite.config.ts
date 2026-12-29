import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  base: '/client2/',
  plugins: [vue()],
  build: {
    outDir: '../api-server/client2-dist',
    emptyOutDir: true,
  },
})
