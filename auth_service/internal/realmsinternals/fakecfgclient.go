package realmsinternals

import (
	"context"
	"fmt"

	"go.chromium.org/luci/config"
)

var testRevision = "test-revision"
var testContentHash = "test-hash"

var projectsWithCfg = map[string][]string{
	RealmsDevCfgPath: []string{
		"test-project-a",
		"test-project-d",
		CriaDev,
	},
}

func testMeta(configSet config.Set) config.Meta {
	return config.Meta{
		ConfigSet:   configSet,
		Path:        RealmsDevCfgPath,
		ContentHash: testContentHash,
		Revision:    testRevision,
	}
}

type fakeCfgClient struct {
	config.Interface
}

func (*fakeCfgClient) GetConfig(ctx context.Context, configSet config.Set, path string, metaOnly bool) (*config.Config, error) {
	return &config.Config{Meta: testMeta(configSet)}, nil
}

func (*fakeCfgClient) GetProjectConfigs(ctx context.Context, path string, metaOnly bool) ([]config.Config, error) {
	var configsToReturn []config.Config
	if path == RealmsDevCfgPath {
		for _, project := range projectsWithCfg[RealmsDevCfgPath] {
			conf := config.Config{
				Meta: config.Meta{
					ConfigSet:   config.Set(fmt.Sprintf("projects/%s", project)),
					Path:        path,
					ContentHash: testContentHash,
				},
			}
			if project == CriaDev {
				conf.Meta.ConfigSet = CriaDev
			}
			configsToReturn = append(configsToReturn, conf)
		}
	}
	return configsToReturn, nil
}
