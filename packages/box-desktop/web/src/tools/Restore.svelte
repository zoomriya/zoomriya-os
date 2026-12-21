<script lang="ts">
	// Control Panel › Restore & Reset (tools.py's restore_points): from the
	// mildest fix to the most drastic: the OS as it was before an update,
	// updates a restore holds back, the system as it left the factory, then
	// erasing everything.
	import { ask, type Answer } from '../lib/api';
	import { desk } from '../lib/desk.svelte';
	import { when } from '../lib/format';
	import { _, fill } from '../lib/i18n.svelte';
	import Group from '../components/Group.svelte';
	import Icon from '../components/Icon.svelte';
	import Row from '../components/Row.svelte';

	let { shown = true }: { shown?: boolean } = $props();
	let points = $state<Answer[]>([]);
	let held = $state<Answer[]>([]);
	let problem = $state('');
	// How each kind of restore point is worded: its tag and what it's from.
	const kinds = $derived<Record<string, [string, string]>>({
		'before-update': [_('before update'), _('Update')], 'after-update': [_('after update'), _('Update')],
		'before-restore': [_('before restore'), _('Restore')], factory: [_('factory'), _('As it left the factory')]
	});

	ask('restore-point-list').then((a) => (points = [...(a.restore_points ?? [])].reverse())).catch((e) => (problem = e.message));
	ask('held').then((a) => (held = a.held ?? [])).catch(() => {});

	function restore(point: Answer): void {
		desk.confirm({
			title: _('Restore the OS?'),
			text: fill(_('The next restart restores the OS to {time} ({what}). Family files stay.'),
				{ time: when(point.date ?? ''), what: point.description ?? '' }),
			button: _('Restore'),
			action: (password) => ask('restore-point-restore', { number: point.number }, password),
			done: () => desk.restartNow()
		});
	}

	function remove(point: Answer): void {
		desk.confirm({
			title: _('Delete this restore point?'),
			text: fill(_("You won't be able to restore the OS to {time}. Your files stay."), { time: when(point.date ?? '') }),
			button: _('Delete'), password: false,
			action: () => ask('restore-point-delete', { number: point.number }),
			done: () => (points = points.filter((p) => p.number !== point.number))
		});
	}

	function letUpdate(item: Answer): void {
		desk.confirm({
			title: _('Update now?'),
			text: fill(_("{package} gets its latest fix now, even if it is {taken}."),
				{ package: item.package ?? '', taken: item.taken_back ?? '' }),
			button: _('Update now'),
			action: async (password) => {
				// Lifts the hold, then installs the security fixes at once.
				const answer = await ask('held-release', { package: item.package }, password);
				await ask('security-check-now').catch(() => {});
				return answer;
			},
			done: () => (held = held.filter((h) => h !== item))
		});
	}

	function resetSystem(): void {
		desk.confirm({
			title: _('Reset the system?'), text: _('On restart, the system is like new. Apps and data stay.'),
			button: _('Reset'), action: (password) => ask('factory-reset', { level: 'system' }, password), done: () => desk.restartNow()
		});
	}

	function eraseEverything(): void {
		desk.confirm({
			title: _('Erase everything?'),
			text: _("On restart, every app, account, photo and message is deleted for good. Enter the setup code and your password."),
			button: _('Erase everything'), extra: _('Setup code, like ABCD-EFGH'),
			action: (password, code) => ask('factory-reset', { level: 'everything', setup_code: code }, password),
			done: () => desk.restartNow()
		});
	}
</script>

<div class="settings">
	<Group title={_('Restore points')} lead={_('Your files stay.')} note={_("The factory and latest restore points can't be deleted.")} icon="calendar-clock">
		{#each points as point (point.number)}
			{const [tag, made] = $derived(kinds[point.kind ?? ''] ?? ['', point.description ?? ''])}
			<Row big icon={point.kind === 'factory' ? 'factory' : 'restore-point'} title={when(point.date ?? '')} sub={made} {tag}>
				{#snippet ends()}
					<button onclick={() => restore(point)}>{_('Restore')}</button>
					{#if point.kept === false}
						<button title={_('Delete')} aria-label={fill(_('Delete {name}'), { name: when(point.date ?? '') })} onclick={() => remove(point)}><Icon name="trash" px={16} role="muted" /></button>
					{/if}
				{/snippet}
			</Row>
		{/each}
	</Group>
	{#if problem}<p class="error">{problem}</p>{/if}
	{#if held.length}
		<Group title={_('Updates on hold')} icon="held">
			{#each held as item (item.package)}
				<Row big icon="package" title={item.package ?? ''}
					sub={fill(_('On {version}. Skipping {taken}.'), { version: item.version ?? '', taken: item.taken_back ?? '' })}>
					{#snippet ends()}<button onclick={() => letUpdate(item)}>{_('Update now')}</button>{/snippet}
				</Row>
			{/each}
		</Group>
	{/if}
	<Group title={_('Reset')} icon="reset">
		<Row big icon="reset" title={_('System reset')}
			sub={_('Makes the OS like new, then updates it. Your data stays.')}>
			{#snippet ends()}<button onclick={resetSystem}>{_('Reset the system')}</button>{/snippet}
		</Row>
	</Group>
	<Group title={_('Erase everything')} icon="erase">
		<Row big icon="erase" title={_('Factory reset')} sub={_('Deletes everything. Needs the setup code.')}>
			{#snippet ends()}<button class="danger with-icon" onclick={eraseEverything}><Icon name="trash" px={18} role="white" />{_('Erase everything')}</button>{/snippet}
		</Row>
	</Group>
</div>
