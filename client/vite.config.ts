import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import path from 'path'
import { builtinModules } from 'module'

// https://vitejs.dev/config/
export default defineConfig(({ command }) => {
  const isElectron = command === 'build' && process.env.BUILD_TARGET === 'electron'
  
  return {
    plugins: [
      react(),
      {
        // Das Inline-Skript (React-Refresh-Preamble) gibt es nur im Dev-Server.
        name: 'csp-ohne-inline-skripte',
        apply: 'build',
        transformIndexHtml: (html: string) => html.replace("script-src 'self' 'unsafe-inline'", "script-src 'self'"),
      },
    ],
    resolve: {
      alias: {
        '@': path.resolve(__dirname, './src/renderer'),
        '@shared': path.resolve(__dirname, './src/shared'),
      },
    },
    build: {
      outDir: isElectron ? 'dist/renderer' : 'dist/web',
      emptyOutDir: true,
      rollupOptions: isElectron ? {
        external: [...builtinModules, ...builtinModules.map(m => `node:${m}`)],
      } : undefined,
    },
    server: {
      port: 5173,
      strictPort: true,
      watch: { ignored: ['**/dist/**'] }, // gebaute Apps lösen sonst Neuladen aus
    },
    base: isElectron ? './' : '/',
  }
})