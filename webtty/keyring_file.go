// See LICENSE file in the project root for license information.

package webtty

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/rstreamlabs/rstream-go/config"
)

func readKeyringFile(path string, private bool) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxKeyringSize {
		return nil, errors.New("invalid WebTTY keyring file")
	}
	if private {
		if err := checkSensitiveFileMode(path); err != nil {
			return nil, err
		}
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("WebTTY keyring changed while opening")
	}
	return io.ReadAll(io.LimitReader(file, maxKeyringSize+1))
}

// LoadPublicKeyring reads a bounded public history from a trusted local file.
func LoadPublicKeyring(path string) (*Keyring, error) {
	data, err := readKeyringFile(path, false)
	if err != nil {
		return nil, err
	}
	return ParsePublicKeyring(data)
}

// LoadKeyring loads private key material from a bounded, owner-only file.
func LoadKeyring(path string) (*Keyring, error) {
	data, err := readKeyringFile(path, true)
	if err != nil {
		return nil, err
	}
	return ParsePrivateKeyring(data)
}

// SaveKeyring creates a new file when expected is empty. An update requires
// the previous public fingerprint and a valid extension of that exact history.
func SaveKeyring(path string, r *Keyring, expected string) error {
	if r == nil || !r.private || r.Generation() == 0 {
		return errors.New("missing private WebTTY keyring")
	}
	data, err := r.PrivateJSON()
	if err != nil {
		return err
	}
	if len(data) > maxKeyringSize {
		return errors.New("WebTTY keyring exceeds file size limit")
	}
	return writeKeyring(path, data, func() error {
		if expected == "" {
			return nil
		}
		current, err := LoadKeyring(path)
		if err != nil {
			return err
		}
		if current.Fingerprint() != expected || !r.extends(current) {
			return errors.New("stale or unrelated WebTTY keyring update")
		}
		return nil
	}, expected == "")
}

// UpdatePublicKeyring advances an enrolled public history under the same file
// lock as private updates. Initial trust must already have been established.
func UpdatePublicKeyring(path, expected string, data []byte, at time.Time) (*Keyring, error) {
	var accepted *Keyring
	err := writeKeyring(path, data, func() error {
		current, err := LoadPublicKeyring(path)
		if err != nil {
			return err
		}
		if current.Fingerprint() != expected {
			return errors.New("stale WebTTY public keyring update")
		}
		accepted, err = current.AcceptUpdate(data, at)
		return err
	}, false)
	if err != nil {
		return nil, err
	}
	return accepted, nil
}

func writeKeyring(path string, data []byte, check func() error, create bool) error {
	path = filepath.Clean(path)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	unlock := lockKnownServerKeysFile(path)
	defer unlock()
	lock, err := config.LockFile(path + ".lock")
	if err != nil {
		return err
	}
	defer lock.Unlock()
	if err := check(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".webtty-keyring-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if create {
		return os.Link(tmp.Name(), path)
	}
	return os.Rename(tmp.Name(), path)
}
