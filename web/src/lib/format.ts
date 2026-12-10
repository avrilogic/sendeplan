// Times, days and pictures. Times show in the browser's time zone and
// language.
import { timestampDate, type Timestamp } from '@bufbuild/protobuf/wkt';
import { i18n, m } from '#lib/i18n/index.svelte.js';

export function date(t: Timestamp | undefined): Date | undefined {
	return t ? timestampDate(t) : undefined;
}

export function hm(t: Timestamp | Date | undefined): string {
	const d = t instanceof Date ? t : date(t);
	if (!d) return '';
	return d.toLocaleTimeString(i18n.locale, { hour: '2-digit', minute: '2-digit' });
}

export function span(a: Timestamp | undefined, b: Timestamp | undefined): string {
	return `${hm(a)} – ${hm(b)}`;
}

// "Mo., 14.12." / "Mon, 12/14"
export function dayShort(d: Date): string {
	return d.toLocaleDateString(i18n.locale, { weekday: 'short', day: 'numeric', month: 'numeric' });
}

export function dayLong(d: Date): string {
	return d.toLocaleDateString(i18n.locale, { weekday: 'long', day: 'numeric', month: 'long' });
}

export function dateTime(t: Timestamp | Date | undefined): string {
	const d = t instanceof Date ? t : date(t);
	if (!d) return '';
	return d.toLocaleString(i18n.locale, {
		weekday: 'short',
		day: 'numeric',
		month: 'numeric',
		hour: '2-digit',
		minute: '2-digit'
	});
}

export function minutes(a: Timestamp | undefined, b: Timestamp | undefined): number {
	const x = date(a);
	const y = date(b);
	if (!x || !y) return 0;
	return Math.round((y.getTime() - x.getTime()) / 60000);
}

// How far a broadcast has run at now, 0 to 100.
export function progress(a: Timestamp | undefined, b: Timestamp | undefined, now: Date): number {
	const x = date(a);
	const y = date(b);
	if (!x || !y || y <= x) return 0;
	return Math.min(
		100,
		Math.max(0, ((now.getTime() - x.getTime()) / (y.getTime() - x.getTime())) * 100)
	);
}

export function airing(a: Timestamp | undefined, b: Timestamp | undefined, now: Date): boolean {
	const x = date(a);
	const y = date(b);
	return !!x && !!y && x <= now && now < y;
}

// A TV day runs from 05:00 to 05:00: what airs at 01:00 belongs to the
// evening before.
export const dayStartHour = 5;

export function tvDay(d: Date): Date {
	const s = new Date(d);
	if (s.getHours() < dayStartHour) s.setDate(s.getDate() - 1);
	s.setHours(dayStartHour, 0, 0, 0);
	return s;
}

export function addDays(d: Date, n: number): Date {
	const s = new Date(d);
	s.setDate(s.getDate() + n);
	return s;
}

// The TV days from today on, for the day pickers.
export function days(count: number): { offset: number; start: Date }[] {
	const today = tvDay(new Date());
	return Array.from({ length: count }, (_, i) => ({ offset: i, start: addDays(today, i) }));
}

// The Telekom's image server scales pictures; its addresses come as
// http, the page is https.
export function picture(url: string | undefined, width: number): string {
	if (!url) return '';
	const src = url.replace(/^http:\/\//, 'https://');
	return `https://ngiss.t-online.de/iss?client=ngtv&x=${width}&ar=keep&src=${encodeURIComponent(src)}`;
}

export function logo(url: string | undefined): string {
	return url ? url.replace(/^http:\/\//, 'https://') : '';
}

export function bytes(n: bigint | number): string {
	const v = Number(n);
	if (v < 1024 * 1024) return `${Math.round(v / 1024)} KB`;
	if (v < 1024 * 1024 * 1024) return `${(v / 1024 / 1024).toFixed(1)} MB`;
	return `${(v / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

// "Heute 20:15", "Morgen 06:00", "Fr., 18.12. 20:15": when a broadcast
// starts, as short as it can be said.
export function when(t: Timestamp | undefined, now = new Date()): string {
	const d = date(t);
	if (!d) return '';
	const day = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
	const diff = Math.round((day(d) - day(now)) / 86_400_000);
	const name = diff === 0 ? m.time.today : diff === 1 ? m.time.tomorrow : dayShort(d);
	return `${name} ${hm(d)}`;
}
