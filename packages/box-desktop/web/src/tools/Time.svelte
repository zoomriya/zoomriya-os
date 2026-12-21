<script lang="ts">
	// Control Panel › Date and time (control.py's cp_time): the box's clock
	// (not this computer's), its time zone, and whether it is set from the
	// internet or by hand.
	import { onDestroy } from 'svelte';
	import { ask, get, type Answer } from '../lib/api';
	import { day, setZone } from '../lib/format';
	import { _ } from '../lib/i18n.svelte';
	import Dropdown from '../components/Dropdown.svelte';
	import Group from '../components/Group.svelte';
	import Row from '../components/Row.svelte';
	import Switch from '../components/Switch.svelte';

	let { shown = true }: { shown?: boolean } = $props();
	let zones = $state<string[]>([]);
	let picked = $state(-1);
	let synced = $state<boolean | null>(null);
	let done = $state('');
	let automatic = $state(true);
	/** How far the box's clock is from this browser's. */
	let ahead = $state(0);
	let tick = $state(Date.now());
	const now = $derived(new Date(tick + ahead).toISOString());
	let date = $state('');
	let time = $state('');
	const timer = setInterval(() => (tick = Date.now()), 5000);
	onDestroy(() => clearInterval(timer));
	const utc = (zone: string) => (['Etc/UTC', 'Etc/Universal', 'UCT'].includes(zone) ? 'UTC' : zone);

	async function load(): Promise<void> {
		const [listed, status] = await Promise.all([get<{ time_zones: string[] }>('/api/places'), ask('setup-status')]);
		zones = listed.time_zones;
		picked = zones.indexOf(utc(status.zone ?? 'UTC'));
		took(status);
	}

	function took(status: Answer): void {
		synced = !!status.clock_synced;
		automatic = status.clock_automatic !== false;
		tick = Date.now();
		ahead = status.now ? Date.parse(status.now) - tick : 0;
		// The box's local time, as its answer writes it.
		[date, time] = [String(status.now ?? '').slice(0, 10), String(status.now ?? '').slice(11, 16)];
	}

	async function setClock(on: boolean, at?: string): Promise<void> {
		try {
			await ask('clock-set', { on, ...(at ? { time: at } : {}) });
			done = at ? _('Saved.') : '';
		} catch (e) {
			done = (e as Error).message;
		}
		took(await ask('setup-status'));
	}

	async function choose(i: number): Promise<void> {
		try {
			await ask('time-zone-set', { zone: zones[i] });
			setZone(zones[i]);
			took(await ask('setup-status'));
			done = _('Saved.');
		} catch (e) {
			done = (e as Error).message;
		}
	}

	void load().catch((e) => (done = (e as Error).message));
</script>

<div class="settings">
	<Group title={_('Date and time')} icon="clock">
		<Row big icon="clock" title={_('Current time')}>
			{#snippet ends()}<span class="row-value" style:white-space="nowrap">{day(now, true)}</span>{/snippet}
		</Row>
		<Row big icon="globe" title={_('Time zone')}>
			{#snippet ends()}<Dropdown names={zones.map((z) => z.replaceAll('_', ' '))} bind:selected={picked} changed={choose} label={_('Time zone')} />{/snippet}
		</Row>
		<Row big icon="refresh" title={_('Set automatically')}
			sub={!automatic ? '' : synced ? _('From the internet.') : _('Syncs once the box is online.')}>
			{#snippet ends()}<Switch on={automatic} changed={(on) => setClock(on)} label={_('Set automatically')} />{/snippet}
		</Row>
		<Row big icon="calendar-clock" title={_('Set manually')}>
			{#snippet ends()}
				<input type="date" bind:value={date} disabled={automatic} aria-label={_('Date')} placeholder="2026-12-31" />
				<input type="time" bind:value={time} disabled={automatic} aria-label={_('Time')} placeholder="14:05" />
				<button class="primary" disabled={automatic || !date || !time} onclick={() => setClock(false, `${date}T${time.slice(0, 5)}`)}>{_('Set')}</button>
			{/snippet}
		</Row>
	</Group>
	{#if done}<span class="group-note">{done}</span>{/if}
</div>
