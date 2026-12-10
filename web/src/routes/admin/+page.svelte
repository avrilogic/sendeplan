<!-- Status: the guide, the fetches, open streams, and the feed addresses
     for players. -->
<script lang="ts">
	import { toast } from 'svelte-sonner';
	import RefreshCwIcon from '@lucide/svelte/icons/refresh-cw';
	import CopyIcon from '@lucide/svelte/icons/copy';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as InputGroup from '#lib/components/ui/input-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import { systemApi, errorText } from '#lib/api.js';
	import { loadChannels } from '#lib/channels.svelte.js';
	import { outdated } from '#lib/cache.svelte.js';
	import type { Status } from '#lib/gen/sendeplan/v1/admin_pb.js';
	import { bytes, date, dateTime } from '#lib/format.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let st = $state<Status>();
	let error = $state('');
	let wasRunning = false;

	async function load() {
		try {
			st = (await systemApi.getStatus({})).status;
			error = '';
			if (wasRunning && !st?.running) {
				loadChannels(true);
				outdated();
			}
			wasRunning = !!st?.running;
		} catch (e) {
			error = errorText(e);
		}
	}
	$effect(() => {
		load();
		const t = setInterval(load, 4000);
		return () => clearInterval(t);
	});

	async function refresh() {
		try {
			await systemApi.refreshGuide({});
			toast.success(m.status.refreshStarted);
			setTimeout(load, 500);
		} catch (e) {
			toast.error(errorText(e));
		}
	}

	const origin = location.origin;
	const feeds = $derived(
		st
			? [
					{ label: m.status.guideXml, url: `${origin}/guide.xml?key=${st.feedKey}` },
					{ label: m.status.playlistRtp, url: `${origin}/playlist.m3u?key=${st.feedKey}` },
					{
						label: m.status.playlistHttp,
						url: `${origin}/playlist.m3u?streams=http&key=${st.feedKey}`
					}
				]
			: []
	);

	async function copy(text: string) {
		try {
			await navigator.clipboard.writeText(text);
			toast.success(m.common.copied);
		} catch {
			toast.error(m.common.error);
		}
	}

	const took = (a?: Date, b?: Date) =>
		a && b ? `${((b.getTime() - a.getTime()) / 1000).toFixed(1)} s` : '';
</script>

<PageHeader title={m.status.title} sub={st ? `${m.status.version} ${st.version}` : undefined}>
	<Button onclick={refresh} disabled={!!st?.running}>
		{#if st?.running}<Spinner />{:else}<RefreshCwIcon />{/if}{m.status.refresh}
	</Button>
</PageHeader>

<div class="grid gap-4 px-4 pb-8 md:px-6">
	{#if error}<p class="text-destructive">{error}</p>{/if}
	{#if st}
		<div class="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
			<Card.Root>
				<Card.Header>
					<Card.Description>{m.status.guide}</Card.Description>
					<Card.Title class="text-2xl tabular-nums">
						{st.channels} · {st.programmes.toLocaleString()}
					</Card.Title>
				</Card.Header>
				<Card.Content class="text-sm text-muted-foreground">
					{m.status.channels} · {m.status.programmes}<br />
					{#if st.guideFrom}{m.status.guideSpan(dateTime(st.guideFrom), dateTime(st.guideTo))}{/if}
				</Card.Content>
			</Card.Root>
			<Card.Root>
				<Card.Header>
					<Card.Description>{m.status.fetch}</Card.Description>
					<Card.Title class="text-lg">
						{st.running ? m.status.running(st.running) : m.status.idle}
					</Card.Title>
				</Card.Header>
				<Card.Content class="text-sm text-muted-foreground">
					{#if st.nextRun && !st.running}{m.status.nextRun(dateTime(st.nextRun))}{/if}
				</Card.Content>
			</Card.Root>
			<Card.Root>
				<Card.Header>
					<Card.Description>{m.status.ffmpeg}</Card.Description>
					<Card.Title class="text-lg">{st.ffmpeg ? 'ok' : m.status.ffmpegMissing}</Card.Title>
				</Card.Header>
			</Card.Root>
			<Card.Root>
				<Card.Header>
					<Card.Description>{m.status.tvheadend}</Card.Description>
					<Card.Title class="text-lg break-words">
						{st.tvheadend || m.status.tvheadendOff}
					</Card.Title>
				</Card.Header>
			</Card.Root>
		</div>

		<Card.Root>
			<Card.Header>
				<Card.Title>{m.status.feeds}</Card.Title>
				<Card.Description>{m.status.feedsHint}</Card.Description>
			</Card.Header>
			<Card.Content class="grid gap-3">
				{#each feeds as f (f.label)}
					<div class="grid gap-1">
						<div class="text-sm font-medium">{f.label}</div>
						<InputGroup.Root>
							<InputGroup.Input readonly value={f.url} class="font-mono text-xs" />
							<InputGroup.Addon align="inline-end">
								<InputGroup.Button
									size="icon-xs"
									aria-label={m.common.copy}
									onclick={() => copy(f.url)}
								>
									<CopyIcon />
								</InputGroup.Button>
							</InputGroup.Addon>
						</InputGroup.Root>
					</div>
				{/each}
			</Card.Content>
		</Card.Root>

		<Card.Root>
			<Card.Header><Card.Title>{m.status.viewers}</Card.Title></Card.Header>
			<Card.Content>
				{#if st.viewers.length === 0}
					<p class="text-sm text-muted-foreground">{m.status.noViewers}</p>
				{:else}
					<Table.Root>
						<Table.Body>
							{#each st.viewers as v, i (i)}
								<Table.Row>
									<Table.Cell class="font-medium">{v.channel}</Table.Cell>
									<Table.Cell><Badge variant="outline">{v.kind}</Badge></Table.Cell>
									<Table.Cell>{v.user}</Table.Cell>
									<Table.Cell class="tabular-nums">{dateTime(v.since)}</Table.Cell>
									<Table.Cell class="text-right tabular-nums">
										{v.bytes ? bytes(v.bytes) : ''}
									</Table.Cell>
								</Table.Row>
							{/each}
						</Table.Body>
					</Table.Root>
				{/if}
			</Card.Content>
		</Card.Root>

		<Card.Root>
			<Card.Header><Card.Title>{m.status.runs}</Card.Title></Card.Header>
			<Card.Content>
				<Table.Root>
					<Table.Header>
						<Table.Row>
							<Table.Head>{m.status.start}</Table.Head>
							<Table.Head>{m.status.trigger}</Table.Head>
							<Table.Head class="hidden md:table-cell">{m.status.took}</Table.Head>
							<Table.Head class="text-right">{m.status.channels}</Table.Head>
							<Table.Head class="hidden text-right md:table-cell">{m.status.programmes}</Table.Head>
							<Table.Head class="hidden md:table-cell">{m.status.pushed}</Table.Head>
						</Table.Row>
					</Table.Header>
					<Table.Body>
						{#each st.runs as r, i (i)}
							<Table.Row>
								<Table.Cell class="tabular-nums">
									{dateTime(r.start)}
									{#if r.error}<div class="max-w-md text-xs whitespace-normal text-destructive">
											{r.error}
										</div>{/if}
								</Table.Cell>
								<Table.Cell>{m.status.triggers[r.trigger] ?? r.trigger}</Table.Cell>
								<Table.Cell class="hidden tabular-nums md:table-cell">
									{took(date(r.start), date(r.end))}
								</Table.Cell>
								<Table.Cell class="text-right tabular-nums">
									{r.channels}{#if r.failed}<span class="text-destructive">
											/ {r.failed} ✕
										</span>{/if}
								</Table.Cell>
								<Table.Cell class="hidden text-right tabular-nums md:table-cell">
									{r.programmes.toLocaleString()}
								</Table.Cell>
								<Table.Cell class="hidden md:table-cell">
									{r.pushed ? m.common.yes : '–'}
								</Table.Cell>
							</Table.Row>
						{/each}
					</Table.Body>
				</Table.Root>
			</Card.Content>
		</Card.Root>
	{/if}
</div>
