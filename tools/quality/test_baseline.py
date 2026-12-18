import json
import os
import pathlib
import tempfile
import unittest
from unittest.mock import patch

import baseline


class BaselineTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = pathlib.Path(self.temp.name).resolve()
        self.path = self.root / 'sample.go'
        self.scanner = self.root / 'scanner'
        self.scanner.write_text('#!/bin/sh\ncat "$FAKE_SCAN"\n')
        self.scanner.chmod(0o755)
        self.report = self.root / 'report.json'

    def scan(self, text, needle, tool='gosec', message='integer conversion', rule='G115', column_one=False):
        self.path.write_text(text)
        offset = text.index(needle)
        line = text.count('\n', 0, offset) + 1
        column = 1 if column_one else len(text[text.rfind('\n', 0, offset) + 1:offset].encode()) + 1
        if tool == 'gosec':
            issue = {'rule_id': rule, 'file': str(self.path), 'line': str(line),
                     'column': str(column), 'details': message}
        else:
            issue = {'FromLinter': rule, 'Pos': {'Filename': 'sample.go', 'Line': line, 'Column': column},
                     'Text': message}
        self.report.write_text(json.dumps({'Issues': [issue], 'Golang errors': {}}))
        with patch.dict(os.environ, {'FAKE_SCAN': str(self.report)}):
            return baseline.scan(tool, str(self.scanner), self.root)

    def test_same_statement_in_different_functions_is_new(self):
        source = 'package sample\nfunc a() { defer closeThing() }\nfunc b() { defer closeThing() }\n'
        first = self.scan(source, 'defer closeThing', 'golangci-lint', 'unchecked', 'errcheck')
        second = self.scan(source.replace('func a() { defer closeThing() }', 'func a() {}'),
                           'defer closeThing', 'golangci-lint', 'unchecked', 'errcheck')
        self.assertEqual(len(baseline.compare(second, first)[0]), 1)

    def test_identical_expression_in_distinct_branches_is_new(self):
        source = 'package sample\nfunc f(x uint64, b bool) { if b { _ = uint32(x) } else { _ = uint32(x) } }\n'
        first = self.scan(source, 'uint32(')
        changed = source.replace('if b { _ = uint32(x) }', 'if b { }')
        second = self.scan(changed, 'uint32(')
        self.assertNotEqual(first[0]['context'], second[0]['context'])
        self.assertEqual(len(baseline.compare(second, first)[0]), 1)

    def test_duplicate_statements_are_guarded_by_function_body(self):
        source = 'package sample\nfunc f(x uint64) { _ = uint32(x); _ = uint32(x) }\n'
        first = self.scan(source, 'uint32(')
        changed = self.scan(source.replace('func f(x uint64) {', 'func f(x uint64) { println(x);'), 'uint32(')
        self.assertEqual(len(baseline.compare(changed, first)[0]), 1)

    def test_multiline_expression_change_is_new(self):
        source = 'package sample\nfunc f(x uint64) { _ = uint32(\n x,\n) }\n'
        first = self.scan(source, 'uint32(')
        changed = self.scan(source.replace(' x,', ' x + 1,'), 'uint32(')
        self.assertEqual(len(baseline.compare(changed, first)[0]), 1)

    def test_conversion_moved_before_range_check_is_new(self):
        before = 'package sample\nfunc f(x uint64) { if x > 100 { return }; _ = uint32(x) }\n'
        after = 'package sample\nfunc f(x uint64) { _ = uint32(x); if x > 100 { return } }\n'
        old = self.scan(before, 'uint32(')
        new = self.scan(after, 'uint32(')
        self.assertEqual(len(baseline.compare(new, old)[0]), 1)

    def test_security_finding_relocated_by_line_insertion_still_matches(self):
        source = 'package sample\nfunc f(x uint64) { if x > 100 { return }; _ = uint32(x) }\n'
        first = self.scan(source, 'uint32(')
        moved = self.scan(source.replace('func f', '\nfunc f'), 'uint32(')
        self.assertEqual(baseline.compare(moved, first)[0], [])

    def test_nestif_column_one_ignores_unrelated_block_edits(self):
        source = 'package sample\nfunc f(x, y bool) {\n\tif x { if y {} }\n}\n'
        message = '`if x` has complex nested blocks (complexity: 6)'
        old = self.scan(source, 'if x', 'golangci-lint', message, 'nestif', column_one=True)
        after = source.replace('\tif x', '\tprintln("unrelated")\n\tif x')
        new = self.scan(after, 'if x', 'golangci-lint', message, 'nestif', column_one=True)
        self.assertEqual(old[0]['source'], 'x')
        self.assertEqual(baseline.compare(new, old)[0], [])

    def test_nestif_same_line_identical_conditions_fail_closed(self):
        source = 'package sample\nfunc f(x bool) {\n\tif x { if x {} }\n}\n'
        with self.assertRaises(ValueError):
            self.scan(source, 'if x', 'golangci-lint', '`if x` has complex nested blocks (complexity: 5)', 'nestif', column_one=True)

    def test_nestif_column_one_allows_real_body_simplification(self):
        source = 'package sample\nfunc f(x, y, z bool) {\n\tif x { if y { if z {} } }\n}\n'
        old = self.scan(source, 'if x', 'golangci-lint', '`if x` has complex nested blocks (complexity: 6)', 'nestif', column_one=True)
        simplified = source.replace('if x { if y { if z {} } }', 'if x { if y {} }')
        new = self.scan(simplified, 'if x', 'golangci-lint', '`if x` has complex nested blocks (complexity: 5)', 'nestif', column_one=True)
        self.assertEqual(baseline.compare(new, old)[0], [])

    def test_moving_expression_does_not_change_identity(self):
        source = 'package sample\nfunc f(x uint64) { _ = uint32(x) }\n'
        first = self.scan(source, 'uint32(')
        moved = self.scan(source.replace('func f', '\nfunc f'), 'uint32(')
        self.assertEqual(baseline.compare(moved, first)[0], [])

    def test_complexity_improvement_passes_and_increase_fails(self):
        source = 'package sample\nfunc f() {}\n'
        def metric(value):
            return self.scan(source, 'func f', 'golangci-lint',
                             f'cyclomatic complexity {value} of func `f` is high (> 15)', 'gocyclo')
        original = metric(24)
        self.assertEqual(baseline.compare(metric(23), original)[0], [])
        self.assertEqual(len(baseline.compare(metric(25), original)[0]), 1)

    def test_nestif_improvement_passes_and_increase_fails(self):
        source = 'package sample\nfunc f(x bool) { if x { } }\n'
        def metric(value):
            return self.scan(source, 'if x', 'golangci-lint',
                             f'`if x` has complex nested blocks (complexity: {value})', 'nestif')
        original = metric(6)
        self.assertEqual(baseline.compare(metric(5), original)[0], [])
        self.assertEqual(len(baseline.compare(metric(7), original)[0]), 1)

    def test_duplicate_counts_and_multiple_complexity_limits(self):
        record = {'rule': 'gocyclo', 'path': 'x', 'scope': 'f', 'message': 'complexity', 'source': '', 'context': '', 'guard': '', 'metric': 20}
        self.assertEqual(len(baseline.compare([record, record], [record])[0]), 1)
        baseline_records = [dict(record, metric=20), dict(record, metric=10)]
        self.assertEqual(baseline.compare([dict(record, metric=19), dict(record, metric=9)], baseline_records)[0], [])
        self.assertEqual(len(baseline.compare([dict(record, metric=21), dict(record, metric=9)], baseline_records)[0]), 1)

    def test_cgo_generated_path_maps_to_original_source(self):
        self.path.write_text('package sample\nfunc f(x uint64) { _ = uint32(x) }\n')
        with tempfile.TemporaryDirectory() as cache:
            generated = pathlib.Path(cache) / 'cgo.go'
            generated.write_text(f'// Code generated by cmd/cgo; DO NOT EDIT.\n\n//line {self.path}:1:1\n')
            issue = {'rule_id': 'G115', 'file': str(generated), 'line': '2', 'column': '1', 'details': 'conversion'}
            record, request = baseline.finding('gosec', issue, self.root)
            self.assertEqual(record['path'], 'sample.go')
            self.assertEqual(request['Path'], str(self.path))
            generated.write_text('not generated by cgo\n')
            with self.assertRaises(ValueError):
                baseline.finding('gosec', issue, self.root)

    def test_cgo_generated_path_inside_module_maps_to_source(self):
        self.path.write_text('package sample\nfunc f(x uint64) { _ = uint32(x) }\n')
        cache = self.root / '.gocache'
        cache.mkdir()
        generated = cache / 'cgo.go'
        generated.write_text(f'// Code generated by cmd/cgo; DO NOT EDIT.\n\n//line {self.path}:1:1\n')
        issue = {'rule_id': 'G115', 'file': str(generated), 'line': '2', 'column': '1', 'details': 'conversion'}
        record, request = baseline.finding('gosec', issue, self.root)
        self.assertEqual(record['path'], 'sample.go')
        self.assertEqual(request['Path'], str(self.path))

    def test_invalid_location_fails_closed(self):
        source = 'package sample\nfunc f() {}\n'
        self.path.write_text(source)
        self.report.write_text(json.dumps({'Issues': [{'rule_id': 'G115', 'file': str(self.path),
                                                       'line': '99', 'column': '1', 'details': 'conversion'}]}))
        with patch.dict(os.environ, {'FAKE_SCAN': str(self.report)}), self.assertRaises(ValueError):
            baseline.scan('gosec', str(self.scanner), self.root)


if __name__ == '__main__':
    unittest.main()
