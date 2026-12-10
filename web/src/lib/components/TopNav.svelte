<!-- The top bar of the guide on wider screens: the pages, a search field,
     the way to the administration and the user menu. On phones it keeps
     the menu button (the sidebar as a sheet), the name and search. -->
<script lang="ts">
	import { page } from '$app/state';
	import SearchIcon from '@lucide/svelte/icons/search';
	import SettingsIcon from '@lucide/svelte/icons/settings';
	import CircleUserIcon from '@lucide/svelte/icons/circle-user';
	import ChevronDownIcon from '@lucide/svelte/icons/chevron-down';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import UserMenuItems from '#lib/components/UserMenuItems.svelte';
	import SearchBox from '#lib/components/SearchBox.svelte';
	import { guideItems, isActive } from '#lib/nav.js';
	import { isAdmin, isGuest, session } from '#lib/session.svelte.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let { onlogout, onpassword }: { onlogout: () => void; onpassword: () => void } = $props();

	const items = $derived(guideItems(session.features));
	const onSearch = $derived(page.route.id === '/search');
</script>

<header
	class="sticky top-0 z-40 h-(--nav) border-b bg-background/90 backdrop-blur supports-[backdrop-filter]:bg-background/75"
>
	<div class="flex h-full items-center gap-2 px-3 md:gap-5 md:px-6">
		<Sidebar.Trigger class="md:hidden" aria-label={m.nav.menu} />
		<a href="/" class="flex shrink-0 items-center gap-2 font-semibold tracking-tight">
			<img src="/favicon.svg" alt="" class="size-6" />sendeplan
		</a>
		<!-- The page we are on is underlined in the accent, on the bar's edge. -->
		<nav class="hidden h-full items-stretch md:flex">
			{#each items as it (it.href)}
				<a
					href={it.href}
					class="relative flex items-center px-3 text-sm font-medium transition-colors after:absolute after:inset-x-3 after:bottom-0 after:h-0.5 after:rounded-full hover:text-foreground {isActive(
						it,
						page.route.id ?? page.url.pathname
					)
						? 'text-foreground after:bg-primary'
						: 'text-muted-foreground'}"
				>
					{it.label()}
				</a>
			{/each}
		</nav>
		<div class="ml-auto flex items-center gap-1.5">
			{#if !onSearch}
				<div role="search" class="hidden lg:block"><SearchBox /></div>
				<Button
					variant="ghost"
					size="icon"
					href="/search"
					class="lg:hidden"
					aria-label={m.nav.search}
				>
					<SearchIcon />
				</Button>
			{/if}
			{#if isAdmin()}
				<Button variant="ghost" size="sm" href="/admin" class="hidden md:inline-flex">
					<SettingsIcon /><span class="hidden lg:inline">{m.nav.admin}</span>
				</Button>
			{/if}
			{#if isGuest()}
				<Button
					size="sm"
					href="/login?next={encodeURIComponent(page.url.pathname + page.url.search)}"
					class="hidden md:inline-flex"
				>
					{m.nav.signIn}
				</Button>
			{/if}
			<div class="hidden md:block">
				<DropdownMenu.Root>
					<DropdownMenu.Trigger>
						{#snippet child({ props })}
							<Button variant="ghost" size="sm" {...props}>
								<CircleUserIcon />
								<span class="hidden max-w-32 truncate lg:inline">
									{isGuest() ? m.nav.guest : session.user?.name}
								</span>
								<ChevronDownIcon class="opacity-60" />
							</Button>
						{/snippet}
					</DropdownMenu.Trigger>
					<DropdownMenu.Content align="end" class="min-w-56">
						<UserMenuItems {onlogout} {onpassword} />
					</DropdownMenu.Content>
				</DropdownMenu.Root>
			</div>
		</div>
	</div>
</header>
