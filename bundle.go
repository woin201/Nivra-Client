package main

import (
	"archive/zip"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

//go:embed dist/mihomo-windows.zip dist/mihomo-source-v1.19.35.zip licenses/*.txt
var bundle embed.FS

const coreSum = "c9fd94ddd922bbf0151d046f3b3db4f4be02da9f8bfc32cf288acde0cd507f27"
const coreSize = 61241856

func prepareCore(root string) (string, error) {
	folder := filepath.Join(root, "Core", "1.19.35")
	if err := os.MkdirAll(folder, 0700); err != nil {
		return "", err
	}
	target := filepath.Join(folder, "mihomo.exe")
	expected := fileAsset{Size: coreSize, Digest: "sha256:" + coreSum}
	if sameFile(target, expected) {
		return target, nil
	}
	packed, err := bundle.Open("dist/mihomo-windows.zip")
	if err != nil {
		return "", err
	}
	defer packed.Close()
	stat, err := packed.Stat()
	if err != nil {
		return "", err
	}
	z, err := zip.NewReader(packed.(io.ReaderAt), stat.Size())
	if err != nil {
		return "", err
	}
	src, err := z.Open("mihomo-windows-amd64-compatible.exe")
	if err != nil {
		return "", err
	}
	defer src.Close()
	if err = installFile(target, src, coreSize, coreSum); err != nil {
		return "", err
	}
	for _, name := range []string{"licenses/LICENSE-mihomo.txt", "licenses/ThirdParty.txt", "dist/mihomo-source-v1.19.35.zip"} {
		data, e := bundle.ReadFile(name)
		if e != nil {
			return "", e
		}
		if e = os.WriteFile(filepath.Join(folder, filepath.Base(name)), data, 0600); e != nil {
			return "", e
		}
	}
	return target, nil
}

func installFile(target string, src io.Reader, size int64, sum string) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), "core-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(src, size+1))
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n != size || fmt.Sprintf("%x", h.Sum(nil)) != sum {
		return errors.New("Повреждено встроенное ядро Mihomo")
	}
	return os.Rename(tmp.Name(), target)
}
