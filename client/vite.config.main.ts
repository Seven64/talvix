import { defineConfig } from 'vite'
import { builtinModules } from 'module'

export default defineConfig({
  publicDir: false,
  build: {
    outDir: 'dist/main',
    emptyOutDir: true,
    // preload.js muss neben main.js liegen (BrowserWindow webPreferences.preload)
    // und darf wegen sandbox: true keine weiteren Chunks laden.
    lib: {
      entry: { main: 'src/main/main.ts', preload: 'src/main/preload.ts' },
      formats: ['cjs'],
    },
    rollupOptions: {
      external: [...builtinModules, ...builtinModules.map(m => `node:${m}`), 'electron'],
      output: {
        entryFileNames: '[name].js',
      },
    },
    minify: false,
    sourcemap: true,
  },
})