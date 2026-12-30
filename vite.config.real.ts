// 真实后端模式：复用主配置，将 /api 与 server_settings.js 代理到真实 Go 后端。
// 用法：REAL_API_TARGET=http://127.0.0.1:8080 npx vite --config vite.config.real.ts
import { defineConfig, mergeConfig } from 'vite';
import baseConfig from './vite.config';

const realTarget = process.env['REAL_API_TARGET'] || 'http://127.0.0.1:8080';
const realPort = Number(process.env['REAL_APP_PORT'] || 5174);

const DROP_PLUGIN_PREFIXES = ['vite-plugin-checker', 'vite-plugin-pwa'];

export default defineConfig(async (env) => {
    const base = typeof baseConfig === 'function' ? await baseConfig(env) : baseConfig;

    const merged = mergeConfig(base, {
        server: {
            host: '0.0.0.0',
            port: realPort,
            strictPort: true,
            proxy: {
                '/server_settings.js': { target: realTarget, changeOrigin: true },
                '/desktop/server_settings.js': { target: realTarget, changeOrigin: true },
                '/mobile/server_settings.js': { target: realTarget, changeOrigin: true },
                '/api': { target: realTarget, changeOrigin: true },
            },
        },
    });

    if (Array.isArray(merged['plugins'])) {
        merged['plugins'] = (merged['plugins'] as unknown[])
            .flat(Infinity)
            .filter((p) => {
                const name = (p && typeof p === 'object') ? (p as { name?: unknown }).name : undefined;
                return typeof name !== 'string' || !DROP_PLUGIN_PREFIXES.some((prefix) => name.startsWith(prefix));
            });
    }

    return merged;
});
