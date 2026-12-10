<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Code } from '@connectrpc/connect';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { authApi, errorCode } from '#lib/api.js';
	import { session } from '#lib/session.svelte.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let name = $state('');
	let password = $state('');
	let error = $state('');
	let busy = $state(false);

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			await authApi.login({ name, password });
			const me = await authApi.whoAmI({});
			session.user = me.user;
			session.features = me.features;
			session.checked = true;
			const next = page.url.searchParams.get('next');
			goto(next && next.startsWith('/') && !next.startsWith('//') ? next : '/');
		} catch (err) {
			error = errorCode(err) === Code.ResourceExhausted ? m.login.tooMany : m.login.wrong;
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>{m.login.title} · sendeplan</title></svelte:head>

<div class="flex min-h-svh items-center justify-center bg-muted/40 p-4">
	<Card.Root class="w-full max-w-sm">
		<Card.Header class="items-center text-center">
			<img src="/favicon.svg" alt="" class="mx-auto mb-2 size-12" />
			<Card.Title class="text-xl">sendeplan</Card.Title>
			<Card.Description>{m.login.title}</Card.Description>
		</Card.Header>
		<Card.Content>
			<form onsubmit={submit} class="grid gap-4">
				<Field.Field>
					<Field.Label for="name">{m.login.name}</Field.Label>
					<!-- svelte-ignore a11y_autofocus -->
					<Input id="name" autocomplete="username" autofocus bind:value={name} required />
				</Field.Field>
				<Field.Field>
					<Field.Label for="password">{m.login.password}</Field.Label>
					<Input
						id="password"
						type="password"
						autocomplete="current-password"
						bind:value={password}
						required
					/>
				</Field.Field>
				{#if error}<p class="text-sm text-destructive">{error}</p>{/if}
				<Button type="submit" disabled={busy} class="w-full">{m.login.submit}</Button>
			</form>
		</Card.Content>
	</Card.Root>
</div>
