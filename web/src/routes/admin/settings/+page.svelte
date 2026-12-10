<!-- Settings: the guide, watching, the feeds and tvheadend. -->
<script lang="ts">
	import { toast } from 'svelte-sonner';
	import * as Card from '#lib/components/ui/card/index.js';
	import * as Field from '#lib/components/ui/field/index.js';
	import { Input } from '#lib/components/ui/input/index.js';
	import { Textarea } from '#lib/components/ui/textarea/index.js';
	import { Switch } from '#lib/components/ui/switch/index.js';
	import { Button } from '#lib/components/ui/button/index.js';
	import { Spinner } from '#lib/components/ui/spinner/index.js';
	import * as RadioGroup from '#lib/components/ui/radio-group/index.js';
	import { Label } from '#lib/components/ui/label/index.js';
	import { GuestAccess } from '#lib/gen/sendeplan/v1/admin_pb.js';
	import PageHeader from '#lib/components/PageHeader.svelte';
	import Confirm from '#lib/components/Confirm.svelte';
	import { authApi, settingsApi, systemApi, errorText } from '#lib/api.js';
	import { session } from '#lib/session.svelte.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let loaded = $state(false);
	let error = $state('');
	let busy = $state(false);
	let ffmpeg = $state(true);

	let days = $state(14);
	let hours = $state(6);
	let liveMax = $state(3);
	let networks = $state('');
	let key = $state('');
	let url = $state('');
	let username = $state('');
	let password = $state('');
	let passwordSet = $state(false);
	let socket = $state('');
	let logos = $state(true);
	let guests = $state(String(GuestAccess.OFF));
	let guestNets = $state('');
	let proxies = $state('');
	let clientAddress = $state('');

	let testing = $state(false);
	let testResult = $state('');
	let rotateOpen = $state(false);

	$effect(() => {
		Promise.all([settingsApi.getSettings({}), systemApi.getStatus({})])
			.then(([r, s]) => {
				const st = r.settings!;
				days = st.guideDays;
				hours = st.refreshHours;
				liveMax = st.liveMax;
				networks = st.feedNetworks.join('\n');
				key = st.feedKey;
				url = st.tvheadend?.url ?? '';
				username = st.tvheadend?.username ?? '';
				passwordSet = !!st.tvheadend?.passwordSet;
				socket = st.tvheadend?.xmltvSocket ?? '';
				logos = !!st.tvheadend?.logos;
				guests = String(st.guestAccess || GuestAccess.OFF);
				guestNets = st.guestNetworks.join('\n');
				proxies = st.trustedProxies.join('\n');
				clientAddress = r.clientAddress;
				ffmpeg = !!s.status?.ffmpeg;
				loaded = true;
			})
			.catch((e) => (error = errorText(e)));
	});

	const tvheadend = () => ({ url, username, password, xmltvSocket: socket, logos });
	const lines = (s: string) =>
		s
			.split('\n')
			.map((l) => l.trim())
			.filter(Boolean);

	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			const r = await settingsApi.updateSettings({
				settings: {
					guideDays: days,
					refreshHours: hours,
					liveMax,
					feedNetworks: lines(networks),
					tvheadend: tvheadend(),
					guestAccess: Number(guests),
					guestNetworks: lines(guestNets),
					trustedProxies: lines(proxies)
				}
			});
			passwordSet = !!r.settings?.tvheadend?.passwordSet;
			password = '';
			const me = await authApi.whoAmI({});
			session.features = me.features;
			toast.success(m.common.saved);
		} catch (err) {
			error = errorText(err);
		} finally {
			busy = false;
		}
	}

	async function test() {
		testing = true;
		testResult = '';
		try {
			const r = await settingsApi.testTvheadend({ tvheadend: tvheadend() });
			testResult =
				m.settings.testResult(r.channels, r.paired) +
				(r.xmltvSocket ? ' ' + m.settings.testSocket(r.xmltvSocket) : '');
		} catch (e) {
			testResult = errorText(e);
		} finally {
			testing = false;
		}
	}

	async function rotate() {
		try {
			key = (await settingsApi.rotateFeedKey({})).feedKey;
		} catch (e) {
			toast.error(errorText(e));
		}
	}
</script>

<PageHeader title={m.settings.title} />

{#if loaded}
	<form onsubmit={save} class="grid max-w-3xl gap-4 px-4 pb-8 md:px-6">
		<Card.Root>
			<Card.Header><Card.Title>{m.settings.guide}</Card.Title></Card.Header>
			<Card.Content class="grid gap-4 sm:grid-cols-2">
				<Field.Field>
					<Field.Label for="days">{m.settings.days}</Field.Label>
					<Input id="days" type="number" min="1" max="21" bind:value={days} />
				</Field.Field>
				<Field.Field>
					<Field.Label for="hours">{m.settings.refresh}</Field.Label>
					<Input id="hours" type="number" min="1" max="48" bind:value={hours} />
				</Field.Field>
			</Card.Content>
		</Card.Root>

		<Card.Root>
			<Card.Header>
				<Card.Title>{m.settings.watch}</Card.Title>
				<Card.Description>
					{ffmpeg ? m.settings.liveHint : m.settings.ffmpegMissing}
				</Card.Description>
			</Card.Header>
			<Card.Content>
				<Field.Field class="sm:max-w-xs">
					<Field.Label for="live">{m.settings.liveMax}</Field.Label>
					<Input id="live" type="number" min="0" max="16" bind:value={liveMax} disabled={!ffmpeg} />
				</Field.Field>
			</Card.Content>
		</Card.Root>

		<Card.Root>
			<Card.Header>
				<Card.Title>{m.settings.access}</Card.Title>
				<Card.Description>{m.settings.accessHint}</Card.Description>
			</Card.Header>
			<Card.Content class="grid gap-4">
				<RadioGroup.Root bind:value={guests}>
					{#each [[GuestAccess.OFF, m.settings.guestOff], [GuestAccess.NETWORKS, m.settings.guestNetworks], [GuestAccess.ALL, m.settings.guestAll]] as const as [v, label] (v)}
						<div class="flex items-center gap-2">
							<RadioGroup.Item value={String(v)} id="guests-{v}" />
							<Label for="guests-{v}" class="font-normal">{label}</Label>
						</div>
					{/each}
				</RadioGroup.Root>
				{#if guests === String(GuestAccess.NETWORKS)}
					<Field.Field>
						<Field.Label for="guest-nets">{m.settings.guestNetworks}</Field.Label>
						<Textarea
							id="guest-nets"
							rows={3}
							class="font-mono text-sm"
							placeholder="192.168.1.0/24"
							bind:value={guestNets}
						/>
						<Field.Description>{m.settings.guestNetworksHint}</Field.Description>
					</Field.Field>
				{/if}
				<Field.Field>
					<Field.Label for="proxies">{m.settings.proxies}</Field.Label>
					<Textarea id="proxies" rows={2} class="font-mono text-sm" bind:value={proxies} />
					<Field.Description>
						{m.settings.proxiesHint}
						{#if clientAddress}<br />{m.settings.yourAddress(clientAddress)}{/if}
					</Field.Description>
				</Field.Field>
			</Card.Content>
		</Card.Root>

		<Card.Root>
			<Card.Header><Card.Title>{m.settings.feeds}</Card.Title></Card.Header>
			<Card.Content class="grid gap-4">
				<Field.Field>
					<Field.Label for="nets">{m.settings.networks}</Field.Label>
					<Textarea id="nets" rows={3} class="font-mono text-sm" bind:value={networks} />
					<Field.Description>{m.settings.networksHint}</Field.Description>
				</Field.Field>
				<Field.Field>
					<Field.Label for="key">{m.settings.key}</Field.Label>
					<div class="flex gap-2">
						<Input id="key" readonly value={key} class="font-mono text-sm" />
						<Button type="button" variant="outline" onclick={() => (rotateOpen = true)}>
							{m.settings.rotate}
						</Button>
					</div>
				</Field.Field>
			</Card.Content>
		</Card.Root>

		<Card.Root>
			<Card.Header>
				<Card.Title>{m.settings.tvheadend}</Card.Title>
				<Card.Description>{m.settings.tvheadendHint}</Card.Description>
			</Card.Header>
			<Card.Content class="grid gap-4">
				<Field.Field>
					<Field.Label for="tvh-url">{m.settings.url}</Field.Label>
					<Input id="tvh-url" placeholder="http://127.0.0.1:9981" bind:value={url} />
				</Field.Field>
				<div class="grid gap-4 sm:grid-cols-2">
					<Field.Field>
						<Field.Label for="tvh-user">{m.settings.username}</Field.Label>
						<Input id="tvh-user" autocomplete="off" bind:value={username} />
					</Field.Field>
					<Field.Field>
						<Field.Label for="tvh-pw">{m.settings.password}</Field.Label>
						<Input
							id="tvh-pw"
							type="password"
							autocomplete="new-password"
							placeholder={passwordSet ? m.settings.passwordKeep : ''}
							bind:value={password}
						/>
					</Field.Field>
				</div>
				<Field.Field>
					<Field.Label for="tvh-socket">{m.settings.socket}</Field.Label>
					<Input
						id="tvh-socket"
						class="font-mono text-sm"
						placeholder="/config/epggrab/xmltv.sock"
						bind:value={socket}
					/>
					<Field.Description>{m.settings.socketHint}</Field.Description>
				</Field.Field>
				<Field.Field orientation="horizontal">
					<Switch id="tvh-logos" bind:checked={logos} />
					<Field.Label for="tvh-logos" class="font-normal">{m.settings.logos}</Field.Label>
				</Field.Field>
				<div class="flex flex-wrap items-center gap-3">
					<Button type="button" variant="outline" onclick={test} disabled={testing || !url}>
						{#if testing}<Spinner />{/if}{m.settings.test}
					</Button>
					{#if testResult}<span class="text-sm text-muted-foreground">{testResult}</span>{/if}
				</div>
			</Card.Content>
		</Card.Root>

		{#if error}<p class="text-destructive">{error}</p>{/if}
		<div><Button type="submit" disabled={busy}>{m.common.save}</Button></div>
	</form>
{:else if error}
	<p class="px-6 text-destructive">{error}</p>
{/if}

<Confirm
	bind:open={rotateOpen}
	text={m.settings.rotateConfirm}
	action={m.settings.rotate}
	onconfirm={rotate}
/>
