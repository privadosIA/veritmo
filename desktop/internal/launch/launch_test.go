package launch

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

var veritmo string // the real program, built once for these tests

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "veritmo-desktop-test-")
	if err != nil {
		panic(err)
	}
	veritmo = filepath.Join(dir, "veritmo")
	if runtime.GOOS == "windows" {
		veritmo += ".exe"
	}
	build := exec.Command("go", "build", "-o", veritmo, "./cmd/veritmo")
	build.Dir = filepath.Join("..", "..", "..") // the root of the repository
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		panic("building veritmo: " + err.Error() + "\n" + string(out))
	}
	isolate(filepath.Join(dir, "home")) // after the build, which uses the caches of the person
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// testHome is the home of these tests and of every program they start.
var testHome string

// isolate gives the tests, and the children that inherit their environment, a home, settings and caches of their own, and
// drops the variables that configure the program: nothing of the machine's is read, and the database is the SQLite file of
// the install folder of each test, never a server.
func isolate(home string) {
	testHome = home
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		for _, prefix := range []string{"VERITMO_", "MO_", "ORCHESTRATOR_", "XDG_"} {
			// XDG_RUNTIME_DIR is the session's, not a folder of settings
			if strings.HasPrefix(name, prefix) && name != "XDG_RUNTIME_DIR" {
				os.Unsetenv(name)
			}
		}
	}
	for name, value := range map[string]string{
		"HOME": home, "USERPROFILE": home,
		"APPDATA": filepath.Join(home, "appdata"), "LOCALAPPDATA": filepath.Join(home, "localappdata"),
		"XDG_CONFIG_HOME": filepath.Join(home, "config"), "XDG_CACHE_HOME": filepath.Join(home, "cache"), "XDG_DATA_HOME": filepath.Join(home, "data"),
	} {
		if err := os.Setenv(name, value); err != nil {
			panic(err)
		}
	}
}

// The tests, and what they start, never see the settings of the machine nor its database.
func TestTheTestsHaveTheirOwnSettingsAndDatabase(t *testing.T) {
	if got := os.Getenv("XDG_CONFIG_HOME"); !strings.HasPrefix(got, testHome) || testHome == "" {
		t.Fatalf("the settings folder is not the tests' own: %q", got)
	}
	dir := install(t)
	c, err := Start(context.Background(), Plan(veritmo, dir, os.Getpid(), "", Token()), 60*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Kill()
	if _, err := os.Stat(filepath.Join(dir, ".orchestrator", "orchestrator.db")); err != nil {
		t.Errorf("the database is the file of the install: %v", err)
	}
}

func get(t *testing.T, u, token string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", u, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func install(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, RecordFile), []byte(`{"version":1,"items":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestPlanSetsUpWhenThereIsNoInstallAndServesWhenThereIs(t *testing.T) {
	empty := t.TempDir()
	s := Plan("/x/veritmo", empty, 4242, "es", "tok")
	if s.Mode != Setup || s.Args[0] != "setup" || s.Dir != "" || s.Token != "" {
		t.Fatalf("no install: %+v", s)
	}
	joined := strings.Join(s.Args, " ")
	for _, want := range []string{"--no-browser", "--port 0", "--print-address-json", "--parent-pid 4242", "--dir " + empty, "--lang es"} {
		if !strings.Contains(joined, want) {
			t.Errorf("setup lacks %q: %s", want, joined)
		}
	}
	if strings.Contains(strings.Join(Plan("/x/veritmo", empty, 1, "", "tok").Args, " "), "--lang") {
		t.Error("without a language of the system the page chooses its own")
	}
	dir := install(t)
	s = Plan("/x/veritmo", dir, 4242, "en", "tok")
	if s.Mode != Serve || s.Dir != dir || s.Token != "tok" {
		t.Fatalf("an install: %+v", s)
	}
	joined = strings.Join(s.Args, " ")
	for _, want := range []string{"serve", "--addr 127.0.0.1:0", "--token tok", "--print-address-json", "--parent-pid 4242", "--projects-dir projects", "--models-dir models", "--db .orchestrator/orchestrator.db"} {
		if !strings.Contains(joined, want) {
			t.Errorf("serve lacks %q: %s", want, joined)
		}
	}
	if Installed("") || Installed(empty) || !Installed(dir) {
		t.Error("an install is a folder with the record")
	}
	if Token() == Token() || len(Token()) < 32 {
		t.Error("a token for each session, and a long one")
	}
}

func TestStartSetupGivesTheAddressOfAPageThatAnswers(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Veritmo")
	c, err := Start(context.Background(), Plan(veritmo, dir, os.Getpid(), "", ""), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Kill()
	u, err := url.Parse(c.URL)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "0" || u.Query().Get("t") == "" {
		t.Fatalf("the address: %q", c.URL)
	}
	if code, body := get(t, c.URL, ""); code != 200 || !strings.Contains(body, "Veritmo") {
		t.Errorf("the page: %d %.80s", code, body)
	}
	if err := c.Kill(); err != nil {
		t.Logf("kill: %v", err)
	}
	select {
	case <-c.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the child did not end")
	}
}

func TestStartServeOfAnInstallGivesAnAddressWithTheSessionTokenAndStopsOnShutdown(t *testing.T) {
	dir := install(t)
	tok := Token()
	c, err := Start(context.Background(), Plan(veritmo, dir, os.Getpid(), "", tok), 60*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Kill()
	u, _ := url.Parse(c.URL)
	if u.Query().Get("t") != tok {
		t.Fatalf("the address carries the session token: %q", c.URL)
	}
	base := u.Scheme + "://" + u.Host
	if code, _ := get(t, base+"/api/health", tok); code != 200 {
		t.Errorf("health: %d", code)
	}
	if code, body := get(t, base+"/api/busy", tok); code != 200 || !strings.Contains(body, `"busy":false`) {
		t.Errorf("busy: %d %s", code, body)
	}
	if code, _ := get(t, base+"/api/busy", ""); code != 401 {
		t.Errorf("without the token: %d", code)
	}
	req, _ := http.NewRequest("POST", base+"/api/shutdown", strings.NewReader("{}"))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusAccepted {
		t.Fatalf("shutdown: %v %v", err, resp)
	}
	resp.Body.Close()
	select {
	case <-c.Done():
		if c.Err() != nil {
			t.Errorf("an orderly stop ends with status 0: %v", c.Err())
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the server did not stop after /api/shutdown")
	}
}

func TestAChildThatEndsBeforeSayingWhereItListensIsAnErrorWithItsLastLines(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	_, err := Start(context.Background(), Spec{Mode: Setup, Binary: "sh", Args: []string{"-c", "echo explota por aqui >&2; exit 3"}}, 10*time.Second)
	if err == nil || !strings.Contains(err.Error(), "explota por aqui") {
		t.Fatalf("the error says what the child wrote: %v", err)
	}
}

func TestAChildThatNeverSaysWhereItListensIsKilled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	start := time.Now()
	_, err := Start(context.Background(), Spec{Mode: Setup, Binary: "sleep", Args: []string{"30"}}, 300*time.Millisecond)
	if err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("%v after %s", err, time.Since(start))
	}
}

func TestTheChildEndsWhenItsParentDisappears(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	parent := exec.Command("sleep", "30")
	if err := parent.Start(); err != nil {
		t.Skip(err)
	}
	go func() { _ = parent.Wait() }()
	defer parent.Process.Kill()
	dir := filepath.Join(t.TempDir(), "Veritmo")
	c, err := Start(context.Background(), Plan(veritmo, dir, parent.Process.Pid, "", ""), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Kill()
	select {
	case <-c.Done():
		t.Fatal("the parent is alive: the child must stay")
	case <-time.After(1500 * time.Millisecond):
	}
	_ = parent.Process.Kill()
	select {
	case <-c.Done():
	case <-time.After(15 * time.Second):
		t.Fatalf("the child (pid %s) outlived its parent", strconv.Itoa(c.Pid()))
	}
}

func TestFindBinaryPrefersTheEnvironmentThenNextToTheApp(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "veritmo-desktop")
	name := "veritmo"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	t.Setenv("VERITMO_BIN", "")
	if _, err := FindBinary(app); err != ErrNotBuilt {
		t.Errorf("nothing there: %v", err)
	}
	os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o755)
	if p, err := FindBinary(app); err != nil || p != filepath.Join(dir, name) {
		t.Errorf("next to the app: %q %v", p, err)
	}
	t.Setenv("VERITMO_BIN", "/elsewhere/veritmo")
	if p, _ := FindBinary(app); p != "/elsewhere/veritmo" {
		t.Errorf("the environment wins: %q", p)
	}
}

func TestTheAppRemembersTheInstallFolderItUsedLast(t *testing.T) {
	root := t.TempDir()
	if InstallDir(root) != DefaultDir() {
		t.Error("nothing remembered: the folder the setup proposes")
	}
	dir := install(t)
	RememberInstallDir(root, dir)
	if InstallDir(root) != dir {
		t.Errorf("the one it used: %q", InstallDir(root))
	}
	RememberInstallDir(root, filepath.Join(t.TempDir(), "gone")) // an install that is not there any more
	if InstallDir(root) != DefaultDir() {
		t.Error("a folder with no install is not used")
	}
}

func TestPlanSetupManagesAnExistingInstall(t *testing.T) {
	dir := install(t)
	s := PlanSetup("/x/veritmo", dir, 7, "")
	if s.Mode != Setup || !strings.Contains(strings.Join(s.Args, " "), "--dir "+dir) || s.Dir != "" {
		t.Errorf("%+v", s)
	}
}

func TestStopAsksTheServerToShutDownAndItEndsOnItsOwnWithStatusZero(t *testing.T) {
	dir := install(t)
	tok := Token()
	c, err := Start(context.Background(), Plan(veritmo, dir, os.Getpid(), "", tok), 60*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Kill()
	if busy, _, err := c.Busy(context.Background()); err != nil || busy {
		t.Errorf("an idle server is not busy: %v %v", busy, err)
	}
	start := time.Now()
	if err := c.Stop(context.Background(), 10*time.Second); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 8*time.Second || c.Err() != nil {
		t.Errorf("an orderly stop: %s, %v (a kill would show)", time.Since(start), c.Err())
	}
}

func TestStopCancelsAndExitsTheSetup(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Veritmo")
	c, err := Start(context.Background(), Plan(veritmo, dir, os.Getpid(), "", ""), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Kill()
	if busy, _, err := c.Busy(context.Background()); err != nil || busy {
		t.Errorf("a setup that installs nothing is not busy: %v %v", busy, err)
	}
	if err := c.Stop(context.Background(), 10*time.Second); err != nil || c.Err() != nil {
		t.Errorf("%v / %v", err, c.Err())
	}
}

// Busy reads what each answers; here with servers that say it.
func TestBusyReadsTheAnswerOfTheServerAndOfTheSetup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/busy":
			if r.Header.Get("Authorization") != "Bearer tok" {
				w.WriteHeader(401)
				return
			}
			io.WriteString(w, `{"busy":true,"what":"a render"}`)
		case "/setup/api/progress":
			if r.Header.Get("X-Setup-Token") != "tok" {
				w.WriteHeader(403)
				return
			}
			io.WriteString(w, `{"state":"running"}`)
		}
	}))
	defer srv.Close()
	for _, mode := range []Mode{Serve, Setup} {
		c := &Child{Spec: Spec{Mode: mode}, URL: srv.URL + "/?t=tok"}
		busy, what, err := c.Busy(context.Background())
		if err != nil || !busy || what == "" {
			t.Errorf("%s: %v %q %v", mode, busy, what, err)
		}
	}
	bad := &Child{Spec: Spec{Mode: Serve}, URL: srv.URL + "/?t=wrong"}
	if _, _, err := bad.Busy(context.Background()); err == nil {
		t.Error("a refused question is an error, not 'not busy'")
	}
}

func TestStopKillsAChildThatDoesNotAnswer(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sleep")
	}
	// a child that prints an address nobody serves and then sleeps: it cannot be asked to stop
	c, err := Start(context.Background(), Spec{Mode: Setup, Binary: "sh", Args: []string{"-c", `echo '{"url":"http://127.0.0.1:1/?t=x"}'; sleep 30`}}, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := c.Stop(context.Background(), 700*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 8*time.Second {
		t.Errorf("it took %s", time.Since(start))
	}
}

func TestPlanSetupRunsForTheApp(t *testing.T) {
	for _, dir := range []string{t.TempDir(), install(t)} {
		if !strings.Contains(strings.Join(Plan("/x/veritmo", dir, 1, "", "t").Args, " "), "--for-app") && !Installed(dir) {
			t.Error("the first run is for the app")
		}
	}
	if !strings.Contains(strings.Join(PlanSetup("/x/veritmo", install(t), 1, "").Args, " "), "--for-app") {
		t.Error("so is the management of an install")
	}
}

func TestEventsAfterTheAddressAreReadInOrder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	script := `echo '{"url":"http://127.0.0.1:1/?t=x"}'; echo '{"event":"installed","dir":"/home/a/Veritmo"}'; echo not json; echo '{"event":"exit"}'`
	c, err := Start(context.Background(), Spec{Mode: Setup, Binary: "sh", Args: []string{"-c", script}}, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var got []Event
	for ev := range c.Events { // closed when the child ends
		got = append(got, ev)
	}
	if len(got) != 2 || got[0] != (Event{Event: "installed", Dir: "/home/a/Veritmo"}) || got[1].Event != "exit" {
		t.Errorf("%+v", got)
	}
}

// The real setup with --for-app on an install: opening Veritmo says "installed" with the folder, starts no server of its own and makes no icon.
func TestTheRealSetupForTheAppStartsNoServerAndMakesNoIcon(t *testing.T) {
	dir := install(t)
	c, err := Start(context.Background(), PlanSetup(veritmo, dir, os.Getpid(), ""), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Kill()
	code, body, err := c.call(context.Background(), "POST", "/setup/api/manage/open", map[string]string{"dir": dir})
	if err != nil || code != 200 || !strings.Contains(string(body), `"for_app":true`) {
		t.Fatalf("%d %s %v", code, body, err)
	}
	select {
	case ev := <-c.Events:
		if ev.Event != "installed" || ev.Dir != dir {
			t.Errorf("%+v", ev)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the app was not told")
	}
	if _, _, err := c.call(context.Background(), "POST", "/setup/api/close", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.Done():
		if c.Err() != nil {
			t.Errorf("a clean exit: %v", c.Err())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the setup did not exit after close")
	}
	for _, f := range []string{"launcher", "start-veritmo.sh", "start-veritmo.cmd", "veritmo.log"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("%s was written: the setup made a server or an icon", f)
		}
	}
	if resp, err := http.Get("http://127.0.0.1:4666/api/health"); err == nil {
		resp.Body.Close()
		t.Log("something else answers on 4666 (not this test's)")
	}
}

func TestTheRealSetupForTheAppSaysExit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Veritmo")
	c, err := Start(context.Background(), PlanSetup(veritmo, dir, os.Getpid(), ""), 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Kill()
	if _, _, err := c.call(context.Background(), "POST", "/setup/api/exit", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-c.Events:
		if ev.Event != "exit" {
			t.Errorf("%+v", ev)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the app was not told")
	}
	select {
	case <-c.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("it did not exit")
	}
}

// What the app does when a child ends by itself, with children that say what the setup says.
func TestWhatTheAppDoesWhenTheSetupEnds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	inst := install(t)
	empty := t.TempDir()
	run := func(script string, code string) (error, string, bool) {
		t.Helper()
		c, err := Start(context.Background(), Spec{Mode: Setup, Binary: "sh", Args: []string{"-c", `echo '{"url":"http://127.0.0.1:1/?t=x"}'; ` + script + `; exit ` + code}}, 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		d, ex := c.Outcome()
		return c.Err(), d, ex
	}
	other := filepath.Join(t.TempDir(), "elegida")
	for _, c := range []struct {
		name, script, code string
		dir                string
		want               Action
		wantDir            string
	}{
		{"Open Veritmo after an install", `echo '{"event":"installed","dir":"` + other + `"}'`, "0", empty, ActServe, other},
		{"Exit from the management of an install", `echo '{"event":"exit"}'`, "0", inst, ActServe, inst},
		{"Exit from the first setup", `echo '{"event":"exit"}'`, "0", empty, ActQuit, ""},
		{"it ends without saying anything", `true`, "0", inst, ActQuit, ""},
		{"it crashes", `echo '{"event":"installed","dir":"x"}'`, "3", inst, ActFail, ""},
	} {
		err, installed, exited := run(c.script, c.code)
		act, dir := Next(err, installed, exited, c.dir)
		if act != c.want || dir != c.wantDir {
			t.Errorf("%s: %v %q, want %v %q", c.name, act, dir, c.want, c.wantDir)
		}
	}
}

func TestPlanUninstallOpensTheRemovalOfTheInstall(t *testing.T) {
	dir := install(t)
	s := PlanUninstall("/x/veritmo", dir, 7, "")
	joined := strings.Join(s.Args, " ")
	if s.Mode != Setup || !strings.Contains(joined, "--uninstall") || !strings.Contains(joined, "--for-app") || !strings.Contains(joined, "--dir "+dir) {
		t.Errorf("%+v", s)
	}
}

func TestRemoveArchiveIconsRunsTheRealCommandOnlyOnAnInstall(t *testing.T) {
	if out, err := RemoveArchiveIcons(context.Background(), veritmo, t.TempDir()); out != "" || err != nil {
		t.Errorf("no install, nothing to do: %q %v", out, err)
	}
	dir := install(t)
	out, err := RemoveArchiveIcons(context.Background(), veritmo, dir)
	if err != nil || !strings.Contains(out, "Removed 0 icons") {
		t.Errorf("%q %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, RecordFile)); err != nil {
		t.Error("the install stays")
	}
}

// RemoveInstall deletes an install: these tests never let it reach a real one. Without a remembered folder it falls back to the default one in the HOME of
// whoever runs the test, so HOME is a temporary folder.
func isolateHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestRemoveInstallTakesTheInstallTheAppRemembersAndKeepsTheDataUnlessAsked(t *testing.T) {
	isolateHome(t)
	root := t.TempDir()
	dir := install(t)
	os.WriteFile(filepath.Join(dir, "scenes.yaml"), []byte("mine"), 0o644)
	RememberInstallDir(root, dir)
	out, err := RemoveInstall(context.Background(), veritmo, root, false)
	if err != nil || !strings.Contains(out, "Removed") {
		t.Fatalf("%q %v", out, err)
	}
	if _, err := os.Stat(filepath.Join(dir, RecordFile)); err == nil {
		t.Error("the install is still there")
	}
	if _, err := os.Stat(filepath.Join(dir, "scenes.yaml")); err != nil {
		t.Error("the data stays unless asked")
	}
	// the uninstaller of the system may run when there is nothing left: the default folder (in the temporary HOME) holds no install
	if out, err := RemoveInstall(context.Background(), veritmo, t.TempDir(), false); err != nil || !strings.Contains(out, "nothing to remove") {
		t.Errorf("nothing to remove is not an error: %q %v", out, err)
	}
}
