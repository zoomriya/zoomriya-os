<script lang="ts">
	// The ZOOMRIYA logo as the apps draw it: the letters (or the infinity's
	// loops) in the text's colour, the swoosh in its own blue-to-cyan.
	let { mark = false, height }: { mark?: boolean; height: number } = $props();
	// The images' own sizes: the wordmark 1262 × 162, the mark 736 × 383.
	const width = $derived(Math.round(height * (mark ? 736 / 383 : 1262 / 162)));
	// Copies made smaller ahead of time (name-<height>.png), so small logos
	// stay smooth: the browser shrinking the big image 25 times over leaves
	// jagged edges, worst on the box's own screen, which draws in software.
	// The smallest copy at least as tall as the drawn pixels; else the big one.
	const ready = $derived(mark ? [14, 28, 42, 52, 104, 156] : [22, 44, 66]);
	const pixels = $derived(Math.ceil(height * (typeof window === 'undefined' ? 1 : window.devicePixelRatio || 1)));
	const size = $derived(ready.find((h) => h >= pixels));
	const file = (name: string) => `/logo/${name}${size ? `-${size}` : ''}.png`;
	const shape = $derived(file(mark ? 'mark-loops' : 'wordmark-letters'));
	const swoosh = $derived(file(mark ? 'mark-swoosh' : 'wordmark-swoosh'));
</script>

<span class="logo" style:width="{width}px" style:height="{height}px" role="img" aria-label="ZOOMRIYA">
	<span class="letters" style:mask-image="url({shape})" style:-webkit-mask-image="url({shape})"></span>
	<img src={swoosh} alt="" />
</span>
