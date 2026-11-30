package imagefx_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReleaseCheckNativeDependencySelection(t *testing.T) {
	realPC, err := exec.LookPath("pkg-config")
	if err != nil {
		t.Skip("pkg-config is unavailable")
	}
	script, err := os.ReadFile("taskfile")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		local     bool
		stale     bool
		partial   bool
		version   string
		wantBuild bool
		wantFail  bool
	}{
		{name: "missing local build", wantBuild: true},
		{name: "relocated local build", local: true, stale: true, wantBuild: true},
		{name: "incomplete local build", local: true, partial: true, wantBuild: true},
		{name: "valid local build", local: true},
		{name: "external pinned build", version: "2.3.3"},
		{name: "external wrong version", version: "9.0.0", wantFail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			bin := filepath.Join(root, "bin")
			native := filepath.Join(root, "tmp", "go-native")
			pcdir := filepath.Join(native, "lib", "pkgconfig")
			external := filepath.Join(root, "external")
			log := filepath.Join(root, "calls")
			template := filepath.Join(root, "template.pc")
			for _, dir := range []string{bin, pcdir, external, filepath.Join(root, "codec", "native")} {
				if err := os.MkdirAll(dir, 0755); err != nil {
					t.Fatal(err)
				}
			}
			write := func(path, data string, mode os.FileMode) {
				t.Helper()
				if err := os.WriteFile(path, []byte(data), mode); err != nil {
					t.Fatal(err)
				}
			}
			pc := func(prefix, version string) string {
				return fmt.Sprintf("prefix=%s\nName: zlib-ng\nDescription: release test\nVersion: %s\nLibs: -L${prefix}/lib -lz-ng\nCflags: -I${prefix}/include\n", prefix, version)
			}
			write(template, pc(native, "2.3.3"), 0644)
			write(filepath.Join(root, "taskfile"), string(script), 0755)
			write(filepath.Join(bin, "go"), "#!/bin/sh\nif [ \"$1\" = env ]; then printf '%s\\n' \"$TEST_PC_TOOL\"; else echo go-test >> \"$TEST_LOG\"; fi\n", 0755)
			write(filepath.Join(bin, "sh"), "#!/bin/sh\necho guest-check >> \"$TEST_LOG\"\n", 0755)
			wrapper := filepath.Join(bin, "custom pkg-config")
			write(wrapper, fmt.Sprintf("#!/bin/sh\necho pkg-config >> \"$TEST_LOG\"\nexec %q \"$@\"\n", realPC), 0755)
			write(filepath.Join(root, "codec", "native", "build.sh"), "#!/bin/sh\nset -e\necho build >> \"$TEST_LOG\"\nmkdir -p \"$1/lib/pkgconfig\" \"$1/include\"\ncp \"$TEST_TEMPLATE\" \"$1/lib/pkgconfig/zlib-ng.pc\"\ntouch \"$1/lib/libz-ng.a\" \"$1/include/zlib-ng.h\" \"$1/include/zconf-ng.h\" \"$1/include/zlib_name_mangling-ng.h\"\n", 0755)
			if tc.local {
				prefix := native
				if tc.stale {
					prefix = filepath.Join(root, "old-location")
				}
				write(filepath.Join(pcdir, "zlib-ng.pc"), pc(prefix, "2.3.3"), 0644)
				if err := os.MkdirAll(filepath.Join(native, "include"), 0755); err != nil {
					t.Fatal(err)
				}
				for _, f := range []string{"zlib-ng.h", "zconf-ng.h", "zlib_name_mangling-ng.h"} {
					if !(tc.partial && f == "zconf-ng.h") {
						write(filepath.Join(native, "include", f), "", 0644)
					}
				}
				write(filepath.Join(native, "lib", "libz-ng.a"), "", 0644)
			}
			pcpath := ""
			if tc.version != "" {
				write(filepath.Join(external, "zlib-ng.pc"), pc(external, tc.version), 0644)
				pcpath = external
			}
			cmd := exec.Command(filepath.Join(root, "taskfile"), "release:check")
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "PKG_CONFIG='"+wrapper+"'", "PKG_CONFIG_PATH="+pcpath, "PKG_CONFIG_LIBDIR="+filepath.Join(root, "empty"), "TEST_PC_TOOL="+wrapper, "TEST_LOG="+log, "TEST_TEMPLATE="+template)
			output, err := cmd.CombinedOutput()
			if (err != nil) != tc.wantFail {
				t.Fatalf("unexpected error %v: %s", err, output)
			}
			calls, _ := os.ReadFile(log)
			if !strings.Contains(string(calls), "pkg-config") {
				t.Fatalf("custom pkg-config was not used: %s", calls)
			}
			if strings.Contains(string(calls), "build") != tc.wantBuild {
				t.Fatalf("unexpected build calls: %s; output %s", calls, output)
			}
			if !tc.wantFail && !strings.Contains(string(calls), "go-test") {
				t.Fatalf("Go tests did not run: %s", calls)
			}
		})
	}
}
