<script lang="ts">
	// Control Panel › Remote access: on or off, how the box is reached away
	// from home in one line, and the family's own name (zoomriya-connect
	// docs/direct-plus.md §4, §8 A). What makes it faster is in
	// docs/box-desktop-guide.md. Through box-desktopd to connectd
	// (connect.go); no ZOOMRIYA server is involved.
	import { onDestroy } from 'svelte';
	import { day } from '../lib/format';
	import { _, _n, fill } from '../lib/i18n.svelte';
	import Group from '../components/Group.svelte';
	import Row from '../components/Row.svelte';
	import ShowRow from '../components/ShowRow.svelte';
	import StatusTile from '../components/StatusTile.svelte';
	import Switch from '../components/Switch.svelte';
	import { desk } from '../lib/desk.svelte';
	import { deviceWords, iso, status as getStatus } from './devices';
	import OwnName from './OwnName.svelte';
	import {
		forgetNames, guests as getGuests, homeCase, names as getNames, setAway,
		type GuestsStatus, type NamesStatus, type RemoteStatus
	} from './remote';

	let { shown = true }: { shown?: boolean } = $props();
	let s = $state<RemoteStatus | null>(null);
	let own = $state<NamesStatus | null>(null);
	let guest = $state<GuestsStatus | null>(null);
	let problem = $state('');
	let copied = $state(false);
	/** Draws the switch again, as it was, when an admin cancels. */
	let redrawn = $state(0);

	async function load(): Promise<void> {
		try {
			s = (await getStatus()) as RemoteStatus;
			own = await getNames();
			guest = await getGuests();
			problem = '';
		} catch (e) {
			problem = deviceWords(e);
		}
	}

	/** Turning it on lets devices in from anywhere: the password again. */
	function change(on: boolean): void {
		if (!on) return void turnOff();
		desk.confirm({
			title: _('Turn on remote access?'),
			text: _('Paired phones and laptops can then use the box away from home.'),
			button: _('Turn on'),
			action: async (password) => {
				try {
					return await setAway(true, password);
				} catch (e) {
					throw new Error(deviceWords(e));
				}
			},
			done: () => void load(),
			cancelled: () => redrawn++
		});
	}

	async function turnOff(): Promise<void> {
		try {
			await setAway(false);
		} catch (e) {
			problem = deviceWords(e);
		}
		await load();
	}

	// The home's addresses change slowly.
	const tick = setInterval(() => shown && void load(), 30000);
	onDestroy(() => clearInterval(tick));
	void load();

	const kase = $derived(s ? homeCase(s) : null);

	function removeName(): void {
		desk.confirm({
			title: _('Stop using your own name?'),
			text: _('The box stops changing its records. The apps keep working.'),
			button: _('Stop'),
			action: async (password) => {
				try {
					return await forgetNames(password);
				} catch (e) {
					throw new Error(deviceWords(e));
				}
			},
			done: () => void load()
		});
	}

	async function copy(text: string): Promise<void> {
		try {
			await navigator.clipboard.writeText(text);
			copied = true;
			setTimeout(() => (copied = false), 3000);
		} catch {
			/* the words stay on screen to copy by hand */
		}
	}
</script>

<div class="settings">
	{#if s && kase}
		{#if kase === 'off'}
			<StatusTile icon="box" title={_('At home only')} words={_('Paired phones and laptops reach the box on the home network only.')} state="info" />
		{:else if kase === 'ipv6'}
			<StatusTile icon="shield" title={_('Reached directly over IPv6')} words={_('Full speed on networks with IPv6; a few seconds slower elsewhere.')} state="ok" />
		{:else}
			<StatusTile icon="shield" title={_('Remote access works')} words={_('Connecting can take a few seconds.')} state="ok" />
		{/if}

		<Group>
			<Row big icon="globe" title={_('Use the box away from home')}>
				{#snippet ends()}{#key redrawn}<Switch on={s!.away} changed={change} label={_('Use the box away from home')} />{/key}{/snippet}
			</Row>
			{#if s.away && guest?.web_listening}
				<Row icon="picture" title={_('Guest links')} sub={guest.web_introducers
					? _('Work from anywhere: photos go straight from the box to the guest')
					: _('Waiting for the internet')} />
			{/if}
		</Group>

		{#if s.away}
			<Group title={_('Your own name')} icon="globe">
				{#if own?.domain}
					<Row icon="globe" title={own.home ?? ''}
						sub={own.records.length ? own.records.join(', ') : _('No address that reaches the box yet')}>
						{#snippet ends()}<button onclick={removeName}>{_('Stop using it')}</button>{/snippet}
					</Row>
					<Row icon="lock" title={_('Certificate')}
						sub={own.certificate_days !== null
							? _n(own.certificate_days, 'Valid for {n} more day; renews automatically', 'Valid for {n} more days; renews automatically')
							: _('Being requested')} />
					{#if own.caa}
						<ShowRow big={false} icon="shield" title={_('Recommended: limit certificates to this box')}>
							{#snippet text()}
								<span class="row-sub">{fill(_('Add this CAA record to {domain}:'), { domain: own?.domain ?? '' })}</span>
								<div class="message">
									<p><code>{own?.caa}</code></p>
									<button onclick={() => copy(own!.caa!)}>{_('Copy')}</button>
								</div>
							{/snippet}
						</ShowRow>
					{/if}
					{#if guest?.door}
						<Row icon="picture" title={_('Guest links from outside')} sub={guest.door_reachable && guest.door_only_viewer !== false
							? fill(_('Open, checked from outside {date}: guests see the album viewer only'), { date: guest.checked_at ? day(iso(guest.checked_at), true) : '' })
							: guest.door_only_viewer === false
								? _('More than the album viewer answers from outside. Open Support Center.')
								: _('Not reachable from outside. Guests connect directly instead.')} />
					{/if}
					{#if own.strangers.length}
						<Row icon="alert" title={_('Certificates this box did not ask for')}
							sub={_('Someone got a certificate for your names. If not you, check who can change your DNS.')} />
						{#each own.strangers as stranger (stranger)}<p class="row-sub stranger">{stranger}</p>{/each}
					{/if}
					{#if own.problem}<p class="error">{own.problem}</p>{/if}
				{:else}
					<Row icon="globe" title={_('Use your own name')}
						sub={_('Needs a domain and a key from your DNS provider.')}>
						{#snippet ends()}<button onclick={() => desk.sheet(OwnName, { done: () => void load() })}>{_('Set up')}</button>{/snippet}
					</Row>
				{/if}
			</Group>
		{/if}
	{/if}
	{#if problem}<p class="error">{problem}</p>{/if}
</div>

<style>
	.stranger { padding: 0 16px; }
</style>
