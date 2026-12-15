package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestEmbeddedCore(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 3; i++ {
		p, e := prepareCore(root)
		if e != nil || !sameFile(p, fileAsset{Size: coreSize, Digest: "sha256:" + coreSum}) {
			t.Fatal(p, e)
		}
		if i == 1 {
			if e = os.WriteFile(p, []byte("corrupt"), 0600); e != nil {
				t.Fatal(e)
			}
		}
		if i == 2 && runtime.GOOS == "windows" {
			out, e := exec.Command(p, "-v").CombinedOutput()
			if e != nil || !strings.Contains(string(out), "1.19.35") {
				t.Fatal(string(out), e)
			}
			t.Log(string(out))
		}
	}
}
