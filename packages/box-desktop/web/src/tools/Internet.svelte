<script lang="ts">
	// Internet access (control.py's show_internet): Apps offline, Everything
	// offline, each connection an app declares, allowed or blocked (what leaves
	// and why under its arrow), and what the firewall stopped lately. What the
	// switches do is explained in docs/box-desktop.md §4.
	import { ask, type Answer } from '../lib/api';
	import { byApp } from '../lib/connections';
	import { desk } from '../lib/desk.svelte';
	import { _, fill } from '../lib/i18n.svelte';
	import Connections from '../components/Connections.svelte';
	import Group from '../components/Group.svelte';
	import MoreButton from '../components/MoreButton.svelte';
	import Row from '../components/Row.svelte';
	import ShowRow from '../components/ShowRow.svelte';
	import Switch from '../components/Switch.svelte';

	/** connections: where the OS itself connects; sent: what went out lately. */
	let { connections = [], sent = null }: { connections?: Answer[]; sent?: Answer | null } = $props();
	let answer = $state<Answer | null>(null);
	let problem = $state('');
	/** Draws the switch again, as it was, when an admin cancels. */
	let redrawn = $state(0);
	const opened = $state<Record<string, boolean>>({});
	const allOff = $derived(!!answer?.all_offline);
	const appsOff = $derived(!!answer?.apps_offline);

	async function load(): Promise<void> {
		try {
			answer = await ask('internet');
		} catch (e) {
			problem = (e as Error).message;
		}
	}

	async function change(fields: Record<string, unknown>): Promise<void> {
		try {
			answer = await ask('internet-set', fields);
		} catch {
			await load();
		}
	}

	/** Off at once; on only when sure: it also stops the fixes and remote access. */
	function everythingOffline(on: boolean): void {
		if (!on) return void change({ action: 'all-offline', on });
		desk.confirm({
			title: _('Turn on Everything offline?'),
			text: _('Security fixes, remote access and emailed sign-in codes stop. You can turn it off again only at home.'),
			button: _('Turn on'), password: false,
			action: () => ask('internet-set', { action: 'all-offline', on }),
			done: (a) => (answer = a as Answer),
			cancelled: () => redrawn++
		});
	}

	void load();
</script>

{#if problem}<p class="error">{problem}</p>{/if}
{#if answer}
	<Group title={_('Internet access')} icon="globe">
		<Row big icon="app" title={_('Apps offline')} sub={_('Security fixes still work.')}>
			{#snippet ends()}<Switch on={appsOff} disabled={allOff} changed={(on) => change({ action: 'apps-offline', on })} label={_('Apps offline')} />{/snippet}
		</Row>
		<Row big icon="globe" title={_('Everything offline')} sub={_('Stops security fixes too.')}>
			{#snippet ends()}
				{#key redrawn}<Switch on={allOff} changed={everythingOffline} label={_('Everything offline')} />{/key}
			{/snippet}
		</Row>
		{#if (answer.declared ?? []).length}
			<ShowRow icon="app" title={_('App connections')} count={answer.declared.length}>
				{#snippet listed()}
				{#each answer?.declared ?? [] as d (d.id)}
					<Row icon="globe" iconPx={26} title={d.name ?? ''}>
						{#snippet ends()}
							{#if d.optional}
								<Switch on={!d.off && !allOff && !appsOff} disabled={allOff || appsOff} changed={(on) => change({ action: on ? 'allow' : 'stop', name: d.id })} label={d.name} />
							{:else}
								<span class="row-value">{d.allowed ? _('Allowed') : _('Blocked')}</span>
							{/if}
							<MoreButton bind:open={opened[d.id]} />
						{/snippet}
						{#snippet below()}
							{#if opened[d.id]}
								<div class="details">
									{#if d.feature}<span class="row-sub">{fill(_('For: {feature}'), { feature: d.feature })}</span>{/if}
									<span class="row-sub">{fill(_('What is sent: {what}'), { what: d.what ?? '' })}</span>
									{#if d.why}<span class="row-sub">{fill(_('Why: {why}'), { why: d.why })}</span>{/if}
									{#if d.when}<span class="row-sub">{fill(_('When: {when}'), { when: d.when })}</span>{/if}
								</div>
							{/if}
						{/snippet}
					</Row>
				{/each}
				{/snippet}
			</ShowRow>
		{/if}
		<ShowRow icon="package" title={_('Sent out by the OS')} count={connections.length}>
			{#snippet listed()}
				{#each connections as c, i (i)}
					<Row icon={c.icon || 'package'} iconPx={26} title={c.title || c.host}>
						{#snippet ends()}<MoreButton bind:open={opened[`os ${i}`]} />{/snippet}
						{#snippet below()}
							{#if opened[`os ${i}`]}
								<div class="details">
									{#if c.what}<span class="row-sub">{c.what}</span>{/if}
									<span class="row-sub">{fill(_('Address: {host}'), { host: c.host ?? '' })}</span>
									{#if c.when}<span class="row-sub">{fill(_('When: {when}'), { when: _(c.when) })}</span>{/if}
								</div>
							{/if}
						{/snippet}
					</Row>
				{/each}
			{/snippet}
		</ShowRow>
		{#if sent}
			<ShowRow icon="send" title={fill(_('Sent in the last {days} days'), { days: sent.days ?? 7 })} count={byApp(sent.connections ?? []).length}>
				{#snippet listed()}<Connections listed={sent?.connections ?? []} />{/snippet}
			</ShowRow>
		{/if}
		<ShowRow icon="firewall" title={fill(_('Blocked in the last {days} days'), { days: answer.days ?? 7 })} count={byApp(answer.blocked ?? []).length}>
			{#snippet listed()}<Connections listed={answer?.blocked ?? []} />{/snippet}
		</ShowRow>
	</Group>
{/if}
