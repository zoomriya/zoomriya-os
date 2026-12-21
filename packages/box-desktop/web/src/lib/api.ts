// Talking to box-desktopd: JSON both ways, the page's token with every
// change, and each refusal worded as the native desktop worded it (its codes
// are box-desktopd's, its sentences ours, in the admin's language).

import { _ } from './i18n.svelte';

let token = '';
/** Told when box-desktopd says the sign-in is over (expired, or signed out elsewhere). */
let signedOut: () => void = () => {};
/** Told when the sign-in is locked (the screen locked in this browser). */
let lockedOut: () => void = () => {};

export function setToken(value: string): void {
	token = value;
}

export function onSignedOut(then: () => void, locked: () => void): void {
	signedOut = then;
	lockedOut = locked;
}

/** A refusal: its code, and the words for the person. */
export class Problem extends Error {
	constructor(
		public code: string,
		message: string,
		public ticket = '',
		public status = 0,
		/** Where the emailed sign-in code went, partly hidden. */
		public sentTo = ''
	) {
		super(message);
	}
}

interface Refusal {
	code?: string;
	error?: string;
	detail?: string;
	ticket?: string;
	sent_to?: string;
}

/** box-desktopd's codes in the native desktop's words. */
export function words(r: Refusal): string {
	switch (r.code) {
		case 'wrong_password': return _("Incorrect username or password. Try again.");
		case 'new_password_needed': return _('Choose your own password to finish signing in.');
		case 'second_step_needed': return _('Enter the code sent to your email.');
		case 'wrong_code': return _("Incorrect or expired code. Check the newest email, or send a new code.");
		case 'code_not_sent': return _("Can't send the code. Try again in a few minutes, or ask another admin.");
		case 'resend_soon': return _('A code was just sent. Wait a moment, then send another.');
		case 'too_slow': return _('Signing in took too long. Start again with your password.');
		case 'password_in_use': return _("Choose a password you aren't using now.");
		case 'password_too_common': return _('That password is too common. Choose another.');
		case 'password_like_name': return _('That password is too close to the name or username. Choose another.');
		case 'locked': return _("Too many wrong passwords. Try again in 15 minutes, or use Can't sign in?");
		case 'too_many': return _('Too many tries. Try again in a minute.');
		case 'id_failed': return _("ZOOMRIYA ID can't sign you in right now. Try again shortly.");
		case 'id_down': return _("ZOOMRIYA ID isn't responding. Try again shortly.");
		case 'not_admin': return _("Box Desktop is for the box's admins.");
		case 'check_failed': return _("ZOOMRIYA ID can't check your password right now. Try again shortly.");
		case 'wrong_unlock': return _("Incorrect password. Try again.");
		case 'password_needed':
		case 'not_your_password': return _("Incorrect password. Try again.");
		case 'sign_in_again': return _('Sign in again to make changes.');
		case 'admins_only': return _("Only the box's admins can do that.");
		case 'username_taken': return _('That username is taken. Try another.');
		case 'not_accepted': return r.detail || _("ZOOMRIYA ID didn't accept that.");
		case 'change_failed': return _("ZOOMRIYA ID can't make that change right now. Try again shortly.");
		case 'box_down': return _("The box isn't responding. Try again shortly.");
		case 'box_unreadable': return _("The box gave an answer the setup can't read.");
		case 'box_refused':
			// The agent's refusal of a password (its setup.go: weakPassword).
			if (r.error === 'That password is too easy to guess. Choose another.') return _('That password is too easy to guess. Choose another.');
			return r.error || _("The box can't do that right now. Try again.");
		case 'at_the_box': return _("This works at the box's own screen only.");
		case 'console_off': return _('Turn the terminal on first, in Control Panel › Advanced access.');
		case 'picture_not_kept': return _("Can't save the picture. Try again.");
		case 'id_down_later': return _("ZOOMRIYA ID isn't responding. Try again, or do this later.");
		case 'not_a_package': return _('Choose an app package: a file ending in .zapp.');
		case 'no_room': return _("Not enough space on the box for this file.");
		case 'upload_stopped': return _('The upload stopped. Try again.');
		case 'upload_failed':
		case 'file_only': return _("Can't save the file. Try again.");
		default: return _("The box can't do that right now. Try again.");
	}
}

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
	const headers: Record<string, string> = {};
	if (body !== undefined) headers['Content-Type'] = 'application/json';
	if (method !== 'GET' && token) headers['X-Box-Desktop-Token'] = token;
	let answer: Response;
	try {
		answer = await fetch(path, {
			method,
			headers,
			body: body === undefined ? undefined : JSON.stringify(body),
			credentials: 'same-origin',
			cache: 'no-store'
		});
	} catch {
		throw new Problem('box_down', words({ code: 'box_down' }));
	}
	let data: unknown = null;
	try {
		data = await answer.json();
	} catch {
		data = null;
	}
	if (!answer.ok) {
		const refusal = (data ?? {}) as Refusal;
		if (refusal.code === 'signed_out') signedOut();
		if (refusal.code === 'screen_locked') lockedOut();
		throw new Problem(refusal.code ?? 'unknown', words(refusal), refusal.ticket ?? '', answer.status, refusal.sent_to ?? '');
	}
	return data as T;
}

export const get = <T>(path: string) => call<T>('GET', path);

/**
 * A file sent as it is (Add from file), with how much has gone so far; a
 * refusal is a Problem, as for call(). XMLHttpRequest, for the progress.
 */
export function upload(path: string, file: File, progress: (sent: number) => void): Promise<Answer> {
	return new Promise((resolve, reject) => {
		const x = new XMLHttpRequest();
		x.open('PUT', path);
		x.setRequestHeader('Content-Type', 'application/octet-stream');
		if (token) x.setRequestHeader('X-Box-Desktop-Token', token);
		x.upload.onprogress = (e) => progress(e.loaded);
		x.onerror = () => reject(new Problem('box_down', words({ code: 'box_down' })));
		x.onload = () => {
			let data: Answer = {};
			try {
				data = JSON.parse(x.responseText || '{}');
			} catch {
				data = {};
			}
			if (x.status >= 200 && x.status < 300) return resolve(data);
			const refusal = data as Refusal;
			if (refusal.code === 'signed_out') signedOut();
			if (refusal.code === 'screen_locked') lockedOut();
			reject(new Problem(refusal.code ?? 'unknown', words(refusal), '', x.status));
		};
		x.send(file);
	});
}

/**
 * A POST answered as a stream, one JSON object a line (Myira's answers):
 * each object to each(), as it comes. A refusal before the stream starts is
 * a Problem, as for call().
 */
export async function stream(path: string, body: unknown, each: (event: Answer) => void, signal?: AbortSignal): Promise<void> {
	let answer: Response;
	try {
		answer = await fetch(path, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json', 'X-Box-Desktop-Token': token },
			body: JSON.stringify(body),
			credentials: 'same-origin',
			cache: 'no-store',
			signal
		});
	} catch {
		throw new Problem('box_down', words({ code: 'box_down' }));
	}
	if (!answer.ok || !answer.body) {
		const refusal = ((await answer.json().catch(() => null)) ?? {}) as Refusal;
		if (refusal.code === 'signed_out') signedOut();
		if (refusal.code === 'screen_locked') lockedOut();
		throw new Problem(refusal.code ?? 'unknown', words(refusal), '', answer.status);
	}
	const reader = answer.body.getReader();
	const decoder = new TextDecoder();
	let kept = '';
	for (;;) {
		const { value, done } = await reader.read();
		kept += decoder.decode(value ?? new Uint8Array(), { stream: !done });
		let end: number;
		while ((end = kept.indexOf('\n')) >= 0) {
			const line = kept.slice(0, end).trim();
			kept = kept.slice(end + 1);
			if (line) {
				try {
					each(JSON.parse(line) as Answer);
				} catch {
					// Not a line of the answer: skipped.
				}
			}
		}
		if (done) break;
	}
}
export const post = <T>(path: string, body: unknown = {}) => call<T>('POST', path, body);
export const put = <T>(path: string, body: unknown) => call<T>('PUT', path, body);
export const patch = <T>(path: string, body: unknown) => call<T>('PATCH', path, body);
export const del = <T>(path: string, body?: unknown) => call<T>('DELETE', path, body);

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type Answer = Record<string, any>;

/** The agent, in the signed-in admin's name; password when the request is a risky one. */
export function ask(op: string, fields: Record<string, unknown> = {}, password?: string): Promise<Answer> {
	const request: Record<string, unknown> = { op };
	for (const [k, v] of Object.entries(fields)) if (v !== undefined && v !== null) request[k] = v;
	return post<Answer>('/api/agent', password === undefined ? { request } : { request, password });
}
