package packaging

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite THIRD_PARTY_NOTICES.md")

const modulesHeading = "## Go modules linked into the binary\n"

// linkedModule is a module linked into qsc for at least one release target.
type linkedModule struct{ path, version, dir string }

func TestThirdPartyNotices(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not on PATH: cannot compute the linked modules")
	}
	committed := strings.ReplaceAll(read(t, "THIRD_PARTY_NOTICES.md"), "\r\n", "\n")
	head, _, ok := strings.Cut(committed, modulesHeading)
	if !ok {
		t.Fatalf("THIRD_PARTY_NOTICES.md lacks %q", strings.TrimSpace(modulesHeading))
	}
	if strings.ContainsAny(head, string([]rune{0x2014, 0x2013})) {
		t.Error("the hand written part of THIRD_PARTY_NOTICES.md contains an em or en dash")
	}

	generated := head + noticesBody(t, gobin, linkedModules(t, gobin))
	for _, want := range []string{"VT323", "SIL Open Font License", "Catppuccin", "## Go standard library", "The Go Authors. All rights reserved."} {
		if !strings.Contains(generated, want) {
			t.Errorf("THIRD_PARTY_NOTICES.md does not mention %q", want)
		}
	}
	if *update {
		if t.Failed() {
			t.Fatal("THIRD_PARTY_NOTICES.md was not rewritten: fix the errors above first")
		}
		if err := os.WriteFile(filepath.Join("..", "THIRD_PARTY_NOTICES.md"), []byte(generated), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if generated != committed {
		t.Fatalf("THIRD_PARTY_NOTICES.md is out of date; run: go test ./packaging -run TestThirdPartyNotices -update")
	}
}

// linkedModules returns the union of the modules linked for every release target, sorted by path and version.
func linkedModules(t *testing.T, gobin string) []linkedModule {
	t.Helper()
	byKey := map[string]linkedModule{}
	for _, target := range [][2]string{{"windows", "amd64"}, {"linux", "amd64"}, {"linux", "arm64"}} {
		cmd := exec.Command(gobin, "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", "./cmd/qsc")
		cmd.Dir = ".."
		cmd.Env = append(os.Environ(), "GOOS="+target[0], "GOARCH="+target[1], "CGO_ENABLED=0")
		out, err := cmd.Output()
		if err != nil && *update {
			t.Fatalf("go list failed, THIRD_PARTY_NOTICES.md was not rewritten: %v", err)
		}
		if err != nil {
			t.Skipf("go list failed (offline module cache?): %v", err)
		}
		found, err := parseLinkedModules(string(out))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range found {
			byKey[m.path+" "+m.version] = m
		}
	}
	mods := make([]linkedModule, 0, len(byKey))
	for _, key := range slices.Sorted(maps.Keys(byKey)) {
		mods = append(mods, byKey[key])
	}
	return mods
}

// parseLinkedModules reads the go list lines: module path, version and folder, separated by tabs.
func parseLinkedModules(out string) ([]linkedModule, error) {
	var mods []linkedModule
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 || slices.Contains(f, "") {
			return nil, fmt.Errorf("unexpected go list line %q: want a module path, version and folder", line)
		}
		mods = append(mods, linkedModule{f[0], f[1], f[2]})
	}
	return mods, nil
}

// noticesBody renders everything from the module list to the Go license.
func noticesBody(t *testing.T, gobin string, mods []linkedModule) string {
	t.Helper()
	var list, sections strings.Builder
	for _, m := range mods {
		names, texts := licenseFiles(t, m)
		fmt.Fprintf(&list, "- %s %s (%s)\n", m.path, m.version, spdx(t, m, names, texts))
		fmt.Fprintf(&sections, "## %s %s\n\n", m.path, m.version)
		for i, name := range names {
			sections.WriteString("### " + name + "\n\n" + fenced(texts[i]) + "\n")
		}
	}
	out, err := exec.Command(gobin, "env", "GOROOT").Output()
	if err != nil {
		t.Fatalf("go env GOROOT: %v", err)
	}
	goLicense, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	return modulesHeading + "\n" + list.String() + "\n" + sections.String() +
		"## Go standard library (BSD-3-Clause)\n\n" + fenced(strings.ReplaceAll(string(goLicense), "\r\n", "\n"))
}

// licenseFiles returns the license file names of a module root, sorted, and their texts with LF line endings.
func licenseFiles(t *testing.T, m linkedModule) (names, texts []string) {
	t.Helper()
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !isLicenseName(e.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(m.dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, e.Name())
		texts = append(texts, strings.ReplaceAll(string(b), "\r\n", "\n"))
	}
	if len(names) == 0 {
		t.Fatalf("%s %s has no license file in %s", m.path, m.version, m.dir)
	}
	return names, texts
}

func isLicenseName(name string) bool {
	up := strings.ToUpper(name)
	for _, p := range []string{"LICENSE", "LICENCE", "COPYING", "NOTICE"} {
		if strings.HasPrefix(up, p) {
			return true
		}
	}
	return up == "PATENTS"
}

// spdx detects the license of a module from its first LICENSE, LICENCE or COPYING file.
func spdx(t *testing.T, m linkedModule, names, texts []string) string {
	t.Helper()
	for i, name := range names {
		up := strings.ToUpper(name)
		if !strings.HasPrefix(up, "LICENSE") && !strings.HasPrefix(up, "LICENCE") && !strings.HasPrefix(up, "COPYING") {
			continue
		}
		switch text := texts[i]; {
		case strings.Contains(text, "Permission is hereby granted, free of charge"):
			return "MIT"
		case strings.Contains(text, "Redistribution and use in source and binary forms") && strings.Contains(text, "Neither the name"):
			return "BSD-3-Clause"
		}
		t.Errorf("%s %s: no SPDX rule matches %s; add a rule to spdx in packaging/notices_test.go", m.path, m.version, name)
		return "unknown"
	}
	t.Errorf("%s %s: no LICENSE, LICENCE or COPYING file to detect the license from", m.path, m.version)
	return "unknown"
}

// fenced wraps text in a text code block whose fence is longer than any backtick run inside it.
func fenced(text string) string {
	longest, run := 0, 0
	for _, r := range text {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := "```"
	if longest >= 3 {
		fence = strings.Repeat("`", longest+1)
	}
	return fence + "text\n" + text + "\n" + fence + "\n"
}

func TestParseLinkedModulesRejectsALineWithoutAFolder(t *testing.T) {
	mods, err := parseLinkedModules("a\tv1\t/x\n\nb\tv2\t/y\n")
	if err != nil || len(mods) != 2 || mods[1] != (linkedModule{"b", "v2", "/y"}) {
		t.Fatalf("modules = %v, %v; want a and b", mods, err)
	}
	if mods, err := parseLinkedModules("a\tv1\t/x\nb\tv2\t\n"); err == nil {
		t.Fatalf("modules = %v, want an error for b without a folder", mods)
	}
}
