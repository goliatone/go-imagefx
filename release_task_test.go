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

func TestReleaseRejectsConcurrentChanges(t *testing.T) {
	script, err := os.ReadFile("taskfile")
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"source", "head", "branch", "changelog"} {
		t.Run(change, func(t *testing.T) {
			// Only synthetic inputs enter this disposable Git repository.
			// The changelog stub always stops before any release commit.
			cmd := exec.Command("bash", "-eu", "-c", `
export HOME=$PWD GIT_CONFIG_NOSYSTEM=1
mkdir bin repo snapshots
export PATH="$PWD/bin:$PATH" TMPDIR="$PWD/snapshots" LIVE="$PWD/repo"
cat > bin/go <<'SH'
#!/bin/sh
set -e
case "$1" in
  env) echo pkg-config ;;
  mod) echo '{}' ;;
  test)
    case "$CHANGE" in
      source) echo changed > "$LIVE/input" ;;
      head) git -C "$LIVE" commit --quiet --allow-empty -m concurrent ;;
      branch) git -C "$LIVE" switch --quiet -c concurrent ;;
    esac ;;
esac
SH
printf '#!/bin/sh\necho 2.3.3\n' > bin/pkg-config
cat > bin/git-cliff <<'SH'
#!/bin/sh
[ "$CHANGE" = changelog ] || exit 42
echo changed > "$LIVE/input"
echo generated > "$4"
SH
chmod +x bin/*
cd repo
git init -q
git config user.name fixture
git config user.email fixture@example.invalid
git remote add origin "$HOME/disabled"
mkdir glyph preview
echo 0.1.0 > .version
echo original > input
echo original > CHANGELOG.md
echo 'test "$(cat input)" = original' > glyph/check-reproducible.sh
echo 'echo verified' > preview/check-reproducible.sh
git add .
git commit -qm fixture
if bash -c "$SCRIPT" ./taskfile release minor; then exit 1; fi
test "$(cat .version)" = 0.1.0
test "$(cat CHANGELOG.md)" = original
for dir in "$TMPDIR"/imagefx-release.*; do test ! -d "$dir"; done
`)
			cmd.Dir = t.TempDir()
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "SCRIPT=" + string(script), "CHANGE=" + change}
			output, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(output), "verified") || !strings.Contains(string(output), "Release aborted. Branch, HEAD or working tree changed") {
				t.Fatalf("expected successful snapshot checks and a guarded abort, got %v: %s", err, output)
			}
		})
	}
}
