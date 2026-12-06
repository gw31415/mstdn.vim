package timeline

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gw31415/mstdn.vim/internal/api"
)

// authorWidth is the width of the column of the author (with "@").
const authorWidth = 16

// LoadMoreLine is the line of a LOAD MORE.
const LoadMoreLine = "      ⋯ LOAD MORE ⋯"

// Clock is the time of the editor (the tests change it).
var Clock = time.Now

// shortTime is "15:04" today, "01/02" before.
func shortTime(t time.Time) string {
	t = t.Local()
	now := Clock().Local()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("01/02")
}

// oneLine joins the lines of text, and the spaces in a row.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func author(username string) string {
	name := "@" + username
	if n := utf8.RuneCountInString(name); n >= authorWidth {
		name = string([]rune(name)[:authorWidth-2]) + "~"
	}
	return name + strings.Repeat(" ", authorWidth-utf8.RuneCountInString(name))
}

func mediaLabel(media []api.Media) string {
	if len(media) == 0 {
		return ""
	}
	images := 0
	for _, m := range media {
		if m.Type == "image" {
			images++
		}
	}
	if images == len(media) {
		return fmt.Sprintf("[%d img]", images)
	}
	return fmt.Sprintf("[%d media]", len(media))
}

// Line is the line of an item:
//
//	18:04 @alice           ↳ Hello, world! [1 img]
//	18:05 @bob             ↻ CW: spoiler (↻ @carol)
func Line(it Item) string {
	if it.LoadMore {
		return LoadMoreLine
	}
	s := it.Status
	t := s.Target()
	var b strings.Builder
	b.WriteString(shortTime(s.CreatedAt))
	b.WriteString(" ")
	b.WriteString(author(t.Author.Username))
	if s.Reblog != nil {
		b.WriteString("↻ ")
	}
	if t.InReplyToID != "" {
		b.WriteString("↳ ")
	}
	if t.SpoilerText != "" {
		b.WriteString("CW: " + oneLine(t.SpoilerText))
	} else {
		b.WriteString(oneLine(api.Text(t.Content)))
	}
	if m := mediaLabel(t.Media); m != "" {
		b.WriteString(" " + m)
	}
	if !t.EditedAt.IsZero() {
		b.WriteString(" (edited)")
	}
	if s.Reblog != nil {
		b.WriteString(" (↻ @" + s.Author.Username + ")")
	}
	return b.String()
}

// Detail is the status in full, for its popup.
func Detail(s *api.Status) []string {
	t := s.Target()
	var lines []string
	add := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	name := t.Author.DisplayName
	if name == "" {
		name = t.Author.Username
	}
	add("%s  @%s", name, t.Author.Acct)
	when := t.CreatedAt.Local().Format("2006/01/02 15:04")
	if !t.EditedAt.IsZero() {
		when += "  (edited " + t.EditedAt.Local().Format("2006/01/02 15:04") + ")"
	}
	add("%s", when)
	if s.Reblog != nil {
		booster := s.Author.DisplayName
		if booster == "" {
			booster = s.Author.Username
		}
		add("↻ boosted by %s  @%s", booster, s.Author.Acct)
	}
	if t.InReplyToID != "" {
		add("↳ a reply")
	}
	add("")
	if t.SpoilerText != "" {
		add("CW: %s", oneLine(t.SpoilerText))
		add("")
	}
	lines = append(lines, strings.Split(api.Text(t.Content), "\n")...)
	add("")
	var marks []string
	if t.Favourited {
		marks = append(marks, "favourited")
	}
	if t.Reblogged {
		marks = append(marks, "boosted")
	}
	if t.Bookmarked {
		marks = append(marks, "bookmarked")
	}
	counts := fmt.Sprintf("↩ %d  ↻ %d  ★ %d", t.Replies, t.Reblogs, t.Favourites)
	if len(marks) > 0 {
		counts += "  (" + strings.Join(marks, ", ") + ")"
	}
	add("%s", counts)
	for i, m := range t.Media {
		desc := oneLine(m.Description)
		if desc == "" {
			desc = "(no description)"
		}
		add("[%d] %s: %s", i+1, m.Type, desc)
	}
	if t.URL != "" {
		add("%s", t.URL)
	}
	return lines
}

// Marks are the signs of a line: "fav" (favourited), "boost" (boosted by
// the user), "favboost" (both), or "".
func Marks(it Item) string {
	if it.Status == nil {
		return ""
	}
	t := it.Status.Target()
	switch {
	case t.Favourited && t.Reblogged:
		return "favboost"
	case t.Favourited:
		return "fav"
	case t.Reblogged:
		return "boost"
	}
	return ""
}
