import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
export default defineConfig({ base: process.env.VITE_LEGACY_WEB === 'true' ? '/legacy/' : '/', plugins: [react()], server: { proxy: { '/api': { target: 'http://localhost:8080', changeOrigin: true }, '/healthz': { target: 'http://localhost:8080', changeOrigin: true } } } });