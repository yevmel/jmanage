package platform

import "testing"

func TestWindowsNames(t *testing.T) {
	if got := ExecutableName(Windows, "java"); got != "java.exe" {
		t.Fatalf("ExecutableName = %q", got)
	}
	if got := ShimFileName(Windows, "java"); got != "java.cmd" {
		t.Fatalf("ShimFileName = %q", got)
	}
	if got := ExecutableName("linux", "java"); got != "java" {
		t.Fatalf("Unix ExecutableName = %q", got)
	}
	if got := ShimFileName("linux", "java"); got != "java" {
		t.Fatalf("Unix ShimFileName = %q", got)
	}
}

func TestHasVolumeName(t *testing.T) {
	for _, path := range []string{"C:/jdk", "C:jdk", "D:\\jdk"} {
		if !HasVolumeName(path) {
			t.Errorf("HasVolumeName(%q) = false", path)
		}
	}
	if HasVolumeName("jdk-21") {
		t.Fatal("relative path has a volume name")
	}
}

func TestToolFromExecutable(t *testing.T) {
	tests := []struct {
		goos, name, want string
	}{
		{goos: Windows, name: `C:\jdk\bin\JAVA.EXE`, want: "java"},
		{goos: Windows, name: "javac", want: "javac"},
		{goos: "linux", name: "/usr/bin/java", want: "java"},
		{goos: "linux", name: "/usr/bin/java.exe", want: "java.exe"},
	}
	for _, test := range tests {
		got, ok := ToolFromExecutable(test.goos, test.name)
		if !ok || got != test.want {
			t.Errorf("ToolFromExecutable(%q, %q) = %q, %v; want %q", test.goos, test.name, got, ok, test.want)
		}
	}
	if _, ok := ToolFromExecutable(Windows, ""); ok {
		t.Fatal("empty executable name was accepted")
	}
}
