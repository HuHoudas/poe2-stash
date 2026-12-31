package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Renseignée par outils/publier.py ; 0 = version de travail, jamais mise à jour.
var version = "0"

// Variables pour les tests seulement.
var (
	lastCommit = "https://api.github.com/repos/HuHoudas/poe2-stash/commits/main"
	rawRepo    = "https://raw.githubusercontent.com/HuHoudas/poe2-stash/"
)

const zipPath, manifestPath, exeName = "telecharger/PoE2-Stash-Valeur.zip", "telecharger/version.json", "PoE2-Stash-Valeur.exe"

type manifest struct {
	Version int64  `json:"version"`
	Sha256  string `json:"sha256"`
}

var updMu sync.Mutex

func (a *App) setUpd(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.upd = s
	a.notify()
}

func download(u string, limit int64, accept string) ([]byte, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "poe2-stash-valeur/"+version)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	c := http.Client{Timeout: 3 * time.Minute}
	r, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub a répondu %d", r.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = errors.New("fichier trop gros")
	}
	return b, err
}

func (a *App) watchUpdates() {
	if exe, err := os.Executable(); err == nil { // reste de la mise à jour précédente
		for range 20 {
			if err := os.Remove(exe + ".ancien"); err == nil || os.IsNotExist(err) {
				break
			}
			time.Sleep(500 * time.Millisecond)
		}
	}
	for {
		a.checkUpdate()
		time.Sleep(15 * time.Minute)
	}
}

func (a *App) checkUpdate() {
	if !updMu.TryLock() {
		return
	}
	defer updMu.Unlock()
	mine, _ := strconv.ParseInt(version, 10, 64)
	if mine == 0 {
		a.setUpd("version de travail")
		return
	}
	msg, err := a.update(mine)
	if err != nil {
		msg = "mise à jour impossible : " + err.Error()
	}
	a.setUpd(msg)
}

func (a *App) update(mine int64) (string, error) {
	// On vise un commit précis : le manifeste et le zip vont toujours ensemble.
	b, err := download(lastCommit, 200, "application/vnd.github.sha")
	if err != nil {
		return "", err
	}
	sha := strings.TrimSpace(string(b))
	if d, err := hex.DecodeString(sha); err != nil || len(d) != 20 {
		return "", errors.New("réponse de GitHub inattendue")
	}
	if b, err = download(rawRepo+sha+"/"+manifestPath, 10_000, ""); err != nil {
		return "", err
	}
	var m manifest
	if err = json.Unmarshal(b, &m); err != nil {
		return "", err
	}
	if m.Version <= mine {
		return "à jour, vérifié à " + time.Now().Format("15:04"), nil
	}
	a.setUpd("téléchargement de la nouvelle version…")
	if b, err = download(rawRepo+sha+"/"+zipPath, 60<<20, ""); err != nil {
		return "", err
	}
	if h := sha256.Sum256(b); hex.EncodeToString(h[:]) != m.Sha256 {
		return "", errors.New("fichier abîmé, rien n'a été changé")
	}
	exe, err := unzipExe(b)
	if err != nil {
		return "", err
	}
	return "", install(exe)
}

func unzipExe(b []byte) ([]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	f, err := z.Open(exeName)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 100<<20))
}

// Windows interdit d'écraser un exe lancé, mais permet de le renommer.
func install(b []byte) error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	if p, err := filepath.EvalSymlinks(me); err == nil {
		me = p
	}
	tmp, old := me+".nouveau", me+".ancien"
	if err = os.WriteFile(tmp, b, 0o755); err != nil {
		return err
	}
	os.Remove(old)
	if err = os.Rename(me, old); err != nil {
		os.Remove(tmp)
		return err
	}
	back := func() {
		os.Remove(me)
		os.Rename(old, me)
	}
	if err = os.Rename(tmp, me); err != nil {
		back()
		return err
	}
	c := exec.Command(me, "--maj")
	c.Dir = filepath.Dir(me)
	if err = c.Start(); err != nil {
		back()
		return err
	}
	// La nouvelle version nous demande de quitter dès qu'elle démarre.
	time.Sleep(30 * time.Second)
	c.Process.Kill()
	c.Wait()
	back()
	return errors.New("la nouvelle version ne démarre pas, l'ancienne est gardée")
}
