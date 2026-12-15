<script lang="ts">
	// The terminal on the box's screen (design §7.1, the agent's console): its
	// own password, typed twice, then the admin's password again to turn it on
	// (or to change it).
	import { ask } from '../lib/api';
	import { desk } from '../lib/desk.svelte';
	import { _, fill } from '../lib/i18n.svelte';
	import Password from '../components/Password.svelte';
	import Sheet from '../components/Sheet.svelte';

	let { changing = false, done, close }: { changing?: boolean; done: () => void; close: () => void } = $props();
	let password = $state('');
	let again = $state('');
	let problem = $state('');

	function go(): void {
		if ([...password].length < 8) {
			problem = _('At least 8 characters.');
			return;
		}
		if (password.includes(':')) {
			problem = _('No colons (:) in this password.');
			return;
		}
		if (password !== again) {
			problem = _("The two passwords aren't the same.");
			return;
		}
		const chosen = password;
		close();
		desk.confirm({
			title: changing ? _('Change the terminal password?') : _('Turn on the terminal?'),
			text: _('Anyone at the box with this password gets full control of it.'),
			button: changing ? _('Change') : _('Turn on'),
			action: (mine) => ask('advanced-access', { action: 'console-on', password: chosen }, mine),
			done
		});
	}
</script>

<Sheet title={changing ? _('Change the terminal password') : _('Terminal password')} {close}>
	<p class="lead">{fill(_('You sign in at the box as {user} with this password. Use a new one, not your ZOOMRIYA ID password.'), { user: 'admin' })}</p>
	<Password bind:value={password} placeholder={_('Terminal password')} autofocus autocomplete="new-password" />
	<Password bind:value={again} placeholder={_('Terminal password again')} autocomplete="new-password" enter={go} />
	{#if problem}<p class="error" role="alert">{problem}</p>{/if}
	<div class="row-end"><button class="primary" onclick={go}>{_('Next')}</button></div>
</Sheet>
