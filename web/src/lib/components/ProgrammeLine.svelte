<!-- One broadcast in a list: day and time, channel, title, subtitle, and
     the start of the description when there is one. It fits the space it
     gets, not the window (it is also in the narrow sheet): when narrow, the
     logo moves to the end and leaves the title the width; the genre shows
     only when wide. -->
<script lang="ts">
	import CircleDotIcon from '@lucide/svelte/icons/circle-dot';
	import { RecordingState, type Programme } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { channels } from '#lib/channels.svelte.js';
	import { airing, date, dayShort, hm } from '#lib/format.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import ChannelLogo from './ChannelLogo.svelte';
	import { m } from '#lib/i18n/index.svelte.js';
	import { openProgramme } from '#lib/sheet.js';

	let {
		programme: p,
		showDay = true,
		showChannel = true,
		now = new Date()
	}: { programme: Programme; showDay?: boolean; showChannel?: boolean; now?: Date } = $props();

	const on = $derived(airing(p.start, p.stop, now));
</script>

<div class="@container">
	<a
		href="/p/{p.channelId}/{p.id}"
		onclick={(e) => openProgramme(e, p.channelId, p.id)}
		data-programme="{p.channelId}/{p.id}"
		class="flex items-start gap-3 rounded-lg px-2 py-2.5 hover:bg-muted/60 {on
			? 'bg-primary/5'
			: ''}"
	>
		<div class="w-16 shrink-0 text-sm tabular-nums @md:w-20">
			{#if showDay}<div class="text-xs text-muted-foreground">{dayShort(date(p.start)!)}</div>{/if}
			<div class="font-medium {on ? 'text-primary' : ''}">{hm(p.start)}</div>
		</div>
		{#if showChannel}
			<ChannelLogo channel={channels.byId[p.channelId]} class="hidden @md:inline-flex" />
		{/if}
		<div class="min-w-0 flex-1">
			<div class="flex flex-wrap items-center gap-x-2 gap-y-1">
				<span class="font-medium">{p.title}</span>
				{#if p.recording === RecordingState.RECORDING}
					<CircleDotIcon class="size-4 animate-pulse text-red-500" />
				{:else if p.recording === RecordingState.SCHEDULED}
					<CircleDotIcon class="size-4 text-red-500" />
				{/if}
				{#if on}<Badge variant="secondary" class="h-5 text-[11px]">{m.time.now}</Badge>{/if}
			</div>
			{#if p.subtitle}<div class="truncate text-sm text-muted-foreground">{p.subtitle}</div>{/if}
			{#if p.description}
				<div class="mt-0.5 line-clamp-2 text-sm text-muted-foreground/80">{p.description}</div>
			{/if}
		</div>
		{#if showChannel}
			<ChannelLogo channel={channels.byId[p.channelId]} class="h-6 w-10 @md:hidden" />
		{/if}
		{#if p.genres.length}
			<div class="hidden shrink-0 text-xs text-muted-foreground @2xl:block">{p.genres[0]}</div>
		{/if}
	</a>
</div>
