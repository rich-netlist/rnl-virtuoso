package main

import "strings"

// stopViews are the views at which the native netlister stops descending, as
// the front end gives them to si.
func stopViews(dialect string) stringSet {
	if dialect == "cdl" {
		return stringSet{"auCdl": true}
	}
	return stringSet{"spectre": true, "veriloga": true, "veriloga_ans": true}
}

// nativeLeaves finds the circuits that the native netlister wrote from a cell's
// stop view rather than from a schematic, such as the .SUBCKT that a PDK's auCdl
// view gives each device. Such a circuit has no schematic to draw: it is kept
// as the netlister wrote it, and the instances that call it are leaves.
//
// A circuit is one when the cell it stands for was netlisted through a stop
// view. With the netlister's library and cell comments, those name the cell; a
// circuit inserted without them, after the comments of another cell, is found
// by its name among the cells netlisted through a stop view, which must give
// one cell.
func nativeLeaves(blocks map[string]*block, keys []string, topkey string, rows map[cellKey]orderEntry, dialect string) map[string]cellKey {
	stops := stopViews(dialect)
	leaves := map[string]cellKey{}
	for _, key := range keys {
		b := blocks[key]
		if key == topkey || b == nil {
			continue
		}
		if b.Cell != "" {
			if r, ok := rows[cellKey{b.Library, b.Cell}]; ok && stops[r.View] {
				leaves[key] = cellKey{b.Library, b.Cell}
			}
			continue
		}
		found := map[cellKey]bool{}
		for k, r := range rows {
			if stops[r.View] && (r.Cell == b.Name || dialect == "cdl" && strings.EqualFold(r.Cell, b.Name)) {
				found[k] = true
			}
		}
		if len(found) == 1 {
			for k := range found {
				leaves[key] = k
			}
		}
	}
	return leaves
}
