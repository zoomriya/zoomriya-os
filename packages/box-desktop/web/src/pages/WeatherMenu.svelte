<script lang="ts">
	// The town's weather in the top bar (weather.md §7): its icon and the
	// temperature now; click for a dropdown with the details: any active
	// warning first, now, today and the next two days, the credit and when it
	// was fetched. Read from what zoomriya-weather keeps; Box Desktop never
	// asks a weather service.
	import { desk } from '../lib/desk.svelte';
	import { clockTime } from '../lib/format';
	import { _, fill, lang } from '../lib/i18n.svelte';
	import Badge from '../components/Badge.svelte';
	import Icon from '../components/Icon.svelte';

	interface Words { en: string; fr: string }
	interface Day { date: string; name: Words; high: number | null; low: number | null; condition: Words; icon: string }
	interface Alert { id: string; kind: string; event: Words; ends?: string }

	let open = $state(false);

	const w = $derived(desk.weather);
	const status = $derived(String(w.state ?? 'none'));
	const ready = $derived(status !== 'none' && status !== 'waiting');
	const say = (words: Words | undefined) => (words ? (lang() === 'fr' ? words.fr : words.en) || words.en : '');
	const degrees = (v: number | null | undefined) => (v === null || v === undefined ? '–' : `${Math.round(v)}°`);
	const days = $derived(((w.days ?? []) as Day[]).slice(0, 3));
	const alerts = $derived(((w.alerts ?? []) as Alert[]).filter((a) => a.kind === 'warning' || a.kind === 'watch' || a.kind === 'advisory'));
	const fetched = $derived(w.fetched ? clockTime(new Date(w.fetched)) : '');
	const icon = $derived(ready ? `weather-${String(w.now?.icon ?? days[0]?.icon ?? 'cloudy')}` : 'weather-partly');
	const town = $derived(String(w.town?.name ?? ''));
	const now = $derived(degrees(w.now?.temp ?? days[0]?.high));
	const condition = $derived(say(w.now?.condition ?? days[0]?.condition));
	const label = $derived(ready ? `${_('Weather')}: ${now} ${condition}` : _('Weather'));

	function closeOutside(e: PointerEvent): void {
		if (!(e.target as HTMLElement).closest('.weather-place')) open = false;
	}
</script>

<svelte:window onpointerdown={closeOutside} onkeydown={(e) => e.key === 'Escape' && (open = false)} />

<div class="weather-place" style:position="relative">
	<button class="bar-button weather-button" class:on={open} title={label} aria-label={label} aria-expanded={open}
		onclick={() => (open = !open)}>
		<Icon name={icon} px={20} role={alerts.length ? 'warn' : 'text'} />
		{#if ready}<span class="temp">{now}</span>{/if}
	</button>
	{#if open}
		<div class="popover weather-pop" style:right="0" style:top="34px" role="dialog" aria-label={_('Weather')}>
			<div class="popover-body">
				<div class="widget-head">
					<Badge name={icon} px={20} shade="blue" />
					<span class="widget-title">{_('Weather')}</span>
					<span class="widget-aside">{town}</span>
				</div>
				{#if status === 'none'}
					<button class="link widget-small" onclick={() => { open = false; desk.openTool('language'); }}>
						{_('Choose your town in Control Panel › Language & Region to see the weather.')}
					</button>
				{:else if status === 'waiting'}
					<span class="widget-small">{w.problem ? _("The weather service isn't answering yet.") : _('Getting the weather…')}</span>
				{:else}
					{#if alerts.length}
						{#each alerts as a (a.id)}
							<span class="widget-value warn alert">⚠ {say(a.event)}</span>
						{/each}
						<span class="widget-small">{fill(_('For official warnings, see {where}.'), { where: say(w.official_name) })}</span>
					{/if}
					<div class="now">
						<span class="widget-figure">{now}</span>
						<div class="now-words">
							<span class="widget-big">{condition}</span>
							{#if days[0]}
								<span class="widget-small">{fill(_('High {high} · Low {low}'), { high: degrees(days[0].high), low: degrees(days[0].low) })}</span>
							{/if}
						</div>
					</div>
					<div class="widget-rows">
						{#each days.slice(1) as d (d.date)}
							<span class="widget-small day"><Icon name="weather-{d.icon}" px={16} role="muted" />{say(d.name)} · {say(d.condition)}</span>
							<span class="widget-value">{degrees(d.high)} / {degrees(d.low)}</span>
						{/each}
					</div>
					{#if !w.alerts_available}
						<span class="widget-small">{_("Weather alerts aren't available for your country yet.")}</span>
					{/if}
					<span class="widget-small" class:warn={status !== 'ok'}>
						{status === 'off' ? _('Weather is off.') + ' ' : ''}{fetched ? fill(_('Last updated {time}'), { time: fetched }) : ''}
					</span>
					<span class="widget-small credit">{say(w.credit)} {_('Place names from GeoNames (CC BY 4.0), shortened.')}</span>
				{/if}
			</div>
		</div>
	{/if}
</div>

<style>
	.weather-button { display: inline-flex; gap: 5px; padding: 0 8px 0 6px; }
	.temp { font-size: 13px; font-weight: var(--zr-font-weight-medium); font-variant-numeric: tabular-nums; }
	/* A phone's narrow bar: the icon alone, so the clock still fits. */
	@media (max-width: 480px) {
		.temp { display: none; }
		.weather-button { padding: 0; }
	}
	.weather-pop { width: min(300px, calc(100vw - 16px)); }
	.weather-pop .popover-body { gap: 8px; padding: 12px 14px 14px; }
	.now { display: flex; gap: 12px; align-items: center; }
	.now-words { display: flex; flex-direction: column; }
	.day { display: inline-flex; align-items: center; gap: 6px; }
	.link { background: none; border: 0; padding: 0; text-align: left; color: inherit; cursor: pointer; text-decoration: underline; }
	.alert { text-align: left; }
	.credit { font-size: 10px; opacity: 0.8; }
	.warn { color: var(--warn, #c2410c); }
</style>
