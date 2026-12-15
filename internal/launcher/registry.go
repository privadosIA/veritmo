package launcher

// registry.go: the entry of Windows' list of installed apps (Settings > Apps), so that its Uninstall button starts the uninstall of Veritmo
// (`veritmo setup --uninstall`). It is a key of the user's own hive (HKCU): no administrator rights. It is the only key this package ever writes or removes.

import "strconv"

// UninstallKey is the key of Veritmo in the list of installed apps of the user.
const UninstallKey = `HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Veritmo`

// UninstallString is what Windows runs when the person presses Uninstall: the page of the setup, open on the removal of this install.
func UninstallString(o Options) string {
	return `"` + o.Binary + `" setup --uninstall --dir "` + o.Dir + `"`
}

func registryScript(o Options, icon string) string {
	script := `$ErrorActionPreference = 'Stop'
$k = ` + psQuote(UninstallKey) + `
New-Item -Path $k -Force | Out-Null
$strings = [ordered]@{
  DisplayName = 'Veritmo'
  Publisher = 'Veritmo'
  InstallLocation = ` + psQuote(o.Dir) + `
  DisplayIcon = ` + psQuote(icon) + `
  UninstallString = ` + psQuote(UninstallString(o)) + `
`
	if o.Version != "" {
		script += "  DisplayVersion = " + psQuote(o.Version) + "\n"
	}
	script += `}
foreach ($n in $strings.Keys) { Set-ItemProperty -Path $k -Name $n -Value $strings[$n] -Type String }
Set-ItemProperty -Path $k -Name NoModify -Value 1 -Type DWord
Set-ItemProperty -Path $k -Name NoRepair -Value 1 -Type DWord
`
	if o.SizeBytes > 0 {
		script += "Set-ItemProperty -Path $k -Name EstimatedSize -Value " + strconv.FormatInt((o.SizeBytes+1023)/1024, 10) + " -Type DWord\n"
	}
	return script
}

// RegisterUninstall writes the entry. It is only for Windows; anywhere else it does nothing.
func RegisterUninstall(o Options, icon string) error {
	if o.System != "windows" {
		return nil
	}
	_, err := o.run("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", registryScript(o, icon))
	return err
}

// UnregisterUninstall removes the entry (and nothing else: the key is not a parameter). A key that is not there is not an error. It is only for Windows.
func UnregisterUninstall(o Options) error {
	if o.System != "windows" {
		return nil
	}
	script := "Remove-Item -LiteralPath " + psQuote(UninstallKey) + " -Recurse -Force -ErrorAction SilentlyContinue"
	_, err := o.run("powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	return err
}
