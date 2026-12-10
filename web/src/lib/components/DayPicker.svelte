<!-- The TV day: today, tomorrow and the days after, as a select. -->
<script lang="ts">
	import * as Select from '#lib/components/ui/select/index.js';
	import { days, dayShort } from '#lib/format.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let {
		value = $bindable(0),
		count = 14,
		onchange
	}: { value?: number; count?: number; onchange?: (v: number) => void } = $props();

	const label = (offset: number, start: Date) =>
		offset === 0 ? m.time.today : offset === 1 ? m.time.tomorrow : dayShort(start);
	const all = $derived(days(count));
	const current = $derived(all.find((d) => d.offset === value));
</script>

<Select.Root
	type="single"
	bind:value={() => String(value), (v) => ((value = Number(v)), onchange?.(Number(v)))}
>
	<Select.Trigger class="w-32" aria-label={m.time.day}>
		{current ? label(current.offset, current.start) : m.time.day}
	</Select.Trigger>
	<Select.Content>
		{#each all as d (d.offset)}
			<Select.Item value={String(d.offset)} label={label(d.offset, d.start)} />
		{/each}
	</Select.Content>
</Select.Root>
