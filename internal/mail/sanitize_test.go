package mail

import (
	"strings"
	"testing"
)

const keelSignature = `<table cellpadding="0" cellspacing="0" border="0" style="border-collapse:collapse;font-family:-apple-system,'Segoe UI',Helvetica,Arial,sans-serif;color:#1f2523;"><tr><td valign="top" style="padding:2px 16px 0 0;"><a href="https://keel.run" style="text-decoration:none;"><img src="https://keel.run/mail/keel-icon.png" width="44" height="44" alt="keel.run" style="display:block;width:44px;height:44px;border:0;border-radius:10px;"></a></td><td valign="top" style="border-left:2px solid #0f8a6a;padding:0 0 0 16px;"><strong style="font-size:15px;line-height:20px;color:#1f2523;">Marcel Drinkuth</strong><br><span style="font-size:13px;line-height:19px;color:#5b6461;">Gründer · keel.run</span><br><a href="mailto:mdrinkuth@keel.run" style="color:#0f8a6a;text-decoration:none;">mdrinkuth@keel.run</a></td></tr></table>`

func TestCleanDropsTrackers(t *testing.T) {
	for tag, tracker := range map[string]bool{
		`<img src="https://t.example.com/o.gif?u=1" width="1" height="1" alt="">`:                        true,
		`<img height=0 width=0 src='http://t.example.com/o'>`:                                            true,
		`<img src="//t.example.com/o.gif" style="width:1px;height:1px;border:0">`:                        true,
		`<img src="https://t.example.com/o.gif" style="border:0; height: 1px !important; width: 1px">`:   true,
		`<img src="https://x.us1.list-manage.com/track/open.php?u=1&id=2">`:                              true,
		`<img src="https://u1.ct.sendgrid.net/wf/open?upn=abc" alt="a > b">`:                             true,
		`<img src="https://cdn.example.com/logo.png" width="120" height="40">`:                           false,
		`<img src="https://cdn.example.com/logo.png">`:                                                   false,
		`<img src="https://cdn.example.com/line.png" width="600" height="1">`:                            false,
		`<img src="https://cdn.example.com/a.png" width="1" height="1" style="width:100px;height:50px">`: false,
		`<img src="https://cdn.example.com/a.png" style="max-width:1px;max-height:1px">`:                 false,
		`<img src="cid:dot" width="1" height="1">`:                                                       false,
	} {
		b := Clean(&Message{HTML: "<p>Hi</p>" + tag + "<p>there</p>"})
		if (b.Trackers == 1) != tracker || strings.Contains(b.HTML, "<img") == tracker || b.HasRemote != (!tracker && !strings.Contains(tag, "cid:")) {
			t.Errorf("%s: %+v", tag, b)
		}
		if !strings.Contains(b.HTML, "<p>Hi</p>") || !strings.Contains(b.HTML, "<p>there</p>") {
			t.Errorf("%s: text lost: %s", tag, b.HTML)
		}
	}
}

func TestCleanFragmentKeepsSignatureStyles(t *testing.T) {
	out := CleanFragment(keelSignature)
	for _, want := range []string{
		`cellpadding="0"`, `cellspacing="0"`, `border="0"`, `valign="top"`,
		`width="44"`, `height="44"`,
		`border-collapse: collapse`, `font-family: -apple-system,&#39;Segoe UI&#39;,Helvetica,Arial,sans-serif`,
		`color: #1f2523`, `padding: 2px 16px 0 0`, `text-decoration: none`,
		`display: block`, `width: 44px`, `height: 44px`, `border: 0`, `border-radius: 10px`,
		`border-left: 2px solid #0f8a6a`, `padding: 0 0 0 16px`,
		`font-size: 15px`, `line-height: 20px`, `color: #5b6461`, `color: #0f8a6a`,
		`href="https://keel.run"`, `href="mailto:mdrinkuth@keel.run"`, `Gründer · keel.run`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestCleanFragmentDropsDangerous(t *testing.T) {
	in := keelSignature +
		`<script>alert(1)</script>` +
		`<img src="https://x.test/a.png" onerror="alert(1)">` +
		`<a href="javascript:alert(1)">x</a>` +
		`<div style="background-image:url(https://x.test/t.png);color:red">a</div>` +
		`<div style="background-color:url(https://x.test/t.png)">b</div>` +
		`<div style="width:expression(alert(1));position:absolute;top:0">c</div>` +
		`<span style="display:none">d</span>`
	out := strings.ToLower(CleanFragment(in))
	for _, bad := range []string{"<script", "alert(", "onerror", "javascript:", "url(", "expression", "position", "display: none", "background-image"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q survived:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, "color: red") {
		t.Errorf("safe color next to a url() was dropped:\n%s", out)
	}
}

func TestCleanFragmentKeepsEmbeddedImages(t *testing.T) {
	in := `<img src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==" width="44">` +
		`<img src="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==">`
	out := CleanFragment(in)
	if !strings.Contains(out, `src="data:image/png;base64,`) {
		t.Errorf("embedded image dropped: %s", out)
	}
	if strings.Contains(out, "text/html") {
		t.Errorf("non-image data: URI kept: %s", out)
	}
}
