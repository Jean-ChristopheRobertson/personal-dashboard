import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, '.', 'VITE_')
  return {
    plugins: [react()],
    server: {
      host: '0.0.0.0',
      port: 5173,
      proxy: {
        '/api': {
          target: env.VITE_WEATHER_SERVICE_PROXY_TARGET || 'http://localhost:8080',
          changeOrigin: true,
        },
        '/nhl-api': {
          target: env.VITE_NHL_SERVICE_PROXY_TARGET || 'http://localhost:8081',
          changeOrigin: true,
          rewrite: (path) => path.replace(/^\/nhl-api/, ''),
        },
        '/tasks-api': {
          target: env.VITE_TASK_SERVICE_PROXY_TARGET || 'http://localhost:8082',
          changeOrigin: true,
          rewrite: (path) => path.replace(/^\/tasks-api/, ''),
        },
        '/library-api': {
          target: env.VITE_LIBRARY_SERVICE_PROXY_TARGET || 'http://localhost:8083',
          changeOrigin: true,
          rewrite: (path) => path.replace(/^\/library-api/, ''),
        },
      },
    },
  }
})

