<!-- The sheet with a broadcast's details over the page (see #lib/sheet.ts):
     from the right on wider screens, from the bottom on phones. Closing it
     goes back in history, which leaves the shallow route. -->
<script lang="ts">
	import { page } from '$app/state';
	import * as Sheet from '#lib/components/ui/sheet/index.js';
	import * as Drawer from '#lib/components/ui/drawer/index.js';
	import ProgrammeDetails from '#lib/components/ProgrammeDetails.svelte';
	import { IsMobile } from '#lib/hooks/is-mobile.svelte.js';
	import { m } from '#lib/i18n/index.svelte.js';

	const mobile = new IsMobile();
	const sel = $derived(page.state.programme);
	// What it shows stays while it slides away.
	let shown = $state<{ channelId: string; id: string }>();
	$effect(() => {
		if (sel) shown = sel;
	});
	let title = $state('');

	const close = (v: boolean) => {
		if (!v && page.state.programme) history.back();
	};
</script>

{#if mobile.current}
	<Drawer.Root bind:open={() => !!sel, close}>
		<Drawer.Content class="max-h-[92dvh]">
			<Drawer.Title class="sr-only">{title || m.nav.guide}</Drawer.Title>
			<div class="overflow-y-auto px-4 pt-2 pb-8">
				{#if shown}
					{#key shown.channelId + shown.id}
						<ProgrammeDetails channelId={shown.channelId} id={shown.id} compact bind:title />
					{/key}
				{/if}
			</div>
		</Drawer.Content>
	</Drawer.Root>
{:else}
	<Sheet.Root bind:open={() => !!sel, close}>
		<Sheet.Content
			side="right"
			class="gap-0 overflow-y-auto p-0 data-[side=right]:w-full data-[side=right]:sm:max-w-xl"
		>
			<Sheet.Title class="sr-only">{title || m.nav.guide}</Sheet.Title>
			<div class="p-6 pt-12">
				{#if shown}
					{#key shown.channelId + shown.id}
						<ProgrammeDetails channelId={shown.channelId} id={shown.id} compact bind:title />
					{/key}
				{/if}
			</div>
		</Sheet.Content>
	</Sheet.Root>
{/if}
