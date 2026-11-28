package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// A top cell with ports X and Y draws a child a-b of its own library, a cell
// inv of a cell library and a resistor of a device library, whose value is the
// top's parameter gain and its length the parameter Gm.
const mastersDrawing = `(edif test (edifVersion 2 0 0)
 (library devices
  (cell res (view symbol (interface (port p) (port n) (symbol
   (portImplementation p (connectLocation (figure pin (dot (pt 0 10)))))
   (portImplementation n (connectLocation (figure pin (dot (pt 0 -10))))))))))
 (library cells
  (cell inv (view symbol (viewType SCHEMATIC) (interface (port A) (port Y) (symbol
   (portImplementation A (connectLocation (figure pin (dot (pt -10 0)))))
   (portImplementation Y (connectLocation (figure pin (dot (pt 10 0)))))))
   (contents (instance R0 (viewRef symbol (cellRef res (libraryRef devices))))
    (net A (joined (portRef A) (portRef p (instanceRef R0))))
    (net Y (joined (portRef Y) (portRef n (instanceRef R0))))))))
 (library work
  (cell (rename a_b "a-b") (view symbol (viewType SCHEMATIC) (interface (port P) (port N) (symbol
   (portImplementation P (connectLocation (figure pin (dot (pt -10 0)))))
   (portImplementation N (connectLocation (figure pin (dot (pt 10 0)))))))
   (contents (instance R0 (viewRef symbol (cellRef res (libraryRef devices))))
    (net P (joined (portRef P) (portRef p (instanceRef R0))))
    (net N (joined (portRef N) (portRef n (instanceRef R0)))))))
  (cell top (view schematic (interface (port X) (port Y)) (contents
   (instance I0 (viewRef symbol (cellRef a_b)) (transform (origin (pt 0 100))))
   (instance I1 (viewRef symbol (cellRef inv (libraryRef cells))) (transform (origin (pt 0 200))))
   (instance R0 (viewRef symbol (cellRef res (libraryRef devices))) (transform (origin (pt 0 300)))
    (property r (string "pPar(%34%gain%34%)")) (property l (string "pPar(%34%Gm%34%)")))
   (net X (joined (portRef X) (portRef P (instanceRef I0)) (portRef A (instanceRef I1)) (portRef p (instanceRef R0))))
   (net Y (joined (portRef Y) (portRef N (instanceRef I0)) (portRef Y (instanceRef I1)) (portRef n (instanceRef R0)))))))))`

const mastersNetlist = `// Library name: cells
// Cell name: inv
// View name: schematic
subckt inv A Y
    R0 (A Y) resistor r=1
ends inv
// Library name: work
// Cell name: a-b
// View name: schematic
subckt a\-b P N
    R0 (P N) resistor r=1
ends a\-b
// Library name: work
// Cell name: top
// View name: schematic
I0 (X Y) a\-b
I1 (X Y) inv
R0 (X Y) resistor r=gain l=Gm
`

func mastersInput() convertInput {
	return convertInput{Top: "top", Dialect: "spectre", Drawing: mastersDrawing, Netlist: mastersNetlist, Orders: []orderEntry{
		{Library: "devices", Cell: "res", Ports: []string{"p", "n"}, View: "spectre"},
		{Library: "cells", Cell: "inv", Ports: []string{"A", "Y"}, View: "schematic"},
		{Library: "work", Cell: "a-b", Ports: []string{"P", "N"}, View: "schematic"},
		{Library: "work", Cell: "top", Ports: []string{"X", "Y"}, View: "schematic", Parameters: []cdfParameter{{"gain", "2"}, {"Gm", ""}, {"unused", "1"}}},
	}}
}

// reportJSON reads a report the way a caller does, through its JSON.
func reportJSON(t *testing.T, report map[string]any) map[string]any {
	t.Helper()
	var out map[string]any
	if e := json.Unmarshal([]byte(jsonText(report)), &out); e != nil {
		t.Fatal(e)
	}
	return out
}

func masterKinds(report map[string]any) map[string]string {
	out := map[string]string{}
	for _, m := range report["masters"].([]any) {
		m := m.(map[string]any)
		out[m["library"].(string)+"/"+m["cell"].(string)+"/"+m["view"].(string)] = m["kind"].(string)
	}
	return out
}

func TestReportGivesTheMasterOfEachInstance(t *testing.T) {
	files, raw := convert(mastersInput(), testResources())
	report := reportJSON(t, raw)
	if !strings.Contains(files["top.scs"], "subckt a\\-b P N") || !strings.Contains(files["top.scs"], "subckt inv A Y") {
		t.Fatal(files["top.scs"])
	}
	definitions := report["definitions"].([]any)
	byCell := map[string]map[string]any{}
	for _, d := range definitions {
		d := d.(map[string]any)
		byCell[d["cell"].(string)] = d
	}
	if len(definitions) != 3 || byCell["a-b"]["netlist_name"] != `a\-b` || byCell["a-b"]["subcircuit"] != "a-b" || byCell["top"]["netlist_name"] != "top" {
		t.Fatal(definitions)
	}
	var top []instanceMaster
	data, _ := json.Marshal(byCell["top"]["instances"])
	json.Unmarshal(data, &top)
	want := []instanceMaster{
		{Name: "I0", Library: "work", Cell: "a-b", View: "schematic", NetlistName: `a\-b`, Kind: "exported"},
		{Name: "I1", Library: "cells", Cell: "inv", View: "schematic", NetlistName: "inv", Kind: "exported"},
		{Name: "R0", Library: "devices", Cell: "res", View: "spectre", NetlistName: "resistor", Kind: "primitive"},
	}
	if !reflect.DeepEqual(top, want) {
		t.Fatalf("%+v", top)
	}
	masters := report["masters"].([]any)
	if len(masters) != 3 {
		t.Fatal(masters)
	}
	res := masters[1].(map[string]any)
	if res["cell"] != "res" || res["instances"] != 3.0 || res["kind"] != "primitive" || res["unmapped"] != true ||
		!reflect.DeepEqual(res["netlist_names"], []any{"resistor"}) {
		t.Fatal(res)
	}
	if ab := masters[2].(map[string]any); ab["cell"] != "a-b" || !reflect.DeepEqual(ab["netlist_names"], []any{`a\-b`}) || ab["unmapped"] != false {
		t.Fatal(ab)
	}
	if !reflect.DeepEqual(report["skipped_libraries"], []any{}) || report["top_netlist_name"] != "top" {
		t.Fatal(report["skipped_libraries"], report["top_netlist_name"])
	}
}

func TestMasterKindsFollowTheExportsScope(t *testing.T) {
	in := mastersInput()
	in.LibraryScope = "work"
	_, report := convert(in, testResources())
	if got := masterKinds(reportJSON(t, report)); got["cells/inv/schematic"] != "external" || got["work/a-b/schematic"] != "exported" {
		t.Fatal(got)
	}
	in = mastersInput()
	hierarchy := false
	in.Hierarchy = &hierarchy
	_, report = convert(in, testResources())
	if got := masterKinds(reportJSON(t, report)); got["cells/inv/schematic"] != "omitted" || got["work/a-b/schematic"] != "omitted" || len(got) != 3 {
		t.Fatal(got)
	}
}

func TestSkippedLibraryIsCalledAndDrawnButNotExported(t *testing.T) {
	in := mastersInput()
	in.SkipLibraries = []string{"cells"}
	files, raw := convert(in, testResources())
	text := files["top.scs"]
	if strings.Contains(text, "subckt inv") || !strings.Contains(text, "I1 (X Y) inv\n") || !strings.Contains(text, "subckt a\\-b P N") {
		t.Fatal(text)
	}
	// The instance keeps a symbol of its own, drawn from its EDIF symbol.
	if !strings.Contains(text, `#"I1" @SET-SYMBOL %symbol_`) {
		t.Fatal(text)
	}
	report := reportJSON(t, raw)
	kinds := masterKinds(report)
	if kinds["cells/inv/schematic"] != "skipped" || kinds["work/a-b/schematic"] != "exported" {
		t.Fatal(kinds)
	}
	for _, d := range report["definitions"].([]any) {
		if d.(map[string]any)["cell"] == "inv" {
			t.Fatal("a skipped cell is listed as a definition")
		}
	}
	for _, m := range report["masters"].([]any) {
		// Only the resistors of a-b and of the top: inv's own is not exported.
		if m := m.(map[string]any); m["cell"] == "res" && m["instances"] != 2.0 {
			t.Fatal(m)
		}
	}
	if !reflect.DeepEqual(report["skipped_libraries"], []any{"cells"}) {
		t.Fatal(report["skipped_libraries"])
	}
	in.SkipLibraries = []string{"work"}
	rejects(t, "also in the list of skipped libraries", func() { convert(in, testResources()) })
}

func TestSubcircuitParametersTakeTheirCDFDefaults(t *testing.T) {
	files, raw := convert(mastersInput(), testResources())
	if !strings.Contains(files["top.scs"], "subckt top X Y\nparameters gain=2 Gm\n") {
		t.Fatal(files["top.scs"])
	}
	warnings := strings.Join(raw["warnings"].([]string), "\n")
	if !strings.Contains(warnings, "Parameter Gm of work/top has no CDF default value") || strings.Contains(warnings, "gain") {
		t.Fatal(warnings)
	}
	in := mastersInput()
	in.Orders[3].Parameters = []cdfParameter{{"gain", "a b"}, {"Gm", "1u"}}
	files, raw = convert(in, testResources())
	if !strings.Contains(files["top.scs"], "parameters gain Gm=1u\n") ||
		!strings.Contains(strings.Join(raw["warnings"].([]string), "\n"), `The CDF default value "a b" of parameter gain of work/top is not one Spectre expression`) {
		t.Fatal(files["top.scs"], raw["warnings"])
	}
	// Without a CDF row the parameters stay as before, each with a warning.
	in.Orders = in.Orders[:3]
	files, raw = convert(in, testResources())
	if !strings.Contains(files["top.scs"], "parameters gain Gm\n") || len(raw["warnings"].([]string)) != 2 {
		t.Fatal(files["top.scs"], raw["warnings"])
	}
}

// The root wrapper now declares CDF defaults; it still merges with the native
// child of the same cell, which keeps its own declaration.
func TestRootWithDefaultsMergesWithItsNativeChild(t *testing.T) {
	root := libraryDefinition{Library: "work", Cell: "leaf", Name: "leaf", Root: true, Body: "subckt leaf A B\nparameters gain=2.0\nR0 (A B) resistor r=gain\nends leaf\n"}
	child := libraryDefinition{Library: "work", Cell: "leaf", Name: "leaf", Body: "subckt leaf A B\nparameters gain=2\nR0 (A B) resistor r=gain\nends leaf\n"}
	if !compatibleRootParameters(root, child) {
		t.Fatal("defaults of the same CDF, written differently, conflict")
	}
	files, _ := assembleLibrary([]libraryCapture{{Dialect: "spectre", Definitions: []libraryDefinition{root}}, {Dialect: "spectre", Definitions: []libraryDefinition{child}}}, "work", "spectre", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
	if !strings.Contains(files["leaf.scs"], "parameters gain=2\n") {
		t.Fatal(files["leaf.scs"])
	}
}

func TestSplitAndLibraryReportsListInstancesAndMasters(t *testing.T) {
	in := mastersInput()
	in.Split = true
	in.SkipLibraries = []string{"cells"}
	_, raw := convert(in, testResources())
	report := reportJSON(t, raw)
	for _, d := range report["definitions"].([]any) {
		d := d.(map[string]any)
		if d["file"] == nil || d["netlist_name"] == nil || d["instances"] == nil {
			t.Fatal(d)
		}
	}
	if masterKinds(report)["cells/inv/schematic"] != "skipped" {
		t.Fatal(report["masters"])
	}
	// A library merge takes the instances of the definitions it keeps, and of
	// a portless entry.
	part := libraryCapture{Library: "work", Cell: "top", Dialect: "spectre", Entry: "top.scs", Template: "// top\n",
		TopInstances: []instanceMaster{{Name: "R9", Library: "devices", Cell: "res", View: "spectre", NetlistName: "resistor", Kind: "primitive"}},
		Definitions: []libraryDefinition{{Library: "work", Cell: "a-b", Name: "a-b", Spelling: `a\-b`, Body: "subckt a\\-b P N\nR0 (P N) resistor r=1\nends a\\-b\n",
			Instances: []instanceMaster{{Name: "R0", Library: "devices", Cell: "res", View: "spectre", NetlistName: "resistor", Kind: "primitive"}}}},
		Unmapped: []string{"devices/res"}}
	_, merged := assembleLibrary([]libraryCapture{part}, "work", "spectre", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
	library := reportJSON(t, merged)
	masters := library["masters"].([]any)
	if len(masters) != 1 || masters[0].(map[string]any)["instances"] != 2.0 || masters[0].(map[string]any)["unmapped"] != true {
		t.Fatal(masters)
	}
	entry := library["entries"].([]any)[0].(map[string]any)
	definition := library["definitions"].([]any)[0].(map[string]any)
	if len(entry["instances"].([]any)) != 1 || definition["netlist_name"] != `a\-b` || len(definition["instances"].([]any)) != 1 {
		t.Fatal(entry, definition)
	}
}

func TestSkippedLibraryVerilogAIsNotCopied(t *testing.T) {
	dir := t.TempDir()
	own, foreign := filepath.Join(dir, "work", "amp", "veriloga", "veriloga.va"), filepath.Join(dir, "cells", "comp", "veriloga", "veriloga.va")
	for _, p := range []string{own, foreign} {
		if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
			t.Fatal(e)
		}
		writeText(p, "module m(a); electrical a; endmodule\n")
	}
	files := map[string]string{"top.scs": "ahdl_include \"" + own + "\"\nahdl_include \"" + foreign + "\"\n"}
	report, notes := bundleModelFiles(files, "", []skippedLibrary{{"cells", filepath.Join(dir, "cells")}, {"unknown", ""}})
	if len(report) != 1 || report[0]["file"] != "veriloga/amp.va" || files["veriloga/comp.va"] != "" {
		t.Fatal(report, files)
	}
	if !strings.Contains(files["top.scs"], "ahdl_include \""+foreign+"\"") || !strings.Contains(files["top.scs"], `ahdl_include "veriloga/amp.va"`) {
		t.Fatal(files["top.scs"])
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "belongs to skipped library cells") {
		t.Fatal(notes)
	}
	// A library directory reached through a link still holds its files, even
	// when a file is itself a link to a file elsewhere, as in an installation
	// whose tools directory is a link and whose veriloga.va files are links.
	link := filepath.Join(dir, "linked")
	if e := os.Symlink(filepath.Join(dir, "cells"), link); e == nil {
		if got := skippingLibrary(foreign, []skippedLibrary{{"cells", link}}); got != "cells" {
			t.Fatal("a skipped library given through a link was not recognized")
		}
		elsewhere := filepath.Join(dir, "samples", "comp.va")
		os.MkdirAll(filepath.Dir(elsewhere), 0755)
		writeText(elsewhere, "module m(a); electrical a; endmodule\n")
		linkedFile := filepath.Join(dir, "cells", "comp2", "veriloga", "veriloga.va")
		os.MkdirAll(filepath.Dir(linkedFile), 0755)
		if e := os.Symlink(elsewhere, linkedFile); e != nil {
			t.Fatal(e)
		}
		if got := skippingLibrary(filepath.Join(link, "comp2", "veriloga", "veriloga.va"), []skippedLibrary{{"cells", filepath.Join(dir, "cells")}}); got != "cells" {
			t.Fatal("a linked file of a skipped library reached through a linked directory was not recognized")
		}
	} else {
		t.Log("no symbolic links here:", e)
	}
	if got := skippedNames([]skippedLibrary{{"b", "/x"}, {"a", "/y"}, {"c", ""}}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatal(got)
	}
	if got := unknownSkippedLibraries([]skippedLibrary{{"c", ""}}); len(got) != 1 || !strings.Contains(got[0], "c is not defined by cds.lib") {
		t.Fatal(got)
	}
	rejects(t, "Invalid skipped library", func() { readSkippedLibraries(parse(`(("a"))`, true)) })
	if got := readSkippedLibraries(parse(`(("a" "/l/a") ("b" ""))`, true)); !reflect.DeepEqual(got, []skippedLibrary{{"a", "/l/a"}, {"b", ""}}) {
		t.Fatal(got)
	}
}

func TestHeadlessSkipLibrariesAddUpWithTheConfig(t *testing.T) {
	base := t.TempDir()
	config := filepath.Join(base, "config.json")
	data, _ := json.Marshal(headlessConfig{SkipLibraries: []string{"io", "cells"}})
	if err := os.WriteFile(config, data, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--lib", "work", "--cell", "top", "--out", "result", "--project", base, "--config", config}
	o, e := parseHeadlessOptions(append(args, "--skip-library", "cells", "--skip-library", "pdk"), filepath.Join(base, "bin", "rnl-virtuoso"), io.Discard)
	if e != nil || !reflect.DeepEqual([]string(o.SkipLibraries), []string{"io", "cells", "pdk"}) {
		t.Fatal(o.SkipLibraries, e)
	}
	o.Install, o.Logs = "/tool", "/tmp/log"
	if text := headlessDriver(o); !strings.Contains(text, `?skipLibraries list("io" "cells" "pdk") ?wait t)`) {
		t.Fatal(text)
	}
	for _, extra := range [][]string{{"--skip-library", "work"}, {"--skip-library", ""}, {"--skip-library", "a b"}} {
		if _, err := parseHeadlessOptions(append(args, extra...), filepath.Join(base, "bin", "rnl-virtuoso"), io.Discard); err == nil {
			t.Errorf("accepted %v", extra)
		}
	}
	if o, e := parseHeadlessOptions([]string{"--lib", "work", "--out", "out", "--no-config"}, "/tool/bin/rnl-virtuoso", io.Discard); e != nil || len(o.SkipLibraries) != 0 ||
		strings.Contains(headlessDriver(o), "?skipLibraries") {
		t.Fatal(o.SkipLibraries, e)
	}
}

// A library export gathers the warnings of its cell jobs into its own report,
// each naming the cell whose job gave it; a cell job's report keeps its own.
func TestLibraryReportGathersTheCellJobsWarnings(t *testing.T) {
	in := mastersInput()
	in.Capture = &libraryCapture{Library: "work", Cell: "top", Dialect: "spectre"}
	_, cellReport := convert(in, testResources())
	own := "Parameter Gm of work/top has no CDF default value; it is declared without one"
	if !reflect.DeepEqual(cellReport["warnings"], []string{own}) || !reflect.DeepEqual(in.Capture.Warnings, []string{own}) {
		t.Fatal(cellReport["warnings"], in.Capture.Warnings)
	}
	// The capture reaches the merge as a cell job writes it, through its JSON.
	var part libraryCapture
	if e := json.Unmarshal([]byte(jsonText(in.Capture)), &part); e != nil {
		t.Fatal(e)
	}
	quiet := onlyPart("work", "quiet", libraryCapture{})
	_, merged := assembleLibrary([]libraryCapture{quiet, part}, "work", "spectre", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
	if got := reportJSON(t, merged)["warnings"]; !reflect.DeepEqual(got, []any{"work/top: " + own}) {
		t.Fatal(got)
	}
	// A library without warnings still lists them, as an empty list.
	_, merged = assembleLibrary([]libraryCapture{quiet}, "work", "spectre", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
	if got := reportJSON(t, merged)["warnings"]; !reflect.DeepEqual(got, []any{}) {
		t.Fatal(got)
	}
	if runtime.GOOS != "linux" {
		t.Log("the library merge publishes its output only on Linux")
		return
	}
	// The merge writes them into library-report.json, after its own.
	output := filepath.Join(t.TempDir(), "export")
	work := filepath.Join(output, ".rnl", "work")
	if e := os.MkdirAll(work, 0700); e != nil {
		t.Fatal(e)
	}
	partPath := filepath.Join(work, "library-parts.json")
	writeText(partPath, jsonText(part))
	fields := []node{atom("rnl-library-merge-v5"), atom(""), atom("work"), atom(output), atom("spectre"), atom("t"), {group: true, list: []node{atom(partPath)}}, atom("t"), atom("t"), {group: true}, {group: true}, atom("subcircuit"), atom(""), parse(`(("ghost" ""))`, true)}
	runLibraryMerge(filepath.Join(work, "request.sx"), fields, testResources())
	var report map[string]any
	if e := json.Unmarshal([]byte(readText(filepath.Join(output, "library-report.json"))), &report); e != nil {
		t.Fatal(e)
	}
	if want := []any{"Skipped library ghost is not defined by cds.lib", "work/top: " + own}; !reflect.DeepEqual(report["warnings"], want) {
		t.Fatal(report["warnings"])
	}
}

// A hyphenated cell is reported under the name its instances call in the
// netlist, on the instance side as on the definition side, in a cell export
// and in a library export.
func TestHyphenatedInstanceNamesTheNetlistsCall(t *testing.T) {
	in := mastersInput()
	in.Capture = &libraryCapture{Library: "work", Cell: "top", Dialect: "spectre"}
	files, cellReport := convert(in, testResources())
	libraryFiles, libraryReport := assembleLibrary([]libraryCapture{*in.Capture}, "work", "spectre", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
	for name, c := range map[string]struct {
		report map[string]any
		files  map[string]string
	}{"cell": {cellReport, files}, "library": {libraryReport, libraryFiles}} {
		netlist := ""
		for path, text := range c.files {
			if strings.HasSuffix(path, ".scs") {
				netlist += text
			}
		}
		// The name each instance statement calls, by instance name.
		calls := map[string]string{}
		for _, line := range strings.Split(netlist, "\n") {
			if i, rest, ok := strings.Cut(line, " ("); ok && !strings.ContainsAny(i, " /") {
				if _, after, ok := strings.Cut(rest, ") "); ok {
					calls[i] = strings.Fields(after)[0]
				}
			}
		}
		report := reportJSON(t, c.report)
		found := 0
		for _, d := range report["definitions"].([]any) {
			for _, i := range d.(map[string]any)["instances"].([]any) {
				i := i.(map[string]any)
				if i["cell"] != "a-b" {
					continue
				}
				found++
				if i["netlist_name"] != `a\-b` || calls[i["name"].(string)] != i["netlist_name"] || !strings.Contains(netlist, "subckt "+i["netlist_name"].(string)+" ") {
					t.Fatalf("%s: %v calls %q", name, i, calls[i["name"].(string)])
				}
			}
		}
		for _, m := range report["masters"].([]any) {
			if m := m.(map[string]any); m["cell"] == "a-b" {
				found++
				if !reflect.DeepEqual(m["netlist_names"], []any{calls["I0"]}) {
					t.Fatalf("%s: %v", name, m)
				}
			}
		}
		if found != 2 {
			t.Fatalf("%s: %d reports of a-b in %v", name, found, report)
		}
	}
}
