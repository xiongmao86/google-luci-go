#!/usr/bin/env python3
# Copyright 2023 The LUCI Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

import os
import string
import subprocess
import sys


SCRIPTS_DIR = os.path.dirname(os.path.abspath(__file__))
LINTABLE_LIST = '.go-lintable'


def main(args):
  if not args:
    root = os.path.dirname(SCRIPTS_DIR)
  elif len(args) == 1:
    root = args[0]
  else:
    print('Want at most 1 argument: a path to a repository root')
    return 1

  os.chdir(root)

  # Discover all checked-in directories with *.go files.
  out = subprocess.run(
      ['git', 'ls-files', '.'], check=True, capture_output=True, text=True)
  go_dirs = sorted(set(
      (os.path.dirname(f) or '.') for f in out.stdout.splitlines()
      if f.endswith('.go')
  ))

  # We don't want a root linter config, since it will override all other
  # configs. It means root *.go files will be unlinted. This is fine, there's
  # only one.
  if '.' in go_dirs:
    go_dirs.remove('.')

  # Read the list of directories that should have a linter config.
  try:
    lint_roots = read_go_lintable(LINTABLE_LIST)
  except (ValueError, OSError) as exc:
    print('Bad %s: %s' % (LINTABLE_LIST, exc), file=sys.stderr)
    return 1

  # For every directory with a Go file, find what linted directories contain it.
  covered_by = {}
  for dirname in go_dirs:
    covered_by[dirname] = [
        root for (root, _) in lint_roots
        if dirname == root or dirname.startswith(root + os.path.sep)
    ]

  # All directories should be covered by at least one linter config.
  uncovered = [
      path for (path, coverage) in covered_by.items()
      if not coverage
  ]
  if uncovered:
    print('These paths are not covered by any linter config:', file=sys.stderr)
    for path in uncovered:
      print('  %s' % path, file=sys.stderr)
    print('Modify %s to cover them.' % LINTABLE_LIST, file=sys.stderr)
    return 1

  # All directories should be covered by at most one config. Otherwise
  # golangci-lint may get confused and pick wrong config.
  dups = False
  for (path, coverage) in covered_by.items():
    if coverage and len(coverage) != 1:
      dups = True
      print(
          'Path %s is covered by several linter configs: %s' % (path, coverage),
          file=sys.stderr)
  if dups:
    print(
        'Modify %s to make sure there are no intersections.' % LINTABLE_LIST,
        file=sys.stderr)
    return 1

  # Actually generate all configs in requested lint_roots.
  templates = {}
  for (root, template) in lint_roots:
    body = templates.get(template)
    if body is None:
      try:
        body = read_template(template)
      except (ValueError, OSError) as exc:
        print('Bad template %s: %s' % (template, exc), file=sys.stderr)
        return 1
      templates[template] = body
    with open(os.path.join(root, '.golangci.yml'), 'w') as f:
      f.write(body.substitute(root=root))


def read_go_lintable(path):
  """Produces a list of pairs `[(path, template)]`."""
  with open(path, 'rt') as f:
    template = None
    pairs = []
    for line in f:
      line = line.strip()
      if line and line.startswith('# @template '):
        template = line.replace('# @template ', '').strip()
        continue
      elif not line or line.startswith('#'):
        continue
      if not template:
        raise ValueError('Need a `# @template ...` line before the first entry')
      pairs.append((line, template))
  return pairs


def read_template(name):
  path = os.path.join(SCRIPTS_DIR, 'golangci', name + '.yaml')
  with open(path) as f:
    return string.Template(f.read())


if __name__ == '__main__':
  sys.exit(main(sys.argv[1:]))
