package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// the app is a folder with a script: Finder shows it with the icon, a double click runs the script, which calls `veritmo open`. If that fails it says so in a
// window, because an app that does nothing when clicked is the worst thing this can do.
func darwinScript(o Options) string {
	return "#!/bin/sh\n# Written by `veritmo setup`: opens Veritmo and starts it if it is not running.\n" +
		shellQuote(o.Binary) + " open --dir " + shellQuote(o.Dir) + " >> " + shellQuote(filepath.Join(o.Dir, "veritmo.log")) + " 2>&1 || " +
		"osascript -e 'display dialog \"Veritmo se ha atragantado al arrancar. Echa un ojo a veritmo.log, en la carpeta de la instalación.\" buttons {\"Vale\"} with icon caution' >/dev/null 2>&1\n"
}

const darwinPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>Veritmo</string>
	<key>CFBundleDisplayName</key><string>Veritmo</string>
	<key>CFBundleIdentifier</key><string>local.veritmo.launcher</string>
	<key>CFBundleExecutable</key><string>Veritmo</string>
	<key>CFBundleIconFile</key><string>veritmo</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>1.0</string>
	<key>LSMinimumSystemVersion</key><string>11.0</string>
	<key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
`

// the second app, next to the first in Applications: macOS has no list of installed apps with an Uninstall button (dragging an app to the Bin removes only the
// app and leaves the server and the install), so this one opens the removal of the install.
func darwinUninstallScript(o Options) string {
	return "#!/bin/sh\n# Written by `veritmo setup`: opens the removal of this install of Veritmo (nothing is removed until it is confirmed on the page).\n" +
		shellQuote(o.Binary) + " setup --uninstall --dir " + shellQuote(o.Dir) + " >> " + shellQuote(filepath.Join(o.Dir, "veritmo.log")) + " 2>&1 || " +
		"osascript -e 'display dialog \"No he podido abrir la desinstalación de Veritmo. Si ya no tienes el programa, borra la carpeta de la instalación a mano.\" buttons {\"Vale\"} with icon caution' >/dev/null 2>&1\n"
}

const (
	// UninstallApp is the name of the app that opens the removal; its executable is darwinUninstallExe.
	UninstallApp       = "Desinstalar Veritmo.app"
	darwinUninstallExe = "Uninstall"
)

var darwinUninstallPlist = strings.NewReplacer(
	"<key>CFBundleName</key><string>Veritmo</string>", "<key>CFBundleName</key><string>Desinstalar Veritmo</string>",
	"<key>CFBundleDisplayName</key><string>Veritmo</string>", "<key>CFBundleDisplayName</key><string>Desinstalar Veritmo</string>",
	"local.veritmo.launcher", "local.veritmo.uninstaller",
	"<key>CFBundleExecutable</key><string>Veritmo</string>", "<key>CFBundleExecutable</key><string>"+darwinUninstallExe+"</string>",
).Replace(darwinPlist)

func makeApp(app string, o Options) error {
	return makeAppWith(app, o, darwinPlist, "Veritmo", darwinScript(o))
}

func makeAppWith(app string, o Options, plist, exe, script string) error {
	_ = os.RemoveAll(app)
	if err := writeFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(app, "Contents", "MacOS", exe), []byte(script), 0o755); err != nil {
		return err
	}
	if err := writeFile(filepath.Join(app, "Contents", "Resources", "veritmo.icns"), asset("veritmo.icns"), 0o644); err != nil {
		return err
	}
	now := time.Now()
	_ = os.Chtimes(app, now, now) // so that Finder looks at it again and shows the icon
	return nil
}

func installDarwin(o Options) Result {
	res := Result{Made: []Entry{}, Failed: []Failure{}}
	// the applications of the person, and the desktop where it cannot be missed (there only if the folder is there)
	for _, root := range []string{filepath.Join(o.Home, "Applications"), filepath.Join(o.Home, "Desktop")} {
		if strings.HasSuffix(root, "Desktop") && !isDir(root) {
			continue
		}
		app := filepath.Join(root, Name+".app")
		if err := makeApp(app, o); err != nil {
			res.Failed = append(res.Failed, Failure{app, reason(err)})
			continue
		}
		res.Made = append(res.Made, entryOf(app, "Contents/MacOS/Veritmo"))
	}
	// the app that uninstalls: in Applications only (on the desktop it would be one more thing to click by mistake)
	un := filepath.Join(o.Home, "Applications", UninstallApp)
	if err := makeAppWith(un, o, darwinUninstallPlist, darwinUninstallExe, darwinUninstallScript(o)); err != nil {
		res.Failed = append(res.Failed, Failure{un, reason(err)})
	} else {
		res.Made = append(res.Made, entryOf(un, "Contents/MacOS/"+darwinUninstallExe))
	}
	return res
}
