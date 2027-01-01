package app

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// root is where the module begins, seen from this package: the tests here also read what lies beside the server.
const root = "../../"

func read(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(root + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// Whoever uses the app over a network is told where its source is; the licence asks that of everybody who changes it.
func TestTheAppSaysWhereItsSourceIs(t *testing.T) {
	c := newClient(t)
	var session struct{ Source string }
	c.do("GET", "/api/session", "", 200, &session)
	if session.Source != sourceURL || !strings.HasPrefix(sourceURL, "https://") {
		t.Fatalf("source in the session: %q", session.Source)
	}
	// The same place is named where the image is built and where the module is declared. A fork changes all three.
	if said := regexp.MustCompile(`(?m)^SOURCE = "([^"]+)"`).FindStringSubmatch(read(t, "deploy/image.py")); said == nil || said[1] != sourceURL {
		t.Errorf("deploy/image.py names %v", said)
	}
	if module := strings.Fields(read(t, "go.mod"))[1]; "https://"+module != sourceURL {
		t.Errorf("go.mod names %s", module)
	}
}

func TestTheLicenceComesWithTheSourceAndTheImage(t *testing.T) {
	if licence := read(t, "LICENSE"); !strings.Contains(licence[:200], "GNU AFFERO GENERAL PUBLIC LICENSE") || !strings.Contains(licence, "Version 3, 19 November 2007") {
		t.Fatal("LICENSE is not the AGPL, version 3")
	}
	image := read(t, "deploy/image.py")
	for _, file := range []string{"LICENSE", "THIRD_PARTY_LICENSES.md"} {
		if _, err := os.Stat(root + file); err != nil || !strings.Contains(image, `"`+file+`"`) {
			t.Errorf("%s: in the tree %v, packed into the image %v", file, err == nil, strings.Contains(image, `"`+file+`"`))
		}
	}
	// The compose files pull the image from where the build pushes it by default.
	pushed := regexp.MustCompile(`REGISTRY_IMAGE", "([^"]+)"`).FindStringSubmatch(image)
	for _, file := range []string{"docker-compose.yml", "compose/mariadb.yaml", "compose/postgres.yaml"} {
		if pushed == nil || !strings.Contains(read(t, file), "image: "+pushed[1]+":") {
			t.Errorf("%s does not pull %v", file, pushed)
		}
	}
}

// The image can be built in two ways: deploy/image.py makes the published one, the Dockerfile is for those who build
// with Docker. What the two say about the image must be the same.
func TestTheDockerfileBuildsWhatIsPublished(t *testing.T) {
	docker, image := read(t, "Dockerfile"), read(t, "deploy/image.py")
	// Everything after the last FROM describes the image itself.
	last := docker[strings.LastIndex(docker, "\nFROM "):]
	one := func(pattern, text string) string {
		t.Helper()
		found := regexp.MustCompile(pattern).FindStringSubmatch(text)
		if found == nil {
			t.Fatalf("nothing matches %s", pattern)
		}
		return found[1]
	}
	env := strings.Fields(one(`(?m)^ENV (.+)$`, last))
	published := regexp.MustCompile(`"([A-Z_]+=[^"]*)"`).FindAllStringSubmatch(one(`"Env": \[([^\]]+)\]`, image), -1)
	if len(env) != len(published) || len(env) == 0 {
		t.Fatalf("Dockerfile sets %v, deploy/image.py %v", env, published)
	}
	for i, setting := range published {
		if env[i] != setting[1] {
			t.Errorf("Dockerfile sets %s where deploy/image.py sets %s", env[i], setting[1])
		}
	}
	for what, both := range map[string][2]string{
		"entrypoint": {one(`(?m)^ENTRYPOINT (.+)$`, last), one(`"Entrypoint": (\[[^\]]+\])`, image)},
		"folder":     {one(`(?m)^WORKDIR (.+)$`, last), one(`"WorkingDir": "([^"]+)"`, image)},
		"volume":     {one(`(?m)^VOLUME (.+)$`, last), one(`"Volumes": \{"([^"]+)"`, image)},
		"port":       {one(`(?m)^EXPOSE (.+)$`, last) + "/tcp", one(`"ExposedPorts": \{"([^"]+)"`, image)},
		"source":     {one(`org\.opencontainers\.image\.source="([^"]+)"`, last), sourceURL},
		"licence":    {one(`org\.opencontainers\.image\.licenses="([^"]+)"`, last), one(`"org\.opencontainers\.image\.licenses": "([^"]+)"`, image)},
	} {
		if both[0] != both[1] {
			t.Errorf("%s: Dockerfile %s, deploy/image.py %s", what, both[0], both[1])
		}
	}
	// The files deploy/image.py packs are the ones the Dockerfile copies.
	for _, file := range []string{"LICENSE THIRD_PARTY_LICENSES.md /image/licenses/", "/image/config", "/image/etc/ssl/certs", "-o /image/fit-for-duty"} {
		if !strings.Contains(docker, file) {
			t.Errorf("the Dockerfile lacks %s", file)
		}
	}
	// Both compile with the Go the module asks for.
	wanted := strings.Join(strings.Split(one(`(?m)^go (\S+)$`, read(t, "go.mod")), ".")[:2], ".")
	if got := one(`golang:(\d+\.\d+)`, docker); got != wanted {
		t.Errorf("the Dockerfile compiles with Go %s, go.mod asks for %s", got, wanted)
	}
}

// Without Docker the program is one file, installed as a service by a few lines in docs/install.md. Those lines, the
// archive of a release and the service must agree on what the files are called and where they go.
func TestTheServiceRunsWhatTheDocsInstallFromTheArchive(t *testing.T) {
	docs, unit, archive := read(t, "docs/install.md"), read(t, "deploy/fit-for-duty.service"), read(t, "deploy/archive.py")
	packed := map[string]bool{}
	for _, name := range regexp.MustCompile(`(?m)^    "([^"]+)": `).FindAllStringSubmatch(archive, -1) {
		packed[name[1]] = true
	}
	installed := map[string]string{} // where each file of the archive goes
	for _, line := range regexp.MustCompile(`(?m)^sudo install -m \d+ (\S+) (\S+)`).FindAllStringSubmatch(docs, -1) {
		if !packed[line[1]] {
			t.Errorf("the docs install %s, which the archive does not hold (it holds %v)", line[1], packed)
		}
		target := line[2]
		if strings.HasSuffix(target, "/") {
			target += line[1]
		}
		installed[line[1]] = target
	}
	if len(installed) != 3 {
		t.Fatalf("the docs install %v", installed)
	}
	for setting, file := range map[string]string{"ExecStart": "fit-for-duty", "EnvironmentFile": "fit-for-duty.env"} {
		found := regexp.MustCompile(`(?m)^` + setting + `=(\S+)$`).FindStringSubmatch(unit)
		if found == nil || found[1] != installed[file] {
			t.Errorf("%s of the service is %v, the docs put %s at %s", setting, found, file, installed[file])
		}
	}
	if installed["fit-for-duty.service"] != "/etc/systemd/system/fit-for-duty.service" {
		t.Errorf("the service goes to %s", installed["fit-for-duty.service"])
	}
	// The diary lies where the service may write: its state directory, and nowhere a setting has to name.
	state := regexp.MustCompile(`(?m)^StateDirectory=(\S+)$`).FindStringSubmatch(unit)
	if state == nil || !strings.Contains(unit, "\nWorkingDirectory=%S/"+state[1]+"\n") || !strings.Contains(docs, "/var/lib/"+state[1]+"/fit-for-duty.db") { // %S is /var/lib
		t.Errorf("state directory %v is not where the service works and where the docs say the diary is", state)
	}
	// The archive is fetched under the name it is built with, from the place the app names as its source.
	if !strings.Contains(docs, "from="+sourceURL+"/releases/latest/download\n") || !strings.Contains(docs, "$from/fit-for-duty-linux-$arch.tar.gz") {
		t.Errorf("the docs do not fetch the archive from the releases of %s", sourceURL)
	}
	if !strings.Contains(archive, `f"fit-for-duty-linux-{arch}"`) || !strings.Contains(unit, "Documentation="+sourceURL+"\n") {
		t.Error("the archive or the service names another place or another file than the docs")
	}
}

// The interface says what is wrong with a name or a password before anything is sent. It must say so by the rules the
// server applies, or it would refuse what the server takes, or let through what comes back refused.
func TestTheInterfaceChecksNamesAndPasswordsByTheRulesOfTheServer(t *testing.T) {
	rules := read(t, "ui/src/account.ts")
	pattern := regexp.MustCompile(`export const namePattern = /(.+)/\n`).FindStringSubmatch(rules)
	if pattern == nil || pattern[1] != userName.String() {
		t.Errorf("a name: the interface has %q, the server %q", pattern, userName)
	}
	length := regexp.MustCompile(`export const passwordLength = \{ min: (\d+), max: (\d+) \}`).FindStringSubmatch(rules)
	if want := []string{strconv.Itoa(minPasswordLen), strconv.Itoa(maxPasswordLen)}; length == nil || !slices.Equal(length[1:], want) {
		t.Errorf("a password: the interface has %q, the server %v", length, want)
	}
	// The same verdict on the same names, read the way each side reads them.
	for name, fine := range map[string]bool{"morgan": true, " Morgan ": true, "7of9": true, "j.doe@example.org": true, strings.Repeat("a", 64): true,
		"": false, ".morgan": false, "mor gan": false, "jörg": false, strings.Repeat("a", 65): false} {
		if userName.MatchString(strings.ToLower(strings.TrimSpace(name))) != fine {
			t.Errorf("the name %q: the server takes it: %v, ui/src/account.test.ts expects the opposite", name, !fine)
		}
	}
	for password, fine := range map[string]bool{strings.Repeat("a", 10): true, strings.Repeat("a", 9): false, strings.Repeat("🖖", 10): true, strings.Repeat("🖖", 9): false,
		strings.Repeat(" ", 10): true, strings.Repeat("a", 200): true, strings.Repeat("a", 201): false} {
		if validPassword(password) != fine {
			t.Errorf("a password of %d characters: the server takes it: %v, ui/src/account.test.ts expects the opposite", utf8.RuneCountInString(password), !fine)
		}
	}
}

// The setup with Docker is the first thing somebody tries, so the lines in the docs are run as they are written
// (dev/test-compose.sh), and the README shows the same lines.
func TestTheSetupWithDockerIsRunAsItIsWritten(t *testing.T) {
	block := func(page, name string) string {
		found := regexp.MustCompile("(?s)<!-- tested: " + name + " -->\n```sh\n(.*?)```").FindStringSubmatch(read(t, page))
		if found == nil {
			t.Fatalf("%s has no block marked as tested: %s", page, name)
		}
		return found[1]
	}
	setup := block("docs/install.md", "compose")
	if shown := regexp.MustCompile("(?s)\n## Setup\n.*?```sh\n(.*?)```").FindStringSubmatch(read(t, "README.md")); shown == nil || shown[1] != setup {
		t.Errorf("the README sets up with other lines than docs/install.md, which are the tested ones:\n%v\n%s", shown, setup)
	}
	files := strings.Replace(sourceURL, "https://github.com/", "https://raw.githubusercontent.com/", 1) + "/main"
	for _, line := range []string{"files=" + files + "\n", "$files/docker-compose.yml\n", "$files/.env.example ", "\ndocker compose up -d"} {
		if !strings.Contains(setup, line) {
			t.Errorf("the setup lacks %q", line)
		}
	}
	service := regexp.MustCompile(`(?m)^  (\S+):\n    image: `).FindStringSubmatch(read(t, "docker-compose.yml"))
	if reset := block("docs/accounts.md", "reset"); service == nil || reset != "docker compose exec "+service[1]+" /fit-for-duty reset-password morgan\n" {
		t.Errorf("the docs reset a password with %q, the service in docker-compose.yml is %v", reset, service)
	}
	script, workflow := read(t, "dev/test-compose.sh"), read(t, ".github/workflows/check.yml")
	for _, run := range []string{"block install.md compose", "block accounts.md reset"} {
		if !strings.Contains(script, "\n"+run) {
			t.Errorf("dev/test-compose.sh does not run %q", run)
		}
	}
	// Both ways to install listen on port 8080 of the runner, and the service stays installed: Docker goes first.
	docker, unit := strings.Index(workflow, "run: dev/test-compose.sh\n"), strings.Index(workflow, "run: dev/test-service.sh ")
	if docker < 0 || unit < 0 || docker > unit {
		t.Errorf("the workflow must run dev/test-compose.sh, and before dev/test-service.sh (at %d and %d)", docker, unit)
	}
}

// A project that rests for a while must still learn of a vulnerability: updates of everything it is built from are
// proposed by themselves, and the gate runs once a week without anybody pushing.
func TestTheProjectIsLookedAfterWhileNobodyWorksOnIt(t *testing.T) {
	watched := map[string]string{} // ecosystem: directory
	for _, entry := range regexp.MustCompile(`(?m)^  - package-ecosystem: (\S+)\n    directory: (\S+)\n    schedule:\n      interval: weekly$`).FindAllStringSubmatch(read(t, ".github/dependabot.yml"), -1) {
		watched[entry[1]] = entry[2]
	}
	// Each file that names what the project is built from, and where Dependabot has to look for it.
	for ecosystem, place := range map[string][2]string{"gomod": {"go.mod", "/"}, "npm": {"ui/package-lock.json", "/ui"}, "github-actions": {".github/workflows/check.yml", "/"}} {
		if read(t, place[0]); watched[ecosystem] != place[1] {
			t.Errorf("nothing watches %s in %s, where %s is (watched: %v)", ecosystem, place[1], place[0], watched)
		}
	}
	workflow := read(t, ".github/workflows/check.yml")
	if !regexp.MustCompile(`(?m)^  schedule:\n    - cron: '\d+ \d+ \* \* \d'`).MatchString(workflow) {
		t.Error("the gate does not run by itself once a week")
	}
}

// The image and the archive are published for arm64 as well, so they are run on such a machine before anything is
// published: the archive built from this commit, and the setup with Docker.
func TestBothArchitecturesAreRunBeforeAnythingIsPublished(t *testing.T) {
	workflow := read(t, ".github/workflows/check.yml")
	job := func(name string) string {
		found := regexp.MustCompile(`(?ms)^  ` + name + `:\n(.*?)(^  \S|\z)`).FindStringSubmatch(workflow)
		if found == nil {
			t.Fatalf("the workflow has no job %s", name)
		}
		return found[1]
	}
	arm := job("arm64")
	for _, line := range []string{"    needs: check\n", "    runs-on: ubuntu-24.04-arm\n", "run: dev/test-compose.sh\n", `run: dev/test-service.sh "$RUNNER_TEMP/archives/fit-for-duty-linux-arm64.tar.gz"` + "\n", `[ "$(uname -m)" = aarch64 ]`} {
		if !strings.Contains(arm, line) {
			t.Errorf("the job arm64 lacks %q", line)
		}
	}
	for _, publishing := range []string{"publish", "release"} {
		if !strings.Contains(job(publishing), "    needs: [check, arm64]\n") {
			t.Errorf("the job %s does not wait for both architectures", publishing)
		}
	}
	// The arm64 job gets the archive from the first one, on every run and not only for a tag.
	upload := regexp.MustCompile(`(?m)^      - (if: .*\n        )?uses: actions/upload-artifact@\S+ # \S+\n        with:\n          name: archives$`).FindStringSubmatch(job("check"))
	if upload == nil || upload[1] != "" {
		t.Errorf("the archives are not handed on for every run: %q", upload)
	}
}

// Whoever updates wants to know what changed and whether there is something to do: every release carries the
// section of CHANGELOG.md for its version, and a tag without one publishes nothing.
func TestAReleaseSaysWhatChanged(t *testing.T) {
	workflow, gate := read(t, ".github/workflows/check.yml"), read(t, "check.sh")
	if !strings.Contains(gate, "\ndev/notes.py --check") {
		t.Error("the gate does not read CHANGELOG.md")
	}
	written := strings.Index(workflow, `dev/notes.py "${GITHUB_REF_NAME#v}" > "$RUNNER_TEMP/notes/notes.md"`)
	if written < 0 || written > strings.Index(workflow, "\n  publish:\n") {
		t.Error("the first job does not write the notes of the version, so a tag without them could be published")
	}
	if !strings.Contains(workflow, `--notes-file "$RUNNER_TEMP/notes/notes.md"`) || strings.Contains(workflow, "--notes \"") {
		t.Error("the release does not take its text from the notes")
	}
	if newest := regexp.MustCompile(`(?m)^## (\d+\.\d+\.\d+) \(\d{4}-\d\d-\d\d\)$`).FindStringSubmatch(read(t, "CHANGELOG.md")); newest == nil {
		t.Error("CHANGELOG.md has no released version")
	}
}

// What a stranger is pointed to exists. GitHub itself offers the private report of a vulnerability beside the forms,
// as long as it is switched on for the repository; a link of our own would stand there twice.
func TestIssuesAndReportsLeadSomewhere(t *testing.T) {
	if !strings.Contains(read(t, "SECURITY.md"), "Report a vulnerability") {
		t.Error("SECURITY.md no longer names the private report")
	}
	if _, err := os.Stat(root + ".github/ISSUE_TEMPLATE/config.yml"); err == nil {
		t.Error("a config.yml for the issue chooser: check that it does not repeat what GitHub offers there")
	}
	for _, form := range []string{"bug.yml", "idea.yml"} {
		text := read(t, ".github/ISSUE_TEMPLATE/"+form)
		for _, key := range []string{"name: ", "description: ", "body:\n"} {
			if !strings.Contains(text, "\n"+key) && !strings.HasPrefix(text, key) {
				t.Errorf("%s lacks %q, and GitHub shows a form only with it", form, key)
			}
		}
	}
	if !strings.Contains(read(t, ".github/pull_request_template.md"), "I agree to the terms of a contribution in CONTRIBUTING.md.") ||
		!strings.Contains(read(t, "CONTRIBUTING.md"), "*I agree to the terms of a contribution in\nCONTRIBUTING.md.*") {
		t.Error("a pull request does not ask for the sentence CONTRIBUTING.md asks for")
	}
}
