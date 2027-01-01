# SKILL API (version 1)

Available since rnl-virtuoso 0.8.0. Load the normal entry point once:

```skill
load("~/tools/rnl-virtuoso/rnl-virtuoso.il")
rnlExporterInfo()
```

These functions use the same native exporters, connectivity checks and conversion
as the menus. They do not open an editor or show completion dialogs. By default
they Check & Save stale source schematics, including current edits. Use
`?autoCheckSave nil` when source writes are not authorized. The current Virtuoso session supplies `cds.lib`, Cadence tools and
licenses. Output paths refer to that machine. Native output paths containing
spaces or shell metacharacters are rejected before launch. Existing output is never overwritten.

## Export a cell

```skill
job = rnlExportCell("myLib" "myCell" "/home/user/exports/myCell"
  ?schematicViews "schematic" ?symbolViews "symbol" ?format "spectre"
  ?hierarchy t ?external t ?fileMode "separate" ?scale 10.0)
```

Only library, cell and destination are required. The example lists all defaults.

| Keyword | Values and meaning |
| --- | --- |
| `wait` | `nil` (default) returns a job ID immediately; `t` blocks until the whole export finishes and returns the final status alist. Unreleased extension; check `blocking_export` in `rnlExporterInfo()`. |
| `view` | Optional explicit top view; default `nil` selects by `schematicViews`. Overrides only the root, preserving older calls that specify `?view`. |
| `schematicViews` | Space-separated schematic view names, highest priority first; default `"schematic"`. Available since 0.9.0. |
| `symbolViews` | Space-separated symbol view names, highest priority first; default `"symbol"`. Available since 0.9.0. |
| `autoCheckSave` | `t` (default) checks and saves stale schematic connectivity, including instances whose terminal interfaces became stale after a master edit; `nil` rejects stale source views without saving. Since 0.9.2. Applies to cell and library exports. |
| `symbolLibraries` | List of RNL symbol library package paths (`.rnl`), highest priority first; `nil` (default) uses the bundled `eda-symbol`. A mapping file `<package>.virtuoso.json` beside a package maps Virtuoso cells to its symbols. Since 0.10.0. Applies to cell and library exports. |
| `exportSelectionBox` | `t` (default) uses the enclosing rectangle of all selection boxes in the selected Virtuoso symbol view; `nil` uses the non-text symbol graphics extent. Since 0.9.1. Applies to cell and library exports, including symbol-only cells. |
| `format` | `"spectre"` or `"cdl"`; CDL is LVS output and may omit simulation sources |
| `hierarchy` | `t` includes descendants; `nil` emits the current level with child interfaces |
| `external` | `t` includes referenced foreign cells; `nil` retains their interfaces only |
| `skipLibraries` | List of library names, or one space-separated string, whose cells are not exported whatever `external` says: their instances keep their calls and symbols, their Verilog-A files are not copied. Default `nil`. Naming the exported library is an error. Since 0.11.0. Applies to cell and library exports; see [skipped libraries](export.md#skipped-libraries-0110). |
| `generatedOnLine` | `t` (default) keeps the netlister's `// Generated on:` line (CDL `* Netlisted on:`) in each netlist; `nil` leaves out that line only, so that exports of an unchanged design are identical. Since 0.11.0. Applies to cell and library exports; see [the netlister's time line](export.md#the-netlisters-time-line-0110). |
| `fileMode` | `"separate"` (per cell) or `"combined"` |
| `scale` | Positive EDIF units per RNL unit, default `10.0` |

`external` affects descendant definitions only when hierarchy is enabled. Native
netlisting may still traverse omitted descendants. View selection and conversion
limits are described in [export details](export.md).

## Export a library

```skill
job = rnlExportLibrary("myLib" "/home/user/exports/myLib"
  ?format "spectre" ?external nil ?scale 10.0
  ?schematicViews "schematic schematic_ideal" ?symbolViews "symbol"
  ?symbolOnlyCells "subcircuit")
```

This includes every schematic and symbol-only cell, always in separate files.
External cells are excluded by default, matching the CIW form. There is no
hierarchy or file-mode option for a library. Cell failures are recorded and
skipped; a successful merge can therefore be **partial**.

The `wait`, `autoCheckSave`, `exportSelectionBox`, `symbolLibraries`, `skipLibraries` and `generatedOnLine` keywords also apply to library export.
Two keywords apply only to it (0.10.0+): `symbolOnlyCells` is `"subcircuit"`
(default; each cell without schematic becomes `<cell>.scs` / `.sp`, an empty
subcircuit with its symbol, included by the portless tops that call it) or
`"package"` (all their symbols go into one package `<name>.rnl` with a mapping
file `<name>.virtuoso.json`, usable as a symbol library); `symbolPackageName`
names that package, by default the library name in lower case. The report lists
the cells in `symbol_only_files` or `symbol_package`. `?exportSymbols` and
`symbols.rnl` were removed in 0.10.0. Selection boxes
are read from the selected symbol view's `instance/drawing` shapes; geometry,
labels and the cellview bbox are not used to expand them. If there are no native
selection boxes, RNL computes the graphic extent. Native box coordinates use
the same configured drawing scale as symbols and pins.

Both view-list keywords also apply to library export. The example adds
`schematic_ideal` as a fallback; the default remains `"schematic"`. Empty lists
are rejected and duplicates are removed without changing priority. A cell is
exported once, using its first existing schematic view; if none exists, its first
existing symbol view is exported. The same schematic order controls hierarchy
preflight, native Spectre/CDL netlisting and EDIF hierarchy expansion. Native
model stop views remain unchanged. Referenced instances keep their placed pin
coordinates for wiring; their exported symbol definition uses the first available
configured symbol view, falling back to the placed symbol when no candidate exists.
Terminal interfaces are compared by expanded member names, allowing reversed bus
ranges and equivalent grouping without changing the view or native netlist order.
Actual missing/extra bits fail with the cell/views and missing member names.
Hierarchical EDIF page-port aliases are resolved from explicit joined members,
keeping page bus direction and labels separate from symbol/native port order
(0.9.3+).
Automatic Check & Save acquires append access only when needed and reports lock,
check and save failures. Managed views use Cadence batch auto-checkout to avoid
interactive checkout dialogs. It refreshes descendants before final parent snapshots;
missing references and unresolved connectivity remain failures. Symbol views are
never automatically edited or saved. Unsaved but current schematics must still
be saved explicitly.

## Observe completion

With the default `?wait nil`, export functions return a job ID (the native work directory) after preflight and
process launch. This means **started**, not completed. Startup errors raise a
SKILL error and return no ID. One export can run per session; concurrent starts
raise an error.

```skill
rnlExportStatus(job)
; or rnlExportStatus() for the most recent public-API job
cadr(assoc("state" rnlExportStatus(job)))
```

Status and info return association lists of two-element lists with string keys,
for example `(("state" "succeeded") ...)`. Use `cadr(assoc(...))` to read values.
Keep the ID: prior API jobs remain queryable after later jobs and repeated loads
in the same session. IDs are not recovered after Virtuoso restarts; menu/internal
calls are not registered in this API history.

| Status field | Meaning |
| --- | --- |
| `id`, `kind` | Job ID and `"cell"` / `"library"` |
| `state` | `"running"`, `"succeeded"`, `"partial"`, or `"failed"` |
| `phase` | `"cell"` for a single cell; `"cells"` / `"merge"` for a library |
| `exit_code` | `nil` until completion, then worker exit code; partial merges can return 0 |
| `output_directory`, `report` | Output and `export-report.json` / `library-report.json` |
| `work_directory`, `error_file` | Native diagnostics directory and worker `error.txt` path |
| `completed_cells`, `total_cells`, `failed_cells` | Attempt counts; completed includes failed attempts |
| `current_cell` | Current library cell while exporting cells, otherwise `nil` |

Paths identify expected artifacts; a failed job may have no final report.
The output is reserved before worker launch. All exporter work files, native
inputs, scratch and logs stay below `<output>/.rnl/`; the job ID normally names
`<output>/.rnl/work`. Library subjobs remain inside that workspace. Results stay
at the output root and the completion report is written last. Retain `.rnl` when
collecting diagnostics; a failed output must not be mistaken for a finished export.
After success or partial completion, read the report. The library report has
`complete`, `successful_cells` and `failed_cells` including reasons and logs,
and its `warnings` gather those of every cell, each prefixed with its cell.
Conversion success does not mean the circuit was simulated.

For asynchronous polling, return control to Virtuoso between polls so IPC callbacks can run. Bridge callers
should issue separate `execute_skill` calls every few seconds. Do not busy-wait
or sleep in a SKILL loop. On bridge timeout check `rnlExporterInfo()` before
relaunching: a timeout does not cancel an existing export.

`rnlExporterInfo()` returns `api_version` (integer 1), `tool_version`,
`install_directory`, `busy`, and `active_id`. Since 0.9.5 it also returns
`blocking_export: t` and `output_workspace: t` for blocking calls and work files
contained in the output directory, and since 0.10.0 `symbol_libraries: t` for
`?symbolLibraries` and `symbol_only_cells: t` for `?symbolOnlyCells`, and since
0.11.0 `skip_libraries: t` for `?skipLibraries`, `report_masters: t` for the
instances and `masters` of the report and `generated_on_line: t` for
`?generatedOnLine`. Check `report_view_ports: t` for the selected schematic
view and ordered port names in report definitions and library entries
([report fields](export.md#instances-and-masters-in-the-report-0110)). The version alone cannot distinguish
builds with this capability.
The active ID can describe a menu job; then wait for `busy` to clear instead of
querying public job history.

## Blocking export and headless invocation

For normal headless use, prefer the [one-command CLI](headless.md). It generates
the driver and handles results/exit codes; the low-level example below is only
for custom integrations.

Available since 0.9.5. Check
`cadr(assoc("blocking_export" rnlExporterInfo()))` before passing `?wait` to an
existing installation. Defaults and menu behavior remain asynchronous.

```skill
status = rnlExportCell("myLib" "myCell" "~/exports/myCell"
  ?autoCheckSave nil ?wait t)
status = rnlExportLibrary("myLib" "~/exports/myLib"
  ?autoCheckSave nil ?wait t)

; An already-started asynchronous job can also be awaited.
status = rnlExportWait(job)
```

The blocking return value is the same final alist as `rnlExportStatus`, including
`state`, `report` and failure counts. It can be `succeeded`, `partial` or `failed`;
do not treat a non-nil value or `exit_code == 0` as proof of complete success.
Startup/API errors still raise a SKILL error. `rnlExportWait()` defaults to the
last API job; waiting again on a completed job immediately returns its status.

Internally, the wait uses Cadence `ipcWait`, which services IPC completion
handlers while suspending the caller. Library callbacks can therefore advance
through every cell and the final merge. No caller-supplied timer or polling loop
is needed. Native `si`/`edifout` processes run without the parent's MPS session
binding, avoiding a 60-second session-response timeout observed in IC6.1.8 while
the parent waits. Project and license environment variables remain inherited;
the parent environment is unchanged. Blocking calls suspend interactive UI evaluation, so keep the menus
and ordinary bridge calls asynchronous. A bridge timeout does not cancel a
blocking export.

Virtuoso accepts SKILL on standard input. From **Bash**, with the appropriate
Cadence environment loaded and the current directory containing the project's
`cds.lib`, no separate batch `.il` file is required:

```bash
virtuoso -nograph -nocdsinit -log "$PWD/rnl-export.log" <<'SKILL'
let((result state)
  result = errset(progn(
    load("~/tools/rnl-virtuoso/rnl-virtuoso.il")
    rnlExportCell("myLib" "myCell" "~/exports/myCell"
      ?format "spectre" ?autoCheckSave nil ?wait t)
  ) t)
  state = when(result cadr(assoc("state" car(result))))
  exit(cond((state == "succeeded" 0) (state == "partial" 3) (t 2)))
)
SKILL
```

Replace the cell call with `rnlExportLibrary` for a library. The quoted heredoc
prevents shell expansion inside SKILL; names and paths supplied programmatically
still need SKILL string escaping. Avoid concurrent use of the same output/log
paths. A shell `timeout` around the dedicated process can bound a batch run;
this API does not introduce job cancellation.

`-nograph` supplies its own virtual display; a desktop or bridge is unnecessary.
Do not substitute `-nographE`, which expects an existing display. The process
still needs Virtuoso, native exporters, licenses and the project's PDK setup.
It reads saved files, not unsaved edits in another session. `-nocdsinit` skips
startup customizations; explicitly load required project initialization when
needed. Load the environment setup commands from a site launch alias instead of
invoking an alias that already starts an interactive Virtuoso process.

## Output and agent use

Source-library cells are at the output root; foreign cells are under their library
names. Ported cells have no native includes: their caller must load dependencies.
Portless tops include descendants once. Exported child symbols live in their own
subcircuits; omitted children keep local interface symbols. Keep the entire
output directory together. Model references remain external.

Install the repository's `skills/rnl-virtuoso` directory into your agent's skills
directory (Codex: `~/.codex/skills/rnl-virtuoso`). It supports the headless CLI or an
available live-session connection, checks the installation, and requests consent
before installing or upgrading at an agreed location. It requires no other agent
skill or specific bridge client. The skill contains instructions only; the
exporter is obtained separately from the latest suitable upstream release.
