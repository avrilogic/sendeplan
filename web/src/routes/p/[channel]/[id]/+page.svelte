<!-- One broadcast on its own page (a link, a reload, a new tab); from the
     other pages it opens in the sheet instead. -->
<script lang="ts">
	import { page } from '$app/state';
	import ProgrammeDetails from '#lib/components/ProgrammeDetails.svelte';
	import { m } from '#lib/i18n/index.svelte.js';

	const channelId = $derived(page.params.channel ?? '');
	const id = $derived(page.params.id ?? '');
	let title = $state('');
</script>

<svelte:head><title>{title || m.nav.guide} · sendeplan</title></svelte:head>

<div class="mx-auto max-w-5xl px-4 py-4 md:px-6">
	<ProgrammeDetails {channelId} {id} bind:title />
</div>
