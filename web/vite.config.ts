import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// In development the Go server runs on :8484 and Vite proxies API calls to it.
export default defineConfig({
  plugins: [react()],
  server: {
    proxy: { '/api': 'http://localhost:8484' },
  },
})
