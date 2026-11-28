# rnl-virtuoso

Export Virtuoso schematics to [Rich Netlist (RNL)](https://github.com/rich-netlist/rnl).
Adds **RNL → Export RNL...** to the schematic editor and **File → Export → RNL...**
to the CIW. Export a selected cell or a whole library. A SKILL front end reuses
Cadence's native Spectre/CDL and EDIF exporters; a Go backend combines the native
netlist and drawing without rewriting device statements.

- Preserve hierarchy, custom block symbols, placement, orientation, wires, buses and drawn arrays.
- Export subcircuits in one file, separate files, or just the current level.
- Schematics with ports become subcircuits; portless schematics remain top-level circuits.
- Write RNL 0.4: name the standard collection `rnl-std-all` 0.4, the symbol libraries
  (by default the bundled `eda-symbol` 0.2, with an editable Virtuoso mapping) and `eda-style` 0.2. Open the result with a
  viewer or checker that reads RNL 0.4; version 0.9.6 is the last that writes RNL 0.3.
- Whole-library exports share deduplicated definitions, with optional referenced external cells.
  Cells without schematic become empty subcircuits with their symbols, or one symbol package
  with a mapping file that later exports use as a symbol library, such as for a PDK.
- Skip whole libraries, such as a foundry's standard or IO cells: their instances keep their
  calls and symbols, but their cells are not exported (0.11.0+).
- The report names the cell, view and netlist spelling that each instance draws, and groups
  them into masters: exported, external, omitted, skipped or primitive (0.11.0+).

## Install

Download the Linux x86-64 archive from [latest release](https://github.com/rich-netlist/rnl-virtuoso/releases/latest),
then extract it on the Virtuoso host:

```sh
mkdir -p ~/tools
tar -xzf rnl-virtuoso-0.11.0-linux-amd64.tar.gz -C ~/tools
```

In the CIW, load the entry point once:

```skill
load("~/tools/rnl-virtuoso/rnl-virtuoso.il")
```

The same line can go into `.cdsinit`. Loading registers the menu automatically;
repeated loads do not duplicate it. No Python, Go installation or bridge service
is required on the host. Native `si`, `edifout` and their Cadence licenses are required.
Tested with IC6.1.8-64b.500.26 on Linux x86-64.

## Use

Select **RNL → Export RNL...**. Stale schematic connectivity is automatically
checked and saved by default (0.9.2+). Clear **Automatically Check & Save stale
schematics**, or use `?autoCheckSave nil`, for read-only export.
Choose a **new output directory**. All exporter logs, native work files and
scratch stay below its reserved `.rnl/` subdirectory, including failed jobs. **Spectre (simulation)** is recommended for
sources, switches and Verilog-A models; CDL is an LVS export and may omit them.
Keep the generated netlist, symbol/style files and report together.
Verilog-A files named by `ahdl_include` are copied into `veriloga/` beside the netlist; other model
references (PDK model libraries) remain external, so this is not a self-contained simulation deck.

From **CIW → File → Export → RNL...**, choose **Cell** and a library/cell without
opening its editor, or **Library** to export all schematic and symbol-only cells.
Each cell's actual circuit is saved as `<cell>.scs` / `.sp` at the export root;
foreign cells go to `<external-library>/<cell>.scs` / `.sp`, once per source cell.
There are no entry wrappers or `netlists/` directory. Subcircuits have no native
includes; portless tops include their descendants once in a flat list. Single-cell
exports also retain the combined-file option. The output always shares
the style package and the symbol libraries. The report lists entries, native
definitions and exported symbols. The external-cell option preserves interfaces
and symbols when off, and includes referenced schematic definitions when on.

**Cells without schematic** (library export) chooses how cells that have a symbol
and no schematic are written. **Empty subcircuits** (the default, SKILL
`?symbolOnlyCells "subcircuit"`) gives each its own `<cell>.scs` / `.sp`: an empty
subcircuit that carries the symbol, included by a portless top that calls the
cell. **One symbol package** (`"package"`) writes all their symbols into one
package with a mapping file beside it, which later exports take as a symbol
library; this is how a PDK's device symbols are exported once and reused.
`symbols.rnl` and `cell-symbol.rnl` are no longer generated. Embedded schematic
symbols are preserved.
Failed cells are skipped and reported with their reasons and logs; `complete`
is false when any cell failed, and the completion notice gives the failure count.

See [export details](docs/export.md) for options, conversion rules and limitations.

Both forms provide **Schematic views** and **Symbol views** fields. Enter names
separated by spaces, in descending priority, for example `schematic schematic_ideal`
and `symbol_alt symbol`. The first existing view is selected for each cell.
Interfaces compare expanded member names, allowing reversed bus ranges while
preserving symbol pin order and native electrical mapping.
The same options are available as `?schematicViews` and `?symbolViews` in the SKILL
API (0.9.0+). Defaults remain `schematic` and `symbol`.

**Export selection box** (enabled by default, 0.9.1+) uses the enclosing rectangle
of all native selection boxes in the selected symbol view. Disable it to use the
symbol graphics extent, excluding text. The SKILL keyword is `?exportSelectionBox`.

## Headless export (0.9.5+)

```sh
~/tools/rnl-virtuoso/bin/rnl-virtuoso export --lib myLib --cell myCell --out ./myCell_rnl
```

Run in the project containing `cds.lib`, or pass `--project`. Omit `--cell` to
export the library. The CLI starts Virtuoso, waits and reports the result; no
bridge or handwritten SKILL is needed. Environment files can be given with
`--env-csh` or saved in user config. Use `--auto-check-save=false` for read-only
export, `--skip-library LIB` for each library whose cells are not to be exported,
and `--generated-on-line=false` for netlists without the netlister's time line,
so that re-exports of an unchanged design are identical. See [headless usage](docs/headless.md) for setup, options and exit codes.

## Scripts and agents

The public SKILL API exports without an editor or completion dialog:

```skill
job = rnlExportCell("myLib" "myCell" "~/exports/myCell")
rnlExportStatus(job)
```

Use `rnlExportLibrary` for a whole library, `rnlExporterInfo` to inspect the
installation, and keyword options for format/hierarchy/external cells. Jobs are
asynchronous by default. The `?wait t` option (0.9.5+) returns the final status
after completion, and supports headless calls through standard input without a
bridge or separate batch SKILL file; see [API documentation](docs/skill-api.md#blocking-export-and-headless-invocation).

Copy [skills/rnl-virtuoso](skills/rnl-virtuoso) to your agent's skill directory
(Codex: `~/.codex/skills/rnl-virtuoso`), or extract `rnl-virtuoso-skill.zip` from the
[latest release](https://github.com/rich-netlist/rnl-virtuoso/releases/latest/download/rnl-virtuoso-skill.zip)
there; it holds the same folder and its license. It supports the headless CLI or an available
live-session connection, checks for a compatible installation, and asks before
installing or upgrading at an agreed location. No other agent skill or specific
bridge client is required. The skill contains no exporter or bridge assets;
new installations fetch the latest release from this repository and verify its
checksum and capabilities. Version 0.9.5 includes all interfaces described here;
version 0.10.0 writes RNL 0.4 through the same interfaces.

## Build and test

Building requires Go 1.22+ and Python 3.8+ on the development machine only:

```sh
python scripts/package.py dist/rnl-virtuoso-0.11.0-linux-amd64.tar.gz
python scripts/test.py
```

The package contains a static Linux x86-64 backend. `--go /path/to/go` selects a
compiler. Beside the archive the script writes the agent skill as
`rnl-virtuoso-skill.zip` (the folder `rnl-virtuoso/` with `LICENSE` and
`LICENSES/MIT.txt`) and a `.sha256` file for each. A release uploads all four:
the archive, the skill zip and their two checksum files. The skill zip's name has
no version, so `releases/latest/download/rnl-virtuoso-skill.zip` always gives the
latest skill. To enable drawing/checker assertions, pass `--rnl /path/to/rnl` to the
test script. See [development notes](docs/development.md).

## License

Code, tests and documentation: [MIT](LICENSE). Bundled symbol/style packages:
CC0-1.0. The Go runtime/standard-library notice is in [Go-LICENSE.txt](Go-LICENSE.txt).
Cadence software, library symbols and user designs are not included.
