/// <reference types="vitest/config" />
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

// The glasses load over a slow link (under 300 KB and 15 requests on first load), so React's API runs on Preact's
// compat layer, as Hero Goggles does: the same components and hooks at a tenth of React's size.
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      react: 'preact/compat',
      'react-dom/client': 'preact/compat/client',
      'react-dom/test-utils': 'preact/test-utils',
      'react-dom': 'preact/compat',
      'react/jsx-runtime': 'preact/jsx-runtime',
      'react/jsx-dev-runtime': 'preact/jsx-dev-runtime',
    },
  },
  // dist/.gitkeep keeps the directory for the Go embed; prebuild clears the old assets instead.
  // phone.html, the page a phone shares its location from, is its own entry so the glasses' first load is unchanged.
  build: { emptyOutDir: false, rollupOptions: { input: ['index.html', 'phone.html'] } },
  server: { proxy: { '/v1': 'http://localhost:8080' } },
  // Inline TanStack Query in tests so its React imports take the Preact aliases too.
  test: { environment: 'jsdom', server: { deps: { inline: ['@tanstack/react-query'] } } },
})
