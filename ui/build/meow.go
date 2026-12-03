/*
 * SPDX-FileCopyrightText: The uwuAOSP Project
 * SPDX-License-Identifier: Apache-2.0
 */

package build

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const meowStateVersion = 7

type meowGraphFile struct {
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	ModTimeNano int64  `json:"mod_time_nano"`
}

// Source sets belong to the executor's manifest, not to this scheduler state.
// Saving/loading state must not read or reconstruct Ninja edges.
type meowState struct {
	Version           int             `json:"version"`
	SourceRoot        string          `json:"source_root"`
	OutDir            string          `json:"out_dir"`
	ProductOut        string          `json:"product_out"`
	TargetProduct     string          `json:"target_product"`
	TargetDevice      string          `json:"target_device"`
	TargetRelease     string          `json:"target_release"`
	BuildVariant      string          `json:"build_variant"`
	BuildDateTime     string          `json:"build_date_time"`
	BuildDateTimeFile string          `json:"build_date_time_file"`
	KatiSuffix        string          `json:"kati_suffix"`
	SkipKatiNinja     bool            `json:"skip_kati_ninja"`
	CombinedNinja     string          `json:"combined_ninja"`
	SoongNinja        string          `json:"soong_ninja"`
	SoongVariables    string          `json:"soong_variables"`
	KatiEnvironment   string          `json:"kati_environment"`
	KatiBuildNinja    string          `json:"kati_build_ninja"`
	KatiPackageNinja  string          `json:"kati_package_ninja"`
	OriginalArgs      []string        `json:"original_args"`
	NinjaArgs         []string        `json:"ninja_args"`
	ProductPackages   []string        `json:"product_packages"`
	AllModules        []string        `json:"all_modules"`
	R8Modules         []string        `json:"r8_modules"`
	R8ModulesReady    bool            `json:"r8_modules_ready"`
	Dist              bool            `json:"dist"`
	GraphFingerprint  string          `json:"graph_fingerprint"`
	GraphFiles        []meowGraphFile `json:"graph_files"`
}

type meowProductVariables struct {
	PartitionVars struct {
		ProductPackagesSet map[string]struct {
			ProductPackages []string
		}
	} `json:"PartitionVarsForSoongMigrationOnlyDoNotUse"`
}

func absolutePath(path string) (string, error) {
	if filepath.IsAbs(path) {
		return filepath.Clean(path), nil
	}
	return filepath.Abs(path)
}

func readMeowProductPackages(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var variables meowProductVariables
	if err := json.Unmarshal(data, &variables); err != nil {
		return nil, err
	}
	packages := variables.PartitionVars.ProductPackagesSet["all"].ProductPackages
	sort.Strings(packages)
	return packages, nil
}

func readMeowLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Fields(string(data))
	sort.Strings(lines)
	return lines, nil
}

func statMeowGraphFiles(paths ...string) ([]meowGraphFile, string, error) {
	files := make([]meowGraphFile, 0, len(paths))
	hash := sha256.New()
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, "", err
		}
		file := meowGraphFile{Path: path, Size: info.Size(), ModTimeNano: info.ModTime().UnixNano()}
		files = append(files, file)
		fmt.Fprintf(hash, "%s\x00%d\x00%d\n", file.Path, file.Size, file.ModTimeNano)
	}
	return files, hex.EncodeToString(hash.Sum(nil)), nil
}

func collectMeowGraphFiles(soongNinja string, paths ...string) ([]meowGraphFile, string, error) {
	pattern := strings.TrimSuffix(soongNinja, filepath.Ext(soongNinja)) + ".*.ninja"
	shards, err := filepath.Glob(pattern)
	if err != nil {
		return nil, "", err
	}
	sort.Strings(shards)
	graphPaths := make([]string, 0, 1+len(shards)+len(paths))
	graphPaths = append(graphPaths, soongNinja)
	graphPaths = append(graphPaths, shards...)
	graphPaths = append(graphPaths, paths...)
	return statMeowGraphFiles(graphPaths...)
}

func sameMeowGraphFilesExcept(current, expected []meowGraphFile, mutablePath string) bool {
	if len(current) != len(expected) {
		return false
	}
	mutablePath = filepath.Clean(mutablePath)
	for index := range current {
		if filepath.Clean(current[index].Path) != filepath.Clean(expected[index].Path) {
			return false
		}
		if filepath.Clean(current[index].Path) == mutablePath {
			continue
		}
		if current[index].Size != expected[index].Size || current[index].ModTimeNano != expected[index].ModTimeNano {
			return false
		}
	}
	return true
}

// WriteMeowState records graph file identity, without parsing graph contents.
// The executor expands supported source globs when loading the manifest.
func WriteMeowState(config Config, originalArgs []string) error {
	statePath, ok := config.Environment().Get("MEOW_STATE_FILE")
	if !ok || statePath == "" {
		return fmt.Errorf("MEOW_STATE_FILE is not set")
	}
	sourceRoot := os.Getenv("TOP")
	if sourceRoot == "" {
		sourceRoot = "."
	}
	var err error
	if sourceRoot, err = absolutePath(sourceRoot); err != nil {
		return err
	}
	outDir, err := absolutePath(config.OutDir())
	if err != nil {
		return err
	}
	productOut, err := absolutePath(config.ProductOut())
	if err != nil {
		return err
	}
	combinedNinja, err := absolutePath(config.CombinedNinjaFile())
	if err != nil {
		return err
	}
	soongNinja, err := absolutePath(config.SoongNinjaFile())
	if err != nil {
		return err
	}
	soongVariables, err := absolutePath(config.SoongVarsFile())
	if err != nil {
		return err
	}
	katiEnvironment, err := absolutePath(config.KatiEnvFile())
	if err != nil {
		return err
	}
	katiBuildNinja, err := absolutePath(config.KatiBuildNinjaFile())
	if err != nil {
		return err
	}
	katiPackageNinja, err := absolutePath(config.KatiPackageNinjaFile())
	if err != nil {
		return err
	}
	buildDateTimeFile, ok := config.Environment().Get("BUILD_DATETIME_FILE")
	if !ok || buildDateTimeFile == "" {
		return fmt.Errorf("BUILD_DATETIME_FILE is not set")
	}
	buildDateTimeFile, err = absolutePath(buildDateTimeFile)
	if err != nil {
		return err
	}
	productPackages, err := readMeowProductPackages(soongVariables)
	if err != nil {
		return fmt.Errorf("read product packages: %w", err)
	}
	allModulesPath := filepath.Join(productOut, "all_modules.txt")
	allModules, err := readMeowLines(allModulesPath)
	if err != nil {
		return fmt.Errorf("read all modules: %w", err)
	}
	var r8Modules []string
	r8ModulesReady := false
	if r8ModulesPath, ok := config.Environment().Get("MEOW_R8_MODULES_FILE"); ok && r8ModulesPath != "" {
		if r8Modules, err = readMeowLines(r8ModulesPath); err != nil {
			if !os.IsNotExist(err) {
				return fmt.Errorf("read R8 modules: %w", err)
			}
		} else {
			r8ModulesReady = true
		}
	}
	graphFiles, fingerprint, err := collectMeowGraphFiles(
		soongNinja, combinedNinja, soongVariables, katiEnvironment, katiBuildNinja, katiPackageNinja,
		allModulesPath, buildDateTimeFile)
	if err != nil {
		return fmt.Errorf("stat build graph: %w", err)
	}
	targetRelease, _ := config.Environment().Get("TARGET_RELEASE")
	state := meowState{
		Version:           meowStateVersion,
		SourceRoot:        sourceRoot,
		OutDir:            outDir,
		ProductOut:        productOut,
		TargetProduct:     config.TargetProduct(),
		TargetDevice:      config.TargetDevice(),
		TargetRelease:     targetRelease,
		BuildVariant:      config.TargetBuildVariant(),
		BuildDateTime:     config.BuildDateTime(),
		BuildDateTimeFile: buildDateTimeFile,
		KatiSuffix:        config.KatiSuffix(),
		SkipKatiNinja:     config.SkipKatiNinja(),
		CombinedNinja:     combinedNinja,
		SoongNinja:        soongNinja,
		SoongVariables:    soongVariables,
		KatiEnvironment:   katiEnvironment,
		KatiBuildNinja:    katiBuildNinja,
		KatiPackageNinja:  katiPackageNinja,
		OriginalArgs:      append([]string(nil), originalArgs...),
		NinjaArgs:         append([]string(nil), config.NinjaArgs()...),
		ProductPackages:   productPackages,
		AllModules:        allModules,
		R8Modules:         r8Modules,
		R8ModulesReady:    r8ModulesReady,
		Dist:              config.Dist(),
		GraphFingerprint:  fingerprint,
		GraphFiles:        graphFiles,
	}
	statePath, err = absolutePath(statePath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(statePath), 0777); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(statePath), ".state-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0666); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, statePath)
}

// LoadMeowState restores product identity and verifies graph file identity.
// Older version-7 state may contain GD1 fields; they are intentionally ignored.
func LoadMeowState(config Config) error {
	statePath, ok := config.Environment().Get("MEOW_STATE_FILE")
	if !ok || statePath == "" {
		return fmt.Errorf("MEOW_STATE_FILE is not set")
	}
	data, err := os.ReadFile(statePath)
	if err != nil {
		return err
	}
	var state meowState
	if err := json.Unmarshal(data, &state); err != nil {
		return err
	}
	if state.Version != meowStateVersion {
		return fmt.Errorf("unsupported meow state version %d", state.Version)
	}
	if state.BuildDateTime == "" || state.BuildDateTimeFile == "" {
		return fmt.Errorf("meow state is missing build date information")
	}
	if state.TargetProduct != config.TargetProduct() {
		return fmt.Errorf("meow state product %q does not match %q", state.TargetProduct, config.TargetProduct())
	}
	outDir, err := absolutePath(config.OutDir())
	if err != nil {
		return err
	}
	if filepath.Clean(state.OutDir) != filepath.Clean(outDir) {
		return fmt.Errorf("meow output directory changed")
	}
	currentFiles, fingerprint, err := collectMeowGraphFiles(
		state.SoongNinja, state.CombinedNinja, state.SoongVariables, state.KatiEnvironment,
		state.KatiBuildNinja, state.KatiPackageNinja,
		filepath.Join(state.ProductOut, "all_modules.txt"), state.BuildDateTimeFile)
	if err != nil {
		return err
	}
	if fingerprint != state.GraphFingerprint &&
		!sameMeowGraphFilesExcept(currentFiles, state.GraphFiles, state.BuildDateTimeFile) {
		return fmt.Errorf("meow build graph changed")
	}
	config.SetTargetDevice(state.TargetDevice)
	config.SetKatiSuffix(state.KatiSuffix)
	config.SetSkipKatiNinja(state.SkipKatiNinja)
	config.buildDateTime = state.BuildDateTime
	config.Environment().Set("BUILD_DATETIME", state.BuildDateTime)
	config.Environment().Set("BUILD_DATETIME_FILE", state.BuildDateTimeFile)
	if combined, err := absolutePath(config.CombinedNinjaFile()); err != nil {
		return err
	} else if filepath.Clean(combined) != filepath.Clean(state.CombinedNinja) {
		return fmt.Errorf("meow combined Ninja path changed")
	}
	config.SetMeowCombinedNinjaFile(filepath.Join(state.OutDir, "meow", state.TargetProduct, "combined.ninja"))
	return nil
}
