// The emoji offered while writing, with the words they are found by. The first
// word is the name (_ is a space); both languages are searched, whichever one is set.

import { locale } from './util';

const DATA: Record<string, string> = {
	smileys: `😀 grinning smile happy|grinsend lachen fröhlich
😃 smiley happy joy|freudig lachen fröhlich
😄 smile happy laugh|lachend fröhlich freude
😁 beaming grin teeth|strahlend grinsen zähne
😆 laughing lol haha|lachen lol haha
😅 sweat relief phew|schwitzen erleichtert puh
😂 joy tears laugh lol|freudentränen lachen tränen lol
🤣 rofl laugh lol|kugeln lachen rofl lol
🙂 slight smile fine|lächeln nett gut
😉 wink|zwinkern
😊 blush smile happy|erröten lächeln glücklich
😇 angel innocent halo|engel unschuldig heilig
🥰 adore love hearts|verliebt liebe herzen
😍 love heart eyes|liebe herzaugen verliebt
🤩 starstruck wow excited|begeistert sterne wow
😘 kiss love|kuss küssen liebe
😋 yummy tasty tongue|lecker köstlich zunge
😜 crazy tongue wink|frech zunge zwinkern
🤪 zany crazy silly|verrückt albern
😎 cool sunglasses|cool sonnenbrille
🤓 nerd glasses|nerd streber brille
🥳 party celebrate birthday|party feiern geburtstag
😏 smirk|süffisant schmunzeln
😌 relieved calm|erleichtert ruhig zufrieden
😴 sleeping tired zzz|schlafen müde zzz
🤔 thinking hmm|nachdenklich denken überlegen hmm
🤨 skeptical eyebrow doubt|skeptisch augenbraue zweifel
😐 neutral meh|neutral naja
🙄 eye_roll|augenrollen genervt
😬 grimace awkward|grimasse peinlich
😮 surprised wow oh|erstaunt überrascht oh
😯 hushed surprised|verblüfft überrascht
😲 astonished shocked|verwundert schockiert
😳 flushed embarrassed|verlegen rot peinlich
🥺 pleading please puppy|bettelnd bitte
😢 cry sad tear|weinen traurig träne
😭 sob cry sad|heulen weinen traurig
😤 huff triumph|schnauben trotzig
😠 angry mad|verärgert wütend böse
😡 rage angry furious|wütend zornig böse
🤯 mind_blown exploding|explodiert kopf wahnsinn
😱 scream fear shock|schrei angst schock
🤗 hug thanks|umarmung drücken danke
🤭 giggle oops|kichern ups
🫠 melting hot|schmelzen hitze
🫡 salute yes|salutieren jawohl
🤐 zipper secret quiet|verschwiegen reißverschluss geheim
😷 mask sick ill|maske krank
🤒 fever sick ill|fieber krank
🤧 sneeze cold sick|niesen erkältet krank
🥶 freezing cold|frieren kalt
🥵 sweltering hot|heiß hitze
😵 dizzy|schwindelig benommen
🤠 cowboy|cowboy`,
	gestures: `👍 thumbs_up +1 yes good like ok|daumen hoch +1 gut ja okay
👎 thumbs_down -1 no bad|ablehnung daumen runter -1 nein schlecht
👌 ok perfect|okay perfekt
✌️ victory peace|sieg frieden
🤞 fingers_crossed luck|glück gedrückt daumendrücken viel
🤝 handshake deal agree|handschlag einig abgemacht
🙏 thanks please pray folded|danke bitte beten
👏 clap applause bravo|applaus klatschen bravo
🙌 hooray raised hands|hurra hände jubel
👋 wave hello hi bye|winken hallo tschüss
🤙 call_me shaka|anrufen melden
💪 strong muscle flex|stark muskel kraft
👀 eyes look|augen schauen gucken
🫶 heart_hands love|herzhände liebe
🤷 shrug dunno|achselzucken ahnung schulterzucken
🤦 facepalm|fassungslos facepalm
🙋 raise_hand question|melden hand frage
🙇 bow sorry|verbeugen entschuldigung
💁 info help|auskunft hilfe
👉 point_right this|rechts zeigen hier
👆 point_up above|oben zeigen
☝️ point one attention|zeigefinger achtung
✋ stop hand highfive|halt hand stopp
🤚 hand back|handrücken`,
	hearts: `❤️ heart love red|herz liebe rot
🧡 orange_heart|orange herz
💛 yellow_heart|gelb herz
💚 green_heart|grün herz
💙 blue_heart|blau herz
💜 purple_heart|lila herz
🖤 black_heart|schwarz herz
🤍 white_heart|weiß herz
💔 broken_heart sad|gebrochen herz
❣️ exclamation_heart|ausrufeherz
💕 two_hearts love|herzen liebe
💞 revolving_hearts love|kreisend herzen
💖 sparkling_heart love|funkelnd herz
💗 growing_heart love|wachsend herz
💯 hundred perfect score|hundert perfekt
✨ sparkles new shiny|funkeln glanz neu
⭐ star favourite|stern favorit
🌟 glowing_star star|leuchtend stern
🔥 fire hot lit|feuer heiß
🎉 tada party congrats celebrate|party glückwunsch feiern konfetti
🎊 confetti party|konfetti party feiern
🎁 gift present birthday|geschenk geburtstag
🎈 balloon birthday party|luftballon ballon geburtstag
🏆 trophy win|pokal sieg gewinnen
🥇 gold medal first|gold medaille erster`,
	nature: `☀️ sun sunny weather|sonne sonnig wetter
🌤️ partly_sunny weather|heiter sonne wolken wetter
⛅ cloudy sun weather|bewölkt wolke wetter
🌧️ rain weather|regen wetter
⛈️ thunderstorm weather|gewitter wetter
❄️ snowflake snow cold winter|schneeflocke schnee kalt winter
☃️ snowman winter|schneemann winter
🌈 rainbow|regenbogen
🌊 wave sea ocean|welle meer
🌸 blossom flower spring|kirschblüte blume frühling
🌻 sunflower flower|sonnenblume blume
🌷 tulip flower spring|tulpe blume frühling
🍀 clover luck|kleeblatt glück
🌲 tree forest|baum tanne wald
🎄 christmas tree xmas|weihnachten weihnachtsbaum
🍁 maple autumn leaf|ahorn herbst blatt
🐶 dog|hund
🐱 cat|katze
🐻 bear|bär
🐼 panda|panda
🦊 fox|fuchs
🐸 frog|frosch
🐝 bee|biene
🦋 butterfly|schmetterling`,
	food: `☕ coffee break|kaffee pause
🍵 tea|tee
🍺 beer|bier
🍷 wine|wein
🥂 cheers toast champagne|anstoßen prost sekt
🍾 champagne bottle celebrate|sekt champagner flasche
🍕 pizza|pizza
🍔 burger|burger
🍟 fries|pommes
🌮 taco|taco
🍣 sushi|sushi
🍝 spaghetti pasta|spaghetti nudeln pasta
🥗 salad|salat
🍰 cake|kuchen torte
🎂 birthday cake|geburtstag torte kuchen
🍪 cookie|keks
🍫 chocolate|schokolade
🍎 apple|apfel
🍓 strawberry|erdbeere
🍌 banana|banane
🥐 croissant breakfast|croissant frühstück
🥨 pretzel|brezel`,
	travel: `✈️ plane flight travel|flugzeug flug reise
🚆 train|zug bahn
🚗 car drive|auto fahren
🚲 bike bicycle|fahrrad rad
🚀 rocket launch ship|rakete start los
🏠 home house|haus zuhause
🏢 office building|büro gebäude
🏖️ beach vacation holiday|strand urlaub
⛰️ mountain|berg
🗺️ map|karte landkarte
🧳 luggage travel|koffer gepäck reise
⏰ alarm clock time|wecker uhr zeit
📅 calendar date|kalender termin datum
📌 pin important|pinnnadel wichtig
📎 paperclip attachment|büroklammer anhang
📝 memo note write|notiz schreiben
💼 briefcase work|aktentasche arbeit
💻 laptop computer|laptop computer
📱 phone mobile|handy telefon
📞 call phone|telefon anruf
✉️ mail email letter|brief mail email post
📦 package parcel box|paket päckchen
💡 idea light bulb|idee glühbirne licht
🔑 key|schlüssel`,
	symbols: `✅ check done yes|erledigt haken fertig ja
☑️ checkbox done|kästchen haken
✔️ checkmark done|häkchen erledigt
❌ cross no wrong|kreuz nein falsch
❗ exclamation important|ausrufezeichen wichtig
❓ question|fragezeichen frage
⚠️ warning careful|warnung achtung vorsicht
🚫 forbidden no|verboten nein
➡️ right arrow|rechts pfeil
⬅️ left arrow|links pfeil
⬆️ up arrow|hoch pfeil
⬇️ down arrow|runter pfeil
🔄 refresh sync again|aktualisieren wiederholen
➕ plus add|plus dazu
➖ minus|minus weniger
💬 comment speech chat|sprechblase kommentar chat
💭 thought|gedanke
🔔 bell reminder|glocke erinnerung
🔕 mute bell|stumm glocke
ℹ️ information info|information info
🆕 new|neu
🆗 okay|okay
©️ copyright|copyright
®️ registered trademark|registriert marke`
};

type Emoji = { e: string; en: string[]; de: string[] };
export const GROUPS: Record<string, Emoji[]> = Object.fromEntries(
	Object.entries(DATA).map(([g, lines]) => [
		g,
		lines.split('\n').map((l) => {
			const cut = l.indexOf(' ');
			const [en, de] = l.slice(cut + 1).split('|');
			return { e: l.slice(0, cut), en: en.split(' '), de: de.split(' ') };
		})
	])
);
const ALL = Object.values(GROUPS).flat();

const german = () => locale().startsWith('de');
/** What an emoji is called, in the language set. */
export const emojiName = (x: Emoji) => (german() ? x.de : x.en)[0].replace('_', ' ');

const plain = (s: string) => s.toLowerCase().replace(/[_\s]/g, '').replace(/ß/g, 'ss').normalize('NFD').replace(/\p{M}/gu, '');

/** The emoji a word stands for, the closest first. */
export function findEmoji(term: string, max = 60): { e: string; name: string }[] {
	const q = plain(term.trim());
	if (!q) return [];
	const recent = recentEmoji();
	const rank = (x: Emoji) => {
		let best = 9;
		for (const [words, other] of [[german() ? x.de : x.en, 0], [german() ? x.en : x.de, 1]] as [string[], number][])
			words.forEach((w, i) => {
				const p = plain(w);
				if (p === q) best = Math.min(best, (i ? 1 : 0) + other * 3);
				else if (p.startsWith(q)) best = Math.min(best, 2 + other * 3);
			});
		return best;
	};
	return ALL.map((x, i) => ({ x, i, r: rank(x), used: recent.includes(x.e) ? 0 : 1 }))
		.filter((o) => o.r < 9)
		.sort((a, b) => a.r - b.r || a.used - b.used || a.i - b.i)
		.slice(0, max)
		.map(({ x }) => ({ e: x.e, name: emojiName(x) }));
}

const KEY = 'petrel.emoji.recent';
/** The emoji used last on this device. */
export function recentEmoji(): string[] {
	try {
		return JSON.parse(localStorage.getItem(KEY) ?? '[]').filter((e: unknown) => typeof e === 'string').slice(0, 16);
	} catch {
		return [];
	}
}
export function usedEmoji(e: string): string[] {
	const recent = [e, ...recentEmoji().filter((x) => x !== e)].slice(0, 16);
	try {
		localStorage.setItem(KEY, JSON.stringify(recent));
	} catch {
		// Private mode: no memory, still works.
	}
	return recent;
}
