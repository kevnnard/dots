package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func maskedContent(t *testing.T, name, body string) string {
	t.Helper()
	dir := t.TempDir()
	src, dest := filepath.Join(dir, name), filepath.Join(dir, "out.template")
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sanitizeSecretFile(src, dest); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSecretValuesNeverReachTheTemplate(t *testing.T) {
	const secret = "FAKEsecret1234567890abcd"
	for name, c := range map[string]struct{ file, body, keep string }{
		"yaml value":          {"ngrok.yml", "version: 3\nagent:\n  authtoken: " + secret + "\n", "  authtoken: your_authtoken_here"},
		"yaml list item":      {"a.yml", "tokens:\n  - " + secret + "\n", "tokens:"},
		"commented setting":   {".env", "# plain note\n# API_KEY=" + secret + "\n", "# plain note"},
		"invalid json":        {"mcp.json", "{\n  // note\n  \"token\": \"" + secret + "\"\n}\n", "# redacted"},
		"private key":         {"id_ed25519", "-----BEGIN OPENSSH PRIVATE KEY-----\n" + secret + "==\n-----END OPENSSH PRIVATE KEY-----\n", "# redacted"},
		"bare token file":     {"token", secret + "\n", "# redacted"},
		"json flag and value": {"mcp.json", `{"args":["-y","pkg","--api-key","` + secret + `"]}`, `"--api-key"`},
		"json flag=value":     {"mcp.json", `{"args":["pkg","--token=` + secret + `"]}`, `"pkg"`},
		"json header arg":     {"mcp.json", `{"args":["--header","Authorization: Bearer ` + secret + `"]}`, `"--header"`},
		"json bare arg":       {"mcp.json", `{"args":["pkg","` + secret + `"]}`, `"pkg"`},
		"json url password":   {"mcp.json", `{"env":{"DATABASE_URL":"mysql://user:` + secret + `@host/db"}}`, "DATABASE_URL"},
		"json url query":      {"mcp.json", `{"url":"https://x.dev/mcp?api_key=` + secret + `"}`, `"url"`},
		"json env value":      {"mcp.json", `{"env":{"MY_PAT":"` + secret + `"}}`, "MY_PAT"},
		"json object in key":  {"mcp.json", `{"headers":{"X-Api-Key":["` + secret + `"]}}`, "X-Api-Key"},
	} {
		t.Run(name, func(t *testing.T) {
			got := maskedContent(t, c.file, c.body)
			if strings.Contains(got, secret) {
				t.Errorf("secret reached the template:\n%s", got)
			}
			if !strings.Contains(got, c.keep) {
				t.Errorf("template must keep %q:\n%s", c.keep, got)
			}
		})
	}
}

func TestPlainMCPSettingsAreKept(t *testing.T) {
	got := maskedContent(t, "mcp.json", `{"command":"npx","args":["-y","@upstash/context7-mcp","--port","8080"],"env":{"LOG_LEVEL":"debug"},"url":"https://mcp.linear.app/mcp"}`)
	for _, keep := range []string{`"npx"`, `"@upstash/context7-mcp"`, `"8080"`, `"LOG_LEVEL"`, `"https://mcp.linear.app/mcp"`} {
		if !strings.Contains(got, keep) {
			t.Errorf("template must keep %s:\n%s", keep, got)
		}
	}
}

func TestRealisticMCPSecretsNeverReachTheTemplate(t *testing.T) {
	for name, c := range map[string]struct{ body, secret string }{
		"short env value":     {`{"env":{"MY_PAT":"zq7x"}}`, "zq7x"},
		"env value with path": {`{"env":{"HOOK":"https://hooks.dev/T0/zq7x"}}`, "zq7x"},
		"cookie header":       {`{"headers":{"Cookie":"sid=zq7x"}}`, "zq7x"},
		"short password flag": {`{"args":["-p","zq7x"]}`, "zq7x"},
		"pat flag":            {`{"args":["--pat=zq7x"]}`, "zq7x"},
		"docker env flag":     {`{"args":["-e","DB_PWD=zq7x"]}`, "zq7x"},
		"bare assignment":     {`{"args":["DB_PWD=zq7x"]}`, "zq7x"},
		"args as one string":  {`{"args":"--token zq7x"}`, "zq7x"},
		"url path":            {`{"url":"https://x.dev/mcp/a8f3k2l9d0s7q1w4"}`, "a8f3k2l9d0s7q1w4"},
		"url any query":       {`{"url":"https://x.dev/mcp?k=zq7x"}`, "zq7x"},
		"nested value":        {`{"token":{"value":"zq7x"}}`, "zq7x"},
		"pwd name":            {`{"pwd":"zq7x"}`, "zq7x"},
		"numeric password":    {`{"password":918273}`, "918273"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := maskedContent(t, "mcp.json", c.body); strings.Contains(got, c.secret) {
				t.Errorf("secret reached the template:\n%s", got)
			}
		})
	}
}

func TestLineSecretsNeverReachTheTemplate(t *testing.T) {
	const secret = "LEAK1234567890abcdODkw"
	for name, body := range map[string]string{
		"base64 file":  secret + "==\n",
		"base64 block": "token: |\n  " + secret + "=\n",
		"comment":      "# old " + secret + "\n",
		"section":      "[" + secret + "]\n",
		"host line":    "Host " + secret + "\n",
		"very long":    "KEY=" + strings.Repeat("x", 70000) + secret + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			got := maskedContent(t, "tokens.yml", body)
			if strings.Contains(got, secret) || got == "" {
				t.Errorf("template = %.200q", got)
			}
		})
	}
}

func TestGlobSecretsMatchTheFileNameOnly(t *testing.T) {
	list := []string{"*token*"}
	if isSecret("/home/tokenuser/.config/design-tokens/colors.css", list) {
		t.Error("a folder name must not mask its files")
	}
	if !isSecret("/home/x/.config/tool/API_Token.txt", list) {
		t.Error("a token file must be masked")
	}
}
