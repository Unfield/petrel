package mail

import (
	"bufio"
	"bytes"
	"io"
	"net/textproto"
	"regexp"
	"strings"
)

// Bounce is what a delivery report (RFC 3464) says: whom a message didn't
// reach, or not yet, and which message it was.
type Bounce struct {
	To []BounceTo `json:"to"`
	// Delayed: the server is still trying, nothing has failed.
	Delayed bool `json:"delayed,omitempty"`
	// Original is the message's Message-ID, without the brackets.
	Original string `json:"-"`
}

// BounceTo is an address a message didn't reach.
type BounceTo struct {
	Email string `json:"email"`
	// Why is one of the Why constants, "" when the report doesn't say.
	Why string `json:"why,omitempty"`
	// Detail is the other server's own words.
	Detail string `json:"detail,omitempty"`
}

// Why a message didn't arrive, from the status code (RFC 3463).
const (
	WhyUnknown     = "unknown"     // no such address
	WhyDomain      = "domain"      // no such domain, or it takes no mail
	WhyFull        = "full"        // the mailbox is full
	WhySize        = "size"        // the message is too large
	WhyRefused     = "refused"     // blocked: by a rule, or taken for spam
	WhyUnreachable = "unreachable" // the other server didn't answer in time
)

const (
	maxReport   = 64 << 10 // the most of a delivery report that is read
	maxOriginal = 64 << 10 // and of the returned message, for its headers
)

func isDeliveryStatus(ct string) bool {
	return ct == "message/delivery-status" || ct == "message/global-delivery-status"
}

// isReturned says whether a part of a report is the message itself, or
// its headers.
func isReturned(ct string) bool {
	return ct == "message/rfc822" || ct == "message/global" || ct == "text/rfc822-headers" || ct == "message/global-headers"
}

// onlyHeaders says whether a part is a returned message's headers alone:
// nothing to open, unlike the message itself.
func onlyHeaders(ct string) bool {
	return ct == "text/rfc822-headers" || ct == "message/global-headers"
}

// bounceOf reads a delivery report; nil when it tells of no trouble.
func bounceOf(body []byte) *Bounce {
	if len(body) > maxReport {
		body = body[:maxReport]
	}
	r := textproto.NewReader(bufio.NewReader(io.MultiReader(bytes.NewReader(body), strings.NewReader("\r\n\r\n"))))
	var failed, delayed []BounceTo
	for {
		h, err := r.ReadMIMEHeader()
		email := reportAddress(h.Get("Original-Recipient"))
		if email == "" {
			email = reportAddress(h.Get("Final-Recipient"))
		}
		if email != "" && len(failed)+len(delayed) < 50 {
			_, detail, ok := strings.Cut(h.Get("Diagnostic-Code"), ";")
			if !ok {
				detail = h.Get("Diagnostic-Code")
			}
			detail = strings.Join(strings.Fields(strings.ToValidUTF8(detail, "")), " ")
			if n := []rune(detail); len(n) > 400 {
				detail = string(n[:400]) + "…"
			}
			to := BounceTo{Email: email, Why: why(h.Get("Status"), detail), Detail: detail}
			switch strings.ToLower(strings.TrimSpace(h.Get("Action"))) {
			case "failed":
				failed = append(failed, to)
			case "delayed":
				delayed = append(delayed, to)
			}
		}
		if err != nil {
			break
		}
	}
	switch {
	case len(failed) > 0:
		return &Bounce{To: failed}
	case len(delayed) > 0:
		return &Bounce{To: delayed, Delayed: true}
	}
	return nil
}

// reportAddress takes the address out of "rfc822; ada@example.com".
func reportAddress(s string) string {
	kind, a, ok := strings.Cut(s, ";")
	if !ok {
		a = kind
	}
	a = strings.Trim(strings.TrimSpace(a), "<>")
	if i := strings.LastIndexByte(a, '@'); i < 1 || i == len(a)-1 || strings.ContainsAny(a, " \t,") {
		return ""
	}
	return a
}

var statusCode = regexp.MustCompile(`\b[245]\.\d{1,3}\.\d{1,3}\b`)

// why reads the status. Many servers put a plain 5.0.0 there and the real
// code in their answer.
func why(status, detail string) string {
	if w := whyCode(statusCode.FindString(status)); w != "" {
		return w
	}
	return whyCode(statusCode.FindString(detail))
}

func whyCode(code string) string {
	if code == "" {
		return ""
	}
	switch rest := code[2:]; rest {
	case "1.1", "1.3", "1.6", "2.1":
		return WhyUnknown
	case "1.10":
		return WhyDomain // a null MX: the domain takes no mail (RFC 7505)
	case "1.2", "4.4":
		return WhyDomain
	case "2.2":
		return WhyFull
	case "2.3", "3.4":
		return WhySize
	case "4.1", "4.2", "4.7":
		return WhyUnreachable
	default:
		if strings.HasPrefix(rest, "7.") {
			return WhyRefused
		}
	}
	return ""
}

// returnedID is the Message-ID of a returned message, of which a report
// may hold only the headers, or a part of them.
func returnedID(body []byte) string {
	if len(body) > maxOriginal {
		body = body[:maxOriginal]
	}
	h, _ := textproto.NewReader(bufio.NewReader(bytes.NewReader(body))).ReadMIMEHeader()
	id := strings.TrimSpace(h.Get("Message-Id"))
	if i := strings.IndexByte(id, '>'); i > 0 {
		id = id[:i]
	}
	return strings.TrimPrefix(id, "<")
}
