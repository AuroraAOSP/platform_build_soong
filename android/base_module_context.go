// Copyright 2015 Google Inc. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package android

import (
	"encoding/base64"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/google/blueprint"
	"github.com/google/blueprint/pathtools"
	"github.com/google/blueprint/proptools"
)

// BaseModuleContext is the same as blueprint.BaseModuleContext except that Config() returns
// a Config instead of an interface{}, and some methods have been wrapped to use an android.Module
// instead of a blueprint.Module, plus some extra methods that return Android-specific information
// about the current module.
type BaseModuleContext interface {
	ArchModuleContext
	EarlyModuleContext

	blueprintBaseModuleContext() blueprint.BaseModuleContext

	// OtherModuleName returns the name of another Module.  See BaseModuleContext.ModuleName for more information.
	// It is intended for use inside the visit functions of Visit* and WalkDeps.
	OtherModuleName(m ModuleOrProxy) string

	// OtherModuleDir returns the directory of another Module.  See BaseModuleContext.ModuleDir for more information.
	// It is intended for use inside the visit functions of Visit* and WalkDeps.
	OtherModuleDir(m ModuleOrProxy) string

	// OtherModuleErrorf reports an error on another Module.  See BaseModuleContext.ModuleErrorf for more information.
	// It is intended for use inside the visit functions of Visit* and WalkDeps.
	OtherModuleErrorf(m ModuleOrProxy, fmt string, args ...interface{})

	// OtherModuleDependencyTag returns the dependency tag used to depend on a module, or nil if there is no dependency
	// on the module.  When called inside a Visit* method with current module being visited, and there are multiple
	// dependencies on the module being visited, it returns the dependency tag used for the current dependency.
	OtherModuleDependencyTag(m ModuleOrProxy) blueprint.DependencyTag

	// OtherModuleSubDir returns the string representing the variations of a module.
	OtherModuleSubDir(m ModuleOrProxy) string

	// OtherModuleExists returns true if a module with the specified name exists, as determined by the NameInterface
	// passed to Context.SetNameInterface, or SimpleNameInterface if it was not called.
	OtherModuleExists(name string) bool

	// OtherModuleDependencyVariantExists returns true if a module with the
	// specified name and variant exists. The variant must match the given
	// variations. It must also match all the non-local variations of the current
	// module. In other words, it checks for the module that AddVariationDependencies
	// would add a dependency on with the same arguments.
	OtherModuleDependencyVariantExists(variations []blueprint.Variation, name string) bool

	// OtherModuleDependencyExactVariantExists returns true if a module with the
	// specified name and variant exists. The variant must match the given
	// variations. It must also match all the non-local variations of the current
	// module. It works similar to OtherModuleDependencyVariantExists but doesn't
	// apply transitions when finding the variant.
	OtherModuleDependencyExactVariantExists(variations []blueprint.Variation, name string) bool

	// OtherModuleFarDependencyVariantExists returns true if a module with the
	// specified name and variant exists. The variant must match the given
	// variations, but not the non-local variations of the current module. In
	// other words, it checks for the module that AddFarVariationDependencies
	// would add a dependency on with the same arguments.
	OtherModuleFarDependencyVariantExists(variations []blueprint.Variation, name string) bool

	// OtherModuleReverseDependencyVariantExists returns true if a module with the
	// specified name exists with the same variations as the current module. In
	// other words, it checks for the module that AddReverseDependency would add a
	// dependency on with the same argument.
	OtherModuleReverseDependencyVariantExists(name string) bool

	// OtherModuleType returns the type of another Module.  See BaseModuleContext.ModuleType for more information.
	// It is intended for use inside the visit functions of Visit* and WalkDeps.
	OtherModuleType(m ModuleOrProxy) string

	// otherModuleProvider returns the value for a provider for the given module.  If the value is
	// not set it returns nil and false.  The value returned may be a deep copy of the value originally
	// passed to SetProvider.
	//
	// This method shouldn't be used directly, prefer the type-safe android.OtherModuleProvider instead.
	otherModuleProvider(m ModuleOrProxy, provider blueprint.AnyProviderKey) (any, bool)

	// OtherModuleHasProvider returns true if the module has the given provider set. This
	// can avoid copying the provider if the caller only cares about the existence of
	// the provider.
	OtherModuleHasProvider(m ModuleOrProxy, provider blueprint.AnyProviderKey) bool

	// OtherModuleIsAutoGenerated returns true if the module is auto generated by another module
	// instead of being defined in Android.bp file.
	OtherModuleIsAutoGenerated(m ModuleOrProxy) bool

	// Provider returns the value for a provider for the current module.  If the value is
	// not set it returns nil and false.  It panics if called before the appropriate
	// mutator or GenerateBuildActions pass for the provider.  The value returned may be a deep
	// copy of the value originally passed to SetProvider.
	//
	// This method shouldn't be used directly, prefer the type-safe android.ModuleProvider instead.
	provider(provider blueprint.AnyProviderKey) (any, bool)

	// setProvider sets the value for a provider for the current module.  It panics if not called
	// during the appropriate mutator or GenerateBuildActions pass for the provider, if the value
	// is not of the appropriate type, or if the value has already been set.  The value should not
	// be modified after being passed to SetProvider.
	//
	// This method shouldn't be used directly, prefer the type-safe android.SetProvider instead.
	setProvider(provider blueprint.AnyProviderKey, value any)

	GetDirectDepsProxyWithTag(tag blueprint.DependencyTag) []ModuleProxy

	// GetDirectDepProxyWithTag returns the ModuleProxy for the direct dependency with the specified
	// name, or an empty ModuleProxy if none exists.  It panics if the dependency does not have the
	// specified tag.
	GetDirectDepProxyWithTag(name string, tag blueprint.DependencyTag) ModuleProxy

	// visitDirectDeps calls visit for each direct dependency.  If there are multiple
	// direct dependencies on the same module visit will be called multiple times on that module
	// and OtherModuleDependencyTag will return a different tag for each.  It raises an error if any of the
	// dependencies are disabled.
	//
	// The Module passed to the visit function should not be retained outside of the visit
	// function, it may be invalidated by future mutators.
	visitDirectDeps(visit func(Module))

	// VisitDirectDepsProxy calls visit for each direct dependency.  If there are multiple
	// direct dependencies on the same module visit will be called multiple times on that module
	// and OtherModuleDependencyTag will return a different tag for each. It raises an error if any of the
	// dependencies are disabled.
	//
	// The ModuleProxy passed to the visit function should not be retained outside of the visit
	// function, it may be invalidated by future mutators.
	VisitDirectDepsProxy(visit func(proxy ModuleProxy))

	// VisitDirectDepsProxyAllowDisabled calls visit for each direct dependency.  If there are
	// multiple direct dependencies on the same module visit will be called multiple times on
	// that module and OtherModuleDependencyTag will return a different tag for each.
	//
	// The ModuleProxy passed to the visit function should not be retained outside of the visit function, it may be
	// invalidated by future mutators.
	VisitDirectDepsProxyAllowDisabled(visit func(proxy ModuleProxy))

	visitDirectDepsWithTag(tag blueprint.DependencyTag, visit func(Module))

	VisitDirectDepsProxyWithTag(tag blueprint.DependencyTag, visit func(proxy ModuleProxy))

	// WalkDeps calls visit for each transitive dependency, traversing the dependency tree in top down order.  visit may
	// be called multiple times for the same (child, parent) pair if there are multiple direct dependencies between the
	// child and parent with different tags.  OtherModuleDependencyTag will return the tag for the currently visited
	// (child, parent) pair.  If visit returns false WalkDeps will not continue recursing down to child.  It skips
	// any dependencies that are not an android.Module.
	//
	// The Modules passed to the visit function should not be retained outside of the visit function, they may be
	// invalidated by future mutators.
	walkDeps(visit func(child, parent Module) bool)

	// WalkDepsProxy calls visit for each transitive dependency, traversing the dependency tree in top down order.  visit may
	// be called multiple times for the same (child, parent) pair if there are multiple direct dependencies between the
	// child and parent with different tags.  OtherModuleDependencyTag will return the tag for the currently visited
	// (child, parent) pair.  If visit returns false WalkDepsProxy will not continue recursing down to child.
	//
	// The Modules passed to the visit function should not be retained outside of the visit function, they may be
	// invalidated by future mutators.
	WalkDepsProxy(visit func(child, parent ModuleProxy) bool)

	// GetProxyWalkPath is supposed to be called in visit function passed in WalkDepsProxy()
	// and returns a top-down dependency path from a start module to current child module.
	GetProxyWalkPath() []ModuleProxy

	// IsPrimaryModule returns if the current module is the first variant.  Variants of a module are always visited in
	// order by mutators and GenerateBuildActions, so the data created by the current mutator can be read from the
	// Module returned by PrimaryModule without data races.  This can be used to perform singleton actions that are
	// only done once for all variants of a module.
	IsPrimaryModule() bool

	// IsFinalModule returns if the current module is the last variant.  Variants of a module are always visited in
	// order by mutators and GenerateBuildActions, so the data created by the current mutator can be read from all
	// variants using VisitAllModuleVariants if the current module is the last one. This can be used to perform
	// singleton actions that are only done once for all variants of a module.
	IsFinalModule() bool

	// GetTagPath is supposed to be called in visit function passed in WalkDeps()
	// and returns a top-down dependency tags path from a start module to current child module.
	// It has one less entry than GetWalkPath() as it contains the dependency tags that
	// exist between each adjacent pair of modules in the GetWalkPath().
	// GetTagPath()[i] is the tag between GetWalkPath()[i] and GetWalkPath()[i+1]
	GetTagPath() []blueprint.DependencyTag

	// GetPathString is supposed to be called in visit function passed in WalkDeps()
	// and returns a multi-line string showing the modules and dependency tags
	// among them along the top-down dependency path from a start module to current child module.
	// skipFirst when set to true, the output doesn't include the start module,
	// which is already printed when this function is used along with ModuleErrorf().
	GetPathString(skipFirst bool) string

	AddMissingDependencies(missingDeps []string)

	// getMissingDependencies returns the list of missing dependencies.
	// Calling this function prevents adding new dependencies.
	getMissingDependencies() []string

	// EvaluateConfiguration makes ModuleContext a valid proptools.ConfigurableEvaluator, so this context
	// can be used to evaluate the final value of Configurable properties.
	EvaluateConfiguration(condition proptools.ConfigurableCondition, property string) proptools.ConfigurableValue
}

type baseModuleContext struct {
	bp blueprint.BaseModuleContext
	earlyModuleContext
	archModuleContext

	walkPath      []Module
	proxyWalkPath []ModuleProxy
	tagPath       []blueprint.DependencyTag

	strictVisitDeps bool // If true, enforce that all dependencies are enabled

	meowSourceGlobMu       sync.Mutex
	meowSourceGlobs        []meowSourceGlob
	meowSourceObjects      map[string]string
	meowAaptGlobs          []meowSourceGlob
	meowAaptOutputs        map[string]meowAaptOutput
	meowHandledSourceGlobs map[string]bool
	meowHandledAaptGlobs   map[string]uint8
}

type meowSourceGlob struct {
	pattern  string
	excludes []string
	matches  []string
}

// MeowSourceGlobsEnabled reports whether Meow's executor is driving this
// build, either through the native frontend or through a saved scheduler
// state.
func MeowSourceGlobsEnabled(config Config) bool {
	return config.IsEnvTrue("MEOW_DYNAMIC_GLOBS") || config.Getenv("MEOW_STATE_FILE") != ""
}

func meowSourceGlobKey(glob meowSourceGlob) string {
	excludes := slices.Clone(glob.excludes)
	slices.Sort(excludes)
	return glob.pattern + "\x00" + strings.Join(excludes, "\x00")
}

func (b *baseModuleContext) unhandledMeowSourceGlobs() []meowSourceGlob {
	var result []meowSourceGlob
	for _, glob := range b.meowSourceGlobs {
		if !b.meowHandledSourceGlobs[meowSourceGlobKey(glob)] {
			result = append(result, glob)
		}
	}
	for _, glob := range b.meowAaptGlobs {
		// Resource membership needs both a compile template and a consumer.
		if b.meowHandledAaptGlobs[meowSourceGlobKey(glob)] != 3 {
			result = append(result, glob)
		}
	}
	return result
}

func (b *baseModuleContext) finalizeMeowSourceGlobs() error {
	if !MeowSourceGlobsEnabled(b.Config()) {
		return nil
	}
	b.meowSourceGlobMu.Lock()
	unhandled := b.unhandledMeowSourceGlobs()
	b.meowSourceGlobMu.Unlock()
	for _, glob := range unhandled {
		// Register an ordinary use in Blueprint as well. It must not skip a
		// source glob merely because a module requested tracking: an emitted
		// runtime consumer/template must actually have claimed it.
		if _, err := b.Glob(pathtools.GlobArgs{Pattern: glob.pattern, Excludes: glob.excludes}); err != nil {
			return err
		}
	}
	return nil
}

type meowAaptOutput struct {
	output      string
	resourceDir string
	outputDir   string
}

// RecordMeowSourceObjectMapping records the object produced for a source path
// matched by a Meow source glob. The executor uses this mapping to update C/C++
// link inputs when the source set changes without rerunning Soong.
func (b *baseModuleContext) RecordMeowSourceObjectMapping(source, object string) {
	if !MeowSourceGlobsEnabled(b.Config()) {
		return
	}
	b.meowSourceGlobMu.Lock()
	defer b.meowSourceGlobMu.Unlock()
	if b.meowSourceObjects == nil {
		b.meowSourceObjects = make(map[string]string)
	}
	b.meowSourceObjects[source] = object
}

func (b *baseModuleContext) GlobWithDepsForMeowSource(args pathtools.GlobArgs) ([]string, error) {
	if !MeowSourceGlobsEnabled(b.Config()) {
		return b.Glob(args)
	}
	globContext, ok := b.bp.(interface {
		GlobWithDepsForMeowSource(pathtools.GlobArgs) ([]string, error)
	})
	if !ok {
		return nil, fmt.Errorf("Meow source glob refresh is unavailable for %q", args.Pattern)
	}
	matches, err := globContext.GlobWithDepsForMeowSource(args)
	if err != nil {
		return nil, err
	}
	files := matches[:0]
	for _, match := range matches {
		if !strings.HasSuffix(match, "/") {
			files = append(files, match)
		}
	}
	matches = files
	if len(matches) == 0 {
		// No action/template can be emitted for an initially empty source set.
		// Keep Soong invalidation until a seed action exists; never silently
		// suppress reanalysis for a glob the executor cannot yet consume.
		_, err := b.Glob(args)
		return matches, err
	}
	b.meowSourceGlobMu.Lock()
	b.meowSourceGlobs = append(b.meowSourceGlobs, meowSourceGlob{
		pattern:  args.Pattern,
		excludes: slices.Clone(args.Excludes),
		matches:  slices.Clone(matches),
	})
	b.meowSourceGlobMu.Unlock()
	return matches, nil
}

func (b *baseModuleContext) GlobWithDepsForMeowAapt(pattern string, excludes []string) ([]string, error) {
	if !MeowSourceGlobsEnabled(b.Config()) {
		return b.Glob(pathtools.GlobArgs{Pattern: pattern, Excludes: excludes})
	}
	globContext, ok := b.bp.(interface {
		GlobWithDepsForMeowSource(pathtools.GlobArgs) ([]string, error)
	})
	if !ok {
		return nil, fmt.Errorf("Meow aapt resource glob refresh is unavailable for %q", pattern)
	}
	matches, err := globContext.GlobWithDepsForMeowSource(pathtools.GlobArgs{Pattern: pattern, Excludes: excludes})
	if err != nil {
		return nil, err
	}
	files := matches[:0]
	for _, match := range matches {
		if !strings.HasSuffix(match, "/") {
			files = append(files, match)
		}
	}
	matches = files
	if len(matches) == 0 {
		_, err := b.Glob(pathtools.GlobArgs{Pattern: pattern, Excludes: excludes})
		return matches, err
	}
	b.meowSourceGlobMu.Lock()
	for _, existing := range b.meowAaptGlobs {
		if existing.pattern == pattern && slices.Equal(existing.excludes, excludes) {
			b.meowSourceGlobMu.Unlock()
			return matches, nil
		}
	}
	b.meowAaptGlobs = append(b.meowAaptGlobs, meowSourceGlob{
		pattern:  pattern,
		excludes: slices.Clone(excludes),
		matches:  slices.Clone(matches),
	})
	b.meowSourceGlobMu.Unlock()
	return matches, nil
}

// RecordMeowAaptOutputMapping records the flat output produced for a resource.
func (b *baseModuleContext) RecordMeowAaptOutputMapping(source, output, resourceDir, outputDir string) {
	if !MeowSourceGlobsEnabled(b.Config()) {
		return
	}
	b.meowSourceGlobMu.Lock()
	defer b.meowSourceGlobMu.Unlock()
	if b.meowAaptOutputs == nil {
		b.meowAaptOutputs = make(map[string]meowAaptOutput)
	}
	b.meowAaptOutputs[source] = meowAaptOutput{
		output: output, resourceDir: resourceDir, outputDir: outputDir,
	}
}

func (b *baseModuleContext) meowAaptBinding(inputs Paths, compile bool) string {
	if !MeowSourceGlobsEnabled(b.Config()) {
		return ""
	}
	b.meowSourceGlobMu.Lock()
	defer b.meowSourceGlobMu.Unlock()
	if len(b.meowAaptGlobs) == 0 || len(b.meowAaptOutputs) == 0 {
		return ""
	}
	inputSet := make(map[string]struct{}, len(inputs))
	for _, input := range inputs {
		inputSet[input.String()] = struct{}{}
	}
	type encodedGroup struct {
		glob    meowSourceGlob
		outputs []meowAaptOutput
	}
	var groups []encodedGroup
	for _, glob := range b.meowAaptGlobs {
		if len(glob.matches) == 0 {
			continue
		}
		selected := false
		complete := true
		group := encodedGroup{glob: glob}
		for _, source := range glob.matches {
			mapping, ok := b.meowAaptOutputs[source]
			if !ok {
				complete = false
				break
			}
			if compile {
				if _, ok := inputSet[source]; ok {
					selected = true
				}
			} else if _, ok := inputSet[mapping.output]; ok {
				selected = true
			} else {
				complete = false
				break
			}
			group.outputs = append(group.outputs, mapping)
		}
		if complete && selected {
			groups = append(groups, group)
		}
	}
	if len(groups) == 0 {
		return ""
	}
	var data strings.Builder
	data.WriteString("A1\n")
	data.WriteString(strconv.Itoa(len(groups)))
	data.WriteByte('\n')
	for _, group := range groups {
		if b.meowHandledAaptGlobs == nil {
			b.meowHandledAaptGlobs = make(map[string]uint8)
		}
		var handled uint8 = 2
		if compile {
			handled = 1
		}
		b.meowHandledAaptGlobs[meowSourceGlobKey(group.glob)] |= handled
		if len(group.outputs) == 0 {
			continue
		}
		data.WriteString(group.glob.pattern)
		data.WriteByte('\n')
		data.WriteString(strconv.Itoa(len(group.glob.excludes)))
		data.WriteByte('\n')
		for _, exclude := range group.glob.excludes {
			data.WriteString(exclude)
			data.WriteByte('\n')
		}
		data.WriteString(group.outputs[0].resourceDir)
		data.WriteByte('\n')
		data.WriteString(group.outputs[0].outputDir)
		data.WriteByte('\n')
		data.WriteString(strconv.Itoa(len(group.outputs)))
		data.WriteByte('\n')
		for _, mapping := range group.outputs {
			// Source paths correspond to the glob match order.
			for _, source := range group.glob.matches {
				if b.meowAaptOutputs[source] == mapping {
					data.WriteString(source)
					data.WriteByte('\n')
					data.WriteString(mapping.output)
					data.WriteByte('\n')
					break
				}
			}
		}
	}
	return base64.RawStdEncoding.EncodeToString([]byte(data.String()))
}

func (b *baseModuleContext) meowSourceGlobBinding(inputs Paths) (string, Paths) {
	if !MeowSourceGlobsEnabled(b.Config()) {
		return "", inputs
	}
	b.meowSourceGlobMu.Lock()
	defer b.meowSourceGlobMu.Unlock()
	if len(b.meowSourceGlobs) == 0 || len(inputs) == 0 {
		return "", inputs
	}
	inputSet := make(map[string]struct{}, len(inputs))
	for _, input := range inputs {
		inputSet[input.String()] = struct{}{}
	}
	var relevantGlobs []meowSourceGlob
	for _, glob := range b.meowSourceGlobs {
		// Only refresh a glob on an edge when that edge explicitly consumes
		// the glob's complete current result. Per-file and sharded actions
		// must not receive the whole glob result just because one member
		// happens to be among their inputs.
		if len(glob.matches) == 0 {
			continue
		}
		// Object-producing actions are instantiated individually. In
		// particular a single-member source glob must not turn its one compile
		// action into a whole-input collection after a second source appears.
		hasObjects := false
		for _, match := range glob.matches {
			if _, ok := b.meowSourceObjects[match]; ok {
				hasObjects = true
				break
			}
		}
		if hasObjects {
			continue
		}
		allMatchesAreInputs := true
		for _, match := range glob.matches {
			if _, ok := inputSet[match]; !ok {
				allMatchesAreInputs = false
				break
			}
		}
		if allMatchesAreInputs {
			relevantGlobs = append(relevantGlobs, glob)
		}
	}
	if len(relevantGlobs) == 0 {
		return "", inputs
	}
	for _, glob := range relevantGlobs {
		if b.meowHandledSourceGlobs == nil {
			b.meowHandledSourceGlobs = make(map[string]bool)
		}
		b.meowHandledSourceGlobs[meowSourceGlobKey(glob)] = true
	}
	return encodeMeowInputGlobs(relevantGlobs), removeMeowGlobInputs(inputs, relevantGlobs)
}

// meowResourceGlobBinding is used by rules that consume raw resources through
// $in (or its response file), rather than embedding the paths in a command.
func (b *baseModuleContext) meowResourceGlobBinding(inputs Paths, archive bool) (string, Paths) {
	if !MeowSourceGlobsEnabled(b.Config()) || len(inputs) == 0 {
		return "", inputs
	}
	b.meowSourceGlobMu.Lock()
	defer b.meowSourceGlobMu.Unlock()
	inputSet := make(map[string]bool, len(inputs))
	for _, input := range inputs {
		inputSet[input.String()] = true
	}
	var groups []meowSourceGlob
	for _, glob := range b.meowAaptGlobs {
		if len(glob.matches) == 0 || (archive && len(glob.matches) != len(inputSet)) {
			continue
		}
		complete := true
		for _, path := range glob.matches {
			if !inputSet[path] {
				complete = false
				break
			}
		}
		if complete {
			groups = append(groups, glob)
			if archive {
				if b.meowHandledAaptGlobs == nil {
					b.meowHandledAaptGlobs = make(map[string]uint8)
				}
				// A stable archive output represents the entire set to all the
				// link and packaging actions; no per-file flat edges escape.
				b.meowHandledAaptGlobs[meowSourceGlobKey(glob)] = 3
			}
		}
	}
	if len(groups) == 0 {
		return "", inputs
	}
	return encodeMeowInputGlobs(groups), removeMeowGlobInputs(inputs, groups)
}

// MeowAaptResourceArchiveBinding claims a complete raw resource set for a
// single archive producer. Partial sets, such as product-filtered resources,
// have to use the ordinary per-file rules instead.
func MeowAaptResourceArchiveBinding(ctx ModuleContext, inputs Paths) string {
	if !ctx.Config().IsEnvTrue("MEOW_DYNAMIC_GLOBS") {
		return ""
	}
	if module, ok := ctx.(interface {
		meowResourceGlobBinding(Paths, bool) (string, Paths)
	}); ok {
		binding, static := module.meowResourceGlobBinding(inputs, true)
		if len(static) == 0 {
			return binding
		}
	}
	return ""
}

func removeMeowGlobInputs(inputs Paths, groups []meowSourceGlob) Paths {
	dynamic := make(map[string]bool)
	for _, glob := range groups {
		for _, path := range glob.matches {
			dynamic[path] = true
		}
	}
	return slices.DeleteFunc(slices.Clone(inputs), func(path Path) bool {
		return dynamic[path.String()]
	})
}

func encodeMeowInputGlobs(globs []meowSourceGlob) string {
	var data strings.Builder
	data.WriteString("G1\n")
	data.WriteString(strconv.Itoa(len(globs)))
	data.WriteByte('\n')
	for _, glob := range globs {
		data.WriteString(glob.pattern)
		data.WriteByte('\n')
		data.WriteString(strconv.Itoa(len(glob.excludes)))
		data.WriteByte('\n')
		for _, exclude := range glob.excludes {
			data.WriteString(exclude)
			data.WriteByte('\n')
		}
		// No previous members: the paths are absent from the serialized edge.
		data.WriteString("0\n")
	}
	return base64.RawStdEncoding.EncodeToString([]byte(data.String()))
}

func (b *baseModuleContext) meowSourceObjectBinding(inputs Paths) string {
	if !MeowSourceGlobsEnabled(b.Config()) {
		return ""
	}
	b.meowSourceGlobMu.Lock()
	defer b.meowSourceGlobMu.Unlock()
	if len(b.meowSourceGlobs) == 0 || len(b.meowSourceObjects) == 0 {
		return ""
	}
	inputSet := make(map[string]struct{}, len(inputs))
	for _, input := range inputs {
		inputSet[input.String()] = struct{}{}
	}
	var groups []meowSourceGlob
	for _, glob := range b.meowSourceGlobs {
		if len(glob.matches) == 0 {
			continue
		}
		complete := true
		for _, source := range glob.matches {
			object, ok := b.meowSourceObjects[source]
			if !ok {
				complete = false
				break
			}
			if _, ok := inputSet[object]; !ok {
				complete = false
				break
			}
		}
		if complete {
			groups = append(groups, glob)
		}
	}
	if len(groups) == 0 {
		return ""
	}
	var data strings.Builder
	data.WriteString("C1\n")
	data.WriteString(strconv.Itoa(len(groups)))
	data.WriteByte('\n')
	for _, glob := range groups {
		if b.meowHandledSourceGlobs == nil {
			b.meowHandledSourceGlobs = make(map[string]bool)
		}
		b.meowHandledSourceGlobs[meowSourceGlobKey(glob)] = true
		data.WriteString(glob.pattern)
		data.WriteByte('\n')
		data.WriteString(strconv.Itoa(len(glob.excludes)))
		data.WriteByte('\n')
		for _, exclude := range glob.excludes {
			data.WriteString(exclude)
			data.WriteByte('\n')
		}
		data.WriteString(strconv.Itoa(len(glob.matches)))
		data.WriteByte('\n')
		for _, source := range glob.matches {
			data.WriteString(source)
			data.WriteByte('\n')
			data.WriteString(b.meowSourceObjects[source])
			data.WriteByte('\n')
		}
	}
	return base64.RawStdEncoding.EncodeToString([]byte(data.String()))
}

func EqualModules(m1, m2 ModuleOrProxy) bool {
	return blueprint.EqualModules(m1, m2)
}

func (b *baseModuleContext) OtherModuleName(m ModuleOrProxy) string {
	return b.bp.OtherModuleName(m)
}
func (b *baseModuleContext) OtherModuleDir(m ModuleOrProxy) string {
	return b.bp.OtherModuleDir(m)
}
func (b *baseModuleContext) OtherModuleErrorf(m ModuleOrProxy, fmt string, args ...interface{}) {
	b.bp.OtherModuleErrorf(m, fmt, args...)
}
func (b *baseModuleContext) OtherModuleDependencyTag(m ModuleOrProxy) blueprint.DependencyTag {
	return b.bp.OtherModuleDependencyTag(m)
}
func (b *baseModuleContext) OtherModuleSubDir(m ModuleOrProxy) string {
	return b.bp.OtherModuleSubDir(m)
}
func (b *baseModuleContext) OtherModuleExists(name string) bool { return b.bp.OtherModuleExists(name) }
func (b *baseModuleContext) OtherModuleDependencyVariantExists(variations []blueprint.Variation, name string) bool {
	return b.bp.OtherModuleDependencyVariantExists(variations, name)
}

func (b *baseModuleContext) OtherModuleDependencyExactVariantExists(variations []blueprint.Variation, name string) bool {
	return b.bp.OtherModuleDependencyExactVariantExists(variations, name)
}
func (b *baseModuleContext) OtherModuleFarDependencyVariantExists(variations []blueprint.Variation, name string) bool {
	return b.bp.OtherModuleFarDependencyVariantExists(variations, name)
}
func (b *baseModuleContext) OtherModuleReverseDependencyVariantExists(name string) bool {
	return b.bp.OtherModuleReverseDependencyVariantExists(name)
}
func (b *baseModuleContext) OtherModuleType(m ModuleOrProxy) string {
	return b.bp.OtherModuleType(m)
}

func (b *baseModuleContext) otherModuleProvider(m ModuleOrProxy, provider blueprint.AnyProviderKey) (any, bool) {
	return b.bp.OtherModuleProvider(m, provider)
}

func (b *baseModuleContext) OtherModuleHasProvider(m ModuleOrProxy, provider blueprint.AnyProviderKey) bool {
	return b.bp.OtherModuleHasProvider(m, provider)
}

func (b *baseModuleContext) OtherModuleIsAutoGenerated(m ModuleOrProxy) bool {
	return b.bp.OtherModuleIsAutoGenerated(m)
}

func (b *baseModuleContext) provider(provider blueprint.AnyProviderKey) (any, bool) {
	return b.bp.Provider(provider)
}

func (b *baseModuleContext) setProvider(provider blueprint.AnyProviderKey, value any) {
	b.bp.SetProvider(provider, value)
}

func (b *baseModuleContext) GetDirectDepProxyWithTag(name string, tag blueprint.DependencyTag) ModuleProxy {
	if module := b.bp.GetDirectDepProxyWithTag(name, tag); !module.IsNil() {
		return ModuleProxy{module}
	}
	return ModuleProxy{}
}

func (b *baseModuleContext) blueprintBaseModuleContext() blueprint.BaseModuleContext {
	return b.bp
}

func (b *baseModuleContext) AddMissingDependencies(deps []string) {
	if deps != nil {
		missingDeps := &b.Module().base().commonProperties.MissingDeps
		*missingDeps = append(*missingDeps, deps...)
		*missingDeps = FirstUniqueStrings(*missingDeps)
	}
}

func (b *baseModuleContext) checkedMissingDeps() bool {
	return b.Module().base().commonProperties.CheckedMissingDeps
}

func (b *baseModuleContext) getMissingDependencies() []string {
	checked := &b.Module().base().commonProperties.CheckedMissingDeps
	*checked = true
	var missingDeps []string
	missingDeps = append(missingDeps, b.Module().base().commonProperties.MissingDeps...)
	missingDeps = append(missingDeps, b.bp.EarlyGetMissingDependencies()...)
	missingDeps = FirstUniqueStrings(missingDeps)
	return missingDeps
}

type AllowDisabledModuleDependency interface {
	blueprint.DependencyTag
	AllowDisabledModuleDependency(target Module) bool
	AllowDisabledModuleDependencyProxy(ctx OtherModuleProviderContext, target ModuleProxy) bool
}

type AlwaysAllowDisabledModuleDependencyTag struct{}

func (t AlwaysAllowDisabledModuleDependencyTag) AllowDisabledModuleDependency(Module) bool {
	return true
}

func (t AlwaysAllowDisabledModuleDependencyTag) AllowDisabledModuleDependencyProxy(OtherModuleProviderContext, ModuleProxy) bool {
	return true
}

func (b *baseModuleContext) validateAndroidModule(module blueprint.Module, tag blueprint.DependencyTag, strict bool) Module {
	aModule, _ := module.(Module)

	if !strict {
		return aModule
	}

	if aModule == nil {
		panic(fmt.Errorf("module %q (%#v) not an android module", b.OtherModuleName(module), tag))
	}

	if !aModule.Enabled(b) {
		if t, ok := tag.(AllowDisabledModuleDependency); !ok || !t.AllowDisabledModuleDependency(aModule) {
			if b.Config().AllowMissingDependencies() {
				b.AddMissingDependencies([]string{b.OtherModuleName(aModule)})
			} else {
				b.ModuleErrorf("depends on disabled module %q", b.OtherModuleName(aModule))
			}
		}
		return nil
	}
	return aModule
}

func (b *baseModuleContext) validateAndroidModuleProxy(
	module blueprint.ModuleProxy, tag blueprint.DependencyTag, strict bool) ModuleProxy {
	aModule := ModuleProxy{module}

	if !strict {
		return aModule
	}

	if !OtherModulePointerProviderOrDefault(b, module, CommonModuleInfoProvider).Enabled {
		if t, ok := tag.(AllowDisabledModuleDependency); !ok || !t.AllowDisabledModuleDependencyProxy(b, aModule) {
			if b.Config().AllowMissingDependencies() {
				b.AddMissingDependencies([]string{b.OtherModuleName(aModule)})
			} else {
				b.ModuleErrorf("depends on disabled module %q", b.OtherModuleName(aModule))
			}
		}
		return ModuleProxy{}
	}

	return aModule
}

func (b *baseModuleContext) getDirectDepsProxyInternal(name string, tag blueprint.DependencyTag) []ModuleProxy {
	var deps []ModuleProxy
	b.VisitDirectDepsProxy(func(module ModuleProxy) {
		if OtherModulePointerProviderOrDefault(b, module, CommonModuleInfoProvider).BaseModuleName == name {
			returnedTag := b.OtherModuleDependencyTag(module)
			if tag == nil || returnedTag == tag {
				deps = append(deps, module)
			}
		}
	})
	return deps
}

func (b *baseModuleContext) GetDirectDepsProxyWithTag(tag blueprint.DependencyTag) []ModuleProxy {
	var deps []ModuleProxy
	b.VisitDirectDepsProxy(func(module ModuleProxy) {
		if b.OtherModuleDependencyTag(module) == tag {
			deps = append(deps, module)
		}
	})
	return deps
}

func (b *baseModuleContext) visitDirectDeps(visit func(Module)) {
	b.bp.VisitDirectDeps(func(module blueprint.Module) {
		if aModule := b.validateAndroidModule(module, b.bp.OtherModuleDependencyTag(module), b.strictVisitDeps); aModule != nil {
			visit(aModule)
		}
	})
}

func (b *baseModuleContext) VisitDirectDepsProxy(visit func(ModuleProxy)) {
	b.bp.VisitDirectDepsProxy(func(module blueprint.ModuleProxy) {
		if aModule := b.validateAndroidModuleProxy(module, b.bp.OtherModuleDependencyTag(module), b.strictVisitDeps); !aModule.IsNil() {
			visit(aModule)
		}
	})
}

func (b *baseModuleContext) VisitDirectDepsProxyAllowDisabled(visit func(proxy ModuleProxy)) {
	b.bp.VisitDirectDepsProxy(visitProxyAdaptor(visit))
}

func (b *baseModuleContext) visitDirectDepsWithTag(tag blueprint.DependencyTag, visit func(Module)) {
	b.bp.VisitDirectDeps(func(module blueprint.Module) {
		if b.bp.OtherModuleDependencyTag(module) == tag {
			if aModule := b.validateAndroidModule(module, tag, b.strictVisitDeps); aModule != nil {
				visit(aModule)
			}
		}
	})
}

func (b *baseModuleContext) VisitDirectDepsProxyWithTag(tag blueprint.DependencyTag, visit func(proxy ModuleProxy)) {
	b.bp.VisitDirectDepsProxy(func(module blueprint.ModuleProxy) {
		if b.bp.OtherModuleDependencyTag(module) == tag {
			if aModule := b.validateAndroidModuleProxy(module, tag, b.strictVisitDeps); !aModule.IsNil() {
				visit(aModule)
			}
		}
	})
}

func (b *baseModuleContext) walkDeps(visit func(Module, Module) bool) {
	b.walkPath = []Module{b.Module()}
	b.proxyWalkPath = nil
	b.tagPath = []blueprint.DependencyTag{}
	b.bp.WalkDeps(func(child, parent blueprint.Module) bool {
		childAndroidModule, _ := child.(Module)
		parentAndroidModule, _ := parent.(Module)
		if childAndroidModule != nil && parentAndroidModule != nil {
			// record walkPath before visit
			for b.walkPath[len(b.walkPath)-1] != parentAndroidModule {
				b.walkPath = b.walkPath[0 : len(b.walkPath)-1]
				b.tagPath = b.tagPath[0 : len(b.tagPath)-1]
			}
			b.walkPath = append(b.walkPath, childAndroidModule)
			b.tagPath = append(b.tagPath, b.OtherModuleDependencyTag(childAndroidModule))
			return visit(childAndroidModule, parentAndroidModule)
		} else {
			return false
		}
	})
	b.walkPath = nil
}

func (b *baseModuleContext) WalkDepsProxy(visit func(ModuleProxy, ModuleProxy) bool) {
	startProxy := blueprint.CreateModuleProxy(b.Module())
	b.proxyWalkPath = []ModuleProxy{{startProxy}}
	b.walkPath = nil
	b.tagPath = []blueprint.DependencyTag{}
	b.bp.WalkDepsProxy(func(child, parent blueprint.ModuleProxy) bool {
		childAndroidModule := ModuleProxy{child}
		parentAndroidModule := ModuleProxy{parent}
		// record walkPath before visit
		for b.proxyWalkPath[len(b.proxyWalkPath)-1] != parentAndroidModule {
			b.proxyWalkPath = b.proxyWalkPath[0 : len(b.proxyWalkPath)-1]
			b.tagPath = b.tagPath[0 : len(b.tagPath)-1]
		}
		b.proxyWalkPath = append(b.proxyWalkPath, childAndroidModule)
		b.tagPath = append(b.tagPath, b.OtherModuleDependencyTag(childAndroidModule))
		return visit(childAndroidModule, parentAndroidModule)
	})
	b.proxyWalkPath = nil
}

func (b *baseModuleContext) GetProxyWalkPath() []ModuleProxy {
	if b.proxyWalkPath == nil {
		panic("GetProxyWalkPath called from outside WalkDeps, did you mean GetWalkPath?")
	}
	return slices.Clone(b.proxyWalkPath)
}

func (b *baseModuleContext) GetTagPath() []blueprint.DependencyTag {
	return b.tagPath
}

func (b *baseModuleContext) IsPrimaryModule() bool {
	return b.bp.IsPrimaryModule()
}

func (b *baseModuleContext) IsFinalModule() bool {
	return b.bp.IsFinalModule()
}

// IsMetaDependencyTag returns true for cross-cutting metadata dependencies.
func IsMetaDependencyTag(tag blueprint.DependencyTag) bool {
	if tag == licenseKindTag {
		return true
	} else if tag == licensesTag {
		return true
	} else if tag == AcDepTag {
		return true
	}
	return false
}

// A regexp for removing boilerplate from BaseDependencyTag from the string representation of
// a dependency tag.
var tagCleaner = regexp.MustCompile(`\QBaseDependencyTag:{}\E(, )?`)

// PrettyPrintTag returns string representation of the tag, but prefers
// custom String() method if available.
func PrettyPrintTag(tag blueprint.DependencyTag) string {
	// Use tag's custom String() method if available.
	if stringer, ok := tag.(fmt.Stringer); ok {
		return stringer.String()
	}

	// Otherwise, get a default string representation of the tag's struct.
	tagString := fmt.Sprintf("%T: %+v", tag, tag)

	// Remove the boilerplate from BaseDependencyTag as it adds no value.
	tagString = tagCleaner.ReplaceAllString(tagString, "")
	return tagString
}

func (b *baseModuleContext) GetPathString(skipFirst bool) string {
	sb := strings.Builder{}
	tagPath := b.GetTagPath()
	var walkPath []ModuleOrProxy
	if b.walkPath != nil {
		for _, w := range b.walkPath {
			walkPath = append(walkPath, w)
		}
	} else if b.proxyWalkPath != nil {
		for _, w := range b.proxyWalkPath {
			walkPath = append(walkPath, w)
		}
	} else {
		panic(fmt.Errorf("GetPathString must be called inside WalkDeps or WalkDepsProxy"))
	}
	if !skipFirst {
		sb.WriteString(walkPath[0].String())
	}
	for i, m := range walkPath[1:] {
		sb.WriteString("\n")
		sb.WriteString(fmt.Sprintf("           via tag %s\n", PrettyPrintTag(tagPath[i])))
		sb.WriteString(fmt.Sprintf("    -> %s", m.String()))
	}
	return sb.String()
}

func (m *baseModuleContext) EvaluateConfiguration(condition proptools.ConfigurableCondition, property string) proptools.ConfigurableValue {
	return m.Module().ConfigurableEvaluator(m).EvaluateConfiguration(condition, property)
}
