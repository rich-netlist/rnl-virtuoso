import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT/'tests/support'))
from rnl_export import ExportError, edif, resources
from rnl_export.symbols import package_pins
from fixtures import drawing, netlist, spectre_netlist, primitive_drawing, ports
from go_backend import convert, symbol_definition, orientation_api as orientation

PACKAGE = resources.read('eda-symbol.rnl')
# Terminal names of the package symbols with named pins, in node order.
TERMINALS = json.loads(resources.read('eda-symbol.virtuoso.json'))['terminals']


def node_pins(pins, symbol, count):
    """Package pins of a symbol in node order, named or positional."""
    names = TERMINALS.get(symbol) or [str(i) for i in range(1, count+1)]
    return [pins[n] for n in names[:count]]
BINARY = Path(os.environ.get('RNL_BIN', str(ROOT/'target'/('rnl.exe' if os.name == 'nt' else 'rnl'))))


class SymbolTests(unittest.TestCase):
    def dump(self, files, title=None, entry='top.scs'):
        if not BINARY.is_file():
            self.skipTest('Build rnl-cli or set RNL_BIN')
        with tempfile.TemporaryDirectory() as directory:
            for name, text in files.items():
                (Path(directory)/name).write_text(text, encoding='utf-8')
            process = subprocess.run([str(BINARY), 'dump', str(Path(directory)/entry)], text=True, encoding='utf-8', capture_output=True)
            self.assertEqual(process.returncode, 0, process.stdout+process.stderr)
            result = json.loads(process.stdout)
            self.assertFalse([d for d in result['diagnostics'] if d['severity'] in ('error', 'warning')], result['diagnostics'])
            return next(level for level in result['levels'] if level['title'] == title) if title else result['levels'][0]
    def test_spectre_instance_letters_do_not_override_cell_symbols(self):
        files, _ = convert(spectre_netlist(), drawing(), {('analogLib', 'res'): ['PLUS', 'MINUS']}, PACKAGE, 'top', dialect='spectre')
        level = self.dump(files, 'top')
        item = next(i for i in level['items'] if i['id'] == '#I0')
        symbol = level['symbols'][item['symbol']]
        self.assertNotEqual(symbol['name'], '$CURRENT_SOURCE')
        self.assertEqual(len(symbol['pins']), 2)
        # The letter rules act only on SPICE sections (RNL 0.4, 2.8).
        spice = files['eda-symbol.rnl'].index('@RNL(language="spice")')
        self.assertGreater(files['eda-symbol.rnl'].index('@SELECT-INSTANCE(name="I*"'), spice)
        source, _ = primitive_drawing('idc', [(0, 3), (0, -3)], 'R0')
        source = source.replace('X0', 'I0')
        native = '// Library name: work\n// Cell name: top\nI0 (N1 N2) isource dc=1u\n'
        files, _ = convert(native, source, {('analogLib', 'idc'): ['PLUS', 'MINUS']}, PACKAGE, 'top', dialect='spectre')
        level = self.dump(files)
        item = next(i for i in level['items'] if i['id'] == '#I0')
        self.assertEqual(level['symbols'][item['symbol']]['name'], '$CURRENT_SOURCE')

    def test_custom_symbols_have_pins_without_pin_artwork_or_style(self):
        cell = edif.read(drawing())['work', 'leaf']
        text = symbol_definition(cell, '%test', {'a': 1, 'b': 2}, 10, [])
        self.assertEqual(text.count('@PIN('), 2)
        self.assertEqual(text.count('@RECTANGLE'), 1)  # Only the original body.
        for forbidden in ('#ff0000', 'width=0.8', 'direction=', 'linecolor=', 'fillcolor=', 'textcolor=', 'linewidth=', 'linestyle=', '@SET-STYLE'):
            self.assertNotIn(forbidden, text)
    def test_selection_box_modes_keep_native_union_or_graphic_extent(self):
        native = '// Fixture\n// Library name: work\n// Cell name: top\nX0 (N1 N2) resistor r=1k\n'
        snapshot = '(("analogLib" "custom_bounds" "symbol" 160 (((-0.0625 -0.15625) (0.0625 -0.125)) ((-0.0625 0.125) (0.0625 0.15625)))))'
        for frame in edif.MATRICES:
            for enabled in (True, False):
                with self.subTest(frame=frame, exportSelectionBox=enabled):
                    source, expected_pins = primitive_drawing('custom_bounds', [(0, 3), (0, -3)], frame)
                    source = source.replace('(symbol ', '(symbol (boundingBox (rectangle (pt -10 -25) (pt 10 -20))) (figure device (rectangle (pt -20 -30) (pt 20 30))) (commentGraphics (annotate (stringDisplay "far label" (display (origin (pt 1000 1000)))))) ', 1)
                    files, report = convert(native, source, {('analogLib', 'custom_bounds'): ['P1', 'P2']}, PACKAGE, 'top', dialect='spectre', export_selection_box=enabled, selection_boxes=snapshot)
                    self.assertEqual(report['export_selection_box'], enabled)
                    level = self.dump(files)
                    item = next(i for i in level['items'] if i['id'] == '#X0')
                    symbol = level['symbols'][item['symbol']]
                    self.assertEqual(symbol['box'], [-1, -2.5, 1, 2.5] if enabled else [-2, -3, 2, 3])
                    for pin, expected in zip(symbol['pins'], expected_pins):
                        self.assertEqual(edif.transform(pin['pos'], item['orient'], item['at']), expected)

    def test_configuration_covers_changed_symbols_and_rejects_bad_rules(self):
        rules = orientation.load_rules()
        self.assertEqual(len(rules), 15)
        self.assertTrue(set(rules).issubset(package_pins(PACKAGE)))
        bad = json.loads(resources.read('eda-symbol.virtuoso.json'))
        bad['symbols']['ZENER_DIODE']['package_to_source'] = 'guessed-rotation'
        with self.assertRaisesRegex(ExportError, 'Invalid package orientation'):
            orientation.load_rules(json.dumps(bad))

    def test_standard_diodes_and_relays_keep_world_pin_positions(self):
        # Literal source pin coordinates: diode anode at top, relay contacts at left.
        cases = [('diode', [(0, 3), (0, -3)], 'diode', 'DIODE'),
                 ('switch', [(-2, 3), (-2, -3), (2, 3), (2, -3)], 'relay', 'VOLTAGE_CONTROLLED_SWITCH')]
        for cell, pins, model, symbol in cases:
            for orient in edif.MATRICES:
                with self.subTest(cell=cell, orientation=orient):
                    drawing_text, expected = primitive_drawing(cell, pins, orient)
                    native = '// Fixture\n// Library name: work\n// Cell name: top\nX0 ('+' '.join('N%d' % i for i in range(1, len(pins)+1))+') '+model+'\n'
                    files, _ = convert(native, drawing_text, {('analogLib', cell): ports(cell, len(pins))}, PACKAGE, 'top', dialect='spectre')
                    level = self.dump(files)
                    instance = next(i for i in level['items'] if i['id'] == '#X0')
                    view = level['symbols'][instance['symbol']]
                    self.assertEqual(view['name'], '$'+symbol)
                    actual = {}
                    for pin in view['pins']:
                        actual[pin['terminals'][0]] = edif.transform(pin['pos'], instance['orient'], instance['at'])
                    # The dump names each pin by the instance terminal it binds.
                    for i, point in enumerate(expected, 1):
                        self.assertEqual(actual[str(i)], point)
                    # Exact pin alignment needs only the original stubs, no repair leads.
                    self.assertEqual(files['top.scs'].count('@WIRE('), len(pins))

    def test_nonrigid_pin_relocations_connect_to_current_terminal(self):
        rules = orientation.load_rules()
        pins = package_pins(PACKAGE)['TRANSMISSION_LINE']
        old = [(-4, 3), (-4, -3), (4, 3), (4, -3)]
        new = node_pins(pins, 'TRANSMISSION_LINE', 4)
        xy, orient = orientation.place('TRANSMISSION_LINE', old, new, 'MY', (20, -10), rules)
        # Signal terminals stay put; wire endpoints follow displaced references.
        for i in (0, 2):
            self.assertEqual(edif.transform(new[i], orient, xy), edif.transform(old[i], 'MY', (20, -10)))
        self.assertNotEqual(edif.transform(new[1], orient, xy), edif.transform(old[1], 'MY', (20, -10)))
        source, expected = primitive_drawing('test_tline', old, 'MY')
        files, _ = convert('// Fixture\n// Library name: work\n// Cell name: top\nX0 (N1 N2 N3 N4) tline\n', source, {('analogLib', 'test_tline'): ['P1', 'P2', 'P3', 'P4']}, PACKAGE, 'top', dialect='spectre',
                           extra_cells=[('analogLib', 'test_tline', 'TRANSMISSION_LINE')])
        self.dump(files)
        self.assertEqual(files['top.scs'].count('@WIRE('), 4)
        self.assertRegex(files['top.scs'], r'&"N2" @WIRE\(mode="straight"\) \{#"X0":2 ')
        self.assertRegex(files['top.scs'], r'&"N4" @WIRE\(mode="straight"\) \{#"X0":4 ')

    def test_rigid_package_changes_have_correct_compensation_in_all_frames(self):
        # Coordinates of the actual legacy package, independent of the code under test.
        old_pins = {
            'DIODE': [(0, 3), (0, -3)], 'ZENER_DIODE': [(0, -3), (0, 3)], 'SCHOTTKY': [(0, 3), (0, -3)],
            'SWITCH': [(3, 0), (-3, 0)], 'CLOSED_SWITCH': [(3, 0), (-3, 0)],
            'SP2TSWITCH': [(3, 1), (-3, 2), (-3, -1)],
            'SP3TSWITCH': [(4, 0), (-4, 2), (-4, 0), (-4, -2)],
            'SP4TSWITCH': [(4, 0), (-4, 3), (-4, 1), (-4, -1), (-4, -3)],
            'VOLTAGE_CONTROLLED_SWITCH': [(-2, 3), (-2, -3), (2, 3), (2, -3)],
            'TRANSFORMER': [(-2, 3), (-2, -3), (2, 3), (2, -3)],
        }
        rules, pins = orientation.load_rules(), package_pins(PACKAGE)
        for name, old in old_pins.items():
            new = node_pins(pins[name], name, len(old))
            for frame in edif.MATRICES:
                with self.subTest(symbol=name, frame=frame):
                    origin, result = orientation.place(name, old, new, frame, (20, -10), rules)
                    self.assertEqual(origin, (20, -10))
                    self.assertEqual([edif.transform(p, result, origin) for p in new], [edif.transform(p, frame, (20, -10)) for p in old])

    def test_symbol_and_style_packages_are_referenced_separately(self):
        files, _ = convert(netlist(), drawing(), {('analogLib', 'res'): ['PLUS', 'MINUS']}, PACKAGE, 'top')
        self.assertIn('@VERSION("0.4")', files['top.sp'])
        self.assertIn('@USE-PACKAGE(name="rnl-std-all", version="0.4")', files['top.sp'])
        self.assertIn('@USE-PACKAGE(name="rnl-std-fill") {}', files['top.sp'])
        self.assertIn('@USE-PACKAGE(name="eda-symbol", version="0.2", path="eda-symbol.rnl")', files['top.sp'])
        self.assertIn('@USE-PACKAGE(name="eda-style", version="0.2", path="eda-style.rnl")', files['top.sp'])
        self.assertIn('#"RR0" @SET-SYMBOL(terminals=["p", "n"]) $RESISTOR', files['top.sp'])
        self.assertEqual(files['eda-symbol.rnl'], PACKAGE)
        self.assertNotIn('@DEFINE-SYMBOL', files['eda-style.rnl'])

    def test_custom_symbol_accepts_an_external_style(self):
        # Use a source master without a standard mapping so its symbol is exported.
        drawing_text, _ = primitive_drawing('custom_test', [(0, 3), (0, -3)], 'R0')
        native = '// Fixture\n// Library name: work\n// Cell name: top\nX0 (N1 N2) resistor r=1k\n'
        files, _ = convert(native, drawing_text, {('analogLib', 'custom_test'): ['P1', 'P2']}, PACKAGE, 'top', dialect='spectre')
        files['top.scs'] = re.sub(r'^//\s*@USE-PACKAGE\(name="eda-style".*\n', '', files['top.scs'], flags=re.M)
        files['top.scs'] += '// @RNL { $ALT = @DEFINE-STYLE(linecolor="#123456", linewidth=2) {}; # @SELECT-INSTANCE => @SET-STYLE $ALT }\n'
        level = self.dump(files)
        item = next(i for i in level['items'] if i['id'] == '#X0')
        self.assertEqual(item['style']['linecolor'], '#123456')
        self.assertEqual(item['style']['linewidth'], 2)
        self.assertTrue(all(p['dir'] is None for p in level['symbols'][item['symbol']]['pins']))

    def test_archive_contains_both_libraries_and_editable_orientation_table(self):
        with tempfile.TemporaryDirectory() as directory:
            archive = Path(directory)/'plugin.tar.gz'
            backend = os.environ.get('RNL_EXPORT_LINUX_BIN', str(ROOT/'target/rnl-virtuoso-linux-amd64'))
            result = subprocess.run([sys.executable, str(ROOT/'scripts/package.py'), str(archive), '--backend', backend], text=True, capture_output=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            with tarfile.open(archive) as bundle:
                names = bundle.getnames()
                self.assertIn('rnl-virtuoso/bin/rnl-virtuoso', names)
                self.assertEqual(bundle.getmember('rnl-virtuoso/bin/rnl-virtuoso').mode, 0o755)
                self.assertFalse(any(name.endswith('.py') for name in names))
                for name in ('eda-symbol.rnl', 'eda-symbol.virtuoso.json', 'eda-style.rnl'):
                    self.assertIn('rnl-virtuoso/resources/'+name, names)
                for name in ('LICENSE', 'LICENSES/MIT.txt', 'LICENSES/CC0-1.0.txt', 'LICENSES/BSD-3-Clause.txt', 'Go-LICENSE.txt'):
                    self.assertIn('rnl-virtuoso/'+name, names)

    def test_package_writes_the_skill_zip_and_checksums(self):
        backend = os.environ.get('RNL_EXPORT_LINUX_BIN', str(ROOT/'target/rnl-virtuoso-linux-amd64'))
        skill = ROOT/'skills/rnl-virtuoso'
        expected = sorted(['rnl-virtuoso/'+p.relative_to(skill).as_posix() for p in skill.rglob('*') if p.is_file()]
                          + ['rnl-virtuoso/LICENSE', 'rnl-virtuoso/LICENSES/MIT.txt'])
        env = {k: v for k, v in os.environ.items() if k != 'SOURCE_DATE_EPOCH'}
        zips = []
        with tempfile.TemporaryDirectory() as directory:
            for run in ('a', 'b'):
                archive = Path(directory)/run/'plugin.tar.gz'
                result = subprocess.run([sys.executable, str(ROOT/'scripts/package.py'), str(archive), '--backend', backend],
                                        text=True, capture_output=True, env=env)
                self.assertEqual(result.returncode, 0, result.stderr)
                skill_zip = archive.with_name('rnl-virtuoso-skill.zip')
                for path in (archive, skill_zip):
                    line = path.with_name(path.name + '.sha256').read_text(encoding='utf-8')
                    self.assertEqual(line, hashlib.sha256(path.read_bytes()).hexdigest() + '  ' + path.name + '\n')
                with zipfile.ZipFile(skill_zip) as bundle:
                    self.assertEqual(sorted(bundle.namelist()), expected)
                    self.assertEqual(bundle.read('rnl-virtuoso/SKILL.md'), (skill/'SKILL.md').read_bytes())
                    self.assertEqual(len({i.date_time for i in bundle.infolist()}), 1)
                    self.assertEqual({i.external_attr >> 16 for i in bundle.infolist()}, {0o100644})
                zips.append(skill_zip.read_bytes())
                # A second run into the same directory overwrites nothing.
                again = subprocess.run([sys.executable, str(ROOT/'scripts/package.py'), str(archive), '--backend', backend],
                                       text=True, capture_output=True, env=env)
                self.assertNotEqual(again.returncode, 0)
                self.assertEqual(skill_zip.read_bytes(), zips[-1])
        self.assertEqual(zips[0], zips[1])

    def test_packaging_one_commit_twice_gives_the_same_bytes(self):
        backend = Path(os.environ.get('RNL_EXPORT_LINUX_BIN', str(ROOT/'target/rnl-virtuoso-linux-amd64')))
        epoch = 1700000000
        env = dict(os.environ, SOURCE_DATE_EPOCH=str(epoch))
        digests = []
        with tempfile.TemporaryDirectory() as directory:
            for run, mtime in (('a', 1000000000), ('b', 1200000000)):
                # The backend's own file time differs between the runs.
                copy = Path(directory)/f'backend-{run}'
                copy.write_bytes(backend.read_bytes())
                os.utime(copy, (mtime, mtime))
                archive = Path(directory)/run/'plugin.tar.gz'
                result = subprocess.run([sys.executable, str(ROOT/'scripts/package.py'), str(archive), '--backend', str(copy)],
                                        text=True, capture_output=True, env=env)
                self.assertEqual(result.returncode, 0, result.stderr)
                raw = archive.read_bytes()
                # The gzip header has the source time and no file name.
                self.assertEqual(int.from_bytes(raw[4:8], 'little'), epoch)
                self.assertEqual(raw[3] & 0x08, 0)
                with tarfile.open(archive) as tar:
                    members = tar.getmembers()
                    self.assertEqual({(m.mtime, m.uid, m.gid, m.uname, m.gname) for m in members}, {(epoch, 0, 0, '', '')})
                    self.assertEqual(tar.extractfile('rnl-virtuoso/bin/rnl-virtuoso').read(), backend.read_bytes())
                with zipfile.ZipFile(archive.with_name('rnl-virtuoso-skill.zip')) as bundle:
                    self.assertEqual({i.date_time for i in bundle.infolist()}, {(2023, 11, 14, 22, 13, 20)})
                digests.append(hashlib.sha256(raw).hexdigest())
        self.assertEqual(digests[0], digests[1])


if __name__ == '__main__':
    unittest.main()
