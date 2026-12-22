// Package update replaces dbanondump with the latest signed release of GitHub.
package update

import (
	"context"
	_ "embed" // release.pub
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	kit "github.com/letkode/go-cli-kit/update"

	"github.com/letkode/db-anon-dump/internal/msg"
)

const (
	repo        = "letkode/db-anon-dump"
	releasesURL = "https://github.com/" + repo + "/releases"
)

// localBuild matches the versions that git describe gives to a build made from a checkout: 0.5.0-3-gabc1234, 0.5.0-dirty.
var localBuild = regexp.MustCompile(`-\d+-g[0-9a-f]+|-dirty`)

//go:embed release.pub
var releasePub string

// Options of Run.
type Options struct {
	Check, Force bool
	Version      string // the version of this program
	Out          io.Writer
	Client       func() (kit.Client, error)
	Executable   func() (string, error)
	GOOS, GOARCH string
}

// Error is an error of the update, with its text already in the language of the person.
type Error struct {
	text string
	err  error
}

func (e *Error) Error() string { return e.text }
func (e *Error) Unwrap() error { return e.err }

func fail(err error) error {
	return &Error{text: msg.T("update.failed", kit.Message(err, msg.Lang()), releasesURL), err: err}
}

// DefaultClient reads the releases of GitHub and verifies them with the key built into the program.
func DefaultClient(getenv func(string) string) func() (kit.Client, error) {
	return func() (kit.Client, error) {
		key, err := kit.ParsePublicKey(releasePub)
		if err != nil {
			return kit.Client{}, err
		}
		return kit.Client{Repo: repo, PublicKey: key, ChecksumsFile: "SHA256SUMS", Token: getenv("DBANONDUMP_GITHUB_TOKEN")}, nil
	}
}

// AssetName is the file of a release for a system.
func AssetName(goos, goarch string) (string, error) {
	switch goos + "/" + goarch {
	case "linux/amd64", "linux/arm64", "darwin/arm64":
		return "dbanondump-" + goos + "-" + goarch, nil
	}
	return "", &Error{text: msg.T("update.unsupported", goos+"/"+goarch), err: errors.ErrUnsupported}
}

// Run looks for the latest release and, unless Check is set, installs it over the running program. Nothing
// is replaced unless the signature and the checksum of the new file are valid.
func Run(ctx context.Context, o Options) error {
	client, err := o.Client()
	if err != nil {
		return fail(err)
	}
	release, err := client.Latest(ctx)
	if err != nil {
		return fail(err)
	}
	if !o.Force {
		if !kit.IsRelease(o.Version) || localBuild.MatchString(o.Version) {
			return &Error{text: msg.T("update.dev_build", o.Version, release.Version), err: errors.ErrUnsupported}
		}
		if !kit.Newer(release.Version, o.Version) {
			_, err = fmt.Fprintln(o.Out, msg.T("update.up_to_date", o.Version))
			return err
		}
	}
	if o.Check {
		_, err = fmt.Fprintln(o.Out, msg.T("update.new_available", release.Version, o.Version))
		return err
	}
	asset, err := AssetName(o.GOOS, o.GOARCH)
	if err != nil {
		return err
	}
	self, err := o.Executable()
	if err != nil {
		return fail(err)
	}
	if resolved, err := filepath.EvalSymlinks(self); err == nil {
		self = resolved
	}
	staged := self + ".new"
	defer func() { _ = os.Remove(staged) }() // no-op once renamed
	// Everything is downloaded and verified before the program is replaced.
	if err := client.Fetch(ctx, release, asset, staged); err != nil {
		return failWrite(err, self)
	}
	if err := kit.Replace(self, staged); err != nil {
		return failWrite(err, self)
	}
	_, err = fmt.Fprintln(o.Out, msg.T("update.updated", o.Version, release.Version, self))
	return err
}

func failWrite(err error, path string) error {
	if errors.Is(err, fs.ErrPermission) {
		return &Error{text: msg.T("update.no_permission", path), err: err}
	}
	return fail(err)
}
