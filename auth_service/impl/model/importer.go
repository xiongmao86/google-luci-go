// Copyright 2022 The LUCI Authors.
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

package model

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"io/ioutil"
	"sort"
	"strings"
	"time"

	"go.chromium.org/luci/auth/identity"
	"go.chromium.org/luci/auth_service/api/configspb"
	"go.chromium.org/luci/common/clock"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/common/logging"
	"go.chromium.org/luci/gae/service/datastore"
	"go.chromium.org/luci/server/auth"
	"google.golang.org/protobuf/encoding/prototext"
)

// Imports groups from some external tar.gz bundle or plain text list.
// External URL should serve *.tar.gz file with the following file structure:
//   <external group system name>/<group name>:
//     userid
//     userid
//     ...

// For example ldap.tar.gz may look like:
//   ldap/trusted-users:
//     jane
//     joe
//     ...
//   ldap/all:
//     jane
//     joe
//     ...

// Each tarball may have groups from multiple external systems, but groups from
// some external system must not be split between multiple tarballs. When importer
// sees <external group system name>/* in a tarball, it modifies group list from
// that system on the server to match group list in the tarball _exactly_,
// including removal of groups that are on the server, but no longer present in
// the tarball.

// Plain list format should have one userid per line and can only describe a single
// group in a single system. Such groups will be added to 'external/*' groups
// namespace. Removing such group from importer config will remove it from
// service too.

// The service can also be configured to accept tarball uploads (instead of
// fetching them). Fetched and uploaded tarballs are handled in the exact same way,
// in particular all caveats related to external group system names apply.

// GroupImporterConfig is a singleton entity that contains the contents of the imports.cfg file.
type GroupImporterConfig struct {

	//!!!!!! NOTE !!!! MIGHT REMOVE THIS SINCE SINGLETON ENTITY JUST WANT TO ALWAYS UPDATE
	// AuthVersionedEntityMixin

	Kind string `gae:"$kind,GroupImporterConfig"`
	ID   string `gae:"$id,config"`

	// ConfigProto is the plaintext copy of the config found at imports.cfg.
	ConfigProto string `gae:"config_proto"`

	// ConfigRevision is revision version of the config found at imports.cfg.
	ConfigRevision []byte `gae:"config_revision"`

	// ModifiedBy is the email of the user who modified the cfg.
	ModifiedBy string `gae:"modified_by"`

	// ModifiedTS is the time when this entity was last modified.
	ModifiedTS time.Time `gae:"modified_ts"`
}

func makeGroupImporterConfig() *GroupImporterConfig {
	return &GroupImporterConfig{
		Kind: "GroupImporterConfig",
		ID:   "config",
	}
}

// GetGroupImporterConfig fetches the GroupImporterConfig entity from the datastore.
//
//	Returns GroupImporterConfig entity if present.
//	Returns datastore.ErrNoSuchEntity if the entity is not present.
//	Returns annotated error for all other errors.
func GetGroupImporterConfig(ctx context.Context) (*GroupImporterConfig, error) {
	groupsCfg := &GroupImporterConfig{
		Kind: "GroupImporterConfig",
		ID:   "config",
	}

	switch err := datastore.Get(ctx, groupsCfg); {
	case err == nil:
		return groupsCfg, nil
	case err == datastore.ErrNoSuchEntity:
		return nil, err
	default:
		return nil, errors.Annotate(err, "error getting GroupImporterConfig").Err()
	}
}

// UpdateGroupImporterConfig updates the GroupImporterConfig entity in datastore. If entity
// is not present it will create a GroupImporterConfig entity.
func UpdateGroupImporterConfig(ctx context.Context, groupscfg *configspb.GroupImporterConfig) error {
	return runAuthDBChange(ctx, func(ctx context.Context, commitEntity commitAuthEntity) error {
		rootGroupImporterCfg, err := GetGroupImporterConfig(ctx)
		if err != nil && err != datastore.ErrNoSuchEntity {
			return err
		}

		if rootGroupImporterCfg == nil {
			rootGroupImporterCfg = makeGroupImporterConfig()
		}

		rootGroupImporterCfg.ModifiedBy = string(auth.CurrentIdentity(ctx))
		rootGroupImporterCfg.ModifiedTS = clock.Now(ctx).UTC()

		pText, err := prototext.Marshal(groupscfg)
		logging.Infof(ctx, string(pText))

		if err := datastore.Put(ctx, rootGroupImporterCfg); err != nil {
			return err
		}
		// if err := commitEntity(rootGroupImporterCfg, clock.Now(ctx).UTC(), auth.CurrentIdentity(ctx), false); err != nil {
		// 	return err
		// }
		return nil
	})
}

func (g *GroupImporterConfig) ToProto() (*configspb.GroupImporterConfig, error) {
	gConfig := &configspb.GroupImporterConfig{}
	if err := prototext.Unmarshal([]byte(g.ConfigProto), gConfig); err != nil {
		return nil, err
	}
	return gConfig, nil
}

// ingestTarball handles upload of tarball's specified in 'tarball_upload' config entries.
// expected to be called in an auth context of the upload PUT request.
func (g *GroupImporterConfig) ingestTarball(ctx context.Context, name string, content io.Reader) (map[string]map[string][]string, error) {

	// check that there is a valid config
	// 		if not return error
	// check that the config contains the entry specified in name
	//  	if not return error
	//

	gConfigProto, err := g.ToProto()
	if err != nil {
		return nil, errors.Annotate(err, "issue getting proto from config entity").Err()
	}

	caller := auth.CurrentIdentity(ctx)
	entry := &configspb.GroupImporterConfig_TarballUploadEntry{}

	for _, tbu := range gConfigProto.GetTarballUpload() {
		if tbu.Name == name {
			entry.Name = tbu.GetName()
			entry.AuthorizedUploader = tbu.GetAuthorizedUploader()
			entry.Domain = tbu.GetDomain()
			entry.Systems = tbu.GetSystems()
			entry.Groups = tbu.GetGroups()
			break
		}
	}

	if entry.Name == "" {
		return nil, errors.New("entry not found in tarball upload names")
	}

	for _, email := range entry.AuthorizedUploader {
		if caller.Email() == email {
			break
		}
	}

	bundles, _ := loadTarball(content, entry.GetDomain(), entry.GetSystems(), entry.GetGroups())
	return bundles, nil
}

func loadTarball(content io.Reader, domain string, systems, groups []string) (map[string]map[string][]string, error) {
	// A map that looks like:
	// system -> { groupName -> []identities }
	//					system	   group    identities
	bundles := make(map[string]map[string][]string)
	// assumes at this state we have extracted tar archive into
	// format of filename, fileobj
	entries, err := extractTarArchive(content)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		chunks := strings.Split(entry.filename, "/")
		if len(chunks) != 2 { // or is valid group name
			return nil, errors.New("error")
		}

		if groups != nil && !contains(entry.filename, groups) {
			continue
		}

		system := chunks[0]

		identities, err := loadGroupFile(string(entry.fileobj), domain)
		if err != nil {
			return nil, err
		}

		if _, ok := bundles[system]; !ok {
			bundles[system] = make(map[string][]string)
		}
		bundles[system][entry.filename] = identities
	}
	return nil, nil
}

type TarballEntry struct {
	filename string
	fileobj  []byte
}

func extractTarArchive(r io.Reader) ([]*TarballEntry, error) {
	entries := []*TarballEntry{}
	gzr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer gzr.Close()

	tr := tar.NewReader(gzr)

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}

		if err != nil {
			return nil, err
		}

		fileContents, err := ioutil.ReadAll(tr)
		if err != nil {
			return nil, err
		}

		entries = append(entries, &TarballEntry{
			filename: header.Name,
			fileobj:  fileContents,
		})

	}
	return entries, nil
}

func loadGroupFile(identities string, domain string) ([]string, error) {
	members := make(map[string]bool)

	memsSplit := strings.Split(identities, "\n")

	for _, uid := range memsSplit {
		uid = strings.TrimSpace(uid)
		var d string
		if domain == "" {
			d = uid
		} else {
			d = domain
		}
		email := fmt.Sprintf("%s@%s", uid, d)

		// See https://support.google.com/a/answer/185186?hl=en. These emails look
		// like 'name%domain@gtempaccount.com'. We convert them to 'name@domain'.
		if strings.HasSuffix(email, "@gtempaccount") {
			email = strings.Replace(email, "%", "@", 1)
		}

		emailIdent, err := identity.MakeIdentity(fmt.Sprintf("user:%s", email))
		if err != nil {
			return nil, errors.New("couldnt create email identity")
		}
		if emailIdent.Kind() != identity.User {
			return nil, errors.New("bundle format error")
		}
		members[emailIdent.Email()] = true
	}
	membersSorted := make([]string, 0, len(members))
	for mem := range members {
		membersSorted = append(membersSorted, mem)
	}
	sort.Strings(membersSorted)

	return membersSorted, nil
}

func contains(key string, search []string) bool {
	for _, val := range search {
		if val == key {
			return true
		}
	}
	return false
}
