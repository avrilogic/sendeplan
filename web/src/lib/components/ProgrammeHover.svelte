<!-- The card that shows a broadcast while the mouse rests on it: picture,
     channel, time, title and the start of the description. One card for a
     whole area (the schedule has thousands of broadcasts): it listens on
     `area` for elements with data-programme="<channel>/<id>" and finds the
     broadcast with `find`. The description comes from the server on first
     show. Touch has no hover: a tap opens the broadcast as before.
     Fixed, not absolute: a card past the window's edge would make the page
     longer, with a scroll bar. Where it goes is chosen on showing, by the
     room above and below (the card grows when its details come, too late
     for the placement to follow); with too little room either way, as on a
     TV, it goes without the picture. -->
<script lang="ts">
	import * as Popover from '#lib/components/ui/popover/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Progress } from '#lib/components/ui/progress/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import PlayIcon from '@lucide/svelte/icons/play';
	import InfoIcon from '@lucide/svelte/icons/info';
	import { Button } from '#lib/components/ui/button/index.js';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import RecordButton from '#lib/components/RecordButton.svelte';
	import { peek, put } from '#lib/cache.svelte.js';
	import { showProgramme } from '#lib/sheet.js';
	import type { GetProgrammeResponse } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { guideApi } from '#lib/api.js';
	import { channels } from '#lib/channels.svelte.js';
	import type { Programme } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { airing, hm, minutes, picture, progress, when } from '#lib/format.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let {
		area,
		find
	}: {
		area: HTMLElement | undefined;
		find: (channelId: string, id: string) => Programme | undefined;
	} = $props();

	let open = $state(false);
	let anchor = $state<HTMLElement | null>(null);
	// Raw, not proxied: the broadcasts come from the cache as they are, and
	// a proxy would never equal them (shown.p === p below).
	let shown = $state.raw<{ channelId: string; p: Programme }>();
	let full = $state.raw<Programme>();
	let now = $state(new Date());
	let side = $state<'top' | 'bottom'>('bottom');
	let compact = $state(false);
	const TALL = 470; // the card with picture and five lines of text
	const ROOM = 18; // the gap to the cell and the window's edge

	// The full broadcasts asked for, by "<channel>/<id>"; on failure the
	// short one stands in.
	const details = new Map<string, Promise<Programme | undefined>>();
	let showTimer: ReturnType<typeof setTimeout> | undefined;
	let hideTimer: ReturnType<typeof setTimeout> | undefined;

	function show(el: HTMLElement) {
		const [channelId, id] = (el.dataset.programme ?? '').split('/');
		const p = find(channelId, id);
		if (!p) return;
		clearTimeout(hideTimer);
		const r = el.getBoundingClientRect();
		const below = innerHeight - r.bottom - ROOM;
		const above = r.top - ROOM;
		side = below >= TALL || below >= above ? 'bottom' : 'top';
		compact = Math.max(below, above) < TALL;
		anchor = el;
		shown = { channelId, p };
		now = new Date();
		open = true;
		const key = `${channelId}/${id}`;
		full = undefined;
		let ask = details.get(key);
		if (!ask) {
			const known = peek<GetProgrammeResponse>(`prog:${key}`);
			ask = known
				? Promise.resolve(known.programme)
				: guideApi
						.getProgramme({ channelId, id })
						.then((r) => (put(`prog:${key}`, r), r.programme))
						.catch(() => undefined);
			details.set(key, ask);
		}
		ask.then((r) => {
			if (shown?.p === p) full = r ?? p;
		});
	}

	function hideSoon() {
		clearTimeout(showTimer);
		clearTimeout(hideTimer);
		hideTimer = setTimeout(() => (open = false), 150);
	}

	$effect(() => {
		const el = area;
		if (!el) return;
		const over = (e: PointerEvent) => {
			if (e.pointerType !== 'mouse') return;
			const t = (e.target as HTMLElement).closest<HTMLElement>('[data-programme]');
			if (!t || t === anchor) {
				if (t) clearTimeout(hideTimer);
				return;
			}
			clearTimeout(showTimer);
			clearTimeout(hideTimer);
			// From one broadcast to the next the card follows quickly.
			showTimer = setTimeout(() => show(t), open ? 120 : 450);
		};
		const out = (e: PointerEvent) => {
			const to = e.relatedTarget as HTMLElement | null;
			if (to?.closest('[data-programme]') === anchor && anchor) return;
			hideSoon();
		};
		const scroll = () => {
			clearTimeout(showTimer);
			open = false;
		};
		el.addEventListener('pointerover', over);
		el.addEventListener('pointerout', out);
		el.addEventListener('scroll', scroll, { passive: true });
		el.addEventListener('contextmenu', scroll); // the menu instead
		return () => {
			el.removeEventListener('pointerover', over);
			el.removeEventListener('pointerout', out);
			el.removeEventListener('scroll', scroll);
			el.removeEventListener('contextmenu', scroll);
			clearTimeout(showTimer);
			clearTimeout(hideTimer);
		};
	});

	$effect(() => {
		if (!open) anchor = null;
	});

	const p = $derived(full ?? shown?.p);
	const c = $derived(shown ? channels.byId[shown.channelId] : undefined);
	const facts = $derived(
		p
			? [
					p.season ? m.programme.season(p.season) : '',
					p.episode ? m.programme.episode(p.episode) : '',
					[p.country.replaceAll(',', ', '), p.year || ''].filter(Boolean).join(' '),
					p.rerun ? m.programme.rerun : ''
				].filter(Boolean)
			: []
	);
</script>

<Popover.Root bind:open>
	<Popover.Content
		customAnchor={anchor}
		{side}
		align="start"
		sideOffset={6}
		collisionPadding={12}
		strategy="fixed"
		trapFocus={false}
		onOpenAutoFocus={(e) => e.preventDefault()}
		onCloseAutoFocus={(e) => e.preventDefault()}
		onpointerenter={() => clearTimeout(hideTimer)}
		onpointerleave={hideSoon}
		class="max-h-[calc(100dvh-2rem)] w-80 gap-0 overflow-hidden p-0"
	>
		{#if p && shown}
			{#if compact}
				<!-- no room for the picture -->
			{:else if p.image}
				<img
					src={picture(p.image, 640)}
					alt=""
					class="aspect-video w-full shrink-0 bg-muted object-cover"
					loading="lazy"
				/>
			{:else if !full}
				<!-- its place while the details come, so the card keeps its size -->
				<Skeleton class="aspect-video w-full shrink-0 rounded-none" />
			{/if}
			<div class="grid gap-1.5 p-3">
				<div class="flex items-center gap-2 text-xs text-muted-foreground">
					<ChannelLogo channel={c} class="h-5 w-9" />
					<span class="truncate">
						{when(p.start, now)} – {hm(p.stop)} · {m.time.minutes(minutes(p.start, p.stop))}
					</span>
				</div>
				<div class="leading-snug font-semibold">{p.title}</div>
				{#if p.subtitle}<div class="text-sm text-muted-foreground">{p.subtitle}</div>{/if}
				{#if airing(p.start, p.stop, now)}
					<Progress value={progress(p.start, p.stop, now)} class="h-1" />
				{/if}
				{#if p.genres.length || facts.length || p.live}
					<div class="flex flex-wrap gap-1 pt-0.5">
						{#if p.live}<Badge variant="destructive">{m.programme.live}</Badge>{/if}
						{#each p.genres.slice(0, 3) as g (g)}<Badge variant="secondary">{g}</Badge>{/each}
						{#each facts as f (f)}<Badge variant="outline">{f}</Badge>{/each}
					</div>
				{/if}
				{#if full?.description}
					<p class="line-clamp-5 pt-0.5 text-sm leading-relaxed">{full.description}</p>
				{:else if !full}
					<div class="grid gap-1.5 pt-1">
						<Skeleton class="h-3 w-full" />
						<Skeleton class="h-3 w-4/5" />
					</div>
				{/if}
				<div class="flex flex-wrap items-center gap-1.5 pt-1.5">
					{#if c?.watchable && airing(p.start, p.stop, now)}
						<Button size="sm" href="/watch/{shown.channelId}">
							<PlayIcon />{m.programme.watch}
						</Button>
					{/if}
					<RecordButton programme={p} />
					<Button
						size="sm"
						variant="ghost"
						onclick={() => {
							open = false;
							if (shown) showProgramme(shown.channelId, shown.p.id);
						}}
					>
						<InfoIcon />{m.programme.details}
					</Button>
				</div>
			</div>
		{/if}
	</Popover.Content>
</Popover.Root>
