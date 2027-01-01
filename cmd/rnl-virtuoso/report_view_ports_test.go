package main

import (
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
)

func checkReportInterface(t *testing.T, rows any, library, cell, view string, ports ...string) {
	t.Helper()
	want := []any{}
	for _, p := range ports {
		want = append(want, p)
	}
	for _, item := range rows.([]any) {
		row := item.(map[string]any)
		if row["library"] == library && row["cell"] == cell {
			if row["view"] != view || !reflect.DeepEqual(row["ports"], want) {
				t.Fatalf("%s/%s: want view %q ports %#v, got %#v", library, cell, view, want, row)
			}
			return
		}
	}
	t.Fatalf("missing %s/%s in %v", library, cell, rows)
}

func TestReportSelectedViewsAndHeaderNames(t *testing.T) {
	args := []string{"--lib", "work", "--cell", "top", "--out", "result", "--no-config", "--project", t.TempDir(),
		"--schematic-views", "schematic_ideal schematic_alt schematic"}
	options, err := parseHeadlessOptions(args, "/tool/bin/rnl-virtuoso", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(headlessDriver(options), `?schematicViews "schematic_ideal schematic_alt schematic"`) {
		t.Fatal(headlessDriver(options))
	}
	for _, split := range []bool{false, true} {
		in := mastersInput()
		in.Split = split
		in.RootView = "schematic_ideal"
		in.Orders[3].Ports = []string{"Y", "X"}
		in.Orders[1].View = "schematic_alt"
		in.Orders = append(in.Orders, orderEntry{Library: "other", Cell: "inv", View: "unused"})
		in.NameMaps = map[string]nameMap{"top": {"net": {"X": "a-b"}}}
		in.Netlist = strings.ReplaceAll(in.Netlist, "(X Y)", "(a\\-b Y)")
		files, raw := convert(in, testResources())
		if !strings.Contains(files["top.scs"], "subckt top Y a\\-b\n") {
			t.Fatal(files["top.scs"])
		}
		defs := reportJSON(t, raw)["definitions"]
		checkReportInterface(t, defs, "work", "top", "schematic_ideal", "Y", "a-b")
		checkReportInterface(t, defs, "cells", "inv", "schematic_alt", "A", "Y")
		checkReportInterface(t, defs, "work", "a-b", "schematic", "P", "N")
	}
}

func TestReportLegacyOrdersAndSkippedLibrary(t *testing.T) {
	in := mastersInput()
	in.Orders = loadOrders("((work top (X Y)) (work a-b (P N)) (devices res (p n)) (cells inv (A Y)))")
	in.RootView = "custom"
	in.SkipLibraries = []string{"cells"}
	in.Capture = &libraryCapture{Library: "work", Cell: "top", Dialect: "spectre"}
	convert(in, testResources())
	_, raw := assembleLibrary([]libraryCapture{*in.Capture}, "work", "spectre", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
	report := reportJSON(t, raw)
	defs := report["definitions"].([]any)
	if len(defs) != 2 {
		t.Fatal(defs)
	}
	checkReportInterface(t, defs, "work", "a-b", "", "P", "N")
	checkReportInterface(t, defs, "work", "top", "custom", "X", "Y")
	checkReportInterface(t, report["entries"], "work", "top", "custom", "X", "Y")
}

func TestSharedExternalVariantsKeepTheirOwnPorts(t *testing.T) {
	shared := libraryDefinition{Library: "cells", Cell: "inv", View: "ideal", Name: "inv",
		Body: "subckt inv A Y\nends inv\n", Ports: []string{"A", "Y"}}
	variant := shared
	variant.Name = "inv_2"
	variant.Ports = []string{"Y", "A"}
	variant.Body = "subckt inv_2 Y A\nends inv_2\n"
	parts := []libraryCapture{
		{Dialect: "spectre", Definitions: []libraryDefinition{shared}},
		{Dialect: "spectre", Definitions: []libraryDefinition{shared, variant}},
	}
	_, raw := assembleLibrary(parts, "work", "spectre", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
	defs := reportJSON(t, raw)["definitions"].([]any)
	if len(defs) != 2 {
		t.Fatal(defs)
	}
	want := map[string][]string{"inv": shared.Ports, "inv_2": variant.Ports}
	for _, d := range defs {
		name := d.(map[string]any)["subcircuit"].(string)
		checkReportInterface(t, []any{d}, "cells", "inv", "ideal", want[name]...)
		delete(want, name)
	}
}

func TestLibraryEntryUsesRetainedNativeOrder(t *testing.T) {
	root := libraryDefinition{Library: "work", Cell: "leaf", View: "ideal", Name: "leaf", Root: true,
		Body: "subckt leaf A B\nends leaf\n", Ports: []string{"A", "B"}}
	child := root
	child.Root = false
	child.View = ""
	child.Body = "subckt leaf B A\nends leaf\n"
	child.Ports = []string{"B", "A"}
	parts := []libraryCapture{
		{Library: "work", Cell: "leaf", View: "ideal", Dialect: "spectre", Entry: "leaf.scs",
			Template: "// leaf\ninclude \"netlists/leaf.scs\"\n", Definitions: []libraryDefinition{root}},
		{Dialect: "spectre", Definitions: []libraryDefinition{child}},
	}
	for _, order := range [][]libraryCapture{parts, {parts[1], parts[0]}} {
		_, raw := assembleLibrary(order, "work", "spectre", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
		report := reportJSON(t, raw)
		for _, field := range []string{"definitions", "entries"} {
			checkReportInterface(t, report[field], "work", "leaf", "ideal", "B", "A")
		}
	}
}

func TestLegacyCaptureRecoversHeaderPorts(t *testing.T) {
	var part libraryCapture
	err := json.Unmarshal([]byte(`{
		"Library":"work", "Cell":"leaf", "Dialect":"cdl", "Entry":"leaf.sp",
		"Template":"* leaf\n.include \"netlists/leaf.sp\"\n",
		"Definitions":[
			{"Library":"work","Cell":"leaf","Name":"leaf","Root":true,
			 "Body":".SUBCKT leaf A GND\n+ Y PARAMS: gain=1\n.ENDS\n"},
			{"Library":"work","Cell":"empty","Name":"empty","Body":".SUBCKT empty\n.ENDS\n"},
			{"Library":"work","Cell":"explicit","Name":"explicit","Ports":[],
			 "Body":".SUBCKT explicit P N\n.ENDS\n"}
		]
	}`), &part)
	if err != nil {
		t.Fatal(err)
	}
	_, raw := assembleLibrary([]libraryCapture{part}, "work", "cdl", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
	report := reportJSON(t, raw)
	for _, field := range []string{"definitions", "entries"} {
		checkReportInterface(t, report[field], "work", "leaf", "", "A", "GND", "Y")
	}
	checkReportInterface(t, report["definitions"], "work", "empty", "")
	checkReportInterface(t, report["definitions"], "work", "explicit", "")
	if got := capturedPorts("subckt amp a\\-b in\\<1\\>\nends amp\n", "spectre"); !reflect.DeepEqual(got, []string{"a-b", "in<1>"}) {
		t.Fatal(got)
	}
}
