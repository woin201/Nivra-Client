package main

import (
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

type mockGitHub func(*http.Request) (*http.Response, error)

func (m mockGitHub) RoundTrip(req *http.Request) (*http.Response, error) { return m(req) }
func TestReleaseVersions(t *testing.T) {
	for _, s := range []string{"v1.1", "v1.0.1", "v2.0.0", "10.0.0"} {
		if !newer(s, "1.0") {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"v1.0", "1.0.0", "v0.9", "v1.1beta", "2.0-rc1", "v2.1/other", "1.2.3.4", "v1.01"} {
		if newer(s, "1.0") {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"http://github.com/download", "https://example.org/a", "https://github.com.example.org", "https://github.com:8001/a"} {
		u, _ := url.Parse(s)
		if allowedRedirect(u) {
			t.Fatal(s)
		}
	}
}
func TestUpdateDownload(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("MZ")
	b.Write(make([]byte, 58))
	binary.Write(&b, binary.LittleEndian, uint32(64))
	b.WriteString("PE\x00\x00")
	binary.Write(&b, binary.LittleEndian, pe.FileHeader{Machine: pe.IMAGE_FILE_MACHINE_AMD64, SizeOfOptionalHeader: 240, Characteristics: pe.IMAGE_FILE_EXECUTABLE_IMAGE})
	binary.Write(&b, binary.LittleEndian, pe.OptionalHeader64{Magic: 0x20b, NumberOfRvaAndSizes: 16})
	f := fileAsset{Name: "Nivra-Setup.exe", Size: int64(b.Len()), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(b.Bytes()))}
	f.URL = releasesURL + "/download/v1.2/" + f.Name
	r := githubRelease{Tag: "v1.2", Assets: []fileAsset{f}}
	bad := false
	c := &http.Client{Transport: mockGitHub(func(req *http.Request) (*http.Response, error) {
		var data []byte
		switch req.URL.String() {
		case latestAPI:
			data, _ = json.Marshal(r)
		case f.URL:
			data = b.Bytes()
			if bad {
				data = []byte(strings.Repeat("x", len(data)))
			}
		default:
			t.Fatalf("unexpected URL %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header)}, nil
	})}
	u, e := checkLatest(c)
	if e != nil || u.Tag != "v1.2" {
		t.Fatal(e)
	}
	folder := t.TempDir()
	p, e := saveRelease(c, folder, u)
	if e != nil || !sameFile(p, f) {
		t.Fatal(e)
	}
	bad = true
	if e = os.Remove(p); e != nil {
		t.Fatal(e)
	}
	if _, e = saveRelease(c, folder, u); e == nil {
		t.Fatal("corrupt EXE accepted")
	}
	if _, e = os.Stat(p); !os.IsNotExist(e) {
		t.Fatal("invalid download retained")
	}
	r.Prerelease = true
	if u, e = checkLatest(c); e != nil || u.Tag != "" {
		t.Fatal("prerelease")
	}
	r.Prerelease = false
	r.Assets[0].URL = "https://github.com/other/app/download"
	if _, e = checkLatest(c); e == nil {
		t.Fatal("incorrect repository")
	}
}
