<!-- The Telekom line-up: switch channels on and off. -->
<script lang="ts">
	import { toast } from 'svelte-sonner';
	import * as Table from '#lib/components/ui/table/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Checkbox } from '#lib/components/ui/checkbox/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import * as Empty from '#lib/components/ui/empty/index.js';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import { lineupApi, errorText } from '#lib/api.js';
	import { loadChannels } from '#lib/channels.svelte.js';
	import { outdated } from '#lib/cache.svelte.js';
	import type { LineupChannel } from '#lib/gen/sendeplan/v1/admin_pb.js';
	import { Fold } from '#lib/fold.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let all = $state<LineupChannel[]>([]);
	let loaded = $state(false);
	let error = $state('');
	let filter = $state('');
	let onlyOn = $state(false);
	let onlyFree = $state(false);

	async function load() {
		try {
			all = (await lineupApi.listLineup({})).channels;
			error = '';
		} catch (e) {
			error = errorText(e);
		}
		loaded = true;
	}
	$effect(() => {
		load();
	});

	const free = (c: LineupChannel) => c.streams.some((s) => !s.encrypted);
	const shown = $derived(
		all.filter(
			(c) =>
				(!onlyOn || c.enabled) &&
				(!onlyFree || free(c)) &&
				(!filter.trim() || Fold(`${c.number} ${c.name}`).includes(Fold(filter.trim())))
		)
	);
	const on = $derived(all.filter((c) => c.enabled).length);

	async function toggle(c: LineupChannel, enabled: boolean) {
		const was = c.enabled;
		c.enabled = enabled;
		try {
			await lineupApi.setEnabled({ ids: [c.id], enabled });
			toast.success(m.lineup.changed);
			loadChannels(true);
			outdated();
		} catch (e) {
			c.enabled = was;
			toast.error(errorText(e));
		}
	}
</script>

<PageHeader title={m.lineup.title} sub={loaded ? m.lineup.count(on, all.length) : undefined}>
	<Input placeholder={m.common.filter} bind:value={filter} class="h-9 w-44" />
	<div class="flex items-center gap-2">
		<Checkbox id="only-on" bind:checked={onlyOn} /><Label for="only-on">{m.lineup.onlyOn}</Label>
	</div>
	<div class="flex items-center gap-2">
		<Checkbox id="only-free" bind:checked={onlyFree} /><Label for="only-free">
			{m.lineup.onlyFree}
		</Label>
	</div>
</PageHeader>

<div class="px-4 pb-8 md:px-6">
	<p class="mb-3 max-w-3xl text-sm text-muted-foreground">{m.lineup.hint}</p>
	{#if error}
		<p class="text-destructive">{error}</p>
	{:else if loaded && all.length === 0}
		<Empty.Root><Empty.Description>{m.lineup.empty}</Empty.Description></Empty.Root>
	{:else}
		<Table.Root>
			<Table.Body>
				{#each shown as c (c.id)}
					<Table.Row class={c.enabled ? '' : 'opacity-60'}>
						<Table.Cell class="w-12">
							<Switch
								checked={c.enabled}
								onCheckedChange={(v) => toggle(c, v)}
								aria-label={c.enabled ? m.lineup.switchOff : m.lineup.switchOn}
							/>
						</Table.Cell>
						<Table.Cell class="w-10 text-right text-muted-foreground tabular-nums">
							{c.number || ''}
						</Table.Cell>
						<Table.Cell class="w-16"><ChannelLogo channel={c} /></Table.Cell>
						<Table.Cell>
							<div class="font-medium">{c.name}</div>
							{#if c.error}<div class="text-xs text-destructive">{c.error}</div>{/if}
							<div class="mt-1 flex flex-wrap gap-1 md:hidden">
								{#each [...c.streams].sort((a, b) => Number(b.hd) - Number(a.hd)) as s (s.url)}
									<Badge variant={s.encrypted ? 'outline' : 'secondary'} class="text-[11px]">
										{s.hd ? 'HD' : 'SD'} · {s.encrypted ? m.lineup.encrypted : m.lineup.free}
									</Badge>
								{/each}
							</div>
						</Table.Cell>
						<Table.Cell class="hidden md:table-cell">
							<div class="flex flex-wrap gap-1">
								{#each [...c.streams].sort((a, b) => Number(b.hd) - Number(a.hd)) as s (s.url)}
									<Badge variant={s.encrypted ? 'outline' : 'secondary'} title="{s.name} {s.url}">
										{s.hd ? 'HD' : 'SD'} · {s.encrypted ? m.lineup.encrypted : m.lineup.free}
									</Badge>
								{/each}
							</div>
						</Table.Cell>
						<Table.Cell class="hidden text-sm text-muted-foreground tabular-nums lg:table-cell">
							{c.programmes ? m.lineup.programmes(c.programmes) : ''}
						</Table.Cell>
						<Table.Cell class="hidden text-sm text-muted-foreground lg:table-cell">
							{c.tvheadendChannel}
						</Table.Cell>
					</Table.Row>
				{/each}
			</Table.Body>
		</Table.Root>
	{/if}
</div>
