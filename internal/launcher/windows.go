package launcher

import (
	"path/filepath"
	"strings"
)

// psQuote quotes for PowerShell with single quotes (a quote is doubled).
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// windowsScript makes the shortcut on the desktop and in the Start menu with the folders Windows says (they may be redirected, to OneDrive for instance) and
// prints the path of each one that it made, one per line. The window opens minimised: veritmo is a console program.
func windowsScript(o Options, icon string) string {
	return `$ErrorActionPreference = 'Stop'
$ws = New-Object -ComObject WScript.Shell
$folders = @([Environment]::GetFolderPath('Desktop'), [Environment]::GetFolderPath('Programs'))
foreach ($f in $folders) {
  if (-not $f -or -not (Test-Path -LiteralPath $f)) { continue }
  try {
    $path = Join-Path $f 'Veritmo.lnk'
    $s = $ws.CreateShortcut($path)
    $s.TargetPath = ` + psQuote(o.Binary) + `
    $s.Arguments = 'open --dir "' + ` + psQuote(o.Dir) + ` + '"'
    $s.WorkingDirectory = ` + psQuote(o.Dir) + `
    $s.IconLocation = ` + psQuote(icon+",0") + `
    $s.Description = 'Veritmo'
    $s.WindowStyle = 7
    $s.Save()
    Write-Output $path
  } catch { Write-Output ('ERROR ' + $path + ' ' + $_.Exception.Message) }
}
`
}

func installWindows(o Options) Result {
	res := Result{Made: []Entry{}, Failed: []Failure{}}
	folder := filepath.Join(o.Dir, Folder)
	icon := filepath.Join(folder, "veritmo.ico")
	if err := writeFile(icon, asset("veritmo.ico"), 0o644); err != nil {
		res.Failed = append(res.Failed, Failure{icon, reason(err)})
		return res
	}
	res.Made = append(res.Made, Entry{Path: folder, Check: "-"})
	out, err := o.run("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", windowsScript(o, icon))
	if err != nil {
		res.Failed = append(res.Failed, Failure{"Veritmo.lnk", "PowerShell could not make the shortcut: " + reason(err)})
		return res
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "ERROR "):
			res.Failed = append(res.Failed, Failure{"Veritmo.lnk", strings.TrimPrefix(line, "ERROR ")})
		case filepath.IsAbs(line):
			res.Made = append(res.Made, entryOf(line, ""))
		}
	}
	// the entry of the list of installed apps: its Uninstall button starts the uninstall of this install
	if err := RegisterUninstall(o, icon); err != nil {
		res.Failed = append(res.Failed, Failure{"Windows: Settings > Apps", "the entry of the list of installed apps could not be made: " + reason(err)})
	} else {
		res.Registry = UninstallKey
	}
	return res
}
