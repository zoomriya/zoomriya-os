<script lang="ts">
	// Where this admin is signed in (ZOOMRIYA ID's app.sessions): browsers and
	// Box Desktop. Signing out of one works at once; the others stay signed in.
	import { del, get } from '../lib/api';
	import { day } from '../lib/format';
	import { _, fill } from '../lib/i18n.svelte';
	import { deviceName, type Device } from '../lib/people';
	import Group from '../components/Group.svelte';
	import Row from '../components/Row.svelte';
	import Sheet from '../components/Sheet.svelte';

	let { close }: { close: () => void } = $props();
	let devices = $state<Device[] | null>(null);
	let problem = $state('');
	let busy = $state(false);

	async function load(): Promise<void> {
		try {
			devices = await get<Device[]>('/api/me/sessions');
		} catch (e) {
			problem = (e as Error).message;
		}
	}

	function about(device: Device): string {
		const used = device.current ? _('This device') : fill(_('Last used {when}'), { when: day(device.last_used_at, true) });
		return device.address ? `${used} · ${device.address}` : used;
	}

	async function signOut(device: Device): Promise<void> {
		busy = true;
		problem = '';
		try {
			await del(`/api/me/sessions/${device.id}`, {});
		} catch (e) {
			problem = (e as Error).message;
		}
		await load();
		busy = false;
	}

	void load();
</script>

<Sheet title={_('Signed-in devices')} {close}>
	{#if devices}
		<Group>
			{#each devices as device (device.id)}
				<Row icon={['iPhone', 'iPad', 'Android'].includes(device.system ?? '') ? 'phone' : 'monitor'} title={deviceName(device)} sub={about(device)}>
					{#snippet ends()}
						{#if !device.current}
							<button onclick={() => signOut(device)} disabled={busy} aria-label={fill(_('Sign out {name}'), { name: deviceName(device) })}>{_('Sign out')}</button>
						{/if}
					{/snippet}
				</Row>
			{/each}
		</Group>
	{/if}
	{#if problem}<p class="error">{problem}</p>{/if}
</Sheet>
