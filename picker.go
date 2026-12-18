package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
)

func isTerminal(file *os.File) bool {
	return term.IsTerminal(file.Fd())
}

type picker struct {
	shots                  []screenshot
	dest                   destination
	checked                map[int]bool
	cursor, offset, height int
	now                    time.Time
	result                 []screenshot
	done                   bool
}

func (m picker) Init() tea.Cmd { return nil }

func (m picker) pageSize() int {
	return min(10, max(1, m.height-7))
}

func (m *picker) adjustScroll() {
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+m.pageSize() {
		m.offset = m.cursor - m.pageSize() + 1
	}
	m.offset = min(m.offset, max(0, len(m.shots)-m.pageSize()))
}

func (m picker) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "esc", "ctrl+c", "q":
			m.done = true
			return m, tea.Quit
		case "up", "k":
			m.cursor = max(0, m.cursor-1)
		case "down", "j":
			m.cursor = min(len(m.shots)-1, m.cursor+1)
		case "pgup":
			m.cursor = max(0, m.cursor-m.pageSize())
		case "pgdown":
			m.cursor = min(len(m.shots)-1, m.cursor+m.pageSize())
		case "home":
			m.cursor = 0
		case "end":
			m.cursor = len(m.shots) - 1
		case " ":
			if m.dest.directory {
				if m.checked[m.cursor] {
					delete(m.checked, m.cursor)
				} else {
					m.checked[m.cursor] = true
				}
			}
		case "enter":
			if len(m.checked) == 0 {
				m.result = []screenshot{m.shots[m.cursor]}
			} else {
				for i, shot := range m.shots {
					if m.checked[i] {
						m.result = append(m.result, shot)
					}
				}
			}
			m.done = true
			return m, tea.Quit
		}
	}
	m.adjustScroll()
	return m, nil
}

// OSC 8 hyperlinks make paths (including those containing spaces) Cmd-clickable
// in terminals such as iTerm2, without needing to display the whole path.
func absolutePath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return path
}

func hyperlink(path, label string) string {
	uri := (&url.URL{Scheme: "file", Path: path}).String()
	return "\x1b]8;;" + uri + "\x1b\\" + label + "\x1b]8;;\x1b\\"
}

func fileLink(path string, terminal bool) string {
	path = absolutePath(path)
	if terminal {
		return hyperlink(path, path)
	}
	return path
}

func (m picker) View() string {
	if m.done {
		return ""
	}
	var b strings.Builder
	if m.dest.directory {
		b.WriteString("Select the screenshot(s)\n\n")
	} else {
		b.WriteString("Select the screenshot\n\n")
	}
	end := min(len(m.shots), m.offset+m.pageSize())
	for i := m.offset; i < end; i++ {
		cursor := "  "
		if i == m.cursor {
			cursor = "> "
		}
		checkbox := ""
		if m.dest.directory {
			checkbox = "[ ] "
			if m.checked[i] {
				checkbox = "[x] "
			}
		}
		label := dateLabel(m.shots[i].taken, m.now)
		fmt.Fprintf(&b, "%s%s%s\n", cursor, checkbox, hyperlink(absolutePath(m.shots[i].path), label))
	}
	if len(m.shots) > m.pageSize() {
		fmt.Fprintf(&b, "\n%d–%d of %d\n", m.offset+1, end, len(m.shots))
	}
	b.WriteString("\n")
	if m.dest.directory {
		fmt.Fprintf(&b, "<Space> Select  <Enter> Move files to %s", m.dest.display)
	} else {
		fmt.Fprintf(&b, "<Enter> Move to %s", m.dest.display)
	}
	b.WriteString("\n↑/↓ Navigate  <Esc> Cancel\n")
	return b.String()
}

func selectScreenshots(shots []screenshot, d destination) ([]screenshot, error) {
	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		return nil, errors.New("interactive selection requires a terminal (use 'latest' instead)")
	}
	m := picker{shots: shots, dest: d, checked: make(map[int]bool), height: 24, now: time.Now()}
	final, err := tea.NewProgram(m).Run()
	if err != nil {
		return nil, err
	}
	return final.(picker).result, nil
}
