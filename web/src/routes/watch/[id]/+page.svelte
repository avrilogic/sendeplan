<!-- Watch a channel in the browser. The player lives in the layout
     (Player.svelte) and lies over the place kept here, so it goes on small
     in the corner when we leave. The list beside it switches channels, as
     do the arrow keys. -->
<script lang="ts">
	import { page } from '$app/state';
	import * as Alert from '#lib/components/ui/alert/index.js';
	import { Kbd } from '#lib/components/ui/kbd/index.js';
	import { ScrollArea } from '#lib/components/ui/scroll-area/index.js';
	import { Progress } from '#lib/components/ui/progress/index.js';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import { channels } from '#lib/channels.svelte.js';
	import { hm, progress, span } from '#lib/format.js';
	import { m } from '#lib/i18n/index.svelte.js';
	import { openProgramme } from '#lib/sheet.js';
	import { player, slot } from '#lib/player.svelte.js';

	const id = $derived(page.params.id ?? '');
	const list = $derived(channels.list.filter((c) => c.watchable));
	const c = $derived(channels.byId[id]);
	let listEl = $state<HTMLElement>();

	// The page picks the channel, the player plays it.
	$effect(() => {
		player.channel = id;
	});

	$effect(() => {
		void id;
		listEl?.querySelector('[data-on]')?.scrollIntoView({ block: 'nearest' });
	});

	const cur = $derived(player.now[id]?.current);
</script>

<svelte:head><title>{c?.name ?? m.nav.watch} · sendeplan</title></svelte:head>

<!-- From lg on, player and list side by side fill the window below the top
     bar exactly: no scroll bar for the page, the list scrolls itself. The
     player's place is 16:9 of the width and gives way when the height is
     short (a flex item may shrink); the player fills it as far as 16:9
     allows, and its lines stay right below. -->
<div
	class="grid grid-cols-1 gap-4 p-4 md:p-6 lg:h-[calc(100dvh-var(--nav))] lg:grid-cols-[minmax(0,1fr)_20rem] lg:grid-rows-[minmax(0,1fr)]"
>
	<div class="flex min-w-0 flex-col gap-3 lg:min-h-0">
		<div class="aspect-video w-full shrink lg:min-h-0" {@attach slot}></div>
		{#if player.hint}
			<Alert.Root><Alert.Description>{player.hint}</Alert.Description></Alert.Root>
		{/if}
		<div class="flex items-start gap-3">
			<ChannelLogo channel={c} class="h-10 w-20" />
			<div class="min-w-0">
				{#if cur}
					<a
						href="/p/{id}/{cur.id}"
						onclick={(e) => cur && openProgramme(e, id, cur.id)}
						class="font-medium hover:underline"
					>
						{cur.title}
					</a>
					<div class="text-sm text-muted-foreground tabular-nums">
						{span(cur.start, cur.stop)}{cur.subtitle ? ' · ' + cur.subtitle : ''}
					</div>
				{:else}
					<div class="font-medium">{c?.name}</div>
				{/if}
			</div>
		</div>
		{#if c && !c.watchable}<p class="text-destructive">{m.watch.notWatchable}</p>{/if}
		<p class="text-xs text-muted-foreground">
			<Kbd>↑</Kbd>
			<Kbd>↓</Kbd>
			{m.watch.keys}{player.hls ? ' ' + m.watch.safari : ''}
		</p>
	</div>

	<ScrollArea class="h-[60svh] rounded-xl border lg:h-full">
		<div bind:this={listEl} class="p-1">
			<div class="px-2 py-1.5 text-xs font-medium text-muted-foreground">{m.watch.channels}</div>
			{#each list as x (x.id)}
				{@const e = player.now[x.id]?.current}
				<a
					href="/watch/{x.id}"
					data-sveltekit-replacestate
					data-on={x.id === id ? '' : undefined}
					class="flex items-center gap-2 rounded-lg p-2 hover:bg-muted {x.id === id
						? 'bg-primary/10'
						: ''}"
				>
					<ChannelLogo channel={x} />
					<div class="min-w-0 flex-1">
						<div class="truncate text-sm font-medium">{x.name}</div>
						{#if e}
							<div class="truncate text-xs text-muted-foreground">{hm(e.start)} {e.title}</div>
							<Progress value={progress(e.start, e.stop, player.clock)} class="mt-1 h-0.5" />
						{/if}
					</div>
				</a>
			{/each}
		</div>
	</ScrollArea>
</div>
