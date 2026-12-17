<script lang="ts">
	// The backup key, to print or write down (Storage Manager › Backups): it
	// opens every backup on the drive, on this box or a new one.
	import { _ } from '../lib/i18n.svelte';
	import Sheet from '../components/Sheet.svelte';

	let { key, close }: { key: string; close: () => void } = $props();

	function print(): void {
		const page = window.open('', '_blank', 'width=640,height=480');
		if (!page) return;
		const title = _('ZOOMRIYA backup key');
		const words = _('Keep it with your papers, away from the backup drive. A new box needs it to bring everything back.');
		page.document.title = title;
		const body = page.document.body;
		body.style.fontFamily = 'sans-serif';
		body.style.padding = '48px';
		for (const [tag, text, css] of [
			['h1', title, 'font-size:22px'],
			['p', key, 'font:bold 28px monospace;letter-spacing:0.08em;margin:32px 0'],
			['p', words, 'font-size:14px;max-width:440px'],
			['p', new Date().toLocaleDateString(), 'font-size:12px;color:#555']
		]) {
			const el = page.document.createElement(tag);
			el.textContent = text;
			el.setAttribute('style', css);
			body.appendChild(el);
		}
		page.focus();
		page.print();
	}
</script>

<Sheet title={_('Your backup key')} {close}>
	<p class="lead">{_('Print it or write it down. Keep it away from the drive. You can show it here again.')}</p>
	<p class="mono" style:font-size="26px" style:text-align="center" style:margin="24px 0" style:user-select="all">{key}</p>
	<div class="row-end">
		<button onclick={print}>{_('Print')}</button>
		<button class="primary" onclick={close}>{_("I've kept it")}</button>
	</div>
</Sheet>
