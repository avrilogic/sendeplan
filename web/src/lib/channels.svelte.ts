// The channels of the guide, loaded once and kept: every page needs their
// names and logos, the answers carry only ids.
import type { Channel } from '#lib/gen/sendeplan/v1/guide_pb.js';
import { guideApi } from '#lib/api.js';

export const channels = $state<{ list: Channel[]; byId: Record<string, Channel>; loaded: boolean }>(
	{
		list: [],
		byId: {},
		loaded: false
	}
);

let pending: Promise<void> | undefined;

export function loadChannels(force = false): Promise<void> {
	if (channels.loaded && !force) return Promise.resolve();
	if (!pending || force) {
		pending = guideApi
			.listChannels({})
			.then((res) => {
				channels.list = res.channels;
				channels.byId = Object.fromEntries(res.channels.map((c) => [c.id, c]));
				channels.loaded = true;
			})
			.finally(() => {
				pending = undefined;
			});
	}
	return pending;
}
