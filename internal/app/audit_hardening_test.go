package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheRealToolIsNeverTakenFromARelativePathEntry(t *testing.T) {
	w := newWorld(t)
	env, _ := w.env(t, w.home)
	env.LookPath = nil
	work := t.TempDir()
	// A repository that ships its own gh, with "bin" on PATH.
	mustWrite(t, filepath.Join(work, "bin", "gh"), "#!/bin/sh\n", 0o700)
	t.Chdir(work)
	t.Setenv("PATH", strings.Join([]string{"bin", ".", ""}, string(os.PathListSeparator)))

	if got, err := env.realTool("gh"); err == nil {
		t.Fatalf("realTool = %q, want no gh found outside absolute PATH entries", got)
	}

	realDir := filepath.Join(t.TempDir(), "real")
	mustWrite(t, filepath.Join(realDir, "gh"), "#!/bin/sh\n", 0o700)
	t.Setenv("PATH", strings.Join([]string{"bin", realDir}, string(os.PathListSeparator)))
	if got, err := env.realTool("gh"); err != nil || got != filepath.Join(realDir, "gh") {
		t.Fatalf("realTool = %q, %v, want the gh in the absolute entry", got, err)
	}
}

func TestGHGetsAnEnterpriseServerTokenOnlyAsTheEnterpriseToken(t *testing.T) {
	for host, want := range map[string]string{
		"github.com":          "GH_TOKEN",
		"GitHub.com":          "GH_TOKEN",
		"acme.ghe.com":        "GH_TOKEN",
		"github.example.com":  "GH_ENTERPRISE_TOKEN",
		"github.com.evil.dev": "GH_ENTERPRISE_TOKEN",
	} {
		if got := ghTokenVariable(host); got != want {
			t.Errorf("ghTokenVariable(%q) = %s, want %s", host, got, want)
		}
	}
}

func TestEmptyTokenVariablesAreDropped(t *testing.T) {
	gh := withoutEmptyTokens([]string{"GH_TOKEN=", "GH_ENTERPRISE_TOKEN=", "GITHUB_ENTERPRISE_TOKEN=", "GITHUB_TOKEN=", "GH_TOKEN=kept", "HOME=/h"})
	if !slices.Equal(gh, []string{"GH_TOKEN=kept", "HOME=/h"}) {
		t.Errorf("withoutEmptyTokens = %q", gh)
	}
	glab := withoutEmptyGlabVars([]string{"GITLAB_TOKEN=", "GITLAB_HOST=", "GL_HOST=", "OAUTH_TOKEN=", "GITLAB_URI=x", "PATH="})
	if !slices.Equal(glab, []string{"GITLAB_URI=x", "PATH="}) {
		t.Errorf("withoutEmptyGlabVars = %q", glab)
	}
}

func TestVerifyPassesOnlyKeyAndAccountOptionsToSSH(t *testing.T) {
	for command, want := range map[string]string{
		"ssh -i k -o IdentitiesOnly=yes -p 2222 -l git -v": "-i|k|-o|IdentitiesOnly=yes|-p|2222|-l|git|-v",
		"ssh -ik -oIdentityFile=/k -oUser=git":             "-i|k|-o|IdentityFile=/k|-o|User=git",
		"ssh -o 'Port 22' host -i ignored":                 "-o|Port 22",
		// Options a repository could use to run a command are dropped.
		"ssh -oProxyCommand=evil -i k": "-i|k",
		"ssh -o ProxyCommand=evil -o LocalCommand=evil -o PermitLocalCommand=yes -i k": "-i|k",
		"ssh -F ./repo-config -J jump -i k":                                            "-i|k",
		"ssh -o KnownHostsCommand=evil -i k":                                           "-i|k",
		"ssh -i":                                                                       "",
		"":                                                                             "",
	} {
		if got := strings.Join(sshCommandArgs(command), "|"); got != want {
			t.Errorf("sshCommandArgs(%q) = %q, want %q", command, got, want)
		}
	}
}
