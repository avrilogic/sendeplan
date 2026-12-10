// The pages of the guide and of the administration, for the top bar, the
// sidebar and the menu on phones.
import TvIcon from '@lucide/svelte/icons/tv';
import CalendarRangeIcon from '@lucide/svelte/icons/calendar-range';
import SearchIcon from '@lucide/svelte/icons/search';
import PlayIcon from '@lucide/svelte/icons/play';
import CircleDotIcon from '@lucide/svelte/icons/circle-dot';
import ActivityIcon from '@lucide/svelte/icons/activity';
import ListChecksIcon from '@lucide/svelte/icons/list-checks';
import UsersIcon from '@lucide/svelte/icons/users';
import SettingsIcon from '@lucide/svelte/icons/settings';
import type { Features } from '#lib/gen/sendeplan/v1/auth_pb.js';
import { m } from '#lib/i18n/index.svelte.js';

export type NavItem = {
	href: string;
	label: () => string;
	icon: typeof TvIcon;
	exact?: boolean;
};

export function guideItems(f: Features | undefined): NavItem[] {
	return [
		{ href: '/', label: () => m.nav.now, icon: TvIcon, exact: true },
		{ href: '/grid', label: () => m.nav.grid, icon: CalendarRangeIcon },
		{ href: '/search', label: () => m.nav.search, icon: SearchIcon },
		...(f?.watch ? [{ href: '/watch', label: () => m.nav.watch, icon: PlayIcon }] : []),
		...(f?.recordings
			? [{ href: '/recordings', label: () => m.nav.recordings, icon: CircleDotIcon }]
			: [])
	];
}

export const adminItems: NavItem[] = [
	{ href: '/admin', label: () => m.nav.status, icon: ActivityIcon, exact: true },
	{ href: '/admin/channels', label: () => m.nav.lineup, icon: ListChecksIcon },
	{ href: '/admin/users', label: () => m.nav.users, icon: UsersIcon },
	{ href: '/admin/settings', label: () => m.nav.settings, icon: SettingsIcon }
];

export const isActive = (it: NavItem, path: string) =>
	it.exact ? path === it.href : path === it.href || path.startsWith(it.href + '/');
