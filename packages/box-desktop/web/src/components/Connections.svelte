<script lang="ts">
	// Connections the firewall counted (Security: sent, and blocked), under a
	// Show button: each app once, with how often and when last; its addresses
	// under its arrow.
	import type { Answer } from '../lib/api';
	import { byApp } from '../lib/connections';
	import { when } from '../lib/format';
	import { _, _n } from '../lib/i18n.svelte';
	import MoreButton from './MoreButton.svelte';
	import Row from './Row.svelte';

	let { listed = [] }: { listed?: Answer[] } = $props();
	const opened = $state<Record<string, boolean>>({});
</script>

{#each byApp(listed) as app (app.who)}
	<Row icon="globe" iconPx={26} title={app.who}
		sub={[_n(app.count, '{n} time', '{n} times'), app.last ? when(app.last) : ''].filter(Boolean).join(' · ')}>
		{#snippet ends()}<MoreButton bind:open={opened[app.who]} />{/snippet}
		{#snippet below()}
			{#if opened[app.who]}
				<div class="details">
					{#each app.to as c, i (i)}
						<span class="row-sub selectable">{[c.destination, _n(c.count ?? 0, '{n} time', '{n} times'), c.last ? when(c.last) : ''].filter(Boolean).join(' · ')}</span>
					{/each}
				</div>
			{/if}
		{/snippet}
	</Row>
{/each}
{#if !listed.length}<Row title={_('Nothing')} />{/if}
