// The shapes the mail API sends (internal/app/views.go).

import type { OwnKeys } from './keymap';
import type { HolidayRegion } from './holidays';

export type Address = { name?: string; email: string };

export type Mailbox = { id: string; name: string; role: string; total: number; unread: number; path?: string; parent?: string; /** On its way to the server. */ making?: boolean };

export type Account = {
	id: number;
	email: string;
	displayName: string;
	protocol: string;
	color: string;
	/** A message reported as suspicious reaches the workspace's admins. */
	tellsAdmins?: boolean;
	mailboxes: Mailbox[];
	error?: string;
	quota?: { used: number; limit: number };
	identities?: Identity[];
	/** Set on a mailbox someone else shares with me. */
	shared?: { owner: string; ownerMail: string; send: string } | null;
};

/** A signature kept by name, besides those of the addresses. */
export type Signature = { id: number; name: string; html: string };

/** A name and address a mailbox sends as, with its signature (HTML). */
export type Identity = { id: number; accountId: number; name: string; email: string; replyTo: string; signature: string; replyUse?: 'same' | 'none' | 'own'; replySignature?: string; default: boolean };

export type Summary = {
	id: string;
	threadId: string;
	mailboxId: string;
	mailboxRole: string;
	accountId: number;
	from: Address[];
	to: Address[];
	cc: Address[];
	subject: string;
	/** The whole message, in bytes. */
	size?: number;
	preview: string;
	date: string;
	seen: boolean;
	flagged: boolean;
	answered: boolean;
	hasAttachment: boolean;
	files?: string[]; // the attachments' names, for chips in the list
	important?: boolean; // the sender marked it high importance
	keywords: string[];
	/** Pinned to the top of the inbox, as Outlook's Pin. */
	pinned?: boolean;
	/** The inbox tab it belongs in: '' for what people wrote. */
	category?: string;
};

export type Attachment = { id: string; name: string; type: string; size: number; cid?: string; inline: boolean; url: string };

export type Message = Summary & {
	replyTo: Address[];
	bcc: Address[];
	attachments: Attachment[];
	body: { html: string; plain: boolean; hasRemote: boolean; trackers?: number }; // trackers: pictures taken out that only count opens
	unsubscribe?: { url?: string; mailto?: string; oneClick?: boolean };
	receipt?: { to: string }; // the sender asks for a read receipt, not answered yet
	reaction?: string; // an emoji reaction (Gmail's kind) to the message it answers
	readReceipt?: boolean; // says the message it answers was read
	/** Says that a message I sent didn't arrive, or not yet. */
	bounce?: { to: { email: string; why?: 'unknown' | 'domain' | 'full' | 'size' | 'refused' | 'unreachable'; detail?: string }[]; delayed?: boolean };
	spoofed?: boolean; // the receiving server's DMARC or SPF check failed: the sender may be forged
	/** The sender looks like someone else (impersonation, nameEmail, lookalike) or is new (first). */
	/** The sender asks to vote between these (Outlook's voting buttons). */
	vote?: string[];
	/** The votes so far, on a message I sent that asks for them. */
	poll?: { choices: { name: string; voters: Person[] }[] };
	caution?: { kind: 'impersonation' | 'nameEmail' | 'lookalike' | 'first'; known?: string };
	invite?: Invite;
	/** Encrypted with S/MIME, which Petrel can't open. */
	smime?: 'encrypted';
	/** What its S/MIME signature says; good only from the sender, by a known issuer. */
	signed?: { status: 'good' | 'untrusted' | 'other' | 'expired' | 'bad' | 'unknown'; email?: string; name?: string; issuer?: string };
	pgp?: { encrypted: boolean; decrypted: boolean; locked: boolean; error?: string; signature?: { status: 'good' | 'bad' | 'unknown' | 'other' | 'part' | 'expired'; email?: string; fingerprint?: string; learned?: boolean } };
};

/** A to-do (VTODO) in one of the user's calendars, as keel keeps them. */
export type Task = { id: string; uid: string; /** The task it is a step of, by UID. */ parent?: string; calendar: string; account: number; title: string; note?: string; due?: string; done: boolean; repeat?: string; url?: string; message?: string; created: string };

/** A row in the list: a conversation, or one message when threads are off. */
export type Item = { id: string; msgs: Summary[]; latest: Summary };

export type Prefs = {
	mode: 'light' | 'dark' | 'system';
	preset: 'slate' | 'paper' | 'fjord' | 'contrast';
	accent: string;
	density: 'compact' | 'comfortable' | 'spacious';
	layout: 'right' | 'below' | 'off';
	threads: boolean;
	rtl: boolean;
	listW: number;
	listH: number;
	rail: boolean;
	images: string[]; // senders whose images always show
	labels: Label[];
	notify: boolean; // desktop notifications for new mail
	lastAccount?: number; // the mailbox last written from: new messages start there
	lastCalendar?: string; // the calendar last given an event: new events start there
	primary?: number; // the main mailbox: Petrel opens there, and it's listed first
	favorites?: Favorite[]; // folders kept at the top of the sidebar, in order
	replyAll?: boolean; // the reply buttons answer everyone, as Gmail's default reply behavior (default the sender)
	writeFont?: WriteFont; // the text style new messages are written in, as Gmail's and Outlook's (default the reader's own)
	writeSize?: WriteSize;
	readSize?: ReadSize; // how large messages are shown (default as they are)
	undoSend?: number; // seconds a sent message waits, so Undo can still stop it (default 5)
	advance?: 'older' | 'newer' | 'list'; // where the reader goes after a conversation is archived or deleted (default older)
	recentSearches?: string[]; // the last searches, newest first, shown under an empty search box
	vips?: Vip[]; // people whose mail stands out, as Outlook's favorite people and Apple Mail's VIPs
	vipOnly?: boolean; // notify only of their mail
	searches?: SavedSearch[]; // searches kept in the sidebar, in order
	calendars?: Record<string, { name?: string; color?: string }>; // how calendars look here, by ID
	apart?: string[]; // contacts looked alike but aren't one person: their addresses, joined
	unsubscribed?: string[]; // senders left from Manage subscriptions, so the list says so
	workStart?: number; // working hours, for Share availability: from this hour (default 9)
	workEnd?: number; // to this hour (default 17)
	monthWorkDays?: boolean; // the month shows the days worked only
	workDays?: number[]; // the days worked, 0 Monday to 6 Sunday (default Monday to Friday)
	tabs?: boolean; // the inbox in tabs as Gmail sorts it: primary, newsletters, notifications (default on)
	senderTabs?: Record<string, Category>; // senders whose mail I put in a tab of the inbox, by address
	markRead?: number; // seconds an open message waits before it's marked read; -1 never, as Outlook offers (default 0)
	quickSteps?: QuickStep[]; // the user's one-click actions, as Outlook's Quick Steps
	nudges?: boolean; // "Received 3 days ago. Reply?" on mail from people still unanswered, as Gmail's nudges (default on)
	highlights?: Highlight[]; // colours for mail in the list, as Outlook's conditional formatting; the first that matches wins
	swipeRight?: SwipeAction; // what swiping a row to the right does on a phone (default archive)
	swipeLeft?: SwipeAction; // and to the left (default trash)
	eventMinutes?: number; // how long a new event takes (default 60)
	eventEarly?: boolean; // and ends five or ten minutes early, as Google's speedy meetings
	eventReminder?: number; // minutes before a new event it reminds of itself; -1 not at all (default 15)
	previewLines?: 0 | 1 | 2 | 3; // lines of a message shown in the list below its subject (default as the density has it)
	copyMe?: 'cc' | 'bcc'; // what I write goes to me too, as Outlook offers
	holidays?: HolidayRegion; // whose public holidays the calendar shows (default none)
	clock?: '12' | '24'; // hours of a day, 12 with AM and PM or 24 (default as the language has it)
	weekStart?: 0 | 1 | 6; // the first day of a week: Sunday, Monday or Saturday (default as the language has it)
	keys?: OwnKeys; // keys of one's own for what single keys do, as Gmail's custom shortcuts
	keysOff?: boolean; // single keys such as E and R do nothing, as Gmail and Outlook offer
	zone2?: string; // a second time zone beside the calendar's hours, as Outlook shows (IANA name)
};

/** The categories of the settings. */
export type SettingsSection = 'look' | 'read' | 'write' | 'notify' | 'calendar' | 'labels' | 'steps' | 'boxes';

/** A search kept in the sidebar, in one mailbox or all. */
export type SavedSearch = { name: string; q: string; a: 'all' | number };

export type WriteFont = 'sans' | 'serif' | 'mono';
export type WriteSize = 'small' | 'large';
export type ReadSize = 'small' | 'large' | 'huge';

export type SwipeAction = 'archive' | 'trash' | 'read' | 'star' | 'none';

/** A colour for messages in the list: from a sender, with words in the
 * subject, or sent to me directly. Every condition given must hold; a rule
 * with none matches nothing. */
export type Highlight = { color: string; from?: string; subject?: string; toMe?: boolean };

/** Several actions in one click, as Outlook's Quick Steps: mark read, star,
 * label, then move (archive, trash, inbox or a folder's ID). */
export type QuickStep = { name: string; read?: boolean; star?: boolean; label?: string; move?: string };

/** A newsletter sender, as Manage subscriptions lists them. */
export type Subscription = { name: string; email: string; count: number; unread: number; latest: string; subject: string; message: string; ids: string[] };

/** An inbox tab: what people wrote, the lists one is on, what machines send. */
export type Category = 'primary' | 'newsletters' | 'notifications';

/** A folder kept in Favorites: a role, label or folder ID, in one mailbox or all. */
export type Vip = { email: string; name?: string };
export type Favorite = { f: string; a: 'all' | number };

export type Label = { name: string; color: string };

/** An attachment in the compose window: uploading, uploaded, or a part of
 * another message (forwarding, or reopening a draft). */
export type OutFile = { key: number; name: string; size: number; type: string; upload?: string; message?: string; part?: string; progress?: number; error?: string; /** Given another name here. */ renamed?: boolean };

/** An attachment dragged from a message, onto the desktop or a message
 * being written. */
export type DraggedPart = { message: string; part: string; name: string; size: number; type: string };
export const PART_TYPE = 'application/x-petrel-attachment';

/** Text kept to insert while writing. */
export type Template = { id: number; name: string; subject: string; html: string };

/** A message waiting to be sent later. */
export type Scheduled = { id: number; accountId: number; sendAt: string; subject: string; recipients: string; error?: string };

export type Compose = {
	key: number;
	accountId: number;
	to: string;
	cc: string;
	bcc: string;
	subject: string;
	html: string;
	replyTo?: string;
	/** The message this answers or forwards, while it's written under it. */
	at?: string;
	mode?: 'reply' | 'replyAll' | 'forward';
	/** Answers a message that came without my address on it, as a blind copy does. */
	hidden?: boolean;
	/** The pictures of the message quoted may load. */
	images?: boolean;
	draftId?: string;
	/** The server knows its draft by this, also when the answer to a save got
	 * lost: the next one replaces it still. */
	draftKey?: string;
	identityId?: number;
	encrypt?: boolean; // OpenPGP
	sign?: boolean;
	followUp?: number; // days to wait for a reply before a reminder; 0 or none: no reminder
	important?: boolean; // sent as high importance
	receipt?: boolean; // asks for a read receipt
	separately?: boolean; // one copy to each To recipient, as Gmail's multi-send
	vote?: string; // choices to vote between, separated by ";" (Outlook's voting buttons)
	attachments: OutFile[];
	min: boolean;
	max: boolean;
	showCc: boolean;
	/** My own address, put on Cc or Bcc by the setting for it. */
	copy?: string;
};

/** A sent message waiting for a reply ("remind me if there's no reply"). */
export type FollowUp = { id: number; accountId: number; subject: string; recipients: string; sentAt: string; dueAt: string; due: boolean; sentId?: string };

export type Person = { email: string; name?: string; status?: string; kind?: 'room' | 'resource' };

export type Room = { email: string; name: string; kind: 'room' | 'resource' };

export type Busy = { start: string; end: string };

/** How a series repeats: days are weekdays from Monday, 0; nth is for the nth
 * such weekday of a month, -1 the last; until is a day, as 2027-03-31. */
export type RepeatRule = { freq: 'daily' | 'weekly' | 'monthly' | 'yearly'; interval: number; days?: number[]; nth?: number; until?: string; count?: number };

/** An event, or one occurrence of a repeating one. */
/** A file of an event: a link, or one inside the event, which has an id. */
export type EventFile = { name: string; url?: string; id?: string; type?: string; size?: number };

export type CalEvent = {
	id: string;
	href: string;
	calendar: string;
	account: number;
	color: string;
	uid: string;
	title: string;
	start: string;
	end: string;
	allDay: boolean;
	location?: string;
	description?: string;
	repeat?: string;
	/** A custom repetition Petrel can show and change. */
	rule?: RepeatRule;
	/** One of a series: when it starts by the series' rule. */
	occurrence?: string;
	/** Changed apart from its series. */
	exception?: boolean;
	/** Out of office: on keel the mailbox answers automatically meanwhile. */
	away?: boolean;
	/** Focus time: notifications of new mail wait until its end. */
	focus?: boolean;
	/** Where its owner works that day. */
	place?: WorkPlace;
	/** Whether its time counts as taken; without it the event doesn't say. */
	show?: 'busy' | 'free';
	/** Others who see the calendar only learn when it is. */
	private?: boolean;
	/** Its own colour by its CSS name, if not the calendar's; color is the one to show. */
	tint?: string;
	/** Called off, but kept in the calendar. */
	cancelled?: boolean;
	/** Private in someone else's calendar: only its time is known. */
	locked?: boolean;
	/** The event's link, such as its video call in keel Chat. */
	url?: string;
	files?: EventFile[];
	/** Minutes before the start a reminder goes off (VALARM). */
	reminder?: number;
	organizer?: Person;
	attendees?: Person[];
};

export type WorkPlace = 'office' | 'home' | 'other';

/** What of a series a change is for: all of it, only this one, or this and the later ones. */
export type SeriesScope = '' | 'this' | 'following';

/** An event in a message: method is REQUEST for an invitation, CANCEL, REPLY
 * for an answer, COUNTER for another time proposed, or PUBLISH or nothing. */
export type Invite = { method: string; part: string; status?: string; event: CalEvent; checked?: boolean; conflicts?: string[]; /** Cancelled, and still in my calendar. */ held?: boolean; /** A later version of the event. */ revised?: boolean; /** Next to my calendar's event: changed since, or out of date. */ change?: 'new' | 'old'; was?: { title: string; location: string; start: string; end: string; allDay: boolean }; /** Surely from the organizer. */ trusted?: boolean; /** On an answer to an invitation of mine: how everyone answered so far; was is the event then. */ guests?: Person[]; /** My calendar has the change by now. */ taken?: boolean };

export type CalendarInfo = { id: string; account: number; email: string; name: string; color: string; shared?: boolean; meetings?: boolean; kept?: boolean };

/** A calendar subscribed to by its address, read-only. */
export type Feed = { id: string; name: string; color: string; url: string };

/** A page where others book a time; hours are those of Sunday to Saturday,
 * in minutes after midnight. */
export type BookingPage = { id: number; slug: string; active: boolean; title: string; note: string; calendar: string; minutes: number; hours: { on: boolean; from: number; to: number }[]; zone: string; buffer: number; notice: number; horizon: number; location: string; video: boolean };

export type CalendarShare = { email: string; name?: string; write: boolean };

/** With news it is about mail that came: who wrote it, and what opens it. */
export type Toast = { id: number; msg: string; undo?: () => void; error?: boolean; news?: { who: string; open: () => void } };

/** A profile card from keel's company directory (found: false for everyone else). */
/** Someone in the address book, saved by the user or learned from mail. */
/** Another time for an event: when says it in words, for the mail. */
export interface Proposal {
	start: string;
	end: string;
	note: string;
	when: string;
}

/** What else is known about a contact; phones are further numbers. */
export interface ContactDetails {
	phones: string[];
	title: string;
	address: string;
	website: string;
}

export interface Contact {
	email: string;
	name: string;
	phone: string;
	company: string;
	notes: string;
	groups: string[];
	/** Further addresses. */
	others?: string[];
	/** 1990-05-12, or --05-12 without the year. */
	birthday?: string;
	more?: ContactDetails;
	saved: boolean;
	uses: number;
}

export interface ProfileCard {
	found: boolean;
	/** In the user's address book. */
	saved?: boolean;
	/** What the user wrote down about them. */
	contact?: Contact;
	name?: string;
	email?: string;
	company?: string;
	job_title?: string;
	department?: string;
	office?: string;
	phone?: string;
	mobile?: string;
	manager?: { user_id: string; name: string; email: string };
	direct_reports?: number;
}

/** A sweep that goes on: of a sender's mail in the inbox, only the newest
 * stays, or what is younger than some days. */
export type StandingSweep = { accountId: number; account?: string; email: string; name: string; keep: 'newest' | 'old'; days: number; action: 'archive' | 'trash' };
