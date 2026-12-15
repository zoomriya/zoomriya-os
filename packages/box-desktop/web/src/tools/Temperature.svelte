<script lang="ts">
	// Resource Monitor › Temperature (tools.py's temperatures): each sensor and fan, every five seconds.
	import { onDestroy } from 'svelte';
	import { ask, type Answer } from '../lib/api';
	import { _, N_ } from '../lib/i18n.svelte';

	let { shown = true }: { shown?: boolean } = $props();
	let answer = $state<Answer | null>(null);
	const tick = () => ask('resources').then((a) => (answer = a)).catch(() => {});
	void tick();
	const timer = setInterval(tick, 5000);
	onDestroy(() => clearInterval(timer));
	const temps = $derived((answer?.temperatures ?? []) as Answer[]);
	const fans = $derived((answer?.fans ?? []) as Answer[]);
	// The chips' own labels (Tctl, edge, temp1) mean nothing to a family:
	// known chips get the part's name, numbered when there are two (two
	// memory sticks); an unknown chip keeps its label.
	const parts: Record<string, string> = {
		k10temp: N_('Processor'), zenpower: N_('Processor'), coretemp: N_('Processor'),
		amdgpu: N_('Graphics'), radeon: N_('Graphics'), i915: N_('Graphics'), xe: N_('Graphics'),
		spd5118: N_('Memory'), jc42: N_('Memory'), acpitz: N_('Motherboard'),
	};
	const names = $derived.by(() => {
		const part = (s: Answer) => parts[s.sensor as string];
		const count = (name: string) => temps.filter((s) => part(s) === name).length;
		const seen: Record<string, number> = {};
		return temps.map((s) => {
			const name = part(s);
			if (!name) return (s.label || s.sensor || '') as string;
			seen[name] = (seen[name] ?? 0) + 1;
			return count(name) > 1 ? `${_(name)} ${seen[name]}` : _(name);
		});
	});
</script>

<div style:display="flex" style:flex-direction="column" style:gap="10px">
	<span class="page-title">{_('Temperature')}</span>
	{#if answer}
		<div class="facts">
			{#if !temps.length && !fans.length}<span class="lead" style:grid-column="1 / -1">{_('This box reports no sensors.')}</span>{/if}
			{#each temps as sensor, i (i)}
				<span class="fact-name">{names[i]}</span>
				<span class="fact" class:warn-text={(sensor.celsius ?? 0) >= 80} class:ok-text={(sensor.celsius ?? 0) < 80}>{Number(sensor.celsius ?? 0).toFixed(0)} °C</span>
			{/each}
			{#each fans as fan, i (i)}
				<span class="fact-name">{fan.label || fan.sensor || _('Fan')}</span>
				<span class="fact">{fan.rpm ?? 0} rpm</span>
			{/each}
		</div>
	{/if}
</div>
