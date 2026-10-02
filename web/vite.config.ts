import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// The backend serves HTTPS with a self-signed certificate, so every proxy
// target is https/wss and `secure: false` tells the proxy not to reject it.
// Run the supervisor with -tls=false to talk to a plaintext backend instead,
// in which case these become http/ws.
const backend = { target: 'https://localhost:8080', secure: false, changeOrigin: true }

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5174,
    proxy: {
      '/api': backend,
      // Proxy only the activate API endpoints, not the /activate React route itself.
      // Refreshing on /activate must be handled by Vite (serves index.html → React Router).
      '/activate/instance': backend,
      '/activate/status':   backend,
      '/activate/login':    backend,
      '/activate/otp':      backend,
      '/ws': { target: 'wss://localhost:8080', ws: true, secure: false, changeOrigin: true },
    },
  },
})
