// Package selfupdate asks GitHub for the latest release and updates a go install copy of
// the player. It asks GitHub on the user's "Check for updates" click, and once at start when
// the user has turned that on in Settings; it updates only on the user's "Update" click.
package selfupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/panedrone/go-upnp-player/internal/services"
)

// Module is what go install builds.
const Module = "github.com/panedrone/go-upnp-player/cmd/go-upnp-player"

const latestURL = "https://api.github.com/repos/panedrone/go-upnp-player/releases/latest"

// setupAsset is the installer's file name in a release.
const setupAsset = "go-upnp-player-setup.exe"

// Replaceable in tests.
var (
	httpDo = (&http.Client{Timeout: 10 * time.Second}).Do
	// runGo runs the go tool with the given arguments (env added to this process's own)
	// and returns its combined output
	runGo = func(ctx context.Context, env []string, args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "go", args...)
		if len(env) > 0 {
			cmd.Env = append(os.Environ(), env...)
		}
		hideWindow(cmd)
		return cmd.CombinedOutput()
	}
	// executable is the exe's path as it was when the process started. Asked later, Linux
	// answers from /proc/self/exe, which follows the file when an update has moved it
	// aside: the restart then started the old exe again (1.1.15, 2026-11-13).
	executable = func() (string, error) { return startedAs, startedErr }
)

var startedAs, startedErr = os.Executable()

// Latest asks GitHub for the latest release.
func Latest(ctx context.Context) (services.Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return services.Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "go-upnp-player")
	resp, err := httpDo(req)
	if err != nil {
		return services.Release{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return services.Release{}, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var r struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return services.Release{}, fmt.Errorf("GitHub's answer: %w", err)
	}
	rel := services.Release{Tag: r.TagName, PageURL: r.HTMLURL}
	for _, a := range r.Assets {
		if a.Name == setupAsset {
			rel.SetupURL = a.URL
		}
	}
	return rel, nil
}

// GoBinDir is where go install puts programs (GOBIN, else GOPATH\bin); empty without Go.
func GoBinDir(ctx context.Context) string {
	out, err := runGo(ctx, nil, "env", "GOBIN", "GOPATH")
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n")
	if len(lines) >= 1 && strings.TrimSpace(lines[0]) != "" {
		return strings.TrimSpace(lines[0])
	}
	if len(lines) >= 2 && strings.TrimSpace(lines[1]) != "" {
		gopath := strings.Split(strings.TrimSpace(lines[1]), string(os.PathListSeparator))[0]
		return filepath.Join(gopath, "bin")
	}
	return ""
}

// ExeDir is the folder of the running exe.
func ExeDir() string {
	exe, err := executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// LdFlags are the linker flags the running exe was built with, so the update is built
// the same way (the Windows build without a console needs -H=windowsgui).
func LdFlags() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range bi.Settings {
		if s.Key == "-ldflags" {
			return s.Value
		}
	}
	return ""
}

// replacedSuffix marks the previous exe moved aside during an update.
const replacedSuffix = ".replaced"

// GoInstall builds the latest version with go install over the running exe (@latest, not
// the tag the check saw: ADR-034), into the exe's own folder (GOBIN set to it), wherever
// that folder is (ADR-035). Windows keeps a running exe locked against overwriting but
// lets it be renamed, so it is moved aside first and put back if the build fails; the
// leftover is removed on the next start (RemoveLeftover).
func GoInstall(ctx context.Context) error {
	exe, err := executable()
	if err != nil {
		return err
	}
	aside := exe + replacedSuffix
	_ = os.Remove(aside)
	if err := os.Rename(exe, aside); err != nil {
		return fmt.Errorf("move the running exe aside: %w", err)
	}
	args := []string{"install"}
	if f := LdFlags(); f != "" {
		args = append(args, "-ldflags", f)
	}
	args = append(args, Module+"@latest")
	if out, err := runGo(ctx, []string{"GOBIN=" + filepath.Dir(exe)}, args...); err != nil {
		_ = os.Rename(aside, exe)
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return errors.New("go install: " + msg)
	}
	if _, err := os.Stat(exe); err != nil {
		_ = os.Rename(aside, exe)
		return fmt.Errorf("go install left no %s", filepath.Base(exe))
	}
	return nil
}

// Restart starts the freshly installed exe; it takes the port over from this process the
// way an update always does (ADR-012), and the open page reloads itself.
func Restart(args []string) error {
	exe, err := executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, append(append([]string(nil), args...), "-no-browser")...)
	detach(cmd)
	return cmd.Start()
}

// RemoveLeftover deletes the exe an earlier update moved aside.
func RemoveLeftover() {
	if exe, err := executable(); err == nil {
		_ = os.Remove(exe + replacedSuffix)
	}
}

// the answer to the last check: Open and Install act only on what it offered, never on
// a URL sent by the page
var (
	offerMu sync.Mutex
	offer   services.UpdateOffer
)

// Check asks GitHub for the latest release and tells what this copy can do about it.
func Check(ctx context.Context, current string, installed bool) (services.UpdateOffer, error) {
	rel, err := Latest(ctx)
	if err != nil {
		return services.UpdateOffer{}, err
	}
	hasGo := !installed && GoBinDir(ctx) != ""
	o := services.OfferUpdate(current, rel, services.UpdateKindOf(installed, hasGo))
	offerMu.Lock()
	offer = o
	offerMu.Unlock()
	return o, nil
}

// the check at start: started is set before it runs, done closes when it has an answer
var (
	startStarted atomic.Bool
	startDone    = make(chan struct{})
	startOffer   services.UpdateOffer // read only after startDone is closed
)

// CheckAtStart runs the check once at start. A failure is only logged: the user did not
// ask this time, and the button stays to ask again.
func CheckAtStart(ctx context.Context, current string, installed bool) {
	if !startStarted.CompareAndSwap(false, true) {
		return
	}
	defer close(startDone)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	o, err := Check(ctx, current, installed)
	if err != nil {
		log.Printf("update check at start: %v", err)
		return
	}
	startOffer = o
}

// StartOffer waits for the check at start and gives its answer when it found a newer
// version; false when it found none, failed, or did not run.
func StartOffer(ctx context.Context) (services.UpdateOffer, bool) {
	if !startStarted.Load() {
		return services.UpdateOffer{}, false
	}
	select {
	case <-startDone:
		return startOffer, startOffer.Newer
	case <-ctx.Done():
		return services.UpdateOffer{}, false
	}
}

// OfferedURL is the download or release page the last check offered; empty if none.
func OfferedURL() string {
	offerMu.Lock()
	defer offerMu.Unlock()
	if !offer.Newer {
		return ""
	}
	return offer.URL
}

// InstallOffered runs go install of the latest version once the last check offered one.
func InstallOffered(ctx context.Context) error {
	offerMu.Lock()
	o := offer
	offerMu.Unlock()
	if !o.Newer || o.Kind != services.UpdateByGo {
		return errors.New("no go install update was offered: check for updates first")
	}
	return GoInstall(ctx)
}
