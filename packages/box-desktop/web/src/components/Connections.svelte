<script lang="ts">
	// Connections the firewall counted, by app: where to, how often and when
	// last, on one line (Security: sent, and blocked). The first few; the rest
	// when asked.
	import type { Answer } from '../lib/api';
	import { when } from '../lib/format';
	import { _, _n, fill } from '../lib/i18n.svelte';
	import Row from './Row.svelte';
	import Wide from './Wide.svelte';

	const FIRST = 5;

	let { listed = [] }: { listed?: Answer[] } = $props();
	let all = $state(false);
	const shown = $derived(all ? listed : listed.slice(0, FIRST));
</script>

{#each shown as c, i (i)}
	{const times = $derived(c.count ?? 0)}
	<Row icon="globe" iconPx={26} title={c.who || c.account || ''}
		sub={[c.destination, _n(times, '{n} time', '{n} times'), c.last ? when(c.last) : ''].filter(Boolean).join(' · ')} />
{/each}
{#if !listed.length}<Row title={_('Nothing')} />{/if}
{#if listed.length > FIRST}
	<Wide>
		<div class="row-end">
			<button aria-expanded={all} onclick={() => (all = !all)}>{all ? _('Show less') : fill(_('Show all ({n})'), { n: listed.length })}</button>
		</div>
	</Wide>
{/if}
