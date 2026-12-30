// How times and weeks are written, from the settings: 12 or 24 hours, and
// the day a week starts on. Unset, the language decides.
import type { Prefs } from './types';

type Region = Pick<Prefs, 'clock' | 'weekStart'>;
const KEY = 'petrel-region';

/** What the page started with: a printed message opens in a tab of its own. */
function kept(): Region {
	try {
		return JSON.parse(localStorage.getItem(KEY) ?? '{}') as Region;
	} catch {
		return {};
	}
}

export const region = $state<Region>(typeof localStorage === 'undefined' ? {} : kept());

/** Takes on the user's settings, in the browser only: on the server one
 * page's would show in another's. */
export function setRegion({ clock, weekStart }: Prefs) {
	region.clock = clock;
	region.weekStart = weekStart;
	try {
		localStorage.setItem(KEY, JSON.stringify({ clock, weekStart }));
	} catch {
		/* a full or closed store: this tab has it */
	}
}
