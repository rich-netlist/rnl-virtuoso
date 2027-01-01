; Run rnlTestPublicAPI() in an idle Virtuoso with the plugin loaded.
; No libraries are created or changed. Synthetic jobs test status transitions;
; real native export/IPC completion is checked separately in Virtuoso.
procedure(rnlTestAPIAssert(condition message)
  unless(condition error("RNL API test: %s\n" message))
)

procedure(rnlTestAPIValue(key status)
  cadr(assoc(key status))
)

procedure(rnlTestPublicAPI()
  unless(!rnlActiveJob && !rnlActiveBatch error("Run API tests only when idle.\n"))
  let((rnlAPIJobs rnlLastExportId job id status batch)
    rnlAPIJobs = makeTable('rnlTestAPIJobs nil)
    rnlLastExportId = nil
    rnlTestAPIAssert(rnlTestAPIValue("api_version" rnlExporterInfo()) == 1 "API version")
    rnlTestAPIAssert(rnlTestAPIValue("report_view_ports" rnlExporterInfo()) == t "report view and ports capability")
    rnlTestAPIAssert(rnlTestAPIValue("generated_on_line" rnlExporterInfo()) == t "generatedOnLine capability")
    foreach(expression list(
        'rnlExportStatus("missing")
        'rnlExportStatus()
        'rnlExportWait("missing")
        'rnlExportCell("lib" "cell" "/tmp/unused" ?wait "true")
        'rnlExportLibrary("lib" "/tmp/unused" ?wait 0)
        'rnlExportCell("lib" "cell" "/tmp/unused" ?generatedOnLine "no")
        'rnlExportLibrary("lib" "/tmp/unused" ?generatedOnLine 0)
        'rnlExportCell("" "cell" "/tmp/unused")
        'rnlExportCell("lib" "" "/tmp/unused")
        'rnlExportCell("lib" "cell" "")
        'rnlExportCell("lib" "cell" "/tmp/unused" ?format "invalid")
        'rnlExportCell("lib" "cell" "/tmp/unused" ?fileMode "invalid")
        'rnlExportCell("lib" "cell" "/tmp/unused" ?scale 0)
        'rnlExportCell("lib" "cell" "/tmp/unused" ?scale "10")
        'rnlExportCell("lib" "cell" "/tmp/unused" ?hierarchy "nil")
        'rnlExportCell("lib" "cell" "/tmp/unused" ?external 0)
        'rnlExportCell("lib" "cell" "/tmp/unused" ?exportSelectionBox "false")
        'rnlExportLibrary("lib" "/tmp/unused" ?exportSelectionBox 0)
        'rnlExportCell("lib" "cell" "/tmp/unused" ?autoCheckSave "false")
        'rnlExportLibrary("lib" "/tmp/unused" ?autoCheckSave 0)
        'rnlExportCell("lib" "cell" "/tmp/unused" ?exportSymbols nil)
        'rnlExportLibrary("lib" "/tmp/unused" ?symbolOnlyCells "files")
        'rnlExportLibrary("lib" "/tmp/unused" ?symbolPackageName "Bad Name" ?symbolOnlyCells "package")
        'rnlExportLibrary("lib" "/tmp/unused" ?symbolPackageName "pdk-x")
        'rnlExportCell("lib" "cell" "/tmp/unused" ?schematicViews "")
        'rnlExportCell("lib" "cell" "/tmp/unused" ?symbolViews "../symbol")
        'rnlExportCell("lib" "cell" "/tmp")
        'rnlExportLibrary("lib" "/tmp/unused" ?external "false")
        'rnlExportLibrary("lib" "/tmp"))
      rnlTestAPIAssert(!errset(eval(expression) nil) sprintf(nil "accepted invalid request %L" expression)))
    rnlTestAPIAssert(!rnlLastExportId && !rnlActiveJob && !rnlActiveBatch "invalid starts left a job")
    rnlTestAPIAssert(equal(rnlViewList(" schematic_ideal  schematic schematic_ideal " "test")
      list("schematic_ideal" "schematic")) "view order or deduplication")
    ; Skipped libraries: names in order, once each; the exported library and
    ; other values than names are refused; an undefined one has no directory.
    rnlTestAPIAssert(equal(mapcar('car rnlSkipLibraryList(" rnl_skip_b  rnl_skip_a rnl_skip_b " "lib"))
      list("rnl_skip_b" "rnl_skip_a")) "skipped library order or deduplication")
    rnlTestAPIAssert(cadr(car(rnlSkipLibraryList(list("rnl_skip_undefined") "lib"))) == "" "undefined skipped library has a directory")
    rnlTestAPIAssert(!rnlSkipLibraryList(nil "lib") "empty skip list")
    foreach(value list(list("lib") "other lib" list(1) list("") 7)
      rnlTestAPIAssert(!errset(rnlSkipLibraryList(value "lib") nil) sprintf(nil "accepted skip list %L" value)))

    rnlTestAPIAssert(rnlOutputPath("/rnl-api-validation-output") == "/rnl-api-validation-output" "valid native output path rejected")
    foreach(path list("/tmp/space path" "/tmp/a;b" "/tmp/a$b")
      rnlTestAPIAssert(!errset(rnlOutputPath(path) nil) "unsafe native output path accepted"))
    rnlTestTerminalInterfaces()
    id = "/tmp/rnl-api-test-cell"
    job = list(nil 'directory id 'destination "/tmp/result")
    rnlAPITrack(id "cell" job)
    status = rnlExportStatus()
    rnlTestAPIAssert(rnlTestAPIValue("state" status) == "running" "new job state")
    rnlTestAPIAssert(rnlTestAPIValue("completed_cells" status) == 0 "new job progress")
    job->status = 0
    rnlTestAPIAssert(rnlTestAPIValue("state" rnlExportStatus(id)) == "succeeded" "zero status")
    job->status = 2
    rnlTestAPIAssert(rnlTestAPIValue("state" rnlExportStatus(id)) == "failed" "nonzero status")
    rnlTestAPIAssert(rnlTestAPIValue("failed_cells" rnlExportStatus(id)) == 1 "failed count")

    batch = list(nil 'directory "/tmp/rnl-api-test-library" 'destination "/tmp/library"
      'phase "cells" 'count 2 'total 3 'currentTask list("cell2" "schematic"))
    rnlAPITrack(batch->directory "library" batch)
    status = rnlExportStatus()
    rnlTestAPIAssert(rnlTestAPIValue("completed_cells" status) == 1 "batch progress")
    rnlTestAPIAssert(rnlTestAPIValue("current_cell" status) == "cell2" "batch current cell")
    batch->phase = "merge"
    rnlTestAPIAssert(rnlTestAPIValue("completed_cells" rnlExportStatus()) == 3 "merge progress")
    rnlTestAPIAssert(!rnlTestAPIValue("current_cell" rnlExportStatus()) "merge has no current cell")
    batch->status = 0
    rnlTestAPIAssert(rnlTestAPIValue("state" rnlExportStatus()) == "succeeded" "batch success")
    batch->failures = list(list("cell1" "schematic" "export" "reason" "/tmp/log"))
    rnlTestAPIAssert(rnlTestAPIValue("state" rnlExportStatus()) == "partial" "partial is not success")
    batch->status = 2
    rnlTestAPIAssert(rnlTestAPIValue("state" rnlExportStatus()) == "failed" "merge failure wins")
    rnlTestAPIAssert(rnlTestAPIValue("id" rnlExportStatus(id)) == id "prior job retained")
    let((rnlActiveJob)
      rnlActiveJob = job
      rnlTestAPIAssert(rnlTestAPIValue("busy" rnlExporterInfo()) "busy info")
      rnlTestAPIAssert(!errset(rnlExportCell("lib" "cell" "/tmp/unused") nil) "concurrent cell allowed")
      rnlTestAPIAssert(!errset(rnlExportLibrary("lib" "/tmp/unused") nil) "concurrent library allowed"))
    t
  )
)

; No source cellviews are opened or saved. Use Virtuoso's member-name parser.
procedure(rnlTestTerminalInterfaces()
  let((names before)
    names = list("FRAME<0:15>" "REPET<1:17>" "GND")
    before = copy(names)
    rnlTestAPIAssert(!rnlMissingTerminals(names list("GND" "REPET<17:1>" "FRAME<15:0>"))
      "reversed bus range rejected")
    rnlTestAPIAssert(equal(names before) "comparison mutated source order")
    rnlTestAPIAssert(!rnlMissingTerminals(list("A<0:3>") list("A<3>" "A<1>" "A<0>" "A<2>"))
      "equivalent split interface rejected")
    rnlTestAPIAssert(equal(rnlMissingTerminals(list("A<3:0>") list("A<2:0>")) list("A<3>"))
      "missing bus bit accepted")
    rnlTestAPIAssert(equal(rnlMissingTerminals(list("P") list("p")) list("P"))
      "terminal case folded")
    t
  )
)

; Real IPC completion within a single SKILL call; no design files are touched.
procedure(rnlTestBlockingAPI()
  unless(!rnlActiveJob && !rnlActiveBatch error("Run API tests only when idle.\n"))
  let((rnlAPIJobs rnlLastExportId rnlActiveJob rnlActiveBatch job batch status)
    rnlAPIJobs = makeTable('rnlTestBlockingJobs nil)
    rnlTestAPIAssert(rnlTestAPIValue("blocking_export" rnlExporterInfo()) "blocking capability")
    foreach(command list("/bin/sleep 1" "/bin/false")
      job = list(nil 'directory "/tmp/rnl-api-test-worker" 'destination "/tmp/rnl-api-test-output"
        'entry "test.scs" 'notify nil)
      rnlAPITrack(job->directory "cell" job)
      rnlActiveJob = job
      job->process = ipcBeginProcess(command "" 'rnlProcessOutput 'rnlProcessOutput 'rnlProcessDone)
      status = rnlExportWait()
      rnlTestAPIAssert(rnlTestAPIValue("state" status) ==
        if(command == "/bin/false" then "failed" else "succeeded") "blocking worker status")
      rnlTestAPIAssert(equal(status rnlExportWait(job->directory)) "completed job changed on repeat wait")
      rnlTestAPIAssert(!rnlActiveJob "blocking worker left active job")
    )
    batch = list(nil 'directory "/tmp/rnl-api-test-merge" 'destination "/tmp/rnl-api-test-library-output"
      'phase "merge" 'count 1 'total 1 'notify nil
      'failures list(list("badCell" "schematic" "preflight" "test" "/tmp/test")))
    job = list(nil 'directory batch->directory 'destination batch->destination)
    rnlAPITrack(batch->directory "library" batch)
    rnlActiveBatch = batch
    rnlActiveJob = job
    job->process = ipcBeginProcess("/bin/sleep 1" "" 'rnlProcessOutput 'rnlProcessOutput 'rnlProcessDone)
    status = rnlExportWait()
    rnlTestAPIAssert(rnlTestAPIValue("state" status) == "partial" "partial merge treated as success")
    rnlTestAPIAssert(rnlTestAPIValue("failed_cells" status) == 1 "partial failed count")
    rnlTestAPIAssert(!rnlActiveJob && !rnlActiveBatch "partial merge left active job")
    t
  )
)
