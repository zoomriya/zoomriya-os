<script lang="ts">
	// App Center › Add from file (design §6.9): a .zapp chosen on the computer
	// or phone Box Desktop is open on, sent to the box as it is
	// (box-desktopd's apps_upload.go), then installed like any app: checked,
	// then started, after the password. Only ZOOMRIYA apps install. The box's
	// own screen has no files to choose: there, Box Desktop on a phone or
	// computer does it.
	import { ask, upload, type Answer } from '../lib/api';
	import { desk } from '../lib/desk.svelte';
	import { size } from '../lib/format';
	import { _, fill } from '../lib/i18n.svelte';
	import Group from '../components/Group.svelte';
	import Row from '../components/Row.svelte';
	import Spinner from '../components/Spinner.svelte';
	import { openElsewhere } from '../pages/elsewhere';
	import { appsReload } from './apps';

	let { shown = true }: { shown?: boolean } = $props();
	let input = $state<HTMLInputElement>();
	let chosen = $state<File | null>(null);
	let sent = $state(0);
	let busy = $state(false);
	let problem = $state('');

	async function send(file: File): Promise<void> {
		problem = '';
		if (!file.name.toLowerCase().endsWith('.zapp')) {
			problem = _('Choose an app package: a file ending in .zapp.');
			return;
		}
		chosen = file;
		sent = 0;
		busy = true;
		let id = '';
		try {
			id = (await upload('/api/apps/upload?name=' + encodeURIComponent(file.name), file, (part) => (sent = part))).upload ?? '';
		} catch (e) {
			problem = (e as Error).message;
			return;
		} finally {
			busy = false;
			if (input) input.value = '';
		}
		const name = file.name;
		desk.confirm({
			title: fill(_('Install {app}?'), { app: name }), text: _("It's checked, then started. This can take a few minutes."),
			button: _('Install'), action: (password) => ask('apps', { action: 'install', upload: id, name }, password),
			done: () => {
				chosen = null;
				desk.openTool('apps', 'installed');
				appsReload.now?.();
			}
		});
	}

	function picked(e: Event): void {
		const file = (e.currentTarget as HTMLInputElement).files?.[0];
		if (file) void send(file);
	}
</script>

<div class="settings">
	<Group title={_('Add from file')} icon="package" lead={_('Choose an app package (.zapp) on this computer or phone. Only ZOOMRIYA apps install.')}>
		{#if desk.side === 'screen'}
			<Row big icon="package" title={_('On a phone or computer')} sub={_("The box's screen has no files to choose. Open Box Desktop on a phone or computer to add an app.")}>
				{#snippet ends()}<button class="primary" onclick={() => openElsewhere('Box Desktop', `https://${desk.boxName || location.hostname}:7443/`)}>{_('Open on a phone or computer')}</button>{/snippet}
			</Row>
		{:else}
			<Row big icon="package" title={chosen ? chosen.name : _('An app package')}
				sub={chosen ? (busy ? fill(_('Sending… {sent} of {total}'), { sent: size(sent), total: size(chosen.size) }) : size(chosen.size)) : _('Downloaded from ZOOMRIYA, on this computer or phone.')}>
				{#snippet ends()}
					{#if busy}<Spinner />{/if}
					<input bind:this={input} type="file" accept=".zapp" hidden onchange={picked} />
					<button class="primary" disabled={busy} onclick={() => input?.click()}>{_('Choose a file')}</button>
				{/snippet}
			</Row>
		{/if}
	</Group>
	{#if problem}<p class="error">{problem}</p>{/if}
</div>
