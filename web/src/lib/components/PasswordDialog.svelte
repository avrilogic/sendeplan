<!-- Change one's own password. -->
<script lang="ts">
	import { toast } from 'svelte-sonner';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { authApi, errorText } from '#lib/api.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let { open = $bindable(false) }: { open?: boolean } = $props();

	let current = $state('');
	let next = $state('');
	let repeat = $state('');
	let error = $state('');
	let busy = $state(false);

	$effect(() => {
		if (open) current = next = repeat = error = '';
	});

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		if (next !== repeat) {
			error = m.account.mismatch;
			return;
		}
		busy = true;
		try {
			await authApi.changePassword({ currentPassword: current, newPassword: next });
			toast.success(m.account.changed);
			open = false;
		} catch (err) {
			error = errorText(err);
		} finally {
			busy = false;
		}
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-sm">
		<Dialog.Header><Dialog.Title>{m.account.title}</Dialog.Title></Dialog.Header>
		<form onsubmit={submit} class="grid gap-4">
			<Field.Field>
				<Field.Label for="pw-current">{m.account.current}</Field.Label>
				<Input
					id="pw-current"
					type="password"
					autocomplete="current-password"
					bind:value={current}
					required
				/>
			</Field.Field>
			<Field.Field>
				<Field.Label for="pw-next">{m.account.next}</Field.Label>
				<Input
					id="pw-next"
					type="password"
					autocomplete="new-password"
					bind:value={next}
					required
				/>
			</Field.Field>
			<Field.Field>
				<Field.Label for="pw-repeat">{m.account.repeat}</Field.Label>
				<Input
					id="pw-repeat"
					type="password"
					autocomplete="new-password"
					bind:value={repeat}
					required
				/>
			</Field.Field>
			{#if error}<p class="text-sm text-destructive">{error}</p>{/if}
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (open = false)}>
					{m.common.cancel}
				</Button>
				<Button type="submit" disabled={busy}>{m.common.save}</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>
