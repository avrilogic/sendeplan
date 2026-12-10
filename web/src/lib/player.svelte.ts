// The player outlives the pages. On /watch/<id> it lies over the place the
// page keeps for it (slot); on every other page it goes on small in the
// corner until closed. The video element is never moved, only placed, so
// the stream runs on without a break.
import { page } from '$app/state';
import type { NowEntry } from '#lib/gen/sendeplan/v1/guide_pb.js';

class Player {
	/** The channel playing; empty: the player is closed. */
	channel = $state('');
	/** The place on the watch page; unset on every other page. */
	slot = $state<HTMLElement>();
	/** Why it does not play, or that it plays muted. */
	hint = $state('');
	/** Safari: HLS, a few seconds behind live. */
	hls = $state(false);
	/** What runs on every channel, and when that was asked. */
	now = $state.raw<Record<string, NowEntry>>({});
	clock = $state.raw(new Date());

	/** full: on the watch page; mini: in the corner; off: not shown. */
	get mode(): 'full' | 'mini' | 'off' {
		if (!this.channel) return 'off';
		if (this.slot) return 'full';
		// /watch only forwards to /watch/<id>: no mini player for a blink.
		return page.route.id === '/watch' ? 'off' : 'mini';
	}
}

export const player = new Player();

/** Hand the watch page's place to the player, for an {@attach}. */
export function slot(el: HTMLElement) {
	player.slot = el;
	return () => {
		if (player.slot === el) player.slot = undefined;
	};
}
