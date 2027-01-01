package app

import (
	"os"
	"regexp"
	"strings"
	"testing"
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
