package launcher

import (
	"os"
	"path/filepath"
	"strings"
)

// desktopQuote quotes an argument of Exec= (double quotes, with \ and " and ` and $ escaped).
func desktopQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`)
	return `"` + r.Replace(s) + `"`
}

func desktopEntry(o Options, icon string) string {
	return "[Desktop Entry]\nType=Application\nName=Veritmo\nComment=Abre Veritmo (y lo arranca si no está en marcha)\nComment[en]=Opens Veritmo (and starts it if it is not running)\n" +
		"Exec=" + desktopQuote(o.Binary) + " open --dir " + desktopQuote(o.Dir) + "\nIcon=" + icon + "\nTerminal=false\nCategories=AudioVideo;Graphics;\nX-Veritmo-Launcher=true\n" +
		// the right-click menu of the icon in the applications menu and in the dock: the way to uninstall that Linux allows (it has no list of installed apps to hook into)
		"Actions=Uninstall;\n\n[Desktop Action Uninstall]\nName=Desinstalar Veritmo\nName[en]=Uninstall Veritmo\nExec=" + desktopQuote(o.Binary) + " setup --uninstall --dir " + desktopQuote(o.Dir) + "\nIcon=" + icon + "\n"
}

func installLinux(o Options) Result {
	res := Result{Made: []Entry{}, Failed: []Failure{}}
	folder := filepath.Join(o.Dir, Folder)
	icon := filepath.Join(folder, "veritmo.png")
	if err := writeFile(icon, asset("veritmo.png"), 0o644); err != nil {
		res.Failed = append(res.Failed, Failure{icon, reason(err)})
		return res
	}
	res.Made = append(res.Made, Entry{Path: folder, Check: "-"})
	content := []byte(desktopEntry(o, icon))

	targets := []string{filepath.Join(o.Home, ".local", "share", "applications", "veritmo.desktop")}
	if d := linuxDesktopDir(o); d != "" {
		targets = append(targets, filepath.Join(d, "veritmo.desktop"))
	}
	for i, path := range targets {
		if err := writeFile(path, content, 0o755); err != nil {
			res.Failed = append(res.Failed, Failure{path, reason(err)})
			continue
		}
		_ = os.Chmod(path, 0o755)
		if i > 0 { // on the desktop GNOME asks before running it unless it is marked as trusted
			_, _ = o.run("gio", "set", path, "metadata::trusted", "true")
		}
		res.Made = append(res.Made, entryOf(path, ""))
	}
	return res
}

// linuxDesktopDir is the desktop folder of the person ("" when there is none: a server without a desktop is not a failure).
func linuxDesktopDir(o Options) string {
	if out, err := o.run("xdg-user-dir", "DESKTOP"); err == nil {
		if d := strings.TrimSpace(string(out)); d != "" && filepath.Clean(d) != filepath.Clean(o.Home) && isDir(d) {
			return d
		}
	}
	if d := filepath.Join(o.Home, "Desktop"); isDir(d) {
		return d
	}
	return ""
}
