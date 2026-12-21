package suggest

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// pendingMarker starts the block of commented-out suggestions that Merge owns and rewrites on every run.
const pendingMarker = "## --- pending: decide these (rewritten by --write; move a line above this mark to use it) ---"

// Merge adds the active entries that columns.yaml does not have yet and lists the others, commented out, in a
// final block. Existing entries and their comments are kept. added and pending count both kinds.
func Merge(existing []byte, entries []Entry) (out []byte, added, pending int, err error) {
	body, block, _ := strings.Cut(string(existing), pendingMarker)
	for _, line := range strings.Split(block, "\n") {
		if l := strings.TrimSpace(line); l != "" && !strings.HasPrefix(l, "#") {
			return nil, 0, 0, fmt.Errorf("there is an active line below the pending mark, move it above the mark: %q", l)
		}
	}

	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return nil, 0, 0, err
	}
	var root *yaml.Node
	if len(doc.Content) > 0 {
		root = doc.Content[0]
		if root.Kind != yaml.MappingNode {
			return nil, 0, 0, errors.New("the file is not a mapping of tables")
		}
	}
	// an empty file or "{}" has no structure to edit: keep its comment lines and write after them
	prefix := ""
	if root == nil || len(root.Content) == 0 {
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "#") {
				prefix += line + "\n"
			}
		}
		root = &yaml.Node{Kind: yaml.MappingNode}
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}
	}

	var later []Entry
	for _, e := range entries {
		if !e.Active {
			later = append(later, e)
			continue
		}
		table := lookup(root, e.Table)
		if table == nil {
			table = &yaml.Node{Kind: yaml.MappingNode}
			root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: e.Table, Tag: "!!str"}, table)
			if e.Table == "*" {
				root.Content[len(root.Content)-2].Style = yaml.DoubleQuotedStyle
			}
		}
		if table.Kind != yaml.MappingNode {
			return nil, 0, 0, fmt.Errorf("%s is not a mapping of columns", e.Table)
		}
		if lookup(table, e.Column) != nil {
			continue
		}
		table.Style = 0
		table.Content = append(table.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Value: e.Column, Tag: "!!str"},
			&yaml.Node{Kind: yaml.ScalarNode, Value: e.Pattern, Tag: "!!str", Style: yaml.DoubleQuotedStyle})
		added++
	}

	// nothing to add: leave the text above the mark byte for byte
	text := body
	if added > 0 {
		var buf bytes.Buffer
		if len(root.Content) > 0 {
			enc := yaml.NewEncoder(&buf)
			enc.SetIndent(2)
			if err := enc.Encode(&doc); err != nil {
				return nil, 0, 0, err
			}
		}
		text = prefix + buf.String()
	} else if prefix != "" || strings.TrimSpace(body) == "{}" {
		text = prefix
	}
	if text = strings.TrimRight(text, "\n"); text != "" {
		text += "\n"
	}

	if len(later) > 0 {
		sort.SliceStable(later, func(i, j int) bool { return later[i].Table < later[j].Table })
		var sb strings.Builder
		if text != "" {
			sb.WriteString("\n")
		}
		sb.WriteString(pendingMarker + "\n")
		cur := ""
		for _, e := range later {
			if e.Table != cur {
				cur = e.Table
				fmt.Fprintf(&sb, "# %s:\n", yamlKey(e.Table))
			}
			fmt.Fprintf(&sb, "#   %s: %q   ## %s\n", yamlKey(e.Column), e.Pattern, e.Note)
		}
		text += sb.String()
	}
	return []byte(text), added, len(later), nil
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
