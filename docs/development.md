# Development

## Layout

| Path | Purpose |
| --- | --- |
| `rnl-virtuoso.il` | Menu, form, preflight and asynchronous native-export launcher |
| `rnl-library.il` | CIW selection form and sequential library export queue |
| `rnl-api.il` | Public keyword API, optional blocking waits and status history |
| `skills/rnl-virtuoso/` | Agent instructions; exporter/bridge are not bundled |
| `cmd/rnl-virtuoso/headless*.go` | One-command headless launcher, environment config, result/status handling and process lifecycle |
| `cmd/rnl-virtuoso/` | Pure Go backend, parsers, geometry, routing and native job tests |
| `resources/` | Editable package snapshots and orientation corrections |
| `scripts/` | Archive builder and test driver; development tools only |
| `tests/` | Original synthetic fixtures and regression assertions against the Go backend |
| `tests/support/` | Python fixture helpers (EDIF reader, resources, symbol table); never shipped or launched by SKILL |

The backend inherits Virtuoso's environment and invokes its native `si` and
`edifout` tools. Request files are inert S-expressions. Spectre/CDL statements
stay intact; RNL drawing records are added as comments. The converter uses no
third-party Go modules. Native files and logs stay under the reserved output
`.rnl/work/` directory, including failed jobs. Staging stays there too; publication
refuses collisions and writes the completion report after the result files. Native
children receive TMPDIR/TMP/TEMP and CDS_LOG_PATH locations inside the output.

## Checks

```sh
go test ./...
go vet ./...
python scripts/test.py --rnl /path/to/rnl
reuse lint
```

The test driver builds the host test executable and the static Linux executable,
then runs the fixture tests against the Go backend. The former Python reference
backend is retired; its parser cases are Go unit tests. An RNL CLI with bus
bundle symbol support is required for the checker/rendering assertions; use
`--rnl` or `RNL_BIN`. Without it, those assertions are reported as skipped.
Real PDK/design exports are not test fixtures and must not be committed.
Go-only 0.9 regression cases cover EDIF RIPPER member equivalence and bus paths,
noConn on a multi-terminal wire, empty ported schematics, explicit pPar parameters,
native parameter/default preservation during merge, symbol selection without
moving placed pins, ordered view lists, and native errors with a zero process exit.
The read-only SKILL tests also validate view-list parsing and reject invalid inputs.
Three additional Go-only PDK regression tests cover native series/parallel
expansions, boundary mapping and rejection of unexpected branches/members.
They include all eight orientations and model/name labels. Go unit tests also
check expansion delimiters, topology, shared/global terminals and CDF separators.
Go-only library fixtures check native-definition deduplication, conflicting names,
symbol-only cells, portless entries, both formats/file modes, external-cell scope,
per-library external directories, actual cell filenames, inherited child symbols,
flat top-only includes, shared-child diamonds, native context variants and portable
path collisions. Spectre read-in rejects repeated subcircuit definitions (`SFE-3`);
the exporter avoids recursive cell-file includes rather than suppressing that error.
Ported fragments are checked through a fixture caller that loads their exported
dependencies once. A child-symbol edit must update its parent's drawing without
editing the parent; omitted children must retain their local interface symbols.
Annotation fixtures check wire/net ownership, nearest-segment selection, repeated
paths, bus range labels, text placement and note geometry from EDIF and the
read-only `annotations.sx` snapshot. Ownership is checked through `rnl problem`.
Port fixtures check input/output/inout and unknown directions, scalar and bus
ports in all eight orientations, both native formats and replacement theme colors.
Repeated port markers retain each position, orientation and wire attachment;
their native electrical statements must remain unchanged.
Note fixtures also check dashed strokes and compatibility with older snapshots.

To run the fixture assertions separately after building:

```sh
python -m unittest discover -s tests -v
```

The Go binary exposes `--test-json` for the offline test driver. SKILL uses the
normal request-file interface, not the JSON test interface. Linux-only tests
cover atomic publication and refusal of existing files, directories and symlinks.

## Packaging

For the SKILL API, load `tests/skill-api.il` in an idle test Virtuoso and call
`rnlTestPublicAPI()`. It checks rejected inputs, concurrency and synthetic status
transitions without accessing source libraries. `rnlTestBlockingAPI()` additionally
uses real IPC workers to check successful/failed cells, a partial merge, repeat
waits and state cleanup within one SKILL evaluation. Test `?wait t` for both cell
and library export using headless standard input, with source writes disabled.
Also run real cell and library
exports through the bridge, polling in separate calls: check native completion,
partial-library failures, retained earlier job IDs and absence of API dialogs.
The API regression was exercised on IC6.1.8 with a hierarchical cell and its
library. Private source names, hosts and outputs are not shipped as fixtures.

Validate `skills/rnl-virtuoso` with the skill-creator validator. Its installation
branch must require prior consent; compatible existing installs must be reused.
The runtime archive ships `rnl-api.il` and its docs, not agent skills or a bridge.

```sh
python scripts/package.py dist/rnl-virtuoso-0.11.0-linux-amd64.tar.gz
```

Use `--go /path/to/go` or `--backend /path/to/prebuilt-linux-executable` if needed.
The builder selects `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1`, checks the
ELF architecture/static linkage and writes executable permissions into the tar.
The archive excludes Python, Go source code and temporary files. Existing archives
and export directories are never overwritten.

The same run writes, beside the archive, `rnl-virtuoso-skill.zip`: the files of
`skills/rnl-virtuoso` under one folder `rnl-virtuoso/`, with `LICENSE` and
`LICENSES/MIT.txt`. The archive and the zip each get a `.sha256` file in the
format of `sha256sum`. Upload all four to the release.

Both archives are reproducible: packaging one commit twice gives the same bytes.
Their entries carry no owner and one time, and the archive's gzip header carries
that time and no file name. The time is `SOURCE_DATE_EPOCH` if set, otherwise the
commit time of `HEAD` when the sources are their own git checkout, otherwise
1980-01-01. A tree exported with `git archive` has no history, so set
`SOURCE_DATE_EPOCH` to its commit time, for example
`SOURCE_DATE_EPOCH=$(git log -1 --format=%ct v0.11.0)`. The backend that the
script builds depends only on the sources and the Go release (`-trimpath`, no VCS
stamp).

The release binary was tested with Go 1.27.3. Its [Linux kernel baseline is 3.2](https://go.dev/wiki/MinimumRequirements);
older kernels and other architectures are not validated. Cadence's own OS and
license requirements remain separate from the converter's requirements.

Selection-box regressions cover multiple native rectangles, source/corner ordering,
geometry mode, empty source selections, malformed snapshots, root symbols and
library captures. RNL model checks cover both modes in all eight orientations,
keep pin positions and exclude text from graphic extents.


The headless CLI uses the installed SKILL API with `?wait t`; it writes a generated
driver only inside its new log directory. Its tests cover config overrides,
SKILL string quoting, successful/partial/failed/missing/inconsistent final status,
timeout process-group cleanup, C shell setup paths with shell metacharacters,
project-directory restoration and refusal to overwrite output. Process integration
tests run on Linux (and require `/bin/csh` for the environment setup case); Windows
runs the platform-independent cases. Run the compiled Linux test executable from
`cmd/rnl-virtuoso` relative to the resource directory, as the existing tests expect.
Use a temporary user config and read-only source options in real CLI regressions.
