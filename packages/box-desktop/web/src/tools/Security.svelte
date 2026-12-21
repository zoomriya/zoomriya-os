<script lang="ts">
	// Control Panel › Security (control.py's cp_security): protected or not at
	// a glance, what protects the box (shown on, never turned off here), what
	// may reach it, what it reaches, internet access for the apps, and what
	// actually left the box, kept current while the page is open. Each thing by
	// name; the rest under its arrow, or in docs/box-desktop.md §4.
	import { onDestroy } from 'svelte';
	import { ask, type Answer } from '../lib/api';
	import { when } from '../lib/format';
	import { _, _n, fill } from '../lib/i18n.svelte';
	import Connections from '../components/Connections.svelte';
	import Group from '../components/Group.svelte';
	import Icon from '../components/Icon.svelte';
	import MoreButton from '../components/MoreButton.svelte';
	import Row from '../components/Row.svelte';
	import StatusTile from '../components/StatusTile.svelte';
	import Switch from '../components/Switch.svelte';
	import Internet from './Internet.svelte';

	let { shown = true }: { shown?: boolean } = $props();
	/** How often an open Security page asks again what left the box. */
	const OUTBOUND_REFRESH_SECONDS = 15;
	let answer = $state<Answer | null>(null);
	let sent = $state<Answer | null>(null);
	let problem = $state('');
	let opened = $state<Record<string, boolean>>({});
	const timers: ReturnType<typeof setInterval>[] = [];
	onDestroy(() => timers.forEach(clearInterval));

	const updates = $derived(answer?.updates ?? {});
	const firewall = $derived(answer?.firewall ?? {});
	const integrity = $derived(answer?.integrity ?? {});
	const apparmor = $derived(answer?.apparmor ?? {});
	const secureBoot = $derived(String(answer?.secure_boot ?? ''));
	const certificate = $derived(answer?.certificate ?? {});
	const wrong = $derived(
		([[_("the box's certificate has a problem"), !(certificate.problems ?? []).length], [_('security fixes are off'), updates.automatic],
			[_('the firewall is off'), firewall.on], [_("the OS's files changed"), integrity.clean !== false], [_('app protection is off'), apparmor.on]] as [string, boolean][])
			.filter(([, fine]) => !fine).map(([name]) => name)
	);
	const scanned = $derived(
		integrity.checked == null ? _('Not yet: files are checked nightly.')
			: integrity.clean ? fill(_('{time}: all OS files as expected.'), { time: when(integrity.checked) })
			: fill(_('{time}: changed outside an update: {files}'), { time: when(integrity.checked), files: (integrity.changes ?? []).join(', ') })
	);

	async function load(): Promise<void> {
		try {
			answer = await ask('security');
			sent = await ask('outbound');
			timers.push(setInterval(() => ask('outbound').then((a) => (sent = a)).catch(() => {}), OUTBOUND_REFRESH_SECONDS * 1000));
		} catch (e) {
			problem = (e as Error).message;
		}
	}

	void load();
</script>

<div class="settings">
	{#if problem}<p class="error">{problem}</p>{/if}
	{#if answer}
		<div class="tiles">
			{#if wrong.length}
				<StatusTile icon="alert" title={_('Needs attention')} words={wrong[0].charAt(0).toUpperCase() + wrong[0].slice(1) + '.'} state="warn" />
			{:else}
				<StatusTile icon="shield" title={_('Protected')} words={_('Security fixes install automatically, and the firewall is always on.')} state="ok" />
			{/if}
			{#if secureBoot === 'on'}
				<StatusTile icon="lock" title={_('Secure Boot is on')} words={_('Only trusted software can start the box.')} state="ok" />
			{:else}
				<StatusTile icon="lock" title={secureBoot === 'off' ? _('Secure Boot is off') : _('Secure Boot is unavailable')}
					words={_('Turn it on in the firmware settings, if it is there.')} state="off" />
			{/if}
		</div>

		<Group title={_('Protection')} icon="shield">
			<Row big icon="firewall" title={_('Firewall')}>{#snippet ends()}<Switch fixed on={!!firewall.on} />{/snippet}</Row>
			<Row big icon="apparmor" title={_('App protection')} sub={apparmor.on ? _n(apparmor.enforced ?? 0, '{n} program protected', '{n} programs protected') : ''}>
				{#snippet ends()}<Switch fixed on={!!apparmor.on} />{/snippet}
				{#snippet below()}
					{#if (apparmor.profiles ?? []).length}
						<details class="expander" style:margin-left="42px">
							<summary>{fill(_('The programs ({n})'), { n: apparmor.profiles.length })}</summary>
							<div style:display="flex" style:flex-direction="column" style:gap="4px" style:margin-top="6px">
								{#each apparmor.profiles as profile (profile.name)}
									<div class="row-between">
										<Icon name={profile.enforced ? 'check' : 'close'} px={16} role={profile.enforced ? 'ok' : 'warn'} />
										<span class="row-sub grow">{profile.name}</span>
										<span class="row-sub">{profile.enforced ? _('Protected') : _('Only watched')}</span>
									</div>
								{/each}
							</div>
						</details>
					{/if}
				{/snippet}
			</Row>
			<Row big icon="key" title={_('Secure Boot')}>{#snippet ends()}<Switch fixed on={secureBoot === 'on'} />{/snippet}</Row>
			<Row big icon="lock" title={_('Certificate')}
				sub={(certificate.problems ?? []).length ? certificate.problems[0]
					: !certificate.fingerprint ? _('Not made yet: the box makes its certificate in a few minutes.')
					: fill(_('Each phone or computer trusts the box once, from {address}. The fingerprint it shows must be: {fingerprint}'),
						{ address: certificate.trust_at ?? '', fingerprint: certificate.fingerprint })} />
			<Row big icon="scan" title={_('Last check')} sub={scanned} />
		</Group>

		<Group title={_('Allowed in')} icon="firewall">
			{#each firewall.open ?? [] as port, i (i)}
				<Row icon={port.icon || 'app'} iconPx={26} title={port.what ?? ''}
					sub={fill(_('Port {port} ({how})'), { port: port.port ?? '', how: [String(port.protocol ?? '').toUpperCase(), port.detail ?? ''].filter(Boolean).join(', ') })}>
					{#snippet ends()}<span class="allowed-dot" title={_('Allowed')}></span>{/snippet}
				</Row>
			{/each}
			{#if !(firewall.open ?? []).length}<Row title={_('Nothing')} />{/if}
		</Group>

		<Group title={_('Sent out')} icon="globe">
			{#each answer.connections ?? [] as c, i (i)}
				<Row big icon={c.icon || 'package'} title={c.title || c.host}>
					{#snippet ends()}
						<span class="allowed-dot" title={_('Allowed')}></span>
						<MoreButton bind:open={opened[i]} />
					{/snippet}
					{#snippet below()}
						{#if opened[i]}
							<div class="details">
								{#if c.what}<span class="row-sub">{c.what}</span>{/if}
								<span class="row-sub">{fill(_('Address: {host}'), { host: c.host ?? '' })}</span>
								{#if c.when}<span class="row-sub">{fill(_('When: {when}'), { when: _(c.when) })}</span>{/if}
							</div>
						{/if}
					{/snippet}
				</Row>
			{/each}
		</Group>

		<Internet />

		{#if sent}
			<Group title={fill(_('Sent in the last {days} days'), { days: sent.days ?? 7 })} icon="globe">
				<Connections listed={sent.connections ?? []} />
			</Group>
		{/if}
	{/if}
</div>
