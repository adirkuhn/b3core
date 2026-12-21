import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { svelteTesting } from '@testing-library/svelte/vite';
import { defineConfig } from 'vitest/config';

// Set these when another program uses the default ports.
const api = process.env.DEV_API_URL ?? 'http://localhost:8080';
const admin = process.env.DEV_ADMIN_URL ?? 'http://localhost:8081';

export default defineConfig({
	plugins: [
		sveltekit({
			adapter: adapter({ fallback: 'index.html' }),
			csp: {
				mode: 'hash',
				directives: {
					'default-src': ['none'],
					'script-src': ['self'],
					'style-src': ['self', 'unsafe-inline'],
					'font-src': ['self'],
					'img-src': ['self', 'data:'],
					'connect-src': ['self'],
					'base-uri': ['none'],
					'form-action': ['self']
				}
			}
		}),
		svelteTesting()
	],
	// In production a reverse proxy does this.
	server: { proxy: { '/api/v1/admin': admin, '/api/v1/setup': admin, '/api': api } },
	test: {
		environment: 'jsdom',
		include: ['src/**/*.test.ts'],
		setupFiles: ['src/test-setup.ts'],
		restoreMocks: true
	}
});
