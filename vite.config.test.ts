// 测试级构建配置：轻量构建，不生成 PWA，不做压缩，不运行构建内类型检查。
// 产物输出到 dist-test/，禁止作为正式发布产物。
import { resolve } from 'path';
import { defineConfig, mergeConfig } from 'vite';
import baseConfig from './vite.config';

const DROP_PLUGIN_PREFIXES = ['vite-plugin-checker', 'vite-plugin-pwa'];

export default defineConfig(async (env) => {
    const base = typeof baseConfig === 'function' ? await baseConfig(env) : baseConfig;

    const merged = mergeConfig(base, {
        build: {
            outDir: resolve(__dirname, './dist-test'),
            emptyOutDir: true,
            minify: false,
        },
    });

    if (Array.isArray(merged.plugins)) {
        merged.plugins = (merged.plugins as unknown[])
            .flat(Infinity)
            .filter((plugin) => {
                const name = (plugin && typeof plugin === 'object')
                    ? (plugin as { name?: unknown }).name
                    : undefined;
                return typeof name !== 'string' || !DROP_PLUGIN_PREFIXES.some((prefix) => name.startsWith(prefix));
            });
    }

    return merged;
});
