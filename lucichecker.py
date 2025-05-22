#!/usr/bin/env python3

# Copyright 2025 The LUCI Authors.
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

# This script doesn't take any options and runs golangci-lint correctly* over the LUCI tree.
# * Terms and Conditions apply.
#
# Useful files when hacking (use "gf" to visit them in (neo)vim)
# ./scripts/golangci/library.yaml
# ./scripts/golangci/project.yaml

import os
import pathlib
import subprocess
import sys

def golangci_lint_fix():
    """
    Runs golangci-lint with the --fix flag on all directories containing .golangci* files.
    The script changes the current directory to the location of the script before running.
    """
    # Get the directory of the current script.
    script_dir = pathlib.Path(__file__).parent

    # Change the current directory to the script's directory
    os.chdir(script_dir)

    # Run the golangci-lint config updater so we don't forget.
    subprocess.run("./scripts/regen_golangci_config.py")

    # Find directories containing .golangci* files
    dirs_to_lint = []
    for path in pathlib.Path(".").rglob(".golangci*"):
      dirs_to_lint.append(path.parent)

    # Convert directories to strings and remove duplicates
    unique_dirs_to_lint = list(set([str(os.path.abspath(p)) for p in dirs_to_lint]))

    # Create the list of patterns to pass to golangci-lint
    patterns = [f"{d}/..." for d in unique_dirs_to_lint]

    # Run golangci-lint with --fix on the found directories
    if patterns:
        try:
            subprocess.run(
                ["golangci-lint", "run", "--fix"] + patterns,
                check=True
            )
        except subprocess.CalledProcessError:
            print("golangci-lint exited abnormally", file=sys.stderr)
            return 1
        print("golangci-lint run completed successfully.", file=sys.stderr)
        return 0

    raise RuntimeError("no patterns found")


if __name__ == "__main__":
    sys.exit(golangci_lint_fix())
