<script lang="ts">
	// The box's background under a card, blurred and tinted (sign-in, the lock
	// screen). It is drawn inside the card, not with backdrop-filter, so it
	// shows on the box's own screen too, where WebKit draws in software and
	// backdrop-filter does nothing. The copy is screen-sized and moved by the
	// card's place on the screen, so it lines up with the background behind.
	import { onMount } from 'svelte';
	import { desk } from '../lib/desk.svelte';
	import { backgroundStyle } from '../lib/look';

	let box: HTMLDivElement;
	let left = $state(0);
	let top = $state(0);

	onMount(() => {
		const card = box.parentElement!;
		const place = () => {
			const r = box.getBoundingClientRect();
			left = -r.left;
			top = -r.top;
		};
		place();
		const seen = new ResizeObserver(place);
		seen.observe(card);
		seen.observe(document.documentElement);
		// The card rises in when shown, and scrolls on small screens.
		card.addEventListener('animationend', place);
		window.addEventListener('resize', place);
		window.addEventListener('scroll', place, true);
		return () => {
			seen.disconnect();
			card.removeEventListener('animationend', place);
			window.removeEventListener('resize', place);
			window.removeEventListener('scroll', place, true);
		};
	});
</script>

<div class="card-blur" aria-hidden="true" bind:this={box}>
	<div style:left="{left}px" style:top="{top}px" style={backgroundStyle(desk.box.background, desk.hasPicture, desk.pictureStamp)}></div>
</div>
