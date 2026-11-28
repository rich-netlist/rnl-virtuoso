package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The header of a native Spectre netlist, as the netlister writes it.
const spectreHeader = `// Generated for: spectre
// Generated on: Nov 28 11:43:41 2026
// Design library name: work
// Design cell name: top
// Design view name: schematic
simulator lang=spectre
global 0
`

// The header of a native CDL netlist, as auCdl writes it.
const cdlHeader = `************************************************************************
* auCdl Netlist:
*
* Library Name:  work
* Top Cell Name: top
* View Name:     schematic
* Netlisted on:  Nov 28 11:43:41 2026
************************************************************************

*.BIPOLAR
*.RESI = 2000
.PARAM
`

func TestGeneratedOnLineIsTheOnlyLineDropped(t *testing.T) {
	body := "// Generated on: a comment of the design\nR0 (a b) resistor r=1\n"
	got := withoutGeneratedOn(spectreHeader+body, "spectre")
	want := strings.Replace(spectreHeader, "// Generated on: Nov 28 11:43:41 2026\n", "", 1) + body
	if got != want {
		t.Fatalf("%q", got)
	}
	// A netlist without the line, or whose line is not in its opening
	// comments, is unchanged.
	for _, text := range []string{want, "simulator lang=spectre\n// Generated on: x\n", ""} {
		if withoutGeneratedOn(text, "spectre") != text {
			t.Fatal(text)
		}
	}
	got = withoutGeneratedOn(cdlHeader, "cdl")
	if got != strings.Replace(cdlHeader, "* Netlisted on:  Nov 28 11:43:41 2026\n", "", 1) {
		t.Fatalf("%q", got)
	}
}

// A cell export keeps the line unless it is asked not to; without it, only that
// line differs, and the RNL header the exporter adds after the first line stays.
func TestCellExportKeepsTheGeneratedOnLineByDefault(t *testing.T) {
	in := mastersInput()
	in.Split = true
	in.Netlist = spectreHeader + in.Netlist
	kept, _ := convert(in, testResources())
	entry := kept["top.scs"]
	if !strings.Contains(entry, "\n// Generated on: Nov 28 11:43:41 2026\n") || !strings.HasPrefix(entry, "// Generated for: spectre\n// @RNL(type=\"header\")") {
		t.Fatal(entry)
	}
	in.DropGeneratedOnLine = true
	dropped, _ := convert(in, testResources())
	if len(dropped) != len(kept) {
		t.Fatal(len(dropped), len(kept))
	}
	for name, text := range dropped {
		want := kept[name]
		if name == "top.scs" {
			want = strings.Replace(want, "// Generated on: Nov 28 11:43:41 2026\n", "", 1)
		}
		if text != want {
			t.Fatalf("%s:\n%s", name, text)
		}
	}
	if strings.Contains(dropped["top.scs"], "Generated on") || !strings.Contains(dropped["top.scs"], "// Design library name: work\n// Design cell name: top\n") {
		t.Fatal(dropped["top.scs"])
	}
}

// Export job v11 adds the setting after the skipped libraries.
func TestExportJobV11ReadsTheSetting(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "export")
	mkdir(output)
	request := filepath.Join(dir, "request.sx")
	job := func(setting string) string {
		fields := []string{`"rnl-export-job-v11"`, `""`, `"work"`, `"top"`, `"schematic"`, `""`, skillString(dir), skillString(output), "t", "t", "10", `""`, `"spectre"`, "t", `""`, "nil",
			`"schematic"`, `"symbol"`, `"symbol"`, "nil", "nil", `""`, `""`, `""`, "nil", "nil", setting}
		return "(" + strings.Join(fields, " ") + ")"
	}
	// Both values are read; the job then stops at the output it never replaces.
	for _, setting := range []string{"t", "nil"} {
		writeText(request, job(setting))
		rejects(t, "already exists", func() { runJob(request, dir) })
	}
	writeText(request, job(`"no"`))
	rejects(t, "Invalid boolean", func() { runJob(request, dir) })
}

// A library export leaves the line out of every netlist it writes: its cell
// jobs drop it from the native netlist, before the merge adds includes to an
// entry's header. The merge reports the setting; with merge v5 the line stays.
func TestLibraryMergeDropsTheGeneratedOnLine(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("atomic publication requires Linux")
	}
	for _, version := range []string{"v5", "v6"} {
		// The cell jobs of a v6 merge leave the line out of what they capture.
		in := mastersInput()
		in.Netlist = spectreHeader + in.Netlist
		in.Capture = &libraryCapture{Library: "work", Cell: "top", Dialect: "spectre"}
		in.DropGeneratedOnLine = version == "v6"
		convert(in, testResources())
		output := filepath.Join(t.TempDir(), "export")
		work := filepath.Join(output, ".rnl", "work")
		if e := os.MkdirAll(work, 0700); e != nil {
			t.Fatal(e)
		}
		partPath := filepath.Join(work, "library-parts.json")
		writeText(partPath, jsonText(in.Capture))
		fields := []node{atom("rnl-library-merge-" + version), atom(""), atom("work"), atom(output), atom("spectre"), atom("t"), {group: true, list: []node{atom(partPath)}}, atom("t"), atom("t"), {group: true}, {group: true}, atom("subcircuit"), atom(""), {group: true}}
		if version == "v6" {
			fields = append(fields, atom("nil"))
		}
		runLibraryMerge(filepath.Join(work, "request.sx"), fields, testResources())
		var report map[string]any
		if e := json.Unmarshal([]byte(readText(filepath.Join(output, "library-report.json"))), &report); e != nil {
			t.Fatal(e)
		}
		entry := readText(filepath.Join(output, "top.scs"))
		if keeps := version == "v5"; report["generated_on_line"] != keeps || strings.Contains(entry, "// Generated on:") != keeps || !strings.Contains(entry, "// Design cell name: top\n") {
			t.Fatal(version, report["generated_on_line"], entry)
		}
	}
}

func TestHeadlessGeneratedOnLineOption(t *testing.T) {
	base := t.TempDir()
	config := filepath.Join(base, "config.json")
	args := []string{"--lib", "work", "--out", "result", "--project", base, "--config", config}
	exe := filepath.Join(base, "bin", "rnl-virtuoso")
	parse := func(cfg string, extra ...string) headlessOptions {
		t.Helper()
		if e := os.WriteFile(config, []byte(cfg), 0600); e != nil {
			t.Fatal(e)
		}
		o, e := parseHeadlessOptions(append(append([]string{}, args...), extra...), exe, io.Discard)
		if e != nil {
			t.Fatal(e)
		}
		o.Install, o.Logs = "/tool", "/tmp/log"
		return o
	}
	if o := parse(`{}`); o.DropGeneratedOnLine || strings.Contains(headlessDriver(o), "generatedOnLine") {
		t.Fatal("the line is not kept by default")
	}
	if o := parse(`{"generated_on_line": false}`); !o.DropGeneratedOnLine || !strings.Contains(headlessDriver(o), " ?generatedOnLine nil ?wait t)") {
		t.Fatal(headlessDriver(o))
	}
	if o := parse(`{"generated_on_line": false}`, "--generated-on-line"); o.DropGeneratedOnLine {
		t.Fatal("the command line does not override the config")
	}
	if o := parse(`{}`, "--generated-on-line=false", "--cell", "top"); !o.DropGeneratedOnLine || !strings.Contains(headlessDriver(o), "rnlExportCell(") || !strings.Contains(headlessDriver(o), "?generatedOnLine nil") {
		t.Fatal(headlessDriver(o))
	}
}
