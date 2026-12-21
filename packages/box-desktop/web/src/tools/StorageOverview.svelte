<script lang="ts">
	// Storage Manager › Overview (tools.py's storage_overview): the library and
	// its check, and the box's own disk. What takes its space is in Space.
	import { ask, type Answer } from '../lib/api';
	import { size } from '../lib/format';
	import { _, _n, fill } from '../lib/i18n.svelte';
	import { driveHealth } from '../lib/words';
	import Meter from '../components/Meter.svelte';
	import LibraryCheck from './LibraryCheck.svelte';

	let { shown = true }: { shown?: boolean } = $props();
	let storage = $state<Answer | null>(null);
	let drives = $state<Answer[]>([]);
	let problem = $state('');

	Promise.all([ask('storage'), ask('disk-health')])
		.then(([s, h]) => { storage = s; drives = h.drives ?? []; })
		.catch((e) => (problem = e.message));

	const library = $derived(storage?.library ?? {});
	const libraryState = $derived.by(() => {
		// The library's drives only, the worst of them: not a USB stick plugged in.
		const names = (library.drives ?? []).map((d: Answer) => String(d.name ?? '').replace(/^\/dev\//, ''));
		const states = drives.filter((d) => names.includes(d.name)).map((d) => d.health);
		return ['replace-now', 'check-soon', 'unknown', 'healthy'].find((s) => states.includes(s)) ?? 'unknown';
	});
	const systemState = $derived(drives.find((d) => d.system)?.health ?? 'unknown');
</script>

{#snippet space(title: string, sub: string, part: Answer, state: string, kind: string)}
	{const [colour, words] = $derived(driveHealth(state))}
	{const total = $derived(part.size_bytes ?? 0)}
	{const used = $derived(part.used_bytes ?? 0)}
	<div style:display="flex" style:flex-direction="column" style:gap="8px">
		<div class="row-between">
			<div class="grow" style:display="flex" style:flex-direction="column">
				<span class="page-title">{title}</span>
				<span class="lead">{sub}</span>
			</div>
			<span class="badge {colour}">{_(words)}</span>
		</div>
		<div class="row-between">
			<span class="fact grow">{fill(_('{size} used'), { size: size(used) })}</span>
			<span class="fact-name">{fill(_('{free} free of {total}'), { free: size(part.free_bytes ?? 0), total: size(total) })}</span>
		</div>
		<Meter fraction={total ? used / total : 0} {kind} />
	</div>
{/snippet}

<div style:display="flex" style:flex-direction="column" style:gap="36px">
	{#if problem}<p class="error">{problem}</p>{/if}
	{#if storage}
		{#if library.path}
			<section class="part">
				{@render space(_('Library'), library.mirror ? _n((library.drives ?? []).length, '{n} drive', '{n} drives, each a copy of the other')
					: (library.drives ?? []).map((d: Answer) => d.name ?? '').join(', '), library, libraryState, 'library')}
				<LibraryCheck check={library.check ?? {}} mirror={!!library.mirror} />
			</section>
		{/if}
		<section class="part">
			{@render space(_("The box's own disk"), _('The OS, the apps and their data'), storage.system ?? {}, systemState, 'system')}
		</section>
	{/if}
</div>

<style>
	/* The library, and the box's own disk: each with its own things close by. */
	.part { display: flex; flex-direction: column; gap: 16px; }
</style>
