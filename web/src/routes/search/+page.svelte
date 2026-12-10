<!-- Search the upcoming broadcasts by title and subtitle (and, if asked,
     description), optionally of one genre. The query lives in the URL. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import SearchIcon from '@lucide/svelte/icons/search';
	import * as InputGroup from '#lib/components/ui/input-group/index.js';
	import * as Select from '#lib/components/ui/select/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import ProgrammeLine from '#lib/components/ProgrammeLine.svelte';
	import { guideApi, errorText } from '#lib/api.js';
	import type { GenreCount, Programme } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { m } from '#lib/i18n/index.svelte.js';
	import ProgrammeMenu from '#lib/components/ProgrammeMenu.svelte';

	let q = $state(page.url.searchParams.get('q') ?? '');
	let genre = $state(page.url.searchParams.get('g') ?? '');
	let desc = $state(page.url.searchParams.get('w') === '1');

	let hits = $state<Programme[]>([]);
	let genres = $state<GenreCount[]>([]);
	let truncated = $state(false);
	let busy = $state(false);
	let error = $state('');
	let searched = $state(false);

	let seq = 0;
	async function run(query: string, g: string, w: boolean) {
		const mine = ++seq;
		busy = true;
		try {
			const res = await guideApi.search({ query, genre: g, descriptions: w });
			if (mine !== seq) return;
			hits = res.hits;
			truncated = res.truncated;
			if (res.genres.length) genres = res.genres;
			error = '';
			searched = query.trim() !== '' || g !== '';
		} catch (e) {
			if (mine === seq) error = errorText(e);
		} finally {
			if (mine === seq) busy = false;
		}
	}

	// Search as one types, a moment after the last key; keep it in the URL.
	$effect(() => {
		const query = q;
		const g = genre;
		const w = desc;
		const t = setTimeout(() => {
			run(query, g, w);
			const p = new URLSearchParams();
			if (query.trim()) p.set('q', query.trim());
			if (g) p.set('g', g);
			if (w) p.set('w', '1');
			const url = `/search${p.size ? '?' + p : ''}`;
			if (url !== page.url.pathname + page.url.search) goto(url, { replace: true, reset: false });
		}, 250);
		return () => clearTimeout(t);
	});
</script>

<PageHeader title={m.search.title} sub={searched ? m.search.hits(hits.length) : undefined} />

<div class="flex flex-col gap-3 px-4 pb-3 sm:flex-row sm:items-center md:px-6">
	<InputGroup.Root class="sm:max-w-md">
		<InputGroup.Addon><SearchIcon /></InputGroup.Addon>
		<!-- svelte-ignore a11y_autofocus -->
		<InputGroup.Input placeholder={m.search.placeholder} bind:value={q} autofocus type="search" />
		{#if busy}<InputGroup.Addon align="inline-end"><Spinner /></InputGroup.Addon>{/if}
	</InputGroup.Root>
	<!-- "" is no value to the select: "all" stands for every genre. -->
	<Select.Root
		type="single"
		bind:value={() => genre || 'all', (v) => (genre = v === 'all' ? '' : v)}
	>
		<Select.Trigger class="w-full sm:w-56" aria-label={m.search.allGenres}>
			{genre || m.search.allGenres}
		</Select.Trigger>
		<Select.Content class="max-h-80">
			<Select.Item value="all" label={m.search.allGenres} />
			{#each genres as g (g.genre)}
				<Select.Item value={g.genre} label={g.genre}>
					{g.genre} <span class="ml-auto text-muted-foreground tabular-nums">{g.count}</span>
				</Select.Item>
			{/each}
		</Select.Content>
	</Select.Root>
	<div class="flex items-center gap-2">
		<Checkbox id="desc" bind:checked={desc} />
		<Label for="desc">{m.search.descriptions}</Label>
	</div>
</div>

<div class="px-2 pb-8 md:px-4">
	{#if error}
		<p class="px-2 text-destructive">{error}</p>
	{:else if !searched}
		<!-- Nothing asked yet: the genres to tap. -->
		<p class="px-2 pb-4 text-sm text-muted-foreground">{m.search.hint}</p>
		{#if genres.length}
			<h2 class="px-2 pb-2 font-semibold">{m.search.genres}</h2>
			<div class="flex flex-wrap gap-2 px-2">
				{#each genres as g (g.genre)}
					<button
						type="button"
						class="rounded-full border bg-card px-3 py-1 text-sm transition-colors hover:border-primary hover:bg-accent"
						onclick={() => (genre = g.genre)}
					>
						{g.genre} <span class="text-muted-foreground tabular-nums">{g.count}</span>
					</button>
				{/each}
			</div>
		{/if}
	{:else if hits.length === 0 && !busy}
		<Empty.Root><Empty.Description>{m.search.none}</Empty.Description></Empty.Root>
	{:else}
		<ProgrammeMenu
			class="divide-y"
			find={(c, id) => hits.find((x) => x.channelId === c && x.id === id)}
		>
			{#each hits as p (p.channelId + p.id + p.start?.seconds)}
				<ProgrammeLine programme={p} />
			{/each}
		</ProgrammeMenu>
		{#if truncated}<p class="px-2 pt-3 text-sm text-muted-foreground">
				{m.search.truncated(hits.length)}
			</p>{/if}
	{/if}
</div>
