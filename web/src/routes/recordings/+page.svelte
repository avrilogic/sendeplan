<!-- The scheduled and running recordings in tvheadend. -->
<script lang="ts">
	import { toast } from 'svelte-sonner';
	import CircleDotIcon from '@lucide/svelte/icons/circle-dot';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import Confirm from '#lib/components/Confirm.svelte';
	import { recordingsApi, errorText } from '#lib/api.js';
	import { channels } from '#lib/channels.svelte.js';
	import { isAdmin, session } from '#lib/session.svelte.js';
	import { RecordingState, type Recording } from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { date, dayShort, span } from '#lib/format.js';
	import { m } from '#lib/i18n/index.svelte.js';
	import { openProgramme } from '#lib/sheet.js';

	let recs = $state<Recording[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let confirm = $state<Recording>();
	let confirmOpen = $state(false);

	async function load() {
		try {
			recs = (await recordingsApi.listRecordings({})).recordings;
			error = '';
		} catch (e) {
			error = errorText(e);
		}
		loaded = true;
	}
	$effect(() => {
		load();
		const t = setInterval(load, 30_000);
		return () => clearInterval(t);
	});

	async function remove(r: Recording) {
		try {
			await recordingsApi.removeRecording({ id: r.id });
			toast.success(m.common.saved);
			load();
		} catch (e) {
			toast.error(errorText(e));
		}
	}

	const running = (r: Recording) => r.state === RecordingState.RECORDING;
</script>

<PageHeader title={m.recordings.title} sub={m.recordings.finishedHint} />

<div class="px-4 pb-8 md:px-6">
	{#if !session.features?.recordings}
		<Empty.Root><Empty.Description>{m.recordings.off}</Empty.Description></Empty.Root>
	{:else if error}
		<p class="text-destructive">{error}</p>
	{:else if !loaded}
		<div class="space-y-2">
			{#each Array(4) as _, i (i)}<Skeleton class="h-14" />{/each}
		</div>
	{:else if recs.length === 0}
		<Empty.Root><Empty.Description>{m.recordings.empty}</Empty.Description></Empty.Root>
	{:else}
		<div class="divide-y rounded-xl border">
			{#each recs as r (r.id)}
				<div class="flex items-center gap-3 p-3">
					<div class="w-24 shrink-0 text-sm tabular-nums">
						<div class="text-xs text-muted-foreground">{dayShort(date(r.start)!)}</div>
						<div>{span(r.start, r.stop)}</div>
					</div>
					<ChannelLogo channel={channels.byId[r.channelId]} />
					<div class="min-w-0 flex-1">
						{#if r.programmeId}
							<a
								href="/p/{r.channelId}/{r.programmeId}"
								onclick={(e) => openProgramme(e, r.channelId, r.programmeId)}
								class="font-medium hover:underline"
							>
								{r.title}
							</a>
						{:else}
							<span class="font-medium">{r.title}</span>
						{/if}
						<div class="truncate text-sm text-muted-foreground">
							{r.subtitle || r.channelName}
						</div>
					</div>
					{#if running(r)}
						<Badge variant="destructive">
							<CircleDotIcon class="animate-pulse" />{m.recordings.running}
						</Badge>
					{:else}
						<Badge variant="secondary" class="hidden sm:inline-flex">
							{m.recordings.scheduled}
						</Badge>
					{/if}
					{#if isAdmin()}
						<Button
							variant="outline"
							size="sm"
							onclick={() => {
								confirm = r;
								confirmOpen = true;
							}}
						>
							{running(r) ? m.recordings.stop : m.recordings.remove}
						</Button>
					{/if}
				</div>
			{/each}
		</div>
	{/if}
</div>

{#if confirm}
	<Confirm
		bind:open={confirmOpen}
		text={running(confirm)
			? m.recordings.stopConfirm(confirm.title)
			: m.recordings.removeConfirm(confirm.title)}
		action={running(confirm) ? m.recordings.stop : m.recordings.remove}
		onconfirm={() => confirm && remove(confirm)}
	/>
{/if}
