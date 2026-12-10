<!-- Now: every channel with what runs (now, at 20:15 or 22:00 of a day)
     and what follows, as tiles with pictures. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { timestampFromDate } from '@bufbuild/protobuf/wkt';
	import PlayIcon from '@lucide/svelte/icons/play';
	import * as ToggleGroup from '#lib/components/ui/toggle-group/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import DayPicker from '#lib/components/DayPicker.svelte';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import RecordButton from '#lib/components/RecordButton.svelte';
	import { guideApi } from '#lib/api.js';
	import { Cached } from '#lib/cache.svelte.js';
	import { channels } from '#lib/channels.svelte.js';
	import type { NowEntry, NowResponse } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { addDays, hm, minutes, picture, progress, span, tvDay } from '#lib/format.js';
	import { Fold } from '#lib/fold.js';
	import { m } from '#lib/i18n/index.svelte.js';
	import ProgrammeMenu from '#lib/components/ProgrammeMenu.svelte';
	import { openProgramme } from '#lib/sheet.js';

	// ?t=now|2015|2200 and ?d=day offset, so the view survives a reload.
	const t = $derived(page.url.searchParams.get('t') ?? 'now');
	const d = $derived(Number(page.url.searchParams.get('d') ?? '0') || 0);

	let filter = $state('');
	let now = $state(new Date());

	const at = $derived.by(() => {
		if (t === 'now') return undefined;
		const day = addDays(tvDay(new Date()), d);
		day.setHours(t === '2200' ? 22 : 20, t === '2200' ? 0 : 15, 0, 0);
		return day;
	});

	// From the cache at once; now moves on, so its answer counts for a
	// minute (the cache's tick asks again), 20:15 and 22:00 for five.
	const res = new Cached<NowResponse>(
		() => `now:${at?.toISOString() ?? 'now'}`,
		(k) => {
			const a = k.slice(4);
			return guideApi.now({ at: a === 'now' ? undefined : timestampFromDate(new Date(a)) });
		},
		{ maxAge: () => (t === 'now' ? 55_000 : 5 * 60_000) }
	);
	const entries = $derived<NowEntry[]>(res.value?.entries ?? []);
	const loaded = $derived(!!res.value);
	const error = $derived(res.error);
	$effect(() => {
		void res.value;
		now = new Date();
		const id = setInterval(() => (now = new Date()), 30_000);
		return () => clearInterval(id);
	});

	function set(nt: string, nd: number) {
		const q = new URLSearchParams();
		if (nt !== 'now') q.set('t', nt);
		if (nt !== 'now' && nd) q.set('d', String(nd));
		goto(`/${q.size ? '?' + q : ''}`, { replace: true, reset: false });
	}

	const shown = $derived(
		entries.filter((e) => {
			if (!filter.trim()) return true;
			const c = channels.byId[e.channelId];
			const hay = Fold(`${c?.name ?? ''} ${e.current?.title ?? ''} ${e.next?.title ?? ''}`);
			return Fold(filter)
				.split(/\s+/)
				.every((w) => hay.includes(w));
		})
	);
</script>

<PageHeader title={at ? m.now.titleAt(hm(at)) : m.now.title}>
	<Input placeholder={m.common.filter} bind:value={filter} class="h-9 w-40" />
	<ToggleGroup.Root type="single" variant="outline" value={t} onValueChange={(v) => v && set(v, d)}>
		<ToggleGroup.Item value="now">{m.time.now}</ToggleGroup.Item>
		<ToggleGroup.Item value="2015">{m.time.prime}</ToggleGroup.Item>
		<ToggleGroup.Item value="2200">{m.time.late}</ToggleGroup.Item>
	</ToggleGroup.Root>
	{#if t !== 'now'}
		<DayPicker value={d} onchange={(v) => set(t, v)} />
	{/if}
</PageHeader>

<div class="px-4 pb-8 md:px-6">
	{#if error}
		<p class="text-destructive">{error}</p>
	{:else if !loaded}
		<div class="grid grid-cols-[repeat(auto-fill,minmax(15rem,1fr))] gap-3">
			{#each Array(8) as _, i (i)}<Skeleton class="aspect-[4/3] rounded-lg" />{/each}
		</div>
	{:else if entries.length === 0}
		<Empty.Root><Empty.Description>{m.now.empty}</Empty.Description></Empty.Root>
	{:else}
		<ProgrammeMenu
			class="grid grid-cols-[repeat(auto-fill,minmax(15rem,1fr))] gap-3"
			find={(c, id) => {
				const e = entries.find((x) => x.channelId === c);
				return [e?.current, e?.next].find((x) => x?.id === id);
			}}
		>
			{#each shown as e (e.channelId)}
				{@const c = channels.byId[e.channelId]}
				{@const p = e.current}
				<!-- A tile: the picture with the buttons on it, then in few small
				     lines channel, title, time and subtitle, progress, what follows. -->
				<div
					class="group relative flex flex-col overflow-hidden rounded-lg border bg-card transition-colors hover:border-primary/60"
					data-programme={p ? `${e.channelId}/${p.id}` : undefined}
				>
					<a
						href={p ? `/p/${e.channelId}/${p.id}` : `/channel/${e.channelId}`}
						onclick={(ev) => p && openProgramme(ev, e.channelId, p.id)}
						class="relative block aspect-video overflow-hidden bg-muted"
						tabindex="-1"
					>
						{#if p?.image}
							<img
								src={picture(p.image, 480)}
								alt=""
								loading="lazy"
								class="size-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
							/>
						{/if}
						<ChannelLogo channel={c} overlay class="absolute top-2 left-2 h-7 w-12" />
					</a>
					<div class="absolute top-2 right-2 flex items-center gap-1.5">
						{#if p}<RecordButton programme={p} variant="icon" />{/if}
						{#if c?.watchable && !at}
							<a
								href="/watch/{e.channelId}"
								title={m.programme.watch}
								aria-label={m.programme.watch}
								class="grid size-9 place-items-center rounded-full bg-primary text-primary-foreground shadow-md shadow-black/30 transition-transform hover:scale-110 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
							>
								<PlayIcon class="size-4 translate-x-px fill-current" />
							</a>
						{/if}
					</div>
					<div class="flex flex-1 flex-col p-2.5">
						<div class="truncate text-[11px] text-muted-foreground">{c?.name}</div>
						{#if p}
							<a
								href="/p/{e.channelId}/{p.id}"
								onclick={(ev) => openProgramme(ev, e.channelId, p.id)}
								class="line-clamp-2 text-sm leading-snug font-semibold hover:underline"
							>
								{p.title}
							</a>
							<div class="truncate pt-0.5 text-xs text-muted-foreground tabular-nums">
								{span(p.start, p.stop)}{at
									? ` · ${m.time.minutes(minutes(p.start, p.stop))}`
									: ''}{p.subtitle ? ` · ${p.subtitle}` : ''}
							</div>
							{#if !at}
								<div class="mt-1.5 h-0.5 overflow-hidden rounded-full bg-muted">
									<div
										class="h-full rounded-full bg-primary"
										style="width: {progress(p.start, p.stop, now)}%"
									></div>
								</div>
							{/if}
						{:else}
							<div class="text-sm text-muted-foreground">{m.programme.nothing}</div>
						{/if}
						{#if e.next}
							<a
								href="/p/{e.channelId}/{e.next.id}"
								onclick={(ev) => e.next && openProgramme(ev, e.channelId, e.next.id)}
								data-programme="{e.channelId}/{e.next.id}"
								class="mt-auto truncate pt-1.5 text-xs text-muted-foreground hover:text-foreground"
							>
								{m.programme.next}
								<span class="tabular-nums">{hm(e.next.start)}</span>
								{e.next.title}
							</a>
						{/if}
					</div>
				</div>
			{/each}
		</ProgrammeMenu>
	{/if}
</div>
