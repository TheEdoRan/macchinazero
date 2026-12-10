package main

import (
	"crypto/sha256"
	"fmt"
	"html/template"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var helpers = template.FuncMap{
	"age":    age,
	"date":   func(t int64) string { return time.Unix(t, 0).UTC().Format("2 Jan 2006, 15:04 UTC") },
	"avatar": avatar,
	"icon":   icon,
	"body":   body,
	"domain": func(raw string) string {
		u, err := url.Parse(raw)
		if err != nil {
			return ""
		}
		return strings.TrimPrefix(u.Hostname(), "www.")
	},
	"preview": func(text string) string {
		if utf8.RuneCountInString(text) > 110 {
			return string([]rune(text)[:110]) + "…"
		}
		return text
	},
	"row":  func(p *page, it *item) row { return row{p, it} },
	"plus": func(a, b int) int { return a + b },
}

type row struct {
	*page
	Item *item
}

func age(now, t int64) string {
	seconds := now - t
	if seconds < 60 {
		return "just now"
	}
	if seconds < 3600 {
		return num(seconds/60) + "m ago"
	}
	if seconds < 86400 {
		return num(seconds/3600) + "h ago"
	}
	if seconds < 604800 {
		return num(seconds/86400) + "d ago"
	}
	return time.Unix(t, 0).UTC().Format("2 Jan 2006")
}

// Only fixed drawing instructions are trusted. User input selects a palette
// and bits in a mirrored bitmap, never SVG attributes or a URL.
func avatar(name string) template.HTML {
	hash := sha256.Sum256([]byte(name))
	colors := []string{"985077", "286292", "437a68", "6243a5", "ad4b39", "3d7485", "805a31", "454998"}
	var b strings.Builder
	b.WriteString(`<svg class="avatar" aria-hidden="true" viewBox="0 0 12 12" shape-rendering="crispEdges"><path fill="#`)
	b.WriteString(colors[int(hash[0])%len(colors)])
	b.WriteString(`" d="M0 0h12v12H0z"/><path fill="#fff3cd" d="`)
	for y := 0; y < 8; y++ {
		for x := 0; x < 5; x++ {
			set := hash[1+y]&(1<<x) != 0
			if y >= 2 && y <= 5 && x >= 1 {
				set = true
			}
			if y == 3 && x == 2 {
				set = false
			}
			if set {
				fmt.Fprintf(&b, "M%d %dh1v1h-1zM%d %dh1v1h-1z", x+1, y+2, 10-x, y+2)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return template.HTML(b.String())
}

var icons = map[string]string{
	"up":     "M7 2h2v2h2v2h2v2h2v2H1V8h2V6h2V4h2zM5 10h6v4H5z",
	"down":   "M5 2h6v4h4v2h-2v2h-2v2H9v2H7v-2H5v-2H3V8H1V6h4z",
	"bubble": "M1 2h14v10H8v1H6v1H4v1H3v-3H1zM3 4v6h2v2h1v-1h1v-1h6V4z",
	"save":   "M3 1h10v14h-2v-2H9v-1H7v1H5v2H3zM5 3v8h1v-1h4v1h1V3z",
	"saved":  "M3 1h10v14h-2v-2H9v-1H7v1H5v2H3z",
	"plus":   "M7 2h2v5h5v2H9v5H7V9H2V7h5z",
	"search": "M3 1h7v2h2v7h-1v1h2v2h2v2h-3v-2h-2v-2H3V9H1V3h2zM4 3v1H3v4h1v1h5V8h1V4H9V3z",
	"react":  "M5 1h6v1h2v1h1v2h1v6h-1v2h-1v1h-2v1H5v-1H3v-1H2v-2H1V5h1V3h1V2h2zM5 2v1H3v2H2v6h1v2h2v1h6v-1h2v-2h1V5h-1V3h-2V2zM5 5h2v2H5zM9 5h2v2H9zM4 9h2v1h4V9h2v1h-1v1h-1v1H6v-1H5v-1H4z",
	"mail":   "M1 3h14v11H1zM3 5v1h2v2h2v2h2V8h2V6h2V5zM3 8v4h10V8h-1v2h-2v1H6v-1H4V8z",
	"user":   "M6 1h4v1h1v5h-1v1H6V7H5V2h1zM4 9h8v1h2v5H2v-5h2z",
}

func icon(name string) template.HTML {
	return template.HTML(`<svg class="icon" aria-hidden="true" viewBox="0 0 16 16" fill="currentColor" fill-rule="evenodd"><path d="` + icons[name] + `"/></svg>`)
}

var webLink = regexp.MustCompile(`https?://[^\s<>"']+`)

// A tiny text format, with no HTML input. Escape each literal and each URL
// independently. Nothing, including a quote or code block, can inject markup.
func body(text string) template.HTML {
	var out strings.Builder
	// Bound URL validation and markup expansion across the whole body.
	// All subsequent links remain visible as escaped text.
	links := 16
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "    ") {
			out.WriteString("<code>" + template.HTMLEscapeString(line[4:]) + "</code>")
			continue
		}
		quote := strings.HasPrefix(line, ">")
		if quote {
			out.WriteString("<q>")
			line = strings.TrimSpace(line[1:])
		}
		last := 0
		for _, span := range webLink.FindAllStringIndex(line, links) {
			links--
			raw := strings.TrimRight(line[span[0]:span[1]], ".,;!)")
			if _, err := linkKey(raw); err != nil {
				continue
			}
			out.WriteString(template.HTMLEscapeString(line[last:span[0]]))
			safe := template.HTMLEscapeString(raw)
			out.WriteString(`<a rel="ugc nofollow noreferrer" href="` + safe + `">` + safe + `</a>`)
			last = span[0] + len(raw)
		}
		out.WriteString(template.HTMLEscapeString(line[last:]))
		if quote {
			out.WriteString("</q>")
		}
		out.WriteByte('\n')
	}
	return template.HTML(strings.TrimSuffix(out.String(), "\n"))
}
func (r row) Page() *page { return r.page }

// Buttons and read-only counts use the same names and accessible labels.
type reaction struct {
	Name, Label string
	Count       int
}

func (it *item) Reactions() [4]reaction {
	return [4]reaction{
		{"love", "Love", it.Love},
		{"fun", "Fun", it.Fun},
		{"insightful", "Insightful", it.Insightful},
		{"wtf", "WTF", it.WTF},
	}
}

func (it *item) ReactionCount() int {
	return it.Love + it.Fun + it.Insightful + it.WTF
}

func (it *item) SelectedReaction() reaction {
	for _, option := range it.Reactions() {
		if option.Name == it.Reaction {
			return option
		}
	}
	return reaction{}
}

func (r row) CanReact() bool {
	return !r.Item.Story() && r.User != nil && r.User.Name != r.Item.Author && r.Now-r.Item.Time < 14*86400
}
