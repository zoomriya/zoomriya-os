// Myira's panel: what is sent for what the admin typed, what a change's card
// says, and what the page does once a tool has run (src/myira_sets.go).
import type { desk as Desk } from './desk.svelte';
import { setZone } from './format';
import { _, fill, N_, unit } from './i18n.svelte';
import { ACCENTS, COLOURS, KINDS, PICTURES } from './words';

type Args = Record<string, unknown>;

/** Asking about the window itself: "what is this?", "what can I do here?". */
const ABOUT_WINDOW = /^(?:what|how|why|where|explain|tell me about|help)\b.*\b(?:this(?: (?:page|window|screen|tool|panel|for|do|mean))?|(?:do|see|find|change) here)\s*[?.!]*$|^(?:c'est quoi|à quoi|qu|que|comment|pourquoi|explique).*(?:\bceci|\sça(?: sert)?|cette (?:page|fenêtre)|cet (?:écran|outil)|(?:faire|voir|trouver|changer) ici)\s*[?.!]*$/i;

/** The question as typed. Only one about the window itself gets the tool's
 * name in front ("In Log Center: what is this?"): in front of any other, "what
 * time is it?" reads as a question about Control Panel. */
export function withTool(about: string, asked: string): string {
	return ABOUT_WINDOW.test(asked.trim().replaceAll('’', "'")) ? about + asked : asked;
}

/** The last of the chat, for a Myira who keeps none: whole messages only. */
export function earlierChat(said: { who: 'you' | 'myira'; text: string; failed?: boolean }[]): { role: string; content: string }[] {
	return said.filter((s) => s.text && !s.failed).slice(-6)
		.map((s) => ({ role: s.who === 'you' ? 'user' : 'assistant', content: s.text }));
}

/** The cards' titles, by tool. */
const TITLES: Record<string, string> = {
	set_maintenance_hour: N_('Change the maintenance hour'),
	backup_now: N_('Back up now'),
	check_updates_now: N_('Check for security fixes now'),
	set_volume: N_('Change the volume'),
	set_look: N_('Change the appearance'),
	set_screen_times: N_('Change when the screen locks or turns off'),
	set_notifications: N_('Change notifications'),
	set_launcher: N_('Change the dock'),
	set_muted: N_('Mute or unmute'),
	set_language: N_('Change the language'),
	set_region: N_('Change the region'),
	set_town: N_('Change the town'),
	set_time_zone: N_('Change the time zone'),
	set_keyboard_layout: N_('Change the keyboard layout'),
	set_mouse: N_('Change the mouse'),
	library_check: N_('Check the library')
};

export function cardTitle(name: string, title: string): string {
	return TITLES[name] ? _(TITLES[name]) : title;
}

/** What a change made, under "Done."; nothing for a tool that only reads. */
export function changeWords(desk: typeof Desk, name: string, args: Args): string {
	return TITLES[name] ? cardWords(desk, name, args) : '';
}

/** The card's button names what it does. */
export function cardButton(name: string, args: Args): string {
	if (name === 'library_check') return args.action === 'pause' ? _('Pause') : args.action === 'resume' ? _('Resume') : _('Start');
	return name === 'backup_now' || name === 'check_updates_now' ? _('Start') : _('Change');
}

const VALUES: Record<string, string> = {
	daylight: N_('Daylight'), midnight: N_('Midnight'), en: 'English', fr: 'Français',
	slow: N_('Slow'), normal: N_('Normal'), fast: N_('Fast'), start: N_('Start'), pause: N_('Pause'), resume: N_('Resume')
};

/** What the change will be, as the admin reads it: "Midnight, Green", "Lock after: 10 min". */
export function cardWords(desk: typeof Desk, name: string, args: Args): string {
	const on = args.on === true || args.on === 'true' || args.on === 'on';
	if (name === 'set_notifications') {
		const kind = KINDS[String(args.kind)]?.[0];
		return `${kind ? _(kind) : args.kind}: ${on ? _('On') : _('Off')}`;
	}
	if (name === 'set_launcher') return fill(on ? _('Add {app}') : _('Remove {app}'), { app: desk.apps[String(args.app)]?.name ?? String(args.app) });
	if (name === 'set_muted') return args.muted === true || args.muted === 'true' ? _('Mute') : _('Unmute');
	return Object.entries(args).map(([key, value]) => {
		const v = String(value);
		if (key === 'percent') return `${v}%`;
		if (key === 'lock_after' || key === 'screen_off_after') {
			const when = Number(v) ? unit(Number(v), 'minute') : _('Never');
			return `${key === 'lock_after' ? _('Lock the screen after') : _('Turn the screen off after')}: ${when}`;
		}
		if (key === 'main_button') return v === 'right' ? _('Right button') : _('Left button');
		if (key === 'scrolling') return v === 'content' ? _('Natural scrolling') : _('Traditional scrolling');
		if (key === 'accent' && ACCENTS[v]) return _(ACCENTS[v][0]);
		if (key === 'background') return _((PICTURES[v] ?? COLOURS[v])?.[0] ?? v);
		return VALUES[v] ? _(VALUES[v]) : v.replaceAll('_', ' ');
	}).join(', ');
}

/** "Show me the logs": the page opens beside her answer too. */
export function asksToSee(asked: string): boolean {
	return /^(please\s+)?(can you\s+|could you\s+)?(show|display|open|montre|affiche|ouvre)/i.test(asked.trim());
}

const SPEEDS: Record<string, number> = { slow: -0.5, normal: 0, fast: 0.5 };

/** A tool ran: a page opens, and what this page keeps or shows changes here
 * at once (each admin's own settings are kept by the page, whole). */
export function afterStep(desk: typeof Desk, name: string, args: Args, page?: { tool: string; section: string }): void {
	switch (name) {
		case 'open_page': {
			const page = String(args.page ?? '');
			if (page.startsWith('app:')) desk.openTool(page);
			else {
				const [tool, section] = page.split('/');
				desk.openTool(tool, section);
			}
			return;
		}
		case 'set_look':
			if (args.style) desk.setTheme(args.style as 'daylight' | 'midnight');
			if (args.accent) desk.changeLook(String(args.accent));
			if (args.background) desk.box.background = String(args.background);
			break;
		case 'set_screen_times':
			desk.box = { ...desk.box, ...(args as Partial<typeof desk.box>) };
			break;
		case 'set_notifications':
			desk.turnNotifications(String(args.kind), args.on === true);
			break;
		case 'set_launcher':
			desk.pinApp(String(args.app), args.on === true);
			break;
		case 'set_keyboard_layout':
			desk.prefs.keyboard = String(args.layout);
			desk.savePrefs();
			break;
		case 'set_mouse':
			if (args.main_button) desk.prefs.handed = args.main_button === 'right' ? 'left' : 'right';
			desk.prefs.mouse = {
				...desk.prefs.mouse,
				...(args.speed ? { speed: SPEEDS[String(args.speed)] ?? 0 } : {}),
				...(args.scrolling ? { natural: args.scrolling === 'content' } : {})
			};
			desk.savePrefs();
			break;
		case 'set_language':
			void desk.languageChanged(String(args.language));
			break;
		case 'set_time_zone':
			setZone(String(args.zone));
			break;
		case 'set_region':
		case 'set_town':
			desk.refreshWidgets();
			break;
	}
	// The page it was changed on, if open, reads its values again; one only
	// read from is left alone, with whatever is half typed there.
	if (page && TITLES[name]) {
		const key = `${page.tool} ${page.section}`;
		desk.changed[key] = (desk.changed[key] ?? 0) + 1;
	}
}
