<!-- Shows whether a broadcast is recorded and lets admins schedule it. -->
<script lang="ts">
	import CircleDotIcon from '@lucide/svelte/icons/circle-dot';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { RecordingState, type Programme } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { canRecord, record } from '#lib/record.js';
	import { m } from '#lib/i18n/index.svelte.js';

	// variant icon: a round button on a picture (the tiles of Now); it shows
	// on hover, a scheduled or running recording always.
	let {
		programme,
		size = 'sm',
		variant = 'button'
	}: { programme: Programme; size?: 'sm' | 'default'; variant?: 'button' | 'icon' } = $props();
	const round =
		'grid size-8 place-items-center rounded-full bg-black/55 text-white shadow-md shadow-black/30 backdrop-blur-sm';

	let busy = $state(false);
	// Scheduled here: shown at once, the lists learn it on their next ask.
	// By broadcast, as the hover card reuses the button for the next one.
	let scheduledHere = $state('');
	const key = $derived(`${programme.channelId}/${programme.id}`);
	const scheduled = $derived(scheduledHere === key);

	async function go() {
		busy = true;
		const k = key;
		if (await record(programme)) scheduledHere = k;
		busy = false;
	}
</script>

{#if variant === 'icon'}
	{#if programme.recording === RecordingState.RECORDING}
		<span class={round} title={m.programme.recording}>
			<CircleDotIcon class="size-4 animate-pulse text-red-500" />
		</span>
	{:else if programme.recording === RecordingState.SCHEDULED || scheduled}
		<span class={round} title={m.programme.scheduled}>
			<CircleDotIcon class="size-4 fill-red-500/40 text-red-500" />
		</span>
	{:else if canRecord(programme)}
		<button
			type="button"
			class="{round} opacity-0 transition group-hover:opacity-100 hover:scale-110 hover:bg-black/75 focus-visible:opacity-100 disabled:opacity-50 [@media(hover:none)]:opacity-100"
			title={m.programme.record}
			aria-label={m.programme.record}
			disabled={busy}
			onclick={go}
		>
			<CircleDotIcon class="size-4 text-red-500" />
		</button>
	{/if}
{:else if programme.recording === RecordingState.RECORDING}
	<Badge variant="destructive">
		<CircleDotIcon class="animate-pulse" />{m.programme.recording}
	</Badge>
{:else if programme.recording === RecordingState.SCHEDULED || scheduled}
	<Badge variant="secondary"><CircleDotIcon class="text-red-500" />{m.programme.scheduled}</Badge>
{:else if canRecord(programme)}
	<Button variant="outline" {size} disabled={busy} onclick={go}>
		<CircleDotIcon class="text-red-500" />{m.programme.record}
	</Button>
{/if}
