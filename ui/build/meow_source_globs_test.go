/*
 * SPDX-FileCopyrightText: The uwuAOSP Project
 * SPDX-License-Identifier: Apache-2.0
 */

package build

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// These integration tests run only an explicitly supplied, rebuilt executor.
// They never compile Runa and must not silently use an old vendor binary.
type sourceSetFixture struct {
	t                     *testing.T
	dir, binary, manifest string
	manifestTime          int64
}

func newSourceSetFixture(t *testing.T) *sourceSetFixture {
	t.Helper()
	binary := os.Getenv("MEOW_TEST_RUNA")
	if binary == "" {
		t.Skip("set MEOW_TEST_RUNA to a rebuilt Runa to exercise runtime source sets")
	}
	absolute, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	return &sourceSetFixture{t: t, dir: t.TempDir(), binary: absolute}
}

func (f *sourceSetFixture) write(path, content string) {
	f.t.Helper()
	path = filepath.Join(f.dir, path)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *sourceSetFixture) remove(path string) {
	f.t.Helper()
	if err := os.Remove(filepath.Join(f.dir, path)); err != nil {
		f.t.Fatal(err)
	}
}

func (f *sourceSetFixture) graph(text string) {
	f.t.Helper()
	f.manifest = text
	f.write("build.ninja", text)
	info, err := os.Stat(filepath.Join(f.dir, "build.ninja"))
	if err != nil {
		f.t.Fatal(err)
	}
	f.manifestTime = info.ModTime().UnixNano()
}

func (f *sourceSetFixture) run() string {
	f.t.Helper()
	cmd := exec.Command(f.binary, "--source-globs", "-w", "dupbuild=err", "-w", "missingoutfile=err")
	cmd.Dir = f.dir
	// State is only a switch. It must not be read, and a legacy delta must
	// not override the runtime declarations during Meow execution.
	env := OsEnvironment()
	env.Set("MEOW_STATE_FILE", filepath.Join(f.dir, "does-not-exist.json"))
	env.Set("RUNA_GRAPH_DELTA_FILE", filepath.Join(f.dir, "does-not-exist.delta"))
	cmd.Env = []string(*env)
	output, err := cmd.CombinedOutput()
	if err != nil {
		f.t.Fatalf("Runa: %v\n%s", err, output)
	}
	data, err := os.ReadFile(filepath.Join(f.dir, "build.ninja"))
	if err != nil {
		f.t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(f.dir, "build.ninja"))
	if err != nil {
		f.t.Fatal(err)
	}
	if string(data) != f.manifest || info.ModTime().UnixNano() != f.manifestTime {
		f.t.Fatal("source membership rewrote the Ninja manifest")
	}
	return string(output)
}

func (f *sourceSetFixture) contents(path, want string) {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, path))
	if err != nil || string(data) != want {
		f.t.Fatalf("%s: got %q (%v), want %q", path, data, err, want)
	}
}

func sourceSetMetadata(text string) string {
	return base64.RawStdEncoding.EncodeToString([]byte(text))
}

func TestRuntimeSourceInputsWithoutGraphRewrite(t *testing.T) {
	for _, extension := range []string{"java", "kt"} {
		t.Run(extension, func(t *testing.T) {
			f := newSourceSetFixture(t)
			first := "src/a." + extension
			second := "src/nested/b." + extension
			f.write(first, "A\n")
			metadata := sourceSetMetadata("G1\n1\nsrc/**/*." + extension + "\n1\nsrc/**/excluded*." + extension + "\n1\n" + first + "\n")
			f.graph("rule collect\n  command = cat $in > $out\nbuild result: collect " + first + "\n  runa_source_globs = " + metadata + "\ndefault result\n")
			f.run()
			f.contents("result", "A\n")
			f.write(second, "B\n")
			f.write("src/nested/excluded_new."+extension, "EXCLUDED\n")
			f.run()
			f.contents("result", "A\nB\n")
			f.remove(first)
			f.run()
			f.contents("result", "B\n")
			if output := f.run(); !strings.Contains(output, "no work to do") {
				t.Fatalf("unchanged source set rebuilt: %s", output)
			}
			f.remove(second)
			f.run()
			f.contents("result", "")
		})
	}
}

func TestRuntimeCompileTemplatesWithoutGraphRewrite(t *testing.T) {
	f := newSourceSetFixture(t)
	f.write("src/a.cc", "A\n")
	metadata := sourceSetMetadata("C1\n1\nsrc/*.cc\n0\n1\nsrc/a.cc\nobj/src/a.o\n")
	// Older graphs can carry G1 even on a single-file compile action. It must
	// remain a template, not become a batch compile when another file appears.
	glob := sourceSetMetadata("G1\n1\nsrc/*.cc\n0\n1\nsrc/a.cc\n")
	f.graph("rule compile\n  command = mkdir -p obj/src && cat $source > $object && printf aux > $aux\n" +
		"rule collect\n  command = cat $in > $out\nrule archive\n  command = xargs cat < $out.rsp > $out\n  rspfile = $out.rsp\n  rspfile_content = $arObjs\n" +
		"build obj/src/a.o | obj/src/a.gcno: compile src/a.cc\n  source = src/a.cc\n  object = obj/src/a.o\n  aux = obj/src/a.gcno\n  runa_source_globs = " + glob + "\n" +
		"build result: collect obj/src/a.o\n  runa_dynamic_cpp = " + metadata + "\n" +
		"build archive: archive obj/src/a.o\n  arObjs = obj/src/a.o\n  runa_dynamic_cpp = " + metadata + "\ndefault result archive\n")
	f.run()
	f.contents("result", "A\n")
	f.write("src/b.cc", "B\n")
	f.run()
	f.contents("result", "A\nB\n")
	f.contents("archive", "A\nB\n")
	f.contents("obj/src/b.gcno", "aux")
	// The new output stem can start with the old one. Rewriting an object
	// path and then its stem must not accidentally turn a_extra into a_extra_extra.
	f.write("src/a_extra.cc", "E\n")
	f.run()
	f.contents("result", "A\nE\nB\n")
	f.contents("obj/src/a_extra.gcno", "aux")
	f.remove("src/a_extra.cc")
	f.run()
	f.contents("result", "A\nB\n")
	f.remove("src/a.cc")
	f.run()
	f.contents("result", "B\n")
	f.contents("archive", "B\n")
	if output := f.run(); !strings.Contains(output, "no work to do") {
		t.Fatalf("unchanged source set rebuilt: %s", output)
	}
}

func TestRuntimeResourceBatchWithoutGraphRewrite(t *testing.T) {
	f := newSourceSetFixture(t)
	f.write("res/values/a.xml", "A\n")
	f.write("res/values/b.xml", "B\n")
	metadata := sourceSetMetadata("A1\n1\nres/**/*.xml\n0\nres\nflat\n2\nres/values/a.xml\nflat/values_a.arsc.flat\nres/values/b.xml\nflat/values_b.arsc.flat\n")
	f.graph("rule compile\n  command = mkdir -p flat && for f in $in; do name=$$(basename $$f .xml); cat $$f > flat/values_$${name}.arsc.flat; done\n" +
		"rule collect\n  command = cat $in > $out\n" +
		"build flat/values_a.arsc.flat flat/values_b.arsc.flat: compile res/values/a.xml res/values/b.xml\n  runa_dynamic_aapt_inputs = " + metadata + "\n" +
		"build result: collect flat/values_a.arsc.flat flat/values_b.arsc.flat\n  runa_dynamic_aapt_compile = " + metadata + "\ndefault result\n")
	f.run()
	f.contents("result", "A\nB\n")
	f.write("res/values/c.xml", "C\n")
	f.remove("res/values/a.xml")
	f.run()
	f.contents("result", "B\nC\n")
	f.remove("res/values/b.xml")
	f.run()
	f.contents("result", "C\n")
	if output := f.run(); !strings.Contains(output, "no work to do") {
		t.Fatalf("unchanged resource set rebuilt: %s", output)
	}
}
