<!-- Users and their roles. -->
<script lang="ts">
	import { toast } from 'svelte-sonner';
	import PlusIcon from '@lucide/svelte/icons/plus';
	import * as Table from '#lib/components/ui/table/index.js';
	import * as Dialog from '#lib/components/ui/dialog/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import * as RadioGroup from '#lib/components/ui/radio-group/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Badge } from '#lib/components/ui/badge/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import Confirm from '#lib/components/Confirm.svelte';
	import { usersApi, errorText } from '#lib/api.js';
	import { session } from '#lib/session.svelte.js';
	import { Role, type User } from '#lib/gen/sendeplan/v1/auth_pb.js';
	import { dateTime } from '#lib/format.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let users = $state<User[]>([]);
	let error = $state('');

	async function load() {
		try {
			users = (await usersApi.listUsers({})).users;
			error = '';
		} catch (e) {
			error = errorText(e);
		}
	}
	$effect(() => {
		load();
	});

	// The dialog makes a user (editing undefined) or changes one.
	let open = $state(false);
	let editing = $state<User>();
	let name = $state('');
	let password = $state('');
	let role = $state(String(Role.VIEWER));
	let formError = $state('');
	let busy = $state(false);

	function start(u?: User) {
		editing = u;
		name = u?.name ?? '';
		password = '';
		role = String(u?.role ?? Role.VIEWER);
		formError = '';
		open = true;
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		try {
			if (editing) {
				await usersApi.updateUser({ name: editing.name, role: Number(role), password });
			} else {
				await usersApi.createUser({ name, password, role: Number(role) });
			}
			toast.success(m.common.saved);
			open = false;
			load();
		} catch (err) {
			formError = errorText(err);
		} finally {
			busy = false;
		}
	}

	let doomed = $state<User>();
	let confirmOpen = $state(false);
	async function remove(u: User) {
		try {
			await usersApi.deleteUser({ name: u.name });
			load();
		} catch (e) {
			toast.error(errorText(e));
		}
	}

	const roleName = (r: Role) => (r === Role.ADMIN ? m.users.admin : m.users.viewer);
</script>

<PageHeader title={m.users.title}>
	<Button onclick={() => start()}><PlusIcon />{m.users.add}</Button>
</PageHeader>

<div class="px-4 pb-8 md:px-6">
	{#if error}<p class="text-destructive">{error}</p>{/if}
	<Table.Root>
		<Table.Header>
			<Table.Row>
				<Table.Head>{m.users.name}</Table.Head>
				<Table.Head>{m.users.role}</Table.Head>
				<Table.Head class="hidden md:table-cell">{m.users.lastLogin}</Table.Head>
				<Table.Head class="hidden md:table-cell">{m.users.created}</Table.Head>
				<Table.Head></Table.Head>
			</Table.Row>
		</Table.Header>
		<Table.Body>
			{#each users as u (u.name)}
				<Table.Row>
					<Table.Cell class="font-medium">
						{u.name}
						{#if u.name === session.user?.name}<span class="text-muted-foreground">
								({m.users.you})
							</span>{/if}
					</Table.Cell>
					<Table.Cell>
						<Badge variant={u.role === Role.ADMIN ? 'default' : 'secondary'}>
							{roleName(u.role)}
						</Badge>
					</Table.Cell>
					<Table.Cell class="hidden tabular-nums md:table-cell">
						{u.lastLogin ? dateTime(u.lastLogin) : m.common.never}
					</Table.Cell>
					<Table.Cell class="hidden tabular-nums md:table-cell">{dateTime(u.created)}</Table.Cell>
					<Table.Cell class="text-right whitespace-nowrap">
						<Button variant="ghost" size="sm" onclick={() => start(u)}>{m.common.edit}</Button>
						{#if u.name !== session.user?.name}
							<Button
								variant="ghost"
								size="sm"
								class="text-destructive"
								onclick={() => {
									doomed = u;
									confirmOpen = true;
								}}
							>
								{m.common.delete}
							</Button>
						{/if}
					</Table.Cell>
				</Table.Row>
			{/each}
		</Table.Body>
	</Table.Root>
</div>

<Dialog.Root bind:open>
	<Dialog.Content class="sm:max-w-md">
		<Dialog.Header>
			<Dialog.Title>{editing ? m.users.edit(editing.name) : m.users.add}</Dialog.Title>
		</Dialog.Header>
		<form onsubmit={submit} class="grid gap-4">
			{#if !editing}
				<Field.Field>
					<Field.Label for="u-name">{m.users.name}</Field.Label>
					<Input id="u-name" bind:value={name} autocomplete="off" required />
				</Field.Field>
			{/if}
			<Field.Field>
				<Field.Label for="u-pw">{editing ? m.users.newPassword : m.users.password}</Field.Label>
				<Input
					id="u-pw"
					type="password"
					autocomplete="new-password"
					bind:value={password}
					required={!editing}
				/>
			</Field.Field>
			<Field.Set>
				<Field.Legend variant="label">{m.users.role}</Field.Legend>
				<RadioGroup.Root bind:value={role}>
					{#each [[Role.VIEWER, m.users.viewer, m.users.viewerHint], [Role.ADMIN, m.users.admin, m.users.adminHint]] as [r, label, hint] (r)}
						<div class="flex items-start gap-2">
							<RadioGroup.Item value={String(r)} id="role-{r}" class="mt-0.5" />
							<Label for="role-{r}" class="grid gap-0.5 font-normal">
								<span class="font-medium">{label}</span>
								<span class="text-muted-foreground">{hint}</span>
							</Label>
						</div>
					{/each}
				</RadioGroup.Root>
			</Field.Set>
			{#if formError}<p class="text-sm text-destructive">{formError}</p>{/if}
			<Dialog.Footer>
				<Button variant="outline" type="button" onclick={() => (open = false)}>
					{m.common.cancel}
				</Button>
				<Button type="submit" disabled={busy}>{editing ? m.common.save : m.common.create}</Button>
			</Dialog.Footer>
		</form>
	</Dialog.Content>
</Dialog.Root>

{#if doomed}
	<Confirm
		bind:open={confirmOpen}
		text={m.users.deleteConfirm(doomed.name)}
		action={m.common.delete}
		onconfirm={() => doomed && remove(doomed)}
	/>
{/if}
