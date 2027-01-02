import { configDefaults, defineConfig } from 'vitest/config';
import vue from '@vitejs/plugin-vue';
import path from 'node:path';

export default defineConfig({
    plugins: [vue()],
    resolve: {
        alias: {
            '@': path.resolve(__dirname, './src')
        }
    },
    test: {
        environment: 'node',
        exclude: [
            ...configDefaults.exclude,
            // Vite 测试级构建配置，不是 Vitest 测试文件。
            'vite.config.test.ts'
        ],
        clearMocks: true,
        restoreMocks: true,
        mockReset: true,
        isolate: true,
        coverage: {
            provider: 'v8',
            reporter: ['text', 'html']
        }
    }
})
