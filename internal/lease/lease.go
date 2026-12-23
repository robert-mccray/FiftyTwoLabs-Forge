// Package lease proves whether the Forge process that owns a run still exists.
//
// The owner holds an operating system lock on the run's own file until the run
// has a stored result. The system releases the lock when the process ends for
// any reason, so a free lock means that the owner is gone. The file also holds
// what is needed to close the run truthfully. See ADR 0003.
package lease

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/catalog"
	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/execution"
)

const (
	version   = "forge.run-lease/v1"
	directory = "runs"
	maxSize   = 4 << 10
)

var (
	// ErrActive means another process holds the lease.
	ErrActive = errors.New("lease is held by another process")
	// ErrMissing means the run has no lease, so nothing is known about its owner.
	ErrMissing = errors.New("run has no lease")

	runID  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	digest = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ValidID reports whether id is a run ID. Only valid IDs become file names.
func ValidID(id string) bool { return runID.MatchString(id) }

// Facts are what was known about a run before it was stored.
type Facts struct {
	Version string `json:"version"`
	RunID   string `json:"runId"`
	Service string `json:"service"`
	Started string `json:"started"`
	// Precondition is met, or failed when the project did not match its
	// registration and so nothing was going to run.
	Precondition string `json:"precondition"`
	// Fingerprint is the verified template digest. It is present exactly when
	// the precondition was met.
	Fingerprint string `json:"template_sha256,omitempty"`
}

// NewFacts describes a run. An empty fingerprint means the precondition failed.
func NewFacts(id, service, started, fingerprint string) Facts {
	f := Facts{Version: version, RunID: id, Service: service, Started: started, Precondition: "met", Fingerprint: fingerprint}
	if fingerprint == "" {
		f.Precondition = "failed"
	}
	return f
}

func (f Facts) validate() error {
	if f.Version != version || !ValidID(f.RunID) || !catalog.ValidID(f.Service) || f.Started == "" {
		return errors.New("invalid lease identity")
	}
	if !(f.Precondition == "met" && digest.MatchString(f.Fingerprint)) && !(f.Precondition == "failed" && f.Fingerprint == "") {
		return errors.New("invalid lease precondition or digest")
	}
	return nil
}

// Lease is a held lock.
type Lease struct {
	Facts Facts
	id    string
	root  *os.Root
	file  *os.File
}

func name(id string) string { return filepath.Join(directory, id+".lock") }

// Create makes and locks the file for a new run. It never reuses a file.
func Create(home string, facts Facts) (*Lease, error) {
	if err := facts.validate(); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	if err := root.Mkdir(directory, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		root.Close()
		return nil, err
	}
	l, err := open(root, facts.RunID, os.O_CREATE|os.O_EXCL)
	if err != nil {
		root.Close()
		return nil, err
	}
	l.Facts = facts
	data, err := json.Marshal(facts)
	if err == nil {
		_, err = l.file.Write(data)
	}
	if err == nil {
		err = l.file.Sync()
	}
	if err != nil {
		return nil, errors.Join(err, l.Remove()) // the run was never stored
	}
	// Keeps the file name through a power loss. Not every system can do this;
	// without the file, the run stays unrecoverable, which is safe.
	if dir, err := root.Open(directory); err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return l, nil
}

// Open takes over the lease of an existing run. It never creates one.
func Open(home, id string) (*Lease, error) {
	if !ValidID(id) {
		return nil, errors.New("invalid run ID")
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	l, err := open(root, id, 0)
	if err != nil {
		root.Close()
		if errors.Is(err, fs.ErrNotExist) {
			return nil, ErrMissing
		}
		return nil, err
	}
	if err := l.read(); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

func open(root *os.Root, id string, flags int) (*Lease, error) {
	// os.Root keeps every path inside the state directory. These checks also
	// refuse links that stay inside it.
	if info, err := root.Lstat(directory); err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, errors.New("lease directory is not a plain directory")
	}
	file, err := root.OpenFile(name(id), os.O_RDWR|flags, 0600)
	if err != nil {
		return nil, err
	}
	l := &Lease{id: id, root: root, file: file}
	if err := l.plain(); err != nil {
		file.Close()
		return nil, err
	}
	if err := lock(file); err != nil {
		file.Close()
		return nil, err
	}
	// The last owner may have deleted the file between the open and the lock.
	if err := l.plain(); err != nil {
		file.Close()
		return nil, err
	}
	return l, nil
}

// plain checks that the run's name refers to the open file, not to a link.
func (l *Lease) plain() error {
	named, err := l.root.Lstat(name(l.id))
	if err != nil {
		return err
	}
	opened, err := l.file.Stat()
	if err != nil {
		return err
	}
	if !named.Mode().IsRegular() || !os.SameFile(named, opened) {
		return errors.New("lease is not a plain file")
	}
	return nil
}

func (l *Lease) read() error {
	data, err := io.ReadAll(io.LimitReader(l.file, maxSize+1))
	if err != nil {
		return err
	}
	if len(data) > maxSize {
		return errors.New("lease is too large")
	}
	if err := execution.Decode(data, &l.Facts); err != nil {
		return fmt.Errorf("invalid lease: %w", err)
	}
	if err := l.Facts.validate(); err != nil {
		return err
	}
	if l.Facts.RunID != l.id {
		return errors.New("lease belongs to another run")
	}
	return nil
}

// Close releases the lock and keeps the file, so the run can be recovered.
func (l *Lease) Close() error { return errors.Join(l.file.Close(), l.root.Close()) }

// Remove deletes the file and then releases the lock. Call it only once the
// run's result is stored, or if the run was never stored.
func (l *Lease) Remove() error {
	return errors.Join(l.root.Remove(name(l.id)), l.Close())
}
