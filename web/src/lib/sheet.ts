// Broadcast details open over the page in a sheet (a drawer on phones),
// with SvelteKit's shallow routing: the address becomes /p/<channel>/<id>,
// Back closes it, the page below keeps its state and scroll position, and
// a reload opens the full page. Clicks with a modifier (new tab) and
// clicks on the full page itself navigate as links do.
import { pushState, replaceState } from '$app/navigation';
import { page } from '$app/state';

export function showProgramme(channelId: string, id: string) {
	const href = `/p/${channelId}/${id}`;
	const state = { programme: { channelId, id } };
	if (page.state.programme) replaceState(href, state);
	else pushState(href, state);
}

export function openProgramme(e: MouseEvent, channelId: string, id: string) {
	if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) {
		return;
	}
	if (page.route.id === '/p/[channel]/[id]' && !page.state.programme) return;
	e.preventDefault();
	showProgramme(channelId, id);
}
