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
	if system != "" {
		branch += " (" + system + ")"
	}
	return branch
}

func (s style) verdict(t target, r result, adding bool) string {
	prefix := s.text(bold, t.name()) + ": "
	if t.isChange() {
		if !r.Match {
			if r.PRState != "" {
				return prefix + r.PRState
			}
			return prefix + "not on branch"
		}
		if adding {
			return prefix + "already on branch, no watch added"
		}
		return prefix + s.text(green, "on branch")
	}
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
	if r.Title != "" {
		fmt.Println(r.Title)
	}
	line(os.Stdout, dim, source(t.Branch, r.Revision, r.System))
	if !r.Match {
		return 1
	}
	return 0
}

func tag(id int) string {
	return fmt.Sprintf("#%d", id)
}

func (w watch) showLine(out io.Writer, message string) {
	s := colors(out)
	fmt.Fprintf(out, "%s  %s: %s\n", s.text(blue, tag(w.ID)), s.text(bold, w.name()), message)
	if w.Title != "" {
		fmt.Fprintf(out, "%*s%s\n", len(tag(w.ID))+2, "", w.Title)
	}
}

func (w watch) showAdded(out io.Writer) {
	message := "watch added"
	if w.PRState != "" {
		message = w.PRState + ", watch added"
	}
	if w.Minimum != "" {
		message = "watching for >=" + w.Minimum
		if w.Version != "" {
			message = w.Version + "   " + message
		}
	}
	w.showLine(out, message)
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
	case w.isChange() && w.Match:
		return "on branch"
	case w.PRState != "":
		return w.PRState
	case w.isChange():
		return "not on branch"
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
		header, status, title := "PACKAGE", "ON BRANCH", ""
		if group[0].isChange() {
			header, status, title = "CHANGE", "STATUS", "TITLE"
		}
		id, pkg, want, seen := 0, len(header), len("WANTED"), len(status)
		now, checked := time.Now(), len("CHECKED")
		for _, w := range group {
			id = max(id, len(tag(w.ID)))
			pkg = max(pkg, len(w.name()))
			want = max(want, len(w.wanted()))
			seen = max(seen, utf8.RuneCountInString(w.available()))
			checked = max(checked, len(age(now.Sub(w.Checked))))
		}
		indent := strings.Repeat(" ", id+2)
		columns := func(name, wanted string) string {
			text := fmt.Sprintf("%-*s   ", pkg, name)
			if !group[0].isChange() {
				text += fmt.Sprintf("%-*s   ", want, wanted)
			}
			return text
		}
		lastColumns := func(when, title string) string {
			if title == "" {
				return when
			}
			return fmt.Sprintf("%-*s   %s", checked, when, title)
		}
		line(out, dim, fmt.Sprintf("%s%s%-*s   %s", indent, columns(header, "WANTED"), seen, status, lastColumns("CHECKED", title)))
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
			fmt.Fprintf(out, "%s  %s%s   %s\n", label, columns(w.name(), w.wanted()), value, lastColumns(age(now.Sub(w.Checked)), w.Title))
		}
		if len(issues) != 0 {
			line(out, red, indent+strings.Join(issues, ", "))
		}
		line(out, dim, indent+source(group[0].Branch, "", group[0].System))
	}
}

type checkOutput struct {
	style
	out io.Writer
	err error
}

func (o *checkOutput) line(text string) {
	if o.err == nil {
		_, o.err = fmt.Fprintln(o.out, text)
	}
}

type checkRow struct {
	dst         *checkOutput
	value, note string
	width       int
}

func (w watch) change(dst *checkOutput, success string) checkRow {
	if w.Error != "" {
		return checkRow{dst: dst, value: dst.text(red, w.Error)}
	}
	value := w.available()
	var color, note string
	if w.Match {
		if w.Previous == "" && w.Version != "" {
			value = "new " + value
		}
		if w.NotifyError == "" {
			color, note = green, success
		} else {
			color = bold
		}
	} else if w.Version != "" {
		note = "need >=" + w.Minimum
	}
	width := utf8.RuneCountInString(value)
	value = dst.text(color, value)
	if w.Previous != "" && w.Version != "" {
		width += utf8.RuneCountInString(w.Previous) + 3
		value = dst.text(dim, w.Previous) + " → " + value
	}
	return checkRow{dst, value, dst.text(color, note), width}
}

func showChecks(out, errOut io.Writer, watches []watch, success string) error {
	report := &checkOutput{style: colors(out), out: out}
	issues := &checkOutput{style: colors(errOut), out: errOut}
	const longName = 24
	for i, group := range groups(watches) {
		id, nameWidth, width := 0, 0, 0
		rev := ""
		footer := issues
		rows := make([]checkRow, len(group))
		for i, w := range group {
			id = max(id, len(tag(w.ID)))
			if n := len(w.name()); n <= longName {
				nameWidth = max(nameWidth, n)
			}
			if w.Error == "" {
				rev = w.Revision
			}
			dst := issues
			if !w.hasError() {
				dst, footer = report, report
			}
			rows[i] = w.change(dst, success)
			if rows[i].note != "" || w.Title != "" {
				width = max(width, rows[i].width)
			}
		}
		if i > 0 {
			footer.line("")
		}
		indent := strings.Repeat(" ", id+2)
		for i, w := range group {
			row := rows[i]
			name := w.name()
			prefix := row.dst.text(blue, fmt.Sprintf("%-*s", id, tag(w.ID))) + "  " + row.dst.text(bold, name) + ":"
			switch {
			case len(name) > longName:
				prefix += "\n" + indent
			case len(group) == 1:
				prefix += " "
			default:
				prefix += strings.Repeat(" ", nameWidth-len(name)+2)
			}
			if w.Title != "" {
				row.note = strings.TrimSpace(row.note + "   " + w.Title)
			}
			if row.note != "" {
				gap := 3
				if w.Error == "" {
					gap += width - row.width
				}
				row.value += strings.Repeat(" ", gap) + row.note
			}
			row.dst.line(prefix + row.value)
			if w.NotifyError != "" {
				issues.line(indent + issues.text(red, w.NotifyError) + ": watch kept for retry")
			}
		}
		footer.line(footer.text(dim, indent+source(group[0].Branch, rev, group[0].System)))
	}
	if report.err != nil {
		return fmt.Errorf("writing results: %w", report.err)
	}
	return nil
}
