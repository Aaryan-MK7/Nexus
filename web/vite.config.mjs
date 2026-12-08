import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { loopbackTarget, requireLoopbackListeners } from './proxy.mjs';

const target = loopbackTarget(process.env.NEXUS_API_TARGET ?? 'http://127.0.0.1:8090');
const proxy = Object.fromEntries(['/api', '/healthz', '/readyz', '/version'].map(path => [path, { target }]));

export default defineConfig({
  plugins: [react(), { name: 'loopback-only', configResolved: requireLoopbackListeners }],
  server: { host: '127.0.0.1', port: 5174, strictPort: true, proxy },
  preview: { host: '127.0.0.1', port: 4174, strictPort: true, proxy },
});
