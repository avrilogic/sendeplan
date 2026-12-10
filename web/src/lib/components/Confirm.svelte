<!-- A yes/no question before something that cannot be undone. -->
<script lang="ts">
	import * as AlertDialog from '#lib/components/ui/alert-dialog/index.js';
	import { m } from '#lib/i18n/index.svelte.js';

	let {
		open = $bindable(false),
		text,
		action,
		onconfirm
	}: { open?: boolean; text: string; action: string; onconfirm: () => void } = $props();
</script>

<AlertDialog.Root bind:open>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Description class="text-base text-foreground">{text}</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>{m.common.cancel}</AlertDialog.Cancel>
			<AlertDialog.Action
				onclick={() => {
					open = false;
					onconfirm();
				}}
			>
				{action}
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
