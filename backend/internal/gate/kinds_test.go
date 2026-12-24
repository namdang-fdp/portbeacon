package gate

import (
	"strings"
	"testing"
)

func TestKind(t *testing.T) {
	for line, want := range map[string]string{
		"docker compose -f a.yml up -d":                         "docker compose up",
		"docker --context x compose -p y build":                 "docker compose build",
		"docker build -t x --build-arg TOKEN=s .":               "docker build",
		"docker run --rm -e PASSWORD=secret image":              "docker run",
		"npm test -- --token secret":                            "npm test",
		"npm --prefix web run build:prod":                       "npm run build:prod",
		"pnpm --filter web test":                                "pnpm test",
		"yarn":                                                  "yarn install",
		"yarn workspace web build":                              "yarn build",
		"npx --yes playwright@1 test":                           "npx playwright@1",
		"npx https://secret@example.com/x":                      "npx",
		"go -C backend test ./...":                              "go test",
		"cargo +nightly check":                                  "cargo check",
		"mvn -s settings.xml -Dpassword=secret test":            "mvn test",
		"gradle :app:secret":                                    "gradle",
		"java -cp x org.gradle.wrapper.GradleWrapperMain build": "gradlew",
		"java -jar app.jar secret":                              "java",
		"pytest -k secret":                                      "pytest",
		"pytest -v":                                             "pytest",
		"cargo -v build":                                        "cargo build",
		// never heavy
		"docker ps": "", "docker logs build": "", "docker compose logs": "", "docker compose": "", "docker": "",
		"npm --version": "", "npm -v": "", "npm view test": "", "npm": "", "pytest --version": "", "java -version": "",
		"go env": "", "go version": "", "go list ./...": "", "cargo metadata": "", "cargo +nightly --version": "",
	} {
		args := strings.Fields(line)
		name, heavy := kind(args[0], args[1:])
		if heavy != (want != "") || heavy && name != want {
			t.Errorf("%s: %q %t, want %q", line, name, heavy, want)
		}
		if strings.Contains(name, "secret") {
			t.Errorf("%s: the name shows a secret: %q", line, name)
		}
	}
}
