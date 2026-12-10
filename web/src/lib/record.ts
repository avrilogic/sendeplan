// Scheduling a recording, for the button and the context menu.
import { Code } from '@connectrpc/connect';
import { toast } from 'svelte-sonner';
import type { Programme } from '#lib/gen/sendeplan/v1/guide_pb.js';
import { recordingsApi, errorCode, errorText } from '#lib/api.js';
import { channels } from '#lib/channels.svelte.js';
import { outdated } from '#lib/cache.svelte.js';
import { isAdmin, session } from '#lib/session.svelte.js';
import { date } from '#lib/format.js';
import { m } from '#lib/i18n/index.svelte.js';

// canRecord: an admin, with tvheadend, on a channel it records, before
// the end.
export function canRecord(p: Programme, now = Date.now()): boolean {
	return (
		isAdmin() &&
		!!session.features?.recordings &&
		!!channels.byId[p.channelId]?.recordable &&
		(date(p.stop)?.getTime() ?? 0) > now
	);
}

// record schedules it and says so; every list asks again in the
// background, as they show it too. True when it worked.
export async function record(p: Programme): Promise<boolean> {
	try {
		await recordingsApi.record({ channelId: p.channelId, programmeId: p.id });
		toast.success(m.programme.recordDone);
		outdated();
		return true;
	} catch (e) {
		toast.error(
			errorCode(e) === Code.FailedPrecondition ? m.programme.recordNoEvent : errorText(e)
		);
		return false;
	}
}
