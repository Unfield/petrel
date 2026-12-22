package attachments

import "testing"

func TestNames(t *testing.T) {
	used := map[string]bool{}
	for _, c := range []struct{ in, want string }{
		{"report.pdf", "report.pdf"}, {"Report.pdf", "Report (2).pdf"}, {"report.pdf", "report (3).pdf"},
		{"../../etc/passwd", "passwd"}, {`C:\x\y.txt`, "y.txt"}, {"", "attachment-6"},
	} {
		if got := Unique(FileName(c.in, len(used)), used); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
	if got := ZipName(`Re: Q4 / "final"`); got != "Re Q4 final .zip" && got != `Re Q4 final.zip` {
		t.Errorf("ZipName = %q", got)
	}
	if got := ZipName(""); got != "attachments.zip" {
		t.Errorf("ZipName empty = %q", got)
	}
}
