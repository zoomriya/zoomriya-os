<script lang="ts">
	// Add a laptop (zoomriya-connect, docs/direct-plus.md §6 and §10): a short
	// code to type into the ZOOMRIYA laptop app, at home. Laptops often have
	// no camera, so it's a code, not a QR code. The app finds the box on the
	// home network itself. The code works once, for ten minutes, with three
	// tries; the sheet closes by itself when the laptop is paired.
	import { onDestroy } from 'svelte';
	import { _, _n, fill } from '../lib/i18n.svelte';
	import Password from '../components/Password.svelte';
	import Sheet from '../components/Sheet.svelte';
	import { deviceWords, devices, laptopPairing, stopPairing } from './devices';

	let { done, close }: { done: () => void; close: () => void } = $props();
	let name = $state('');
	let password = $state('');
	let busy = $state(false);
	let code = $state('');
	let left = $state(0);
	let problem = $state('');
	let paired = $state('');
	let known = new Set<string>();
	let tick: ReturnType<typeof setInterval> | undefined;

	async function show(): Promise<void> {
		if (busy) return;
		busy = true;
		problem = '';
		try {
			known = new Set((await devices()).map((d) => d.id));
			const p = await laptopPairing(name.trim(), password);
			code = p.code;
			left = p.expires_in;
			clearInterval(tick);
			tick = setInterval(watch, 2000);
		} catch (e) {
			problem = deviceWords(e);
		} finally {
			password = '';
			busy = false;
		}
	}

	async function watch(): Promise<void> {
		left = Math.max(0, left - 2);
		if (left === 0) {
			clearInterval(tick);
			code = '';
			return;
		}
		try {
			const added = (await devices()).find((d) => !known.has(d.id));
			if (added) {
				clearInterval(tick);
				code = '';
				paired = added.name;
				done();
			}
		} catch {
			/* try again in a moment */
		}
	}

	function finish(): void {
		clearInterval(tick);
		if (code) void stopPairing().catch(() => {});
		close();
	}

	onDestroy(() => clearInterval(tick));
	const minutes = $derived(Math.ceil(left / 60));
</script>

<Sheet title={_('Add a laptop')} close={finish} width={520}>
	{#if paired}
		<p class="lead">{fill(_('{name} is paired. Choose Open ZOOMRIYA in the app on the laptop.'), { name: paired })}</p>
		<div class="row-end"><button class="primary" onclick={finish}>{_('Done')}</button></div>
	{:else if code}
		<p class="lead">{_('In the ZOOMRIYA app on the laptop, choose Pair with a box and enter this code.')}</p>
		<div class="pair"><span class="value code selectable">{code}</span></div>
		<p class="row-sub">{_n(minutes, 'This code works once, for {n} more minute.', 'This code works once, for {n} more minutes.')}</p>
		<div class="row-end"><button onclick={finish}>{_('Cancel')}</button></div>
	{:else}
		<p class="lead">{_('Pair each laptop once, at home. It needs the ZOOMRIYA app.')}</p>
		<!-- svelte-ignore a11y_autofocus -->
		<input type="text" bind:value={name} placeholder={_("Laptop's name, like Anna's laptop")} aria-label={_("Laptop's name, like Anna's laptop")} autofocus />
		<Password bind:value={password} placeholder={_('Your password')} enter={show} />
		{#if problem}<p class="error" role="alert">{problem}</p>{/if}
		<div class="row-end"><button class="primary" onclick={show} disabled={busy}>{_('Show the code')}</button></div>
	{/if}
</Sheet>

<style>
	.pair { display: flex; justify-content: center; }
	.value { font-weight: var(--zr-font-weight-semibold); }
	.code { font-family: ui-monospace, Menlo, monospace; font-size: 26px; letter-spacing: 0.12em; }
</style>
