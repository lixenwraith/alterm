package config

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Clock is the time as a format of strftime's letters writes it, the machine's own or UTC
type Clock struct {
	Format string // "" for no clock
	UTC    bool
}

// unit is what a letter's text goes by: it may change as another begins, or with the zone
type unit uint8

const (
	second unit = iota
	minute
	hour
	day
	month
	year
	zone // with that alone
	never
)

// letter is one of strftime's: what its text goes by, and that as time's own layouts have it, or
// where they do not a number, in so many digits at least
type letter struct {
	by     unit
	layout string
	number func(time.Time) int
	digits int
}

// letters are those a clock has, by themselves behind a %
var letters = map[byte]letter{
	'Y': {by: year, layout: "2006"}, 'y': {by: year, layout: "06"}, 'm': {by: month, layout: "01"}, 'b': {by: month, layout: "Jan"},
	'B': {by: month, layout: "January"}, 'd': {by: day, layout: "02"}, 'e': {by: day, layout: "_2"}, 'j': {by: day, layout: "002"},
	'a': {by: day, layout: "Mon"}, 'A': {by: day, layout: "Monday"}, 'F': {by: day, layout: "2006-01-02"},
	'H': {by: hour, layout: "15"}, 'I': {by: hour, layout: "03"}, 'p': {by: hour, layout: "PM"}, 'M': {by: minute, layout: "04"}, 'R': {by: minute, layout: "15:04"},
	'S': {by: second, layout: "05"}, 'T': {by: second, layout: "15:04:05"}, 'z': {by: zone, layout: "-0700"}, 'Z': {by: zone, layout: "MST"}, '%': {by: never, layout: "%"},
	'u': {by: day, digits: 1, number: func(t time.Time) int { return (int(t.Weekday())+6)%7 + 1 }},
	'V': {by: day, digits: 2, number: func(t time.Time) int { _, week := t.ISOWeek(); return week }},
	'G': {by: day, digits: 4, number: func(t time.Time) int { year, _ := t.ISOWeek(); return year }},
	's': {by: second, digits: 1, number: func(t time.Time) int { return int(t.Unix()) }},
}

// parseClock is what is wrong with a clock's format, nil for nothing
func parseClock(format string) error {
	if strings.ContainsFunc(format, unicode.IsControl) {
		return errors.New("it holds a control character")
	}
	for _, after, ok := strings.Cut(format, "%"); ok; _, after, ok = strings.Cut(after, "%") {
		if after == "" {
			return errors.New("a % stands at its end, where one that is text is typed twice")
		}
		if _, ok := letters[after[0]]; !ok {
			return fmt.Errorf("%q is no letter of a clock's", "%"+string([]rune(after)[:1]))
		}
		after = after[1:]
	}
	return nil
}

// in is t where c goes by it
func (c Clock) in(t time.Time) time.Time {
	if c.UTC {
		return t.UTC()
	}
	return t.Local()
}

// At is c's text at t
func (c Clock) At(t time.Time) string {
	t = c.in(t)
	text, rest, ok := strings.Cut(c.Format, "%")
	b := []byte(text)
	for ok {
		if l := letters[rest[0]]; l.number != nil {
			b = fmt.Appendf(b, "%0*d", l.digits, l.number(t))
		} else {
			b = t.AppendFormat(b, l.layout)
		}
		text, rest, ok = strings.Cut(rest[1:], "%")
		b = append(b, text...)
	}
	return string(b)
}

// Next is when c's text is first another than it is at t, and the zero Time where it never is
func (c Clock) Next(t time.Time) time.Time {
	by := never
	for _, rest, ok := strings.Cut(c.Format, "%"); ok; _, rest, ok = strings.Cut(rest[1:], "%") {
		by = min(by, letters[rest[0]].by)
	}
	text := c.At(t)
	for range 1000 { // a letter of a day's may be the same for a year of them
		if t = c.begins(by, t); t.IsZero() || c.At(t) != text {
			break
		}
	}
	return t
}

// begins is when the next of a unit after t's begins where c goes by it, or t's zone ends if
// that is sooner, and the zero Time where neither comes
func (c Clock) begins(by unit, t time.Time) (next time.Time) {
	if by == never {
		return next
	}
	t = c.in(t)
	_, offset := t.Zone()
	y, m, d := t.Date()
	date := func(y int, m time.Month, d, hour, min, sec int) {
		next = time.Date(y, m, d, hour, min, sec, 0, time.FixedZone("", offset))
	}
	switch by {
	case second:
		date(y, m, d, t.Hour(), t.Minute(), t.Second()+1)
	case minute:
		date(y, m, d, t.Hour(), t.Minute()+1, 0)
	case hour:
		date(y, m, d, t.Hour()+1, 0, 0)
	case day:
		date(y, m, d+1, 0, 0, 0)
	case month:
		date(y, m+1, 1, 0, 0, 0)
	case year:
		date(y+1, 1, 1, 0, 0, 0)
	}
	if _, ends := t.ZoneBounds(); !ends.IsZero() && (next.IsZero() || ends.Before(next)) {
		next = ends
	}
	return next
}
