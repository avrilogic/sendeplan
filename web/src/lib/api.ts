// One Connect client per service, all under /api with the session cookie.
import { Code, ConnectError, createClient, type Interceptor } from '@connectrpc/connect';
import { createConnectTransport } from '@connectrpc/connect-web';
import { goto } from '$app/navigation';
import { AuthService, UserService } from '#lib/gen/sendeplan/v1/auth_pb.js';
import { GuideService, RecordingService } from '#lib/gen/sendeplan/v1/guide_pb.js';
import {
	ChannelAdminService,
	SettingsService,
	SystemService
} from '#lib/gen/sendeplan/v1/admin_pb.js';

// A call answered "unauthenticated" means the session ended: sign in
// again and come back.
const signInOnExpiry: Interceptor = (next) => async (req) => {
	try {
		return await next(req);
	} catch (e) {
		const err = ConnectError.from(e);
		if (
			err.code === Code.Unauthenticated &&
			req.method.name !== 'WhoAmI' &&
			req.method.name !== 'Login' &&
			!location.pathname.startsWith('/login')
		) {
			goto(`/login?next=${encodeURIComponent(location.pathname + location.search)}`);
		}
		throw err;
	}
};

const transport = createConnectTransport({
	baseUrl: '/api',
	useBinaryFormat: false,
	interceptors: [signInOnExpiry]
});

export const authApi = createClient(AuthService, transport);
export const usersApi = createClient(UserService, transport);
export const guideApi = createClient(GuideService, transport);
export const recordingsApi = createClient(RecordingService, transport);
export const lineupApi = createClient(ChannelAdminService, transport);
export const settingsApi = createClient(SettingsService, transport);
export const systemApi = createClient(SystemService, transport);

export function errorText(e: unknown): string {
	return ConnectError.from(e).rawMessage;
}

export function errorCode(e: unknown): Code {
	return ConnectError.from(e).code;
}
