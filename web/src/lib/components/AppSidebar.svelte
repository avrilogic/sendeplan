<!-- The sidebar: in the administration on every screen (collapsible to
     icons), and on phones as the sheet behind the menu button. The footer
     holds the user menu. -->
<script lang="ts">
	import { page } from '$app/state';
	import ChevronsUpDownIcon from '@lucide/svelte/icons/chevrons-up-down';
	import CircleUserIcon from '@lucide/svelte/icons/circle-user';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import { useSidebar } from '#lib/components/ui/sidebar/index.js';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import UserMenuItems from '#lib/components/UserMenuItems.svelte';
	import { adminItems, guideItems, isActive, type NavItem } from '#lib/nav.js';
	import { isAdmin, isGuest, session } from '#lib/session.svelte.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let { onlogout, onpassword }: { onlogout: () => void; onpassword: () => void } = $props();

	const sidebar = useSidebar();
	const close = () => sidebar.setOpenMobile(false);
	const guide = $derived(guideItems(session.features));
</script>

{#snippet menu(items: NavItem[])}
	<Sidebar.Menu>
		{#each items as item (item.href)}
			<Sidebar.MenuItem>
				<Sidebar.MenuButton
					isActive={isActive(item, page.route.id ?? page.url.pathname)}
					tooltipContent={item.label()}
				>
					{#snippet child({ props })}
						<a href={item.href} onclick={close} {...props}>
							<item.icon />
							<span>{item.label()}</span>
						</a>
					{/snippet}
				</Sidebar.MenuButton>
			</Sidebar.MenuItem>
		{/each}
	</Sidebar.Menu>
{/snippet}

<Sidebar.Root collapsible="icon">
	<Sidebar.Header>
		<Sidebar.Menu>
			<Sidebar.MenuItem>
				<Sidebar.MenuButton size="lg">
					{#snippet child({ props })}
						<a href="/" onclick={close} {...props}>
							<img src="/favicon.svg" alt="" class="size-8! shrink-0" />
							<span class="text-base font-semibold tracking-tight">sendeplan</span>
						</a>
					{/snippet}
				</Sidebar.MenuButton>
			</Sidebar.MenuItem>
		</Sidebar.Menu>
	</Sidebar.Header>

	<Sidebar.Content>
		<Sidebar.Group>
			<Sidebar.GroupLabel>{m.nav.guide}</Sidebar.GroupLabel>
			<Sidebar.GroupContent>{@render menu(guide)}</Sidebar.GroupContent>
		</Sidebar.Group>
		{#if isAdmin()}
			<Sidebar.Group>
				<Sidebar.GroupLabel>{m.nav.admin}</Sidebar.GroupLabel>
				<Sidebar.GroupContent>{@render menu(adminItems)}</Sidebar.GroupContent>
			</Sidebar.Group>
		{/if}
	</Sidebar.Content>

	<Sidebar.Footer>
		<Sidebar.Menu>
			<Sidebar.MenuItem>
				<DropdownMenu.Root>
					<DropdownMenu.Trigger>
						{#snippet child({ props })}
							<Sidebar.MenuButton
								size="lg"
								class="data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground"
								{...props}
							>
								<CircleUserIcon class="size-5!" />
								<span class="flex-1 truncate font-medium">
									{isGuest() ? m.nav.guest : session.user?.name}
								</span>
								<ChevronsUpDownIcon class="ml-auto" />
							</Sidebar.MenuButton>
						{/snippet}
					</DropdownMenu.Trigger>
					<DropdownMenu.Content
						class="w-(--bits-dropdown-menu-anchor-width) min-w-56"
						side={sidebar.isMobile ? 'top' : 'right'}
						align="end"
					>
						<UserMenuItems
							onlogout={() => (close(), onlogout())}
							onpassword={() => (close(), onpassword())}
						/>
					</DropdownMenu.Content>
				</DropdownMenu.Root>
			</Sidebar.MenuItem>
		</Sidebar.Menu>
	</Sidebar.Footer>
	<Sidebar.Rail />
</Sidebar.Root>
