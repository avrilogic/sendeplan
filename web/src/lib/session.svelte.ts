import { Role, type Features, type User } from '#lib/gen/sendeplan/v1/auth_pb.js';

// The signed-in user and what this installation can do; set by the root
// layout after WhoAmI and by the sign-in page.
export const session = $state<{
	user: User | undefined;
	features: Features | undefined;
	checked: boolean;
}>({
	user: undefined,
	features: undefined,
	checked: false
});

export function isAdmin(): boolean {
	return session.user?.role === Role.ADMIN && !session.user.guest;
}

// A guest is not signed in; the settings let them in as a viewer.
export function isGuest(): boolean {
	return !!session.user?.guest;
}
