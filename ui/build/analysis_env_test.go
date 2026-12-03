/*
 * SPDX-FileCopyrightText: The uwuAOSP Project
 * SPDX-License-Identifier: Apache-2.0
 */

package build

import (
	"os"
	"path/filepath"
	"testing"

	"android/soong/shared"
)

func TestWriteAnalysisEnvironmentFile(t *testing.T) {
	directory := t.TempDir()
	env := Environment{environ: []string{
		"OUT_DIR=" + directory,
		"SOONG_ANALYSIS_MEMORY_LIMIT_BYTES=17179869184",
		"SOONG_ANALYSIS_GC_PERCENT=75",
		"UNRELATED=1",
	}}
	config := Config{&configImpl{environ: &env}}
	if err := os.MkdirAll(config.SoongOutDir(), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeAnalysisEnvironmentFile(config, env.AsMap()); err != nil {
		t.Fatal(err)
	}
	data, err := shared.EnvFromFile(filepath.Join(config.SoongOutDir(), analysisEnvFile))
	if err != nil {
		t.Fatal(err)
	}
	if data.Entries["SOONG_ANALYSIS_MEMORY_LIMIT_BYTES"] != "17179869184" ||
		data.Entries["SOONG_ANALYSIS_GC_PERCENT"] != "75" {
		t.Fatalf("unexpected analysis environment: %#v", data.Entries)
	}
	if _, ok := data.Entries["UNRELATED"]; ok {
		t.Fatalf("unrelated entry was written: %#v", data.Entries)
	}
}
