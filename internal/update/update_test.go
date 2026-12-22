package update

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kit "github.com/letkode/go-cli-kit/update"
)

const asset = "dbanondump-linux-amd64"

type release struct {
	files map[string][]byte
	pub   ed25519.PublicKey
}

// newRelease is a signed release 0.5.0 of one program whose content is "new program".
func newRelease(t *testing.T) release {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	binary := []byte("new program")
	sums := fmt.Appendf(nil, "%x  %s\n", sha256.Sum256(binary), asset)
	return release{pub: pub, files: map[string][]byte{
		asset: binary, "SHA256SUMS": sums, "SHA256SUMS.sig": kit.Sign("0.5.0", sums, priv),
	}}
}

func (r release) client(t *testing.T) func() (kit.Client, error) {
	t.Helper()
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if name, ok := strings.CutPrefix(req.URL.Path, "/files/"); ok {
			_, _ = w.Write(r.files[name])
			return
		}
		var assets []map[string]string
		for name := range r.files {
			assets = append(assets, map[string]string{"name": name, "url": s.URL + "/files/" + name})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "0.5.0", "assets": assets})
	}))
	t.Cleanup(s.Close)
	return func() (kit.Client, error) {
		return kit.Client{Repo: "o/r", API: s.URL, PublicKey: r.pub, ChecksumsFile: "SHA256SUMS"}, nil
	}
}

// exe is a fake installed program holding "old".
func exe(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dbanondump")
	if err := os.WriteFile(path, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func opts(t *testing.T, r release, path string, out *bytes.Buffer) Options {
	return Options{
		Version: "0.4.0", Out: out, Client: r.client(t), GOOS: "linux", GOARCH: "amd64",
		Executable: func() (string, error) { return path, nil },
	}
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAssetName(t *testing.T) {
	for _, p := range [][2]string{{"linux", "amd64"}, {"linux", "arm64"}, {"darwin", "arm64"}} {
		if got, err := AssetName(p[0], p[1]); err != nil || got != "dbanondump-"+p[0]+"-"+p[1] {
			t.Errorf("AssetName(%v) = %q, %v", p, got, err)
		}
	}
	for _, p := range [][2]string{{"windows", "amd64"}, {"darwin", "amd64"}} {
		if _, err := AssetName(p[0], p[1]); err == nil || !strings.Contains(err.Error(), p[0]+"/"+p[1]) {
			t.Errorf("AssetName(%v) = %v", p, err)
		}
	}
}

func TestRunCheck(t *testing.T) {
	r, path, out := newRelease(t), exe(t), &bytes.Buffer{}
	o := opts(t, r, path, out)
	o.Check = true
	if err := Run(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "0.5.0") || !strings.Contains(out.String(), "0.4.0") || content(t, path) != "old" {
		t.Errorf("out %q, exe %q", out, content(t, path))
	}
}

func TestRunUpdates(t *testing.T) {
	r, path, out := newRelease(t), exe(t), &bytes.Buffer{}
	if err := Run(context.Background(), opts(t, r, path, out)); err != nil {
		t.Fatal(err)
	}
	if content(t, path) != "new program" || !strings.Contains(out.String(), "0.4.0") || !strings.Contains(out.String(), "0.5.0") {
		t.Errorf("out %q, exe %q", out, content(t, path))
	}
	if _, err := os.Stat(path + ".new"); err == nil {
		t.Error("the staged file was left behind")
	}
}

func TestRunUpToDate(t *testing.T) {
	r, path, out := newRelease(t), exe(t), &bytes.Buffer{}
	o := opts(t, r, path, out)
	o.Version = "0.5.0"
	if err := Run(context.Background(), o); err != nil || content(t, path) != "old" || !strings.Contains(out.String(), "latest") {
		t.Errorf("err %v, out %q, exe %q", err, out, content(t, path))
	}
}

func TestRunDevBuild(t *testing.T) {
	r, path, out := newRelease(t), exe(t), &bytes.Buffer{}
	o := opts(t, r, path, out)
	o.Version = "dev"
	if err := Run(context.Background(), o); err == nil || !strings.Contains(err.Error(), "--force") || content(t, path) != "old" {
		t.Errorf("err %v, exe %q", err, content(t, path))
	}
	o.Force = true
	if err := Run(context.Background(), o); err != nil || content(t, path) != "new program" {
		t.Errorf("--force: err %v, exe %q", err, content(t, path))
	}
}

func TestRunRejects(t *testing.T) {
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	for name, change := range map[string]func(*release){
		"unsigned":     func(r *release) { delete(r.files, "SHA256SUMS.sig") },
		"another key":  func(r *release) { r.files["SHA256SUMS.sig"] = kit.Sign("0.5.0", r.files["SHA256SUMS"], otherPriv) },
		"altered file": func(r *release) { r.files[asset] = []byte("malware") },
	} {
		r, path := newRelease(t), exe(t)
		change(&r)
		err := Run(context.Background(), opts(t, r, path, &bytes.Buffer{}))
		if err == nil {
			t.Errorf("%s: installed", name)
		}
		if content(t, path) != "old" {
			t.Errorf("%s: the program changed: %q", name, content(t, path))
		}
		if _, serr := os.Stat(path + ".new"); serr == nil {
			t.Errorf("%s: the staged file was left behind", name)
		}
	}
}

func TestRunNoPermission(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	r := newRelease(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "dbanondump")
	if err := os.WriteFile(path, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	err := Run(context.Background(), opts(t, r, path, &bytes.Buffer{}))
	if err == nil || !strings.Contains(err.Error(), "~/.local/bin") {
		t.Errorf("err = %v", err)
	}
}

func TestRunNoKey(t *testing.T) {
	r, path := newRelease(t), exe(t)
	o := opts(t, r, path, &bytes.Buffer{})
	good := o.Client
	o.Client = func() (kit.Client, error) { c, _ := good(); c.PublicKey = nil; return c, nil }
	err := Run(context.Background(), o)
	if err == nil || !strings.Contains(err.Error(), "signing key") || !errors.Is(err, kit.ErrNoPublicKey) || content(t, path) != "old" {
		t.Errorf("err = %v", err)
	}
}

// A build made from a git checkout is a development build: it is not replaced without --force.
func TestRunLocalBuildsNeedForce(t *testing.T) {
	for _, version := range []string{"0.4.0-3-gabc1234", "0.4.0-dirty", "0.4.0-3-gabc1234-dirty"} {
		r, path := newRelease(t), exe(t)
		o := opts(t, r, path, &bytes.Buffer{})
		o.Version = version
		if err := Run(context.Background(), o); err == nil || !strings.Contains(err.Error(), "--force") || content(t, path) != "old" {
			t.Errorf("%s: err %v, exe %q", version, err, content(t, path))
		}
	}
	// a real pre-release is still a release
	r, path := newRelease(t), exe(t)
	o := opts(t, r, path, &bytes.Buffer{})
	o.Version = "0.5.0-rc1"
	if err := Run(context.Background(), o); err != nil || content(t, path) != "new program" {
		t.Errorf("0.5.0-rc1: err %v, exe %q", err, content(t, path))
	}
}
