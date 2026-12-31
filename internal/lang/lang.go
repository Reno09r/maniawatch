// Package lang holds the two page languages. Both texts sit next to each other in the code,
// so a phrase cannot exist in one language only.
package lang

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

type Lang bool

const (
	EN Lang = false
	RU Lang = true
)

func Parse(s string) Lang { return s == "ru" }

func (l Lang) String() string {
	if l {
		return "ru"
	}
	return "en"
}

// Text is a phrase that is stored now and shown later. As an error it goes to the log in English.
type Text struct{ EN, RU string }

func (t Text) Error() string { return t.EN }

func (l Lang) Of(t Text) string {
	if l {
		return t.RU
	}
	return t.EN
}

// T picks the format for the language. The arguments are the same for both; where the word
// order differs, use %[2]s.
func (l Lang) T(en, ru string, args ...any) string {
	if l {
		return fmt.Sprintf(ru, args...)
	}
	return fmt.Sprintf(en, args...)
}

// Err translates an error for the page; joined errors go one after another.
func (l Lang) Err(err error) string {
	switch e := err.(type) {
	case nil:
		return ""
	case Text:
		return l.Of(e)
	case interface{ Unwrap() []error }:
		var s []string
		for _, x := range e.Unwrap() {
			s = append(s, l.Err(x))
		}
		return strings.Join(s, ". ")
	}
	return err.Error()
}

// Plural picks the Russian word form: 1 мисс, 2 мисса, 5 миссов.
func Plural(n int, one, few, many string) string {
	switch {
	case n%10 == 1 && n%100 != 11:
		return one
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 12 || n%100 > 14):
		return few
	}
	return many
}

// Count is an English number with its noun: 1 miss, 2 misses.
func Count(n int, one, many string) string {
	if n != 1 {
		one = many
	}
	return fmt.Sprintf("%d %s", n, one)
}

// Count is a number with its noun in the language of the page.
func (l Lang) Count(n int, one, many, ruOne, ruFew, ruMany string) string {
	if l {
		return fmt.Sprintf("%d %s", n, Plural(n, ruOne, ruFew, ruMany))
	}
	return Count(n, one, many)
}

func (l Lang) Misses(n int) string {
	return l.Count(n, "miss", "misses", "мисс", "мисса", "миссов")
}

// Fixed is a number with exactly digits decimals; Num has at most one.
func (l Lang) Fixed(x float64, digits int) string {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return "—"
	}
	s := fmt.Sprintf("%.*f", digits, x)
	if l {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

func (l Lang) Num(x float64) string {
	return strings.TrimSuffix(l.Fixed(math.Floor(x*10+0.5)/10, 1), l.T(".0", ",0"))
}

func (l Lang) Day(t time.Time) string { return t.Local().Format(l.T("2 Jan 2006", "02.01.2006")) }
func (l Lang) Date(t time.Time) string {
	return t.Local().Format(l.T("2 Jan 2006 15:04", "02.01.2006 15:04"))
}

// Short is a day without the year, for chart axes.
func (l Lang) Short(t time.Time) string { return t.Local().Format(l.T("2 Jan", "02.01")) }

var pair = regexp.MustCompile(`(?s)\[\[(.*?)\|\|(.*?)\]\]`)

// Page keeps one language of every [[english||russian]] pair in a page template.
func (l Lang) Page(src string) string {
	if l {
		return pair.ReplaceAllString(src, "$2")
	}
	return pair.ReplaceAllString(src, "$1")
}
