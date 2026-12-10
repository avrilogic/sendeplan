<script lang="ts">
	import './layout.css';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ModeWatcher } from 'mode-watcher';
	import { Toaster } from '#lib/components/ui/sonner/index.js';
	import * as Sidebar from '#lib/components/ui/sidebar/index.js';
	import AppSidebar from '#lib/components/AppSidebar.svelte';
	import TopNav from '#lib/components/TopNav.svelte';
	import ProgrammeSheet from '#lib/components/ProgrammeSheet.svelte';
	import Player from '#lib/components/Player.svelte';
	import { player } from '#lib/player.svelte.js';
	import { watchGuide } from '#lib/cache.svelte.js';
	import { IsMobile } from '#lib/hooks/is-mobile.svelte.js';
	import PasswordDialog from '#lib/components/PasswordDialog.svelte';
	import { authApi } from '#lib/api.js';
	import { session } from '#lib/session.svelte.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let { children } = $props();

	let sidebarOpen = $state(
		typeof document === 'undefined' || !document.cookie.includes('sidebar_state=false')
	);
	let passwordOpen = $state(false);
	const mobile = new IsMobile();

	// Who is here: a user, a guest (the settings let them in), or no one.
	async function whoAmI() {
		try {
			const me = await authApi.whoAmI({});
			session.user = me.user;
			session.features = me.features;
		} catch {
			session.user = undefined;
		}
		session.checked = true;
	}
	onMount(whoAmI);

	// By route, not address: with a broadcast in the sheet the address is
	// /p/…, the page below stays.
	const onLogin = $derived(page.route.id === '/login');
	// The administration has the sidebar; the guide a top bar, and on
	// phones the sidebar behind the menu button.
	const adminPage = $derived(page.route.id?.startsWith('/admin') ?? false);

	$effect(() => {
		if (session.checked && !session.user && !onLogin) {
			goto(`/login?next=${encodeURIComponent(page.url.pathname + page.url.search)}`);
		}
	});
	// Channels, and whether the server has a newer guide: every minute.
	$effect(() => {
		if (session.user) return watchGuide();
	});

	async function logout() {
		await authApi.logout({}).catch(() => {});
		session.user = undefined;
		await whoAmI();
		if (!session.user) goto('/login');
		else if (adminPage) goto('/');
	}
</script>

<svelte:head><title>sendeplan</title></svelte:head>

<ModeWatcher defaultMode="system" />
<!-- Toasts give way to the small player in the corner. -->
<Toaster
	richColors
	position="bottom-right"
	offset={player.mode === 'mini' ? { bottom: 216 } : undefined}
	mobileOffset={player.mode === 'mini' ? { bottom: 156 } : undefined}
/>

{#if onLogin}
	{@render children()}
{:else if session.user}
	<Sidebar.Provider bind:open={sidebarOpen}>
		{#if adminPage || mobile.current}
			<AppSidebar onlogout={logout} onpassword={() => (passwordOpen = true)} />
		{/if}
		<Sidebar.Inset class="min-w-0">
			{#if adminPage}
				<header class="flex h-(--nav) items-center gap-2 border-b px-3 md:hidden">
					<Sidebar.Trigger aria-label={m.nav.menu} />
					<a href="/" class="flex items-center gap-2 font-semibold">
						<img src="/favicon.svg" alt="" class="size-7" />sendeplan
					</a>
				</header>
			{:else}
				<TopNav onlogout={logout} onpassword={() => (passwordOpen = true)} />
			{/if}
			<div class="min-w-0 flex-1">
				{@render children()}
			</div>
		</Sidebar.Inset>
	</Sidebar.Provider>
	<!-- Outside everything positioned: on the watch page it is placed in
	     page coordinates. -->
	<Player />
	<PasswordDialog bind:open={passwordOpen} />
	<ProgrammeSheet />
{/if}
