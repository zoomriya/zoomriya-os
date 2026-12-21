<script lang="ts">
	// The arrow that opens a row's details under it.
	import { _ } from '../lib/i18n.svelte';
	import Icon from './Icon.svelte';

	let { open = $bindable() }: { open?: boolean } = $props();
</script>

<button class="bar-button" title={_('Details')} aria-label={_('Details')} aria-expanded={!!open} onclick={() => (open = !open)}>
	<Icon name={open ? 'chevron-up' : 'chevron-down'} px={18} role="muted" />
</button>
