import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';

// Dev: the browser calls same-origin /api/*, Vite forwards it to the Go API.
// This avoids CORS entirely in development. Override the target with
// VITE_API_PROXY_TARGET if the API runs elsewhere.
const apiTarget = process.env.VITE_API_PROXY_TARGET ?? 'http://localhost:8080';

export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      '/api': { target: apiTarget, changeOrigin: false },
    },
  },
  test: {
    environment: 'node',
    include: ['src/**/*.test.ts'],
  },
});
