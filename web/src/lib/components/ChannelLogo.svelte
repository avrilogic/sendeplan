<!-- A channel's logo. The Telekom draws them white for dark ground: in the
     light theme they are tinted black, in the dark one they stay white;
     over a picture (overlay) they sit on a translucent black plate. The
     name stands in when there is no logo or it does not load. -->
<script lang="ts">
	import { logo } from '#lib/format.js';
	import { cn } from '#lib/utils.js';

	let {
		channel,
		overlay = false,
		class: className = ''
	}: {
		channel: { name: string; logo: string } | undefined;
		overlay?: boolean;
		class?: string;
	} = $props();
	let broken = $state(false);
</script>

<span
	class={cn(
		'inline-flex h-8 w-14 shrink-0 items-center justify-center overflow-hidden',
		overlay && 'rounded-md bg-black/55 px-1.5 py-1 backdrop-blur-sm',
		className
	)}
	title={channel?.name}
>
	{#if channel?.logo && !broken}
		<img
			src={logo(channel.logo)}
			alt={channel.name}
			loading="lazy"
			class={cn(
				'max-h-full max-w-full object-contain',
				!overlay && 'opacity-80 brightness-0 dark:opacity-100 dark:brightness-100'
			)}
			onerror={() => (broken = true)}
		/>
	{:else}
		<span
			class={cn(
				'truncate text-[10px] font-medium',
				overlay ? 'text-white' : 'text-muted-foreground'
			)}
		>
			{channel?.name ?? ''}
		</span>
	{/if}
</span>
