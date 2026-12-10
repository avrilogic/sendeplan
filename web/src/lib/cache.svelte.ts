// Answers of the API kept between pages. A page shows what it had at once
// and asks again in the background: when its answer is older than maxAge,
// or when the server fetched a new guide since (guide.version, watched by
// watchGuide). No page waits on a skeleton for something it has seen.
import { untrack } from 'svelte';
import { errorText, guideApi } from '#lib/api.js';
import { channels } from '#lib/channels.svelte.js';
import { timestampDate } from '@bufbuild/protobuf/wkt';

// version: bumped when the server has a newer guide; tick: every minute,
// so answers past their maxAge are asked again while a page stays open.
export const guide = $state({ version: 0, tick: 0 });

type Entry = { value: unknown; at: number; version: number };
const entries = new Map<string, Entry>();
const LIMIT = 80;

export function peek<T>(key: string): T | undefined {
	return entries.get(key)?.value as T | undefined;
}

export function put(key: string, value: unknown) {
	entries.delete(key); // newest last, for the limit
	entries.set(key, { value, at: Date.now(), version: guide.version });
	while (entries.size > LIMIT) entries.delete(entries.keys().next().value!);
}

// outdated makes every answer stale: the open page asks again in the
// background and keeps showing the old one meanwhile. After scheduling a
// recording, say, which shows in every list.
export function outdated() {
	guide.version++;
}

// Cached is one answer for a page. key() names it (undefined: nothing to
// ask); with keep, the last answer stays on show while another key loads.
// The answer is not deeply reactive ($state.raw): a schedule has thousands
// of broadcasts, and changes come as new answers.
export class Cached<T> {
	value = $state.raw<T>();
	error = $state('');
	loading = $state(false);

	constructor(
		key: () => string | undefined,
		fetch: (key: string) => Promise<T>,
		opts: { maxAge?: () => number; keep?: boolean } = {}
	) {
		$effect(() => {
			const k = key();
			const version = guide.version;
			void guide.tick;
			if (!k) return;
			const hit = entries.get(k);
			untrack(() => {
				if (hit) {
					if (this.value !== hit.value) this.value = hit.value as T;
				} else if (!opts.keep) this.value = undefined;
				this.error = '';
			});
			const maxAge = opts.maxAge?.() ?? 5 * 60_000;
			if (hit && hit.version === version && Date.now() - hit.at < maxAge) {
				this.loading = false;
				return;
			}
			let live = true;
			this.loading = true;
			fetch(k)
				.then((v) => {
					put(k, v);
					if (live) this.value = v;
				})
				.catch((e) => {
					if (live && !hit) this.error = errorText(e);
				})
				.finally(() => {
					if (live) this.loading = false;
				});
			return () => {
				live = false;
			};
		});
	}
}

// watchGuide asks every minute, and when the tab comes back, whether the
// server fetched a new guide; then every cached answer is stale and the
// open page refreshes itself. Returns the stop function.
export function watchGuide(): () => void {
	let fetched = 0;
	async function check() {
		try {
			const r = await guideApi.listChannels({});
			const at = r.fetched ? timestampDate(r.fetched).getTime() : 0;
			channels.list = r.channels;
			channels.byId = Object.fromEntries(r.channels.map((c) => [c.id, c]));
			channels.loaded = true;
			if (fetched && at !== fetched) guide.version++;
			fetched = at;
		} catch {
			// next time
		}
		guide.tick++;
	}
	check();
	const t = setInterval(check, 60_000);
	const vis = () => document.visibilityState === 'visible' && check();
	document.addEventListener('visibilitychange', vis);
	return () => {
		clearInterval(t);
		document.removeEventListener('visibilitychange', vis);
	};
}
