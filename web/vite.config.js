import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { writeFileSync } from 'node:fs'

export default defineConfig({
  plugins: [
    vue(),
    {
      name: 'keep-embed-dir',
      closeBundle() {
        writeFileSync('../src/iface/dist/.gitkeep', '\n')
      },
    },
  ],
  server: { proxy: { '/api': 'http://127.0.0.1:8080' } },
  build: { outDir: '../src/iface/dist', emptyOutDir: true },
})
