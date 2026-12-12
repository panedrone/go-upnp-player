package selfupdate

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func swap[T any](t *testing.T, p *T, v T) {
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

func TestLatest(t *testing.T) {
	body := `{"tag_name":"v1.1.15","html_url":"https://github.com/x/releases/tag/v1.1.15",
		"assets":[{"name":"go-upnp-player-windows-amd64.zip","browser_download_url":"https://z"},
		{"name":"go-upnp-player-setup.exe","browser_download_url":"https://s"}]}`
	swap(t, &httpDo, func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("GitHub's API needs a User-Agent")
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	rel, err := Latest(context.Background())
	if err != nil || rel.Tag != "v1.1.15" || rel.SetupURL != "https://s" || !strings.HasSuffix(rel.PageURL, "v1.1.15") {
		t.Fatalf("%+v %v", rel, err)
	}

	swap(t, &httpDo, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 403, Status: "403 Forbidden", Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	if _, err := Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("rate limit: %v", err)
	}
}

func TestGoBinDir(t *testing.T) {
	// a GOPATH as this OS writes it: C:\... on Windows would split at ':' elsewhere
	gopath := filepath.Join(string(filepath.Separator)+"home", "u", "go")
	if runtime.GOOS == "windows" {
		gopath = `C:\Users\u\go`
	}
	swap(t, &runGo, func(context.Context, []string, ...string) ([]byte, error) {
		return []byte("\r\n" + gopath + "\r\n"), nil
	})
	if got := GoBinDir(context.Background()); got != filepath.Join(gopath, "bin") {
		t.Errorf("GOPATH: %q", got)
	}
	swap(t, &runGo, func(context.Context, []string, ...string) ([]byte, error) {
		return []byte("/opt/gobin\n/home/u/go\n"), nil
	})
	if got := GoBinDir(context.Background()); got != "/opt/gobin" {
		t.Errorf("GOBIN: %q", got)
	}
	swap(t, &runGo, func(context.Context, []string, ...string) ([]byte, error) { return nil, errors.New("not found") })
	if got := GoBinDir(context.Background()); got != "" {
		t.Errorf("no Go: %q", got)
	}
}

func TestGoInstall(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "go-upnp-player.exe")
	if err := os.WriteFile(exe, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	swap(t, &executable, func() (string, error) { return exe, nil })

	// a failed build puts the running exe back
	swap(t, &runGo, func(context.Context, []string, ...string) ([]byte, error) {
		return []byte("no such version"), errors.New("exit 1")
	})
	if err := GoInstall(context.Background()); err == nil || !strings.Contains(err.Error(), "no such version") {
		t.Fatalf("error %v", err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "old" {
		t.Fatal("the running exe was not put back")
	}

	// a build writes the new exe; the old one waits aside for the next start
	var got, env []string
	swap(t, &runGo, func(_ context.Context, e []string, args ...string) ([]byte, error) {
		got, env = args, e
		return nil, os.WriteFile(exe, []byte("new"), 0o644)
	})
	if err := GoInstall(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got[0] != "install" || got[len(got)-1] != Module+"@latest" {
		t.Fatalf("args %q", got)
	}
	if len(env) != 1 || env[0] != "GOBIN="+filepath.Dir(exe) {
		t.Fatalf("the build must land in the exe's own folder: env %q", env)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Fatal("no new exe")
	}
	RemoveLeftover()
	if _, err := os.Stat(exe + replacedSuffix); !os.IsNotExist(err) {
		t.Fatal("the old exe was not removed")
	}
}

func TestCheckAtStart(t *testing.T) {
	if _, ok := StartOffer(context.Background()); ok {
		t.Fatal("an offer before any check at start")
	}
	body := `{"tag_name":"v1.2.0","html_url":"https://github.com/x/releases/tag/v1.2.0","assets":[]}`
	swap(t, &httpDo, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	swap(t, &runGo, func(context.Context, []string, ...string) ([]byte, error) { return nil, errors.New("no go") })
	CheckAtStart(context.Background(), "1.1.0", false)
	o, ok := StartOffer(context.Background())
	if !ok || o.Latest != "1.2.0" || !o.Newer {
		t.Fatalf("%+v %v", o, ok)
	}
	CheckAtStart(context.Background(), "1.3.0", false) // once per process: the second call does nothing
	if o, _ := StartOffer(context.Background()); o.Latest != "1.2.0" || !o.Newer {
		t.Fatalf("checked twice: %+v", o)
	}
}
