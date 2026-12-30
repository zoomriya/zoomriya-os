<script lang="ts">
	// Control Panel › OS update: ZOOMRIYA OS's own updates, only when an admin
	// asks (design §6.8), and the security fixes, every night by themselves
	// with Check now (§6.1).
	import { onDestroy } from 'svelte';
	import { ask, type Answer } from '../lib/api';
	import { desk } from '../lib/desk.svelte';
	import { day, when } from '../lib/format';
	import { _, fill, lang } from '../lib/i18n.svelte';
	import Group from '../components/Group.svelte';
	import Row from '../components/Row.svelte';
	import Spinner from '../components/Spinner.svelte';

	const POLL_MS = 3000;

	let { shown = true }: { shown?: boolean } = $props();
	let status = $state<Answer | null>(null);
	let update = $state<Answer | null>(null);
	let fixes = $state<Answer>({});
	// Updates a restore undid, held back until a newer fix.
	let held = $state<Answer[]>([]);
	let problem = $state('');
	let waiting = $state(false);
	let timer: ReturnType<typeof setTimeout> | undefined;
	onDestroy(() => clearTimeout(timer));

	const available = $derived(update?.available ?? null);
	const notes = $derived<string[]>((lang() === 'fr' && available?.notes_fr?.length ? available.notes_fr : available?.notes_en) ?? []);
	const busy = $derived(!!update?.checking || !!update?.installing);
	const said = $derived.by(() => {
		if (update?.installing) return _('Installing the update.');
		if (update?.checking) return _('Checking for updates.');
		switch (update?.problem) {
			case 'unreachable': return _("Can't reach the update server. Try again later.");
			case 'untrusted': return _("The update couldn't be verified, so it wasn't installed.");
			case 'check-failed': return _("Couldn't check for updates. Try again later.");
			case 'install-failed': return _("The update didn't install. Try again.");
			case 'unhealthy': return _('Updated, but something is not running. Restart the box, or restore the OS.');
		}
		if (available) return fill(_('Version {version} is available.'), { version: available.version });
		return update?.checked ? fill(_('Up to date. Last check: {time}.'), { time: when(update.checked) }) : _('Not checked yet.');
	});
	const fixesWords = $derived(
		fixes.running ? _('Installing security fixes now.')
			: [fixes.automatic ? _('Updates every night.') : _('Updates are off.'),
				fixes.last_installed ? fill(_('Last update was {date}.'), { date: day(fixes.last_installed, true) }) : _('No update yet.')].join(' ')
	);

	async function load(): Promise<void> {
		clearTimeout(timer);
		try {
			const [s, u, security] = await Promise.all([ask('status'), ask('os-update'), ask('security')]);
			held = (await ask('held').catch(() => ({ held }) as Answer)).held ?? [];
			status = s;
			update = u;
			fixes = security.updates ?? {};
			waiting = false;
		} catch (e) {
			// An update restarts Box Desktop: it answers again in a moment.
			if (!update?.installing) problem = (e as Error).message;
		}
		if (update?.checking || update?.installing || fixes.running) timer = setTimeout(load, POLL_MS);
	}

	/** Starts a job, then follows it. */
	async function start(op: string, fields: Record<string, unknown> = {}): Promise<void> {
		problem = '';
		waiting = true;
		try {
			await ask(op, fields);
			await load();
		} catch (e) {
			problem = (e as Error).message;
			waiting = false;
		}
	}

	function install(): void {
		desk.confirm({
			title: fill(_('Update to version {version}?'), { version: available?.version ?? '' }),
			text: _('Box Desktop restarts, and you sign in again. Your files stay.'),
			button: _('Update now'),
			action: (password) => ask('os-update', { action: 'install' }, password),
			done: () => void load()
		});
	}

	function letUpdate(item: Answer): void {
		desk.confirm({
			title: _('Update now?'),
			text: fill(_("{package} gets its latest fix now, even if it is {taken}."),
				{ package: item.package ?? '', taken: item.taken_back ?? '' }),
			button: _('Update now'),
			action: async (password) => {
				// Lifts the hold, then installs the security fixes at once.
				const answer = await ask('held-release', { package: item.package }, password);
				await ask('security-check-now').catch(() => {});
				return answer;
			},
			done: () => void load()
		});
	}

	void load();
</script>

<div class="settings">
	{#if problem}<p class="error" role="alert">{problem}</p>{/if}
	{#if update}
		<Group>
			<Row big icon="layers" title={[status?.os, update?.version ? `(${update.version})` : ''].filter(Boolean).join(' ')} sub={said}>
				{#snippet ends()}
					{#if busy}<Spinner />{/if}
					<button disabled={busy || waiting} onclick={() => start('os-update', { action: 'check' })}>{_('Check for updates')}</button>
				{/snippet}
			</Row>
		</Group>
		{#if available}
			<Group title={_("What's new")} icon="info" note={_('A restore point is made first.')}>
				{#each notes as note, i (i)}<Row title={note} />{/each}
				<Row title={fill(_('Version {version}'), { version: available.version })}>
					{#snippet ends()}<button class="primary" disabled={busy} onclick={install}>{_('Update now')}</button>{/snippet}
				</Row>
			</Group>
		{/if}
		<Group title={_('Security fixes')} icon="shield">
			<Row big icon="updates" title={_('Automatic')} sub={fixesWords}>
				{#snippet ends()}
					{#if fixes.running}<Spinner />{/if}
					<button disabled={!!fixes.running || waiting} onclick={() => start('security-check-now')}>{_('Check now')}</button>
				{/snippet}
			</Row>
		</Group>
		{#if held.length}
			<Group title={_('Updates on hold')} icon="held">
				{#each held as item (item.package)}
					<Row big icon="package" title={item.package ?? ''}
						sub={fill(_('On {version}. Skipping {taken}.'), { version: item.version ?? '', taken: item.taken_back ?? '' })}>
						{#snippet ends()}<button onclick={() => letUpdate(item)}>{_('Update now')}</button>{/snippet}
					</Row>
				{/each}
			</Group>
		{/if}
	{/if}
</div>
