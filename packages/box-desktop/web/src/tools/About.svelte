<script lang="ts">
	// Control Panel › System Info (control.py's cp_about): the box, General Settings'
	// address to open on a phone, and what the box is made of and runs.
	import { ask, get, type Answer } from '../lib/api';
	import { desk } from '../lib/desk.svelte';
	import { duration, size } from '../lib/format';
	import { _, fill, lang } from '../lib/i18n.svelte';
	import { updatesUntil } from '../lib/support';
	import Group from '../components/Group.svelte';
	import Logo from '../components/Logo.svelte';
	import Row from '../components/Row.svelte';
	import { openElsewhere } from '../pages/elsewhere';

	let { shown = true }: { shown?: boolean } = $props();
	let listed = $state<[string, string, string][]>([]);
	let details = $state<[string, string, string][]>([]);
	let problem = $state('');
	// Where the box's own information comes from, said here once (the family
	// apps' sources: General Settings › Data sources).
	const credit = $derived((lang() === 'fr' ? desk.weather.credit?.fr : '') || desk.weather.credit?.en || '');
	const address = $derived(desk.boxName ? `https://${desk.boxName}/` : '');

	async function load(): Promise<void> {
		const [status, resources, storage, info] = await Promise.all([ask('status'), ask('resources'), ask('storage'), get<Answer>('/api/info')]);
		const temps = (resources.temperatures ?? []).map((t: Answer) => t.celsius).filter((c: unknown) => c != null) as number[];
		const used = resources.memory_used_bytes ?? 0, total = resources.memory_total_bytes ?? 0;
		const disks = [fill(_('{size} for the box'), { size: size(storage.system?.size_bytes ?? 0) })];
		if (storage.library?.size_bytes) disks.push(fill(_('{size} library'), { size: size(storage.library.size_bytes) }));
		listed = [
			[_('Name'), desk.boxName || _('Unknown'), 'tag'],
			[_('Model'), status.model ?? '', 'box'],
			[_('Serial number'), status.serial ?? '', 'barcode'],
			[_('System'), `${status.os ?? ''} (${status.image_version ?? ''})`, 'layers'],
			[_('Security fixes'), updatesUntil(status), 'updates'],
			[_('Processor'), info.processor ?? '', 'cpu'],
			[_('Memory'), total ? fill(_('{used} of {total} in use'), { used: size(used), total: size(total) }) : _('Unknown'), 'memory'],
			[_('Disk'), disks.join(' + '), 'disk'],
			[_('Temperature'), temps.length ? `${Math.max(...temps).toFixed(0)} °C` : _('No sensor'), 'thermometer'],
			[_('Uptime'), duration(status.uptime_seconds ?? 0), 'maintenance']
		];
		details = [
			// A plain fact, the one place on screen that names it (no logo, no claim of approval).
			[_('Base'), status.debian ? `Debian ${status.debian}` : _('Unknown'), 'layers'],
			[_('Factory image'), status.image_version ?? '', 'factory'], [_('Kernel'), status.kernel ?? '', 'cpu']
		];
	}

	void load().catch((e) => (problem = e.message));
</script>

<div class="settings">
	<div style:display="flex" style:flex-direction="column" style:align-items="center" style:gap="8px">
		<Logo mark height={52} />
		<span class="about-name">{desk.boxName || 'ZOOMRIYA Box'}</span>
	</div>
	<Group>
		<Row big icon="phone" title={_('General Settings')} sub={address}>
			{#snippet ends()}<button class="primary" onclick={() => openElsewhere(_('General Settings'), address || `https://${location.hostname}/`)}>{_('Open on a phone')}</button>{/snippet}
		</Row>
	</Group>
	{#if listed.length}
		<Group>
			{#each listed.filter(([, said]) => said) as [caption, said, icon] (caption)}
				<Row big {icon} title={caption}>{#snippet ends()}<span class="row-value">{said}</span>{/snippet}</Row>
			{/each}
		</Group>
		<Group title={_('Details')} icon="info">
			{#each details as [caption, said, icon] (caption)}
				<Row big {icon} title={caption}>{#snippet ends()}<span class="row-value">{said}</span>{/snippet}</Row>
			{/each}
		</Group>
		<Group title={_('Data sources')} icon="info">
			{#if credit}<Row big icon="weather-partly" title={_('Weather')} sub={credit} />{/if}
			<Row big icon="pin" title={_('Town names')} sub={_('Place names from GeoNames (CC BY 4.0), shortened.')} />
		</Group>
	{/if}
	{#if problem}<p class="error">{problem}</p>{/if}
</div>
