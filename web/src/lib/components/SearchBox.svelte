<!-- The search field of the top bar: suggestions while typing, one line
     per title with its next date (more dates on the broadcast's page).
     Arrow keys pick, Enter opens the pick or the full search. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import SearchIcon from '@lucide/svelte/icons/search';
	import ArrowRightIcon from '@lucide/svelte/icons/arrow-right';
	import * as InputGroup from '#lib/components/ui/input-group/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import { guideApi } from '#lib/api.js';
	import { channels } from '#lib/channels.svelte.js';
	import type { Programme } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { when } from '#lib/format.js';
	import { Fold } from '#lib/fold.js';
	import { m } from '#lib/i18n/index.svelte.js';
	import { showProgramme } from '#lib/sheet.js';

	type Suggestion = { p: Programme; more: number };

	let q = $state('');
	let items = $state<Suggestion[]>([]);
	let open = $state(false);
	let busy = $state(false);
	let active = $state(-1); // -1: none; items.length: the line "all results"

	// One line per title: titles that start with the query first, then
	// those with a word that does, then the rest; each in the order of the
	// next date.
	function group(hits: Programme[], query: string): Suggestion[] {
		const by = new Map<string, Suggestion>();
		for (const p of hits) {
			const k = p.title.toLowerCase();
			const s = by.get(k);
			if (s) s.more++;
			else by.set(k, { p, more: 0 });
		}
		const q = Fold(query);
		const rank = (t: string) => {
			const f = Fold(t);
			if (f.startsWith(q)) return 0;
			return f.split(/[^\p{L}\p{N}]+/u).some((w) => w.startsWith(q)) ? 1 : 2;
		};
		return [...by.values()]
			.map((s, i) => ({ s, i, r: rank(s.p.title) }))
			.sort((a, b) => a.r - b.r || a.i - b.i)
			.slice(0, 8)
			.map((x) => x.s);
	}

	let seq = 0;
	$effect(() => {
		const t = q.trim();
		if (t.length < 2) {
			items = [];
			busy = false;
			return;
		}
		const id = setTimeout(async () => {
			const mine = ++seq;
			busy = true;
			try {
				const r = await guideApi.search({ query: t, limit: 80 });
				if (mine !== seq) return;
				items = group(r.hits, t);
				active = -1;
			} catch {
				if (mine === seq) items = [];
			} finally {
				if (mine === seq) busy = false;
			}
		}, 180);
		return () => clearTimeout(id);
	});

	const shown = $derived(open && q.trim().length >= 2);

	function go(i: number) {
		const t = q.trim();
		const s = items[i];
		open = false;
		q = '';
		if (s) showProgramme(s.p.channelId, s.p.id);
		else goto(t ? `/search?q=${encodeURIComponent(t)}` : '/search');
	}

	function keys(e: KeyboardEvent) {
		const last = items.length; // "all results"
		if (e.key === 'ArrowDown') {
			e.preventDefault();
			open = true;
			active = active >= last ? 0 : active + 1;
		} else if (e.key === 'ArrowUp') {
			e.preventDefault();
			open = true;
			active = active <= 0 ? last : active - 1;
		} else if (e.key === 'Enter') {
			e.preventDefault();
			go(active);
		} else if (e.key === 'Escape') {
			open = false;
			active = -1;
		}
	}
</script>

<div class="relative">
	<InputGroup.Root class="h-8 w-56 xl:w-72">
		<InputGroup.Addon><SearchIcon /></InputGroup.Addon>
		<InputGroup.Input
			type="search"
			bind:value={q}
			placeholder={m.nav.searchPlaceholder}
			aria-label={m.nav.search}
			role="combobox"
			aria-expanded={shown}
			aria-controls="search-suggestions"
			aria-activedescendant={active >= 0 ? `suggestion-${active}` : undefined}
			autocomplete="off"
			oninput={() => (open = true)}
			onfocus={() => (open = true)}
			onblur={() => (open = false)}
			onkeydown={keys}
		/>
		{#if busy}<InputGroup.Addon align="inline-end"><Spinner /></InputGroup.Addon>{/if}
	</InputGroup.Root>

	{#if shown}
		<!-- mousedown would blur the field and close the list before the click -->
		<div
			id="search-suggestions"
			role="listbox"
			tabindex="-1"
			class="absolute top-full right-0 z-50 mt-1.5 w-[26rem] max-w-[calc(100vw-2rem)] overflow-hidden rounded-lg bg-popover p-1 text-popover-foreground shadow-lg ring-1 ring-foreground/10"
			onmousedown={(e) => e.preventDefault()}
		>
			{#each items as s, i (s.p.channelId + s.p.id)}
				{@const c = channels.byId[s.p.channelId]}
				<div
					id="suggestion-{i}"
					role="option"
					aria-selected={active === i}
					tabindex="-1"
					class="flex cursor-pointer items-center gap-3 rounded-md px-2 py-1.5 {active === i
						? 'bg-accent text-accent-foreground'
						: ''}"
					onmouseenter={() => (active = i)}
					onclick={() => go(i)}
					onkeydown={() => {}}
				>
					<ChannelLogo channel={c} class="h-6 w-10" />
					<div class="min-w-0 flex-1">
						<div class="truncate text-sm font-medium">{s.p.title}</div>
						<div class="truncate text-xs text-muted-foreground">
							{when(s.p.start)} · {c?.name ?? ''}{s.more ? ` · ${m.nav.moreDates(s.more)}` : ''}
						</div>
					</div>
				</div>
			{:else}
				{#if !busy}
					<div class="px-2 py-2 text-sm text-muted-foreground">{m.nav.noSuggestions}</div>
				{/if}
			{/each}
			<div
				id="suggestion-{items.length}"
				role="option"
				aria-selected={active === items.length}
				tabindex="-1"
				class="mt-1 flex cursor-pointer items-center gap-2 rounded-md px-2 py-2 text-sm text-muted-foreground {active ===
				items.length
					? 'bg-accent text-accent-foreground'
					: ''}"
				onmouseenter={() => (active = items.length)}
				onclick={() => go(-1)}
				onkeydown={() => {}}
			>
				<ArrowRightIcon class="size-4" />{m.nav.allResults(q.trim())}
			</div>
		</div>
	{/if}
</div>
