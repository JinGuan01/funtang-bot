import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'node:path';

export default defineConfig({
  plugins: [react()],
  build: {
    outDir: path.resolve(__dirname, '../public'),
    emptyOutDir: true,
    assetsInlineLimit: 8192,
  },
  server: {
    proxy: {
      '/api': 'http://127.0.0.1:8920',
    },
  },
});
