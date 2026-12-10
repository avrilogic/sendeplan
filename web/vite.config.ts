import tailwindcss from '@tailwindcss/vite';
import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

// `npm run dev` proxies the API and the streams to a sendeplan running
// locally, e.g. `make dev` (127.0.0.1:8080).
const api = process.env.SENDEPLAN_API ?? 'http://127.0.0.1:8080';
const backend = { target: api, changeOrigin: false };

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				// Runes everywhere except in libraries.
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			// A single-page app: the Go binary serves index.html for every
			// path it does not know.
			adapter: adapter({ fallback: 'index.html' })
		})
	],
	server: {
		proxy: {
			'/api': backend,
			'/live': backend,
			'/hls': backend,
			'/stream': backend,
			'/guide.xml': backend,
			'/playlist.m3u': backend
		}
	}
});
