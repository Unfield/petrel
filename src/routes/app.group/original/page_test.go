package original

import "testing"

func TestSummary(t *testing.T) {
	raw := "From: =?utf-8?q?B=C3=A4ckerei?= <a@b.test>\r\nTo: s@p.test\r\nSubject: Hi\r\nMessage-ID: <x@b.test>\r\n" +
		"Authentication-Results: mx.p.test; dkim=pass header.d=b.test;\r\n spf=softfail smtp.mailfrom=b.test; dmarc=fail (p=reject) header.from=b.test;\r\n dkim=fail header.d=other.test\r\n\r\nbody\r\n"
	fields, checks := Summary([]byte(raw))
	if len(fields) != 4 || fields[1].Key != "From" || fields[1].Value != "Bäckerei <a@b.test>" {
		t.Fatalf("fields: %+v", fields)
	}
	want := []Check{{"SPF", "softfail", "b.test"}, {"DKIM", "pass", "b.test"}, {"DMARC", "fail", "b.test"}}
	if len(checks) != 3 {
		t.Fatalf("checks: %+v", checks)
	}
	for i, c := range want {
		if checks[i] != c {
			t.Errorf("check %d: %+v, want %+v", i, checks[i], c)
		}
	}
	if _, c := Summary([]byte("Subject: x\r\n\r\n")); len(c) != 0 {
		t.Errorf("no header: %+v", c)
	}
}
