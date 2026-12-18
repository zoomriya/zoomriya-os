<script lang="ts">
	// A dropdown, 170 to 220 px wide: one long name in the list (a country's)
	// doesn't stretch it. A chosen name that doesn't fit ends in … and shows
	// whole in the list and on hover.
	let {
		names, selected = $bindable(-1), changed, label = '', disabled = false
	}: { names: string[]; selected?: number; changed?: (i: number) => void; label?: string; disabled?: boolean } = $props();
</script>

<select class="dropdown" title={names[selected]} bind:value={selected} aria-label={label} {disabled} onchange={() => changed?.(Number(selected))}>
	{#if selected < 0}<option value={-1} disabled hidden></option>{/if}
	{#each names as name, i (i)}<option value={i}>{name}</option>{/each}
</select>
