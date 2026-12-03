/*
 * SPDX-FileCopyrightText: The uwuAOSP Project
 * SPDX-License-Identifier: Apache-2.0
 */

package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMeowPrepareDisablesIncrementalAnalysisByDefault(t *testing.T) {
	config := Config{&configImpl{incrementalBuildActions: true}}
	config.SetMeowPrepareMode()
	if config.incrementalBuildActions {
		t.Fatal("meow prepare must not restore incremental analysis state")
	}
	if !config.incrementalBuildActionsExplicitlySet {
		t.Fatal("meow prepare must mark its default cache policy as resolved")
	}
	if !config.UseMeowNinjaShards() {
		t.Fatal("meow prepare must use sharded Ninja output")
	}
	if config.UseIncrementalBuildActions() {
		t.Fatal("meow prepare must keep action caching opt-in")
	}
}

func TestMeowPrepareRespectsExplicitIncrementalAnalysis(t *testing.T) {
	env := Environment{environ: []string{"SOONG_INCREMENTAL_ANALYSIS=true"}}
	config := Config{&configImpl{
		environ:                              &env,
		incrementalBuildActions:              true,
		incrementalBuildActionsExplicitlySet: true,
	}}
	config.SetMeowPrepareMode()
	if !config.incrementalBuildActions {
		t.Fatal("meow prepare must preserve explicit incremental analysis opt-in")
	}
	if !config.UseIncrementalBuildActions() {
		t.Fatal("meow prepare must enable action caching when explicitly requested")
	}
}

func TestTraditionalBuildDoesNotUseMeowSoongOptimizations(t *testing.T) {
	config := Config{&configImpl{incrementalBuildActions: true}}
	if config.UseMeowNinjaShards() {
		t.Fatal("traditional builds must use the unsharded Ninja graph")
	}
	if config.UseIncrementalBuildActions() {
		t.Fatal("traditional builds must not restore meow action-cache state")
	}
}

func TestReadMeowProductPackages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "soong.variables")
	data := `{
  "PartitionVarsForSoongMigrationOnlyDoNotUse": {
    "ProductPackagesSet": {
      "all": {"ProductPackages": ["SystemUI", "framework-res"]}
    }
  }
}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	packages, err := readMeowProductPackages(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"SystemUI", "framework-res"}; !reflect.DeepEqual(packages, want) {
		t.Fatalf("got %v, want %v", packages, want)
	}
}

func TestStatMeowGraphFilesChangesFingerprint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "combined.ninja")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	_, first, err := statMeowGraphFiles(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("second graph"), 0600); err != nil {
		t.Fatal(err)
	}
	_, second, err := statMeowGraphFiles(path)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("graph fingerprint did not change")
	}
}

func TestCollectMeowGraphFilesIncludesShards(t *testing.T) {
	directory := t.TempDir()
	root := filepath.Join(directory, "build.product.ninja")
	shard := filepath.Join(directory, "build.product.0.ninja")
	other := filepath.Join(directory, "build.product.variables")
	for path, data := range map[string]string{
		root:  "subninja build.product.0.ninja\n",
		shard: "build output: rule input\n",
		other: "variables",
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	files, first, err := collectMeowGraphFiles(root, other)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[1].Path != shard {
		t.Fatalf("unexpected graph files: %v", files)
	}
	if err := os.WriteFile(shard, []byte("build changed: rule input\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, second, err := collectMeowGraphFiles(root, other)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("shard change did not invalidate graph fingerprint")
	}
}

func TestCollectMeowGraphFilesIncludesAdditionalFiles(t *testing.T) {
	directory := t.TempDir()
	root := filepath.Join(directory, "build.product.ninja")
	combined := filepath.Join(directory, "combined-product.ninja")
	if err := os.WriteFile(root, []byte("rule noop\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(combined, []byte("subninja build.product.ninja\n"), 0600); err != nil {
		t.Fatal(err)
	}
	files, first, err := collectMeowGraphFiles(root, combined)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[1].Path != combined {
		t.Fatalf("unexpected graph files: %v", files)
	}
	if err := os.WriteFile(combined, []byte("subninja changed.ninja\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, second, err := collectMeowGraphFiles(root, combined)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("additional graph file change did not invalidate graph fingerprint")
	}
}

func TestSameMeowGraphFilesExceptMutableBuildDate(t *testing.T) {
	expected := []meowGraphFile{
		{Path: "/out/build.ninja", Size: 10, ModTimeNano: 20},
		{Path: "/out/build_date.txt", Size: 11, ModTimeNano: 30},
	}
	current := append([]meowGraphFile(nil), expected...)
	current[1].Size = 10
	current[1].ModTimeNano = 40
	if !sameMeowGraphFilesExcept(current, expected, "/out/build_date.txt") {
		t.Fatal("mutable build date invalidated the graph")
	}
	current[0].Size++
	if sameMeowGraphFilesExcept(current, expected, "/out/build_date.txt") {
		t.Fatal("real graph change was ignored")
	}
}

func TestMeowCombinedNinjaUpdatesR8Pool(t *testing.T) {
	directory := t.TempDir()
	env := Environment{environ: []string{
		"OUT_DIR=" + directory,
		"NINJA_MEOW_R8_NUM_JOBS=7",
		"NINJA_MEOW_RUST_NUM_JOBS=5",
		"NINJA_MEOW_JAVA_NUM_JOBS=11",
		"NINJA_MEOW_KOTLIN_NUM_JOBS=6",
	}}
	config := Config{&configImpl{
		environ: &env, parallel: 18, katiSuffix: "-test", meowNinjaMode: true,
		meowCombinedNinjaFile: filepath.Join(directory, "meow", "test", "combined.ninja"),
	}}
	ctx := testContext()
	createCombinedBuildNinjaFile(ctx, config)
	data, err := os.ReadFile(config.CombinedNinjaFile())
	if err != nil {
		t.Fatal(err)
	}
	for _, pool := range []string{"pool meow_r8_pool\n depth = 7\n", "pool meow_rust_pool\n depth = 5\n", "pool meow_java_pool\n depth = 11\n", "pool meow_kotlin_pool\n depth = 6\n"} {
		if !strings.Contains(string(data), pool) {
			t.Fatalf("missing pool %q: %s", pool, data)
		}
	}
	env.Set("NINJA_MEOW_R8_NUM_JOBS", "9")
	createCombinedBuildNinjaFile(ctx, config)
	data, err = os.ReadFile(config.CombinedNinjaFile())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "pool meow_r8_pool\n depth = 9\n") {
		t.Fatalf("R8 pool was not updated: %s", data)
	}
}

func TestMeowStateDoesNotCarryDynamicGraph(t *testing.T) {
	// Existing GD1-era state is readable, but must not round-trip the large
	// mappings or cause a delta file to be consumed by the scheduler.
	var state meowState
	if err := json.Unmarshal([]byte(`{"version":7,"graph_delta_file":"old.delta","dynamic_cpp_mappings":[{"source":"a.cc"}],"dynamic_aapt_mappings":[{}],"dynamic_source_globs":[{}]}`), &state); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"graph_delta", "dynamic_cpp", "dynamic_aapt", "dynamic_source"} {
		if strings.Contains(string(data), field) {
			t.Fatalf("scheduler retained %s", field)
		}
	}
}

func TestMeowRequiresSourceSetExecutor(t *testing.T) {
	for _, executor := range []NinjaCommandType{NINJA_NINJA, NINJA_N2, NINJA_SISO} {
		config := Config{&configImpl{meowNinjaMode: true, ninjaCommand: executor, environ: OsEnvironment()}}
		args, err := meowSourceSetNinjaArgs(config)
		if executor == NINJA_NINJA {
			if err != nil || !reflect.DeepEqual(args, []string{"--source-globs"}) {
				t.Fatalf("missing required executor capability: %v %v", args, err)
			}
		} else if err == nil {
			t.Fatal("unsupported executor accepted for dynamic source sets")
		}
		config.meowNinjaMode = false
		args, err = meowSourceSetNinjaArgs(config)
		if err != nil || len(args) != 0 {
			t.Fatal("traditional build received dynamic flags")
		}
	}
}

func TestSourceMembershipDoesNotInvalidateMeowGraph(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "build.product.ninja")
	if err := os.WriteFile(manifest, []byte("# executor-managed glob\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, before, err := collectMeowGraphFiles(manifest)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "new.cc")
	if err := os.WriteFile(source, []byte("int x;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, added, err := collectMeowGraphFiles(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	_, removed, err := collectMeowGraphFiles(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if before != added || before != removed {
		t.Fatal("source membership invalidated scheduler graph identity")
	}
}

func TestMeowStateDoesNotParseManifestsOrGenerateDelta(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "meow", "state.json")
	datePath := filepath.Join(dir, "build_date.txt")
	env := Environment{environ: []string{
		"OUT_DIR=" + dir, "TARGET_PRODUCT=test", "TARGET_BUILD_VARIANT=user",
		"BUILD_DATETIME_FILE=" + datePath, "MEOW_STATE_FILE=" + statePath,
	}}
	newConfig := func() Config {
		return Config{&configImpl{environ: &env, targetDevice: "test", katiSuffix: "-test", buildDateTime: "123"}}
	}
	config := newConfig()
	// These includes cannot be resolved. Saving/restoring scheduler state must
	// stat the files, not attempt to parse their contents or traverse includes.
	for path, content := range map[string]string{
		config.CombinedNinjaFile():                            "subninja /nonexistent/meow-test.ninja\n",
		config.SoongNinjaFile():                               "subninja /nonexistent/meow-test-shard.ninja\n",
		config.SoongVarsFile():                                "{}",
		config.KatiEnvFile():                                  "",
		config.KatiBuildNinjaFile():                           "",
		config.KatiPackageNinjaFile():                         "",
		filepath.Join(config.ProductOut(), "all_modules.txt"): "module\n",
		datePath: "123\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := WriteMeowState(config, []string{"module"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(statePath + ".graph-delta"); !os.IsNotExist(err) {
		t.Fatalf("prepare generated a delta: %v", err)
	}
	if err := LoadMeowState(newConfig()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(statePath + ".graph-delta"); !os.IsNotExist(err) {
		t.Fatalf("load generated a delta: %v", err)
	}
	if err := os.WriteFile(config.SoongNinjaFile(), []byte("changed configuration\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LoadMeowState(newConfig()); err == nil || !strings.Contains(err.Error(), "graph changed") {
		t.Fatalf("configuration graph change was not rejected: %v", err)
	}
}
