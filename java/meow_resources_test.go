/*
 * SPDX-FileCopyrightText: The uwuAOSP Project
 * SPDX-License-Identifier: Apache-2.0
 */

package java

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"android/soong/android"
	"github.com/google/blueprint/pathtools"
)

func TestMeowResourceGlobsWithResourceProcessor(t *testing.T) {
	var fs android.MockFS
	result := android.GroupFixturePreparers(
		prepareForJavaTest,
		android.FixtureModifyEnv(func(env map[string]string) { env["MEOW_STATE_FILE"] = "meow-state.json" }),
		android.MockFS{
			"res/values/strings.xml":           nil,
			"res/layout/main.xml":              nil,
			"res-product/values/strings.xml":   nil,
			"res-keyguard/layout/keyguard.xml": nil,
			"dep-res/values/strings.xml":       nil,
		}.AddToFixture(),
		android.FixtureModifyMockFS(func(files android.MockFS) { fs = files }),
	).RunTestWithBp(t, `android_library {
		name: "resource-dep",
		use_resource_processor: true,
		resource_dirs: ["dep-res"],
		sdk_version: "current",
	}
	android_library {
		name: "sysui-res",
		use_resource_processor: true,
		static_libs: ["resource-dep"],
		resource_dirs: ["res-product", "res-keyguard", "res"],
		sdk_version: "current",
	}`)
	path := filepath.Join(t.TempDir(), "build.ninja")
	if err := result.TestContext.WriteGlobFile(path, time.Now()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path + ".globs")
	if err != nil {
		t.Fatal(err)
	}
	// Only resource glob membership changes; every other glob keeps its
	// original matches. Runtime-owned resource globs must be skipped.
	modified := make(map[string][]byte, len(fs))
	for name, content := range fs {
		modified[name] = content
	}
	delete(modified, "res/values/strings.xml")
	modified["res/values/new.xml"] = nil
	changed, err := pathtools.CheckForChangedGlobsForMeow(pathtools.MockFs(modified), bytes.NewReader(data), -1<<63)
	if err != nil || changed {
		t.Fatalf("resource membership invalidated graph: changed=%t err=%v", changed, err)
	}
	// Control: the same addition/deletion must be detected by ordinary Soong.
	changed, err = pathtools.CheckForChangedGlobs(pathtools.MockFs(modified), bytes.NewReader(data), -1<<63)
	if !changed || err == nil || !strings.Contains(err.Error(), "res/**/*") {
		t.Fatalf("ordinary glob check did not detect resource membership changes: changed=%t err=%v", changed, err)
	}
}
