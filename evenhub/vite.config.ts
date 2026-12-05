import { defineConfig } from 'vitest/config'
import { readBuildEnv, resolveBuild } from './scripts/env.mjs'

// Only the server's address reaches the client code. The notification path's secret stays in the widget's manifest.
export default defineConfig(({ command }) => {
  // The dev server alone may point at the mock server (npm run mock) instead of the real address.
  const devOrigin = command === 'serve' ? process.env.VITE_DEV_ORIGIN : undefined
  const origin = devOrigin || resolveBuild(readBuildEnv()).origin
  return {
    // The package is not served from the root of a host: every path the page asks for is relative.
    base: './',
    define: { __ORIGIN__: JSON.stringify(origin) },
    build: { target: 'es2022', outDir: 'dist', emptyOutDir: true },
    server: { port: 5173, host: '127.0.0.1' },
    test: { include: ['test/**/*.test.ts'] },
  }
})
