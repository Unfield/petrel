package app

import "testing"

func TestParseFiles(t *testing.T) {
	if f := ParseFiles("keel Office=https://office.keel.run/pick"); f == nil || f.Name != "keel Office" || f.URL != "https://office.keel.run/pick" {
		t.Fatalf("got %+v", f)
	}
	for _, v := range []string{"", "Office=javascript:alert(1)", "=https://x.test/pick"} {
		if f := ParseFiles(v); f != nil {
			t.Errorf("%q: got %+v", v, f)
		}
	}
}
