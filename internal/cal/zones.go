package cal

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/emersion/go-ical"
)

// windowsZones are the zones Outlook and Exchange name their own way
// (CLDR's windowsZones, each with the place it stands for).
var windowsZones = map[string]string{
	"dateline standard time":          "Etc/GMT+12",
	"utc-11":                          "Etc/GMT+11",
	"aleutian standard time":          "America/Adak",
	"hawaiian standard time":          "Pacific/Honolulu",
	"marquesas standard time":         "Pacific/Marquesas",
	"alaskan standard time":           "America/Anchorage",
	"utc-09":                          "Etc/GMT+9",
	"pacific standard time (mexico)":  "America/Tijuana",
	"utc-08":                          "Etc/GMT+8",
	"pacific standard time":           "America/Los_Angeles",
	"us mountain standard time":       "America/Phoenix",
	"mountain standard time (mexico)": "America/Mazatlan",
	"mountain standard time":          "America/Denver",
	"yukon standard time":             "America/Whitehorse",
	"central america standard time":   "America/Guatemala",
	"central standard time":           "America/Chicago",
	"easter island standard time":     "Pacific/Easter",
	"central standard time (mexico)":  "America/Mexico_City",
	"canada central standard time":    "America/Regina",
	"sa pacific standard time":        "America/Bogota",
	"eastern standard time (mexico)":  "America/Cancun",
	"eastern standard time":           "America/New_York",
	"haiti standard time":             "America/Port-au-Prince",
	"cuba standard time":              "America/Havana",
	"us eastern standard time":        "America/Indianapolis",
	"turks and caicos standard time":  "America/Grand_Turk",
	"paraguay standard time":          "America/Asuncion",
	"atlantic standard time":          "America/Halifax",
	"venezuela standard time":         "America/Caracas",
	"central brazilian standard time": "America/Cuiaba",
	"sa western standard time":        "America/La_Paz",
	"pacific sa standard time":        "America/Santiago",
	"newfoundland standard time":      "America/St_Johns",
	"tocantins standard time":         "America/Araguaina",
	"e. south america standard time":  "America/Sao_Paulo",
	"sa eastern standard time":        "America/Cayenne",
	"argentina standard time":         "America/Buenos_Aires",
	"greenland standard time":         "America/Godthab",
	"montevideo standard time":        "America/Montevideo",
	"magallanes standard time":        "America/Punta_Arenas",
	"saint pierre standard time":      "America/Miquelon",
	"bahia standard time":             "America/Bahia",
	"utc-02":                          "Etc/GMT+2",
	"azores standard time":            "Atlantic/Azores",
	"cape verde standard time":        "Atlantic/Cape_Verde",
	"utc":                             "Etc/UTC",
	"gmt standard time":               "Europe/London",
	"greenwich standard time":         "Atlantic/Reykjavik",
	"sao tome standard time":          "Africa/Sao_Tome",
	"morocco standard time":           "Africa/Casablanca",
	"w. europe standard time":         "Europe/Berlin",
	"central europe standard time":    "Europe/Budapest",
	"romance standard time":           "Europe/Paris",
	"central european standard time":  "Europe/Warsaw",
	"w. central africa standard time": "Africa/Lagos",
	"jordan standard time":            "Asia/Amman",
	"gtb standard time":               "Europe/Bucharest",
	"middle east standard time":       "Asia/Beirut",
	"egypt standard time":             "Africa/Cairo",
	"e. europe standard time":         "Europe/Chisinau",
	"syria standard time":             "Asia/Damascus",
	"west bank standard time":         "Asia/Hebron",
	"south africa standard time":      "Africa/Johannesburg",
	"fle standard time":               "Europe/Kiev",
	"israel standard time":            "Asia/Jerusalem",
	"south sudan standard time":       "Africa/Juba",
	"kaliningrad standard time":       "Europe/Kaliningrad",
	"sudan standard time":             "Africa/Khartoum",
	"libya standard time":             "Africa/Tripoli",
	"namibia standard time":           "Africa/Windhoek",
	"arabic standard time":            "Asia/Baghdad",
	"turkey standard time":            "Europe/Istanbul",
	"arab standard time":              "Asia/Riyadh",
	"belarus standard time":           "Europe/Minsk",
	"russian standard time":           "Europe/Moscow",
	"e. africa standard time":         "Africa/Nairobi",
	"volgograd standard time":         "Europe/Volgograd",
	"iran standard time":              "Asia/Tehran",
	"arabian standard time":           "Asia/Dubai",
	"astrakhan standard time":         "Europe/Astrakhan",
	"azerbaijan standard time":        "Asia/Baku",
	"russia time zone 3":              "Europe/Samara",
	"mauritius standard time":         "Indian/Mauritius",
	"saratov standard time":           "Europe/Saratov",
	"georgian standard time":          "Asia/Tbilisi",
	"caucasus standard time":          "Asia/Yerevan",
	"afghanistan standard time":       "Asia/Kabul",
	"west asia standard time":         "Asia/Tashkent",
	"ekaterinburg standard time":      "Asia/Yekaterinburg",
	"pakistan standard time":          "Asia/Karachi",
	"qyzylorda standard time":         "Asia/Qyzylorda",
	"india standard time":             "Asia/Calcutta",
	"sri lanka standard time":         "Asia/Colombo",
	"nepal standard time":             "Asia/Katmandu",
	"central asia standard time":      "Asia/Bishkek",
	"bangladesh standard time":        "Asia/Dhaka",
	"omsk standard time":              "Asia/Omsk",
	"myanmar standard time":           "Asia/Rangoon",
	"se asia standard time":           "Asia/Bangkok",
	"altai standard time":             "Asia/Barnaul",
	"w. mongolia standard time":       "Asia/Hovd",
	"north asia standard time":        "Asia/Krasnoyarsk",
	"n. central asia standard time":   "Asia/Novosibirsk",
	"tomsk standard time":             "Asia/Tomsk",
	"china standard time":             "Asia/Shanghai",
	"north asia east standard time":   "Asia/Irkutsk",
	"singapore standard time":         "Asia/Singapore",
	"w. australia standard time":      "Australia/Perth",
	"taipei standard time":            "Asia/Taipei",
	"ulaanbaatar standard time":       "Asia/Ulaanbaatar",
	"aus central w. standard time":    "Australia/Eucla",
	"transbaikal standard time":       "Asia/Chita",
	"tokyo standard time":             "Asia/Tokyo",
	"north korea standard time":       "Asia/Pyongyang",
	"korea standard time":             "Asia/Seoul",
	"yakutsk standard time":           "Asia/Yakutsk",
	"cen. australia standard time":    "Australia/Adelaide",
	"aus central standard time":       "Australia/Darwin",
	"e. australia standard time":      "Australia/Brisbane",
	"aus eastern standard time":       "Australia/Sydney",
	"west pacific standard time":      "Pacific/Port_Moresby",
	"tasmania standard time":          "Australia/Hobart",
	"vladivostok standard time":       "Asia/Vladivostok",
	"lord howe standard time":         "Australia/Lord_Howe",
	"bougainville standard time":      "Pacific/Bougainville",
	"russia time zone 10":             "Asia/Srednekolymsk",
	"magadan standard time":           "Asia/Magadan",
	"norfolk standard time":           "Pacific/Norfolk",
	"sakhalin standard time":          "Asia/Sakhalin",
	"central pacific standard time":   "Pacific/Guadalcanal",
	"russia time zone 11":             "Asia/Kamchatka",
	"new zealand standard time":       "Pacific/Auckland",
	"utc+12":                          "Etc/GMT-12",
	"fiji standard time":              "Pacific/Fiji",
	"chatham islands standard time":   "Pacific/Chatham",
	"utc+13":                          "Etc/GMT-13",
	"tonga standard time":             "Pacific/Tongatapu",
	"samoa standard time":             "Pacific/Apia",
	"line islands standard time":      "Pacific/Kiritimati",
}

// likely are the zones tried first for one known by its offsets only.
var likely = []string{"Europe/Berlin", "Europe/London", "Europe/Helsinki", "America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "America/Halifax", "Asia/Tokyo", "Asia/Shanghai", "Asia/Calcutta", "Asia/Dubai", "Australia/Sydney", "Australia/Brisbane", "Pacific/Auckland"}

func known(id string) bool {
	if id == "" || strings.EqualFold(id, "local") {
		return false
	}
	_, err := time.LoadLocation(id)
	return err == nil
}

// fixZones gives the time zones in a calendar object the names everyone
// knows them by. Outlook writes "W. Europe Standard Time" or a name made up
// for the occasion, others put a path before the name, and a time in an
// unknown zone can't be read. A zone nobody can tell is left out: the
// time then counts as the server's.
func fixZones(data *ical.Calendar) {
	if data == nil {
		return
	}
	defined := map[string]*ical.Component{}
	for _, ch := range data.Children {
		if ch.Name == ical.CompTimezone {
			if p := ch.Props.Get(ical.PropTimezoneID); p != nil {
				defined[p.Value] = ch
			}
		}
	}
	names := map[string]string{}
	name := func(id string) string {
		to, ok := names[id]
		if !ok {
			to = zoneName(id, defined[id])
			names[id] = to
		}
		return to
	}
	var fix func(comp *ical.Component)
	fix = func(comp *ical.Component) {
		for _, props := range comp.Props {
			for i := range props {
				id := props[i].Params.Get(ical.PropTimezoneID)
				if id == "" || known(id) {
					continue
				}
				if to := name(id); to != "" {
					props[i].Params.Set(ical.PropTimezoneID, to)
				} else {
					props[i].Params.Del(ical.PropTimezoneID)
				}
			}
		}
		for _, ch := range comp.Children {
			fix(ch)
		}
	}
	for _, ch := range data.Children {
		if ch.Name != ical.CompTimezone {
			fix(ch)
		}
	}
	// The definitions follow their names, each name once.
	data.Children = slices.DeleteFunc(data.Children, func(ch *ical.Component) bool {
		p := ch.Props.Get(ical.PropTimezoneID)
		if ch.Name != ical.CompTimezone || p == nil || names[p.Value] == "" {
			return false
		}
		to := names[p.Value]
		if defined[to] != nil {
			return true
		}
		defined[to] = ch
		p.Value = to
		return false
	})
}

// zoneName finds the well-known name of a zone, or "".
func zoneName(id string, def *ical.Component) string {
	id = strings.TrimSpace(strings.Trim(id, `"`))
	if known(id) {
		return id
	}
	if to := windowsZones[strings.ToLower(id)]; to != "" {
		return to
	}
	// /freeassociation.sourceforge.net/Tzfile/Europe/Berlin
	parts := strings.Split(id, "/")
	for i := 1; i < len(parts)-1; i++ {
		if to := strings.Join(parts[i:], "/"); known(to) {
			return to
		}
	}
	if def == nil {
		return ""
	}
	if p := def.Props.Get("X-LIC-LOCATION"); p != nil && known(p.Value) {
		return p.Value
	}
	return byOffsets(def)
}

// rule is when a zone's standard or summer time begins, and its offset.
type rule struct {
	since  time.Time
	month  time.Month
	offset int
	ok     bool
}

// byOffsets finds a zone with the same offsets, winter and summer, as a
// definition gives.
func byOffsets(def *ical.Component) string {
	now := time.Now()
	var std, dst rule
	for _, ch := range def.Children {
		into := &std
		if ch.Name == ical.CompTimezoneDaylight {
			into = &dst
		} else if ch.Name != ical.CompTimezoneStandard {
			continue
		}
		start, off := ch.Props.Get(ical.PropDateTimeStart), ch.Props.Get(ical.PropTimezoneOffsetTo)
		if start == nil || off == nil {
			continue
		}
		since, err := time.Parse("20060102T150405", strings.TrimSuffix(start.Value, "Z"))
		seconds, ok := offsetOf(off.Value)
		if err != nil || !ok || since.After(now) || into.ok && since.Before(into.since) {
			continue
		}
		*into = rule{since: since, month: since.Month(), offset: seconds, ok: true}
		if r, err := ch.Props.RecurrenceRule(); err == nil && r != nil {
			if len(r.Bymonth) > 0 {
				into.month = time.Month(r.Bymonth[0])
			}
			if !r.Until.IsZero() && r.Until.Before(now) {
				into.ok = into == &std // summer time was given up
			}
		} else if into == &dst && since.Before(now.AddDate(-2, 0, 0)) {
			into.ok = false
		}
	}
	if !std.ok {
		return ""
	}
	at := func(m time.Month) int {
		if !dst.ok || dst.month == std.month {
			return std.offset
		}
		summer := m >= dst.month && m < std.month
		if dst.month > std.month { // the southern half
			summer = m >= dst.month || m < std.month
		}
		if summer {
			return dst.offset
		}
		return std.offset
	}
	places := make([]string, 0, len(windowsZones))
	for _, z := range windowsZones {
		places = append(places, z)
	}
	slices.Sort(places)
	for _, z := range append(slices.Clone(likely), places...) {
		loc, err := time.LoadLocation(z)
		if err != nil {
			continue
		}
		same := true
		for _, m := range []time.Month{time.January, time.July} {
			_, off := time.Date(now.Year(), m, 15, 12, 0, 0, 0, loc).Zone()
			same = same && off == at(m)
		}
		if same {
			return z
		}
	}
	return ""
}

// offsetOf reads +0100 or -043000 as seconds.
func offsetOf(s string) (int, bool) {
	if len(s) != 5 && len(s) != 7 || s[0] != '+' && s[0] != '-' {
		return 0, false
	}
	n, err := strconv.Atoi(s[1:])
	if err != nil {
		return 0, false
	}
	if len(s) == 5 {
		n *= 100
	}
	n = n/10000*3600 + n/100%100*60 + n%100
	if s[0] == '-' {
		n = -n
	}
	return n, true
}
