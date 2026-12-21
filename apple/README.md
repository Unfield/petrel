# Petrel for iPhone, iPad and Mac

A proof of concept: Petrel as a native SwiftUI app, one target for iOS 18 and macOS 15. It talks to a Petrel server's JSON API; it doesn't speak IMAP or JMAP itself, so every mailbox kind and every sign-in that Petrel has works here too.

## What it does

- Sign-in: enter the server's address, then sign in on Petrel's own sign-in page in the system's sign-in window (ASWebAuthenticationSession, RFC 8252). That window shares Safari's cookies, so a sign-in link opened in Safari, a keel or Petrel session already there, and passkeys all work. Petrel's `/native/signed-in` then sends the window back to `petrel://signed-in` with a one-time code, which the app trades with its PKCE verifier at `/api/native/session` for a session of its own (Tern's `HandOff`/`TakeHandOff`).
- Folders: inbox, starred, drafts, sent, archive, junk and trash across all mailboxes, then each mailbox's own folders.
- The list: unread dots, stars, attachments, swipe to archive, trash or mark read, a context menu, pull to refresh, more on scrolling.
- Searching: the search field above the list looks through the folder shown, as the web app's search does.
- Reading: the server's cleaned HTML in a web view with scripts off and, until asked, no remote images, like the web reader. Links open in the browser. Attachments open from the server.
- Writing: a new message, a reply or a forward, plain text, from any of the mailboxes. A forward quotes the message below your text and sends its attachments along, as the web app does.
- On the Mac: three columns, ⌘N for a new message, ⌘R to refresh.

## Not yet

- Push notifications: native ones need APNs on the server, beside Web Push.
- Offline: nothing is kept on the device.
- Rich text, attachments of your own and drafts when writing; search; the calendar and contacts.
- German: the app's own words are English only.

## Build

```sh
brew install xcodegen
cd apple
xcodegen
open Petrel.xcodeproj
```

The project file is generated from `project.yml`: change that, not the project.

To try it against a local Petrel, run `go run ./cmd/devmail` and Petrel (`npm run dev`, or a build with `HOST=127.0.0.1`), and enter `http://localhost:5173` or its address in the app. Plain HTTP is allowed only to the local machine.
