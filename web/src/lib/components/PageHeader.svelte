<!-- The head of a page: title on the left, controls on the right; on
     phones the controls go below. -->
<script lang="ts">
	import type { Snippet } from 'svelte';

	let { title, sub, children }: { title: string; sub?: string; children?: Snippet } = $props();
</script>

<svelte:head><title>{title} · sendeplan</title></svelte:head>

<div
	class="flex flex-col gap-3 px-4 pt-4 pb-3 sm:flex-row sm:items-center sm:justify-between md:px-6"
>
	<div class="min-w-0">
		<h1 class="truncate text-xl font-semibold tracking-tight">{title}</h1>
		{#if sub}<p class="text-sm text-muted-foreground">{sub}</p>{/if}
	</div>
	{#if children}<div class="flex flex-wrap items-center gap-2">{@render children()}</div>{/if}
</div>
