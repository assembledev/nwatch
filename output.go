package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	bold  = "\x1b[1m"
	dim   = "\x1b[2m"
	blue  = "\x1b[34m"
	green = "\x1b[1;32m"
	red   = "\x1b[31m"
)

type style bool

func colors(out io.Writer) style {
	f, ok := out.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	info, err := f.Stat()
	return style(err == nil && info.Mode()&os.ModeCharDevice != 0)
}

func (s style) text(code, text string) string {
	if !s || code == "" || text == "" {
		return text
	}
	return code + text + "\x1b[0m"
}

func line(out io.Writer, code, text string) {
	fmt.Fprintln(out, colors(out).text(code, text))
}

func source(branch, rev, system string) string {
	if rev != "" {
		branch += fmt.Sprintf("@%.12s", rev)
	}
	return branch + " (" + system + ")"
}

func (s style) verdict(t target, r result, adding bool) string {
	prefix := s.text(bold, t.Package) + ": "
	if !r.Found {
		return prefix + "not found"
	}
	if !r.Match {
		return prefix + r.Version + "   need >=" + t.Minimum
	}
	value := s.text(green, r.Version)
	if adding {
		return prefix + strings.TrimSpace(value+" already available, no watch added")
	}
	if t.Minimum != "" {
		return prefix + value + " satisfies >=" + t.Minimum
	}
	if value == "" {
		return prefix + s.text(green, "available")
	}
	return prefix + value + " available"
}

func (t target) show(r result, adding bool) int {
	fmt.Println(colors(os.Stdout).verdict(t, r, adding))
	line(os.Stdout, dim, source(t.Branch, r.Revision, r.System))
	if !r.Match {
		return 1
	}
	return 0
}

func tag(id int) string {
	return fmt.Sprintf("#%d", id)
}

func watchLine(out io.Writer, id int, pkg, message string) {
	s := colors(out)
	fmt.Fprintf(out, "%s  %s: %s\n", s.text(blue, tag(id)), s.text(bold, pkg), message)
}

func (w watch) showAdded(out io.Writer) {
	message := "watch added"
	if w.Minimum != "" {
		message = "watching for >=" + w.Minimum
		if w.Version != "" {
			message = w.Version + "   " + message
		}
	}
	watchLine(out, w.ID, w.Package, message)
	line(out, dim, strings.Repeat(" ", len(tag(w.ID))+2)+source(w.Branch, "", w.System))
}

// Keep first-seen group order and the original watch order within each group.
func groups(watches []watch) [][]watch {
	type scope struct{ branch, system string }
	index := make(map[scope]int)
	var groups [][]watch
	for _, w := range watches {
		key := scope{w.Branch, w.System}
		i, ok := index[key]
		if !ok {
			i = len(groups)
			index[key] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], w)
	}
	return groups
}

func (w watch) wanted() string {
	if w.Minimum == "" {
		return "any"
	}
	return ">=" + w.Minimum
}

func (w watch) available() string {
	switch {
	case w.Error != "":
		return "unknown"
	case w.Version != "":
		return w.Version
	case w.Match:
		return "available"
	default:
		return "not found"
	}
}

func (l watchlist) print(out io.Writer) {
	if len(l.Watches) == 0 {
		fmt.Fprintln(out, "No watches.")
		return
	}
	s := colors(out)
	for i, group := range groups(l.Watches) {
		if i > 0 {
			fmt.Fprintln(out)
		}
		id, pkg, want, seen := 0, len("PACKAGE"), len("WANTED"), len("ON BRANCH")
		for _, w := range group {
			id = max(id, len(tag(w.ID)))
			pkg = max(pkg, len(w.Package))
			want = max(want, len(w.wanted()))
			seen = max(seen, utf8.RuneCountInString(w.available()))
		}
		indent := strings.Repeat(" ", id+2)
		line(out, dim, fmt.Sprintf("%s%-*s   %-*s   %-*s   CHECKED", indent, pkg, "PACKAGE", want, "WANTED", seen, "ON BRANCH"))
		var issues []string
		for _, w := range group {
			color := ""
			if w.Error != "" {
				color = red
				msg := fmt.Sprintf("#%d %s", w.ID, w.Error)
				if !w.LastGood.IsZero() {
					msg += " (last success: " + age(time.Since(w.LastGood)) + ")"
				}
				issues = append(issues, msg)
			} else if w.NotifyError != "" {
				msg := tag(w.ID) + " alert pending"
				if w.NotifyError != alertFailed {
					msg += ": " + w.NotifyError
				}
				issues = append(issues, msg)
			}
			label := s.text(blue, fmt.Sprintf("%-*s", id, tag(w.ID)))
			value := s.text(color, fmt.Sprintf("%-*s", seen, w.available()))
			fmt.Fprintf(out, "%s  %-*s   %-*s   %s   %s\n", label, pkg, w.Package, want, w.wanted(), value, age(time.Since(w.Checked)))
		}
		if len(issues) != 0 {
			line(out, red, indent+strings.Join(issues, ", "))
		}
		line(out, dim, indent+source(group[0].Branch, "", group[0].System))
	}
}

func (w watch) change(s style, success string) (value, note string) {
	if w.Error != "" {
		return s.text(red, w.Error), ""
	}
	value = w.available()
	if w.Match {
		if w.Previous == "" && w.Version != "" {
			value = "new " + value
		}
		if w.NotifyError == "" {
			value, note = s.text(green, value), s.text(green, success)
		} else {
			value = s.text(bold, value)
		}
	} else if w.Version != "" {
		note = "need >=" + w.Minimum
	}
	if w.Previous != "" && w.Version != "" {
		value = s.text(dim, w.Previous) + " → " + value
	}
	return value, note
}

func showChecks(out, errOut io.Writer, watches []watch, success string) (int, error) {
	code := 0
	var writeErr error
	printLine := func(dest io.Writer, text string) {
		if writeErr == nil {
			_, writeErr = fmt.Fprintln(dest, text)
		}
	}
	const longName = 24
	for i, group := range groups(watches) {
		if i > 0 {
			printLine(out, "")
		}
		id, name, width := 0, 0, 0
		rev := ""
		footer := errOut
		for _, w := range group {
			id = max(id, len(tag(w.ID)))
			if len(w.Package) <= longName {
				name = max(name, len(w.Package))
			}
			if w.Error != "" {
				continue // Revision belongs to the last good observation.
			}
			rev = w.Revision
			if w.NotifyError == "" {
				footer = out
			}
			if value, note := w.change(false, success); note != "" {
				width = max(width, utf8.RuneCountInString(value))
			}
		}
		indent := strings.Repeat(" ", id+2)
		for _, w := range group {
			dest := out
			if w.Error != "" || w.NotifyError != "" {
				dest, code = errOut, 2
			}
			s := colors(dest)
			prefix := s.text(blue, fmt.Sprintf("%-*s", id, tag(w.ID))) + "  " + s.text(bold, w.Package) + ":"
			switch {
			case len(w.Package) > longName:
				prefix += "\n" + indent
			case len(group) == 1:
				prefix += " "
			default:
				prefix += strings.Repeat(" ", name-len(w.Package)+2)
			}
			value, note := w.change(s, success)
			if note != "" {
				plain, _ := w.change(false, success)
				value += strings.Repeat(" ", width-utf8.RuneCountInString(plain)+3) + note
			}
			printLine(dest, prefix+value)
			if w.NotifyError != "" {
				printLine(dest, indent+s.text(red, w.NotifyError)+": watch kept for retry")
			}
		}
		printLine(footer, colors(footer).text(dim, indent+source(group[0].Branch, rev, group[0].System)))
	}
	if writeErr != nil {
		return 2, fmt.Errorf("writing results: %w", writeErr)
	}
	return code, nil
}
