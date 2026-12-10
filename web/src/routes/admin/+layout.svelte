<!-- The admin pages are for admins; the API refuses the others anyway. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { isAdmin, session } from '#lib/session.svelte.js';

	let { children } = $props();

	$effect(() => {
		if (session.user && !isAdmin()) goto('/', { replace: true });
	});
</script>

{#if isAdmin()}{@render children()}{/if}
