package main

import (
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const repo = "woin201/Nivra-Client"
const releasesURL = "https://github.com/" + repo + "/releases"
const latestAPI = "https://api.github.com/repos/" + repo + "/releases/latest"
const maxPackage = 128 << 20

var stableVersion = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})(?:\.(0|[1-9][0-9]{0,5}))?$`)

func newer(tag, installed string) bool {
	a, b := stableVersion.FindStringSubmatch(tag), stableVersion.FindStringSubmatch(installed)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}

type fileAsset struct {
	Name   string
	URL    string `json:"browser_download_url"`
	Digest string
	Size   int64
}
type githubRelease struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []fileAsset
}
type upgrade struct {
	Tag  string
	File fileAsset
}

var noPackage = errors.New("У релиза нет проверяемого файла Nivra-Setup.exe.")

func selectUpgrade(r githubRelease) (upgrade, error) {
	if r.Draft || r.Prerelease {
		return upgrade{}, nil
	}
	if !stableVersion.MatchString(r.Tag) {
		return upgrade{}, errors.New("Неподдерживаемый тег релиза.")
	}
	if !newer(r.Tag, version) {
		return upgrade{}, nil
	}
	name := "Nivra-Setup.exe"
	for _, f := range r.Assets {
		if f.Name != name || f.URL != releasesURL+"/download/"+r.Tag+"/"+name || f.Size <= 0 || f.Size > maxPackage {
			continue
		}
		if !strings.HasPrefix(f.Digest, "sha256:") {
			continue
		}
		sum, e := hex.DecodeString(strings.TrimPrefix(f.Digest, "sha256:"))
		if e != nil || len(sum) != sha256.Size {
			continue
		}
		return upgrade{r.Tag, f}, nil
	}
	return upgrade{}, noPackage
}
func allowedRedirect(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
		return true
	}
	return false
}
func ghRequest(client *http.Client, endpoint string) (*http.Response, error) {
	request, e := http.NewRequest(http.MethodGet, endpoint, nil)
	if e != nil {
		return nil, e
	}
	request.Header.Set("User-Agent", "Nivra/"+version)
	if endpoint == latestAPI {
		request.Header.Set("Accept", "application/vnd.github+json")
	}
	c := *client
	c.CheckRedirect = func(r *http.Request, prev []*http.Request) error {
		if endpoint == latestAPI || len(prev) > 4 || !allowedRedirect(r.URL) {
			return errors.New("redirect denied")
		}
		return nil
	}
	response, e := c.Do(request)
	if e != nil {
		return nil, errors.New("Нет связи с GitHub. Попробуйте позже.")
	}
	if response.StatusCode != 200 {
		response.Body.Close()
		if response.StatusCode == 404 {
			return nil, errors.New("Релиз ещё недоступен на GitHub.")
		}
		return nil, fmt.Errorf("GitHub вернул HTTP %d.", response.StatusCode)
	}
	return response, nil
}
func checkLatest(client *http.Client) (upgrade, error) {
	resp, e := ghRequest(client, latestAPI)
	if e != nil {
		return upgrade{}, e
	}
	defer resp.Body.Close()
	var r githubRelease
	if e = json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&r); e != nil {
		return upgrade{}, errors.New("Не удалось прочитать данные релиза.")
	}
	return selectUpgrade(r)
}
func sameFile(path string, a fileAsset) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, a.Size+1))
	return e == nil && n == a.Size && strings.EqualFold(fmt.Sprintf("sha256:%x", h.Sum(nil)), a.Digest)
}
func saveRelease(client *http.Client, root string, u upgrade) (string, error) {
	verified, e := selectUpgrade(githubRelease{Tag: u.Tag, Assets: []fileAsset{u.File}})
	if e != nil || verified.Tag == "" {
		return "", noPackage
	}
	folder := filepath.Join(root, "Updates", u.Tag)
	if os.MkdirAll(folder, 0700) != nil {
		return "", errors.New("Не удалось создать папку обновлений.")
	}
	target := filepath.Join(folder, u.File.Name)
	if sameFile(target, u.File) {
		return target, nil
	}
	resp, e := ghRequest(client, u.File.URL)
	if e != nil {
		return "", e
	}
	defer resp.Body.Close()
	fail := errors.New("Загрузка прервана. Проверьте сеть и место на диске.")
	tmp, e := os.CreateTemp(folder, "download-*.part")
	if e != nil {
		return "", fail
	}
	path := tmp.Name()
	defer os.Remove(path)
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, u.File.Size+1))
	ce := tmp.Close()
	if e != nil || ce != nil {
		return "", fail
	}
	if n != u.File.Size || !strings.EqualFold(fmt.Sprintf("sha256:%x", h.Sum(nil)), u.File.Digest) {
		return "", errors.New("Размер или SHA-256 не совпадает. Загрузка отменена.")
	}
	binary, e := pe.Open(path)
	if e != nil {
		return "", errors.New("Повреждённый файл обновления.")
	}
	_, is64 := binary.OptionalHeader.(*pe.OptionalHeader64)
	_, is32 := binary.OptionalHeader.(*pe.OptionalHeader32)
	binary.Close()
	if !(is64 && binary.Machine == pe.IMAGE_FILE_MACHINE_AMD64 || is32 && binary.Machine == pe.IMAGE_FILE_MACHINE_I386) || binary.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 || binary.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		return "", noPackage
	}
	if os.Rename(path, target) != nil {
		return "", fail
	}
	return target, nil
}

type updateState struct {
	available     upgrade
	message, path string
	pending       bool
}

var updates updateState
var updateModes = []string{"Уведомлять", "Автозагрузка", "Выкл."}

func renderUpdates(st *State) {
	box(246, 151, 660, 150, 23, 29)
	label("Nivra  "+version, 266, 189, -22, bright, 300, 0)
	label("Windows x64     /     "+repo, 266, 217, 14, dim, 480, 0)
	if !updates.pending {
		button("Проверить", 749, 170, 137, 42, 15, false)
	}
	msg := updates.message
	if msg == "" {
		msg = "Проверка при запуске и каждые 6 часов."
	}
	if st.UpdateMode == 2 && updates.message == "" {
		msg = "Автоматическая проверка выключена."
	}
	label(msg, 266, 271, -15, accent, 615, 0)
	label("Когда выходит новая версия", 247, 344, -17, bright, 650, 0)
	segment(246, 365, 660, 49, 47, 16, st.UpdateMode, updateModes)
	label("Nivra-Setup.exe скачивается с GitHub и проверяется по SHA-256.", 247, 456, 15, 211, 655, 0)
	label("Выйдите через трей и запустите скачанный установщик.", 247, 484, 15, dim, 655, 0)
	button("Релизы на GitHub", 246, 530, 215, 48, 19, false)
	if !updates.pending && updates.available.Tag != "" {
		s := "Скачать " + updates.available.Tag
		if updates.path != "" {
			s = "Установить"
		}
		button(s, 674, 530, 232, 48, 33, true)
	}
}
func updateClient(download bool) *http.Client {
	t := 15 * time.Second
	if download {
		t = 4 * time.Minute
	}
	return &http.Client{Timeout: t}
}
