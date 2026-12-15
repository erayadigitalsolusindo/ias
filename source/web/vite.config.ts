import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [tailwindcss(), sveltekit({ adapter: adapter({ fallback: 'index.html' }) })], // SPA
	server: {
		port: 5203,
		strictPort: true,
		proxy: {
			'/api': 'http://localhost:8083',
			'/healthz': 'http://localhost:8083',
			'/auth/eraya': 'http://localhost:8083'
		}
	}
});
