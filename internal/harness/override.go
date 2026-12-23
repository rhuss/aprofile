package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// This file implements the harnesses.d override-merge (FR-009). A user file whose
// `name` equals a built-in's overrides only the fields it sets; every other field
// comes from the built-in. The merge follows FR-009: maps merge by key, scalars and
// lists replace, and an explicit null removes an inherited entry. Two lists merge
// by entry instead: classification (by entry) and auth_kinds (by name). A file with a new
// name adds a harness. aprofile harness show marks each effective field's origin
// (FR-010) via Definition.Source. There is no harness-name branching here
// (Principle I).

// overlayHarnessesDir reads *.yaml from dir and overlays each onto the matching
// built-in (by name) or adds it as a new harness. Invalid files and duplicate names
// are isolated in set.errors and do not stop the others (FR-012). A missing dir is a
// no-op (built-ins only).
//
// A file that targets a harness but fails to load (invalid field, duplicate name,
// or a file named <harness>.yaml that cannot even be parsed) marks that harness
// failed: its built-in is removed from the set instead of being used without the
// user's override. sync then leaves the harness's wrappers and registry entries
// unchanged and exits non-zero (FR-022); the other harnesses are unaffected.
func overlayHarnessesDir(set *Set, builtinNodes map[string]*yaml.Node, dir string) {
	failed := map[string]bool{}
	defer func() {
		for name := range failed {
			delete(set.defs, name)
		}
	}()

	files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		set.errors = append(set.errors, LoadError{File: dir, Msg: err.Error()})
		return
	}
	sort.Strings(files)

	type parsedFile struct {
		file string
		node *yaml.Node
		name string
	}
	var parsed []parsedFile
	nameFiles := map[string][]string{}

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			set.errors = append(set.errors, LoadError{File: f, Msg: err.Error()})
			continue
		}
		node, terr := topMapping(data)
		if terr != nil {
			set.errors = append(set.errors, LoadError{File: f, Msg: terr.Error()})
			failed[fileStem(f)] = true
			continue
		}
		name, ferr := nameFromMapping(node)
		if ferr != nil {
			set.errors = append(set.errors, LoadError{File: f, Field: ferr.Field, Msg: ferr.Msg})
			failed[fileStem(f)] = true
			continue
		}
		parsed = append(parsed, parsedFile{file: f, node: node, name: name})
		nameFiles[name] = append(nameFiles[name], f)
	}

	// Two user files with the same name are an error naming both files (FR-009);
	// neither is applied, and the harness is failed (not silently the built-in).
	dup := map[string]bool{}
	for name, fs := range nameFiles {
		if len(fs) > 1 {
			dup[name] = true
			failed[name] = true
			set.errors = append(set.errors, LoadError{
				File:  fs[0],
				Field: "name",
				Msg:   fmt.Sprintf("duplicate harness name %q also defined in %s", name, strings.Join(fs[1:], ", ")),
			})
		}
	}

	for _, pf := range parsed {
		if dup[pf.name] {
			continue
		}
		if bn, ok := builtinNodes[pf.name]; ok {
			overridden, ruleEntries := mergeMapping(bn, pf.node)
			data, err := yaml.Marshal(bn)
			if err != nil {
				set.errors = append(set.errors, LoadError{File: pf.file, Msg: err.Error()})
				failed[pf.name] = true
				continue
			}
			def, lerr := parseDefinition(data, pf.file)
			if lerr != nil {
				set.errors = append(set.errors, *lerr)
				failed[pf.name] = true
				continue
			}
			setMergedSource(def, pf.file, overridden, ruleEntries)
			set.defs[def.Name] = def
			continue
		}
		// A brand-new harness defined entirely by the file.
		data, err := yaml.Marshal(pf.node)
		if err != nil {
			set.errors = append(set.errors, LoadError{File: pf.file, Msg: err.Error()})
			continue
		}
		def, lerr := parseDefinition(data, pf.file)
		if lerr != nil {
			set.errors = append(set.errors, *lerr)
			continue
		}
		markSource(def, pf.file)
		set.defs[def.Name] = def
	}
}

// fileStem is a definition file's name without directory and extension. When a
// file cannot be parsed far enough to read its `name`, the stem is the best
// indication of the harness it was meant for (claude.yaml -> claude).
func fileStem(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// setMergedSource marks each effective field's origin: the overriding file for a
// field the user file set, "builtin" otherwise (FR-010). Classification rules are
// marked per entry, because that list merges by entry (FR-001a).
func setMergedSource(def *Definition, filePath string, overridden, ruleEntries []string) {
	ov := map[string]bool{}
	for _, k := range overridden {
		ov[k] = true
	}
	def.Source = map[string]string{}
	for _, f := range allFieldNames {
		if ov[f] {
			def.Source[f] = filePath
		} else {
			def.Source[f] = "builtin"
		}
	}
	fromFile := map[string]bool{}
	for _, e := range ruleEntries {
		fromFile[strings.TrimSuffix(e, "/")] = true
	}
	for i := range def.Classification {
		r := &def.Classification[i]
		key := r.Path()
		if r.CompanionOf != "" {
			key = strings.TrimSuffix(r.CompanionOf, "/")
		}
		if fromFile[key] {
			r.Origin = filePath
		} else {
			r.Origin = "builtin"
		}
	}
}

// mergeMapping merges the override mapping node into base in place and returns the
// top-level keys the override set (FR-009): a mapping value merges by key, an
// explicit null removes the inherited key, and any other value replaces. Two lists
// are exceptions: `classification` merges by entry (FR-001a), and the entries the
// override touched are returned as ruleEntries; `auth_kinds` merges by name, so an
// override can change one auth kind without copying the built-in list.
func mergeMapping(base, override *yaml.Node) (overridden, ruleEntries []string) {
	for i := 0; i+1 < len(override.Content); i += 2 {
		k := override.Content[i]
		v := override.Content[i+1]
		overridden = append(overridden, k.Value)
		if v.Tag == "!!null" {
			removeMapKey(base, k.Value)
			continue
		}
		bv := findMapValue(base, k.Value)
		switch {
		case k.Value == "classification" && bv != nil && bv.Kind == yaml.SequenceNode && v.Kind == yaml.SequenceNode:
			ruleEntries = mergeRulesByEntry(bv, v)
		case k.Value == "auth_kinds" && bv != nil && bv.Kind == yaml.SequenceNode && v.Kind == yaml.SequenceNode:
			mergeAuthKindsByName(bv, v)
		case bv != nil && bv.Kind == yaml.MappingNode && v.Kind == yaml.MappingNode:
			mergeMapping(bv, v)
		default:
			setMapKey(base, k.Value, v)
		}
	}
	return overridden, ruleEntries
}

// mergeRulesByEntry merges override classification rules into base by their
// `entry`: the same entry replaces the built-in rule, a new entry is appended, and
// `layer: null` removes the rule. It returns the entries the override set.
func mergeRulesByEntry(base, override *yaml.Node) []string {
	var touched []string
	entryOf := func(n *yaml.Node) string {
		if n.Kind != yaml.MappingNode {
			return ""
		}
		if e := findMapValue(n, "entry"); e != nil {
			return strings.TrimSuffix(e.Value, "/")
		}
		return ""
	}
	for _, rule := range override.Content {
		entry := entryOf(rule)
		if entry == "" {
			base.Content = append(base.Content, rule) // invalid; validation reports it
			continue
		}
		touched = append(touched, entry)
		remove := false
		if l := findMapValue(rule, "layer"); l != nil && l.Tag == "!!null" {
			remove = true
		}
		idx := -1
		for i, b := range base.Content {
			if entryOf(b) == entry {
				idx = i
				break
			}
		}
		switch {
		case remove && idx >= 0:
			base.Content = append(base.Content[:idx], base.Content[idx+1:]...)
		case remove:
			// nothing to remove
		case idx >= 0:
			base.Content[idx] = rule
		default:
			base.Content = append(base.Content, rule)
		}
	}
	return touched
}

// mergeAuthKindsByName merges override auth kinds into base by their `name`: an
// entry naming a built-in kind merges into it field by field (mergeMapping rules, so
// `{name: api-key, folder_key: false}` keeps the kind's vars), and any other entry
// is appended. An entry without a name is appended unchanged for validation to
// report. Entries apply in order, so a name given twice merges twice.
func mergeAuthKindsByName(base, override *yaml.Node) {
	nameOf := func(n *yaml.Node) string {
		if n.Kind != yaml.MappingNode {
			return ""
		}
		if v := findMapValue(n, "name"); v != nil && v.Kind == yaml.ScalarNode {
			return v.Value
		}
		return ""
	}
	for _, kind := range override.Content {
		name := nameOf(kind)
		var match *yaml.Node
		if name != "" {
			for _, b := range base.Content {
				if nameOf(b) == name {
					match = b
					break
				}
			}
		}
		if match != nil {
			mergeMapping(match, kind)
		} else {
			base.Content = append(base.Content, kind)
		}
	}
}

// topMapping decodes YAML bytes into the top-level mapping node.
func topMapping(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return nil, fmt.Errorf("definition is empty")
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("definition must be a YAML mapping")
	}
	return m, nil
}

// nameFromMapping extracts the required `name` scalar from a mapping node.
func nameFromMapping(node *yaml.Node) (string, *fieldError) {
	v := findMapValue(node, "name")
	if v == nil || v.Value == "" {
		return "", &fieldError{Field: "name", Msg: "is required"}
	}
	return v.Value, nil
}

// findMapValue returns the value node for key in a mapping node, or nil.
func findMapValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// setMapKey sets key to val in a mapping node, replacing or appending.
func setMapKey(m *yaml.Node, key string, val *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = val
			return
		}
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		val,
	)
}

// removeMapKey deletes key from a mapping node.
func removeMapKey(m *yaml.Node, key string) {
	out := m.Content[:0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			continue
		}
		out = append(out, m.Content[i], m.Content[i+1])
	}
	m.Content = out
}
