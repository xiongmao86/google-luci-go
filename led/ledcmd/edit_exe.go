// Copyright 2021 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package ledcmd

import (
	"context"
	"fmt"
	"io/fs"
	"io/ioutil"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"go.chromium.org/luci/auth"
	"go.chromium.org/luci/cipd/client/cipd"
	cipdfs "go.chromium.org/luci/cipd/client/cipd/fs"
	"go.chromium.org/luci/cipd/client/cipd/pkg"
	"go.chromium.org/luci/cipd/client/cipd/reader"
	"go.chromium.org/luci/cipd/client/cipd/template"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/hardcoded/chromeinfra"
	"go.chromium.org/luci/led/job"
)

func EditExe(ctx context.Context, authClient *http.Client, authOpts auth.Options, jd *job.Definition, targetOs, targetArch string, xform IsolatedTransformer) error {
	logging.Infof(ctx, "editing exe")

	tdir, err := ioutil.TempDir("", "led-edit-exe")
	if err != nil {
		return errors.Annotate(err, "failed to create tempdir").Err()
	}
	defer func() {
		if err = os.RemoveAll(tdir); err != nil {
			logging.Errorf(ctx, "failed to cleanup temp dir %q: %s", tdir, err)
		}
	}()

	if err := ConsolidateIsolateSources(ctx, authClient, jd); err != nil {
		return err
	}
	if err := ConsolidateRbeCasSources(ctx, authOpts, jd); err != nil {
		return err
	}

	current, err := jd.Info().CurrentIsolated()
	if err != nil {
		return err
	}
	if current.CASTree != nil && current.CASReference != nil {
		return errors.Reason("job uses isolate and RBE-CAS at the same time - iso: %v\ncas: %v", current.CASTree, current.CASReference).Err()
	}

	err = jd.Edit(func(je job.Editor) {
		je.ClearCurrentIsolated()
	})
	if err != nil {
		return err
	}

	casClient, err := newCASClient(ctx, authOpts, jd)
	if err != nil {
		return err
	}
	defer casClient.Close()

	cipdPkg, _ := jd.HighLevelInfo().TaskPayloadSource()
	if cipdPkg != "" {
		if err = downloadFromCipd(ctx, authClient, jd, targetOs, targetArch, tdir); err != nil {
			return err
		}
	}
	if err = downloadFromIso(ctx, current.CASTree, authClient, tdir); err != nil {
		return err
	}
	if err = downloadFromCas(ctx, current.CASReference, casClient, tdir); err != nil {
		return err
	}

	if err := xform(ctx, tdir); err != nil {
		return err
	}

	logging.Infof(ctx, "uploading new isolated to RBE-CAS")
	casRef, err := uploadToCas(ctx, casClient, tdir)
	if err != nil {
		return errors.Annotate(err, "errors in uploadToCas").Err()
	}
	logging.Infof(ctx, "isolated upload: done")
	jd.CasUserPayload = casRef
	jd.UserPayload = nil

	return jd.HighLevelEdit(func(je job.HighLevelEditor) {
		je.TaskPayloadSource("", "")
	})
}

var (
	// Maps from prefix of dimension value to the corresponding target value
	osDimMap = map[string]string{
		"Debian":  "linux",
		"Linux":   "linux",
		"Ubuntu":  "linux",
		"Mac":     "mac",
		"Windows": "windows",
	}
	archDimMap = map[string]string{
		"x86-32": "i386",
		"x86":    "amd64",
		"arm64":  "arm64",
	}
)

type substitutions struct {
	os   string
	arch string
}

func (s *substitutions) expander() template.Expander {
	expander := template.Expander(map[string]string{})
	if s.os != "" {
		expander["os"] = s.os
	}
	if s.arch != "" {
		expander["arch"] = s.arch
	}
	if s.os != "" && s.arch != "" {
		expander["platform"] = fmt.Sprintf("%s-%s", s.os, s.arch)
	}
	return expander
}

func downloadFromCipd(ctx context.Context, authClient *http.Client, jd *job.Definition, targetOs, targetArch, tdir string) error {
	subs := substitutions{targetOs, targetArch}
	exePkg, exeVersion := jd.HighLevelInfo().TaskPayloadSource()
	if _, err := subs.expander().Validate(exePkg); err != nil {
		dimensions, err := jd.HighLevelInfo().Dimensions()
		if err != nil {
			return err
		}
		if subs.os == "" {
			subs.os = inferFromDimension(dimensions, "os", osDimMap)
		}
		if subs.arch == "" {
			subs.arch = inferFromDimension(dimensions, "cpu", archDimMap)
		}
	}
	exePkg, err := subs.expander().Expand(exePkg)
	if err != nil {
		return err
	}

	cipdClient, err := cipd.NewClient(cipd.ClientOptions{
		ServiceURL:          chromeinfra.CIPDServiceURL,
		AuthenticatedClient: authClient,
	})
	if err != nil {
		return err
	}

	pin, err := cipdClient.ResolveVersion(ctx, exePkg, exeVersion)
	if err != nil {
		return err
	}

	source, err := cipdClient.FetchInstance(ctx, pin)
	if err != nil {
		return err
	}

	instance, err := reader.OpenInstance(ctx, source, reader.OpenInstanceOpts{
		VerificationMode: reader.VerifyHash,
		InstanceID:       pin.InstanceID,
	})
	if err != nil {
		source.Close(ctx, false)
		return err
	}
	defer instance.Close(ctx, false)

	files := make([]cipdfs.File, 0, len(instance.Files()))
	for _, file := range instance.Files() {
		if !strings.HasPrefix(file.Name(), pkg.ServiceDir) && !strings.HasPrefix(file.Name(), ".versions") {
			files = append(files, file)
		}
	}

	destination := filepath.Join("kitchen-checkout")
	_, err = reader.ExtractFiles(ctx, files, cipdfs.ExistingDestination(destination, nil), 0, pkg.WithoutManifest)
	if err != nil {
		return err
	}

	// Make all of the files in kitchen-checkout world-read-writable so that
	// the isolate program can update them
	err = filepath.Walk(destination, func(path string, info fs.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if err = os.Chmod(path, 0777); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}

	output, err := exec.CommandContext(ctx, "ls", "-lRA", tdir).CombinedOutput()
	if err != nil {
		return err
	}
	logging.Infof(ctx, "tdir contents after munging:\n%s", output)

	return nil
}

func inferFromDimension(dimensions job.ExpiringDimensions, dim string, dimMap map[string]string) string {
	if dimVals, ok := dimensions[dim]; ok {
		dimVal := dimVals[0].Value
		for prefix, value := range dimMap {
			if strings.HasPrefix(dimVal, prefix) {
				return value
			}
		}
	}
	return ""
}
