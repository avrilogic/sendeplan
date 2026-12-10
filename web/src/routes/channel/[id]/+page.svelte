<!-- One channel's TV day as a list, opened at what runs now. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { tick } from 'svelte';
	import { timestampFromDate } from '@bufbuild/protobuf/wkt';
	import PlayIcon from '@lucide/svelte/icons/play';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import DayPicker from '#lib/components/DayPicker.svelte';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import ProgrammeLine from '#lib/components/ProgrammeLine.svelte';
	import { guideApi } from '#lib/api.js';
	import { Cached } from '#lib/cache.svelte.js';
	import { channels } from '#lib/channels.svelte.js';
	import type { ChannelGuideResponse, Programme } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { addDays, airing, dayLong, tvDay } from '#lib/format.js';
	import { m } from '#lib/i18n/index.svelte.js';
	import ProgrammeMenu from '#lib/components/ProgrammeMenu.svelte';

	const id = $derived(page.params.id ?? '');
	const d = $derived(Number(page.url.searchParams.get('d') ?? '0') || 0);
	const from = $derived(addDays(tvDay(new Date()), d));
	const c = $derived(channels.byId[id]);

	let list = $state<HTMLDivElement>();
	const now = new Date();

	const res = new Cached<ChannelGuideResponse>(
		() => (id ? `chan:${id}:${from.toISOString()}` : undefined),
		(k) => {
			const [, ch, ...rest] = k.split(':');
			const start = new Date(rest.join(':'));
			return guideApi.channelGuide({
				channelId: ch,
				from: timestampFromDate(start),
				to: timestampFromDate(addDays(start, 1))
			});
		}
	);
	const progs = $derived<Programme[]>(res.value?.programmes ?? []);
	const loaded = $derived(!!res.value || !!res.error);
	const error = $derived(res.error);

	// Once per channel and day: show what runs now.
	let centred = '';
	$effect(() => {
		const k = `${id}:${from.toISOString()}`;
		if (!res.value || centred === k) return;
		centred = k;
		tick().then(() => list?.querySelector('[data-on]')?.scrollIntoView({ block: 'center' }));
	});
</script>

<PageHeader title={c?.name ?? ''} sub={dayLong(from)}>
	{#if c?.watchable}<Button href="/watch/{id}"><PlayIcon />{m.programme.watch}</Button>{/if}
	<DayPicker
		value={d}
		onchange={(v) => goto(v ? `?d=${v}` : `/channel/${id}`, { replace: true, reset: false })}
	/>
</PageHeader>

<div class="px-2 pb-8 md:px-4" bind:this={list}>
	<div class="flex items-center gap-3 px-2 pb-2"><ChannelLogo channel={c} class="h-10 w-20" /></div>
	{#if error}
		<p class="px-2 text-destructive">{error}</p>
	{:else if !loaded}
		<div class="space-y-2 px-2">
			{#each Array(8) as _, i (i)}<Skeleton class="h-14" />{/each}
		</div>
	{:else if progs.length === 0}
		<Empty.Root><Empty.Description>{m.programme.nothing}</Empty.Description></Empty.Root>
	{:else}
		<ProgrammeMenu
			class="divide-y"
			find={(c, id) => progs.find((x) => x.channelId === c && x.id === id)}
		>
			{#each progs as p (p.id + p.start?.seconds)}
				<div data-on={airing(p.start, p.stop, now) ? '' : undefined}>
					<ProgrammeLine programme={p} showDay={false} showChannel={false} {now} />
				</div>
			{/each}
		</ProgrammeMenu>
	{/if}
</div>
