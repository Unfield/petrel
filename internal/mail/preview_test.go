package mail

import "testing"

func TestListPreview(t *testing.T) {
	for _, c := range []struct{ name, text, html, want string }{
		{"outlook", "", `<p>Sounds good.</p><div id="divRplyFwdMsg"><hr><b>From:</b> Tom</div><div>Earlier</div>`, "Sounds good."},
		{"gmail", "", `<div>Yes!</div><br><div class="gmail_quote">On Mon, Dec 1, 2026 at 9:00 AM Tom &lt;t@x.test&gt; wrote:<blockquote>Lunch?</blockquote></div>`, "Yes!"},
		{"only a quote", "", `<div class="gmail_quote">On Mon wrote: <blockquote>Lunch?</blockquote></div>`, "On Mon wrote: Lunch?"},
		{"plain", "Yes, Friday.\n\nOn 1 Dec 2026, at 09:00, Tom <t@x.test> wrote:\n> Lunch?\n", "", "Yes, Friday."},
		{"german", "Passt mir.\n\nAm 01.12.2026 um 09:00 schrieb Tom Becker <t@x.test>:\n> Mittag?\n", "", "Passt mir."},
		{"link", "See Prices <https://x.test/prices?a=b> and\nwrite <https://x.test>", "", "See Prices and write"},
		{"quote only", "> On 1 Dec 2026, Tom wrote:\n>\n> Lunch?\n", "", "On 1 Dec 2026, Tom wrote: Lunch?"},
		{"address only", "<https://x.test/a>", "", "<https://x.test/a>"},
		{"original message", "Danke!\n\n-----Ursprüngliche Nachricht-----\nVon: Tom\n", "", "Danke!"},
		{"no quote", "On 3 March we move. Tom wrote the list.", "", "On 3 March we move. Tom wrote the list."},
		{"starts with the line", "On 1 Dec 2026, Tom wrote: Lunch?", "", "On 1 Dec 2026, Tom wrote: Lunch?"},
	} {
		if got := listPreview(c.text, c.html, 200); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
