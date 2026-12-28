package app

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	birthISO  = regexp.MustCompile(`^(\d{4}|--)-?(\d{2})-?(\d{2})(?:[T ].*)?$`)
	birthDots = regexp.MustCompile(`^(\d{1,2})\.\s?(\d{1,2})\.\s?(\d{4})?$`)
	birthUS   = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})$`)
)

// Birthday reads a birthday as address books write it (1990-05-12, 19900512,
// --0512, 12.5.1990, 5/12/1990) and gives it as 1990-05-12, or --05-12 when
// the year isn't known; "" when it is no day.
func Birthday(s string) string {
	s = strings.TrimSpace(s)
	var y, m, d string
	if x := birthISO.FindStringSubmatch(s); x != nil {
		y, m, d = x[1], x[2], x[3]
	} else if x := birthDots.FindStringSubmatch(s); x != nil {
		y, m, d = x[3], x[2], x[1]
	} else if x := birthUS.FindStringSubmatch(s); x != nil {
		y, m, d = x[3], x[1], x[2]
	}
	year, _ := strconv.Atoi(y)
	month, _ := strconv.Atoi(m)
	day, _ := strconv.Atoi(d)
	// Apple writes 1604 for a year it doesn't know.
	known := year > 1604
	if !known {
		year = 2000 // has a 29 February
	}
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if month < 1 || day < 1 || int(t.Month()) != month || t.Day() != day {
		return ""
	}
	if !known {
		return fmt.Sprintf("--%02d-%02d", month, day)
	}
	return t.Format(time.DateOnly)
}
