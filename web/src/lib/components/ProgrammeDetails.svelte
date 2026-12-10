<!-- One broadcast: picture, times, description, cast, the buttons to watch
     and record, and the other dates of the same title. On its own page, or
     narrow (compact) in the sheet over another page. -->
<script lang="ts">
	import PlayIcon from '@lucide/svelte/icons/play';
	import ListIcon from '@lucide/svelte/icons/list';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Progress } from '#lib/components/ui/progress/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import ProgrammeLine from '#lib/components/ProgrammeLine.svelte';
	import RecordButton from '#lib/components/RecordButton.svelte';
	import { guideApi } from '#lib/api.js';
	import { Cached } from '#lib/cache.svelte.js';
	import { channels } from '#lib/channels.svelte.js';
	import type { GetProgrammeResponse } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { airing, date, dayLong, minutes, picture, progress, span } from '#lib/format.js';
	import { m } from '#lib/i18n/index.svelte.js';
	import ProgrammeMenu from '#lib/components/ProgrammeMenu.svelte';

	let {
		channelId,
		id,
		compact = false,
		title = $bindable('')
	}: { channelId: string; id: string; compact?: boolean; title?: string } = $props();

	const res = new Cached<GetProgrammeResponse>(
		() => (channelId && id ? `prog:${channelId}/${id}` : undefined),
		(k) => {
			const [ch, pid] = k.slice(5).split('/');
			return guideApi.getProgramme({ channelId: ch, id: pid });
		}
	);

	let now = $state(new Date());
	$effect(() => {
		const t = setInterval(() => (now = new Date()), 30_000);
		return () => clearInterval(t);
	});

	const p = $derived(res.value?.programme);
	$effect(() => {
		title = p?.title ?? '';
	});
	const c = $derived(channels.byId[channelId]);
	const on = $derived(p ? airing(p.start, p.stop, now) : false);
	const ended = $derived((date(p?.stop)?.getTime() ?? Infinity) <= now.getTime());
</script>

{#if res.error && !p}
	<Empty.Root><Empty.Description>{m.programme.notFound}</Empty.Description></Empty.Root>
{:else if !p}
	<div class="grid gap-3">
		<Skeleton class="aspect-video w-full {compact ? '' : 'max-w-xl'} rounded-xl" />
		<Skeleton class="h-6 w-2/3" />
		<Skeleton class="h-4 w-1/2" />
	</div>
{:else}
	<div class="grid gap-6 {compact ? '' : 'md:grid-cols-[minmax(0,26rem)_1fr]'}">
		<div class="relative aspect-video overflow-hidden rounded-xl bg-muted">
			{#if p.image}<img src={picture(p.image, 960)} alt="" class="size-full object-cover" />{/if}
			{#if on}
				<Progress
					value={progress(p.start, p.stop, now)}
					class="absolute inset-x-0 bottom-0 h-1.5 rounded-none bg-black/30"
				/>
			{/if}
		</div>
		<div class="flex min-w-0 flex-col gap-3">
			<a
				href="/channel/{channelId}"
				class="flex items-center gap-2 text-sm text-muted-foreground hover:underline"
			>
				<ChannelLogo channel={c} />{c?.name}
			</a>
			<div>
				<h1 class="text-2xl font-semibold tracking-tight">{p.title}</h1>
				{#if p.subtitle}<p class="text-lg text-muted-foreground">{p.subtitle}</p>{/if}
			</div>
			<div class="text-sm tabular-nums">
				{dayLong(date(p.start)!)} · {span(p.start, p.stop)} · {m.time.minutes(
					minutes(p.start, p.stop)
				)}
				{#if ended}<Badge variant="outline" class="ml-1">{m.programme.ended}</Badge>{/if}
			</div>
			<div class="flex flex-wrap gap-1.5">
				{#each p.genres as g (g)}<Badge variant="secondary">{g}</Badge>{/each}
				{#if p.season}<Badge variant="outline">{m.programme.season(p.season)}</Badge>{/if}
				{#if p.episode}<Badge variant="outline">{m.programme.episode(p.episode)}</Badge>{/if}
				{#if p.country || p.year}<Badge variant="outline">
						{[p.country.replaceAll(',', ', '), p.year || ''].filter(Boolean).join(' ')}
					</Badge>{/if}
				{#if p.live}<Badge variant="destructive">{m.programme.live}</Badge>{/if}
				{#if p.rerun}<Badge variant="outline">{m.programme.rerun}</Badge>{/if}
			</div>
			<div class="flex flex-wrap items-center gap-2">
				{#if on && c?.watchable}
					<Button href="/watch/{channelId}"><PlayIcon />{m.programme.watch}</Button>
				{/if}
				<RecordButton programme={p} size="default" />
				<Button variant="ghost" href="/channel/{channelId}">
					<ListIcon />{m.programme.channelGuide}
				</Button>
			</div>
			{#if p.description}<p class="leading-relaxed whitespace-pre-line">{p.description}</p>{/if}
			<dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
				{#each [[m.programme.directors, p.directors], [m.programme.writers, p.writers], [m.programme.producers, p.producers], [m.programme.actors, p.actors]] as [label, names] (label)}
					{#if (names as string[]).length}
						<dt class="text-muted-foreground">{label}</dt>
						<dd>{(names as string[]).join(', ')}</dd>
					{/if}
				{/each}
			</dl>
		</div>
	</div>

	{#if res.value?.otherDates.length}
		<h2 class="mt-8 mb-2 text-lg font-semibold">{m.programme.otherDates}</h2>
		<ProgrammeMenu
			class="divide-y"
			find={(c, id) => res.value!.otherDates.find((x) => x.channelId === c && x.id === id)}
		>
			{#each res.value.otherDates as o (o.channelId + o.id + o.start?.seconds)}
				<ProgrammeLine programme={o} {now} />
			{/each}
		</ProgrammeMenu>
	{/if}
{/if}
