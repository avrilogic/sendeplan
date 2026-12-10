<!-- The player, with controls of our own. On the watch page it lies over the
     place the page keeps for it (absolute, so it scrolls with the page); on
     every other page it goes on small in the bottom right corner, with a
     little × to close it and a click to go back. One video element for
     both: switching never breaks the stream. Fragmented MP4 for most
     browsers, HLS for Safari, which plays no endless MP4. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import PlayIcon from '@lucide/svelte/icons/play';
	import PauseIcon from '@lucide/svelte/icons/pause';
	import Volume1Icon from '@lucide/svelte/icons/volume-1';
	import Volume2Icon from '@lucide/svelte/icons/volume-2';
	import VolumeXIcon from '@lucide/svelte/icons/volume-x';
	import MaximizeIcon from '@lucide/svelte/icons/maximize';
	import MinimizeIcon from '@lucide/svelte/icons/minimize';
	import Maximize2Icon from '@lucide/svelte/icons/maximize-2';
	import PipIcon from '@lucide/svelte/icons/picture-in-picture-2';
	import ChevronUpIcon from '@lucide/svelte/icons/chevron-up';
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import XIcon from '@lucide/svelte/icons/x';
	import RotateCcwIcon from '@lucide/svelte/icons/rotate-ccw';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import { guideApi } from '#lib/api.js';
	import { channels } from '#lib/channels.svelte.js';
	import { player } from '#lib/player.svelte.js';
	import { hm, progress } from '#lib/format.js';
	import { cn } from '#lib/utils.js';
	import { m } from '#lib/i18n/index.svelte.js';

	// This tab, for the server: a new stream of the tab ends its last one at
	// once, so zapping never fills the limit. (randomUUID needs HTTPS.)
	const fresh = () => Math.random().toString(36).slice(2) + Date.now().toString(36);
	let tab = (() => {
		try {
			let t = sessionStorage.getItem('sendeplan.tab');
			if (!t) {
				t = fresh();
				sessionStorage.setItem('sendeplan.tab', t);
			}
			return t;
		} catch {
			return fresh();
		}
	})();
	// A duplicated tab brings the same id along: two tabs would end each
	// other's streams and take them up again, back and forth. The younger
	// one asks and, when the id is taken, makes its own.
	$effect(() => {
		if (typeof BroadcastChannel === 'undefined') return;
		const bc = new BroadcastChannel('sendeplan.tab');
		bc.onmessage = (e) => {
			if (e.data?.ask === tab) bc.postMessage({ taken: tab });
			else if (e.data?.taken === tab) {
				tab = fresh();
				try {
					sessionStorage.setItem('sendeplan.tab', tab);
				} catch {
					// fine
				}
			}
		};
		bc.postMessage({ ask: tab });
		return () => bc.close();
	});
	const stop = () => navigator.sendBeacon?.(`/live/stop?c=${tab}`);
	$effect(() => {
		const hide = () => player.channel && stop();
		addEventListener('pagehide', hide);
		return () => {
			removeEventListener('pagehide', hide);
			hide(); // signed out
		};
	});

	let video = $state<HTMLVideoElement>();
	let root = $state<HTMLElement>();
	let paused = $state(true);
	let muted = $state(false);
	let volume = $state(1);
	let waiting = $state(false);
	let fullscreen = $state(false);
	let pip = $state(false);
	let idle = $state(false); // the controls are hidden
	let hold = $state(false); // the pointer rests on the controls
	let touch = false;
	let box = $state({ x: 0, y: 0, w: 0, h: 0 });
	let clock = $state(new Date());
	let restart = $state(0);
	let pausedAt = 0; // paused by the user, and when
	// A stream that played and broke off is taken up again by itself (lost);
	// one that never played gets the button to try again.
	let played = false;
	let lost = $state(false);
	let lostAt = 0;
	let attempt = 0;
	let pending = false; // a new attempt is waiting or being asked about
	let retryTimer: ReturnType<typeof setTimeout> | undefined;
	let progressAt = 0; // when the picture last moved on
	let lastTime = -1;
	let streamCh = '';

	const mode = $derived(player.mode);
	const on = $derived(!!player.channel);
	const c = $derived(channels.byId[player.channel]);
	const cur = $derived(player.now[player.channel]?.current);
	const list = $derived(channels.list.filter((x) => x.watchable));
	const shown = $derived(!idle || hold || paused);
	// It does not play (not just muted).
	const broken = $derived(!!player.hint && player.hint !== m.watch.muted);

	// Safari (iPhone, iPad, Mac) gets HLS.
	const ua = navigator.userAgent;
	const apple =
		/iPad|iPhone|iPod/.test(ua) ||
		(/Safari/.test(ua) && !/Chrome|Chromium|CriOS|Android|Edg/.test(ua)) ||
		(navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
	const hls = $derived(
		apple && !!video && video.canPlayType('application/vnd.apple.mpegurl') !== ''
	);
	$effect(() => {
		player.hls = hls;
	});
	const pipOk = !!document.pictureInPictureEnabled;

	// What runs where, for the lines on the picture and the watch page's
	// list; asked anew each minute while the player is open.
	async function loadNow() {
		try {
			const r = await guideApi.now({});
			player.now = Object.fromEntries(r.entries.map((e) => [e.channelId, e]));
			player.clock = new Date();
		} catch {
			// the lines just stay empty
		}
	}
	$effect(() => {
		if (!on) return;
		loadNow();
		const t = setInterval(loadNow, 60_000);
		const u = setInterval(() => (clock = new Date()), 15_000);
		return () => {
			clearInterval(t);
			clearInterval(u);
		};
	});

	// Volume and mute as left last time.
	$effect(() => {
		const v = video;
		if (!v) return;
		try {
			const vol = Number(localStorage.getItem('sendeplan.volume') ?? '1');
			if (vol >= 0 && vol <= 1) v.volume = vol;
			v.muted = localStorage.getItem('sendeplan.muted') === '1';
		} catch {
			// fine
		}
		// The buttons show it at once (volumechange may not come before
		// the stream starts).
		muted = v.muted;
		volume = v.volume;
	});
	function keep() {
		try {
			localStorage.setItem('sendeplan.volume', String(video?.volume ?? 1));
			localStorage.setItem('sendeplan.muted', video?.muted ? '1' : '0');
		} catch {
			// fine
		}
	}

	// Start the stream of the channel; on closing or zapping drop it, so
	// the server stops it at once.
	$effect(() => {
		const v = video;
		const ch = player.channel;
		void restart;
		if (ch !== streamCh) {
			streamCh = ch;
			played = false;
			found();
		}
		if (!v || !ch) return;
		player.hint = '';
		pausedAt = 0;
		progressAt = Date.now();
		lastTime = -1;
		try {
			localStorage.setItem('sendeplan.lastChannel', ch);
		} catch {
			// fine
		}
		v.src = hls ? `/hls/${ch}/index.m3u8?c=${tab}` : `/live/${ch}?c=${tab}`;
		waiting = true;
		v.play().catch((e: DOMException) => {
			if (e.name !== 'NotAllowedError') return; // zapped on before it began
			v.muted = true;
			v.play().catch(() => {});
			player.hint = m.watch.muted;
		});
		return () => {
			v.pause();
			v.removeAttribute('src');
			v.load();
		};
	});

	// Why it does not play: ask the server, without starting a stream.
	async function failed() {
		const ch = player.channel;
		found();
		if (!ch || !video?.getAttribute('src')) return;
		waiting = false;
		if (!navigator.onLine) {
			player.hint = m.watch.offline;
			return;
		}
		try {
			const res = await fetch(`/live/${ch}?check=1&c=${tab}`);
			player.hint = res.status === 503 ? m.watch.busy : m.watch.failed;
		} catch {
			player.hint = m.watch.failed;
		}
	}

	// The stream broke off (an error, its end, or a picture that stands
	// still): connect anew, after 1, 2, 4 … at most 15 seconds, as soon as
	// the network is back; after two minutes give up and show the button.
	function interrupted() {
		if (!player.channel || pausedAt || broken) return;
		if (!played) {
			failed();
			return;
		}
		if (!lost) {
			lost = true;
			lostAt = Date.now();
			attempt = 0;
		}
		schedule();
	}
	function schedule() {
		clearTimeout(retryTimer);
		if (Date.now() - lostAt > 120_000) {
			failed();
			return;
		}
		pending = true; // offline: the check fails, 'online' cuts the wait short
		retryTimer = setTimeout(reconnect, Math.min(15_000, 1000 * 2 ** attempt++));
	}
	async function reconnect() {
		const ch = player.channel;
		if (!lost || !ch || pausedAt) return found();
		try {
			const res = await fetch(`/live/${ch}?check=1&c=${tab}`);
			if (player.channel !== ch || !lost) return;
			if (res.status !== 204) {
				// signed out, busy, no ffmpeg: no use trying on
				failed();
				return;
			}
		} catch {
			schedule(); // still no connection
			return;
		}
		pending = false;
		restart++;
	}
	// At once, without waiting: back online, back in view, or a click.
	function reconnectNow() {
		clearTimeout(retryTimer);
		attempt = 0;
		pending = true;
		reconnect();
	}
	// It plays (again), or it was closed or switched.
	function found() {
		clearTimeout(retryTimer);
		pending = false;
		lost = false;
		attempt = 0;
	}

	// The watchdog: a picture that stands still while it should play.
	$effect(() => {
		const v = video;
		if (!v || !on) return;
		const t = setInterval(() => {
			const now = Date.now();
			if (v.currentTime !== lastTime) {
				lastTime = v.currentTime;
				progressAt = now;
				return;
			}
			if (pending || pausedAt || broken || document.hidden || !v.getAttribute('src')) {
				progressAt = now;
				return;
			}
			if (played && (lost || !v.paused) && now - progressAt > 10_000) interrupted();
			else if (!played && !v.paused && now - progressAt > 20_000) failed();
		}, 2000);
		return () => clearInterval(t);
	});

	// Back online or back in view: take up a broken stream at once; one the
	// system paused in the background (not the user) goes on, live.
	$effect(() => {
		if (!on) return;
		let hiddenAt = 0;
		const vis = () => {
			const v = video;
			if (!v) return;
			if (document.hidden) {
				hiddenAt = Date.now();
				return;
			}
			progressAt = Date.now();
			if (lost) reconnectNow();
			else if (played && v.paused && !pausedAt && !broken) {
				if (Date.now() - hiddenAt > 30_000) restart++;
				else {
					toLive(v);
					v.play().catch(() => {});
				}
			}
		};
		const online = () => lost && reconnectNow();
		document.addEventListener('visibilitychange', vis);
		addEventListener('online', online);
		return () => {
			document.removeEventListener('visibilitychange', vis);
			removeEventListener('online', online);
			clearTimeout(retryTimer);
		};
	});

	// A live stream that fell behind jumps back to the newest picture.
	function toLive(v: HTMLVideoElement) {
		const r = hls ? v.seekable : v.buffered;
		if (!r.length) return;
		const end = r.end(r.length - 1);
		if (end - v.currentTime > 4) v.currentTime = end - (hls ? 3 : 1);
	}
	$effect(() => {
		const v = video;
		if (!v || hls || !on) return;
		const t = setInterval(() => !v.paused && toLive(v), 3000);
		return () => clearInterval(t);
	});

	function toggle() {
		const v = video;
		if (!v) return;
		if (lost) {
			reconnectNow();
			return;
		}
		if (!v.paused) {
			v.pause();
			pausedAt = Date.now();
			return;
		}
		// Paused long, the server has let the stream go: start it anew.
		if (pausedAt && Date.now() - pausedAt > 30_000) restart++;
		else {
			toLive(v);
			v.play().catch(() => {});
		}
		pausedAt = 0;
	}

	function toggleMute() {
		if (!video) return;
		video.muted = !video.muted;
		if (!video.muted && video.volume === 0) video.volume = 0.5;
		keep();
	}
	function setVolume(x: number) {
		if (!video) return;
		video.volume = x;
		video.muted = x === 0;
		keep();
	}

	function toggleFullscreen() {
		if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
		else if (root?.requestFullscreen) root.requestFullscreen().catch(() => {});
		// iPhone: only the video itself goes full screen.
		else
			(
				video as HTMLVideoElement & { webkitEnterFullscreen?: () => void }
			)?.webkitEnterFullscreen?.();
	}
	async function togglePip() {
		try {
			if (document.pictureInPictureElement) await document.exitPictureInPicture();
			else await video?.requestPictureInPicture();
		} catch {
			// not now
		}
	}
	$effect(() => {
		const v = video;
		if (!v) return;
		const fs = () => (fullscreen = !!root && document.fullscreenElement === root);
		const enter = () => (pip = true);
		const leave = () => (pip = false);
		document.addEventListener('fullscreenchange', fs);
		v.addEventListener('enterpictureinpicture', enter);
		v.addEventListener('leavepictureinpicture', leave);
		return () => {
			document.removeEventListener('fullscreenchange', fs);
			v.removeEventListener('enterpictureinpicture', enter);
			v.removeEventListener('leavepictureinpicture', leave);
		};
	});

	function zap(step: number) {
		if (!list.length) return;
		const i = list.findIndex((x) => x.id === player.channel);
		const next = list[(i + step + list.length) % list.length];
		goto(`/watch/${next.id}`, { replace: true, reset: false });
	}
	const expand = () => goto(`/watch/${player.channel}`);
	function close() {
		if (document.pictureInPictureElement) document.exitPictureInPicture().catch(() => {});
		stop();
		player.channel = '';
	}

	// The controls show on moving the pointer and hide after a while.
	let timer: ReturnType<typeof setTimeout> | undefined;
	function wake() {
		idle = false;
		clearTimeout(timer);
		timer = setTimeout(() => (idle = true), 2500);
	}
	$effect(() => {
		void player.channel; // zapping shows what runs now
		wake();
		return () => clearTimeout(timer);
	});

	// A click plays or pauses, a double click goes full screen; a tap shows
	// or hides the controls. Small, a click goes back to the watch page.
	let clickTimer: ReturnType<typeof setTimeout> | undefined;
	function surface() {
		if (mode === 'mini') {
			if (touch && idle) wake();
			else expand();
		} else if (touch) {
			if (idle) wake();
			else idle = true;
		} else {
			clearTimeout(clickTimer);
			clickTimer = setTimeout(toggle, 220);
		}
	}
	function surfaceDouble() {
		if (mode !== 'full' || touch) return;
		clearTimeout(clickTimer);
		toggleFullscreen();
	}

	function keys(e: KeyboardEvent) {
		if (mode !== 'full' || e.defaultPrevented || e.ctrlKey || e.metaKey || e.altKey) return;
		const t = e.target as HTMLElement;
		if (t?.closest('input, textarea, select, [contenteditable], [role=dialog], [role=menu]'))
			return;
		const k = e.key.toLowerCase();
		if ((k === ' ' && t?.tagName !== 'BUTTON') || k === 'k') toggle();
		else if (k === 'm') toggleMute();
		else if (k === 'f') toggleFullscreen();
		else if (k === 'arrowup') zap(-1);
		else if (k === 'arrowdown') zap(1);
		else return;
		e.preventDefault();
		wake();
	}

	// On the watch page: the place the page keeps, in page coordinates.
	$effect(() => {
		const s = player.slot;
		if (!s) return;
		const measure = () => {
			const r = s.getBoundingClientRect();
			box = { x: r.left + scrollX, y: r.top + scrollY, w: r.width, h: r.height };
		};
		measure();
		const ro = new ResizeObserver(measure);
		ro.observe(s);
		ro.observe(document.body);
		addEventListener('resize', measure);
		return () => {
			ro.disconnect();
			removeEventListener('resize', measure);
		};
	});

	const pct = $derived(cur ? progress(cur.start, cur.stop, clock) : 0);
	const button =
		'grid size-9 shrink-0 place-items-center rounded-full text-white/90 transition hover:bg-white/15 hover:text-white focus-visible:ring-2 focus-visible:ring-white/70 focus-visible:outline-none';
	const small =
		'grid size-7 place-items-center rounded-full bg-black/55 text-white backdrop-blur-sm transition hover:bg-black/80 focus-visible:ring-2 focus-visible:ring-white/70 focus-visible:outline-none';
</script>

<svelte:window onkeydown={keys} />

<div
	bind:this={root}
	role="region"
	aria-label={c?.name ?? m.nav.watch}
	class={cn(
		'[container-type:size] flex items-start',
		mode === 'full' && 'absolute z-30',
		mode === 'mini' &&
			'fixed right-4 bottom-4 z-40 aspect-video w-56 animate-in fade-in-0 zoom-in-95 sm:w-72 lg:w-80',
		mode === 'off' && 'hidden',
		fullscreen && 'items-center justify-center bg-black',
		mode === 'full' && idle && !paused && !hold && 'cursor-none'
	)}
	style={mode === 'full' && !fullscreen
		? `left:${box.x}px;top:${box.y}px;width:${box.w}px;height:${box.h}px`
		: ''}
	onpointermove={(e) => {
		touch = e.pointerType === 'touch';
		if (!touch) wake();
	}}
	onpointerdown={(e) => (touch = e.pointerType === 'touch')}
	onpointerleave={() => mode === 'mini' && !touch && (idle = true)}
>
	<div
		class={cn(
			'relative aspect-video w-[min(100cqw,calc(100cqh*16/9))] overflow-hidden bg-black text-white',
			mode === 'full' && !fullscreen && 'rounded-xl',
			mode === 'mini' && 'rounded-lg shadow-2xl ring-1 shadow-black/50 ring-white/10'
		)}
	>
		<!-- svelte-ignore a11y_media_has_caption -->
		<video
			bind:this={video}
			class="size-full object-contain"
			playsinline
			onerror={interrupted}
			onended={interrupted}
			onplay={() => (paused = false)}
			onpause={() => (paused = true)}
			onwaiting={() => (waiting = true)}
			onplaying={() => {
				waiting = false;
				played = true;
				found();
			}}
			onvolumechange={() => {
				if (!video) return;
				muted = video.muted;
				volume = video.volume;
				if (!video.muted && player.hint === m.watch.muted) player.hint = '';
			}}
		></video>

		<button
			type="button"
			class="absolute inset-0 cursor-[inherit] focus-visible:outline-none"
			aria-label={mode === 'mini' ? m.watch.expand : paused ? m.watch.play : m.watch.pause}
			onclick={surface}
			ondblclick={surfaceDouble}
		></button>

		{#if lost}
			<!-- Taking the stream up again. -->
			<div
				class="pointer-events-none absolute inset-0 flex flex-col items-center justify-center gap-2 p-4 text-center"
			>
				<Spinner class={mode === 'mini' ? 'size-6 text-white/80' : 'size-10 text-white/80'} />
				<p class="text-xs text-white/85 drop-shadow">{m.watch.reconnecting}</p>
			</div>
		{:else if waiting && !paused && !player.hint}
			<div class="pointer-events-none absolute inset-0 grid place-items-center">
				<Spinner class={mode === 'mini' ? 'size-6 text-white/80' : 'size-10 text-white/80'} />
			</div>
		{/if}
		{#if broken}
			<!-- It does not play: why, and a button to try again. -->
			<div
				class="pointer-events-none absolute inset-0 flex flex-col items-center justify-center gap-2 p-4 text-center"
			>
				<button
					type="button"
					class="pointer-events-auto grid {mode === 'mini'
						? 'size-10'
						: 'size-14'} place-items-center rounded-full bg-white/15 backdrop-blur-sm transition hover:bg-white/25"
					title={m.watch.retry}
					aria-label={m.watch.retry}
					onclick={() => restart++}
				>
					<RotateCcwIcon class={mode === 'mini' ? 'size-4' : 'size-6'} />
				</button>
				{#if mode === 'mini' || fullscreen}
					<p class="text-xs text-white/85">{player.hint}</p>
				{/if}
			</div>
		{/if}

		{#if mode === 'mini'}
			<!-- Small: logo and title on hover, play in the middle, the × always. -->
			<div
				class="pointer-events-none absolute inset-0 bg-gradient-to-t from-black/75 via-transparent to-black/40 transition-opacity {shown
					? 'opacity-100'
					: 'opacity-0'}"
			></div>
			<ChannelLogo
				channel={c}
				overlay
				class="pointer-events-none absolute top-1.5 left-1.5 h-6 w-10 transition-opacity {shown
					? 'opacity-100'
					: 'opacity-0'}"
			/>
			<button
				type="button"
				class="{small} absolute top-1.5 right-1.5 size-6"
				title={m.watch.close}
				aria-label={m.watch.close}
				onclick={close}
			>
				<XIcon class="size-3.5" />
			</button>
			{#if !broken && !lost}
				<button
					type="button"
					class="absolute top-1/2 left-1/2 grid size-10 -translate-1/2 place-items-center rounded-full bg-primary text-primary-foreground shadow-lg shadow-black/40 transition hover:scale-110 {shown
						? 'opacity-100'
						: 'pointer-events-none opacity-0'}"
					aria-label={paused ? m.watch.play : m.watch.pause}
					onclick={toggle}
				>
					{#if paused}<PlayIcon class="size-4 translate-x-px fill-current" />{:else}<PauseIcon
							class="size-4 fill-current"
						/>{/if}
				</button>
			{/if}
			<div
				class="absolute inset-x-1.5 bottom-2 flex items-center gap-1 transition-opacity {shown
					? 'opacity-100'
					: 'pointer-events-none opacity-0'}"
			>
				<button
					type="button"
					class="{small} bg-transparent backdrop-blur-none"
					aria-label={muted ? m.watch.unmute : m.watch.mute}
					onclick={toggleMute}
				>
					{#if muted || volume === 0}<VolumeXIcon class="size-4" />{:else}<Volume2Icon
							class="size-4"
						/>{/if}
				</button>
				<div class="min-w-0 flex-1 truncate text-xs font-medium">{cur?.title ?? c?.name}</div>
				<button
					type="button"
					class="{small} bg-transparent backdrop-blur-none"
					title={m.watch.expand}
					aria-label={m.watch.expand}
					onclick={expand}
				>
					<Maximize2Icon class="size-3.5" />
				</button>
			</div>
			<div class="pointer-events-none absolute inset-x-0 bottom-0 h-0.5 bg-white/15">
				<div class="h-full bg-primary" style="width: {pct}%"></div>
			</div>
		{:else}
			<!-- Full: what runs on top, the controls below. -->
			<div
				class="pointer-events-none absolute inset-x-0 top-0 flex items-center gap-3 bg-gradient-to-b from-black/70 to-transparent p-3 pb-12 transition-opacity duration-300 {shown
					? 'opacity-100'
					: 'opacity-0'}"
			>
				<ChannelLogo channel={c} overlay class="h-8 w-14" />
				<div class="min-w-0">
					<div class="truncate text-sm font-semibold drop-shadow">{cur?.title ?? c?.name}</div>
					<div class="truncate text-xs text-white/70">
						{c?.name}{cur?.subtitle ? ` · ${cur.subtitle}` : ''}
					</div>
				</div>
			</div>

			{#if paused && !waiting && !broken && !lost}
				<button
					type="button"
					class="absolute top-1/2 left-1/2 grid size-16 -translate-1/2 place-items-center rounded-full bg-primary text-primary-foreground shadow-xl shadow-black/40 transition hover:scale-110"
					aria-label={m.watch.play}
					onclick={toggle}
				>
					<PlayIcon class="size-7 translate-x-0.5 fill-current" />
				</button>
			{/if}

			<div
				role="toolbar"
				tabindex="-1"
				class="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/80 via-black/40 to-transparent px-3 pt-12 pb-2 transition-opacity duration-300 {shown
					? 'opacity-100'
					: 'pointer-events-none opacity-0'}"
				onpointerenter={(e) => e.pointerType !== 'touch' && (hold = true)}
				onpointerleave={() => (hold = false)}
			>
				{#if cur}
					<div class="mb-1 flex items-center gap-2 px-1 text-[11px] text-white/70 tabular-nums">
						<span>{hm(cur.start)}</span>
						<div class="h-1 flex-1 overflow-hidden rounded-full bg-white/20">
							<div class="h-full rounded-full bg-primary" style="width: {pct}%"></div>
						</div>
						<span>{hm(cur.stop)}</span>
					</div>
				{/if}
				<div class="flex items-center gap-1">
					<button
						type="button"
						class="grid size-9 shrink-0 place-items-center rounded-full bg-primary text-primary-foreground transition hover:scale-105 focus-visible:ring-2 focus-visible:ring-white/70 focus-visible:outline-none"
						title={paused ? m.watch.play : m.watch.pause}
						aria-label={paused ? m.watch.play : m.watch.pause}
						onclick={toggle}
					>
						{#if paused}<PlayIcon class="size-4 translate-x-px fill-current" />{:else}<PauseIcon
								class="size-4 fill-current"
							/>{/if}
					</button>
					<div class="group/vol flex items-center">
						<button
							type="button"
							class={button}
							title={muted ? m.watch.unmute : m.watch.mute}
							aria-label={muted ? m.watch.unmute : m.watch.mute}
							onclick={toggleMute}
						>
							{#if muted || volume === 0}<VolumeXIcon
									class="size-5"
								/>{:else if volume < 0.5}<Volume1Icon class="size-5" />{:else}<Volume2Icon
									class="size-5"
								/>{/if}
						</button>
						<input
							type="range"
							min="0"
							max="1"
							step="0.02"
							value={muted ? 0 : volume}
							aria-label={m.watch.volume}
							class="sp-range w-0 opacity-0 transition-all duration-200 group-hover/vol:mr-2 group-hover/vol:w-20 group-hover/vol:opacity-100 focus-visible:mr-2 focus-visible:w-20 focus-visible:opacity-100 [@media(hover:none)]:hidden"
							style="--v: {(muted ? 0 : volume) * 100}%"
							oninput={(e) => setVolume(Number(e.currentTarget.value))}
						/>
					</div>
					<button
						type="button"
						class="ml-1 flex items-center gap-1.5 rounded-full px-2 py-1 text-xs font-semibold tracking-wider uppercase transition hover:bg-white/15"
						title={m.watch.toLive}
						onclick={() => paused && toggle()}
					>
						<span
							class="size-2 rounded-full {paused
								? 'bg-white/50'
								: 'animate-pulse bg-red-500 shadow-[0_0_6px] shadow-red-500'}"
						></span>
						{m.watch.live}
					</button>
					<div class="flex-1"></div>
					<button
						type="button"
						class={button}
						title={m.watch.prev}
						aria-label={m.watch.prev}
						onclick={() => zap(-1)}
					>
						<ChevronUpIcon class="size-5" />
					</button>
					<button
						type="button"
						class={button}
						title={m.watch.next}
						aria-label={m.watch.next}
						onclick={() => zap(1)}
					>
						<ChevronDownIcon class="size-5" />
					</button>
					{#if pipOk}
						<button
							type="button"
							class="{button} {pip ? 'text-primary' : ''}"
							title={m.watch.pip}
							aria-label={m.watch.pip}
							onclick={togglePip}
						>
							<PipIcon class="size-5" />
						</button>
					{/if}
					<button
						type="button"
						class={button}
						title={fullscreen ? m.watch.exitFullscreen : m.watch.fullscreen}
						aria-label={fullscreen ? m.watch.exitFullscreen : m.watch.fullscreen}
						onclick={toggleFullscreen}
					>
						{#if fullscreen}<MinimizeIcon class="size-5" />{:else}<MaximizeIcon
								class="size-5"
							/>{/if}
					</button>
				</div>
			</div>
		{/if}
	</div>
</div>
