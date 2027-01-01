# Changelog

All notable changes to Petrel are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and Petrel adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before v1.0.0, minor versions may contain breaking changes; a release that needs steps from you when updating lists them first.

## [Unreleased]

## [0.56.0] - 2027-01-01

### Changed

- Folders are made, renamed, moved, deleted, emptied and marked as read at once, without waiting for the server. If it says no, they go back, and the name you typed is still there to change.
- So are calendars: made, renamed, recoloured and deleted ones change at once, together with their events, and so do calendars you subscribed to.

### Fixed

- A new folder no longer opens by itself when you went somewhere else while it was being made.
- Renaming or moving a folder twice in a row works while the first change is still on its way.
- The list stays in place when the open folder is renamed or moved.
- What you type into an answer that is still opening is kept when you go to another message meanwhile.
- A link in a message just moved to Spam asks before it opens, also while the folder is still loading.
- Reloading the page while it looks for your calendars no longer leaves the calendar saying there are none for two minutes.
- A calendar’s colour goes back to what it was when the server doesn’t take the new one.
- Closing or reloading the page while a draft is being saved no longer leaves the draft in Drafts twice.
- Deleting, moving, marking or saving can’t hit another message when a folder was deleted and made anew on the server meanwhile (IMAP).

## [0.55.3] - 2026-12-31

### Security

- Opening a message could change someone else’s event in your calendar: an invitation file with two events, one of the sender’s and one that passed for the organizer’s, was taken over by itself. Such a file is no longer treated as an invitation.
- Saying yes to an invitation that has the ID of another organizer’s event no longer replaces that event: Petrel says whose it is. Saying no to it leaves your answer to the other one alone.
- Taking a proposed time only moves events you organize.

### Changed

- Invitations show the organizer’s address next to the name when the message is from someone else.

## [0.55.2] - 2026-12-31

### Security

- OpenPGP keys that come with mail, or are looked up, are kept for their sender’s address only. Before, a key was kept for every address written in it, so that a stranger’s key could take the place of someone else’s, and mail encrypted to them could be read by the stranger. Keys learned this way so far are forgotten; they come back with the next message opened, or when writing to someone. Keys you imported or made stay.
- A message that fails its domain’s checks brings no key.
- “Signed by” names the sender only when the key is kept for their address. Before, it named an address written in the key, whoever sent the message.
- Text and files added around an OpenPGP signature no longer pass as signed: Petrel says that only part of the message is.
- Encrypted messages of more than 50 MB, or cut short, aren’t shown any more: their signature could show as good without having been checked.

### Changed

- An OpenPGP signature with a key that came along with mail says so, and one with an expired or revoked key no longer reads as forged.

## [0.55.1] - 2026-12-31

### Security

- A forged text could show as signed: put into a genuinely signed message with bare line feeds, some mail servers read it, while Petrel checked the original. Such messages no longer count as signed, and a signature only holds when the text and files shown are the ones it was made for. Only 0.55.0 had this.
- A signature with an oversized RSA key could keep the server busy for half a minute each time the message was opened. Keys above 8192 bits aren’t checked.

## [0.55.0] - 2026-12-31

### Added

- Messages signed with S/MIME, as many companies and authorities send them, say whether the signature fits: signed by the sender and unchanged, changed on the way, signed by someone else, or from an issuer Petrel doesn’t know. Whether a certificate was revoked isn’t looked up.
- The calendar’s keys can be changed as those for mail: press ?, click a key and press another.

### Fixed

- The list of shortcuts scrolls: in most windows its lower part, with the search operators, was cut off.
- Changes made quickly one after the other end as the last one: a star taken off again, a label, an event moved twice or a color could end as the first one when the server was slow.
- A setting changed just before the window closes is kept, also when it was already on its way.
- A contact, event or task deleted just before the page is reloaded doesn’t show up again until the next reload.

## [0.54.0] - 2026-12-31

### Changed

- On a touchscreen, small controls are easier to hit: filters, attachments in the list, colors, the menus of folders, a sender’s name and the line with the recipients.

### Fixed

- A draft closed and opened again right away has what was written last; over a slow connection it came back with its older text.
- An event deleted right after it was added is gone, also over a slow connection; it used to stay in the calendar. It can be dragged elsewhere right away as well.
- The hint of a button no longer stays on the page after the button is gone.
- The accent colors in the settings have names in your language, and a screen reader says which one is chosen.

## [0.53.0] - 2026-12-31

### Added

- A click on a time in an event, a proposal or a booking page lists the times below it, as in Google Calendar; for the end, with how long each makes it. Typing works as before.
- Quick steps come with suggestions to add with a click, such as “Read and delete”.
- When an address typed for a contact already belongs to another, the form offers to merge the two at once. What both had stays, and it can be undone.

### Changed

- In a narrow reading pane and on a phone, a message’s date stands beside its sender, as in Gmail, instead of taking a line of its own with the buttons. Forward is in the message’s menu there.
- On a phone the button to write shrinks to its pencil while you scroll down the list, so it covers less of it.
- An open task is shorter: date, repetition and the bin share a line.

### Fixed

- Adding a contact with an address someone in your contacts already has no longer writes over their name, numbers and notes. The form says whose it is.
- A double click on an event that was made just now opens it to edit; before, it could show only the summary.
- On a phone, a tap on a sender’s name in a conversation shows who they are; before, it folded the message.
- The inbox tabs fit in a narrow list, also in German and with counts on all three.
- “Search” in the calendar’s bar is no longer cut off in German, and the search field’s / hint goes once something is typed.

## [0.52.1] - 2026-12-31

### Fixed

- The first words of signed messages and of winmail.dat are in the list for mailboxes read over JMAP too, such as keel’s. There the line was still empty.

## [0.52.0] - 2026-12-31

### Added

- Keyboard shortcuts of your own, as in Gmail: press ?, click a key and press another. If something else had that key, the two change places, so nothing is left without one. Backspace brings back a single one, a button all of them.

### Changed

- Changing a series of events shows on all its days at once, whether edited, dragged or given a colour; before, the form waited for the server. If it can't be saved, the form comes back as you filled it in.
- A message added to the tasks is in the list at once, and Undo takes it away again.

### Fixed

- Removing attachments is quick for messages with many parts inside each other, too.
- A message whose attachments were removed stays marked in the list as the open one, also where the mail server then starts a new conversation with it.
- An event dragged right after another one no longer jumps back for a moment when the first is saved.
- The list shows the first words of messages that are packed whole in one file: signed ones (S/MIME) and Outlook’s winmail.dat. That line was empty.

## [0.51.0] - 2026-12-31

### Added

- Drag messages from the list further than to a folder, as in Outlook: into a message you're writing, and they are attached whole; onto Calendar, for an event with the message's people, text and date; onto Tasks; or onto the desktop, to keep one as a file (Chrome and Edge).
- Remove attachments from a message, as in Outlook, to save space: with the bin on a file, or all of them from the message's menu. The message stays with its text, date, labels and star; the original goes to Trash, and Undo brings it back. Not for signed or encrypted messages.

### Fixed

- When the rest of a conversation can't be loaded, such as your own answers in Sent, Petrel says so and offers to try again. Until now it showed what it had, as if that were all.
- Emptying Trash or Spam no longer brings the messages back for a moment when the list was just being refreshed.

## [0.50.0] - 2026-12-31

### Added

- Drag an event from the hours of the calendar up to the all-day row, and it takes the whole day; drag it down again, and it gets a time.
- Make an event of whole days longer or shorter by dragging either end of its bar, in the week and in the month. In the hours, the upper edge now changes when an event begins, as the lower one changes when it ends.
- Write a message in a window of its own, as in Gmail and Outlook: with the new button in the compose window, with Shift and a click on Compose, or with Shift+C. Sending or closing it hands the message back, so Undo stands where the rest of your mail is; another button brings it back while you write.
- Drag mail kept in files (.eml or .mbox) from your desktop onto a folder, or into the list of the folder shown, and it is put there, as in Outlook. Until now that took the settings.

### Fixed

- Undo after moving an event shows at once. The calendar kept the event where it was for a moment, and dragging it then went by the wrong times.
- What you typed in the last moment before a tab is closed is kept in the browser, too.

## [0.49.1] - 2026-12-31

### Security

- Links on parts of a picture (image maps) ask before they open as well, if they pretend to lead somewhere else or are in spam. Until now they opened without asking.
- The same questions come on the page for printing. There, links in spam opened without asking.
- Before its links are guarded, nothing in a message can be used, by mouse or by keyboard, whatever its styles say.

## [0.49.0] - 2026-12-31

### Added

- Find something in the open conversation with Ctrl+F or ⌘F, or from the More menu: every message is searched, folded ones too, and quotes when it is nowhere else. Enter and Shift+Enter go through what was found, and accents don't matter. Ctrl+F once more opens the browser's own search.
- Add a note to your answer to an invitation, in the message or in the calendar: “Ten minutes late” goes to the organizer along with your Yes, Maybe or No. If you answered already, the note can follow on its own.

### Changed

- Earlier messages are folded away and dark mode fits as soon as a message's text is there, not only once all its pictures have loaded.

### Fixed

- What you star, label, mark as read, archive or delete while the list is being refreshed stays that way. Before, the star could go out again, or the message come back, until the next refresh.
- A message begun right after Petrel opens gets its sender and signature. Before, both were missing if the mailboxes hadn't loaded yet.

### Security

- A link that pretends to lead somewhere else, and any link in spam, asks before it opens from the first moment. Until now it opened without asking while the message's pictures were still loading, and a sender can make that take long.

## [0.48.1] - 2026-12-31

### Security

- A message made to be slow, with a winmail.dat of very many files or with very many or deeply nested parts, could keep the server busy for minutes. What is read of one message is limited now: 200 files unpacked and 1,000 parts. Beyond that, winmail.dat and smime.p7m stay there as files to download.

## [0.48.0] - 2026-12-31

### Added

- The files in Outlook's winmail.dat are listed one by one, to open, save and send on.
- Messages signed with S/MIME that came as nothing but a file smime.p7m are shown with their text, pictures and files. The signature itself isn't checked.
- A message encrypted with S/MIME says so, and how to open it, rather than look empty.

### Changed

- A reaction shows below the message at once, and Undo takes it back before it is sent.
- Answering an event in the calendar, unsubscribing, renaming calendars and contact groups, putting people in groups and rescheduling messages show at once, without waiting for the server. If it fails, all is put back.

### Fixed

- When the browser blocked the page to unsubscribe on, Petrel said it had opened. It now says what to do.
- Selecting a whole folder stopped partway when new mail came in meanwhile.
- Messages with a small mistake in their header looked empty, with a file called "attachment" in place of the text. They are read as other mail programs do.
- A message whose text has a file name looked empty too, on IMAP and POP3 mailboxes. Its text is shown.
- Umlauts and other characters turned into � when the sender's program didn't say how they are written. Quotes, dashes and € in mail from older Windows programs were missing.
- Lines that the sender's program broke at 70 characters are joined again, so text fills the width, also on a phone.
- Addresses separated by semicolons, or names with a comma and no quotes, were taken for one broken address, so a reply to all couldn't be sent.
- Attachments kept their name only if it was written by the rules: names with spaces or umlauts became "attachment".

## [0.47.1] - 2026-12-31

### Fixed

- Photos sent within the text of a message, as phones do, weren't shown anywhere on JMAP mailboxes such as keel's. They are listed below the message, and in the list.
- Text below a photo or a document in the middle of a message was missing on IMAP and POP3 mailboxes.
- Files marked as part of the text by the sender's program, but not shown in it, were hidden. They are listed below the message now.
- When a picture in the text couldn't be loaded while forwarding a message or opening a draft, it was lost without a word. It is attached instead, and Petrel says so.
- When free times couldn't be checked, the calendar still suggested times as suiting everyone. It says so now, with a button to try again.
- Petrel says so when a discarded draft couldn't be deleted on the server.

## [0.47.0] - 2026-12-31

### Added

- Rename an attachment before sending it: the pencil on the file. Its ending stays, even if you leave it out.
- Messages can be shown smaller or larger: Settings → Reading → Text size of messages.

### Changed

- Answers to invitations, votes and saved contacts show at once, without waiting for the server. If something can't be saved, it goes back, and a contact's form opens again as it was typed.

### Fixed

- Undo right after ticking off a task undid what came before it on a slow connection.
- When a second message came while the note about the first was showing, nothing was said about it.
- Blocking a sender says so, and its Undo lets them through again: it only brought the message back.
- Opening another message right after blocking a sender could move that one to the trash.
- On a slow connection, a note's Undo stayed on offer while something newer was being saved, and undid the wrong thing.
- Selecting a whole folder while it was still loading could freeze the page, and without a connection it asked the server over and over.
- Emptying the trash or spam shows at once. If it fails, the messages come back instead of the folder looking empty, and a folder opened meanwhile keeps its list.
- Answering an invitation in the calendar and opening another event right after showed the answer on that one.

## [0.46.0] - 2026-12-31

### Added

- Snooze and Send later take a time as you type it: “Fri 9 am”, “in 2 hours”, “3 days”, and the same in German.
- ⌘ Shift C and ⌘ Shift B, with Ctrl on Windows, open Cc and Bcc while writing.

### Changed

- A new or changed event stands in the calendar at once, without waiting for the server. If it can't be saved, it opens again as it was typed. A new task is in the list at once, too.
- Contacts show that they are loading. The list was blank until then.

### Fixed

- On a phone, Back closes what covers the page: a message being written, which is kept as a draft, the settings or the menu. It left the page below instead, unseen.
- Tab goes from To to the subject. It stopped at Cc/Bcc, and the subject typed blind opened those fields instead.

## [0.45.0] - 2026-12-31

### Added

- Colleagues with a profile picture in keel are shown with it in place of their initials: in the list, in messages, on the card over a name, in search and in the contacts, and your own in the account menu. A message that may be forged, or is in Spam, keeps the initials.

### Fixed

- A message sent just before Petrel was opened and arriving just after could go without its notification.
- A notification names the message that just came. It named the one with the latest date, which could be one told of before.
- After a pause in the connection, such as sleep, what came meanwhile is told of. It only stood in the list.

## [0.44.0] - 2026-12-31

### Changed

- Labels, and the folder of a message found, stand before the subject in the list, as in Gmail. They had a line of their own, so more messages fit on the screen now, and the compact list shows them too.
- A message with an invitation says “Event” with a calendar in the list, where it had the name of its file, such as “invite.ics”.
- The search field is wider and in the middle of the bar, so a longer search can be read whole.
- In an invitation Yes, Maybe and No are one control that shows your answer, with what else you can do below it.
- In the search options a size can be typed once larger or smaller is chosen, and the boxes stand in line with the fields.
- Z goes on undoing: after the last move the one before it, up to five minutes back. Undone messages are back in the list at once, without waiting for the server.
- Back returns to where you were in the list, from the calendar, a search or another folder. It went to the top.

### Fixed

- In a narrow reading pane the notes above a message, such as that you don't often hear from its sender, stood further in than its text.
- A new message could go without its notification when the list had loaded it already and another was read at that moment.
- The star of a message in the list could not be clicked with the mouse: the buttons that come up on the row lay over it.

## [0.43.0] - 2026-12-30

### Added

- Calendar: where you work, as in Google Calendar and Outlook. The button beside the days of a week says for one or several days whether it's the office, home or another place, once or every week. It stands under the day, keeps no time, and colleagues who see your calendar see it too.

### Changed

- An HTML message that is only text, as most answers are, no longer sits in a frame within its card. Newsletters and other designed mail keep their sheet of paper.
- Attachments have a line of their own above them with how many there are, next to downloading or saving them all.
- A week within one month names it once: "Mar 7 – 13, 2027".

### Fixed

- A file still uploading in an answer under its conversation was lost when you went to another conversation. It arrives now, and the draft is saved with it.
- Forwarding a message that couldn't be loaded, such as without a connection, sent only its first lines and none of its files. Petrel says so now instead of opening it.
- A double click on Reply, or on a draft, could open it twice on a slow connection.
- The calendar's title was cut off on some screens in a week that spans two years, times broke in the middle in an event's card, and on phones one color stood alone in a second row.
- Newsletters made smaller to fit touched the right edge of their sheet.

## [0.42.0] - 2026-12-30

### Added

- Drag a message to another tab of the inbox, as in Gmail, and all mail from its sender goes there from then on. "Move to…" (V) offers the tabs as well. Settings › Reading lists the senders you sorted, to change or undo.
- Copy, cut and paste events in the calendar with Ctrl or ⌘ and C, X and V, as in Outlook and Google Calendar: they go where the pointer is, to another time, day or week. A right-click on an event or on free time offers the same.
- Select several events in the calendar with Ctrl or ⌘ and a click, or all shown with Ctrl+A or ⌘A, as in Outlook: drag, copy, cut, recolor or delete them together, with one Undo for all. Of a repeating event only the days you selected change.

### Fixed

- Mail from senders with a word such as "alerts" or "notify" in their name or domain, but not before the @, was in none of the inbox's tabs on IMAP mailboxes. It is under Notifications now.
- A task ticked off just while the list was being refreshed could show as open again until the next refresh.
- New mail was not announced when another message was read or deleted elsewhere, such as on your phone, at the same moment.
- What you typed right after Reply, while the answer was still opening, was taken for shortcuts: an E could archive the conversation. It goes into the answer now.
- Discarding an answer written under its conversation left its draft in Drafts.

## [0.41.1] - 2026-12-30

### Security

- A changed invitation or a guest's answer changes your calendar by itself only if your mail server proved who sent it (DMARC, or DKIM or SPF for the sender's domain). Before, it was enough that nothing spoke against the sender, so a guest could have moved an event in the organizer's name. Without proof, Petrel asks you first. That includes mailboxes whose server notes its checks where a sender could have written them too, as Gmail's does.

## [0.41.0] - 2026-12-30

### Added

- When the organizer moves or changes an event you have, opening the mail brings your calendar up to date, as in Gmail and Outlook. The message shows what it was before, and your answer stands unless the time changed. If the mail doesn't surely come from the organizer, Petrel asks you first.
- An invitation that is out of date says so, and when the event is now.
- When someone answers your invitation, the message shows how everyone answered so far. One click there, or on the event in your calendar, writes a reminder to those who haven't.
- The small month beside the calendar has a dot on days with events, as Outlook marks them, and shows public holidays in red.
- Pick several recipients of a message with Shift and a click, and drag them together to another line, such as from To to Bcc.

### Fixed

- An answer to your invitation is put on the event when you open the mail, on calendar servers that don't do so themselves (keel's does).

## [0.40.0] - 2026-12-30

### Added

- Choose how times are written, 1:00 PM or 13:00, in the settings under Appearance: for the list, messages and the calendar.
- Choose the day a week starts on, Monday, Sunday or Saturday, in the settings under Calendar.
- Turn off the keyboard shortcuts with single keys in the settings under Reading, as in Gmail. Arrows, Enter, Delete and Ctrl or ⌘ with a key still work.
- Choose how many lines of a message the list shows below its subject, from none to three, in the settings under Appearance.
- Get a copy of what you write: a setting under Writing puts your own address on Cc or Bcc, as in Outlook. It follows the address you write from, and you can take it off any message.
- Public holidays in the calendar: choose Germany or one of its states, Austria, Switzerland, the United States, or England and Wales in the settings or by the + beside the calendars. They show in every view and on paper, are shaded like a day off, and no free times are offered or suggested on them.

### Fixed

- Times to snooze or send later, and the dates shown when you point at a message's time, were in the browser's language instead of Petrel's.

## [0.39.0] - 2026-12-30

### Added

- All mail in the sidebar, as in Gmail: every folder but Trash and Spam in one list, with the folder on each message that isn't in the inbox. What you archive there stays in the list.
- An answer or a forwarded message comes from the address the mail was written to, if that is another address of the mailbox, as in Gmail and Outlook.
- Petrel warns before you answer everyone on a message you got as a blind copy, and offers to answer the sender only.
- Give a single event a color of its own, as in Google Calendar and Outlook: in the event, or with a right-click in the calendar. It is kept in the calendar itself (COLOR, RFC 7986), and only you see it on an event you're invited to.
- A cancelled event that is still in the calendar is struck through and says so. It no longer reminds you, and its time counts as free.
- Search by kind of file, as in Gmail: `has:pdf`, `has:document`, `has:spreadsheet`, `has:presentation`, `has:image`, `has:video` and `has:audio`, also with a minus. Outlook's `hasattachments:yes` and `received:today` work too.
- The search options have the folder to look in, words to leave out, a range of days and the kind of attachment.

### Changed

- Messages you sent show who they went to in search results, too.

### Fixed

- Answering everyone no longer puts your own other addresses on Cc.
- After you changed something on an event you're invited to, such as its reminder, the organizer's next update was taken for an old one when you answered it.

## [0.38.2] - 2026-12-30

### Fixed

- An answer given in a calendar someone shared reaches the organizer again; 0.38.1 left it to the calendar server, which sends none there.
- Proposing another time for an event the calendar already has sends one message, not a "maybe" as well, on servers that can be asked not to (Schedule-Reply).

## [0.38.1] - 2026-12-30

### Fixed

- A changed answer to an invitation reaches the organizer once. On calendar servers that send answers themselves, such as keel's, Petrel mailed a second one, from the message and from the calendar.

## [0.38.0] - 2026-12-30

### Added

- Settings › Calendar says how new events start out: their length, their reminder, and whether they end 5 or 10 minutes early, as Google Calendar's speedy meetings.
- Files of an event: link to them from the provider's file picker or by their address, and open them from the event. Files that came inside an invitation, as Outlook sends them, can be downloaded.
- An invitation in a message says how often it repeats, all of its days, who else is invited and which files it has, and leads to its video call and to its day in the calendar.
- An event called off by mail can be taken out of the calendar from the message, for servers that leave it there.

### Fixed

- The calendar keeps the day it shows when the page is loaded again, and the address can be shared or bookmarked. A reminder's notification opens the day of its event, not today.
- Accepting a change to one date of a series no longer replaces the whole series in the calendar with that date. Reminders set on an event stay when its invitation is answered again, and declining marks an event the calendar already has.

## [0.37.1] - 2026-12-30

### Fixed

- Booking pages count every attempt to book, not only those that succeed, and turn down a time they don't offer without reading the calendars again. Nobody can keep other guests waiting that way.

## [0.37.0] - 2026-12-30

### Added

- Booking pages, as Google Calendar's appointment schedules: Calendar › Booking pages makes a link where others pick a time that is free in your calendars, by their own clock and without an account. Length, bookable hours, gaps, notice, place and a video call are up to you. The booking lands in your calendar, the guest gets an invitation and you get a mail with their message. By a link in the invitation guests move or cancel their booking themselves, and the time of one who declines is free again. While writing, Share availability inserts the link.
- Sweep can go on by itself, as in Outlook: “Keep doing this” leaves only a sender’s newest message in the inbox, or takes out what is older than some days. Starred and pinned mail stays. Settings › Mailboxes lists these senders and stops them.

### Fixed

- A folder just made, moved or deleted no longer jumps back when an older answer of the server arrives late.
- A reminder no longer takes the place of an Undo that is still showing; it waits its turn, and several come one after the other.
- Deleting an account also deletes its templates, signatures, subscribed calendars, scheduled messages and other leftovers from Petrel's database.

## [0.36.0] - 2026-12-30

### Added

- Clean up a conversation, as in Outlook: More › Clean up conversation puts earlier messages in the trash that a later one quotes completely. Unread, starred and labeled ones stay, and those with files; Undo brings the others back.
- Sweep a sender's mail out of the inbox, as in Outlook: More › Sweep mail from… (also with a right-click in the list) moves all of it, all but the newest, or what is older than 10 days to a year, to the trash or the archive. It says how many messages that is, and can set up a filter that does the same with new mail; Undo takes both back.
- Several signatures, as in Gmail and Outlook: keep them by name in Settings › Mailboxes › More signatures, and pick one while writing with the signature button. They are there for every address, and the one picked stays when the sender changes.

### Fixed

- Filters that set a label with umlauts, capitals or spaces, saved before 0.35.1, are put right by themselves; there's no need to save them again.
- Clearing out a sender's mail takes all of it, not only the newest 100 messages.
- A long list no longer loses messages when it refreshes. It happened below the first 50, with mail whose date is older than when it came in, as imported or delayed mail has.
- A message from further down a long list opens again after it was deleted or archived and Undo brought it back.

## [0.35.1] - 2026-12-30

### Fixed

- Labels with umlauts or other letters beyond a to z, such as “Büro”, work on every mail server, in filters too. Save filters that set such a label again.

## [0.35.0] - 2026-12-30

### Added

- Select several files in Files, with the box on each, Ctrl or Shift and a click, Shift and the arrows, X or Ctrl+A: download them as one ZIP, send them in one email or save them to keel Office together.
- Hold Alt or Ctrl while dragging an event in the calendar to copy it to another time or day. One with guests opens first, before anyone is invited.
- Change a repeating event from one date on: “This and all following” now stands beside only this one and the whole series, also when you drag it.
- Every change of a repeating event can be undone, with the dates that differ or were left out as they were.
- A new filter can run on the messages in the inbox right away, and its label is picked from your own.
- Give a message waiting to be sent another time, or edit it: both are in the Scheduled list now, as in Gmail and Outlook.

### Changed

- Disconnecting a mailbox, or leaving a shared one, asks first and says what goes with it. The list of mailboxes has a button to each one's settings.
- A page that doesn't exist says so more helpfully and leads back to your mail; after an error you can try again right there.

### Fixed

- A filter that sets a label with capitals or spaces in its name sets the label Petrel shows. Save older ones again to correct them.
- A new filter suggests one of your folders or the archive, not the inbox.
- On a phone, the buttons of a connected mailbox no longer run off the screen.

## [0.34.0] - 2026-12-30

### Added

- Right-click a task to mark it done, move it to today, tomorrow or next week, or delete it; and a file to open it, download it, send it on or go to its email.
- The arrows go through your tasks, X marks one done and Delete deletes it.
- Paste a list into the field for a new task, and each line becomes one. Undo takes them all away again.
- Folders inside others stand as a tree that opens and closes. Make a subfolder, or move a folder into another by dragging it or from its menu. “Move to” and the command palette name a folder with those it is in.
- Mark everything in the inbox or another folder as read, and empty Trash and Spam, from a right-click in the sidebar.

### Fixed

- A task opened again, or moved to another day, goes to its place in the list at once.
- Screen readers call the title of a task its title.
- With only one mailbox connected, its own folders show in the sidebar, and new ones can be made there.
- In the settings, the arrow keys choose between options that stand side by side.
- A folder can have the name of one that is inside another folder.
- Filters, favorites and quick steps keep working after a folder is renamed or moved. A filter whose folder is deleted is turned off, and Petrel says so.
- Deleting a folder deletes the ones inside it too, and says so before.

## [0.33.0] - 2026-12-30

### Added

- Right-click an event for a menu: edit, duplicate, delete, or answer an invitation. A double click edits it, and Delete deletes the one you're on.
- Undo after making or changing an event.
- Contacts are selected like mail: Ctrl+A or ⌘A for all, Shift with a click or an arrow for several in a row. Right-click to write to, edit or remove them, and double-click to edit one.
- Esc in the window you write in saves the draft and closes it, as in Gmail; Undo opens it again. In an answer below its conversation, Esc gives the keyboard back to the shortcuts.

### Changed

- On a phone, more than two recipients fold up to the first one and how many more there are once you go on to the subject. An address that can't be right stays in sight.

### Fixed

- Esc while dragging in the calendar leaves the event where it was, instead of moving it once you let go.
- After Enter in the search for contacts, the shortcuts work again instead of typing into the search.

## [0.32.0] - 2026-12-30

### Added

- Click or tap a recipient in a message you're writing to see the whole address, copy it, correct it or remove it.
- Space, Page Up and Page Down, Home and End scroll the open message, or the list while none is open. Space at the end of a message goes on to the next one, as in Gmail and Outlook.
- The command palette (Ctrl+K or ⌘K) also opens scheduled messages, follow-ups and your subscriptions.
- Menus work with the arrow keys, Home and End, and Tab stays in them.
- Ctrl+A or ⌘A in the list selects its conversations.
- Recipients are picked together with Ctrl+A or ⌘A, or Shift and the arrow keys, to copy, cut or delete them; pasted elsewhere, such as in Bcc, they are recipients again.

### Changed

- After Enter in the search box the keyboard is for the results: J and K go through them, Esc leaves the search, / goes back to the box.

### Fixed

- Tab stays in an open dialog (event, help, palette, scheduled messages and others) instead of wandering off into the page behind it, and closing one puts the keyboard back where it was.
- Enter on a button reached with Tab presses it.
- Shortcuts such as # no longer reach the message behind an open list of subscriptions, scheduled messages or reminders.
- J pressed right after going to a folder or a search opens its first message, not one of the list before.

## [0.31.1] - 2026-12-30

### Security

- HTML pasted from another page is always cleaned. In 0.31.0 a page that put HTML without plain text on the clipboard could get its own markup into the message being written.

## [0.31.0] - 2026-12-30

### Added

- Drag a task from the list onto a day in the calendar or its small month to set when it's due, or onto Today, Tomorrow or No date in the list. Undo puts it back.
- The command palette (Ctrl+K or ⌘K) also starts an event or a task, goes to your folders, labels, saved searches, Calendar, Tasks and Files, writes to people by name, and searches your mail for what you typed.

### Changed

- “Next week” on a task is the first day you work, as when snoozing a message.

### Fixed

- Writing an answer under its conversation, the line being written stays above the buttons instead of behind them.
- Pressing Enter in an answer no longer makes the quoted message that is folded away show up below the text.
- In an answer, Delete at the end of the text, or a selection that goes down past it, no longer takes in the quoted message that is folded away.
- Text cut or copied while writing and pasted again no longer carries the page's own styles into the message.
- Selecting everything in an answer and typing over it no longer deletes the quoted message that is folded away below.
- The label at the pointer while dragging messages has its background again.
- On a phone the note about new mail no longer covers an event being filled in.

## [0.30.0] - 2026-12-29

### Added

- The month in the calendar can leave out the weekend, or whichever days you don't work: Settings → Calendar. It prints that way too.

### Changed

- On a phone the buttons below a message being written fit in one row, and more of the text shows. Links, templates, free times, the signature and encryption are in the menu, with their names.
- Snoozing until next week brings a message back on the first day you work, not always on Monday.
- The note about new mail says who wrote and what about, and opens it. On a phone it comes from the top, no longer over Reply and Compose. Desktop notifications say so too when another folder than the inbox is shown.

### Fixed

- A message that arrives in the conversation being read no longer makes the view jump to it in a full inbox, and isn't marked as read before it was seen.
- Dragging an event of several days in the work week moves it by the right number of days when days are left out between.

## [0.29.0] - 2026-12-29

### Added

- Contacts hold more than one phone number, a job title, an address with a link to the map, and a website. They are found by them, and come along from Gmail, Outlook and vCard files, where they were left out before.
- The card over a name shows what is in your contacts about them: job title, company, phone numbers, address and notes.
- The location of an event is suggested: the addresses of your guests and other contacts, and places of your other events.

### Changed

- The form of an event is in order: when, who, where, reminder, notes and calendar, each with its icon. On a phone it fills the screen, says which date is the start and which the end, and Save stays in reach.
- Merging two contacts keeps the phone numbers of both as numbers, not one of them as a note, and importing someone again adds a new number instead of replacing the one there was.

### Fixed

- An event said “2 hasn’t answered” when several guests had yet to answer.

## [0.28.0] - 2026-12-29

### Added

- A copy of an Office file can be opened in keel Office from Files and from an attached message too, and any file saved to it while looking at it.
- Working days in Settings, for anyone who doesn’t work Monday to Friday: the work week in the calendar shows just these days, the others are shaded, and free times are only offered on them.
- Many events at the same time stay readable in the calendar’s day and week: as many as fit stand side by side, and a count opens the rest.

### Fixed

- Saving large attachments to keel Office could be stopped by the browser as a popup: the window now opens at once, and the files follow.
- What Petrel says after saving a file could not be seen while the file was open.

## [0.27.0] - 2026-12-29

### Added

- PowerPoint files (.pptx) open in Petrel too: every slide with its text, bullets, pictures, shapes and tables in place, in the colours of its design.
- Charts in PowerPoint and Word files are drawn too: columns, bars, lines, areas, pies and points, each saying its number under the pointer.
- Excel files show the charts and pictures of a sheet below its cells, and sheets that hold only a chart.

### Fixed

- On a phone, a reminder that came up while changing an event lay on its Save button for ten seconds.

## [0.26.0] - 2026-12-29

### Added

- A file over 25 MB goes as a link, as with Drive in Gmail: with a file picker such as keel Office (`PETREL_FILES`), Petrel hands it over and puts the link in the message. Photos that large can be made smaller instead. Pickers can answer with the links at once (`mode=link`, see “File picker” in the README).
- Answering everyone on a message with 20 people or more says how many it goes to, with a button to answer only the sender.
- New mail to 10 people or more outside your company says that they'll see each other's addresses, with a button that moves them to Bcc.

### Fixed

- Messages of the same second were in the wrong order in a conversation, and the list showed the oldest of them as the newest.

### Changed

- Large files take their turn on the server: eight uploads of 24 MB at once took 750 MB of memory, now about 350 MB, and more of them don't take more. Uploads arrive in the temporary directory (`TMPDIR`), which should have about 200 MB to spare.
- A draft with more than 5 MB of files is saved every half minute while you type instead of every few seconds, since each save sends the files to the mailbox again. Until then the text is kept in the browser.

## [0.25.0] - 2026-12-29

### Added

- While writing, click an attached file to look at it; pictures show a small preview.
- Photos of more than 3 MB can be made smaller with one click before they go, and sent as they were after all.
- Files that are over 25 MB together are pointed out as soon as they're attached. Petrel only said so after sending.

### Fixed

- **Files over 1 MB can be attached on the web.** They were refused with “Attachments can be 25 MB at most”. Messages with more than 1 MB of pictures in the text couldn't be saved or sent, and larger contact files not imported, for the same reason.
- A Word file made to count its lists from a billion no longer freezes the tab, and an Excel format with hundreds of decimals no longer keeps the file from being shown.

## [0.24.0] - 2026-12-29

### Added

- Attachments open in Petrel instead of a new tab or a download: PDFs, text and code, CSV files as a table, videos and sound. The arrows go through all of a message's files, and a button still opens the browser's own tab. On phones PDFs keep opening in a tab.
- Word and Excel files (.docx, .xlsx) open in Petrel too: text, headings, lists, tables, pictures and footnotes, and every sheet with its dates, currencies and percentages. With keel Office connected, a copy opens there from the same place.
- The files of an attached message open the same way, and so do those in Files.
- Search in your own folders by name (`in:clients`, `in:"Work/Clients"`), leave folders out (`-in:archive`), and look in Trash and Spam too (`in:anywhere`). After `in:` the search box offers your folders.

### Fixed

- A folder on one side of an OR counts: `in:sent OR from:anna` searched for Anna only.
- `from:me`, `to:me` and the To me filter know all the addresses you send from in a mailbox, not only its first.

## [0.23.0] - 2026-12-29

### Added

- Search takes one or the other, as Gmail does: `anna OR ben`, `from:(anna OR ben)`, `{invoice receipt}`, and a minus before a group leaves all of it out.
- Search by an attachment's name (`filename:pdf`), by Cc (`cc:`) and by day (`on:2026-12-24`, `after:yesterday`, `before:2026`). `from:me` finds what you sent.
- A minus works before `has:attachment`, `is:starred`, `label:`, sizes and dates too. It used to look for those words in the text.

### Changed

- Search understands a space after the colon (`from: anna`), the curly quotes phones type, and dates without leading zeros.
- The plain-text side of your messages, which text-only mail programs, ticket systems and mailing lists show, keeps bullets and numbers, the address behind each link, the rows of tables, and marks what is quoted with “>”. It used to be the bare words.
- The list's preview leaves out the addresses behind links in plain-text messages, and an answer that only quotes shows what it quotes without the “>” signs.

### Fixed

- Emptying a message also takes away the heading, code block or indent it had. It used to stay unseen, and everything written or pasted next ended up inside it.
- Lines joined with Backspace get one look: text pulled up into a heading becomes part of it instead of staying small.
- Text typed after something pasted that ended in bold, italics or underline is plain again.
- Lists within lists are sent as other mail programs expect them, so their numbers and indents stay right.
- Events that are over are easy to read again: they are paler, but their text no longer is. The same goes for declined ones.
- An address written into a message all at once, as phones' keyboards and dictation do, no longer stays in the field beside its chip.
- Tables pasted from Word no longer have wide empty room in every cell.

## [0.22.0] - 2026-12-29

### Changed

- The label menu starts with a field: a few letters find the label and Enter sets it, or makes a new one. With many labels the field for a new one used to be far below.
- Many events at once stay readable in the calendar's week: each takes the free room beside it, and where only slivers remain the titles run down them. More than four all-day events fold into “3 more” instead of pushing the hours out of view.
- The month shows as many events a day as its height has room for: more on a large screen, and none that run into the next week on a small one.

### Fixed

- Contact groups with umlauts and other special letters are read correctly from vCard files; “Müller” became “MÃ¼ller”. Groups imported wrongly before can be renamed in Contacts.
- Very long names no longer push a message sideways out of view, and wrap in menus, contacts and groups.
- The title of an open task is shown in full, however long.
- A message no longer goes out without a file that failed to upload: Petrel says so, and the file has a button to try again.
- A search that fails no longer shows the last folder's messages as its results; while a search runs they are dimmed.
- When something doesn't load there's a button to try again, and Petrel says what is wrong in your language instead of “Internal Server Error”. While the server restarts it tries once more by itself, and an answer that never comes ends after a minute.
- Settings changed without a connection, or just before closing the tab, are saved after all.
- A setting changed on one device no longer undoes what another device or an older tab changed meanwhile.
- Half-hour events show their title and time on one line; both were cut in half. Very short events no longer lie over the next one.
- An event of several days says on each of its days what applies there: “from 3 PM”, “All day”, “until 11 AM”. The list showed its first and last time on every day.
- Long titles in the calendar's list end in “…” or wrap on the phone instead of being cut off, and “3 more” in the month no longer runs into the next week there.

## [0.21.0] - 2026-12-29

### Added

- Tracking pixels are taken out of messages: the invisible pictures that tell a sender when and where you read their mail never load, not even after “Show images”, and aren't passed on when you reply or forward. The message says how many there were.
- Links in messages lose the parameters that only tell advertisers who followed them, such as `utm_source` and `fbclid`. Links to unsubscribe and signed links stay as they are.

### Fixed

- Answering or forwarding a message no longer loads its remote pictures, which told the sender it was opened although they were blocked. They are hidden while you write, with a button to show them, and still go along.
- A quoted message can no longer lie over Petrel's own buttons while you answer it, take on the looks of Petrel's page, or spread a wide table beyond the answer.
- Dark newsletters stay dark in dark mode; they were turned into glaring light ones.
- A message to very many people shows its preview in the list and stays in its conversation and tab, as does a newsletter that begins with a lot of styling: the list read too little of them.
- Long words in a subject wrap instead of being cut off, and a message laid out as high as the window no longer becomes endlessly long.
- Files without an ending have a file icon instead of a made-up type, and “+3” beside a message's files lines up with them.
- Words found by a search are easier to read in dark mode, and the fields of the labels in the settings have names for screen readers.

## [0.20.0] - 2026-12-29

### Added

- VIPs, as in Apple Mail and Outlook: make someone a VIP on the card over their name, and their mail is marked in the list and one click away in the sidebar. Notifications can be kept to VIPs in the settings.
- A message that goes to colleagues and to someone outside your company says so while you write it, as Gmail and Outlook do, and takes them off with one click. In an answer it speaks up only for those you add; mail that only goes outside stays as it was.

### Changed

- “3 more” on a day of the calendar's month shows all its events in a small window over it, as in Google Calendar and Outlook, instead of leaving the month. The date in it opens the day.
- A calendar with thousands of events is quicker: going from the year to a month took over a second on a slow computer.

## [0.19.0] - 2026-12-29

### Added

- The calendar shows a whole year (Y), as in Google Calendar: twelve months with a dot for each day that has something, in its calendar's color. A click opens the day or the month; on a phone a tap opens the month.

### Changed

- A forwarded message says when it was sent and to whom, as in Gmail and Outlook.
- The card shown over a sender's name is tidy: writing to them comes first, the address is copied right beside it, and nothing is cut off any more.
- The search box suggests filters in words, such as Unread or From, instead of in the way they are written.
- The menu of a conversation is in groups, and wider, so most entries fit on one line.
- The command palette lists folders before the pages of the settings.
- An empty folder says what it is for, instead of "All caught up" everywhere.
- The filters above the list fade out where there are more of them, and a mouse wheel moves them.
- The number of messages above the list no longer runs under the buttons beside it.
- Signing in shows Petrel's logo, and buttons in the settings pages are the same blue in dark mode as in your mail.
- On a phone the account menu stays on the screen however long the address is.

## [0.18.0] - 2026-12-29

### Added

- Focus time in the calendar, as in Google Calendar and Outlook: choose it under “Show as”, and notifications of new mail wait until the event is over. Others see you as busy, and reminders of events still come.
- Emoji by name while writing, as in Gmail: “:smi” offers the ones that fit, Enter takes one, and “:smile:” becomes one at once. German and English words both work.
- The emoji panel has a search.
- Add someone to a reply who wasn't on the original message, and Petrel offers to attach its files, which a reply leaves out. The menu with more options attaches them any time.

### Changed

- The menu to send later opens before you have named a recipient; the address is asked for once you pick a time.
- In the form of an event the day and its time stay side by side, one line for the start and one for the end on a phone.

### Fixed

- The list of people after “@” stays on the screen when you write near its lower edge.
- The calendar shows its whole title on tablets and in narrow windows, rather than its first letters.
- The times in the form of an event show their AM and PM.
- On a phone a notice no longer covers the buttons of the message being written.
- “Not spam” also takes the mark as fraud off a message reported as suspicious, so it can be reported again.

## [0.17.0] - 2026-12-29

### Added

- “Report as suspicious” in a message's menu and in the warnings about its sender: that one message moves to Spam and is marked as phishing for the mail server. On keel, the workspace's admins are told, where the operator turned that on (`PETREL_REPORT_ADMINS`).
- A web or email address you type in a message becomes a link once you go on writing, as in Gmail and Outlook. Undo right after makes it plain text again.
- While you write, the buttons show what is on where the cursor stands: bold, italic, lists and alignment.

### Changed

- On phones: the calendar's bar takes two rows instead of three, with the search opening from its symbol; the star of a message and the cross of a recipient are easier to hit; buttons of a file lie under its picture instead of on it; and a message's date and the number of selected ones are no longer cut off.
- The format menu has proper symbols for lists and alignment, and the shortcuts for writing have a part of their own in the help.

### Fixed

- The month on a phone no longer prints the week's number over the date.
- An open message from an earlier year shows its year.
- The buttons that download or save all attachments no longer touch the files below them.
- A report that a message wasn't delivered no longer shows the technical headers it returns as a file named “attachment”.

## [0.16.0] - 2026-12-28

### Added

- When a message couldn't be delivered, Petrel says whom it didn't reach and why in plain words, as Gmail and Outlook do, with the server's own answer to unfold. One click opens the message again, addressed just to them, to correct the address and send it.
- Pictures in the text of a message open large with a click, as in Gmail, and the arrow keys go from one to the next.

### Changed

- Reports that a message wasn't delivered now stand in the inbox's Primary tab, where you see them, instead of under Notifications.

### Fixed

- A file dropped beside the message you're writing no longer makes the browser leave Petrel to show that file.
- Keyboard shortcuts go on working after you click into the text of a message, and an open menu closes when you click there. Before, both stopped at the edge of the text. Scrolling, marking and copying in it work as they did.
- A plain text message that is open when the screen turns dark, for example in the evening, stays readable. Its text kept the old color and vanished.
- Saving a contact could fail while Petrel was saving something else in the same moment, and an import then left people out without a word. Changes made at the same time now wait for each other, and an import that can't be finished says so.
- Tasks made in the same second could swap places each time the list was refreshed, which took the cursor out of the field you were typing in.

## [0.15.0] - 2026-12-28

### Added

- Events can show you as busy, free or out of office, as in Gmail and Outlook. Free ones don't block a time when others look for one, when you share your availability, or as a conflict on an invitation. New all-day events start out as free.
- Private events: a lock marks them, and people you share the calendar with see only their time in Petrel, not what they are, and can't change them there.
- Times that work for everyone, as in Gmail and Outlook: when a guest or a room is busy at the time you chose, the event suggests others in your working hours, and one click takes one. “Find a time for everyone” shows them any time. It needs a server that tells when people are free, such as keel.
- Write to everyone in an event with one click, as in Gmail and Outlook, and open its address on a map (OpenStreetMap).

### Fixed

- Calendars others share with you, and invitations you declined, no longer count as your own time when you share your availability. What's in shared calendars no longer shows as a conflict on an invitation either.
- A reply to several people no longer shows an empty line below Cc before you add anyone.
- Typing quickly into a new event's other fields could end up in its title.
- The guests of an event stand in tidy rows again, with their names. They were cut down to a letter or two.
- When you change a meeting, its guests no longer show as busy because of that same meeting.

## [0.14.0] - 2026-12-28

### Added

- Tasks can have steps, as in Outlook and Google Tasks: open a task, type a step and press Enter for the next. The list says how many are done, and a repeating task starts over with all its steps. Other calendar apps that know subtasks show them too.

### Changed

- In the calendar an event of several days is one bar across them, as in Gmail and Outlook, instead of a chip on each day. Drag it at any of its days to move it.
- The calendar shows how you answered an invitation: outlined while you haven't, hatched for maybe, struck through when declined. Events that are over step back, and hours outside your working hours are shaded.
- Questions such as whether to discard changes or empty the trash come in Petrel's own dialog, not the browser's gray box, and their buttons say what they do.

### Security

- A link that shows one address but opens another now shows the real address in full before you open it, its site standing out. Every link in a message in Spam asks first.

## [0.13.1] - 2026-12-28

### Fixed

- Birthdays without a year, as Apple's calendars keep them, and other series that began centuries ago show again.

### Security

- An event with a repeat rule made to be endless or enormous can no longer keep the server busy: such a rule isn't followed, and the event shows on its first date only. Such events could come with invitations, imported files and shared or subscribed calendars.

## [0.13.0] - 2026-12-28

### Added

- Subscribe to calendars by their address, as in Gmail and Outlook: holidays, a club's matches or a rota, from the plus next to Calendars. They update by themselves, can only be read, and an event in one can be copied to your own calendar.
- Sign-in and verification codes stand above the message, with a button to copy them.
- The inbox's tabs show how many unread messages each has, so new mail in Newsletters or Notifications is found at once.
- Drag the corners of a picture in a message you're writing to resize it, as in Gmail and Outlook.

### Changed

- The colors of your own calendars are kept on the calendar server where it can, as keel's will: Apple Calendar and other apps show the same ones, and Petrel shows colors chosen there.
- Pictures hidden for your privacy no longer look broken: their description stands in their place, or the space stays empty.

## [0.12.0] - 2026-12-28

### Added

- Manage your calendars in the sidebar, as in Gmail and Outlook: add, rename and delete them, give each a color, or show only one. Colors are yours alone, also for calendars others share with you. Where a calendar server can't rename, Petrel keeps the name for you.
- Tasks can repeat: daily, Monday to Friday, weekly, monthly or yearly. Ticked off, they come back for their next day.
- Contacts can have several email addresses, as in Gmail and Outlook. All of them are suggested while writing, searched for, and kept when contacts are imported or exported.
- Merge duplicate contacts: Petrel finds those with the same name or phone number, or you select them yourself. Addresses, groups and notes are all kept, and Undo takes them apart again.

### Fixed

- Changes to an event always count as newer for its guests. For events some servers or apps had stored, the count started over, and the guests' calendars could ignore the change.
- A name you gave a contact stays when mail from them carries another one.
- Menus of folders and calendars at the bottom of the sidebar are no longer cut off.

## [0.11.0] - 2026-12-28

### Added

- Propose another time for an invitation, as in Gmail and Outlook: in the message or on the event in your calendar. The form says whether you're free then, and the organizer gets your proposal by mail. When a guest proposes one to you, one click moves the event there.
- Birthdays of your contacts, as in Outlook and Google Contacts: they show in the calendar with the age someone turns, and come along when contacts are imported or exported. The year can be left out.
- Print the calendar, as in Outlook: the printer button or Ctrl+P puts the day, week, month or list you see on paper, with every event in full.
- Import events from a calendar file (.ics): from a calendar's ⋯ menu in the sidebar, or by dropping the file on the calendar. Events it has already are left alone, and nobody is invited.
- “Add to calendar” for events that come as a file in a message, such as a train ticket or a booking.

### Changed

- Pointing at a narrow event in the calendar's day and week views, or at a cut-off sender address, shows it in full.
- An answer to your invitation says who accepted or declined on its card, instead of calling it an invitation.

## [0.10.0] - 2026-12-28

### Added

- Events repeat as you need them, as in Gmail and Outlook: every two weeks, on Tuesday and Thursday, on the last Friday of the month, until a day or so many times. Series from other calendars that repeat like that can be changed here now, and an event shows its repetition in words.
- The calendar shows week numbers where the week begins on Monday.
- A mistyped mail provider in a recipient's address, such as gmial.com, is noticed: “Did you mean mia@gmail.com?” puts it right with one click.
- An address suggested while writing can be taken out of the suggestions, as in Outlook, with the × beside it or Shift+Delete. Contacts in your address book stay.

### Changed

- Text pasted into a message from Word, Google Docs or a web page looks like the rest of it: bold, links, lists, headings, tables and pictures stay, foreign fonts, sizes, colours and backgrounds don't. Lists from Word become real lists, and what you copied from the message itself keeps its look.
- A message found by words only in its quoted part opens that part.

### Fixed

- The right-click menu of a conversation stays open when new mail moves the list.
- New mail no longer replaces a note that is showing, such as “Archived” with its Undo.
- With the server's clock west of Greenwich, an all-day series that ends on a day was missing that day.
- A series on the nth weekday of a month can be moved to another day.
- Cells copied from Excel, or text from Word, were pasted as a picture.

## [0.9.0] - 2026-12-28

### Added

- Tables in messages, as in Outlook: More › Table picks the size, Tab goes from cell to cell and begins a new row after the last, and a button in the bar adds and removes rows and columns.
- Replies and forwards can end with a signature of their own, such as a shorter one, or with none. It's set per address, in Settings › Mailboxes under the signature.
- Tab moves a list's line in, Shift+Tab out again.

### Fixed

- Short notes no longer cover Manage mailboxes at the foot of the sidebar.
- Archiving, deleting or moving conversations ticked in search results takes their messages the search didn't list along too, as it already does for an open one.
- New mail that came just after opening Petrel, or while its connection to the mail server was down, didn't show until something else changed.
- A message arriving in the conversation you're reading could make it jump to the end, and count as read unseen.
- Saving settings no longer drops ones that a newer version of Petrel stored, for example while an update is under way.

## [0.8.0] - 2026-12-28

### Added

- A conversation opened from a search shows all its messages, with the ones found open and the words you searched for marked.
- A search that finds nothing offers to clear the filters, look in all folders, or look in Trash or Spam.
- A setting for whether the reply buttons answer the sender or everyone, as in Gmail.
- A setting for the font and size new messages are written in.
- Edit as new message in the menu of a message you sent: its text, recipients and attachments in a new message, to change and send again, as Outlook's Resend.
- Find everything someone sent you: right-click a conversation, or use the card shown on a name.
- Drag an attachment from a message onto the desktop to save it (Chrome and Edge), or onto a message you're writing to attach it.

### Changed

- Short notes such as "Archived" show in the lower corner on larger screens. In the middle they could cover the Send button.

### Fixed

- A conversation with older messages the list hadn't loaded yet left them out.
- Archiving, deleting or moving a conversation opened from a search takes the messages the search didn't list along, instead of leaving them behind.
- Search results no longer ask for a reply to conversations you've already answered.

## [0.7.0] - 2026-12-28

### Added

- When someone writes in the conversation you have open, a button says so and leads there. The message counts as read once it's on screen, not before, and what you're reading or writing stays in place.
- N and P go to the next and previous message in a conversation, as in Gmail. Keyboard shortcuts (?) lists them.
- A click on an open message's head folds it.
- Mark text in a message, and a Quote button puts just that part in your reply. Several parts can be quoted one after another, with your answer under each.
- Click a picture in a message you're writing to make it small, medium or its original size, describe it for people who can't see it, or remove it.

### Changed

- Previews in the list show what a message says, without the text it quotes.
- A conversation is named without the "Re:" and "Fwd:" of its newest message.
- For servers: a new version can start next to the one before, on the same database, and take over without a break. Both have to be this version or later.

### Fixed

- White text on buttons was hard to read with light accent colors such as orange, green and rose. Those buttons are a shade darker now.
- The note that you don't often get mail from someone was repeated in each of their messages. It shows once in a conversation.
- A message with a send time can no longer go out twice when it's sent by hand just as its time comes, or when the server stops in the middle. While it's being sent it can't be put back in Drafts either.
- After the server starts again, devices aren't reminded of the same event a second time, and hear of mail that came while it was down.

## [0.6.0] - 2026-12-28

### Added

- Petrel says when there's no connection or you've been signed out, and goes on by itself afterwards. What you're writing stays where it is while you sign in in a new tab.
- A message sent without a connection waits and goes once it's back, also after closing the tab. It can be taken back until then. An answer lost on the way no longer means it may be sent twice.
- What you write is kept on this device until the server has it, so a crash or a closed tab doesn't lose it: the next time it's in Drafts. Messages to be encrypted are left out, so their text isn't stored there.

### Changed

- Folders, tabs and filters you've been to show at once when you come back, while Petrel asks the server what's new. The messages above and below the open one, and what the pointer rests on, are fetched before you click. Nothing counts as read, and no sender as known, until you open it.

### Fixed

- Messages laid out for a wider page were cut off on the right. They're made smaller until they fit, on the phone too.
- Grey, red and accent-colored text was too pale to read well in most designs. It now meets the usual contrast (WCAG AA) in each design, light and dark, and with any accent color.
- In dark mode, messages have the card's color behind them instead of black boxes, and the description of a picture that isn't loaded can be read.
- On the phone, the Compose button no longer covers Reply and Forward.
- A long sender address no longer wraps onto a second line.
- A draft whose saving failed said "Draft saved" and wasn't tried again. It's saved as soon as the server can be reached.
- A draft closed without a connection was kept on the device but never shown again. Those still there are brought back.
- Choosing a folder without a connection no longer leaves Petrel for the browser's error page, and after being signed out no longer for the sign-in page. Going through folders and messages also takes one request less each.
- Mail that came while the computer slept, or while Petrel was updated, shows without a reload.
- Undo after going on to another folder puts the messages back in their own folder. For a moment it showed that folder's list in the wrong place.
- A preview in Files no longer makes the message's sender a known one, which could quiet the caution about new senders.

## [0.5.0] - 2026-12-28

### Added

- The settings are a window of their own, sorted into categories (Appearance, Reading, Writing, Notifications, Calendar, Labels & colors, Quick steps, Mailboxes), with a search that finds a setting by name or description. On a phone the categories open one by one. The command palette goes to each category, and every mailbox's signature, out-of-office reply and filters are one click away.
- Files shows pictures as pictures, and opens them large, one after the other. Files are grouped by date, and can be sorted by date, name or sender and shown as a list, which this browser remembers. Each can be downloaded or sent on in a new email. / searches, and the arrow keys go through the files.
- While a vacation reply is on, a line above the list says so and until when, as in Gmail and Outlook. It turns the reply off, with Undo, or goes to its text.
- Signatures can be underlined, coloured and have lists and a logo, and links have a field of their own.
- A mailbox's settings start with links to signature, sharing, vacation reply and filters, and Settings › Mailboxes goes straight to each.
- Removing a filter can be undone.

### Fixed

- Searching the files, or choosing a kind, goes on through older mail and says how far back it looked. It only knew the files already loaded.
- Reset in the settings no longer deletes your labels, highlights, quick steps, favorites and saved searches, and it can be undone.
- Mail shortcuts such as # rest while the settings are open. They could delete a message behind them.
- An attachment without a name is called after its kind ("attachment.jpg") everywhere, and opens from Files. It was listed as "image/jpeg" there and couldn't be found.
- Events and invitations from Outlook, whose time zones go by names of their own ("W. Europe Standard Time"), are shown at their time. They were missing from the calendar, or stood in the year 1 in the invitation.
- One event Petrel can't read no longer leaves the whole calendar empty.
- A series with a date nobody can read is still shown, and so are dates added to a series.
- The settings pages keep their layout when opened from the mail. Some buttons stretched across the page.
- The vacation reply's fields stay inside their box on a phone, and what a filter does is no longer cut off.
- Filters and vacation replies work with a mail server that is set to connect unencrypted and offers its Sieve the same way.

## [0.4.0] - 2026-12-28

### Added

- One event of a series can be changed or deleted on its own: Petrel asks whether you mean only this one or all of them, and when deleting also this and the following ones.
- A click on an event shows it at a glance beside where you clicked: time, place, people, video call and your answer. Editing is one more click, as in Gmail and Outlook.
- New events are drawn over free time in the day and week views, and events, series too, are dragged to another day in the month.
- A small month in the sidebar goes to any day, and there is a work week view. The view you choose is kept on each device.
- Keyboard shortcuts in the calendar: T for today, J and K to go on and back, D, X, W, M and A for the views, C for a new event, / to search.
- Undo after moving or deleting an event, after ticking off or deleting a task, and after removing contacts. People invited only hear that it's off once Undo is gone.
- Tasks sit in a bar beside your mail and calendar instead of a window over them, by when they're due: overdue, today, tomorrow, the next 7 days, later. The bar stays open until you close it.
- A day typed with a task is when it's due: "Report by Friday", „Bericht bis Freitag“. Tasks have notes, and a click sets today, tomorrow or next week.
- Emails become tasks by dragging them onto the bar, with Shift+T, or from the right-click menu, several at once too. G then K shows the tasks.
- Tasks stand in the calendar on the day they're due, can be ticked off there and dragged to another day.
- Contacts sit beside your mail and calendar instead of in the settings: the list on the left, and on the right the person with their details and the latest emails with them. Write, plan an event or call from there. G then C opens them.
- Several contacts can be selected to write to, put in a group or remove. Groups can be renamed and removed.
- Contacts are imported from the .csv that Gmail and Outlook export, besides .vcf.
- The address of a CalDAV calendar can be given when connecting a mailbox, when Petrel doesn't find it.

### Changed

- Moving an event's start moves its end along, and the editor asks before it drops what you typed.

### Fixed

- Changing a later event of a series no longer cuts off the earlier ones.
- A series keeps its time of day when the clocks change.
- Importing contacts keeps the notes, groups and other details of people you already have, where the file says nothing about them.
- Keyboard shortcuts for mail no longer reach a message out of sight while the files or the calendar are open.
- Tasks due today are told by your own day, not UTC's.
- iPhones no longer zoom in on the search fields of the calendar and the files, nor on a task's.
- The line for the current time moves along while the calendar is open.

## [0.3.0] - 2026-12-28

### Added

- Searches can be kept in the sidebar under a name of your own, as Outlook's search folders: the bookmark above the results saves one. Rename, move or remove them in their menu.
- The search box suggests while you type: people (`from:`), your past and saved searches, and search words. Arrow keys and Enter choose one.
- What a search found is marked in the list, and the list says it shows search results.
- A minus leaves mail out (`-newsletter`, `-from:ada`), `in:sent` looks in one folder (also inbox, drafts, archive, trash and spam), and `is:read` finds what's been read.
- A search has an address of its own: reload, back and forward keep it, and it can be bookmarked.
- Answers are written right under the conversation, as in Gmail and Outlook, with the quoted text folded away. Leave the conversation and the answer waits at the bottom of the window; come back and it's in its place. A button moves it to a window of its own.
- A conversation shows its messages from every folder, so what you answered is there too, not only in Sent.
- Conversations open at the first unread message, or the newest. What was unread stays open while you read.
- Every message has a menu of its own: answer, forward, mark unread from here, delete only this message, print, original.
- A click on "to me" shows From, To, Cc, date and subject in full.
- Recipients are shown as chips, as in Gmail and Outlook: by name, with the address on hover. Enter, comma or Tab makes one, a pasted list makes one for each address, Backspace takes the last one away, Enter or a double click makes it text again, and chips can be dragged between To, Cc and Bcc. An address that can't be right is marked at once, and nothing is sent to it.
- Links in a message have a proper editor for their text and address (⌘K or Ctrl+K). Clicking a link changes, opens or removes it; an address pasted over selected words links them.
- "- " or "1. " at the start of a line begins a list; ⌘/Ctrl+Shift+7, 8 and X make numbered lists, bullets and strikethrough.
- Petrel asks before sending a message without a subject.

### Changed

- The compose window's bar fits in one row: importance, read receipts, separate sending and polls moved to a menu that names them, and "Draft saved" to the title.
- Opening a folder leaves the search. Before, the search went on and the folder seemed to show the wrong mail.
- Moving mail says which folder it went to.
- Replies keep the names of the people they go to, not only their addresses.

### Fixed

- Show large messages looks in the mailbox it belongs to, not in all of them.
- Quoted phrases are searched as one phrase in JMAP mailboxes too.
- Drafts to someone with a comma or bracket in their name ("Fischer, Lena") could not be saved or sent again once reopened.
- Reply all no longer lists someone twice.
- Text can be dragged within a message again.
- iPhones no longer zoom in when a field is tapped.

## [0.2.0] - 2026-12-28

### Added

- Select a range in the message list, as in Gmail and Outlook: Shift-click, Shift with the arrow keys, or Ctrl/⌘-click to add single conversations. With all of them selected, one click selects the whole folder or search (up to 2,000 messages), and archiving, deleting or moving them can be undone.
- The message list loads more as you scroll, without a click, and stays quick when it is long.
- Dates head the message list, as in Outlook: Today, Yesterday, This week, Last week, then the month; pinned conversations have their own heading.
- Sort the message list by newest, oldest, sender, subject or size, as in Outlook; each folder keeps its order.
- Double-click a conversation to open it in a window of its own, as in Outlook (also in the right-click and More menus). Archiving or deleting it there closes the window.
- On phones, swipe a row of the list to archive (right) or delete (left) it. Settings changes what each way does: archive, delete, read, star or nothing.
- “Move to…” for selected conversations and in the right-click menu, with a field to find the folder. V opens it, L the labels and B the snooze times, as in Gmail.
- A new top bar, the same across keel’s apps (Tern’s AppBar): the app switcher with symbols, the name, search, mail settings behind a gear, and the account menu. The account menu holds account settings, mailboxes, keyboard shortcuts, light/dark/system and language, and sign-out; the account pages have the same bar.
- Right-click on a folder opens its ⋯ menu. In the menus of folders and messages, Delete is red and last, after a line.
- `PETREL_NAME` sets the product's name in the top bar, sign-in pages and window titles, such as “Mail”; the default stays “Petrel”.
- Apps in `PETREL_APPS` can have a symbol (`Office|file=https://…`), and a pair without an address (`Mail=`) gives Petrel its own place in the switcher, so the order can match the provider's other apps.
- Shared mailboxes and delegates, as in Outlook: in a mailbox's settings, Sharing gives other people on this Petrel access by address. It shows under their own mailboxes (“Shared by …”, in the web and the app); they read and sort its mail through your connection, also for keel mailboxes. Per person: read and sort only, also send as the mailbox, or also send on your behalf (From is the mailbox, Sender is them). Filters, the vacation reply and sharing stay with the owner; they can leave it again. A share made before they sign up shows once they do.
- App: move an event by long-pressing it in Calendar's Day or Week view and dragging it to another time or day, in quarter hours, as in Apple Calendar and on the web. Your own single events only; Undo puts it back.
- App: a Week view in Calendar, as Outlook and Apple Calendar have it: seven days side by side on iPad and Mac, three on iPhone, with all-day events above. Tap a free slot to add an event there, a day's name to open it alone, or swipe to the next days.
- Address suggestions while writing now include colleagues and contacts from the accounts' address books (keel's team directory and your keel contacts over CardDAV), after your own contacts, as Outlook suggests from the global address list. Searching Contacts shows them too, under "From your address books", to write to or keep. Works on the web and in the app.
- App: “Import Key” in the menu of an attached OpenPGP public key, as on the web, so mail to that person can go encrypted.
- App: OpenPGP as on the web. A message shows whether it came encrypted and whose signature it carries (and whether that holds); an encrypted one asks for the key's passphrase right there. When writing, Encrypt and Sign sit in the Send button's menu, a reply to an encrypted message is encrypted again, and a recipient without a key is named before anything goes.
- App: “File as Invoice” in a PDF or XML attachment's menu, where the operator turned invoices on (PETREL_FILES_INVOICES), as on the web; it goes to keel Office through the browser.
- App: a Day view in Calendar beside List and Month, as Apple Calendar: the day by the hour, events side by side where they overlap, all-day events above, a line at the time now, and the second time zone from Settings beside the hours. A sideways swipe turns the day, and tapping a free slot starts a new event there, on the half hour.
- “File as invoice” next to PDF and XML attachments (up to 25 MB): hands them to the provider's invoices, such as keel's, in the file picker's popup (`mode=invoice`). Off unless the operator sets `PETREL_FILES_INVOICES=true` beside `PETREL_FILES`.
- A second time zone in the calendar, as Outlook has: pick one in Settings and the day and week views show its hours beside yours (half-hour zones such as India with their minutes).
- Deceptive links: a link whose text shows one web address but opens another site (text “paypal.com”, target elsewhere) asks before it opens, on the web and in the app, as Thunderbird and Outlook warn.
- Search the calendar in the app too, as on the web: pull down in Calendar and type; a series shows its next time.
- Search the calendar on the web: titles, places, notes and people of events from half a year back to seven months ahead; a series shows its next time.
- Duplicate an event, on the web and in the app: a new event with the same time, details and guests, to change before saving.
- Drag events in the calendar's day and week views, as in Gmail and Outlook: move one to another time or day, or drag its bottom edge to change when it ends, in quarter hours. People invited hear of the new time. Series and other people's invitations still open in the editor.
- The app's Settings can make and edit conditional formatting rules too: pick a colour, a sender or subject, or mail sent to you directly; they apply on the web as well.
- Conditional formatting, as in Outlook: in Settings, give mail from a sender or domain, with words in the subject, or sent to you directly a colour. Matching conversations show their sender in it on a faint wash, on the web and in the app.
- The app's event form shows whether each guest is free or busy at the chosen time and books rooms: pick one of your keel rooms (busy ones are marked), and it is invited as a room so it books itself and becomes the location.
- Import and export in Settings: download any folder as an .mbox file for Thunderbird, Apple Mail and other mail programs, or bring mail over from Gmail (Takeout), Outlook or Thunderbird by uploading .mbox and .eml files into a folder. Imported messages keep their dates, and Gmail's unread ones stay unread. Works with IMAP and JMAP mailboxes.
- Voting buttons, as in Outlook: add choices such as "Yes; No; Maybe" to a message, and each recipient can vote with one click in Petrel, or with the links in the message in any other mail program. Your sent message shows the votes and who cast them; a recipient's last vote counts. On the web and in the app.
- Warnings about senders who pretend to be someone else, as Gmail's "Be careful with this message": when the name is one of your contacts but the address isn't theirs, when the name shows another address than the one it came from, and when the domain looks like one you know (kee1.run, rnicrosoft.com, paypal.co, punycode). New senders get a quiet "You don't often get email from…" line, as in Outlook. A warned sender isn't learned as a contact by reading their mail. On the web and in the app.
- Send separately, as Gmail's multi-send and mail merge: each To recipient gets their own copy and sees only their own address, and @firstname, @lastname, @fullname and @email in the subject or text are filled in for each. Works for sending now and sending later, on the web (the person button in the compose toolbar) and in the app (in the Send menu).
- The app has Files too: every attachment from your mail in one list, with search and a filter by kind. Tap a file to preview it, swipe to read the email it came with, or save it to keel Office from its menu.
- Files, as in Outlook: a view in the sidebar with every attachment from your mail, newest first. Search by name, sender or subject, narrow to documents, spreadsheets, presentations, PDFs or pictures, open a file (pictures and PDFs in a tab, attached emails in Petrel), save it to keel Office, or jump to the email it came with.
- "To me" filter, as in Outlook: one click above the list (and in the app's filter menu) shows only mail sent to your own address, in To or Cc, without mailing lists and Bcc copies. Search knows `to:me` (or `an:mich`) too, as Gmail does.
- iOS/macOS app: a Focus filter, as Apple Mail has. In Settings › Focus, pick a Focus, add the Petrel filter and choose mailboxes: while that Focus is on, the app shows only their mail and folders ("Focus · 1 mailbox hidden" above the list says so), and only their new mail notifies.
- Nudges, as in Gmail: mail from a person that asks something (a question, or "please", "let me know", "bitte" …) and is still unanswered after two days says "Received 3 days ago. Reply?" in the inbox, for up to two weeks. Newsletters, notifications and no-reply senders never get one. Settings › Nudges turns them off, on the web and in the iOS app alike.
- Attached messages (.eml files, as "forward as attachment" sends them) open right in Petrel, as in Gmail: sender, recipients, date, the message itself with remote images blocked until allowed, and its own attachments to download. In the web reader and in the iOS app.
- Forward as attachment, as in Outlook and Gmail: in the message's More menu, the right-click menu (also for several selected messages at once) and the iOS app. The message goes along whole as an .eml file, with its own attachments and headers, sent as message/rfc822 so mail programs open it as a message.
- An “Up Next” widget in the iOS app for the Home and Lock Screen: your next events from the keel calendars, with time, place and calendar colour, in three sizes (the medium one with the date beside the list, as Apple's Calendar widget). It moves on by itself as events end, and a tap opens the calendar.
- Siri and Shortcuts in the iOS app: “Next event in Petrel” says what's next in your calendar (when, where, with whom) without opening the app, and “Add a task in Petrel” adds a to-do, with a due day if you give one, to the calendar of the mailbox you used last.
- Event reminders also come by push to browsers that turned on notifications, so they arrive with Petrel closed, like the new-mail ones (“Standup – In 10 min · Room 2”). A browser that has Petrel open as well shows the reminder once.
- Reminders for tasks due today: the web app says so once a day when it's open (“2 tasks due today”, a desktop notification in the background), and the iOS app notifies at 9:00 on a task's due day, even with the app closed.
- Event reminders, as in Outlook and Gmail: pick one in the event dialog (at start, 5 minutes to 1 week before; new timed events get 15 minutes). They're kept in the event (VALARM), so Apple Calendar, Thunderbird and phones that sync the calendar remind too. The web app reminds while it's open (a notice, and a desktop notification in the background); the iOS app schedules them as notifications that come on time even with the app closed. API: `reminder` on events (minutes, -1 for none).
- iOS/macOS app: events can repeat every day, week, month or year (Repeat in the event editor, also when editing), the event shows how it repeats, and Away can be turned on or off on existing events too.
- iOS/macOS app: a new event can invite anyone (Add Guest, with suggestions from your contacts and groups), get a keel Chat video call for calendars whose workspace has keel Chat, and be marked Away so the mailbox answers automatically while it runs, as on the web.
- iOS/macOS app: create, edit, reorder and delete Quick Steps in Settings › Quick Steps, shared with the web app.
- iOS/macOS app: save a whole message to keel Office as an .eml file (More › Save Message to keel Office), as the web app can.
- iOS/macOS app: templates, as Outlook's My Templates. Save what you're writing as a template (Templates › Save as Template…), and add, edit, rename or delete templates under Settings › Templates. They're the same templates as on the web.
- iOS/macOS app: attach files from keel Office while writing (the folder button). The picker opens in the browser, where you're signed in to keel Office; the picked files come back into the message, and shared links go into the text.
- iOS app: a full swipe to the right can now pin a conversation to the top or snooze it (Settings › Full Swipe Right), as Outlook and Gmail offer.
- Pin to top, as in Outlook: pinned conversations stay at the top of the inbox with a pin icon, in the web app and the iOS/macOS app (row menu and the reader's More menu). The pin is stored on the mail server, so every device sees it.
- App: Settings › Filters lists a mailbox's filters: switch one off, run it on the inbox now, reorder or delete it (`/api/mail/rules` with `replace`).
- Run filters on the inbox now: "Run now" beside each filter in a mailbox's settings (Outlook's Run rules now), and the app's Create Rule sorts the inbox with the same rule, also on servers without filters. Filters that test sender, recipients and subject can run; forwarding and copying are left out for old mail.
- App: Create Rule from a sender's menu, as in Outlook: move, label, mark as read, star or trash their mail. It is saved as a filter on the mail server and can also sort what's in the inbox now (`/api/mail/rules`).
- App: Expand All and Collapse All for a conversation's earlier messages, in the reader's menu.
- Print all: a conversation's messages on one printout, oldest first, from the reader's More menu (as Gmail's Print all).
- Expand all and Collapse all for a conversation, as in Gmail: in the reader's More menu, or ; and : on the keyboard.
- Settings → Mark as read, as in Outlook: when a conversation is opened (as before), after 5 seconds of reading, or never. Web and app share it.
- Quick steps, as in Outlook: one click marks conversations read, stars and labels them, then archives or moves them. Make them in Settings → Quick steps; run them from the ⚡ button of an open conversation, the right-click menu, or Ctrl+Shift+1 to 9. The app has them too, under Quick Steps in a message's menu.
- App: Calendar has a Month view beside the List: a month grid with a dot under each day that has events (swipe or arrows for other months, Today to come back); pick a day to see its events. The reader header shows the sender's initials in their colour.
- App: sender initials in the message list, on the same colour per address as on the web (in Sent and Drafts: the recipient). Settings → Show Sender Initials turns them off.
- App: List Preview in Settings, as in Apple Mail: none, 1, 2 or 3 lines of each message in the list.
- Emoji while writing, as in Gmail and Outlook: the smiley button in the compose bar opens a panel by kind, with the recently used first. Picks go in where the cursor was, and the panel stays open for more.
- App on Mac and iPad: a Mailbox menu with Apple Mail's shortcuts, ⌘1 to ⌘6 for Inbox, Starred, Drafts, Sent, Archive and Trash, and ⌥⌘F to search.
- App: Read Aloud in a message's More menu, in the message's language, with a bar to pause or stop.
- Read aloud, as Outlook has it: More → Read aloud speaks the sender, subject and message without the quoted history, in the message's language where the browser can tell it. A bar at the bottom pauses or stops it; opening another conversation stops it.
- App: tapping a file chip in the message list opens the message and shows that file in Quick Look.
- Smart Reply on the web, as in Gmail and the app: three short answers under a message, written by the browser's own on-device model (Chrome's Prompt API) when it is on the device already. A click starts the reply with that text. Not for newsletters, encrypted mail or your own messages.
- Right-click a message in the list for a menu, as in Gmail and Outlook: reply, reply all, forward, archive, delete, read/unread, star, labels, snooze, mute and spam. With several checked it acts on all of them. Shift+right-click still opens the browser's own menu.
- App: Bcc when writing a message. "Cc/Bcc, From" opens Cc, Bcc and the sender, as in Apple Mail; Bcc suggests contacts and comes back with a saved draft.
- Attachment preview, as Gmail: pictures open large in the message, with arrows and arrow keys between them and Esc to close; PDFs and text files open in a new tab instead of downloading. A file chip in the list opens its message and shows that file.
- Help me write on the web, as Gmail: in browsers with an on-device writing model (Chrome's Writer API), the sparkles button writes the email from a few words, as an answer to the quoted message; what was written so far is its starting point and is replaced.
- Native app: Help Me Write, as Gmail: say what the email should say and Apple Intelligence writes it on the device, as an answer to the message replied to, building on what is already written. Needs iOS or macOS 26 with Apple Intelligence.
- Native app: attachment chips in the message list too.
- The message list shows attachments as chips under the preview, as Gmail: up to two file names and how many more (not in the compact density), for IMAP and JMAP mailboxes. The paperclip now also shows for attachments in messages that aren't multipart/mixed, and no longer for those that only carry inline pictures.
- Working hours in Settings, on the web and in the app and the same on every device: Share availability offers free times within them.
- Native app: Share Availability in a new message, as on the web: pick free times from your calendar and they go into the text.
- Share availability in a new message, as Outlook: the calendar button shows your free times in working hours on the next five workdays, for 30- or 60-minute meetings; the times you pick go into the text, with your time zone.
- Native app on iPhone and iPad: Scan Document in a new message, as Mail and Outlook: the camera finds the page edges, and the pages are attached as one PDF.
- Petrel as the browser’s mail handler, as Gmail: Settings › Use Petrel for email links opens mailto: links from other websites in a new message, with To, Cc, Bcc, subject and text filled in. The tab title shows the inbox’s unread count, and the installed app its badge.
- Native app on iPhone and iPad: a New Email button for Control Center, the Lock Screen and the Action button; and Siri and Shortcuts answer “Unread mail in Petrel” with the count and the newest senders without opening the app. Siri phrases now also work in German.
- Native app: suggested replies, as Gmail's Smart Reply — under mail from a person, Apple Intelligence writes three short answers in your language on the device; a tap opens the reply with that text. Not for newsletters, no-reply senders, spam or your own mail.
- Summarize a message, on the device: More › Summarize puts its key points — requests, dates, deadlines — in a card above it. The native app uses Apple Intelligence (iOS/macOS 26), the web the browser’s built-in Summarizer (Chrome), translated into your language where it can’t write it. Nothing is sent to a server; the item is hidden where neither is available.
- Native app on iPhone and iPad: Share › Petrel from any app (Photos, Files, Safari …) writes an email right in the share sheet — photos and files attached, a web page as its title and link — from the mailbox you wrote from last, with the app's session.
- Translate a message, as in Gmail and Outlook: More › Translate shows it in your language with “Translated from …” and Show original. The web uses the browser’s built-in on-device translator (Chrome; the item is hidden where the browser has none), the native app Apple’s translation sheet.
- Blocked addresses, as in Gmail: Settings lists every sender you blocked (in each mailbox that runs filters), and Unblock lets their mail reach the inbox again — on the web and in the native app (swipe to unblock).
- Native app: search suggestions as in Gmail — while you type a name, people from your address book and mail appear and become `from:` with a tap; with an empty field, plain-language filters (Unread, Starred, Has Attachment, Last 7 Days, Larger Than 5 MB) next to recent searches.
- Search options, as in Gmail: a filter button in the search box opens a form (From, To, Subject, Has the words, Date, Size, Has attachment, Unread, Starred) that writes the search for you, and reads the current search back when opened again.
- Native app: Signatures in Settings — each sending address's name and signature, written as text (shared with the web app). A signature with formatting, links or a logo is shown first and only replaced with text when you choose Edit as Plain Text. New JSON endpoint `/api/mail/identity`.
- "Be careful with this message" warning, as in Gmail, on the web and in the app: when the receiving server's DMARC check failed, or SPF failed with no DKIM pass, the reader says the sender may be forged and offers Move to Spam. Read from the topmost Authentication-Results header (IMAP, POP3 and JMAP); softfail and missing results stay quiet.
- Show Original is now a page, as in Gmail: Message ID, date, sender, recipients and subject, the SPF, DKIM and DMARC results the receiving server recorded (with the domain checked), then the source, with Copy and Download.
- Native app: Show Original in a message's More menu, as in Gmail — Message ID, date, sender, recipients and subject, the SPF, DKIM and DMARC results the receiving server recorded, then the full source to read, copy or share.
- Native app: tapping the sender's name in a message opens a menu — New Email, Contact… (save or edit them in your address book), Search Mail from Sender, Copy Address.
- Native app: Contacts in the sidebar — the address book with search, people saved and people learned from your mail, a card per person to write to, call, save, edit (name, phone, company, groups, notes) or delete them. Backed by a new JSON endpoint, `/api/contacts/list`.
- Native app: Send & Archive in the Send button's menu for a reply, as on the web: the answered conversation leaves the inbox once the reply has gone.
- Native app: HTML mail turns dark in dark mode too, with Show Original Colors above the message.
- HTML mail turns dark in dark mode, as in Outlook: its colors are inverted while pictures keep theirs. A sun button in the message's header shows it in its original colors.
- Native app: the Inbox widget on the Lock Screen too: the unread count round, the count and who wrote last as a rectangle, or one line above the clock.
- Show large messages under the storage meter, as Gmail's Manage storage: one click searches every folder of that mailbox (but Trash and Spam) for larger:5M.
- Search by size, as in Gmail: larger:10M, smaller:500K or size:2M (German größer:, kleiner:), to find what fills the mailbox. Works on IMAP and JMAP mailboxes; listed in the search help.
- Add to Contacts for a vCard (.vcf) attached to a message, as in Gmail and Outlook: on the web beside the attachment, in the app in its menu.
- Native app: @mentions while writing, as on the web: typing @ and a name suggests people, and choosing one writes their name and adds them to To.
- Native app: choose what a full swipe to the right does (Mark as Read, Star, Archive, Trash or none) in Settings, beside the swipe to the left.
- Theme and language shared with other apps on a parent domain (PETREL_SHARED_THEME_COOKIE, PETREL_SHARED_LANG_COOKIE, PETREL_SHARED_COOKIE_DOMAIN), such as keel's console: they apply from the first byte, changes in Petrel go to the other apps, and an open tab follows changes made there. Off by default.
- Native app: with a file picker (PETREL_FILES, such as keel Office), an attachment's menu can save it there or open a copy of an Office document in its editor. The app hands the file to the browser, where you are signed in to keel, through a link that works for 15 minutes.
- Native app: change your events (Edit in an event's details keeps how it repeats and who is invited), and answer invitations there with Yes / Maybe / No; the organiser hears by mail.
- Answer an invitation straight from the calendar, as in Outlook: an event someone else organised shows Going? Yes / Maybe / No; the organiser gets your answer by mail and the event keeps it.
- Returned read receipts show in the conversation as a short "Read by …" line under the message, on the web and in the app, instead of as a mail of their own; the conversation keeps the original subject, and Reply skips them. Petrel's own read receipts are now standard (RFC 8098) reports, so Outlook and Thunderbird recognise them too.
- Native app: Manage Subscriptions in the Newsletters tab: each newsletter sender with how many they sent, Unsubscribe in one tap (marked on every device), and Delete All with Undo.
- Manage subscriptions, as in Gmail: from the Newsletters tab, every newsletter sender in the inbox with how many they sent, most first; unsubscribe in one click (it stays marked), or Delete all to put what they sent in the trash.
- Native app: the inbox's Primary, Newsletters and Updates tabs, as on the web; turning them off on the web turns them off here too.
- Inbox categories, as Gmail's tabs: Primary, Newsletters and Notifications above the inbox, sorted by the messages' headers (List-Unsubscribe, Precedence, Auto-Submitted, no-reply senders) and filtered on the server, so each tab fills up. Search with category:newsletters (or promotions, updates, primary) anywhere; turn the tabs off in Settings.
- Native app: the new message window looks like Mail now. Plain labelled lines for To, Cc, From and Subject with suggestions right under them, the text straight below, attachments as chips, and photo, file, template and signature/quote options in a bar over the keyboard.
- Native app: Calendar in the sidebar. Your coming events day by day (keel's calendars too), with time, place, people and notes with live links; add an event with +, delete one by swiping, Show More for later weeks.
- Native app: Tasks too. Add to Tasks in a message's More menu, and Tasks in the sidebar to add, tick off, give a due day (long-press) or delete them, and to open the message one came from.
- Tasks, as in Gmail and Outlook: "Add to Tasks" in a message's More menu makes a to-do that links back to it, and Tasks in the sidebar lists them, to add, tick off, give a due date or delete. They are kept as VTODO in your calendar, so keel and other calendar apps show the same list.
- @mentions while writing, as in Outlook: type @ and a name in the text to pick someone from your contacts; it puts a link to them in the message and adds them to To.
- Emoji reactions, compatible with Gmail: react to a message with 👍 ❤️ 😂 😮 😢 🙏 from the smiley next to Reply on the web, or React under a message in the app. Reactions you get, from Petrel or Gmail, show as a small line in the conversation instead of a whole message; other mail programs see a short text.
- Native app: reply to a new mail right from its notification (long-press, Reply); the reply goes from the mailbox it came to and the mail is marked read. If it can't be sent, a notification says so.
- Native app: mail shows up in Spotlight (subject, sender and preview of the messages in the folders you opened), and tapping a result opens it in Petrel. Signing out removes it.
- Native app outbox: a message sent without a connection waits on the device ("1 message waiting to send" above the list) and goes as soon as the app is online again, as in Apple Mail.
- Native app works offline: the mailboxes, each folder's first page and every message you opened (up to 300, not encrypted ones) are kept on the device, show at once on launch and stay readable without a connection; an "Offline" band above the list says so. Signing out removes them.
- Native app: after archiving, deleting or moving the open message, the older (or newer) message opens instead of the list, following the same "After archiving or deleting" setting as the web; it's in the app's Settings too.
- Setting "After archiving or deleting", as in Gmail: open the older conversation (as before), the newer one, or go back to the list.
- Native app: Create Event from a message can invite the message's people, as the web does (Outlook's Reply with Meeting); everyone is picked, and each can be left out.
- Pictures in the text of a message, as in Gmail and Outlook: paste them, drop them on the text or use the new Insert picture button. Large photos are made smaller (1600 px) and arrive as embedded images.
- Native app on iPad and Mac: drag messages onto a folder, Inbox, Archive, Spam, Trash, Starred or a label in the sidebar; picked messages go together.
- Drag messages from the list onto a folder, Inbox, Archive, Spam, Trash, Starred or a label in the sidebar, as in Gmail and Outlook; selected messages go together, and moves can be undone.
- Native app: a message you're writing saves itself to Drafts a few seconds after you stop typing, as on the web, so nothing is lost if the app closes. Cancel then offers Delete Draft.
- Add a sender to your contacts from the message: "Add to contacts" on the card that shows when you point at a name (with company and phone from keel's directory), and "Add to Contacts" in the app's From menu. Someone already saved shows "Show in contacts".
- Download all of a message's attachments at once as a ZIP file named after the message: "Download all (ZIP)" above the attachments on the web, "Save All as ZIP…" in the app.
- Native app: an Inbox widget for the Home Screen (small, medium and large) shows your unread mail and its count; tap a message to open it. It updates whenever the app or its background check sees the inbox.
- Native app: Siri and Shortcuts know "New Email" and "Search Mail" ("Neue E-Mail in Petrel", "Durchsuche Petrel"), and a message you're reading hands off to your other devices: to Petrel there, or to the web app in the browser.
- Native app: Create Event… in a message's menu makes a calendar event from it, as the web does: the subject as title, the first date and time in the text as its time, the text and a link back as notes. It's saved to your mailbox's calendar (keel's included), the one you used last first.
- Native app: a message's menu has "From <sender>" with Archive All or Delete All in the Inbox, as the web has; Undo brings them back.
- Native app: Apple Mail's keyboard shortcuts on the Mac and on an iPad's keyboard: ⌘R reply, ⇧⌘R reply all, ⇧⌘F forward, ⌃⌘A archive, ⌘⌫ delete, ⇧⌘L star, ⇧⌘U mark as unread, ⇧⌘J spam, ⌘N new message and ⇧⌘N get new mail (was ⌘R).
- "Filter messages like these" in a message's More menu opens the mailbox's filters with a new filter for that sender, ready to pick what happens to their mail.
- Native app: search results from other folders show the folder's name, and drafts are marked Draft in the list.
- Search looks in all folders but Trash and Spam, as Gmail's does, and results from other folders name theirs; "Only in …" (web) or the search scope (app) keeps it to the folder shown. Searches from Trash, Spam and Drafts stay there.
- Recent searches: an empty search box lists your last searches and search words like is:unread or has:attachment; the list is shared between the web and the app, and Clear empties it.
- A renamed label keeps its messages: Petrel moves the label to the new name on every message in all your mailboxes, and a favorite of it follows (web and app).
- Native app: make, rename, recolour and delete labels in the sidebar (New Label, or long-press a label); they are the same labels as in the web app.
- Native app: make, rename and delete a mailbox's own folders from the sidebar (New Folder under each mailbox, long-press a folder for the rest); the main mailbox's folders come first.
- Native app: Favorites at the top of the sidebar, the same list as the web app's; long-press a folder, label or mailbox folder to add or remove it.
- Native app: Undo Send. A sent message waits a few seconds (5 to 30, set in Settings and shared with the web app); Undo opens it again as a draft.
- Native app: Settings in the sidebar. Conversation view and the main mailbox are shared with the web app, and the mailbox you last wrote from is remembered across devices; a full swipe left can archive instead of delete.
- Native app: new mail and changes from other devices show up live while the app is open, as on the web, without pulling to refresh.
- Native app: the sidebar shows Snoozed, and Scheduled lists messages waiting to be sent later; swipe one to send it now or put it back in Drafts.
- Native app: Out of Office in the sidebar sets a mailbox's automatic reply: on or off, an optional date span, subject and text, as on the mailbox's settings page. New API `GET/POST /api/mail/vacation` for it.
- Native app: Print in the reader's More menu (⌘P on the Mac), with subject, sender, people and date over the message; remote images stay out unless shown. The print dialog can also save a PDF.
- Native app: Block Sender (their mail goes to the Trash from now on, after a confirmation) and Save as File (the message as .eml) in the reader's More menu.
- Native app: tapping a new-mail notification opens that message; holding it offers Archive and Mark as Read without opening the app.
- Native app (iOS): notifications for new mail. iOS wakes the app in the background now and then; new unread inbox mail shows as a notification with sender, subject and preview (more than four at once as one summary), and the icon's badge follows.
- Native app: Empty Trash and Empty Spam in the folder's menu, after a confirmation.
- Answering an invitation is remembered: opened again, web and app show the answer you gave (Yes / Maybe / No), not the one the invitation was sent with.
- Native app: calendar invitations — a card with date, time, place, organizer and whether it clashes with your calendar, and Accept / Maybe / Decline, as on the web. Web and app no longer list the invitation's .ics file as an attachment under the card.
- Native app: Unsubscribe under the sender of newsletters, as on the web — after a confirmation it leaves the list with one click or by email, or opens the list's page.
- More Gmail keyboard shortcuts: G then I/S/T/D/A goes to Inbox, Starred, Sent, Drafts or Archive; * then A/N/R/U selects all, none, read or unread; ! reports spam; Z undoes the last action. All listed in the keyboard help.
- Native app: your labels in the sidebar, each with its colour, listing its messages from every mailbox. In German the Archive folder is now „Archiv“, no longer the verb.
- Native app: labels — the list shows each message's labels in their colours, and the context menu's Labels puts them on or takes them off the whole conversation; the labels are the ones made on the web (new GET /api/mail/prefs).
- Native app: writing starts where you type — the cursor is in the body for replies and in To for new messages, and the body comes right after the subject, with attachments below.
- Search operator label: (or l:), as in Gmail: `label:work report` finds messages with that label; listed in the keyboard help.
- Native app: conversations, as on the web — the list shows one row per thread with its message count, swipes and Select act on the whole thread, and the reader shows the earlier messages above, each opening with a tap.
- Native app: Insert Template while writing puts in a template saved on the web, and its subject when there is none yet.
- Native app: From lists every sender address of every mailbox (identities), and the chosen sender's signature goes below the text, with a switch to leave it out.
- Native app: Request Read Receipt in the Send menu, and Send Receipt / Ignore on messages that ask for one.
- Read receipts, as in Outlook: the ✓✓ button while writing asks for one (Disposition-Notification-To); a received message that asks for one shows “… asks for a read receipt” with Send receipt and Ignore, asked once per message, never for your own mail.
- Important messages show a red “!” in the message list too, on the web and in the native app (IMAP, JMAP and POP3).
- Native app: High Importance in the Send menu, kept in drafts, and an “Important” tag on received messages marked so.
- High importance, as in Outlook: the “!” button while writing sends a message as important (Importance and X-Priority headers), and messages others marked important show an “Important” tag in the reader.
- Native app: after archiving, deleting, moving to spam or another folder, or snoozing, a bar at the bottom offers Undo for a few seconds and puts the messages back where they were.
- Undo send time in Settings: a sent message waits 5, 10, 20 or 30 seconds before it goes, as in Gmail. Closing the tab in that time sends it at once instead of losing it.
- Native app: Select in the message list picks several messages, with Select All, and a bar to mark them read or unread, star, archive, move to spam or trash them at once.
- Quoted history folds away, as in Gmail: a reply's quoted earlier messages (from Gmail, Outlook, Apple Mail, Thunderbird, Yahoo, Petrel or plain-text ">" quotes) hide behind a “···” button that shows them again.
- Native app in German: every text of the app has a German translation, shown when the device's language is German.
- Native app: replies quote the message they answer below the text, as the web app does (“On …, … wrote:”); a switch leaves the quote out.
- Sweep, as in Outlook: “Archive all from …” and “Delete all from …” in the reader's ⋯ menu clear a sender's messages out of every inbox at once, with Undo.
- A follow-up that comes due sends a notification (“No reply yet”) to devices with notifications on; it opens the sent message.
- Native app: Mute and Unmute in the message menus, and a Follow Up list in the sidebar with the messages nobody answered (swipe to mark done).
- Search operators, as in Gmail: `from:`, `to:`, `subject:`, `has:attachment`, `is:unread`, `is:starred`, `before:`, `after:`, `newer_than:7d`, `older_than:1m` and "quoted phrases" (German names such as `von:`, `betreff:` and `is:ungelesen` work too). They reach IMAP and JMAP servers as their own search keys; the shortcuts help (?) lists them.
- Native app: hold the Send button (or open its menu on the Mac) to send later — tomorrow morning or afternoon, Monday morning, or a date and time you pick — and to be reminded if there's no reply after 1, 3 or 7 days.
- Send and archive: replies can be sent from the send menu (or with Ctrl/⌘+Shift+Enter) so the conversation leaves the inbox at the same time. Undo puts it back.
- Native app: a filter menu over the list shows only unread, starred or messages with attachments, and marks everything listed as read.
- Save a whole email to keel Office (or the configured file service) from the reader's ⋯ menu, as an .eml file named after its subject.
- Native app: attachments open in Quick Look inside the app, to view, share or save to Files. Before, they opened in the browser, which isn't signed in and showed the sign-in page.
- Mute a conversation (M, or Mute in the ⋯ menu): it's archived, and new replies to it skip the inbox and send no notification. A muted conversation shows a Muted tag, which unmutes it when clicked.
- Native app: drafts. Cancelling a message you've written asks whether to save it as a draft; a draft opens from the Drafts folder with Edit Draft, attachments included, and sending it removes the draft. The app icon shows the inbox's unread count.
- Remind me if there's no reply: in the send menu, pick 1, 3 or 7 days. If nobody answers by then (in the conversation, or with the same subject from someone it went to), the message shows under Follow up in the sidebar, to open and follow up on, or mark done. Cancelling a message scheduled for later drops its reminder too.
- Favorites: any folder of any mailbox, a label, or All inboxes can be kept at the top of the sidebar, from its ⋯ menu. Drag them, or use Move up and Move down, to order them. They're saved with your settings, so every browser shows them.
- A main mailbox: from a mailbox's ⋯ menu, “Make main mailbox”. Petrel opens there instead of All inboxes, and it's listed first.
- Each mailbox in the sidebar opens with its arrow to show its folders, so any folder of any mailbox is one click away. Which ones are open is kept on the device.
- With several mailboxes, a new message starts from the one you last wrote from, and a new event in the calendar you last added one to (else one of that mailbox's calendars). It's remembered with your settings, so it follows you to other browsers. Replies and forwards still go out from the mailbox the message came to. The native app remembers the mailbox too.
- Profile cards: hover or focus a sender's name to see their card, with a button to write to them and one to copy the address. For keel mailboxes, colleagues in your workspace show their job title, department, company, office, phone numbers and manager from keel's company directory.
- Open the calendar with a new event already filled in: `/mail?view=calendar&new=1&title=…&attendees=a@example.com,b@example.com`, and with `chat_room=` the event's video call is that keel Chat room. keel Chat's “Termin” button uses it.
- Add a video call to an event with one click, for keel mailboxes whose workspace has keel Chat: the event gets its own chat room with the invited colleagues, the call link goes into the event (and its description, for apps that don't show links), and the dialog has a Join button. Adding colleagues later invites them to the room too.
- Invite people and book rooms in the event dialog. Petrel suggests addresses as you type, lists the rooms and equipment of your address books (vCard `KIND` location or device, as keel's team address book has them), and shows on a strip for the event's day when each person and room is busy, and whether they are free at the event's time. Saving sends the invitations through your calendar server (RFC 6638); people who answered keep their answer when you change the meeting. Works where the server answers free/busy requests to its scheduling outbox, such as keel.
- Mark an event as “Away” in the event dialog. On keel, your mailbox then answers mail automatically while the event runs, with the event's description, or else with a short note saying when you are back.
- Share a calendar with colleagues in your keel workspace from the calendar's ⋯ menu in the sidebar: they can view it, or also add and change events. Calendars that others shared with you are marked as shared.
- An invitation in a message shows whether it overlaps with events in your calendars, and with which, or that you are free then.
- Attach files from the provider's file storage, such as keel Office, as attachments or as links, and save a message's attachments there: set `PETREL_FILES` to the file picker's address. See “File picker” in the README.
- An app switcher in the top bar for the provider's other web apps, such as an office suite or a dashboard: set `PETREL_APPS` to `Name=https://…` pairs, comma-separated. Without it there is no switcher.
- A proof of concept of Petrel as a native app for iPhone, iPad and Mac, in `apple/`: sign-in in the system's sign-in window (so sign-in links opened in Safari, an existing keel sign-in and passkeys work), folders, the list with swipe actions, reading, searching, and plain-text writing, replying (also to all, with Cc) and forwarding with attachments, address suggestions in To and Cc (contact groups put in all their members), attaching photos, videos and files (with the same reminder as the web app when the text mentions an attachment but none is attached), starring, marking as unread, snoozing (later today, tomorrow, this weekend, next week), moving to any folder of the mailbox and moving to Spam, from the message and the list, over Petrel's API. The list refreshes when the app comes back to the front and after sending. Signing out in the app also ends the session on the server. See `apple/README.md`.
- “Create event” in a message's More menu, as in Gmail and Outlook: opens a new event with the subject as its title, everyone on the message but you as guests, its text with a link back to it, and the first date it names (“am 18.01. um 15 Uhr”, “Freitag 14:30”, “morgen um 9”, “Dec 28 at 3pm”); a date without a time makes an all-day event.
- Contact groups, like distribution lists in Outlook: give contacts one or more groups in the address book. Typing a group's name in To, Cc, Bcc or an event's guests suggests the group, and picking it puts in all its members (once each). The address book shows the groups to filter by and to write to, and imports and exports them as vCard `CATEGORIES`.
- “Open a copy in keel Office” next to Word, Excel, PowerPoint and OpenDocument attachments (with `PETREL_FILES`): keeps a copy in the picker and opens it in the editor. Your edits don't change the attachment. A picker that can't edit yet saves the file instead.
- A reminder before sending when the text or subject mentions an attachment (“anbei”, “im Anhang”, “attached” …) but nothing is attached, as Gmail does: attach a file, or send without. Quoted text and the signature don't count.
- Templates: save what you wrote as a template from the template button in the compose window, and insert it into any message later, where the cursor is; its subject fills an empty subject. Templates are kept on the server, so every browser has them, and saving one under the same name replaces it.
- Send later: the arrow next to Send schedules a message for tomorrow morning, tomorrow afternoon, Monday morning, or a date and time you pick. Petrel's server sends it on time, also when no browser is open, and OpenPGP messages are encrypted and signed when you schedule them. “Scheduled” in the sidebar lists what's waiting, to send now or cancel; a cancelled message goes back to Drafts. Undo right after scheduling reopens it.
- Every message in a conversation has a Forward button next to Reply in its header. Before, Forward was only at the end of the conversation, for its last message.
- Petrel installs as an app: from the browser's menu, or on iPhone and iPad with Share and “Add to Home Screen”. It gets its own icon and window.
- Push notifications of new mail, even while Petrel is closed: turn them on per device in Settings. Each new unread message in an inbox gets one, sender and subject; several at once get one that counts them. Tapping one opens the message. Signing out turns them off for that device. On iPhone and iPad they need Petrel on the home screen (iOS 16.4 or later).
- Compose has a formatting menu: font, size, text colour, highlight, underline, strikethrough, lists, alignment and clearing the formatting. Formatting is written as inline styles, which other mail apps keep. Bulleted lists moved into this menu.
- A signature button in Compose adds the sender's signature, or takes it out again.
- Sign-in with keel: one sign-in with a keel account connects every mailbox it owns, and you switch between them without signing in again. Mailboxes added or removed in keel follow within 15 minutes. Petrel keeps no mailbox password, only the keel sign-in, encrypted, once per user. With `PETREL_KEEL_ONLY=true`, keel is the only way to sign in. See the README.
- `PETREL_EXTRA_PORTS` allows more ports on public addresses, for servers outside the usual ports, such as a calendar server on 8443.

### Changed

- Tern 1.65 and Svelte 5.63. Building Petrel takes far less memory.

### Fixed

- Keyboard shortcuts such as E, #, S or Shift+I act on all selected conversations. They only took the open one.
- Reloading the page keeps a conversation open that is further back than the first 50.
- Folders on IMAP servers list mail by its date. They went by when a message came into the folder, so an old message archived today showed up between new ones.
- The “Has attachment” filter on IMAP finds mail further back: a page could stay short or empty, and the next one repeated messages.
- A refresh in the background no longer cuts a list you scrolled down back to its first 50 messages.
- On phones, every button of an open conversation and of a new message is reachable again: the last menu, attaching files and discarding a draft had slid off the screen. A new message fills the phone, and on wide screens its buttons wrap instead of being cut off.
- The Compose button and the round Compose button on phones have white text again in light mode.
- On the account pages, Mailboxes has its own symbol instead of the one for Mail.
- Opening the account menu no longer leaves the app switcher open, and Escape closes either.
- Section titles in the sidebar, settings and menus are no longer in capitals, as across keel’s apps.
- Paging far down a big IMAP folder is as quick as the first page: Petrel fetched every message before the page asked for (page 31 of a 3000-message inbox took 1.2 s over a 30 ms link, now 0.15 s).
- App: the Undo bar now shows above Calendar, Contacts, Tasks, Files, Settings and the other sheets too (after moving an event, adding a contact or running a filter); on iPhone it was hidden behind them, and the Filters page showed it twice.
- App: when a message can't go (no key for a recipient, a wrong passphrase, a failed upload), the reason shows as an alert instead of a line at the end of the message, where the bar and the keyboard hid it.
- Import: files over a few megabytes were refused (the server's request limit applied, not the import's 4 GB). A file without line breaks no longer loads whole into memory: an import reads in 64 KiB pieces and skips a message over 50 MB as it goes (counted as failed). At most two imports run at once per server; another gets “try again in a minute” (429).
- App: the last line of an HTML message could be cut off (paragraph margins weren't measured), and a message's height wasn't measured again after rotating or when late fonts and images loaded.
- Turning nudges off on the web lasted only until the page was reloaded.
- iOS app in German: the sender menu read "Aus …" instead of "Von …" since the keel Office attach button came.
- The filter list on the web names the usual folders in your language (Archiv instead of Archive).
- App: the usual folders in "Move to" have their names in the app's language (Archiv, Spam …).
- Printouts show the full date with the year instead of "an hour ago".
- A new message opened by a link (from the address book, or a mailto: link) had no sender until the mailbox list had loaded.
- Tasks shows in the sidebar as soon as a mailbox has a calendar, so the first task can be typed in there; before, it appeared only after a task was made from a message.
- Undo Send's delay, where the reader goes after archiving, recent searches and the inbox tabs setting now survive reloading the mail page; the page dropped them before.
- Native app: Cancel on a reply, forward or draft nobody changed closes it without asking to save a draft.
- Native app: Reply in a conversation that ends with an emoji reaction answers the message reacted to, as the web does.
- Native app: a task's Open Message opens the message in whatever folder it is now, not only in the inbox.
- Open in the follow-up reminders list now shows the message; it only changed the address before.
- Reply in a conversation that ends with an emoji reaction answers the message reacted to, not the reaction.
- Native app: replies and forwards of a message with pictures in its text now send those pictures along, so the quote no longer shows them broken.
- Replies, forwards and reopened drafts keep the pictures in the quoted text instead of showing broken images.
- Native app: notices such as "Event added" no longer offer an Undo that does nothing.
- All-day events no longer land a day early in time zones east of UTC (such as Germany), and they show on the right day in every time zone, in the calendar and in invitations.
- Native app: newsletters laid out wider than the screen are scaled to fit instead of being cut off at the right.
- The calendar kept loading forever, without its “no calendars” note, when there were no calendars. A new event asked for then (from a message or keel Chat) says there's no calendar instead of doing nothing.
- In a message's More menu, the buttons were dimmer than the links above them.

- “Add video call” in the event dialog no longer shows for mailboxes whose keel workspace has no keel Chat, once keel has said so; it failed with an error each time. Petrel asks again after six hours, in case Chat was added.
- Deleting a draft that is open in a window closes the window, and the draft no longer comes back. The list could still show an older copy of the draft than the window had saved, which failed to delete and left the window saving a new one.
- On phones and tablets, the ⋯ menus of folders and calendars in the sidebar couldn't be opened: they only showed on hover. They now always show there, beside the counts.
- The Write button shrank when the sidebar was taller than the window.
- Desktop notifications for new mail switched themselves off again with the next page load.
- The event dialog's invite field looks like the other fields, and start and end times fit on one row.

- In direct mode, signing out on one device signed your mailbox out on your other devices too: every sign-out removed its stored password. It's now removed when you sign out of your last session.
- When a JMAP server refuses logins for a while (HTTP 429, for example after too many failed attempts), Petrel says so in plain words instead of showing the server's raw answer, and push waits as long as the server asks before it tries again.
- One message being written no longer leaves two or three drafts behind, and sending it removes its draft. Saves overlapped: closing or sending while an autosave was still running kept both. On IMAP servers without UIDPLUS, every save added a new draft.
- Signatures longer than 20,000 characters weren't saved, and no message said why. HTML pasted from a browser often is that long, with an embedded logo almost always. The limit now applies after cleaning and is 256 KB, and a signature over it shows an error under the field. Pasting into the signature field also kept no embedded images.
- Images embedded in a signature, such as a logo in a signature copied from another mail app, were removed when saving it and showed as a broken image. They're kept now, and sent as images inside the message (`cid:`), which Gmail and Outlook show; they don't show `data:` images.
- Address suggestions in Compose have space between them, and only one is highlighted: the one under the pointer or picked with the arrow keys.
- The focus ring of the signature field goes round the whole field, toolbar included, and follows its rounded corners.
- Two requests on one mailbox at the same moment could both renew its OAuth token (Gmail, Outlook).
- With a JMAP login that reaches several accounts, a change in one of them reloaded all of them.
- Every view in the mail app has its own address: each folder, mailbox, open conversation and the calendar. Back and forward move between them, and reloading the page stays where you were. Before, leaving the calendar kept `#calendar` in the address, so reloading or going back opened the calendar again. The browser tab shows the folder's name or Calendar.
- Signatures keep their simple inline styles (colours, fonts, spacing, borders) and table layout, so a signature with a logo beside the text arrives as designed. Pasting HTML into the signature field, including HTML source copied as text, keeps it as it is. Scripts, event handlers, `javascript:` links and `url()` in styles are still removed.
- An empty folder's "All done" message was squeezed into 30 pixels, with its icon and text on top of each other, and the Empty trash and Empty spam buttons grew into large circles.
- With messages selected, the last actions in the selection bar (Snooze, clear selection) were cut off in a narrow list.
- Menus:
  - Snooze options wrapped onto two lines and overlapped each other.
  - Long entries, such as blocking a long address, spilled out of their row.
  - Opening Move, Labels or Snooze left the More menu open underneath.
- The calendar's view switcher and its "+n more" links picked up styles from the mail list.
- Tooltips wait half a second before they show, instead of a quarter second.
- The To field in Compose showed a focus box that the other fields don't have.
- Spacing on the settings pages:
  - **Settings:** the resend-confirmation button sits beside the unconfirmed address, not pressed against the field under it.
  - **Encryption:** "Import private key" sits beside "Create key".
  - **Contacts:** the toolbar buttons have the same height.

## [0.1.0] - 2026-11-17

The first release: a webmail client for any IMAP, JMAP or POP3 mailbox, in English and German. See the [README](README.md#features) for the full feature list and settings.

### Added

- **Mail:**
  - IMAP with IDLE push, JMAP with EventSource push, POP3 with flags kept by Petrel, SMTP submission
  - Gmail and Outlook through OAuth
  - setup finds a mailbox's servers from its address
- **Reading:** a unified inbox, conversations, search with filters, and sanitized HTML with remote images blocked until you allow them.
- **Writing:**
  - rich text, attachments, address suggestions, and drafts saved to the server as you type
  - undo send
  - addresses to send as, each with its own signature and Reply-To
- **Organizing:**
  - archive, delete, spam, move, star, labels and snooze
  - make, rename and delete folders; empty Trash and Spam; mark a folder as read
  - unsubscribe (one click where the list allows it) and block senders
  - print, show the original, download as .eml
- **Filters and vacation replies,** run by the mail server as Sieve: ManageSieve for IMAP, JMAP Sieve and VacationResponse for JMAP.
- **OpenPGP:** encrypt, sign, decrypt and verify, with keys from Web Key Directories, Autocrypt and attachments. Private keys are unlocked on the server; the README says what that means.
- **Calendar:** your provider's CalDAV calendars, with day, week, month and list views. Answer invitations from mail, and Petrel replies to the organizer.
- **Contacts:** an address book with vCard import and export.
- **The rest:**
  - desktop notifications for new mail
  - the storage used and the quota, for each mailbox
  - themes, accent colors, densities and layouts
  - a right-to-left layout
- **Sign-in:** Petrel accounts with passwords, passkeys, two-step codes and GitHub or Google, or direct mode, where people sign in with the mailbox itself (`PETREL_AUTH_MODE=direct`).
- **Running it in public:**
  - mailbox passwords are encrypted at rest
  - no connections to private addresses or non-mail ports
  - failed sign-ins, connection tests and settings lookups are rate-limited
- **Teams,** off unless `PETREL_TEAMS=true`.

### Known limitations

- Filters, vacation replies and calendars don't work for Gmail and Outlook mailboxes: Petrel's sign-in with them covers mail only, and neither offers Sieve.
- POP3 mailboxes have no folders, quota or server-side filters, because POP3 has none.

[Unreleased]: https://github.com/Unfield/petrel/compare/v0.56.0...HEAD
[0.56.0]: https://github.com/Unfield/petrel/compare/v0.55.3...v0.56.0
[0.55.3]: https://github.com/Unfield/petrel/compare/v0.55.2...v0.55.3
[0.55.2]: https://github.com/Unfield/petrel/compare/v0.55.1...v0.55.2
[0.55.1]: https://github.com/Unfield/petrel/compare/v0.55.0...v0.55.1
[0.55.0]: https://github.com/Unfield/petrel/compare/v0.54.0...v0.55.0
[0.54.0]: https://github.com/Unfield/petrel/compare/v0.53.0...v0.54.0
[0.53.0]: https://github.com/Unfield/petrel/compare/v0.52.1...v0.53.0
[0.52.1]: https://github.com/Unfield/petrel/compare/v0.52.0...v0.52.1
[0.52.0]: https://github.com/Unfield/petrel/compare/v0.51.0...v0.52.0
[0.51.0]: https://github.com/Unfield/petrel/compare/v0.50.0...v0.51.0
[0.50.0]: https://github.com/Unfield/petrel/compare/v0.49.1...v0.50.0
[0.49.1]: https://github.com/Unfield/petrel/compare/v0.49.0...v0.49.1
[0.49.0]: https://github.com/Unfield/petrel/compare/v0.48.1...v0.49.0
[0.48.1]: https://github.com/Unfield/petrel/compare/v0.48.0...v0.48.1
[0.48.0]: https://github.com/Unfield/petrel/compare/v0.47.1...v0.48.0
[0.47.1]: https://github.com/Unfield/petrel/compare/v0.47.0...v0.47.1
[0.47.0]: https://github.com/Unfield/petrel/compare/v0.46.0...v0.47.0
[0.46.0]: https://github.com/Unfield/petrel/compare/v0.45.0...v0.46.0
[0.45.0]: https://github.com/Unfield/petrel/compare/v0.44.0...v0.45.0
[0.44.0]: https://github.com/Unfield/petrel/compare/v0.43.0...v0.44.0
[0.43.0]: https://github.com/Unfield/petrel/compare/v0.42.0...v0.43.0
[0.42.0]: https://github.com/Unfield/petrel/compare/v0.41.1...v0.42.0
[0.41.1]: https://github.com/Unfield/petrel/compare/v0.41.0...v0.41.1
[0.41.0]: https://github.com/Unfield/petrel/compare/v0.40.0...v0.41.0
[0.40.0]: https://github.com/Unfield/petrel/compare/v0.39.0...v0.40.0
[0.39.0]: https://github.com/Unfield/petrel/compare/v0.38.2...v0.39.0
[0.38.2]: https://github.com/Unfield/petrel/compare/v0.38.1...v0.38.2
[0.38.1]: https://github.com/Unfield/petrel/compare/v0.38.0...v0.38.1
[0.38.0]: https://github.com/Unfield/petrel/compare/v0.37.1...v0.38.0
[0.37.1]: https://github.com/Unfield/petrel/compare/v0.37.0...v0.37.1
[0.37.0]: https://github.com/Unfield/petrel/compare/v0.36.0...v0.37.0
[0.36.0]: https://github.com/Unfield/petrel/compare/v0.35.1...v0.36.0
[0.35.1]: https://github.com/Unfield/petrel/compare/v0.35.0...v0.35.1
[0.35.0]: https://github.com/Unfield/petrel/compare/v0.34.0...v0.35.0
[0.34.0]: https://github.com/Unfield/petrel/compare/v0.33.0...v0.34.0
[0.33.0]: https://github.com/Unfield/petrel/compare/v0.32.0...v0.33.0
[0.32.0]: https://github.com/Unfield/petrel/compare/v0.31.1...v0.32.0
[0.31.1]: https://github.com/Unfield/petrel/compare/v0.31.0...v0.31.1
[0.31.0]: https://github.com/Unfield/petrel/compare/v0.30.0...v0.31.0
[0.30.0]: https://github.com/Unfield/petrel/compare/v0.29.0...v0.30.0
[0.29.0]: https://github.com/Unfield/petrel/compare/v0.28.0...v0.29.0
[0.28.0]: https://github.com/Unfield/petrel/compare/v0.27.0...v0.28.0
[0.27.0]: https://github.com/Unfield/petrel/compare/v0.26.0...v0.27.0
[0.26.0]: https://github.com/Unfield/petrel/compare/v0.25.0...v0.26.0
[0.25.0]: https://github.com/Unfield/petrel/compare/v0.24.0...v0.25.0
[0.24.0]: https://github.com/Unfield/petrel/compare/v0.23.0...v0.24.0
[0.23.0]: https://github.com/Unfield/petrel/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/Unfield/petrel/compare/v0.21.0...v0.22.0
[0.21.0]: https://github.com/Unfield/petrel/compare/v0.20.0...v0.21.0
[0.20.0]: https://github.com/Unfield/petrel/compare/v0.19.0...v0.20.0
[0.19.0]: https://github.com/Unfield/petrel/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/Unfield/petrel/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/Unfield/petrel/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/Unfield/petrel/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/Unfield/petrel/compare/v0.14.0...v0.15.0
[0.14.0]: https://github.com/Unfield/petrel/compare/v0.13.1...v0.14.0
[0.13.1]: https://github.com/Unfield/petrel/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/Unfield/petrel/compare/v0.12.0...v0.13.0
[0.12.0]: https://github.com/Unfield/petrel/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/Unfield/petrel/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/Unfield/petrel/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/Unfield/petrel/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/Unfield/petrel/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/Unfield/petrel/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/Unfield/petrel/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/Unfield/petrel/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/Unfield/petrel/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/Unfield/petrel/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/Unfield/petrel/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/Unfield/petrel/releases/tag/v0.1.0
