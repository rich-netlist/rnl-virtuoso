# Export options and conversion

Choose **RNL → Export RNL...**. The source library/cell is captured when the form opens;
its view is selected using the ordered schematic view list.

The CIW also has **File → Export → RNL...**. In **Cell** mode, choose the
library and schematic cell directly; the options and backend are the same as
the schematic-editor entry. No editor window is required.

| Option | Behavior |
| --- | --- |
| New output directory | A new folder on the Virtuoso host; its parent must exist. Spaces and shell metacharacters in the path are rejected before launch. Existing exports are refused. |
| Netlist format | Spectre (simulation), the default, or SPICE / CDL (LVS). |
| Schematic views (highest priority first) | Space-separated names, default `schematic`; for example `schematic schematic_ideal`. Selects the first available view for the root and descendants. |
| Symbol views (highest priority first) | Space-separated names, default `symbol`; for example `symbol_alt symbol`. Selects the exported symbol definition and symbol-only library cells. |
| Automatically Check & Save stale schematics | Enabled by default. Check and save stale source connectivity, including outdated instance terminals. Disable for read-only export. |
| Export selection box | Enabled by default. Export the enclosing rectangle of every native `instance/drawing` selection shape in the selected symbol view. Disable to let RNL calculate the box from symbol graphics excluding text. A symbol with no native selection shape also uses its graphic extent. |
| Root circuit | A schematic with ports becomes a subcircuit; one without ports remains the file-level circuit. |
| Include subcircuits | Keep native netlist hierarchy; never flatten. When off, only the current block remains. |
| Include referenced external cells | Export foreign schematic definitions when enabled; otherwise retain their calls and interface symbols. Available for both cell and library exports. |
| Skip libraries | Library names, space-separated (0.11.0+). Their cells are not exported, whatever the external-cell option: instances keep their calls and are drawn with their symbols, and their Verilog-A files are not copied. See [skipped libraries](#skipped-libraries-0110). |
| Subcircuits | Single-cell exports can use one combined file or one file per cell. Libraries always use one file per cell. |
| EDIF units per RNL unit | Defaults to 10, matching the tested native export and `eda-symbol` dimensions. |

Export runs in the background. The CIW reports progress; a modeless message
shows the output location or error. Output contains `<schematic-cell-name>.scs` (Spectre)
or `<schematic-cell-name>.sp` (CDL), optional
`<cell-name>.scs`/`.sp` files, external-library directories, `eda-symbol.rnl` and `eda-style.rnl` (both package version 0.2), and
`export-report.json`. Their RNL language version is 0.4, so they need a viewer or
checker that reads RNL 0.4. Every netlist file header names the standard
collection `rnl-std-all` 0.4, drops its automatic fill with an empty
`rnl-std-fill` (the drawing already holds the source's wires, ports and markers),
and references both EDA packages, one package per line:

```spectre
// @RNL(type="header") {
//   @VERSION("0.4");
//   @USE-PACKAGE(name="rnl-std-all", version="0.4");
//   @USE-PACKAGE(name="rnl-std-fill") {};
//   @USE-PACKAGE(name="eda-symbol", version="0.2", path="eda-symbol.rnl");
//   @USE-PACKAGE(name="eda-style", version="0.2", path="eda-style.rnl")
// }
```
The entry filename uses the exported schematic cell's name and case in every
mode, including portless schematics; the report and completion message give that path.
Separate files use source cell names and case: cells in the selected library
are saved as `<cell>.scs` / `.sp` at the export root, and foreign cells as
`<external-library>/<cell>.scs` / `.sp`. A foreign cell referenced multiple times
is saved once. The declarations and device calls inside each file retain the
native subcircuit names. Native context variants of the same source cell share
that cell's file; their distinct native declarations are retained.

A cell with ports contains its own subcircuit definitions and RNL, with no native
include statements. A portless top includes all required descendant cell files,
including enabled external cells, once each in a flat list. Descendant files do
not include each other, avoiding duplicate definitions through shared children.
Native model/Verilog-A include statements remain in portless top entries; the
Verilog-A files are copied into `veriloga/` and other model files are not. A standalone subcircuit is a definition fragment and needs
its dependencies and model references supplied by its caller.
Exported child symbols live inside their own subcircuit definitions; parents
inherit them without local copies or per-instance symbol overrides. Load those
definitions through a caller, or open a portless top to browse the complete
hierarchy. Only children whose definitions are omitted retain local interface
symbols in the parent. Combined single-cell exports retain the original combined
native hierarchy and model references.
Unsafe filenames or case-insensitive file/directory collisions stop the export
rather than overwrite a file or invent a different name.
When the current cell has a saved view matching the symbol list, its native EDIF is also
converted. The symbol is embedded in the current subcircuit when it has ports.
Since 0.10.0 no separate symbol collection is written: `?exportSymbols` and
`symbols.rnl` are gone, and `cell-symbol.rnl` was dropped before them.
Keep the directory together when opening or copying the result.

## Whole-library export

Choose **Library** in the CIW form. All cells matching the schematic view list are exported;
cells matching only the symbol list are symbol-only cells (below). Cells with neither
view are skipped and listed in `library-report.json`. The exporter reads saved
views. By default, stale schematic connectivity is checked and saved in the
source design (including current edits); disable **Automatically Check & Save
stale schematics** / `?autoCheckSave nil` for read-only operation. No source
cells or symbol views are created, and missing references are not repaired.

Library mode always exports all of the library's own cells, one file per cell;
the Combined file option applies only to single-cell export. **Include referenced
external cells** controls foreign schematic definitions: when off, their instance
calls and symbols remain as external interfaces. When on, schematic definitions
emitted by the native hierarchy exporter are included. Native stop views, PDK
primitives and Verilog-A leaves remain leaves; model references other than
Verilog-A files stay external. A `.SUBCKT` that the CDL netlister writes from a
cell's `auCdl` stop view, as some PDKs give each device, is kept as the
netlister wrote it and is not drawn: its instances are leaves of kind
`primitive`. It is written whatever the external-cell option says, in its own
file with separate files and in library exports, and left out for a skipped
library.

The common output directory contains:

- `<cell>.scs` / `.sp`: the cell's actual subcircuit or portless circuit, with its
  RNL drawing. There is no separate entry wrapper or `netlists/` directory.
- `<external-library>/<cell>.scs` / `.sp`: referenced foreign cells, saved once
  per source library/cell across the library export. Symbol/style package paths
  are relative to each file, including files inside these directories.
  Portless entries include their required descendants only; unrelated cells and
  other portless testbenches are never included.
- Symbol-only cells, as **Cells without schematic** / `?symbolOnlyCells` /
  `--symbol-only-cells` chooses (0.10.0+):
  - `subcircuit` (default): `<cell>.scs` / `.sp` holds an empty subcircuit of
    the cell's name with the symbol as its block symbol. Its ports follow the
    cell's CDF terminal order when that names the symbol's terminals, else the
    order of the symbol's pins. A portless top with an instance of the cell
    includes the file; a call of the same name by an instance of another cell,
    such as a model or primitive, does not. Subcircuit files include nothing,
    and their instances of the cell keep a local copy of its symbol. A cell
    that the netlister stops at
    (a `spectre`, `veriloga`, `veriloga_ans` or `auCdl` view) is defined by that
    view, such as a Verilog-A module or a device in a model file, and gets no
    file; the report names the view.
  - `package`: one package `<name>.rnl` (RNL 0.4, version `0.1`) holds the symbols
    of all symbol-only cells, named `LIBRARY_CELL` in capitals, and the mapping
    file `<name>.virtuoso.json` beside it maps each cell to its symbol, every
    terminal to the pin of the same name. A cell whose CDF gives a fixed model
    name also gets a `@DEVICE` with its terminal order and a `model=` rule in the
    package, for readers without the mapping. The name is `?symbolPackageName` /
    `--symbol-package-name`, by default the library name in lower case with
    other characters than letters, digits and `-` written as `-`. The symbol-only
    cells are exported first, and the library's other cells use the package as
    their first symbol library.
- Shared `eda-style.rnl`, the symbol libraries (by default `eda-symbol.rnl`) and
  `library-report.json`; a library of symbol-only cells exported as a package
  needs neither of the first two. The report maps source cells, native
  subcircuit names, entry paths and the symbol-only cells, and records
  `symbol_libraries`, `symbol_only_cells` (the mode), `symbol_only_files` (each
  cell's file, or `null` and the view that defines it), `symbol_package` (name,
  version, file, mapping and symbols), model references, the copied Verilog-A
  files (`behavior_model_files`), notes and skipped cells, and, as a cell export
  does, the instances of every definition and entry and the `masters` they draw
  (see [the report](#instances-and-masters-in-the-report-0110)).

### PDK symbols

A PDK's device cells have symbols and no schematics. To draw their instances with
the PDK's own symbols, export in two steps:

1. Export the PDK library with **One symbol package** and a name such as
   `pdk-<lib>`, for example `rnl-virtuoso export --lib myPDK --out pdk-symbols
   --symbol-only-cells package --symbol-package-name pdk-mypdk
   --auto-check-save=false`. The output holds `pdk-mypdk.rnl` and
   `pdk-mypdk.virtuoso.json`.
2. Export the design with that package first among the symbol libraries, and
   `eda-symbol` after it if `analogLib` cells should keep its symbols:
   `--symbol-library pdk-symbols/pdk-mypdk.rnl --symbol-library
   <install>/resources/eda-symbol.rnl`. Keep the mapping file beside the package.

The queue runs one native job at a time. Results are published together only
after all cells have been attempted and the merge succeeds. Existing output
directories are refused. Failed cells are skipped; `failed_cells` records their
library, cell, view, failure stage, reason and log path. `complete` is false when
any cell failed, and the completion notice gives the failure count. A failed
cell leaves its native files in the reported work directory. A library
containing only symbols is supported, with no schematic entry files.

Repeated native declarations are merged only when the native name, source library/cell and
electrical statements agree. Native context variants with distinct names stay
distinct. A generated Spectre root wrapper may order its named ports differently
from a native child definition. If the port sets and device statements agree,
the cell file keeps the native child's positional port order and body.
Root wrappers declare parameters explicitly referenced through source `pPar(...)`.
When reconciling an older root capture that lacks those declarations, the native
child's parameter declarations/defaults are retained only if source identity,
port set and electrical body agree, and the root has no conflicting defaults.
Bare parameters inferred from EDIF but absent from the native child are accepted
only when no native device or parameter expression references them (0.9.3+).
For empty subcircuits, different native bus-port spellings are reconciled only
through the verified source-terminal mapping; the native child's spelling and
ordering are retained. Nonempty bodies still require matching electrical statements.
Differences in indentation and continuation wrapping are ignored during comparison;
quoted strings retain their exact content. Conflicting native names or symbol geometry stop the export with a
diagnostic; the exporter does not rewrite device calls to invent global aliases.
Library directories do not create electrical namespaces: conflicting native
subcircuit names still stop the merge. Unsafe library directory names, names
that differ only by case, or collisions with root output files are also refused.
Large libraries can therefore require a native netlister naming policy that is
consistent across roots. CIW menu installation and reload preserve existing site
menu entries and never add a second RNL item.

```skill
rnlStartLibraryExport("myLib" "/path/to/new-library-export" t t 10.0 "spectre" nil)
; library, new directory, includeHierarchy (t), separateFiles, scale,
; optional format (spectre/cdl), includeExternalCells (default nil)
```

`rnlActiveBatch` is non-nil while a library export runs. `rnlLastBatch->status`
records the final status; `rnlLastBatch->directory` holds queue/merge diagnostics.

Use **Spectre (simulation)** for testbenches: native CDL is an LVS export and
can omit voltage/controlled sources and switches or short their terminals.
The converter rejects missing electrical devices instead of silently dropping
them from the drawing. Spectre keeps those native simulation devices, their
parameters and connections; it is not converted to SPICE syntax.

For a script-driven export, after installing:

```skill
rnlStartExport("myLib" "myCell" "schematic" "/path/to/new-export" t nil 10.0)
; arguments: library, cell, view, destination, includeHierarchy, separateFiles, scale
; optional eighth argument: "spectre" (default) or "cdl"
```

This returns the job directory inside `<output>/.rnl/work` immediately. `rnlActiveJob` is non-nil
while the process runs; `rnlLastJob->status` is its exit status after completion.
One job runs per Virtuoso session. The job directory keeps the exact native
netlist/EDIF, `si.env`, CDF terminal metadata, native name maps, logs and any error for diagnosis.

Validate or render with the [RNL toolkit](https://github.com/rich-netlist/rnl):

```sh
rnl check /path/to/new-export/myCell.scs
rnl render /path/to/new-export/myCell.scs -o /path/to/rendered-directory
```

Array exports require an RNL runtime whose package symbol rules select the
bundle after membership has been resolved. Older viewers may
report errors about drawing hidden bundle members.

## Source connectivity (0.9.2+)

**Automatically Check & Save stale schematics** is enabled in both forms and in
both public APIs (`?autoCheckSave t`). It runs `schCheck` and `dbSave` only when
a selected schematic has stale connectivity or a placed instance's terminal
members differ from its current master. It can save current source edits. A
current schematic with unsaved edits must still be saved explicitly. Check/save
failures, locked views, and unresolved source errors remain export failures.
Use `?autoCheckSave nil` to reject stale source views without writing them.
Managed views use Cadence batch auto-checkout before append access; a checkout
failure is reported without bypassing locks or changing source-control settings.

Schematic/symbol interfaces compare expanded terminal member names. Reversed
bus ranges such as `FRAME<0:15>` and `FRAME<15:0>` are equivalent interfaces;
the converter preserves their respective graphic order and native electrical
mapping. Missing or extra members still fail.

## Skipped libraries (0.11.0+)

A list of libraries whose cells an export does not write: `?skipLibraries`
(a list of names, or one space-separated string) on `rnlExportCell` and
`rnlExportLibrary`, the forms' **Skip libraries** field, or the headless
`--skip-library LIB` (repeatable) and the config key `skip_libraries`, which add
up. Use it for libraries whose cells belong elsewhere, such as a foundry's
standard or IO cells, or another team's designs. rnl-virtuoso does not judge
whether a library may be exported; which ones to skip is the user's decision.

- The cells of a skipped library are not exported, in any mode and whatever the
  external-cell option: no subcircuit or file is written for them, and the
  front end neither descends into them nor checks and saves them.
- Their instances stay: the native call is written as the netlister wrote it,
  and the instance is drawn with its symbol, as the instances of an external
  cell are when the external-cell option is off.
- Their Verilog-A files are not copied into `veriloga/`: an `ahdl_include` of a
  file inside a skipped library's directory keeps its original path, with a note.
- The native netlister and EDIF Out still read the cells below a skipped
  instance; only the export leaves them out.
- The report lists the libraries in effect under `skipped_libraries`; a name that
  `cds.lib` does not define is skipped anyway, with a warning. Their instances
  have the kind `skipped` in `masters`.
- Naming the exported library itself is an error.

## The netlister's time line (0.11.0+)

The native netlister writes the time it ran into the header of each netlist:
`// Generated on: …` in Spectre, `* Netlisted on: …` in CDL. By default the
export keeps that line, so its netlists are written as before.

With `?generatedOnLine nil` on `rnlExportCell` or `rnlExportLibrary`, or the
headless `--generated-on-line=false` or config key `generated_on_line: false`
(the command line wins over the config), every netlist the export writes, in
cell and library exports alike, leaves out that one line. The other header lines,
`// Generated for:`, the design library, cell and view and the RNL header, stay
as they are, and so does a line of the same text after the header. Two such
exports of an unchanged design then write the same netlists, byte for byte.

The report gives the setting as `generated_on_line` (`true` keeps the line),
beside `skipped_libraries`. The report itself still names the output and work
directories of its run.

## Instances and masters in the report (0.11.0+)

`export-report.json` tells, for every instance of the exported circuits, which
cell it draws and how the export treats that cell, so a reader can separate
foundry cells, IO cells and other libraries' designs even when their definitions
are not exported:

- `definitions` lists each exported subcircuit, in every file mode: `library`,
  `cell`, `subcircuit` (the name), `netlist_name` (the name as the netlist writes
  it), `view`, `ports`, `instances`, and, with separate files, `file`.
- Check `report_view_ports` in `rnlExporterInfo()` or inspect the fields directly.
  The original 0.11.0 release lacks these fields. `view` identifies the selected schematic view for that library and cell. The
  root uses the job's source view. Older order data can leave a view unknown
  (`""`). Native stop-view circuits have no definition row.
- `ports` gives the decoded names in the emitted subcircuit header, in order.
  For example, Spectre `in\<1\> in\<0\> a\-b` gives `["in<1>", "in<0>", "a-b"]`.
  A netlister rename such as `in_1` stays `in_1`. For SPICE/CDL,
  `rnl snapshot FILE --parts host` may normalize a ground alias such as
  `GND` (case insensitive) to `&0`. The report keeps the header name `GND`.
  Each context variant has its own list. An empty interface gives `[]`.
- Library `entries` also give `view` and `ports`. A ported entry uses the
  final root definition's port order after merging. A portless entry has
  `ports: []`. A single-cell portless top has `root_kind: "top"` and
  `source.view`, with no root definition or entry row.
- `top_instances` lists the instances of a portless top, which is no subcircuit.
- An instance is `{name, library, cell, view, netlist_name, kind}`: its name in
  the schematic, the cell it draws, the view the native netlister uses for that
  cell (a schematic view, `spectre`, `veriloga`, `auCdl`, or the placed view when
  netlisting stops there), the master or model its native statement calls, and
  the kind of that cell in this export.
- `masters` groups the instances by `library`, `cell` and `view`: `kind`,
  `netlist_names` (each spelling the netlist uses for it, one for a subcircuit,
  possibly several model names for a device), `instances` (how many) and
  `unmapped` (no symbol library maps the cell, so its EDIF symbol is drawn; the
  same cells are listed in `unmapped_cells`).
- A kind is `exported` (its subcircuit is in the export), `external` (another
  library's cell that the export leaves out because the external-cell option is
  off), `omitted` (left out because the export has no subcircuits or only the
  current level), `skipped` (a cell of a skipped library) or `primitive` (no
  subcircuit of its own in the netlist: a device, a model or a Verilog-A module).
  `primitive` also covers a cell the netlister stops at, such as a foundry
  standard or IO cell netlisted through its `spectre` view, not only the devices
  of a PDK; tell them apart by `library` and `view`.
- `top_netlist_name` is the top's name as the netlist writes it.

A name that Spectre must escape, such as a cell `a-b`, is written `a\-b` in the
netlist; `netlist_name` gives that spelling beside the cell name in the report.
A library export's `library-report.json` has the same fields: its `definitions`
and `entries` list their instances, and `masters`, `unmapped_cells` and
`skipped_libraries` cover the whole library. Its `warnings` gather those of every
cell job, each prefixed with the cell whose job gave it, `work/top: Parameter Gm
of work/top has no CDF default value; …`, after the warnings of the library
export itself (0.11.0+). Each cell job's own report keeps its warnings as
before. The fields of a single top, `top`, `top_netlist_name`, `top_instances`,
`root_kind` and `statistics`, are not repeated: an entry gives its cell, file
and, for a portless top, its `instances`.

## Conversion contract

- Electrical statements come from native `si`: Spectre uses the configured
  schematic views followed by `spectre veriloga veriloga_ans`, stop views
  `spectre veriloga veriloga_ans`, hierarchical mode and command `nl`;
  CDL uses `auCdl` followed by the configured schematic views, stop view `auCdl`, command `netlist` and the native
  CDL preservation options. Spectre retains child `subckt` definitions and the native header/footer.
  A cell with both `schematic` and `spectre` views expands its schematic;
  a primitive or behavioral cell without a schematic keeps its native stop view.
  EDIF uses a matching native hierarchy file. Symbol choices follow the symbol
  list; original placed pins still anchor source wires. Empty ported schematics
  are retained as empty subcircuits. Native `ERROR` diagnostics abort even if
  the exporter process exits zero; terminal mismatch diagnostics identify the
  selected views and the missing names. Source views are never repaired automatically.
  The current circuit gets a `subckt` wrapper if its EDIF interface has ports;
  its parameters (`pPar` in its instances) are declared with the default values
  of the cell's CDF, `parameters gain=2`, as the native netlister declares them
  when another cell uses the cell (0.11.0+). A parameter whose CDF has no default
  value, or one that is not a single Spectre token, is declared without a value,
  with a warning in the report;
  a portless CDL root has its native wrapper removed. Device statements stay
  intact, and global declarations/model references stay outside the wrapper.
  The converter adds RNL comments without rewriting device nodes, values or
  model calls. File splitting adds includes; current-level mode removes lower
  definitions. Neither mode translates simulator syntax.
- EDIF supplies symbol geometry, placements, all eight orthogonal orientations,
  wire vertices, bus membership and labels. Primitive terminal order comes
  from the selected simulator's CDF; child terminal order comes from the native
  subcircuit header. Spectre uses the netlister's own instance/net name maps
  (including bus names and ground aliases); CDL uses native prefix/spelling
  candidates. Terminal-to-net correspondence is checked, and ambiguous or
  missing mappings fail. Spectre names retain their case sensitivity.
  Name maps decode both the SKILL string escapes and the enclosed Spectre
  identifier escapes, including names containing hyphens.
  EDIF's leading `&` escape is removed from display/database names such as
  `&_experiment`; EDIF references and literal strings retain their identity.
- Blank separator entries in CDF `termOrder` are ignored; real terminal names
  retain their spelling and order. Spectre PCell CDFs may declare optional pins
  absent from the evaluated EDIF symbol. Their absence is noted; active pins keep
  CDF order, and complete symbol coverage and native node count are required.
  Native scalar PDK series/parallel expansions
  are recognized only through the netlister's explicit `//Series configuration
  of ...` / `//Parallel configuration of ...` and matching `//End of ...`
  delimiters. Each keeps all native device statements while a composite RNL usage
  shows the original EDIF symbol, source name/model, orientation and external pins.
  Its terminal roles bind actual member terminals. Native members get empty
  symbols so they remain electrically present without duplicate bodies/labels.
  Series chains, shared terminals, model/interface consistency and external/global
  branches are checked before grouping. Device-name prefixes are never used to
  guess expansion membership. `statistics.instances` counts native electrical
  instances; `expanded_instances`, when present, counts source expansion groups.
- Preflight follows the selected stop view and skips `nlAction=ignore/stop`
  markers such as ground and no-connect instead of requiring their schematic
  views to be checked and saved. A no-connect at a wire end is retained as a
  figure on that wire point; a marker on a device pin uses `$NO_CONNECT`. Both
  carry their positions, as do junction dots, so they are drawn without a solver.
  In RNL 0.4 a no-connect mark names the terminal it leaves open: a marker on an
  instance's bus pin is written once for each terminal it covers, and a scalar
  marker on one bit of a bus pin names that bit's terminal.
  For a parameterized symbol, preflight checks its saved supermaster rather
  than rejecting the transient generated submaster as an unsaved user edit.
  Instances explicitly marked `nlAction=ignore` are omitted as in the native
  netlist, with an export note. Other missing native devices remain errors.
- Spectre behavioral leaves use the selected Verilog-A module's declared port
  order, checked against EDIF, instead of guessing from a missing CDF. Ports
  may use explicit direction declarations or only `electrical` declarations.
  Internal electrical nodes and function/task arguments are excluded. Module
  header order and declared bus direction are preserved; conflicting direction
  and electrical ranges are reported with the module and port names. The
  Verilog-A files that native `ahdl_include` lines name are copied into the
  export's `veriloga/` directory, and those lines point at the copies by a path
  relative to the netlist file, so the export is checked (the modules give the
  block symbols) and simulated without the machine it came from. The file of a
  Virtuoso view, `<cell>/<view>/veriloga.va`, is copied as `<cell>.va`; any
  other file keeps its name, and a second file of the same name gets `_2`. The
  report lists the original references under `behavior_model_references` and
  each copy under `behavior_model_files`. A file that cannot be read keeps its
  original path, with a note, and so does a file of a skipped library. Files that a Verilog-A file includes in turn are
  not copied. Ordinary `veriloga` takes precedence over `veriloga_ans` when both
  exist.
- Leaf instances take their symbols from the **symbol libraries**: RNL packages
  given in priority order (`?symbolLibraries`, `--symbol-library`, or the forms'
  **Symbol libraries** field). The default list holds only the bundled
  `eda-symbol`; a given list replaces it. Each library used is copied into the
  export and referenced in every header, the highest priority last, so its names
  win (RNL 0.4, 16.2). Which Virtuoso cell a symbol draws is exporter
  configuration, not RNL (16.4): a mapping file beside the package,
  `<package>.virtuoso.json`, lists library/cell to symbol, the terminal names the
  symbol binds in node order, and any orientation compensation. A library without
  one is matched by its own `@DEVICE` terminal names and rules of the form
  `# @SELECT-INSTANCE(model=…) => @SET-SYMBOL $X`, by the instance's native model
  name, without orientation compensation. The first library by priority that maps
  an instance gives its symbol; instances that no library maps keep their EDIF
  symbol and are listed under `unmapped_cells` in the report. RNL 0.4 has no
  package-qualified names: a chosen symbol whose name a library of higher priority
  also defines is copied into the level as a `%` definition, with a warning in the
  report's `warnings`.
  The bundled `eda-symbol` maps common primitives of `analogLib` and the
  behavioral cells of `ahdlLib`, `rfLib` and `functional` that it has a symbol
  for, each checked against the pins of the cell's own symbol. A symbol whose
  pins are numbered binds them by position, in the cell's node order, and is
  mapped only where that order puts every pin in place. Its named pins bind the terminal
  names of the standard series 0.4, so the exporter writes them in CDF node order,
  such as `#"R0" @SET-SYMBOL(terminals=["p", "n"]) $RESISTOR`: the instance binds
  by position whatever terminal names its host gives it, and the same statement
  stays valid with the standard symbols. Package orientation changes
  are compensated before the source orientation is applied, then the origin is
  adjusted to align the pins. Wire ends reference the current terminal directly;
  interior EDIF route vertices are retained. Other primitives use their EDIF symbol,
  with CDF terminal order.
  The SPICE instance-letter rules of `eda-symbol` are in a record for SPICE
  sections only, so both formats ship the same package copy: in Spectre an
  instance named `I0` keeps its cell symbol, while `isource` still selects a
  current source by model.
- Cadence EDIF Out can omit all but one native selection box. A read-only
  `selection-boxes.sx` snapshot preserves every selection shape from the selected
  symbol view. With **Export selection box** enabled, their union supplies one
  enclosing rectangle; symbol outlines, pin markers, labels and the cellview bbox
  do not expand it. With the option disabled, explicit boxes are omitted and RNL
  computes the non-text graphic extent. This applies to root/child symbols,
  symbol-only cells and generated symbol packages.
- Exported custom symbols contain geometry, layout/text size and `@PIN`s with
  unknown direction omitted. They contain no generated pin squares or fixed
  colors, line widths or style assignments. Presentation and optional pin marks
  come from the separately referenced `eda-style` package. Replace that header
  reference to apply another style.
- [eda-symbol.virtuoso.json](../resources/eda-symbol.virtuoso.json) is the
  editable mapping of the bundled library, including the 18 documented symbol
  changes. Its transforms use RNL/EDIF matrix conventions, including `MY` for
  negating x. The mapping format and pinned package snapshots are described in
  [resource notes](../resources/README.md).
- A child symbol is embedded in its own subcircuit definition with `# @SET-SYMBOL`.
  This also applies to separate files and library exports: the parent uses the
  child's default symbol. In current-level mode, or when an external child is
  excluded, its interface symbol is embedded and assigned within the parent.
  EDIF paths, polygons, rectangles, circles and arcs are converted to RNL
  primitives. Dynamic `cdsName()` becomes the instance name; other unevaluated
  Cadence label expressions are listed in the report instead of evaluated.
- Wire export keeps each EDIF route's actual endpoints. A terminal serving as a
  connection point is referenced directly, including repeated connections and
  coincident pin contacts. Coordinate points are kept for route bends and
  junctions without a suitable terminal. Repeated paths are deduplicated; pins
  elsewhere on the same net do not acquire extra coordinate connectors. These
  rules also apply when switching to the standard symbol package after export.
- Net labels attach to the nearest drawn wire segment of that EDIF net, including
  bus labels and deduplicated routes. Their original position, rotation, alignment
  and text size are preserved. A label without a drawn path attaches to its net.
  A display that EDIF marks invisible (`visible false`) keeps its content and
  position as a hidden text, `textvisible=false`, which takes no room.
- Free schematic notes remain RNL annotations. EDIF note figures are converted,
  and a read-only snapshot supplements non-electrical shapes on the schematic's
  `text` layer that Cadence EDIF Out omits. Lines, paths, rectangles, polygons,
  ellipses and arcs retain their geometry and each cell's coordinate scale;
  elliptical arcs use cubic Bezier approximations. Colors and line widths are
  left to the presentation package. The native `text/drawing1` note purpose
  becomes `linestyle="dashed"`; solid and legacy notes keep the default stroke.
  Notes add no electrical wires or connections.
- EDIF input and output markers reference the mapped library glyphs directly
  (`$IPIN` and `$OPIN` in `eda-symbol` 0.2). Keep the package that supplies
  them or provide the same names and `%pin` in its replacement. If a higher
  priority library hides a mapped glyph, the exporter copies that glyph once
  per level and reports a warning. Unmapped, inout and unspecified directions
  use `$IO_PORT_SYMBOL`. All keep their original pin coordinates
  and orientation. Grounds, supplies and ports are usages, which have no
  terminals in RNL 0.4: wires end at the pin of their symbol, such as
  `%port_0::pin`, and port names use the text key `netname`. Repeated schematic port markers on the same logical terminal
  are exported individually, preserving each placement and wire attachment
  without adding electrical ports. A bus has a pin-only multi-net anchor for wire connectivity
  and a visible `$IO_PORT` marker for its shape and range label. This lets the
  style package's port rules apply to buses as well, without fixed colors in
  exported symbols or extra electrical wires.
- In hierarchical EDIF, a page marker can use a different bus identifier and
  order from the symbol interface. The page net's explicit joined portRefs map
  each displayed bit to its logical terminal. Original page range labels,
  ordering, positions and orientations are preserved; the symbol interface and
  native electrical port order remain unchanged. Missing or ambiguous mappings
  report the source cell/port instead of an empty-net error (0.9.3+).
- One-dimensional bus ports become RNL bus pins, multiple nets share one bus
  wire, and iterated instances become `BUNDLE`s. Their scalar native statements
  remain intact. Range labels retain the source spelling and bit order. Repeated connections
  such as `<*64>TOP` and `<*2>BUS<3:0>` expand electrically while their array
  instances stay grouped in the drawing.

## Current boundaries

Repeated schematic port markers are supported. A custom EDIF symbol that draws
one terminal at several pins keeps each pin (RNL 0.4 allows several pins per
terminal): such pins are named `pin_<group>_<n>` in the symbol, and each source
wire ends at the pin it touches, such as `#"I0"::pin_3_2`. Iterated instances,
package symbols and alternative symbol views keep one connection location per
terminal.

This version targets saved hierarchies with configurable schematic/symbol view lists.
Config views, configurable simulator stop views, HSPICE output,
layout extraction, mosaic/scaled instances and multidimensional arrays are
not implemented. Verilog-A interface reading currently supports non-ANSI
module headers, scalar ports and buses with literal integer bounds; it does
not evaluate macros or parameterized port ranges. Unsupported geometry or
an unresolvable electrical mapping stops the job; the native files remain in
the job directory. EDIF library/style colors and fonts are not copied: the
result uses `eda-symbol` geometry with `eda-style` as the default presentation,
and text is rendered by RNL. PDK coverage beyond the
tested primitives still needs validation on actual designs.
PDK expansion groups inside drawn instance arrays and expansion patterns without
the supported native delimiters are not implemented; they fail explicitly.

The output is for schematic interchange. Device model files and simulation
analysis settings are not packaged. Native design variables remain symbolic;
the exporter does not resolve ADE values or run a simulation. Including only
the current layer intentionally leaves its child electrical definitions external while retaining their symbols.
