package app

import (
	"strings"
	"testing"
)

// Nobody can reset the password of the only admin in the app, so the program does it on the command line, for the
// installation whose diary lies on that machine. The new password is shown once and written nowhere.
func TestTheProgramResetsAPasswordOnTheCommandLine(t *testing.T) {
	loginDelay = 0 // no waiting for a second attempt: this test signs in a few times
	store := openTestStoreInEnvironment(t)
	owner := newBrowser(serve(t, store, Auth{}, AISettings{}))
	owner.want(204, "POST", "/api/setup", asMorgan)
	owner.want(201, "POST", "/api/users", `{"name":"jordan","password":"`+secondSecret+`"}`)
	phone := newBrowser(owner.client)
	phone.want(204, "POST", "/api/login", asJordan)

	var out strings.Builder
	if err := resetPassword([]string{" Morgan "}, &out); err != nil {
		t.Fatal(err)
	}
	said := strings.Fields(strings.Split(out.String(), "\n")[0])
	if !strings.Contains(out.String(), "shown once") {
		t.Fatalf("it must say that the password is shown only here: %q", out.String())
	}
	// New password for morgan: <20 characters>. It is shown once ...
	if len(said) != 5 || said[2] != "for" || said[3] != "morgan:" || len([]rune(said[4])) != newPasswordLength || !validPassword(said[4]) {
		t.Fatalf("what it printed: %q", out.String())
	}
	password := said[4]
	fresh := newBrowser(owner.client)
	fresh.want(401, "POST", "/api/login", asMorgan) // the old password is gone
	fresh.want(204, "POST", "/api/login", `{"user":"morgan","password":"`+password+`"}`)
	owner.want(401, "GET", "/api/users", "") // and so is every session that was signed in with that password

	phone.want(200, "GET", "/api/session", "") // another account is not touched
	out.Reset()                                // and the same for another account
	if err := resetPassword([]string{"jordan"}, &out); err != nil || !strings.Contains(out.String(), "jordan") {
		t.Fatalf("%v, %q", err, out.String())
	}
	phone.want(401, "GET", "/api/session", "") // the session that signed in with the old password is signed out
	phone.want(204, "POST", "/api/login", `{"user":"jordan","password":"`+strings.Fields(strings.Split(out.String(), "\n")[0])[4]+`"}`)
	fresh.want(200, "GET", "/api/users", "") // the roles stay as they were
	var users []User
	fresh.call(200, "GET", "/api/users", "", &users)
	if len(users) != 2 || users[0].Name != "jordan" || users[0].Admin || users[1].Name != "morgan" || !users[1].Admin {
		t.Fatalf("users %+v", users)
	}

	if _, err := store.exec("UPDATE users SET password_hash = '' WHERE name = 'jordan'"); err != nil {
		t.Fatal(err)
	}
	for label, args := range map[string][]string{"nobody": {}, "two names": {"morgan", "jordan"}, "no such account": {"nobody"}, "locked": {"jordan"}} {
		out.Reset()
		err := resetPassword(args, &out)
		if err == nil || strings.Contains(out.String(), "New password") {
			t.Errorf("%s: %v, %q", label, err, out.String())
		}
	}
}

// Behind a login proxy or in a preview there are no accounts to reset; the message says so instead of opening a file.
func TestAResetBelongsToTheOwnLogin(t *testing.T) {
	t.Setenv("FFD_DEV_USER", "morgan")
	t.Setenv("FFD_DB_PATH", t.TempDir()+"/none.db")
	var out strings.Builder
	if err := resetPassword([]string{"morgan"}, &out); err == nil {
		t.Fatal("there is no password to reset without accounts")
	}
}

func TestANewPasswordIsLongAndLeavesOutWhatIsEasyToMisread(t *testing.T) {
	if len(newPassword()) != newPasswordLength || !validPassword(newPassword()) {
		t.Fatalf("a new password has %d characters", len(newPassword()))
	}
	for _, sign := range "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789" {
		wanted := !strings.ContainsRune("0Oo1lIi", sign)
		if strings.ContainsRune(newPasswordSigns, sign) != wanted {
			t.Errorf("%q in the signs: %v, wanted %v", sign, !wanted, wanted)
		}
	}
	if len(newPasswordSigns) != 55 {
		t.Fatalf("%d signs: %q", len(newPasswordSigns), newPasswordSigns)
	}
	for _, misread := range "0Oo1lI" {
		if strings.ContainsRune(newPasswordSigns, misread) {
			t.Errorf("%q can be misread", misread)
		}
	}
	seen, used := map[string]bool{}, map[rune]bool{}
	for range 2_000 {
		password := newPassword()
		if seen[password] {
			t.Fatalf("the same password twice: %q", password)
		}
		seen[password] = true
		for _, sign := range password {
			if !strings.ContainsRune(newPasswordSigns, sign) {
				t.Fatalf("%q is not one of the signs", sign)
			}
			used[sign] = true
		}
	}
	if len(used) < len(newPasswordSigns)-1 {
		t.Errorf("only %d of %d signs ever appeared", len(used), len(newPasswordSigns))
	}
}
