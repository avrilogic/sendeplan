<!-- /watch opens the channel watched last, or the first one. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { channels, loadChannels } from '#lib/channels.svelte.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let none = $state(false);

	$effect(() => {
		loadChannels().then(() => {
			const list = channels.list.filter((c) => c.watchable);
			let last = '';
			try {
				last = localStorage.getItem('sendeplan.lastChannel') ?? '';
			} catch {
				// fine
			}
			const pick = list.find((c) => c.id === last) ?? list[0];
			if (pick) goto(`/watch/${pick.id}`, { replace: true });
			else none = true;
		});
	});
</script>

{#if none}
	<Empty.Root><Empty.Description>{m.watch.notWatchable}</Empty.Description></Empty.Root>
{:else}
	<div class="flex justify-center p-10"><Spinner /></div>
{/if}
