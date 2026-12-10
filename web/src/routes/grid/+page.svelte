<!-- The schedule: every channel's TV day (05:00 to 05:00) on one time
     axis. Channel column and hour line stay put while it scrolls; it opens
     at now, or at the evening on other days, or where it was left.

     Only what is in view is in the page, with a margin: some channels
     above and below, an hour and a half either side. The whole day would be
     some 2,500 broadcasts and 12,000 elements, slow to build and to paint.
     The day comes from the cache: back on the page it is there at once. -->
<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { timestampFromDate } from '@bufbuild/protobuf/wkt';
	import CircleDotIcon from '@lucide/svelte/icons/circle-dot';
	import { Button } from '#lib/components/ui/button/index.js';
	import * as ButtonGroup from '#lib/components/ui/button-group/index.js';
	import { Skeleton } from '#lib/components/ui/skeleton/index.js';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import DayPicker from '#lib/components/DayPicker.svelte';
	import ChannelLogo from '#lib/components/ChannelLogo.svelte';
	import ProgrammeHover from '#lib/components/ProgrammeHover.svelte';
	import { guideApi } from '#lib/api.js';
	import { Cached } from '#lib/cache.svelte.js';
	import { openProgramme } from '#lib/sheet.js';
	import { channels } from '#lib/channels.svelte.js';
	import {
		RecordingState,
		type GridResponse,
		type Programme
	} from '#lib/gen/sendeplan/v1/guide_pb.js';
	import { addDays, date, dayLong, hm, tvDay, dayStartHour } from '#lib/format.js';
	import { IsMobile } from '#lib/hooks/is-mobile.svelte.js';
	import { m } from '#lib/i18n/index.svelte.js';
	import ProgrammeMenu from '#lib/components/ProgrammeMenu.svelte';

	const PX = 4; // pixels per minute
	const DAY = 24 * 60;
	const ROW = 56; // h-14
	const HEAD = 32; // the hour line, h-8
	const mobile = new IsMobile();
	const CHW = $derived(mobile.current ? 64 : 148); // channel column

	const d = $derived(Number(page.url.searchParams.get('d') ?? '0') || 0);
	const from = $derived(addDays(tvDay(new Date()), d));

	const day = new Cached<GridResponse>(
		() => `grid:${from.toISOString()}`,
		(k) => {
			const start = new Date(k.slice(5));
			return guideApi.grid({
				from: timestampFromDate(start),
				to: timestampFromDate(new Date(start.getTime() + DAY * 60000))
			});
		}
	);
	const rows = $derived(day.value?.rows ?? []);
	const loaded = $derived(!!day.value);
	let now = $state(new Date());
	let scroller = $state<HTMLDivElement>();
	$effect(() => {
		const id = setInterval(() => (now = new Date()), 30_000);
		return () => clearInterval(id);
	});

	const mins = (t: Date) => (t.getTime() - from.getTime()) / 60000;
	const nowMin = $derived(mins(now));
	const today = $derived(nowMin >= 0 && nowMin < DAY);

	// minute of the TV day for a clock time (06:00 → 60)
	const at = (h: number, mm = 0) => ((h - dayStartHour + 24) % 24) * 60 + mm;

	function jump(minute: number, smooth = true) {
		scroller?.scrollTo({
			left: Math.max(0, minute * PX - 30 * PX),
			behavior: smooth ? 'smooth' : 'auto'
		});
	}

	// Open where it was left (back from another page), else at now or at
	// the evening; once per day shown.
	type Spot = { day: string; x: number; y: number };
	let back: Spot | undefined;
	export const snapshot = {
		capture: (): Spot => ({
			day: from.toISOString(),
			x: scroller?.scrollLeft ?? 0,
			y: scroller?.scrollTop ?? 0
		}),
		// After the page is in place, or before its first scroll: either way.
		restore: (s: Spot) => {
			if (scroller && scrolledFor === s.day) {
				scroller.scrollTo({ left: s.x, top: s.y });
				measure();
			} else back = s;
		}
	};
	let scrolledFor = '';
	$effect(() => {
		if (!loaded || !scroller || scrolledFor === from.toISOString()) return;
		scrolledFor = from.toISOString();
		if (back?.day === scrolledFor) scroller.scrollTo({ left: back.x, top: back.y });
		else jump(today ? nowMin - 15 : at(19, 30), false);
		back = undefined;
		measure();
	});

	// What is in view, measured once per frame at most.
	let view = $state({ top: 0, left: 0, w: 1600, h: 1200 });
	let frame = 0;
	function measure() {
		if (!scroller) return;
		view = {
			top: scroller.scrollTop,
			left: scroller.scrollLeft,
			w: scroller.clientWidth,
			h: scroller.clientHeight
		};
	}
	function onscroll() {
		if (!frame)
			frame = requestAnimationFrame(() => {
				frame = 0;
				measure();
			});
	}
	$effect(() => {
		const el = scroller;
		if (!el) return;
		const ro = new ResizeObserver(measure);
		ro.observe(el);
		return () => {
			ro.disconnect();
			cancelAnimationFrame(frame);
			frame = 0;
		};
	});

	// Rows in pairs with four either side, minutes by half hours with an
	// hour and a half either side: small steps, so that scrolling adds a
	// little at a time rather than much at once.
	const B = 2;
	const RM = 4;
	const firstRow = $derived(
		Math.max(0, Math.floor((Math.floor((view.top - HEAD) / ROW) - RM) / B) * B)
	);
	const lastRow = $derived(
		Math.min(rows.length, Math.ceil((Math.ceil((view.top + view.h - HEAD) / ROW) + RM) / B) * B)
	);
	const S = 30;
	const MM = 90;
	const firstMin = $derived(Math.max(0, Math.floor((view.left / PX - MM) / S) * S));
	const lastMin = $derived(Math.min(DAY, Math.ceil(((view.left + view.w) / PX + MM) / S) * S));

	// Each row's broadcasts with their place on the axis, once per answer.
	type Cell = { p: Programme; a: number; b: number; key: string };
	const cells = $derived(
		rows.map((r) =>
			r.programmes
				.map((p) => ({
					p,
					a: Math.max(0, mins(date(p.start)!)),
					b: Math.min(DAY, mins(date(p.stop)!)),
					key: p.id + p.start?.seconds
				}))
				.filter((c) => c.b > c.a)
		)
	);
	const shown = (row: Cell[]) => row.filter((c) => c.b > firstMin && c.a < lastMin);

	// For the card on hover: the broadcasts by "<channel>/<id>".
	const byKey = $derived(
		new Map(rows.flatMap((r) => r.programmes.map((p) => [`${r.channelId}/${p.id}`, p] as const)))
	);

	const hours = Array.from({ length: 24 }, (_, i) => i);
	const hourLabel = (i: number) => `${String((dayStartHour + i) % 24).padStart(2, '0')}:00`;
</script>

<!-- The page fills the window below the top bar: only the schedule
     scrolls, in both directions, so there is one scroll bar each way. -->
<div class="flex h-[calc(100dvh-var(--nav))] flex-col">
	<PageHeader title={m.grid.title} sub={dayLong(from)}>
		<ButtonGroup.Root>
			{#if today}<Button variant="outline" size="sm" onclick={() => jump(nowMin - 15)}>
					{m.grid.jumpNow}
				</Button>{/if}
			<Button variant="outline" size="sm" onclick={() => jump(at(6))}>{m.grid.morning}</Button>
			<Button variant="outline" size="sm" onclick={() => jump(at(12))}>{m.grid.noon}</Button>
			<Button variant="outline" size="sm" onclick={() => jump(at(18))}>{m.grid.evening}</Button>
			<Button variant="outline" size="sm" onclick={() => jump(at(20, 15))}>{m.grid.prime}</Button>
			<Button
				variant="outline"
				size="sm"
				class="hidden sm:inline-flex"
				onclick={() => jump(at(22))}
			>
				{m.grid.night}
			</Button>
		</ButtonGroup.Root>
		<DayPicker
			value={d}
			onchange={(v) => goto(v ? `/grid?d=${v}` : '/grid', { replace: true, reset: false })}
		/>
	</PageHeader>

	{#if day.error && !loaded}
		<p class="px-6 text-destructive">{day.error}</p>
	{:else if !loaded}
		<div class="space-y-2 px-6">
			{#each Array(10) as _, i (i)}<Skeleton class="h-12" />{/each}
		</div>
	{:else}
		<ProgrammeMenu class="flex min-h-0 flex-1 flex-col" find={(c, id) => byKey.get(`${c}/${id}`)}>
			<div
				bind:this={scroller}
				{onscroll}
				class="relative min-h-0 flex-1 overflow-auto overscroll-contain border-t"
			>
				<div class="relative" style="width: {CHW + DAY * PX}px">
					<!-- hour line -->
					<div class="sticky top-0 z-20 flex h-8 border-b bg-background">
						<div
							class="sticky left-0 z-30 shrink-0 border-r bg-background"
							style="width: {CHW}px"
						></div>
						<div class="relative" style="width: {DAY * PX}px">
							{#each hours as i (i)}
								<div
									class="absolute top-0 h-full border-l pl-1.5 text-xs leading-8 text-muted-foreground tabular-nums"
									style="left: {i * 60 * PX}px; width: {60 * PX}px"
								>
									{hourLabel(i)}
								</div>
							{/each}
						</div>
					</div>

					<div style="height: {firstRow * ROW}px"></div>
					{#each rows.slice(firstRow, lastRow) as row, k (row.channelId)}
						{@const c = channels.byId[row.channelId]}
						<div class="flex h-14 border-b">
							<a
								href="/channel/{row.channelId}"
								class="sticky left-0 z-10 flex shrink-0 items-center gap-2 border-r bg-background px-2 hover:bg-muted"
								style="width: {CHW}px"
								title={c?.name}
							>
								<ChannelLogo channel={c} class="h-8 w-12" />
								{#if !mobile.current}<span class="truncate text-xs text-muted-foreground">
										{c?.name}
									</span>{/if}
							</a>
							<div class="relative" style="width: {DAY * PX}px">
								{#each shown(cells[firstRow + k] ?? []) as { p, a, b, key } (key)}
									{@const on = today && a <= nowMin && nowMin < b}
									{@const past = today && b <= nowMin}
									<a
										href="/p/{row.channelId}/{p.id}"
										onclick={(e) => openProgramme(e, row.channelId, p.id)}
										class="absolute inset-y-0.5 overflow-hidden rounded-md border px-2 py-1 text-left hover:z-10 hover:border-primary hover:bg-accent
											{on ? 'border-primary/40 bg-primary/10' : 'bg-card'} {past ? 'text-muted-foreground' : ''}"
										style="left: {a * PX + 1}px; width: {Math.max(2, (b - a) * PX - 2)}px"
										data-programme="{row.channelId}/{p.id}"
									>
										<div
											class="flex items-center gap-1 text-[11px] text-muted-foreground tabular-nums"
										>
											{hm(p.start)}
											{#if p.recording !== RecordingState.UNSPECIFIED}
												<CircleDotIcon
													class="size-3 text-red-500 {p.recording === RecordingState.RECORDING
														? 'animate-pulse'
														: ''}"
												/>
											{/if}
										</div>
										<div class="truncate text-xs font-medium">{p.title}</div>
									</a>
								{/each}
							</div>
						</div>
					{/each}
					<div style="height: {(rows.length - lastRow) * ROW}px"></div>

					{#if today}
						<div
							class="pointer-events-none absolute top-8 bottom-0 z-[5] w-0.5 bg-red-500/80"
							style="left: {CHW + nowMin * PX}px"
						></div>
					{/if}
				</div>
			</div>
		</ProgrammeMenu>
	{/if}
	<ProgrammeHover area={scroller} find={(c, id) => byKey.get(`${c}/${id}`)} />
</div>
