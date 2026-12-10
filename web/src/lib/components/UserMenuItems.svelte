<!-- The user menu: language, theme, and password and sign-out, or sign-in
     for a guest. Shared by the top bar and the sidebar. -->
<script lang="ts">
	import { page } from '$app/state';
	import { setMode, userPrefersMode } from 'mode-watcher';
	import KeyRoundIcon from '@lucide/svelte/icons/key-round';
	import LanguagesIcon from '@lucide/svelte/icons/languages';
	import SunMoonIcon from '@lucide/svelte/icons/sun-moon';
	import LogInIcon from '@lucide/svelte/icons/log-in';
	import LogOutIcon from '@lucide/svelte/icons/log-out';
	import * as DropdownMenu from '#lib/components/ui/dropdown-menu/index.js';
	import { isGuest } from '#lib/session.svelte.js';
	import { i18n, locales, m, setLocale, type Locale } from '#lib/i18n/index.svelte.js';

	let { onlogout, onpassword }: { onlogout: () => void; onpassword: () => void } = $props();

	const next = $derived(encodeURIComponent(page.url.pathname + page.url.search));
</script>

<DropdownMenu.Label class="flex items-center gap-2 text-muted-foreground">
	<LanguagesIcon class="size-4" />{m.nav.language}
</DropdownMenu.Label>
<DropdownMenu.RadioGroup bind:value={() => i18n.locale, (v) => setLocale(v as Locale)}>
	{#each locales as l (l.code)}
		<DropdownMenu.RadioItem value={l.code}>{l.label}</DropdownMenu.RadioItem>
	{/each}
</DropdownMenu.RadioGroup>
<DropdownMenu.Separator />
<DropdownMenu.Label class="flex items-center gap-2 text-muted-foreground">
	<SunMoonIcon class="size-4" />{m.nav.theme}
</DropdownMenu.Label>
<DropdownMenu.RadioGroup
	bind:value={() => userPrefersMode.current, (v) => setMode(v as 'light' | 'dark' | 'system')}
>
	<DropdownMenu.RadioItem value="system">{m.nav.themeSystem}</DropdownMenu.RadioItem>
	<DropdownMenu.RadioItem value="light">{m.nav.themeLight}</DropdownMenu.RadioItem>
	<DropdownMenu.RadioItem value="dark">{m.nav.themeDark}</DropdownMenu.RadioItem>
</DropdownMenu.RadioGroup>
<DropdownMenu.Separator />
{#if isGuest()}
	<DropdownMenu.Item>
		{#snippet child({ props })}
			<a href="/login?next={next}" {...props}><LogInIcon />{m.nav.signIn}</a>
		{/snippet}
	</DropdownMenu.Item>
{:else}
	<DropdownMenu.Item onclick={onpassword}><KeyRoundIcon />{m.nav.password}</DropdownMenu.Item>
	<DropdownMenu.Item onclick={onlogout}><LogOutIcon />{m.nav.logout}</DropdownMenu.Item>
{/if}
