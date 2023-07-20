# Copyright 2020 The LUCI Authors.

# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at

#      http://www.apache.org/licenses/LICENSE-2.0

# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
import os
import shutil
import subprocess
import sys

def main(args):
  if len(args) != 1:
    print('Want 1 argument: a path to a directory with go.mod')
    return 1
  os.chdir(args[0])

  # Find commit for googleapis that is used by google.golang.org/genproto.
  genproto_version = ""
  with open("go.sum",'r') as f:
    for line in f:
      if "google.golang.org/genproto" in line and "go.mod" not in line:
        genproto_version = line.split("h1")[0].strip().split(
          "google.golang.org/genproto")[1].strip()
  if not genproto_version:
    print("No approriate google.golang.org/genproto version found in go.sum")
    return 1
  gopath = os.path.join(os.path.expanduser('~'), "go")
  regen_file_path = os.path.join(
    gopath,
    "pkg",
    "mod",
    "google.golang.org",
    f"genproto@{genproto_version}",
    "regen.txt"
  )
  googleapis_commit_from_genproto = open(regen_file_path, 'r').read()

  # Find commit that was used to last update /common/protos/googleapis.google
  googleapis_path = os.path.join(
    "common",
    "proto",
    "googleapis",
    "google",
    "GENPROTO_REGEN"
  )
  googleapis_commit_from_googleapis = open(googleapis_path,'r').read()

  if googleapis_commit_from_genproto.strip() != googleapis_commit_from_googleapis.strip():
    print(
      "googleapis proto version is out of sync with the version used by " \
      "google.golang.org/genproto. Please update with the import script at " \
      "common/proto/googleapis/import.sh"
      )
    return 1
  return 0


if __name__ == '__main__':
  sys.exit(main(sys.argv[1:]))
