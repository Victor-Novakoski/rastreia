/// <reference types="vitest/config" />
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv, type Plugin } from 'vite'
import { contentSecurityPolicy } from './csp.ts'

// A CSP entra só no build: o servidor de desenvolvimento do Vite injeta
// scripts inline para o hot reload, que ela bloquearia.
function csp(apiURL: string): Plugin {
  return {
    name: 'rastreia-csp',
    apply: 'build',
    transformIndexHtml: () => [
      {
        tag: 'meta',
        attrs: { 'http-equiv': 'Content-Security-Policy', content: contentSecurityPolicy(apiURL) },
        injectTo: 'head-prepend',
      },
    ],
  }
}

// A prévia do link exige endereços absolutos: sem VITE_SITE_URL, og:url e
// og:image ficam de fora.
function linkPreview(siteURL: string | undefined): Plugin {
  return {
    name: 'rastreia-link-preview',
    transformIndexHtml: () => {
      const site = siteURL?.replace(/\/+$/, '')
      if (!site) return []
      return [
        { tag: 'meta', attrs: { property: 'og:url', content: `${site}/` }, injectTo: 'head' },
        { tag: 'meta', attrs: { property: 'og:image', content: `${site}/og.png` }, injectTo: 'head' },
      ]
    },
  }
}

export default defineConfig(({ mode }) => {
  const env = { ...loadEnv(mode, process.cwd()), ...process.env }
  return {
    plugins: [react(), tailwindcss(), csp(env.VITE_API_URL ?? 'http://localhost:8080'), linkPreview(env.VITE_SITE_URL)],
    server: { port: 5173 },
    test: {
      environment: 'jsdom',
      setupFiles: ['./src/test/setup.ts'],
      restoreMocks: true,
    },
  }
})
