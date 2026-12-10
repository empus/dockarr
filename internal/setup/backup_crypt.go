package setup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"filippo.io/age"
)

// ageExt marks a backup copy encrypted with the backup passphrase.
const ageExt = ".age"

func passphraseOK(p string) error {
	if utf8.RuneCountInString(p) < 12 {
		return errors.New("the backup passphrase needs at least 12 characters: set it in Settings → Backups")
	}
	return nil
}

// encryptBackups writes an encrypted copy (<file>.age, in age's passphrase
// format) next to each backup in dir, for the share copy, and returns their
// names and a function that removes them again.
func encryptBackups(dir string, files []string, passphrase string) ([]string, func(), error) {
	var made []string
	cleanup := func() {
		for _, f := range made {
			os.Remove(filepath.Join(dir, f))
		}
	}
	if err := passphraseOK(passphrase); err != nil {
		return nil, cleanup, err
	}
	r, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return nil, cleanup, err
	}
	for _, f := range files {
		if err := encryptFile(filepath.Join(dir, f), r); err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("encrypt %s: %w", f, err)
		}
		made = append(made, f+ageExt)
	}
	return made, cleanup, nil
}

func encryptFile(path string, r age.Recipient) error {
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(path+ageExt, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	w, err := age.Encrypt(out, r)
	if err == nil {
		_, err = io.Copy(w, in)
	}
	if err == nil {
		err = w.Close()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path + ageExt)
	}
	return err
}
