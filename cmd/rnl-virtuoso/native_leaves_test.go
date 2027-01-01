package main

import (
	"strings"
	"testing"
)

// A cell top draws a four-terminal MOS device nmos4 of a PDK library pdk, which
// the CDL netlister writes through the device's auCdl view; a portless cell tb
// draws the same device.
const deviceDrawing = `(edif test (edifVersion 2 0 0)
 (library pdk
  (cell nmos4 (view symbol (interface (port D) (port G) (port S) (port B) (symbol
   (portImplementation D (connectLocation (figure pin (dot (pt 0 10)))))
   (portImplementation G (connectLocation (figure pin (dot (pt -10 0)))))
   (portImplementation S (connectLocation (figure pin (dot (pt 0 -10)))))
   (portImplementation B (connectLocation (figure pin (dot (pt 10 0))))))))))
 (library work
  (cell top (view schematic (interface (port A) (port Y)) (contents
   (instance M0 (viewRef symbol (cellRef nmos4 (libraryRef pdk))))
   (net A (joined (portRef A) (portRef G (instanceRef M0))))
   (net Y (joined (portRef Y) (portRef D (instanceRef M0)) (portRef S (instanceRef M0)) (portRef B (instanceRef M0)))))))
  (cell tb (view schematic (interface) (contents
   (instance M1 (viewRef symbol (cellRef nmos4 (libraryRef pdk))))
   (net n1 (joined (portRef G (instanceRef M1))))
   (net n2 (joined (portRef D (instanceRef M1)) (portRef S (instanceRef M1)) (portRef B (instanceRef M1)))))))))`

const deviceHeader = `************************************************************************
* auCdl Netlist:
*
* Library Name:  work
* Top Cell Name: %s
* View Name:     schematic
* Netlisted on:  Nov 28 11:43:41 2026
************************************************************************

`

// The device's .SUBCKT as its auCdl view gives it, without library and cell
// comments of its own, so that it follows the header's library comment.
const deviceSubckt = ".SUBCKT nmos4 D G S B\nMM0 D G S B nch l=1u w=1u\n.ENDS\n\n"

// The same .SUBCKT with the comments that name its cell and view.
const deviceSubcktCommented = `************************************************************************
* Library Name: pdk
* Cell Name:    nmos4
* View Name:    auCdl
************************************************************************

` + deviceSubckt

const deviceTop = `************************************************************************
* Library Name: work
* Cell Name:    top
* View Name:    schematic
************************************************************************

.SUBCKT top A Y
XM0 Y A Y Y / nmos4 l=1u w=2u
.ENDS
`

const deviceTestbench = `************************************************************************
* Library Name: work
* Cell Name:    tb
* View Name:    schematic
************************************************************************

.SUBCKT tb
XM1 n2 n1 n2 n2 / nmos4 l=1u w=2u
.ENDS
`

func deviceInput(top, device, body string) convertInput {
	return convertInput{Top: top, Dialect: "cdl", Drawing: deviceDrawing, Netlist: strings.Replace(deviceHeader, "%s", top, 1) + device + body, Orders: []orderEntry{
		{Library: "pdk", Cell: "nmos4", Ports: []string{"D", "G", "S", "B"}, View: "auCdl"},
		{Library: "work", Cell: "top", Ports: []string{"A", "Y"}, View: "schematic"},
		{Library: "work", Cell: "tb", View: "schematic"},
	}}
}

func TestStopViewSubcktIsKeptAndNotDrawn(t *testing.T) {
	for name, device := range map[string]string{"bare": deviceSubckt, "commented": deviceSubcktCommented} {
		files, raw := convert(deviceInput("top", device, deviceTop), testResources())
		text := files["top.sp"]
		if strings.Count(text, ".SUBCKT nmos4 D G S B\nMM0 D G S B nch l=1u w=1u\n.ENDS\n") != 1 || !strings.Contains(text, "XM0 Y A Y Y / nmos4 l=1u w=2u\n") {
			t.Fatalf("%s:\n%s", name, text)
		}
		// The device's circuit is not drawn: no RNL records inside it.
		circuit := text[strings.Index(text, ".SUBCKT nmos4"):]
		if inside := circuit[:strings.Index(circuit, ".ENDS")]; strings.Contains(inside, "@") {
			t.Fatalf("%s: %s", name, inside)
		}
		report := reportJSON(t, raw)
		if definitions := report["definitions"].([]any); len(definitions) != 1 || definitions[0].(map[string]any)["cell"] != "top" {
			t.Fatal(name, definitions)
		}
		master := report["masters"].([]any)[0].(map[string]any)
		if master["library"] != "pdk" || master["cell"] != "nmos4" || master["view"] != "auCdl" || master["kind"] != "primitive" || master["netlist_names"].([]any)[0] != "nmos4" {
			t.Fatal(name, master)
		}
		// A skipped library's circuit is left out; the call stays.
		in := deviceInput("top", device, deviceTop)
		in.SkipLibraries = []string{"pdk"}
		files, raw = convert(in, testResources())
		if strings.Contains(files["top.sp"], ".SUBCKT nmos4") || !strings.Contains(files["top.sp"], "XM0 Y A Y Y / nmos4 l=1u w=2u\n") {
			t.Fatalf("%s skipped:\n%s", name, files["top.sp"])
		}
		if kinds := masterKinds(reportJSON(t, raw)); kinds["pdk/nmos4/auCdl"] != "skipped" {
			t.Fatal(name, kinds)
		}
	}
}

func TestStopViewSubcktInSeparateFilesAndLibraries(t *testing.T) {
	in := deviceInput("top", deviceSubckt, deviceTop)
	in.Split = true
	files, raw := convert(in, testResources())
	if files["pdk/nmos4.sp"] == "" || !strings.Contains(files["pdk/nmos4.sp"], deviceSubckt[:len(deviceSubckt)-1]) || strings.Contains(files["top.sp"], ".SUBCKT nmos4") {
		t.Fatal(files)
	}
	if definitions := reportJSON(t, raw)["definitions"].([]any); len(definitions) != 1 {
		t.Fatal(definitions)
	}
	// A library export writes the circuit once, and a portless entry that
	// calls it includes its file.
	parts := []libraryCapture{}
	for _, c := range []struct{ top, body string }{{"top", deviceTop}, {"tb", deviceTestbench}} {
		in := deviceInput(c.top, deviceSubckt, c.body)
		in.Capture = &libraryCapture{Library: "work", Cell: c.top, Dialect: "cdl"}
		_, cellReport := convert(in, testResources())
		if c.top == "tb" && (cellReport["root_kind"] != "top" || len(reportJSON(t, cellReport)["definitions"].([]any)) != 0) {
			t.Fatal(cellReport)
		}
		parts = append(parts, *in.Capture)
	}
	files, report := assembleLibrary(parts, "work", "cdl", true, symbolOnlyMode{Kind: "subcircuit"}, testResources())
	if strings.Count(files["pdk/nmos4.sp"], ".SUBCKT nmos4") != 1 || !strings.Contains(files["tb.sp"], `.include "pdk/nmos4.sp"`) || strings.Contains(files["tb.sp"], ".SUBCKT nmos4") {
		t.Fatal(files["tb.sp"], files["pdk/nmos4.sp"])
	}
	merged := reportJSON(t, report)
	checkReportInterface(t, merged["entries"], "work", "tb", "schematic")
	checkReportInterface(t, merged["entries"], "work", "top", "schematic", "A", "Y")
	checkReportInterface(t, merged["definitions"], "work", "top", "schematic", "A", "Y")
	for _, d := range merged["definitions"].([]any) {
		if d.(map[string]any)["cell"] == "nmos4" {
			t.Fatal("the device's circuit is listed as a definition")
		}
	}
}

// A circuit that no stop-view cell accounts for still has to match EDIF.
func TestUnknownNativeCircuitStillFails(t *testing.T) {
	in := deviceInput("top", strings.ReplaceAll(deviceSubckt, "nmos4", "other"), deviceTop)
	rejects(t, "Cannot uniquely match native circuit other to EDIF", func() { convert(in, testResources()) })
	// Two stop-view cells of the same name in different libraries give no one cell.
	in = deviceInput("top", deviceSubckt, deviceTop)
	in.Orders = append(in.Orders, orderEntry{Library: "pdk2", Cell: "nmos4", Ports: []string{"D", "G", "S", "B"}, View: "auCdl"})
	rejects(t, "Cannot uniquely match native circuit nmos4 to EDIF", func() { convert(in, testResources()) })
}
