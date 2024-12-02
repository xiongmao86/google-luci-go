// Copyright 2023 The LUCI Authors.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cfg

import (
	"strings"

	"go.chromium.org/luci/common/data/stringset"
	"go.chromium.org/luci/common/errors"
	"go.chromium.org/luci/config/validation"
	"go.chromium.org/luci/server/auth/realms"

	configpb "go.chromium.org/luci/swarming/proto/config"
	"go.chromium.org/luci/swarming/server/validate"
)

// Pool is a parsed config of some single pool.
type Pool struct {
	// Realm is a realm with ACLs for this pool's resources.
	//
	// This is a global realm name, e.g. `infra:pool/flex/try`.
	Realm string

	// DefaultTaskRealm is a realm for tasks if they don't have a realm set.
	//
	// It is optional. If not set, all tasks must have the realm specified by
	// the caller when they are created.
	DefaultTaskRealm string

	// TODO(vadimsh): Implement task templates.
}

type pools struct {
	pools       map[string]*Pool // a map "pool name => its config"
	deployments map[string]*configpb.TaskTemplateDeployment
}

// newPoolsConfig converts pools.cfg proto to a queryable map with shared task
// template deployments.
//
// pools.cfg here already passed the validation when it was first ingested. It
// is possible the server code itself changed and the existing config is no
// longer correct in some bad way. An error is returned in that case.
//
// On success returns *pools with
// * map "pool name => its config". For each pool config,
//   - if it has inlined task template deployment, the task templates in the
//     deployment will be resolved.
//   - otherwise it'll just keep the task template deployment name.
//
// * a map of shared task template deployments containing resolved task templates.
func newPoolsConfig(cfg *configpb.PoolsCfg) (*pools, error) {
	poolMap := map[string]*Pool{}
	for _, pb := range cfg.Pool {
		cfg, err := newPool(pb)
		if err != nil {
			return nil, errors.Annotate(err, "broken pools.cfg entry: %s", pb).Err()
		}
		for _, name := range pb.Name {
			poolMap[name] = cfg
		}
	}
	return &pools{pools: poolMap}, nil
}

// newPool processes a single configpb.Pool definition.
func newPool(pb *configpb.Pool) (*Pool, error) {
	// TODO(vadimsh): Process TaskDeploymentScheme.
	return &Pool{
		Realm:            pb.Realm,
		DefaultTaskRealm: pb.DefaultTaskRealm,
	}, nil
}

// validatePoolsCfg validates pools.cfg, writing errors into `ctx`.
func validatePoolsCfg(ctx *validation.Context, cfg *configpb.PoolsCfg) {
	pools := stringset.New(0)

	// task_template
	ctx.Enter("task_template")
	for i, tmp := range cfg.TaskTemplate {
		ctx.Enter("#%d (%s)", i+1, tmp.Name)
		if tmp.Name == "" {
			ctx.Errorf("name is empty")
		}
		validateTemplate(ctx, tmp, true)
		ctx.Exit()
	}

	// reslove the templates with their inclusions.
	ctx.Enter("resolve inclusion")
	// Should only flatten the templates if they pass the preliminary validation.
	shouldFlatten := ctx.Finalize() == nil
	tmpMap, merr := resolveTemplates(cfg, shouldFlatten)
	if merr.AsError() != nil {
		for _, err := range merr.Unwrap() {
			ctx.Error(err)
		}
	}
	if ctx.Finalize() == nil {
		// The templates are flattened.
		// Validate them again to check if any conflicts are brought in
		// by the included templates.
		for name, tmp := range tmpMap {
			ctx.Enter("%s", name)
			validateTemplate(ctx, tmp.tmp, true)
			ctx.Exit()
		}
	}
	ctx.Exit() // exit "resolve inclusion"
	ctx.Exit() // exit task_template

	// task_template_deployment
	ctx.Enter("task_template_deployment")
	dplMap := make(map[string]*configpb.TaskTemplateDeployment, len(cfg.TaskTemplateDeployment))
	for i, dpl := range cfg.TaskTemplateDeployment {
		ctx.Enter("#%d (%s)", i+1, dpl.Name)
		if dpl.Name == "" {
			ctx.Errorf("name is empty")
		}
		if _, ok := dplMap[dpl.Name]; ok {
			ctx.Errorf("deployment %q was already declared", dpl.Name)
		}
		validateDeployment(ctx, dpl, tmpMap)
		dplMap[dpl.Name] = dpl
		ctx.Exit()
	}
	ctx.Exit()

	validatePool := func(pb *configpb.Pool) {
		// Deprecated fields that must not be set.
		if pb.Schedulers != nil {
			ctx.Errorf("setting deprecated field `schedulers`")
		}
		if pb.BotMonitoring != "" {
			ctx.Errorf("setting deprecated field `bot_monitoring`")
		}

		if len(pb.Name) == 0 {
			ctx.Errorf("at least one pool name must be given")
		}
		for _, name := range pb.Name {
			if err := validate.DimensionValue(name); err != nil {
				ctx.Errorf("bad pool name %q: %s", name, err)
			}
			if !pools.Add(name) {
				ctx.Errorf("pool %q was already declared", name)
			}
		}

		// Realm is required.
		if pb.Realm == "" {
			ctx.Errorf("missing required `realm` field")
		} else if err := realms.ValidateRealmName(pb.Realm, realms.GlobalScope); err != nil {
			ctx.Errorf("bad `realm` field: %s", err)
		}

		// DefaultTaskRealm is optional.
		if pb.DefaultTaskRealm != "" {
			if err := realms.ValidateRealmName(pb.DefaultTaskRealm, realms.GlobalScope); err != nil {
				ctx.Errorf("bad `default_task_realm` field: %s", err)
			}
		}

		// task template settings.
		if pb.GetTaskTemplateDeployment() != "" {
			if _, ok := dplMap[pb.GetTaskTemplateDeployment()]; !ok {
				ctx.Errorf("unknown `task_template_deployment`: %q", pb.GetTaskTemplateDeployment())
			}
		}

		if pb.GetTaskTemplateDeploymentInline() != nil {
			ctx.Enter("task_template_deployment_inline")
			dpl := pb.GetTaskTemplateDeploymentInline()
			if dpl.Name != "" {
				ctx.Errorf("name cannot be specified")
			}
			validateDeployment(ctx, dpl, tmpMap)
			ctx.Exit()
		}

		// Silently skip remaining fields that are used by the Python implementation
		// but ignored by the Go implementation:
		//	ExternalSchedulers: external schedulers not supported in Go.
		//	EnforcedRealmPermissions: realm permissions are always enforced.
		//	RbeMigration: RBE is the only supported scheduler.
		//	SchedulingAlgorithm: RBE doesn't support custom scheduling algorithms.
	}

	// pool
	for idx, pool := range cfg.Pool {
		title := "unnamed"
		if len(pool.Name) != 0 {
			title = strings.Join(pool.Name, ",")
		}
		ctx.Enter("pool #%d (%s)", idx+1, title)
		validatePool(pool)
		ctx.Exit()
	}
}

func validateTemplate(ctx *validation.Context, tmp *configpb.TaskTemplate, hasName bool) {
	if !hasName && tmp.Name != "" {
		ctx.Errorf("name cannot be specified")
	}

	ctx.Enter("cache")
	cachesPathSet, merr := validate.Caches(tmp.Cache)
	for _, err := range merr {
		ctx.Error(err)
	}
	ctx.Exit()

	ctx.Enter("cipd_package")
	merr = validate.CIPDPackages(tmp.CipdPackage, false, cachesPathSet)
	for _, err := range merr {
		ctx.Error(err)
	}
	ctx.Exit()

	ctx.Enter("env")
	validateEnv(ctx, tmp.Env)
	ctx.Exit()
}

func validateEnv(ctx *validation.Context, envs []*configpb.TaskTemplate_Env) {
	if len(envs) > validate.MaxEnvVarCount {
		ctx.Errorf("can have up to %d env", validate.MaxEnvVarCount)
	}

	envKeys := stringset.New(len(envs))
	for i, env := range envs {
		ctx.Enter("#%d %s", i+1, env.Var)
		if env.Var == "" {
			ctx.Errorf("var is empty")
		}
		if !envKeys.Add(env.Var) {
			ctx.Errorf("env %q was already declared", env.Var)
		}
		if env.Value != "" {
			if err := validate.Length(env.Value, validate.MaxEnvValueLength); err != nil {
				ctx.Errorf("value: %s", err)
			}
		}
		for _, prefix := range env.Prefix {
			if err := validate.Path(prefix, validate.MaxEnvValueLength); err != nil {
				ctx.Errorf("prefix: %s", err)
			}
		}
		ctx.Exit()
	}
}

type templateResolvement struct {
	tmp      *configpb.TaskTemplate
	resolved bool
}

func resolveTemplates(cfg *configpb.PoolsCfg, shouldFlatten bool) (tmpMap map[string]templateResolvement, merr errors.MultiError) {
	tmpMap = make(map[string]templateResolvement, len(cfg.TaskTemplate))
	keys := make([]string, len(cfg.TaskTemplate))
	for i, tmp := range cfg.TaskTemplate {
		if _, ok := tmpMap[tmp.Name]; ok {
			merr.MaybeAdd(errors.Reason("template %q was already declared", tmp.Name).Err())
			shouldFlatten = false
			continue
		}
		tmpMap[tmp.Name] = templateResolvement{
			tmp:      tmp,
			resolved: len(tmp.Include) == 0,
		}
		keys[i] = tmp.Name
	}
	if !shouldFlatten {
		return
	}
	// Iterate through keys to have deterministic order.
	for _, name := range keys {
		visited := stringset.New(len(tmpMap))
		if err := resolveTemplate(tmpMap[name], tmpMap, visited); err != nil {
			merr.MaybeAdd(err)
			break
		}
	}
	return tmpMap, merr
}

// resolveTemplate resolves tmp by updating it with the templates it includes recursively.
func resolveTemplate(base templateResolvement, tmpMap map[string]templateResolvement, visited stringset.Set) error {
	if base.resolved {
		return nil
	}
	name := base.tmp.Name
	if !visited.Add(name) {
		return errors.Reason("encounter inclusion circle for template %q", name).Err()
	}
	for _, inc := range base.tmp.Include {
		if inc == base.tmp.Name {
			return errors.Reason("template %q includes self", name).Err()
		}
		sub, ok := tmpMap[inc]
		if !ok {
			return errors.Reason("includes unknown template %q", inc).Err()
		}
		if !sub.resolved {
			if err := resolveTemplate(sub, tmpMap, visited); err != nil {
				return err
			}
		}
		if err := mergeTaskTemplate(base.tmp, sub.tmp); err != nil {
			return err
		}
	}
	base.resolved = true
	return nil
}

// mergeTaskTemplate merges base and sub.
//
// It applies sub fields firstly, then apply the ones from base.
func mergeTaskTemplate(base, sub *configpb.TaskTemplate) error {
	// include
	base.Include = append(base.Include, sub.Include...)
	includeSet := stringset.New(len(base.Include))
	for _, inc := range base.Include {
		if inc == base.Name {
			return errors.Reason("includes self").Err()
		}
		if !includeSet.Add(inc) {
			return errors.Reason("template %q already includes %q", base.Name, inc).Err()
		}
	}

	// cache
	baseCacheMap := make(map[string]*configpb.TaskTemplate_CacheEntry, len(base.Cache))
	for _, c := range base.Cache {
		baseCacheMap[c.Name] = c
	}
	subCacheMap := make(map[string]*configpb.TaskTemplate_CacheEntry, len(sub.Cache))
	for _, c := range sub.Cache {
		subCacheMap[c.Name] = c
	}
	caches := sub.Cache
	// If the same cache is configured in both base and sub, use the value from base.
	for _, c := range caches {
		if bc, ok := baseCacheMap[c.Name]; ok {
			c.Path = bc.Path
		}
	}
	// Add the caches that are only configured by base.
	for name, bc := range baseCacheMap {
		if _, ok := subCacheMap[name]; !ok {
			caches = append(caches, bc)
		}
	}
	base.Cache = caches

	// cipd_package
	type pkgKey struct {
		pkg  string
		path string
	}
	pk := func(p *configpb.TaskTemplate_CipdPackage) pkgKey {
		return pkgKey{
			pkg:  p.Pkg,
			path: p.Path,
		}
	}
	basePkgMap := make(map[pkgKey]*configpb.TaskTemplate_CipdPackage, len(base.CipdPackage))
	for _, p := range base.CipdPackage {
		basePkgMap[pk(p)] = p
	}
	subPkgMap := make(map[pkgKey]*configpb.TaskTemplate_CipdPackage, len(sub.CipdPackage))
	for _, p := range sub.CipdPackage {
		subPkgMap[pk(p)] = p
	}
	pkgs := sub.CipdPackage
	for _, p := range pkgs {
		if bp, ok := basePkgMap[pk(p)]; ok {
			p.Version = bp.Version
		}
	}
	for pn, bp := range basePkgMap {
		if _, ok := subPkgMap[pn]; !ok {
			pkgs = append(pkgs, bp)
		}
	}
	base.CipdPackage = pkgs

	// env
	baseEnvMap := make(map[string]*configpb.TaskTemplate_Env, len(base.Env))
	for _, e := range base.Env {
		baseEnvMap[e.Var] = e
	}
	subEnvMap := make(map[string]*configpb.TaskTemplate_Env, len(sub.Env))
	for _, e := range sub.Env {
		subEnvMap[e.Var] = e
	}
	envs := sub.Env
	for _, e := range envs {
		if be, ok := baseEnvMap[e.Var]; ok {
			e.Value = be.Value
			e.Soft = be.Soft
			// append prefix from base, instead of overriding.
			e.Prefix = append(e.Prefix, be.Prefix...)
		}
	}
	for _, e := range baseEnvMap {
		if _, ok := subEnvMap[e.Var]; !ok {
			envs = append(envs, e)
		}
	}
	base.Env = envs
	return nil
}

func flattenTaskTemplate(tmp *configpb.TaskTemplate, tmpMap map[string]templateResolvement) error {
	for _, inc := range tmp.Include {
		sub, ok := tmpMap[inc]
		if !ok {
			return errors.Reason("includes unknown template %q", inc).Err()
		}
		if err := mergeTaskTemplate(tmp, sub.tmp); err != nil {
			return err
		}
	}
	return nil
}

func validateDeployment(ctx *validation.Context, dpl *configpb.TaskTemplateDeployment, tmpMap map[string]templateResolvement) {
	if dpl.CanaryChance < 0 || dpl.CanaryChance > 9999 {
		ctx.Errorf("canary_chance out of range [0,9999]")
	}
	if dpl.CanaryChance > 0 && dpl.Canary == nil {
		ctx.Errorf("canary_chance specified without a canary")
	}

	// flatten the templates in deployment.
	// Assume tmpMap has been flattened.
	if dpl.Prod != nil {
		ctx.Enter("prod")
		if err := flattenTaskTemplate(dpl.Prod, tmpMap); err != nil {
			ctx.Error(err)
		}
		validateTemplate(ctx, dpl.Prod, false)
		ctx.Exit()
	}

	if dpl.Canary != nil {
		ctx.Enter("canary")
		if err := flattenTaskTemplate(dpl.Canary, tmpMap); err != nil {
			ctx.Error(err)
		}
		validateTemplate(ctx, dpl.Canary, false)
		ctx.Exit()
	}
}
