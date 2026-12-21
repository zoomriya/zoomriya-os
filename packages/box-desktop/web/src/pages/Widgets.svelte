<script lang="ts">
	// The widgets down the right (app.py's widgets): Box health on its own, then
	// one card with a tab each for Space, CPU and memory, and Network (the tab
	// last shown is kept in the admin's prefs), all in the same glass.
	import { desk } from '../lib/desk.svelte';
	import { checked, duration, planned, rate, size } from '../lib/format';
	import { _, _n, fill } from '../lib/i18n.svelte';
	import { driveIsSick } from '../lib/words';
	import Badge from '../components/Badge.svelte';
	import Meter from '../components/Meter.svelte';
	import Rates from '../components/Rates.svelte';
	import Sparkline from '../components/Sparkline.svelte';

	const drives = $derived((desk.health.drives ?? []) as Record<string, unknown>[]);
	const sick = $derived(drives.filter((d) => driveIsSick(d.health)));
	// A restart the box does by itself at the maintenance hour asks nothing of anyone.
	const needs = $derived(!!sick.length);
	const rows = $derived.by(() => {
		const listed: [string, string, boolean][] = [
			[_('Drives'), sick.length ? _n(sick.length, '{n} needs attention', '{n} need attention') : _('All healthy'), !!sick.length],
			// Short, so a row never wraps: Control Panel › Security has the exact times.
			[_('Security fixes'), checked(desk.status.last_update_check ?? desk.status.last_security_update), false]
		];
		if (desk.status.restart_needed) listed.push([_('Restart'), planned(desk.status.restart_planned), false]);
		if (desk.status.advanced_access) listed.push([_('Advanced access'), _('On'), true]);
		return listed;
	});
	const library = $derived(desk.storage.library ?? {});
	const disk = $derived(library.path ? library : (desk.storage.system ?? {}));
	const total = $derived(Number(disk.size_bytes ?? 0));
	const used = $derived(Number(disk.used_bytes ?? 0));
	const res = $derived(desk.resources);
	const memTotal = $derived(Number(res.memory_total_bytes ?? 0));
	const memUsed = $derived(Number(res.memory_used_bytes ?? 0));
	const links = $derived(((desk.network.links ?? []) as Record<string, unknown>[]).filter((x) => x.kind === 'ethernet'));
	const link = $derived(links.find((x) => x.connected));
	const speed = $derived(Number(link?.speed_mbps ?? 0));
	const last = $derived(desk.netHistory[desk.netHistory.length - 1]);

	type Tab = 'space' | 'cpu' | 'network';
	const tabs = $derived<{ key: Tab; name: string; icon: string; shade: string }[]>([
		{ key: 'space', name: _('Space'), icon: 'disk', shade: 'cyan' },
		{ key: 'cpu', name: _('CPU'), icon: 'cpu', shade: 'indigo' },
		{ key: 'network', name: _('Network'), icon: 'ethernet', shade: 'green' }
	]);
	const tab = $derived<Tab>(tabs.some((t) => t.key === desk.prefs.widget_tab) ? desk.prefs.widget_tab : 'space');
	const tabButtons: HTMLButtonElement[] = [];

	function choose(key: Tab): void {
		if (desk.prefs.widget_tab === key) return;
		desk.prefs.widget_tab = key;
		desk.savePrefs();
	}

	/** The tab list's keys: left and right move along, Home and End to the ends. */
	function step(e: KeyboardEvent, i: number): void {
		const to = e.key === 'ArrowRight' ? (i + 1) % tabs.length : e.key === 'ArrowLeft' ? (i + tabs.length - 1) % tabs.length
			: e.key === 'Home' ? 0 : e.key === 'End' ? tabs.length - 1 : -1;
		if (to < 0) return;
		e.preventDefault();
		choose(tabs[to].key);
		tabButtons[to]?.focus();
	}
</script>

<aside class="widget-column" aria-label={_('Widgets')}>
	<!-- Box health: the box's state at a glance, always shown. -->
	<section class="widget">
		<div class="widget-head">
			<Badge name={needs ? 'alert' : 'box'} px={20} shade={needs ? 'orange' : 'blue'} />
			<span class="widget-title">{_('Box health')}</span>
			<span class="widget-aside">{desk.boxName.replace(/\.local$/, '')}</span>
		</div>
		<div style:display="flex" style:gap="12px" style:align-items="center">
			<Badge name={needs ? 'alert' : 'check'} px={40} role={needs ? 'warn' : 'ok'} />
			<div style:display="flex" style:flex-direction="column">
				<span class="widget-big">{desk.status.os ? (needs ? _('Needs attention') : _("No issues found")) : _('Checking the box…')}</span>
				{#if desk.status.os}
					<span class="widget-small">{fill(_('{os} · up {time}'), { os: desk.osName, time: duration(Number(desk.status.uptime_seconds ?? 0), true) })}</span>
				{/if}
			</div>
		</div>
		{#if desk.status.os}
			<div class="widget-rows">
				{#each rows as [name, value, warn] (name)}
					<span class="widget-small">{name}</span>
					<span class={['widget-value', { warn, ok: !warn }]}>{value}</span>
				{/each}
			</div>
		{/if}
	</section>

	<!-- Space, CPU and memory, and Network: one card, a tab each. The
	     card takes the tab's colour; every panel sits in the same place, so
	     the card keeps the tallest one's height and never jumps. -->
	<section class="widget">
		<div class="widget-tabs" role="tablist" aria-label={_('Widgets')}>
			{#each tabs as t, i (t.key)}
				<button bind:this={tabButtons[i]} class={['widget-tab', { on: t.key === tab }]} role="tab" id="widget-tab-{t.key}"
					aria-selected={t.key === tab} aria-controls="widget-panel-{t.key}" tabindex={t.key === tab ? 0 : -1}
					onclick={() => choose(t.key)} onkeydown={(e) => step(e, i)}>
					<Badge name={t.icon} px={16} shade={t.shade} />
					<span>{t.name}</span>
				</button>
			{/each}
		</div>

		<div class="widget-panels">
			<div class={['widget-panel', { shown: tab === 'space' }]} id="widget-panel-space" role="tabpanel"
				aria-labelledby="widget-tab-space" inert={tab !== 'space'}>
				<span class="widget-aside">{total ? `${((used / total) * 100).toFixed(0)}%` : ''}</span>
				<span class="widget-figure-line">
					{#if total}{@html fill(_('<b>{used}</b> <small>of {total} used</small>'), { used: size(used), total: size(total) })}{:else}–{/if}
				</span>
				<Meter fraction={total ? used / total : 0} kind="bar-space" />
				<span class="widget-small">
					{!library.path ? _("The box's own disk") : library.mirror ? _('Library mirrored') : _('Library')}
				</span>
			</div>

			<div class={['widget-panel', { shown: tab === 'cpu' }]} id="widget-panel-cpu" role="tabpanel"
				aria-labelledby="widget-tab-cpu" inert={tab !== 'cpu'}>
				<div style:display="flex" style:gap="10px" style:align-items="center">
					<div style:display="flex" style:flex-direction="column">
						<span class="widget-figure">{res.cpu_percent !== undefined ? `${Number(res.cpu_percent).toFixed(0)}%` : '–'}</span>
						<span class="widget-small">{_('CPU')}</span>
					</div>
					<div style:flex="1"><Sparkline points={desk.cpuHistory} /></div>
				</div>
				<div class="row-between">
					<span class="widget-small grow">{_('Memory')}</span>
					<span class="widget-small">{memTotal ? fill(_('{used} of {total}'), { used: size(memUsed), total: size(memTotal) }) : ''}</span>
				</div>
				<Meter fraction={memTotal ? memUsed / memTotal : 0} kind="bar-memory" />
			</div>

			<!-- Network: download and upload now, their last minutes, and the cable. -->
			<div class={['widget-panel widget-link', { shown: tab === 'network' }]} id="widget-panel-network" role="tabpanel"
				aria-labelledby="widget-tab-network" inert={tab !== 'network'} title={_('Open Resource Monitor')} tabindex="0"
				onclick={() => desk.openTool('resources')} onkeydown={(e) => e.key === 'Enter' && desk.openTool('resources')}>
				<span class="widget-aside">{link ? String((link.ipv4 as string[] | undefined)?.[0] ?? '').split('/')[0] : ''}</span>
				<div style:display="grid" style:grid-template-columns="1fr 1fr">
					{#each [['↓', last?.[0], _('Download'), 'down'], ['↑', last?.[1], _('Upload'), 'up']] as [arrow, value, words, which] (which)}
						<div style:display="flex" style:flex-direction="column">
							<span style:display="flex" style:gap="4px" style:align-items="baseline">
								<span class="rate-arrow {which}">{arrow}</span>
								<span class="widget-figure-line">{value === undefined ? '–' : rate(Number(value))}</span>
							</span>
							<span class="widget-small">{words}</span>
						</div>
					{/each}
				</div>
				<Rates history={desk.netHistory.slice(-40)} height={40} />
				<span class={['widget-value', { ok: !!link, warn: !link }]} style:text-align="left">
					{link ? (speed ? fill(_('Connected · {speed}'), { speed: speed >= 1000 ? `${speed / 1000} Gb/s` : `${speed} Mb/s` }) : _('Connected')) : _('Cable unplugged')}
				</span>
			</div>
		</div>
	</section>

</aside>

<style>
	.widget-tabs { display: flex; gap: 2px; padding: 3px; border-radius: 12px; background: var(--hover); }
	.widget-tab {
		flex: 1 1 auto; min-height: 30px; padding: 0 8px; border: none; border-radius: 9px; background: transparent;
		display: inline-flex; align-items: center; justify-content: center; gap: 6px;
		font-size: 12px; font-weight: var(--zr-font-weight-semibold); color: var(--text-secondary); white-space: nowrap;
		transition: background 140ms ease-out, color 140ms ease-out;
	}
	.widget-tab:hover { color: var(--text); }
	.widget-tab.on { background: var(--tab-active); color: var(--text); box-shadow: 0 0 0 0.5px var(--hairline), 0 1px 3px rgba(0, 0, 0, 0.12); }
	.widget-tab:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
	/* Every panel in one grid cell: the card is as tall as the tallest. */
	.widget-panels { display: grid; }
	.widget-panel { grid-area: 1 / 1; display: flex; flex-direction: column; gap: 8px; visibility: hidden; }
	.widget-panel.shown { visibility: visible; }
	.widget-panel > .widget-aside:empty { display: none; }
	.widget-panel.widget-link { border-radius: 12px; margin: -6px; padding: 6px; }
	.widget-panel.widget-link:hover { background: var(--hover); box-shadow: none; }
</style>
