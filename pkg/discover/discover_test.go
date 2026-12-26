package discover

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kevnnard/dots/pkg/clean"
	"github.com/kevnnard/dots/pkg/manifest"
)

type fakeExec struct {
	t     *testing.T
	out   map[string]string
	calls []string
}

func (f *fakeExec) Run(_ context.Context, argv []string) (clean.Result, error) {
	key := strings.Join(argv, " ")
	f.calls = append(f.calls, key)
	out, ok := f.out[key]
	if !ok {
		f.t.Errorf("unexpected command %q", key)
		return clean.Result{}, errors.New("unexpected command")
	}
	return clean.Result{Stdout: []byte(out)}, nil
}

const infoJSON = `{"formulae":[
 {"name":"ripgrep","full_name":"ripgrep","tap":"homebrew/core","bottle":{"stable":{"files":{"arm64_sonoma":{},"x86_64_linux":{}}}},"requirements":[]},
 {"name":"mas","full_name":"mas","tap":"homebrew/core","bottle":{"stable":{"files":{"arm64_sonoma":{},"sonoma":{}}}},"requirements":[]},
 {"name":"swiftfmt","full_name":"swiftfmt","tap":"homebrew/core","bottle":{},"requirements":[{"name":"macos"}]},
 {"name":"fpm","full_name":"acme/tools/fpm","tap":"acme/tools","bottle":{},"requirements":[{"name":"linux"}]},
 {"name":"gotool","full_name":"acme/tools/gotool","tap":"acme/tools","bottle":{},"requirements":[]}
],"casks":[
 {"token":"godot-mono","full_token":"godot-mono","tap":"homebrew/cask"},
 {"token":"menubar","full_token":"acme/apps/menubar","tap":"acme/apps"}
]}`

func brewFixture(t *testing.T) (*manifest.Manifest, Options, *fakeExec) {
	t.Helper()
	m := &manifest.Manifest{Apps: map[string]manifest.AppConfig{
		"atuin":       {Install: map[string]manifest.InstallRecipe{"brew": {Manager: "brew", Package: "atuin"}}},
		"engram":      {Install: map[string]manifest.InstallRecipe{"darwin": {Manager: "brew", Package: "gentleman-programming/tap/engram"}}},
		"smartwindow": {Install: map[string]manifest.InstallRecipe{"darwin": {Manager: "brew", Cask: "kevnnard/tap/smartwindow"}}},
	}}
	brewfile := filepath.Join(t.TempDir(), "Brewfile")
	if err := os.WriteFile(brewfile, []byte("tap \"steipete/tap\"\n# comment\ncask \"steipete/tap/codexbar\", trusted: true\nbrew \"jq\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &fakeExec{t: t, out: map[string]string{
		"brew list --formula --installed-on-request --full-name": "atuin\ngentleman-programming/tap/engram\njq\nripgrep\nmas\nswiftfmt\nghostly\nacme/tools/fpm\nacme/tools/gotool\n",
		"brew list --cask": "smartwindow\ncodexbar\ngodot-mono\nmenubar\n",
		"brew tap":         "gentleman-programming/tap\nkevnnard/tap\nsteipete/tap\nacme/tools\nacme/apps\nlonely/tap\nhomebrew/core\n",
		"brew info --json=v2 acme/tools/fpm acme/tools/gotool ghostly mas ripgrep swiftfmt godot-mono menubar": infoJSON,
	}}
	return m, Options{Exec: f, Brewfiles: []string{brewfile}}, f
}

func TestPackagesNotDeclaredAreClassifiedBySystem(t *testing.T) {
	m, opts, f := brewFixture(t)
	res, err := Run(context.Background(), m, opts)
	if err != nil {
		t.Fatal(err)
	}
	both, mac := []string{"darwin", "linux"}, []string{"darwin"}
	want := []Item{
		{Name: "acme/apps/menubar", Kind: "cask", OS: mac},
		{Name: "acme/tools/fpm", Kind: "formula", OS: both},
		{Name: "acme/tools/gotool", Kind: "formula", OS: both},
		{Name: "ghostly", Kind: "formula", OS: mac},
		{Name: "godot-mono", Kind: "cask", OS: mac},
		{Name: "lonely/tap", Kind: "tap", OS: both},
		{Name: "mas", Kind: "formula", OS: mac},
		{Name: "ripgrep", Kind: "formula", OS: both},
		{Name: "swiftfmt", Kind: "formula", OS: mac},
	}
	if !reflect.DeepEqual(res.New, want) {
		t.Fatalf("new =\n%+v\nwant\n%+v", res.New, want)
	}
	if n := len(f.calls); n != 4 {
		t.Errorf("want 4 brew queries (one info batch), got %v", f.calls)
	}

	for name, wantApp := range map[string]manifest.AppConfig{
		"ripgrep":        {OS: both, Install: map[string]manifest.InstallRecipe{"brew": {Manager: "brew", Package: "ripgrep"}}},
		"mas":            {OS: mac, Install: map[string]manifest.InstallRecipe{"darwin": {Manager: "brew", Package: "mas"}}},
		"fpm":            {OS: both, Install: map[string]manifest.InstallRecipe{"brew": {Manager: "brew", Package: "acme/tools/fpm"}}},
		"godot-mono":     {OS: mac, Install: map[string]manifest.InstallRecipe{"darwin": {Manager: "brew", Cask: "godot-mono"}}},
		"menubar":        {OS: mac, Install: map[string]manifest.InstallRecipe{"darwin": {Manager: "brew", Cask: "acme/apps/menubar"}}},
		"tap-lonely-tap": {OS: both, Install: map[string]manifest.InstallRecipe{"brew": {Manager: "brew", Command: "brew tap lonely/tap"}}},
	} {
		got, ok := res.Apps[name]
		if !ok {
			t.Errorf("app %s not staged", name)
			continue
		}
		if !reflect.DeepEqual(got.OS, wantApp.OS) || !reflect.DeepEqual(got.Install, wantApp.Install) {
			t.Errorf("app %s = os %v install %+v; want os %v install %+v", name, got.OS, got.Install, wantApp.OS, wantApp.Install)
		}
	}
	for _, declared := range []string{"atuin", "engram", "smartwindow", "codexbar", "jq"} {
		if _, ok := res.Apps[declared]; ok {
			t.Errorf("%s is declared and must not be staged again", declared)
		}
	}
}

func TestNoBrewQueriesWithoutExecutor(t *testing.T) {
	res, err := Run(context.Background(), &manifest.Manifest{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.New) != 0 || len(res.Skipped) != 0 || len(res.Lines()) != 0 {
		t.Errorf("nothing to discover must print nothing: %+v", res)
	}
}

func writeFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func configHome(t *testing.T) string {
	home := t.TempDir()
	for _, rel := range []string{
		"atuin/config.toml",
		"linuxonly/x.conf",
		"wezterm/wezterm.lua",
		"starship.toml",
		"btop/btop.conf",
		"gcloud/credentials.db",
		"configstore/update-notifier.json",
		"github-copilot/apps.json",
		"gh-copilot/config.yml",
		"some-cache/blob",
		".DS_Store",
	} {
		writeFile(t, filepath.Join(home, ".config", rel), "x\n")
	}
	return home
}

func configManifest() *manifest.Manifest {
	return &manifest.Manifest{Apps: map[string]manifest.AppConfig{
		"atuin":  {Paths: []manifest.PathMapping{{Src: "~/.config/atuin/config.toml", Dest: "configs/atuin/config.toml"}}},
		"linuxy": {Paths: []manifest.PathMapping{{Src: "~/Library/linuxonly", Dest: "configs/linuxonly", SrcOS: map[string]string{"linux": "~/.config/linuxonly"}}}},
		"btop":   {Install: map[string]manifest.InstallRecipe{"brew": {Manager: "brew", Package: "btop"}}, Exclude: []string{"*.bak"}},
	}}
}

func TestConfigEntriesNotCoveredBecomeConfigApps(t *testing.T) {
	home := configHome(t)
	res, err := Run(context.Background(), configManifest(), Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	both := []string{"darwin", "linux"}
	wantNew := []Item{
		{Name: "btop", Kind: "config", OS: both},
		{Name: "starship", Kind: "config", OS: both},
		{Name: "wezterm", Kind: "config", OS: both},
	}
	if !reflect.DeepEqual(res.New, wantNew) {
		t.Fatalf("new = %+v\nwant %+v", res.New, wantNew)
	}
	cred := "may hold credentials"
	wantSkip := []Skip{
		{Name: "configstore", Reason: cred},
		{Name: "gcloud", Reason: cred},
		{Name: "gh-copilot", Reason: cred},
		{Name: "github-copilot", Reason: cred},
		{Name: "some-cache", Reason: "cache"},
	}
	if !reflect.DeepEqual(res.Skipped, wantSkip) {
		t.Fatalf("skipped = %+v\nwant %+v", res.Skipped, wantSkip)
	}

	wez := res.Apps["wezterm"]
	if !reflect.DeepEqual(wez.OS, both) || !reflect.DeepEqual(wez.Paths, []manifest.PathMapping{{Src: "~/.config/wezterm", Dest: "configs/wezterm"}}) {
		t.Errorf("wezterm app = %+v", wez)
	}
	star := res.Apps["starship"]
	if !reflect.DeepEqual(star.Paths, []manifest.PathMapping{{Src: "~/.config/starship.toml", Dest: "configs/starship/starship.toml"}}) {
		t.Errorf("starship app = %+v", star)
	}
	btop := res.Apps["btop"]
	if btop.Install["brew"].Package != "btop" || len(btop.Paths) != 1 || btop.Paths[0].Src != "~/.config/btop" ||
		!reflect.DeepEqual(btop.Paths[0].OS, both) {
		t.Errorf("btop app = %+v", btop)
	}
	if c := res.Configs["btop"]; len(c.Paths) != 1 || !contains(c.Exclude, "*.bak") {
		t.Errorf("btop backup must hold only the new path and keep its excludes: %+v", c)
	}
	for _, never := range []string{"gcloud", "configstore", "github-copilot", "gh-copilot", "some-cache", "atuin", "linuxonly"} {
		if _, ok := res.Configs[never]; ok {
			t.Errorf("%s must not be staged", never)
		}
	}
}

func TestConfigOfDiscoveredPackageAttachesToThatApp(t *testing.T) {
	m, opts, _ := brewFixture(t)
	opts.Home = t.TempDir()
	writeFile(t, filepath.Join(opts.Home, ".config", "ripgrep", "config"), "--smart-case\n")
	res, err := Run(context.Background(), m, opts)
	if err != nil {
		t.Fatal(err)
	}
	rg := res.Apps["ripgrep"]
	if rg.Install["brew"].Package != "ripgrep" || len(rg.Paths) != 1 || rg.Paths[0].Dest != "configs/ripgrep" {
		t.Errorf("ripgrep app = %+v", rg)
	}
	var kinds []string
	for _, it := range res.New {
		if it.Name == "ripgrep" {
			kinds = append(kinds, it.Kind)
		}
	}
	if !reflect.DeepEqual(kinds, []string{"config", "formula"}) {
		t.Errorf("ripgrep items = %v", kinds)
	}
}

func TestLinesListNewThenSkipped(t *testing.T) {
	res := &Result{
		New:     []Item{{Name: "godot-mono", Kind: "cask", OS: []string{"darwin"}}, {Name: "wezterm", Kind: "config", OS: []string{"darwin", "linux"}}},
		Skipped: []Skip{{Name: "gcloud", Reason: "may hold credentials"}},
	}
	want := []string{
		"New:",
		"  - godot-mono (cask): darwin",
		"  - wezterm (config): darwin, linux",
		"Skipped:",
		"  - gcloud: may hold credentials",
	}
	if got := res.Lines(); !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func TestConfigOfMacOnlyPackageListsThePackageSystems(t *testing.T) {
	m, opts, _ := brewFixture(t)
	opts.Home = t.TempDir()
	writeFile(t, filepath.Join(opts.Home, ".config", "mas", "config"), "x\n")
	res, err := Run(context.Background(), m, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range res.New {
		if it.Name == "mas" && it.Kind == "config" && !reflect.DeepEqual(it.OS, []string{"darwin"}) {
			t.Errorf("mas config listed for %v, want [darwin]", it.OS)
		}
	}
}

func TestCoveredCredentialFolderIsNotListedAsSkipped(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "gh", "config.yml"), "x\n")
	m := &manifest.Manifest{Apps: map[string]manifest.AppConfig{
		"gh": {Paths: []manifest.PathMapping{{Src: "~/.config/gh/config.yml", Dest: "configs/gh/config.yml"}}},
	}}
	res, err := Run(context.Background(), m, Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) != 0 || len(res.New) != 0 {
		t.Errorf("declared gh must be silent: new=%+v skipped=%+v", res.New, res.Skipped)
	}
}

func TestConfigOfDeclaredMacOnlyAppIsForMacOnly(t *testing.T) {
	home := t.TempDir()
	for _, n := range []string{"mole", "menuapp", "ngrok", "plain"} {
		writeFile(t, filepath.Join(home, ".config", n, "config"), "x\n")
	}
	m := &manifest.Manifest{Apps: map[string]manifest.AppConfig{
		"mole":     {Install: map[string]manifest.InstallRecipe{"darwin": {Manager: "brew", Package: "mole"}}},
		"menuapp": {Install: map[string]manifest.InstallRecipe{"brew": {Manager: "brew", Cask: "steipete/tap/menuapp"}}},
		"ngrok": {Install: map[string]manifest.InstallRecipe{
			"darwin": {Manager: "brew", Cask: "ngrok/ngrok/ngrok"}, "yay": {Manager: "yay", Package: "ngrok"}}},
	}}
	res, err := Run(context.Background(), m, Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	mac, both := []string{"darwin"}, []string{"darwin", "linux"}
	want := map[string][]string{"mole": mac, "menuapp": mac, "ngrok": both, "plain": both}
	for _, it := range res.New {
		if !reflect.DeepEqual(it.OS, want[it.Name]) {
			t.Errorf("%s listed for %v, want %v", it.Name, it.OS, want[it.Name])
		}
	}
	for name, w := range map[string][]string{"mole": mac, "menuapp": mac, "ngrok": both} {
		if p := res.Apps[name].Paths; len(p) != 1 || !reflect.DeepEqual(p[0].OS, w) {
			t.Errorf("%s paths = %+v, want os %v", name, p, w)
		}
	}
	for _, name := range []string{"mole", "menuapp"} {
		if !reflect.DeepEqual(res.Apps[name].OS, mac) {
			t.Errorf("%s app os = %v, want %v", name, res.Apps[name].OS, mac)
		}
	}
	if res.Apps["ngrok"].OS != nil {
		t.Errorf("ngrok app os = %v, want unset", res.Apps["ngrok"].OS)
	}
}

func discoverHome(t *testing.T, files ...string) *Result {
	t.Helper()
	home := t.TempDir()
	for _, rel := range files {
		writeFile(t, filepath.Join(home, ".config", rel), "x\n")
	}
	res, err := Run(context.Background(), &manifest.Manifest{}, Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestAppProfilesAreSkipped(t *testing.T) {
	res := discoverHome(t,
		"chromium/Local State",
		"google-chrome/Default/Preferences",
		"orca/Partitions/browser/Cookies",
		"wezterm/wezterm.lua",
	)
	reason := "browser or app profile, not a config"
	want := []Skip{{"chromium", reason}, {"google-chrome", reason}, {"orca", reason}}
	if !reflect.DeepEqual(res.Skipped, want) {
		t.Fatalf("skipped = %+v\nwant %+v", res.Skipped, want)
	}
	if len(res.Configs) != 1 || len(res.Configs["wezterm"].Paths) != 1 {
		t.Errorf("only wezterm must be staged: %+v", res.Configs)
	}
}

func TestLargeFoldersAreSkipped(t *testing.T) {
	home := t.TempDir()
	for name, size := range map[string]int64{"emulator": maxConfigBytes + 1, "editor": maxConfigBytes} {
		p := filepath.Join(home, ".config", name, "data", "blob")
		writeFile(t, p, "")
		if err := os.Truncate(p, size); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Run(context.Background(), &manifest.Manifest{}, Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	want := []Skip{{"emulator", "larger than 50 MB; track it with `dots add` if you need it"}}
	if !reflect.DeepEqual(res.Skipped, want) {
		t.Errorf("skipped = %+v\nwant %+v", res.Skipped, want)
	}
	if _, ok := res.Configs["editor"]; !ok {
		t.Error("a folder of exactly the limit must be staged")
	}
}

func TestBackupCopiesAreSkipped(t *testing.T) {
	res := discoverHome(t, "nvim.bak.1787087811/init.lua", "tool.bak/x", "tool.toml.20261111_121809.bk", "bakery/x")
	want := []Skip{{"nvim.bak.1787087811", "backup copy"}, {"tool.bak", "backup copy"}, {"tool.toml.20261111_121809.bk", "backup copy"}}
	if !reflect.DeepEqual(res.Skipped, want) {
		t.Errorf("skipped = %+v\nwant %+v", res.Skipped, want)
	}
	if _, ok := res.Configs["bakery"]; !ok {
		t.Error("bakery is not a backup copy")
	}
}

func TestMoreCredentialFoldersAreSkipped(t *testing.T) {
	res := discoverHome(t, "sunshine/credentials/cakey.pem", "shopify-cli-kit-nodejs/config.json")
	cred := "may hold credentials"
	want := []Skip{{"shopify-cli-kit-nodejs", cred}, {"sunshine", cred}}
	if !reflect.DeepEqual(res.Skipped, want) {
		t.Errorf("skipped = %+v\nwant %+v", res.Skipped, want)
	}
}

func TestLinuxDesktopConfigsAreForLinuxOnly(t *testing.T) {
	res := discoverHome(t, "hypr/hyprland.lua", "mimeapps.list", "wezterm/wezterm.lua")
	want := []Item{
		{Name: "hypr", Kind: "config", OS: []string{"linux"}},
		{Name: "mimeapps", Kind: "config", OS: []string{"linux"}},
		{Name: "wezterm", Kind: "config", OS: []string{"darwin", "linux"}},
	}
	if !reflect.DeepEqual(res.New, want) {
		t.Fatalf("new = %+v\nwant %+v", res.New, want)
	}
	if !reflect.DeepEqual(res.Apps["hypr"].OS, []string{"linux"}) {
		t.Errorf("hypr app = %+v", res.Apps["hypr"])
	}
}

func TestDiscoveredTokenFilesAreMasked(t *testing.T) {
	res := discoverHome(t, "mcp/mcp.json", "ngrok/ngrok.yml")
	for name, file := range map[string]string{"mcp": "mcp.json", "ngrok": "ngrok.yml"} {
		if !contains(res.Configs[name].Secrets, file) || !contains(res.Apps[name].Secrets, file) {
			t.Errorf("%s must be masked: %+v", file, res.Configs[name])
		}
	}
}

func TestDeclaredNgrokTokenIsMasked(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "ngrok", "ngrok.yml"), "x\n")
	res, err := Run(context.Background(), manifest.DefaultManifest(), Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if !contains(res.Configs["ngrok"].Secrets, "ngrok.yml") {
		t.Errorf("ngrok.yml must be masked: %+v", res.Configs["ngrok"])
	}
}

func TestNestedProfilesAreSkipped(t *testing.T) {
	res := discoverHome(t,
		"BraveSoftware/Brave-Browser/Default/Cookies",
		"BraveSoftware/Brave-Beta/First Run",
		"vendor/app/Cookies",
		"mozilla/firefox/ab.default/cookies.sqlite",
		"vendor3/app/Default/Preferences",
		"vendor4/app/Session Storage/1.ldb",
		"themes/dark/Default/theme.toml",
	)
	reason := "browser or app profile, not a config"
	want := []Skip{{"BraveSoftware", reason}, {"mozilla", reason}, {"vendor", reason}, {"vendor3", reason}, {"vendor4", reason}}
	if !reflect.DeepEqual(res.Skipped, want) {
		t.Errorf("skipped = %+v\nwant %+v", res.Skipped, want)
	}
	if _, ok := res.Configs["themes"]; !ok {
		t.Error("a nested folder named Default is not a profile by itself")
	}
}

func TestConfigOfDeclaredAppMasksTokenFiles(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "blender", "mcp.json"), "{}\n")
	res, err := Run(context.Background(), manifest.DefaultManifest(), Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"mcp.json", "*token*", "*credential*", "*secret*"} {
		if !contains(res.Configs["blender"].Secrets, name) {
			t.Errorf("blender secrets lack %q: %v", name, res.Configs["blender"].Secrets)
		}
	}
}

func TestCommandLineToolLoginsAreSkipped(t *testing.T) {
	res := discoverHome(t, "codexbar/config.json", "netlify/config.json", "rclone/rclone.conf", "glab-cli/config.yml", "hub")
	if len(res.Configs) != 0 || len(res.Skipped) != 5 {
		t.Errorf("configs = %v, skipped = %+v", res.Configs, res.Skipped)
	}
}

func TestLinkedLargeFileIsSkipped(t *testing.T) {
	home := t.TempDir()
	big := filepath.Join(home, "big.iso")
	writeFile(t, big, "")
	if err := os.Truncate(big, maxConfigBytes+1); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(home, ".config", "tool.toml"), "x\n")
	if err := os.Symlink(big, filepath.Join(home, ".config", "game.iso")); err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), &manifest.Manifest{}, Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Skipped) != 1 || res.Skipped[0].Name != "game.iso" {
		t.Errorf("skipped = %+v", res.Skipped)
	}
}
