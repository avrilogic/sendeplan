// See https://svelte.dev/docs/kit/types#app.d.ts
// for information about these interfaces
declare global {
	namespace App {
		// interface Error {}
		// interface Locals {}
		// interface PageData {}
		// A broadcast shown in the sheet over the page (see #lib/sheet.ts).
		interface PageState {
			programme?: { channelId: string; id: string };
		}
		// interface Platform {}
	}
}

export {};
