package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type libraryDefinition struct {
	Library, Cell, Name, Body string
	Root                      bool
	Calls                     []string
	View                      string
	// Ports are decoded header names. SourcePorts maps them back to EDIF for merging.
	Ports       []string
	SourcePorts []string `json:",omitempty"`
	// Masters are the cells of the definition's instances.
	Masters []cellKey `json:",omitempty"`
	// Spelling is the name as the native netlist writes it; Instances are the
	// netlisted instances and the cells they draw.
	Spelling  string           `json:",omitempty"`
	Instances []instanceMaster `json:",omitempty"`
	// Native is a circuit the netlister wrote from a stop view, such as a PDK
	// device's auCdl .SUBCKT: kept as written, not drawn and not listed among
	// the definitions of the report.
	Native bool `json:",omitempty"`
}
type librarySymbol struct{ Library, Cell, Definition string }
type libraryCapture struct {
	Library, Cell, Dialect, Entry, Template string
	Definitions                             []libraryDefinition
	View                                    string
	Symbols                                 []librarySymbol
	Notes                                   []string
	ModelReferences                         []string
	ExportSelectionBox                      *bool          `json:",omitempty"`
	SymbolLibraries                         []libraryInput `json:",omitempty"`
	// Calls are the subcircuits that the top of a portless entry calls, and
	// Masters the cells of its instances.
	Calls   []string  `json:",omitempty"`
	Masters []cellKey `json:",omitempty"`
	// A symbol-only cell: the view the netlister stops at, if any, and the
	// terminal order and fixed model name of its CDF.
	StopView  string   `json:",omitempty"`
	TermOrder []string `json:",omitempty"`
	Model     string   `json:",omitempty"`
	// The instances of a portless entry, and the cells of the job drawn with
	// their EDIF symbols for want of a symbol library mapping.
	TopInstances []instanceMaster `json:",omitempty"`
	Unmapped     []string         `json:",omitempty"`
	// Warnings are those of the cell job's own report.
	Warnings []string `json:",omitempty"`
}

func publicSymbol(c *cell, scale float64, notes *[]string) librarySymbol {
	mapping := map[string]string{}
	for _, p := range c.PortOrder {
		mapping[p] = quote(c.Ports[p])
	}
	return librarySymbol{c.Library, c.Name, symbolDefinition(c, ref("$", c.Library+"/"+c.Name), mapping, scale, notes)}
}

func captureConversion(out *libraryCapture, keys []string, selected stringSet, blocks map[string]*block, source map[string]*cell, cells map[cellKey]*cell, rendered map[string]string, exported *cell, topkey string, rootSub bool, scale float64, notes *[]string, maps map[string]nameMap, instances map[string][]instanceMaster) {
	symbols := map[cellKey]*cell{}
	for _, key := range keys {
		if !selected[key] {
			continue
		}
		c, b := source[key], blocks[key]
		if key != topkey || rootSub {
			ports := []string{}
			for _, p := range b.Ports {
				ports = append(ports, c.Ports[portID(c, p, out.Dialect, maps[b.Name]["net"])])
			}
			out.Definitions = append(out.Definitions, libraryDefinition{Library: c.Library, Cell: c.Name, Name: b.Name, Body: rendered[key], Root: key == topkey, Calls: blockCalls(b, out.Dialect), SourcePorts: ports, Masters: instanceMasters(c),
				View: b.View, Ports: b.Ports, Spelling: b.Spelling, Instances: instances[key]})
		}
		symbols[cellKey{c.Library, c.Name}] = c
		for _, ins := range c.Instances {
			symbols[ins.Master] = cells[ins.Master]
		}
	}
	if b := blocks[topkey]; b != nil && !rootSub {
		out.Calls = blockCalls(b, out.Dialect)
		out.Masters = instanceMasters(source[topkey])
		out.TopInstances = instances[topkey]
	}
	if exported != nil {
		symbols[cellKey{exported.Library, exported.Name}] = exported
	}
	names := []cellKey{}
	for key, c := range symbols {
		if c != nil && c.Symbol.group {
			names = append(names, key)
		}
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i].Library == names[j].Library {
			return names[i].Cell < names[j].Cell
		}
		return names[i].Library < names[j].Library
	})
	for _, key := range names {
		out.Symbols = append(out.Symbols, publicSymbol(symbols[key], scale, notes))
	}
}

// instanceMasters are the cells that the instances of a cell draw, sorted.
func instanceMasters(c *cell) []cellKey {
	seen, out := map[cellKey]bool{}, []cellKey{}
	for _, ins := range c.Instances {
		if !seen[ins.Master] {
			seen[ins.Master] = true
			out = append(out, ins.Master)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Library+"\x00"+out[i].Cell < out[j].Library+"\x00"+out[j].Cell
	})
	return out
}

// callsEmpty tells whether a call of a block reaches the empty subcircuit of a
// symbol-only cell: the name matches and an instance of the block draws that
// very cell. A model, primitive or subcircuit of another library that has the
// same name is not shadowed by the empty one.
func callsEmpty(masters []cellKey, cell cellKey) bool {
	for _, m := range masters {
		if m.Library == cell.Library && strings.EqualFold(m.Cell, cell.Cell) {
			return true
		}
	}
	return false
}

var signatureTokens = rx(`"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|(?:\\.|[^\s"'\\])+`)

// Older library captures stored only the body and optional source port names.
func capturedPorts(body, dialect string) []string {
	for _, stmt := range statements(splitLines(body), dialect) {
		words := strings.Fields(stmt.Text)
		if len(words) < 2 {
			continue
		}
		if dialect == "spectre" && words[0] == "subckt" {
			return headerPorts(nativeNames(stmt.Text), dialect)
		}
		if dialect == "cdl" && strings.EqualFold(words[0], ".subckt") {
			return headerPorts(words, dialect)
		}
	}
	return []string{}
}

// Compare native statements, never incidental indentation/line wrapping or RNL
// annotations. Preserve whitespace inside quoted strings and escaped names.
func electricalSignature(body, dialect string, sortedPorts bool) string {
	values := []string{}
	for _, stmt := range statements(splitLines(body), dialect) {
		text := strings.TrimSpace(stmt.Text)
		if text == "" || strings.HasPrefix(text, "//") || strings.HasPrefix(text, "*") {
			continue
		}
		words := strings.Fields(text)
		if strings.EqualFold(words[0], "subckt") || strings.EqualFold(words[0], ".subckt") {
			header := nativeNames(text)
			if sortedPorts && len(header) > 2 {
				sort.Strings(header[2:])
			}
			values = append(values, strings.Join(header, " "))
		} else if strings.EqualFold(words[0], "ends") || strings.EqualFold(words[0], ".ends") {
			values = append(values, strings.ToLower(words[0]))
		} else {
			values = append(values, strings.Join(signatureTokens.FindAllString(text, -1), " "))
		}
	}
	return strings.Join(values, "\n")
}

// Older root captures lack native parameter declarations. Accept reconciliation
// only with the same cell's authoritative child definition, identical body and
// port set, and root parameters that the child declares. A root parameter
// may also be absent from the native child when no native statement uses it
// (for example pPar in a property omitted by native netlisting). Retain the child.
func compatibleRootParameters(a, b libraryDefinition) bool {
	if a.Root == b.Root {
		return false
	}
	root, child := a, b
	if !root.Root {
		root, child = child, root
	}
	strip := func(body string) (string, []string) {
		bodyLines, params := []string{}, []string{}
		for _, s := range statements(splitLines(body), "spectre") {
			if strings.HasPrefix(s.Text, "parameters ") {
				params = append(params, signatureTokens.FindAllString(strings.TrimSpace(strings.TrimPrefix(s.Text, "parameters")), -1)...)
			} else {
				bodyLines = append(bodyLines, s.Text)
			}
		}
		return strings.Join(bodyLines, "\n"), params
	}
	rbody, rp := strip(root.Body)
	cbody, cp := strip(child.Body)
	if electricalSignature(rbody, "spectre", true) != electricalSignature(cbody, "spectre", true) {
		return false
	}
	childNames := stringSet{}
	for _, p := range cp {
		name, _, _ := strings.Cut(p, "=")
		childNames[name] = true
	}
	// A root parameter carries its CDF default since 0.11.0. The child, which
	// the native netlister declared from the same CDF, is the one retained: its
	// own value counts, however either writes it.
	nativeChild := electricalSignature(child.Body, "spectre", false)
	for _, p := range rp {
		name, _, _ := strings.Cut(p, "=")
		if !childNames[name] && rx(`(^|[^a-zA-Z0-9_$])`+regexp.QuoteMeta(name)+`([^a-zA-Z0-9_$]|$)`).MatchString(nativeChild) {
			return false
		}
	}
	return true
}

func compatibleEmptyRoot(a, b libraryDefinition) bool {
	if a.Root == b.Root || len(a.SourcePorts) == 0 || len(a.SourcePorts) != len(b.SourcePorts) || !superset(set(a.SourcePorts), set(b.SourcePorts)) {
		return false
	}
	empty := func(d libraryDefinition) bool {
		for _, s := range statements(splitLines(d.Body), "spectre") {
			words := strings.Fields(s.Text)
			if len(words) == 0 || strings.HasPrefix(words[0], "//") {
				continue
			}
			if words[0] != "subckt" && words[0] != "ends" {
				return false
			}
		}
		return true
	}
	return empty(a) && empty(b)
}

// These inert markers identify native blocks inside capture templates. They are
// never output paths; physical filenames are based on source library/cell names.
func capturePath(name, extension string) string { return "netlists/" + name + "." + extension }

func blockCalls(b *block, dialect string) []string {
	calls := []string{}
	for _, words := range b.Instances {
		if dialect == "cdl" {
			if len(words) == 0 || !strings.HasPrefix(strings.ToLower(words[0]), "x") {
				continue
			}
			for i, word := range words {
				if strings.Contains(word, "=") || strings.EqualFold(word, "params:") || strings.HasPrefix(word, "$") {
					words = words[:i]
					break
				}
			}
		}
		if len(words) > 1 {
			calls = append(calls, words[len(words)-1])
		}
	}
	sort.Strings(calls)
	return unique(calls)
}

func definitionCalls(def libraryDefinition, dialect string) []string {
	if def.Calls != nil {
		return def.Calls
	}
	// Accept captures written by earlier versions. The native Spectre reader
	// expects a file-level circuit in addition to its subcircuit declarations.
	text, name := def.Body, "_rnl_dependency_probe"
	if dialect == "spectre" {
		for name == def.Name {
			name += "_"
		}
		text += "\nRNL_DEP_PROBE (0 0) resistor r=1\n"
	}
	_, blocks, _ := readNative(text, name, dialect)
	return blockCalls(blocks[normalize(def.Name, dialect)], dialect)
}

func libraryEntry(template, prefix string, paths map[string]string) string {
	replacements := map[string]string{}
	for old, destination := range paths {
		replacements[prefix+"include "+quote(old)] = destination
	}
	lines := []string{}
	for _, line := range splitLines(template) {
		if replacement, ok := replacements[strings.TrimSpace(line)]; ok {
			lines = append(lines, replacement)
		} else {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}

func withoutNativeIncludes(text, dialect string) string {
	lines := splitLines(text)
	omit := map[int]bool{}
	for _, stmt := range statements(lines, dialect) {
		words := strings.Fields(stmt.Text)
		if len(words) == 0 {
			continue
		}
		switch strings.ToLower(words[0]) {
		case "include", ".include", ".inc", "ahdl_include", "hdl_include", "dspf_include", "pspice_include", "#include":
			for i := stmt.Start; i < stmt.End; i++ {
				omit[i] = true
			}
		}
	}
	out := ""
	for i, line := range lines {
		if !omit[i] {
			out += line
		}
	}
	return out
}

func relativeNetlistPath(from, to string) string {
	path, err := filepath.Rel(filepath.Dir(filepath.FromSlash(from)), filepath.FromSlash(to))
	if err != nil {
		fail("Cannot reference %s from %s: %s", to, from, err)
	}
	return filepath.ToSlash(path)
}

func cellHeader(carrier, filename string, libraries []*symbolLibrary) string {
	text := header(carrier, libraries)
	names := []string{"eda-style.rnl"}
	for _, l := range libraries {
		names = append(names, l.File)
	}
	for _, name := range names {
		text = strings.ReplaceAll(text, quote(name), quote(relativeNetlistPath(filename, name)))
	}
	return text
}

func libraryDirectory(name string) string {
	// Directory components need the same portable characters as netlist names,
	// and must never mean the current/parent directory or a Windows-trimmed alias.
	if name == "." || name == ".." || strings.TrimRight(name, ". ") != name {
		fail("Unsafe library directory %s", name)
	}
	netlistFilename(name, "scs")
	return name
}

func assembleLibrary(parts []libraryCapture, library, dialect string, split bool, mode symbolOnlyMode, resourceDir string) (map[string]string, map[string]any) {
	carrier, extension, prefix := "*", "sp", "."
	if dialect == "spectre" {
		carrier, extension, prefix = "//", "scs", ""
	}
	definitions := map[string]libraryDefinition{}
	symbols := map[string]librarySymbol{}
	entries := map[string]string{}
	notes := []string{}
	modelReferences := []string{}
	warnings := []string{}
	unmapped := stringSet{}
	var selectionSetting *bool
	for _, part := range parts {
		if part.ExportSelectionBox != nil {
			if selectionSetting != nil && *selectionSetting != *part.ExportSelectionBox {
				fail("Mixed library selection-box settings")
			}
			selectionSetting = part.ExportSelectionBox
		}
		if part.Dialect != dialect {
			fail("Mixed library netlist formats")
		}
		for _, def := range part.Definitions {
			key := normalize(def.Name, dialect)
			if def.Root && def.View == "" {
				def.View = part.View
			}
			if old, ok := definitions[key]; ok {
				// Spectre emits no top-level subckt header: that wrapper is ours.
				// It may order its named ports differently from a native child.
				// Compare their port sets, then retain the native child's ordering
				// and body so every existing native call keeps its pin meaning.
				sortedPorts := dialect == "spectre" && old.Root != def.Root
				matching := electricalSignature(old.Body, dialect, sortedPorts) == electricalSignature(def.Body, dialect, sortedPorts)
				if !matching && dialect == "spectre" {
					matching = compatibleRootParameters(old, def) || compatibleEmptyRoot(old, def)
				}
				if old.Name != def.Name || old.Library != def.Library || old.Cell != def.Cell || !matching {
					fail("Conflicting native subcircuit %s (%s/%s and %s/%s); cannot deduplicate without changing the netlist", def.Name, old.Library, old.Cell, def.Library, def.Cell)
				}
				if dialect == "spectre" && !old.Root || dialect != "spectre" && !def.Root {
					def, old = old, def
				}
				if def.View == "" {
					def.View = old.View
				}
			}
			definitions[key] = def
		}
		for _, sym := range part.Symbols {
			key := sym.Library + "/" + sym.Cell
			if old, ok := symbols[key]; ok && old.Definition != sym.Definition {
				fail("Conflicting symbol geometry for %s", key)
			}
			symbols[key] = sym
		}
		if part.Entry != "" {
			if _, ok := entries[strings.ToLower(part.Entry)]; ok {
				fail("Conflicting library entry filename %s", part.Entry)
			}
			entries[strings.ToLower(part.Entry)] = part.Entry
		}
		notes = append(notes, part.Notes...)
		modelReferences = append(modelReferences, part.ModelReferences...)
		// A cell job's warnings name the cell whose job gave them.
		for _, warning := range part.Warnings {
			warnings = append(warnings, part.Library+"/"+part.Cell+": "+warning)
		}
		for _, cell := range part.Unmapped {
			unmapped[cell] = true
		}
	}
	// Every converted cell of a library export uses the same symbol libraries.
	var inputs []libraryInput
	converted := false
	for _, part := range parts {
		if part.Entry == "" && len(part.Definitions) == 0 {
			continue
		}
		if converted && jsonText(part.SymbolLibraries) != jsonText(inputs) {
			fail("Library cells were converted with different symbol libraries")
		}
		inputs, converted = part.SymbolLibraries, true
	}
	libraries := loadSymbolLibraries(inputs, resourceDir)
	files := map[string]string{}
	only := symbolOnlyParts(parts)
	var symbolPackage any
	if mode.Kind == "package" && len(only) > 0 {
		// The cells converted after the symbol-only cells used this package.
		text, mapping, index := generatedSymbolLibrary(mode.Package, only)
		file := mode.Package + ".rnl"
		for _, l := range libraries {
			if strings.EqualFold(l.File, file) && l.Text != text {
				fail("Symbol library %s would be written as %s, the file of the generated symbol package", l.Name, file)
			}
		}
		files[file], files[mode.Package+".virtuoso.json"] = text, mapping
		symbolPackage = map[string]any{"name": mode.Package, "version": generatedPackageVersion, "file": file, "mapping": mode.Package + ".virtuoso.json", "symbols": index}
	}
	names := []string{}
	for key := range definitions {
		names = append(names, key)
	}
	sort.Strings(names)
	paths := map[cellKey]string{}
	owners := map[string]cellKey{}
	directories := map[string]string{}
	reserved := stringSet{"eda-style.rnl": true, "library-report.json": true}
	for _, l := range libraries {
		reserved[strings.ToLower(l.File)] = true
	}
	for name := range files {
		reserved[strings.ToLower(name)] = true
	}
	// Netlist files and primary symbol-only files share collision checks.
	registerFile := func(source cellKey, extension string) string {
		filename := netlistFilename(source.Cell, extension)
		if source.Library != library {
			directory := libraryDirectory(source.Library)
			key := strings.ToLower(directory)
			if old, ok := directories[key]; ok && old != directory {
				fail("Conflicting library directory %s and %s", old, directory)
			}
			directories[key] = directory
			filename = directory + "/" + filename
		}
		key := strings.ToLower(filename)
		if old, ok := owners[key]; ok && old != source {
			fail("Conflicting cell filename %s (%s/%s and %s/%s)", filename, old.Library, old.Cell, source.Library, source.Cell)
		}
		if reserved[key] {
			fail("Reserved library output filename %s", filename)
		}
		owners[key] = source
		return filename
	}
	register := func(source cellKey) string {
		if filename, ok := paths[source]; ok {
			return filename
		}
		filename := registerFile(source, extension)
		paths[source] = filename
		return filename
	}
	// Mode subcircuit: an empty subcircuit for each symbol-only cell that no
	// view of the netlister defines, and that no definition shares the name of.
	empty, emptyCells := map[string]string{}, map[string]cellKey{}
	symbolOnlyFiles := []map[string]any{}
	if mode.Kind == "subcircuit" {
		for _, part := range only {
			source, symbol := cellKey{part.Library, part.Cell}, part.Symbols[0]
			entry := map[string]any{"library": source.Library, "cell": source.Cell, "file": nil}
			if _, ok := definitions[normalize(source.Cell, dialect)]; part.StopView != "" || ok {
				if part.StopView != "" {
					entry["defined_by_view"] = part.StopView
				} else {
					def := definitions[normalize(source.Cell, dialect)]
					entry["defined_by_subcircuit"] = def.Library + "/" + def.Cell
				}
				symbolOnlyFiles = append(symbolOnlyFiles, entry)
				continue
			}
			filename := register(source)
			files[filename] = carrier + " RNL cell " + source.Library + "/" + source.Cell + "\n" + cellHeader(carrier, filename, libraries) + emptySubcircuit(symbol, cellPorts(part, symbol), dialect, carrier)
			empty[normalize(source.Cell, dialect)] = filename
			emptyCells[normalize(source.Cell, dialect)] = source
			entry["file"], entry["subcircuit"] = filename, source.Cell
			symbolOnlyFiles = append(symbolOnlyFiles, entry)
		}
	}
	groups := map[cellKey]string{}
	dependencies := map[cellKey]stringSet{}
	roots := map[cellKey]libraryCapture{}
	index := []map[string]any{}
	instances := []instanceMaster{}
	for _, key := range names {
		def := definitions[key]
		source := cellKey{def.Library, def.Cell}
		destination := register(source)
		groups[source] += def.Body
		if dependencies[source] == nil {
			dependencies[source] = stringSet{}
		}
		for _, call := range definitionCalls(def, dialect) {
			if child, ok := definitions[normalize(call, dialect)]; ok {
				dependencies[source][register(cellKey{child.Library, child.Cell})] = true
			} else if filename, ok := empty[normalize(call, dialect)]; ok && callsEmpty(def.Masters, emptyCells[normalize(call, dialect)]) {
				dependencies[source][filename] = true
			}
		}
		if !def.Native {
			if def.Ports == nil {
				def.Ports = capturedPorts(def.Body, dialect)
				definitions[key] = def
			}
			index = append(index, map[string]any{"library": def.Library, "cell": def.Cell, "subcircuit": def.Name, "netlist_name": def.Spelling, "file": destination,
				"view": def.View, "ports": def.Ports, "instances": nonNilInstances(def.Instances)})
		}
		instances = append(instances, def.Instances...)
	}
	entryIndex := []map[string]any{}
	for _, part := range parts {
		if part.Entry == "" {
			continue
		}
		source := cellKey{part.Library, part.Cell}
		filename := register(source)
		replacements := map[string]string{}
		ported := false
		view := part.View
		ports := []string{}
		for _, def := range part.Definitions {
			replacements[capturePath(def.Name, extension)] = ""
			if def.Root {
				ported = true
				// A native child can replace the root wrapper during deduplication.
				root := definitions[normalize(def.Name, dialect)]
				ports = root.Ports
				if view == "" {
					view = root.View
				}
				replacements[capturePath(def.Name, extension)] = groups[source]
			}
		}
		text := libraryEntry(part.Template, prefix, replacements)
		if ported {
			roots[source] = part
			files[filename] = withoutNativeIncludes(text, dialect)
		} else {
			if _, ok := groups[source]; ok {
				fail("Cell %s/%s is both a portless top and a referenced subcircuit", source.Library, source.Cell)
			}
			required := stringSet{}
			for _, def := range part.Definitions {
				required[paths[cellKey{def.Library, def.Cell}]] = true
			}
			for _, call := range part.Calls {
				if _, ok := definitions[normalize(call, dialect)]; !ok && empty[normalize(call, dialect)] != "" && callsEmpty(part.Masters, emptyCells[normalize(call, dialect)]) {
					required[empty[normalize(call, dialect)]] = true
				}
			}
			// A cell file can contain multiple native context variants. Include
			// dependencies of every stored variant, even if another root supplied it.
			changed := true
			for changed {
				changed = false
				for child, filename := range paths {
					if required[filename] {
						for dependency := range dependencies[child] {
							if !required[dependency] {
								required[dependency], changed = true, true
							}
						}
					}
				}
			}
			names := []string{}
			for dependency := range required {
				names = append(names, dependency)
			}
			sort.Strings(names)
			includes := ""
			for _, dependency := range names {
				includes += prefix + "include " + quote(relativeNetlistPath(filename, dependency)) + "\n"
			}
			first, rest, _ := strings.Cut(text, "\n")
			files[filename] = first + "\n" + includes + rest
		}
		entry := map[string]any{"library": part.Library, "cell": part.Cell, "file": filename, "view": view, "ports": ports}
		if !ported {
			entry["instances"] = nonNilInstances(part.TopInstances)
			instances = append(instances, part.TopInstances...)
		}
		entryIndex = append(entryIndex, entry)
	}
	for source, body := range groups {
		filename := paths[source]
		if _, ok := roots[source]; !ok {
			files[filename] = carrier + " RNL cell " + source.Library + "/" + source.Cell + "\n" + cellHeader(carrier, filename, libraries) + withoutNativeIncludes(body, dialect)
		}
	}
	for key, directory := range directories {
		if _, ok := owners[key]; ok || reserved[key] {
			fail("Library directory %s conflicts with an output file", directory)
		}
	}
	// The netlist files use the style and the symbol libraries; a library of
	// symbol-only cells exported as a package needs neither.
	if len(owners) > 0 {
		files["eda-style.rnl"] = resource(resourceDir, "eda-style.rnl")
		for _, l := range libraries {
			files[l.File] = l.Text
		}
	}
	notes = unique(notes)
	sort.Strings(notes)
	modelReferences = unique(modelReferences)
	sort.Strings(modelReferences)
	warnings = unique(warnings)
	sort.Strings(warnings)
	return files, map[string]any{"version": version, "backend": "go", "kind": "library", "export_selection_box": selectionSetting == nil || *selectionSetting, "file_mode": "per-cell", "library": library, "format": dialect, "entries": entryIndex, "definitions": index, "symbol_libraries": libraryReport(libraries), "symbol_only_cells": mode.Kind, "symbol_only_files": symbolOnlyFiles, "symbol_package": symbolPackage, "notes": notes, "behavior_model_references": modelReferences,
		"masters": mastersOf(unmapped, instances), "unmapped_cells": sortedSet(unmapped), "warnings": warnings}
}

func runLibraryMerge(request string, fields []node, resourceDir string) map[string]any {
	// v6 adds whether the netlists keep the netlister's line with the time it
	// ran, as export job v11 has it. The cell jobs leave it out of the native
	// netlists they capture, so the merge only reports it.
	generatedOn := true
	if len(fields) == 15 && fields[0].atom == "rnl-library-merge-v6" {
		generatedOn = requestBoolean(fields[14])
		fields = fields[:14]
		fields[0] = atom("rnl-library-merge-v5")
	}
	// v5 adds the skipped libraries, as export job v10 has them.
	var skips []skippedLibrary
	if len(fields) == 14 && fields[0].atom == "rnl-library-merge-v5" {
		skips = readSkippedLibraries(fields[13])
		fields = fields[:13]
		fields[0] = atom("rnl-library-merge-v4")
	}
	// v4 adds the mode of the symbol-only cells and the name of their package;
	// v3 had a flag for symbols.rnl, which is no longer written.
	kind, name := "", ""
	if len(fields) == 13 && fields[0].atom == "rnl-library-merge-v4" {
		kind, name = fields[11].atom, fields[12].atom
		fields = fields[:11]
	} else if len(fields) == 12 && fields[0].atom == "rnl-library-merge-v3" {
		fields = fields[:11]
	} else if len(fields) != 9 && len(fields) != 10 && len(fields) != 11 || fields[0].atom == "rnl-library-merge-v4" {
		fail("Invalid library merge request")
	}
	library, output, dialect, split := fields[2].atom, fields[3].atom, fields[4].atom, fields[5].atom == "t"
	mode := parseSymbolOnlyMode(kind, name, library)
	if dialect != "spectre" && dialect != "cdl" {
		fail("Invalid library netlist format")
	}
	if !filepath.IsAbs(output) {
		fail("Library output directory must be absolute")
	}
	validateExportWorkspace(output, filepath.Dir(request))
	files, report := assembleLibrary(readParts(fields[6].list), library, dialect, split, mode, resourceDir)
	// The native includes of a library export are absolute; a relative one is
	// relative to a cell job's directory, which the merge does not know.
	addModelFiles(files, report, "", skips)
	report["skipped_libraries"], report["generated_on_line"] = skippedNames(skips), generatedOn
	report["warnings"] = append(unknownSkippedLibraries(skips), report["warnings"].([]string)...)
	report["include_external_cells"], report["include_hierarchy"] = fields[7].atom == "t", fields[8].atom == "t"
	skipped := []string{}
	if len(fields) >= 10 {
		for _, cell := range fields[9].list {
			skipped = append(skipped, cell.atom)
		}
	}
	sort.Strings(skipped)
	report["skipped_cells_without_schematic_or_symbol"] = skipped
	failed := []map[string]string{}
	if len(fields) >= 11 {
		for _, entry := range fields[10].list {
			if !entry.group || len(entry.list) != 5 {
				fail("Invalid failed library cell record")
			}
			failed = append(failed, map[string]string{"library": library, "cell": entry.at(0).atom, "view": entry.at(1).atom, "stage": entry.at(2).atom, "reason": entry.at(3).atom, "logs": entry.at(4).atom})
		}
	}
	sort.Slice(failed, func(i, j int) bool { return failed[i]["cell"] < failed[j]["cell"] })
	report["failed_cells"], report["complete"], report["successful_cells"] = failed, len(failed) == 0, len(fields[6].list)
	report["output_directory"], report["work_directory"] = output, filepath.Dir(request)
	staging, err := os.MkdirTemp(filepath.Dir(request), "stage-")
	if err != nil {
		fail("%s", err)
	}
	defer os.RemoveAll(staging)
	for name, text := range files {
		clean := filepath.Clean(filepath.FromSlash(name))
		if filepath.IsAbs(name) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || strings.Contains(name, `\`) {
			fail("Invalid library output path %s", name)
		}
		path := filepath.Join(staging, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			fail("%s", err)
		}
		writeText(path, text)
	}
	writeText(filepath.Join(staging, "library-report.json"), jsonText(report))
	if err := publishExport(staging, output, filepath.Dir(request), "library-report.json"); err != nil {
		fail("Cannot publish library: %s", err)
	}
	writeText(filepath.Join(filepath.Dir(request), "result.json"), jsonText(report))
	fmt.Println("Exported library " + output)
	return report
}

func runSymbolJob(request string, fields []node) map[string]any {
	view, schematics, symbols := "symbol", []string{"schematic"}, []string{"symbol"}
	exportSelectionBox, snapshot := true, ""
	// v4 adds what the CDF and the views say of the cell: the view that the
	// netlister stops at ("" for none), the terminal order and the model name.
	stopView, termOrder, model := "", []string{}, ""
	if len(fields) == 16 && fields[0].atom == "rnl-symbol-job-v4" {
		stopView, model = fields[13].atom, fields[15].atom
		for _, t := range fields[14].list {
			termOrder = append(termOrder, t.atom)
		}
		fields = fields[:13]
		fields[0] = atom("rnl-symbol-job-v3")
	}
	if len(fields) == 13 && fields[0].atom == "rnl-symbol-job-v3" {
		exportSelectionBox = requestBoolean(fields[12])
		if exportSelectionBox {
			snapshot = readText(filepath.Join(filepath.Dir(request), "selection-boxes.sx"))
		}
		fields = fields[:12]
		fields[0] = atom("rnl-symbol-job-v2")
	}
	if len(fields) == 12 && fields[0].atom == "rnl-symbol-job-v2" {
		view, schematics, symbols = fields[9].atom, viewList(fields[10].atom), viewList(fields[11].atom)
		fields = fields[:9]
	}
	if len(fields) != 9 {
		fail("Invalid symbol export request")
	}
	library, cellName, cds, working, cadence, dialect := fields[2].atom, fields[3].atom, fields[4].atom, fields[5].atom, fields[6].atom, fields[8].atom
	scale := decimal(fields[7].atom)
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		fail("Invalid symbol scale")
	}
	work := filepath.Dir(request)
	native := filepath.Join(work, "native")
	mkdir(native)
	writeText(filepath.Join(native, "cds.lib"), "INCLUDE "+skillString(cds)+"\n")
	template := filepath.Join(native, "symbol.il")
	writeTemplate(template, map[string]string{"runDirectory": native, "library": library, "cell": cellName, "viewName": view, "hierarchyFile": hierarchyFile(native, schematics, symbols), "outputFile": filepath.Join(native, "symbol.edif"), "netlistMode": "Hierarchical", "netlistOption": "FALSE", "forConcept": "FALSE", "scalarOption": "FALSE", "scalarWithPortsUnexpanded": "FALSE", "outputCDFData": "FALSE", "interpretInhConn": "FALSE", "replaceBundleWithArray": "TRUE", "skipDupInstNameCk": "FALSE", "externalLibList": ""})
	bins := filepath.Join(cadence, "bin")
	if !isFile(filepath.Join(bins, "edifout")) {
		bins = filepath.Join(cadence, "tools", "dfII", "bin")
	}
	runNative([]string{filepath.Join(bins, "edifout"), template}, native, filepath.Join(work, "symbol.log"), nativeEnvironment(working))
	cells, _ := readEDIF(readText(filepath.Join(native, "symbol.edif")))
	newSymbolBoxPolicy(&exportSelectionBox, snapshot, scale).apply(cells)
	c := cells[cellKey{library, cellName}]
	if c == nil || !c.Symbol.group {
		fail("Native EDIF omitted symbol %s/%s", library, cellName)
	}
	notes := []string{}
	symbol := publicSymbol(c, scale, &notes)
	part := libraryCapture{Library: library, Cell: cellName, Dialect: dialect, Symbols: []librarySymbol{symbol}, Notes: notes, ExportSelectionBox: &exportSelectionBox, StopView: stopView, TermOrder: termOrder, Model: model}
	writeText(filepath.Join(work, "library-parts.json"), jsonText(part))
	return map[string]any{"library": library, "cell": cellName, "kind": "symbol"}
}
