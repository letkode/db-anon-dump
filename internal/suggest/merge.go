package suggest

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// pendingMarker starts the block of commented-out suggestions that Merge owns and rewrites on every run.
const pendingMarker = "## --- pending: decide these (rewritten by --write; move a line above this mark to use it) ---"

// Merge adds the active entries that columns.yaml does not have yet and lists the others, commented out, in a
// final block. It only inserts lines: what is already in the file stays byte for byte. added and pending count
// both kinds.
func Merge(existing []byte, entries []Entry) (out []byte, added, pending int, err error) {
	body, block, marked := strings.Cut(string(existing), pendingMarker)
	for _, line := range strings.Split(block, "\n") {
		if l := strings.TrimSpace(line); l != "" && !strings.HasPrefix(l, "#") {
			return nil, 0, 0, fmt.Errorf("there is an active line below the pending mark, move it above the mark: %q", l)
		}
	}
	root, err := parseRoot(body)
	if err != nil {
		return nil, 0, 0, err
	}

	var later []Entry
	var order []string
	add := map[string][]Entry{}
	for _, e := range entries {
		if !e.Active {
			later = append(later, e)
			continue
		}
		if root != nil {
			if t := lookup(root, e.Table); t != nil && t.Kind == yaml.MappingNode && lookup(t, e.Column) != nil {
				continue
			}
		}
		if add[e.Table] == nil {
			order = append(order, e.Table)
		}
		add[e.Table] = append(add[e.Table], e)
		added++
	}
	if added == 0 && len(later) == 0 && !marked {
		return existing, 0, 0, nil
	}

	eol := "\n"
	if strings.Contains(string(existing), "\r\n") {
		eol = "\r\n"
	}
	text := body
	if added > 0 {
		if root != nil && shares(root) {
			return nil, 0, 0, errors.New("the file uses YAML anchors or aliases: adding a column to one table could change another, add the columns by hand")
		}
		if text, err = insert(body, eol, root, order, add); err != nil {
			return nil, 0, 0, err
		}
	}
	if text = strings.TrimRight(text, "\r\n"); text != "" {
		text += eol
	}

	if len(later) > 0 {
		sort.SliceStable(later, func(i, j int) bool { return later[i].Table < later[j].Table })
		lines := []string{pendingMarker}
		cur := ""
		for _, e := range later {
			if e.Table != cur {
				cur = e.Table
				lines = append(lines, "# "+yamlKey(e.Table)+":")
			}
			lines = append(lines, fmt.Sprintf("#   %s: %q   ## %s", yamlKey(e.Column), e.Pattern, e.Note))
		}
		if text != "" {
			text += eol
		}
		text += strings.Join(lines, eol) + eol
	}
	if err := preserved(body, text); err != nil {
		return nil, 0, 0, err
	}
	return []byte(text), added, len(later), nil
}

// parseRoot returns the mapping of tables, or nil for a file without content.
func parseRoot(body string) (*yaml.Node, error) {
	dec := yaml.NewDecoder(strings.NewReader(body))
	var doc, next yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, err
	}
	if err := dec.Decode(&next); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file has more than one YAML document")
	}
	if len(doc.Content) == 0 || doc.Content[0].Tag == "!!null" {
		return nil, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("the file is not a mapping of tables")
	}
	return root, nil
}

func shares(n *yaml.Node) bool {
	if n.Anchor != "" || n.Kind == yaml.AliasNode {
		return true
	}
	for _, c := range n.Content {
		if shares(c) {
			return true
		}
	}
	return false
}

// insert writes the new columns into the text: at the end of their table, or in a new table at the end.
func insert(body, eol string, root *yaml.Node, order []string, add map[string][]Entry) (string, error) {
	lines := strings.Split(strings.TrimRight(body, "\r\n"), "\n")
	cr := strings.TrimSuffix(eol, "\n")
	column := func(indent int, e Entry) string {
		return fmt.Sprintf("%s%s: %q%s", strings.Repeat(" ", indent), yamlKey(e.Column), e.Pattern, cr)
	}
	// dropBraces removes an empty "{}" so that block entries can follow; a comment on the line stays
	dropBraces := func(n *yaml.Node) {
		l := lines[n.Line-1]
		if i := strings.Index(l, "{}"); i >= 0 {
			lines[n.Line-1] = strings.TrimRight(l[:i], " ") + l[i+2:]
		}
	}
	rootIndent := 0
	if root != nil && len(root.Content) > 0 {
		if root.Style&yaml.FlowStyle != 0 {
			return "", errors.New("the file is written as one {...} mapping: rewrite it as one table per line block")
		}
		rootIndent = root.Content[0].Column - 1
	} else if root != nil {
		dropBraces(root)
	}

	after := map[int][]string{} // index of a line -> lines to put after it
	var tail []string
	for _, table := range order {
		var key, val *yaml.Node
		if root != nil {
			for i := 0; i+1 < len(root.Content); i += 2 {
				if root.Content[i].Value == table {
					key, val = root.Content[i], root.Content[i+1]
				}
			}
		}
		if key == nil {
			tail = append(tail, strings.Repeat(" ", rootIndent)+yamlKey(table)+":"+cr)
			for _, e := range add[table] {
				tail = append(tail, column(rootIndent+2, e))
			}
			continue
		}
		at, indent := key.Line-1, rootIndent+2
		switch {
		case val.Kind == yaml.MappingNode && len(val.Content) > 0 && val.Style&yaml.FlowStyle == 0:
			indent = val.Content[0].Column - 1
			for i := key.Line; i < len(lines); i++ {
				l := strings.TrimRight(lines[i], "\r")
				if strings.TrimSpace(l) == "" || strings.HasPrefix(l, "#") {
					continue
				}
				if len(l)-len(strings.TrimLeft(l, " ")) <= rootIndent {
					break
				}
				at = i
			}
		case val.Kind == yaml.MappingNode && len(val.Content) == 0 && val.Line == key.Line:
			dropBraces(val)
		case val.Tag == "!!null" && val.Value == "":
		default:
			return "", fmt.Errorf("%s: write its columns one per line (or remove its value) so that --write can add to it", table)
		}
		for _, e := range add[table] {
			after[at] = append(after[at], column(indent, e))
		}
	}

	var out []string
	for i, l := range lines {
		if len(after[i]) > 0 && cr != "" && !strings.HasSuffix(l, cr) {
			l += cr
		}
		out = append(append(out, l), after[i]...)
	}
	if len(tail) > 0 && cr != "" && len(out) > 0 && !strings.HasSuffix(out[len(out)-1], cr) {
		out[len(out)-1] += cr
	}
	out = append(out, tail...)
	return strings.TrimLeft(strings.Join(out, "\n"), "\r\n") + "\n", nil
}

// preserved is the last line of defence: every rule of the old text must still be there, unchanged.
func preserved(old, new string) error {
	var a, b map[string]map[string]any
	if err := yaml.Unmarshal([]byte(old), &a); err != nil {
		return err
	}
	if err := yaml.Unmarshal([]byte(new), &b); err != nil {
		return fmt.Errorf("cannot add to this file without breaking it, add the columns by hand: %w", err)
	}
	for t, cols := range a {
		for c, v := range cols {
			if !reflect.DeepEqual(b[t][c], v) {
				return fmt.Errorf("cannot add to this file without changing %s.%s, add the columns by hand", t, c)
			}
		}
	}
	return nil
}

// lookup returns the value of key in a YAML mapping, or nil.
func lookup(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}
