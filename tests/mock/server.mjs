// 独立 Mock 服务：为真实 ezBookkeeping App 提供 server_settings + 对账 API + 应用外壳只读接口。
// 用法：node tests/mock/server.mjs  （端口由 MOCK_PORT 环境变量控制，默认 8787）
import express from 'express';
import { createMiddleware } from '@mswjs/http-middleware';
import fs from 'node:fs';
import path from 'node:path';
import { handlers } from './handlers.mjs';

const port = Number(process.env.MOCK_PORT || 8787);
const app = express();

// 1. 记录每个请求，用于"边跑边补"枚举真实 App 需要的外壳接口
app.use((req, _res, next) => {
    console.log(`[mock] ${req.method} ${req.originalUrl}`);
    next();
});

// 2. server_settings.js：内部登录(a=1) + 数据导入(i=1) 开启，其余特性关闭
const serverSettings = 'window.EZBOOKKEEPING_SERVER_SETTINGS={a:1,i:1,m:1};';
const sendSettings = (_req, res) => res.type('application/javascript').send(serverSettings);
app.get('/server_settings.js', sendSettings);
app.get('/desktop/server_settings.js', sendSettings);
app.get('/mobile/server_settings.js', sendSettings);

// 3. msw 对账 API 处理器
app.use(createMiddleware(...handlers));

// 4. 真实 App 正式静态产物（方案 A：npm run build:release -- --confirm-release 产出 dist 后，由本服务直接伺服）
const distDir = path.resolve('dist');
if (fs.existsSync(distDir)) {
    app.use(express.static(distDir));
    app.use((req, res, next) => {
        if (req.method === 'GET' && !req.path.startsWith('/api')) {
            res.sendFile(path.join(distDir, 'desktop.html'));
        } else {
            next();
        }
    });
}

// 5. 兜底：未声明接口显式 404（对齐 S02/S05 "拒绝未声明 API"）
app.use((req, res) => {
    console.log(`[mock] UNHANDLED ${req.method} ${req.originalUrl}`);
    res.status(404).json({
        success: false,
        errorCode: 100001,
        errorMessage: 'mock: 未声明接口',
        path: req.originalUrl,
    });
});

app.listen(port, '0.0.0.0', () => {
    console.log(`[mock] listening on http://0.0.0.0:${port}`);
});
