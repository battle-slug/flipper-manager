import { defineConfig } from 'vitest/config'

export default defineConfig({
  build: {
    // The manager allows only files of its own, so nothing may be written into the page itself.
    assetsInlineLimit: 0,
    modulePreload: { polyfill: false },
    sourcemap: false,
  },
  test: {
    environment: 'happy-dom',
    // happy-dom loads no style sheets. Without this it complains about that in every test.
    environmentOptions: { happyDOM: { settings: { handleDisabledFileLoadingAsSuccess: true } } },
    include: ['src/**/*.test.ts'],
    // No test finds what another one has replaced.
    restoreMocks: true,
    unstubGlobals: true,
    coverage: {
      include: ['src/**/*.ts'],
      reporter: ['text'],
      thresholds: { statements: 98, branches: 98, functions: 98, lines: 98 },
    },
  },
})
