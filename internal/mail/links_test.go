package mail

import (
	"strings"
	"testing"
)

func TestCleanLinks(t *testing.T) {
	for in, want := range map[string]string{
		"https://shop.test/a?utm_source=news&utm_medium=email&id=7":      "https://shop.test/a?id=7",
		"https://shop.test/a?id=7&fbclid=x&b=%20c+d&b=2#top":             "https://shop.test/a?id=7&b=%20c+d&b=2#top",
		"https://shop.test/a?utm_campaign=x#part":                        "https://shop.test/a#part",
		"https://shop.test/a?ID=1&MC_EID=2":                              "https://shop.test/a?ID=1",
		"https://shop.test/a?q=it's&gclid=1":                             "https://shop.test/a?q=it's",
		"https://shop.test/a?my_utm_source=1&source=2":                   "https://shop.test/a?my_utm_source=1&source=2",
		"https://shop.test/a?next=https%3A%2F%2Fb.test%3Futm_source%3Dx": "https://shop.test/a?next=https%3A%2F%2Fb.test%3Futm_source%3Dx",
		"https://shop.test/unsubscribe?u=1&mc_eid=2":                     "https://shop.test/unsubscribe?u=1&mc_eid=2",
		"https://files.test/a?utm_source=x&X-Amz-Signature=abc":          "https://files.test/a?utm_source=x&X-Amz-Signature=abc",
		"https://shop.test/a":                                            "https://shop.test/a",
	} {
		esc := func(s string) string {
			return strings.NewReplacer("&", "&amp;", "'", "&#39;").Replace(s)
		}
		for _, m := range []*Message{{HTML: `<p><a href="` + esc(in) + `">x</a></p>`}, {Text: "See " + in + " ok"}} {
			if m.HTML == "" && strings.Contains(in, "'") {
				continue // plain text links end at a quote
			}
			if b := Clean(m); !strings.Contains(b.HTML, `href="`+esc(want)+`"`) {
				t.Errorf("%s: %s", in, b.HTML)
			}
		}
	}
	if b := Clean(&Message{HTML: `<img src="https://shop.test/p.png?utm_source=x">`}); !strings.Contains(b.HTML, "utm_source") {
		t.Errorf("pictures keep their address: %s", b.HTML)
	}
}
