// 真实 App 的 mock 模式：复用主配置，仅覆盖代理到 Mock 服务并放行 fnOS 反代主机。
// 用法：MOCK_API_TARGET=http://127.0.0.1:8787 npx vite --config vite.config.mock.ts
import { defineConfig, mergeConfig } from 'vite';
import baseConfig from './vite.config';

const mockTarget = process.env['MOCK_API_TARGET'] || 'http://127.0.0.1:8787';

const DROP_PLUGIN_PREFIXES = ['vite-plugin-checker', 'vite-plugin-pwa'];

export default defineConfig(async (env) => {
    const base = typeof baseConfig === 'function' ? await baseConfig(env) : baseConfig;

    const merged = mergeConfig(base, {
        server: {
            host: '0.0.0.0',
            port: 5173,
            strictPort: true,
            // fnOS 远程反代会改写 Host 头，放行其官方远程域名（含所有子域）
            allowedHosts: ['.fan-family.fnos.net'],
            proxy: {
                '/server_settings.js': { target: mockTarget, changeOrigin: true },
                '/desktop/server_settings.js': { target: mockTarget, changeOrigin: true },
                '/mobile/server_settings.js': { target: mockTarget, changeOrigin: true },
                '/api': { target: mockTarget, changeOrigin: true },
            },
        },
    });

    // mock/演示模式不需要 dev 时的整库类型检查（vue-tsc）和 PWA，
    // 它们会把内存吃满并拖慢启动（7.7G 机器上曾压到 swap 抖动）。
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
