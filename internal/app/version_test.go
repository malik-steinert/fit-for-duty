package app

import (
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
)

// Whoever reports a problem, or wonders whether an update arrived, has to know which version runs. With the image tag
// 0 nothing outside the program says so.
func TestTheProgramSaysWhichVersionItIs(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Version) {
		t.Fatalf("version %q", Version)
	}
	c := serve(t, openTestStore(t), Auth{DevUser: "morgan"}, AISettings{})
	var session struct{ Version string }
	c.do("GET", "/api/session", "", 200, &session)
	if session.Version != Version {
		t.Errorf("the interface is told %q", session.Version)
	}
	response, err := http.Get(c.base + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 200 || string(body) != "fit-for-duty "+Version+"\n" {
		t.Errorf("healthz: %d %q", response.StatusCode, body)
	}

	// On the command line, for those who have the program and no browser.
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = write
	err = Main([]string{"version"})
	os.Stdout = stdout
	write.Close()
	printed, _ := io.ReadAll(read)
	if err != nil || string(printed) != Version+"\n" {
		t.Errorf("fit-for-duty version: %q, %v", printed, err)
	}
	if err := Main([]string{"nonsense"}); err == nil || !strings.Contains(err.Error(), "version") {
		t.Errorf("the usage does not name the command: %v", err)
	}
}

// The number is written in one place of the program, and the changelog and a tag must agree with it: a release whose
// program says another version than its name would mislead exactly the report the number is for.
func TestTheVersionIsTheNewestReleaseOfTheChangelog(t *testing.T) {
	newest := regexp.MustCompile(`(?m)^## (\d+\.\d+\.\d+) \(`).FindStringSubmatch(read(t, "CHANGELOG.md"))
	if newest == nil || newest[1] != Version {
		t.Errorf("the program says %s, the newest release in CHANGELOG.md is %v", Version, newest)
	}
	if !strings.Contains(read(t, ".github/workflows/check.yml"), `[ "$(./fit-for-duty version)" = "${GITHUB_REF_NAME#v}" ]`) {
		t.Error("a tag is not compared with the version the program says")
	}
	if !strings.Contains(read(t, ".github/ISSUE_TEMPLATE/bug.yml"), "avatar menu") {
		t.Error("the form for a bug does not say where the version is shown")
	}
}
