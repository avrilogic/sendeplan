<!-- The context menu for broadcasts (right click, or a long press on
     touch): watch, record, details, the channel's guide. One menu for a
     whole area, like the hover card: it opens on elements with
     data-programme="<channel>/<id>" and finds the broadcast with `find`;
     elsewhere it stays off and the browser's own menu shows. -->
<script lang="ts">
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import PlayIcon from '@lucide/svelte/icons/play';
	import CircleDotIcon from '@lucide/svelte/icons/circle-dot';
	import InfoIcon from '@lucide/svelte/icons/info';
	import ListIcon from '@lucide/svelte/icons/list';
	import * as ContextMenu from '#lib/components/ui/context-menu/index.js';
	import { RecordingState, type Programme } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { channels } from '#lib/channels.svelte.js';
	import { canRecord, record } from '#lib/record.js';
	import { showProgramme } from '#lib/sheet.js';
	import { airing, when, hm } from '#lib/format.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let {
		find,
		class: className = '',
		children
	}: {
		find: (channelId: string, id: string) => Programme | undefined;
		class?: string;
		children: Snippet;
	} = $props();

	let open = $state(false);
	let off = $state(false);
	let target = $state.raw<{ channelId: string; p: Programme }>();
	let now = $state(new Date());

	// Before the menu's own handlers (capture): which broadcast, if any.
	function pick(e: Event) {
		const el = (e.target as HTMLElement).closest<HTMLElement>('[data-programme]');
		const [channelId, id] = el?.dataset.programme?.split('/') ?? [];
		const p = el ? find(channelId, id) : undefined;
		off = !p;
		if (p) {
			target = { channelId, p };
			now = new Date();
		}
	}

	const c = $derived(target ? channels.byId[target.channelId] : undefined);
	const p = $derived(target?.p);
	const marked = $derived(
		p && (p.recording === RecordingState.SCHEDULED || p.recording === RecordingState.RECORDING)
	);
</script>

<ContextMenu.Root bind:open>
	<ContextMenu.Trigger
		class={className}
		disabled={off}
		oncontextmenucapture={pick}
		onpointerdowncapture={pick}
		onclickcapture={(e) => {
			// Letting go after a long press clicks the link under it: not
			// while its menu is open.
			if (open) {
				e.preventDefault();
				e.stopPropagation();
			}
		}}
	>
		{@render children()}
	</ContextMenu.Trigger>
	<!-- Down from the finger or pointer, as menus open; pushed into the
	     window sideways, which a menu at the side is not on a phone. -->
	<ContextMenu.Content class="w-60" side="bottom" align="start" collisionPadding={8}>
		{#if target && p}
			<ContextMenu.Label class="grid gap-0.5">
				<span class="truncate text-sm font-medium text-foreground">{p.title}</span>
				<span class="truncate font-normal tabular-nums">
					{c?.name} · {when(p.start, now)} – {hm(p.stop)}
				</span>
			</ContextMenu.Label>
			<ContextMenu.Separator />
			{#if c?.watchable && airing(p.start, p.stop, now)}
				<ContextMenu.Item onSelect={() => goto(`/watch/${target!.channelId}`)}>
					<PlayIcon />{m.programme.watch}
				</ContextMenu.Item>
			{/if}
			{#if marked}
				<ContextMenu.Item disabled>
					<CircleDotIcon class="text-red-500" />{p.recording === RecordingState.RECORDING
						? m.programme.recording
						: m.programme.scheduled}
				</ContextMenu.Item>
			{:else if canRecord(p, now.getTime())}
				<ContextMenu.Item onSelect={() => record(p)}>
					<CircleDotIcon class="text-red-500" />{m.programme.record}
				</ContextMenu.Item>
			{/if}
			<ContextMenu.Item onSelect={() => showProgramme(target!.channelId, p.id)}>
				<InfoIcon />{m.programme.details}
			</ContextMenu.Item>
			<ContextMenu.Item onSelect={() => goto(`/channel/${target!.channelId}`)}>
				<ListIcon />{m.programme.channelGuide}
			</ContextMenu.Item>
		{/if}
	</ContextMenu.Content>
</ContextMenu.Root>
