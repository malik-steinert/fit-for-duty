package app

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
)

// newPasswordSigns leaves out what is easily misread: 0, O, o, 1, l, I and i, which look alike in most typefaces.
// 55 signs, 20 of them: 115 bits.
var newPasswordSigns = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789abcdefghjkmnpqrstuvwxyz"

const newPasswordLength = 20

// newPassword gives an account a password nobody chose and nobody could guess.
func newPassword() string {
	signs := make([]byte, newPasswordLength)
	for i := range signs {
		for { // from a whole 256 every time, so that no sign is favoured by a remainder
			var one [1]byte
			if _, err := rand.Read(one[:]); err != nil {
				panic(err)
			}
			if int(one[0]) < 256-256%len(newPasswordSigns) {
				signs[i] = newPasswordSigns[int(one[0])%len(newPasswordSigns)]
				break
			}
		}
	}
	return string(signs)
}

// resetPassword replaces the password of one account. Nobody in the app can do that for the only admin who forgot it,
// so this does it for whoever may run the program where the diary lies. It reaches the database the way serving does:
// the FFD_DB_ settings, and as root it gives the database to PUID and PGID first.
func resetPassword(args []string, out io.Writer) error {
	if len(args) != 1 {
		return errors.New("usage: fit-for-duty reset-password NAME")
	}
	name := strings.ToLower(strings.TrimSpace(args[0]))
	settings, err := loadSettings()
	if err != nil {
		return err
	}
	if !settings.Auth.own() {
		return errors.New("there are no accounts: people sign in through FFD_TRUSTED_PROXIES or FFD_DEV_USER")
	}
	if err := dropRoot(settings.Database.Path); err != nil {
		return err
	}
	store, err := OpenStore(settings.Database)
	if err != nil {
		return err
	}
	defer store.Close()
	_, user, found, err := store.user(name)
	switch {
	case err != nil:
		return err
	case !found:
		return fmt.Errorf("no account named %q", name)
	case user.Locked:
		return fmt.Errorf("%s has no password and cannot sign in; an admin sets one in the app", name)
	}
	password := newPassword()
	hash, err := hashPassword(password)
	if err != nil {
		return err
	}
	if err := store.SetPassword(name, hash); err != nil {
		return err
	}
	fmt.Fprintf(out, "New password for %s: %s\n", name, password)
	fmt.Fprintln(out, "It is shown once and nowhere kept. Everybody signed in to this account is signed out.")
	return nil
}
