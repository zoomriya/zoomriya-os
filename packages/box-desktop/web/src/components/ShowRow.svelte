<script lang="ts">
	// A row whose long part (a key, a fingerprint, a list) shows only when
	// asked, with its Show button: text goes under the row's title, listed
	// rows follow the row.
	import type { Snippet } from 'svelte';
	import { _ } from '../lib/i18n.svelte';
	import Row from './Row.svelte';

	let {
		title = '', sub = '', icon = '', big = true, count = null, ends: rowEnds, text, listed
	}: {
		title?: string; sub?: string; icon?: string; big?: boolean;
		/** How many are listed, said before they show. */
		count?: number | null;
		ends?: Snippet; text?: Snippet; listed?: Snippet;
	} = $props();
	let open = $state(false);
</script>

<Row {big} {icon} {title} {sub}>
	{#snippet ends()}
		{#if count !== null}<span class="row-value">{count}</span>{/if}
		<button aria-expanded={open} aria-label="{open ? _('Hide') : _('Show')}: {title}" onclick={() => (open = !open)}>{open ? _('Hide') : _('Show')}</button>
		{@render rowEnds?.()}
	{/snippet}
	{#snippet below()}
		{#if open && text}<div class="details">{@render text()}</div>{/if}
	{/snippet}
</Row>
{#if open && listed}<div class="rows shown-rows">{@render listed()}</div>{/if}
