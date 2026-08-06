import { defineConfig, loadEnv, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import { resolve } from 'path'

function injectPublicSettings(backendUrl: string): Plugin {
  return {
    name: 'inject-public-settings',
    apply: 'serve',
    transformIndexHtml: {
      order: 'pre',
      async handler(html) {
        try {
          const response = await fetch(`${backendUrl}/api/v1/settings/public`, {
            signal: AbortSignal.timeout(2000)
          })
          if (response.ok) {
            const payload = await response.json()
            if (payload.code === 0 && payload.data) {
              return html.replace(
                '</head>',
                `<script>window.__APP_CONFIG__=${JSON.stringify(payload.data)};</script>\n</head>`
              )
            }
          }
        } catch (error) {
          console.warn('[vite] public settings unavailable:', (error as Error).message)
        }
        return html
      }
    }
  }
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const backendUrl = env.VITE_DEV_PROXY_TARGET || 'http://localhost:8080'
  const devPort = Number(env.VITE_DEV_PORT || 5174)

  return {
    plugins: [vue(), injectPublicSettings(backendUrl)],
    resolve: {
      alias: {
        '@': resolve(__dirname, 'src')
      }
    },
    build: {
      outDir: 'dist',
      emptyOutDir: true
    },
    server: {
      host: '0.0.0.0',
      port: devPort,
      proxy: {
        '/api': {
          target: backendUrl,
          changeOrigin: true
        },
        '/v1': {
          target: backendUrl,
          changeOrigin: true,
          ws: true
        },
        // 兼容修复前已经导入 CCS 的 Codex 配置（base_url 不含 /v1）。
        '/responses': {
          target: backendUrl,
          changeOrigin: true,
          ws: true
        },
        '/v1beta': {
          target: backendUrl,
          changeOrigin: true
        },
        '/antigravity': {
          target: backendUrl,
          changeOrigin: true
        },
        '/setup': {
          target: backendUrl,
          changeOrigin: true
        }
      }
    }
  }
})
