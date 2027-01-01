package musicsvc

// service.go: the generators and CLAP as .NET services run by this program as ordinary processes (published by
// scripts/get-services.sh into bin/services/<name>). See specs/music-containers.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"veritmo/internal/platform/proc"
	"veritmo/internal/platform/reason"
)

// ServiceSpec says how the .NET service of a generator is found and configured.
type ServiceSpec struct {
	// Dir is the folder under bin/services that holds the published service; DLL its entry point there.
	Dir string
	DLL string
	// Prefix is the prefix of its environment variables (HEARTMULA gives HEARTMULA_CKPT and HEARTMULA_PORT).
	Prefix string
	// Device says the service also reads PREFIX_DEVICE; it then sees only the card it was given (as cuda:0).
	Device bool
	// Cards says the service takes its devices by number (Model:Device and Codec:Device, as HeartMuLa does): all the
	// cards stay visible, the model goes to the card chosen and the codec to the other card with most free memory
	// (or the same one when there is no other). HeartMuLa's codec needs about 13 GB, which does not fit with the
	// model on a 12 GB card.
	Cards bool
	// Espeak says the service needs the espeak-ng library that sits in bin/.
	Espeak bool
	// EnvFor gives further variables that depend on the start: the port it listens on and the card it was given (-1: the processor).
	EnvFor func(port, gpu int) []string
	// Env are further variables (NAME=value) the service is started with, for what is the same on every machine (TRIPOSR_HOST=127.0.0.1).
	Env []string
}

// ServiceHost is where the services are installed and where the program keeps what it knows of the ones it started.
type ServiceHost struct {
	// Dir is bin/services (absolute); StateDir is where the pid, port and log of each running service are kept.
	Dir      string
	StateDir string
	// BinDir is bin (absolute), for the espeak-ng library.
	BinDir string
	// Dotnet is the program that runs a service's DLL ("dotnet" when empty).
	Dotnet string
}

func (h ServiceHost) dotnet() string {
	if h.Dotnet != "" {
		return h.Dotnet
	}
	return "dotnet"
}

// DLLPath is the entry point of a service.
func (h ServiceHost) DLLPath(s ServiceSpec) string { return filepath.Join(h.Dir, s.Dir, s.DLL) }

// Installed reports whether the service is published.
func (h ServiceHost) Installed(s ServiceSpec) bool {
	fi, err := os.Stat(h.DLLPath(s))
	return err == nil && fi.Mode().IsRegular()
}

// DotnetFound reports whether the program that runs the services is installed.
func (h ServiceHost) DotnetFound() error {
	_, err := exec.LookPath(h.dotnet())
	return err
}

// apphost is the executable that dotnet publish writes next to the DLL of a service ("<name>", "<name>.exe" on Windows).
func (h ServiceHost) apphost(s ServiceSpec) string {
	p := strings.TrimSuffix(h.DLLPath(s), ".dll")
	if runtime.GOOS == "windows" {
		p += ".exe"
	}
	return p
}

// SelfContained reports whether the service was published self-contained (dotnet publish --self-contained: the .NET runtime is in its folder, its
// runtimeconfig lists "includedFrameworks" and it starts through its own executable, with no .NET installed in the system).
func (h ServiceHost) SelfContained(s ServiceSpec) bool {
	if fi, err := os.Stat(h.apphost(s)); err != nil || !fi.Mode().IsRegular() {
		return false
	}
	cfg, err := os.ReadFile(strings.TrimSuffix(h.DLLPath(s), ".dll") + ".runtimeconfig.json")
	return err == nil && strings.Contains(string(cfg), `"includedFrameworks"`)
}

// RuntimeFound reports whether what the service needs to start is there: nothing for a self-contained one, dotnet for the others.
func (h ServiceHost) RuntimeFound(s ServiceSpec) error {
	if h.SelfContained(s) {
		return nil
	}
	return h.DotnetFound()
}

// command is the program and the arguments that start a service: its own executable when it is self-contained, dotnet and the DLL otherwise.
func (h ServiceHost) command(s ServiceSpec) (string, []string) {
	if h.SelfContained(s) {
		return h.apphost(s), nil
	}
	return h.dotnet(), []string{h.DLLPath(s)}
}

// serviceState is the file the server writes when it starts a service (<state dir>/<name>.json): what it needs to find the service again
// after a restart of its own, on every system. StartTime is the start of the process as the system reports it: a pid that a reboot (or
// the passing of time) gave to another program has another start time, so the file is stale.
type serviceState struct {
	PID       int    `json:"pid"`
	Port      int    `json:"port"`
	GPU       int    `json:"gpu"`
	Since     string `json:"since"`
	StartTime string `json:"start_time,omitempty"`
	Exe       string `json:"exe,omitempty"`
	// Local is true for a service started held to this machine (onThisMachine).
	Local bool `json:"local,omitempty"`
}

// sameStart is how far apart the start time read now and the one recorded may be: macOS reports whole seconds and Linux counts in ticks.
const sameStart = 2 * time.Second

func (h ServiceHost) statePath(name string) string { return filepath.Join(h.StateDir, name+".json") }

// LogPath is the file the service writes its output to.
func (h ServiceHost) LogPath(name string) string { return filepath.Join(h.StateDir, name+".log") }

func (h ServiceHost) readState(name string) (serviceState, bool) {
	data, err := os.ReadFile(h.statePath(name))
	if err != nil {
		return serviceState{}, false
	}
	var st serviceState
	if json.Unmarshal(data, &st) != nil || st.PID <= 0 {
		return serviceState{}, false
	}
	if !h.isTheService(name, st) {
		_ = os.Remove(h.statePath(name))
		return serviceState{}, false
	}
	return st, true
}

// isTheService says whether the process of the state file is still the service this program started, with what each system gives: it is
// running, and it started when the file says (a reused pid starts at another time). Linux also keeps the marker in the environment of the
// process as a second confirmation, and it is the only proof for a file of an older version, which has no start time; on the other
// systems such a file is stale (the services never ran there before).
func (h ServiceHost) isTheService(name string, st serviceState) bool {
	if !proc.Alive(st.PID) {
		return false
	}
	verified := false
	if st.StartTime != "" {
		want, err := time.Parse(time.RFC3339Nano, st.StartTime)
		if err != nil {
			return false
		}
		got, err := proc.StartTime(st.PID)
		if err != nil {
			return false
		}
		if d := got.Sub(want); d > sameStart || d < -sameStart {
			return false
		}
		verified = true
	}
	environ, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", st.PID))
	if err != nil {
		return verified // no /proc (macOS, Windows): the start time is the proof
	}
	if strings.Contains("\x00"+string(environ), "\x00"+serviceMarker(name)+"\x00") {
		return true
	}
	// For a moment after the start the process has not replaced the environment it was forked with, so a young one is accepted.
	t, err := time.Parse(time.RFC3339, st.Since)
	return err == nil && time.Since(t) < 10*time.Second
}

// serviceMarker is an environment variable of the process, so it can be told from another program with the same pid.
func serviceMarker(name string) string { return "VERITMO_SERVICE=" + name }

// onThisMachine makes a service this program starts listen on 127.0.0.1 and nowhere else, whatever the environment it
// inherits says (openspec service-listening). <PREFIX>_HOST is what a service of today reads. The Kestrel endpoint wins
// over the address a program sets in its code, so it also holds a service built before the variable existed, which
// listens on every interface when only told its port.
func onThisMachine(env []string, prefix string, port int) []string {
	out := make([]string, 0, len(env)+2)
	for _, v := range env {
		name := strings.ToUpper(v)
		if strings.HasPrefix(name, "KESTREL__ENDPOINTS__") || strings.HasPrefix(name, "ASPNETCORE_KESTREL__ENDPOINTS__") || strings.HasPrefix(name, prefix+"_HOST=") {
			continue
		}
		out = append(out, v)
	}
	return append(out, prefix+"_HOST=127.0.0.1", "Kestrel__Endpoints__Http__Url=http://127.0.0.1:"+strconv.Itoa(port))
}

// start runs the service of an engine on a card and port, detached from this program (it survives a restart of the
// server), with the weights directory as its checkpoint.
func (h ServiceHost) start(ctx context.Context, l Local, gpu GPUInfo, port int) error {
	sp := l.Spec.Service
	if !h.Installed(sp) {
		return reason.Missing(l.Spec.Name, "service", "bash scripts/get-services.sh",
			fmt.Errorf("the %s service is not installed: run scripts/get-services.sh", l.Spec.Name))
	}
	if err := os.MkdirAll(h.StateDir, 0o755); err != nil {
		return err
	}
	logf, err := os.OpenFile(h.LogPath(l.Spec.Container), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer logf.Close()
	dll := h.DLLPath(sp)
	prog, args := h.command(sp)
	env := append(os.Environ(),
		serviceMarker(l.Spec.Container),
		"CUDA_DEVICE_ORDER=PCI_BUS_ID",
		sp.Prefix+"_CKPT="+l.Models,
		sp.Prefix+"_PORT="+strconv.Itoa(port),
		"DOTNET_gcServer=0",
	)
	env = append(env, sp.Env...)
	if sp.EnvFor != nil {
		env = append(env, sp.EnvFor(port, gpu.Index)...)
	}
	switch {
	case gpu.Index < 0: // the processor: no card is visible
		env = append(env, "CUDA_VISIBLE_DEVICES=")
	case sp.Cards:
		codec := gpu.Index
		if gpus, err := l.GPUs(ctx); err == nil {
			best := int64(-1)
			for _, g := range gpus {
				if g.Index != gpu.Index && g.FreeMB > best {
					codec, best = g.Index, g.FreeMB
				}
			}
		}
		env = append(env, "Model__Device=cuda:"+strconv.Itoa(gpu.Index), "Codec__Device=cuda:"+strconv.Itoa(codec))
	default:
		env = append(env, "CUDA_VISIBLE_DEVICES="+strconv.Itoa(gpu.Index))
		if sp.Device {
			env = append(env, sp.Prefix+"_DEVICE=cuda:0")
		}
	}
	if sp.Espeak && h.BinDir != "" {
		env = append(env,
			sp.Prefix+"_ESPEAK_LIB="+filepath.Join(h.BinDir, "libespeak-ng.so.1"),
			sp.Prefix+"_ESPEAK_DATA="+filepath.Join(h.BinDir, "espeak-ng-data"),
			"LD_LIBRARY_PATH="+h.BinDir+":"+os.Getenv("LD_LIBRARY_PATH"))
	}
	// the service outlives this program: it is found again by its pid and stopped with proc.StopPID. On Windows the server is in a job object that ends
	// what is in it when it ends, so the service asks to start outside it; a system that does not allow that starts it inside, and it ends with the server.
	start := func(apart bool) (*exec.Cmd, error) {
		cmd := exec.Command(prog, args...)
		cmd.Dir = filepath.Dir(dll)
		cmd.Stdout, cmd.Stderr = logf, logf
		cmd.Env = onThisMachine(env, sp.Prefix, port)
		if apart {
			proc.DetachApart(cmd)
		} else {
			proc.Detach(cmd)
		}
		return cmd, cmd.Start()
	}
	cmd, err := start(true)
	if err != nil {
		cmd, err = start(false)
	}
	if err != nil {
		return fmt.Errorf("starting the %s service: %w", l.Spec.Name, err)
	}
	st := serviceState{PID: cmd.Process.Pid, Port: port, GPU: gpu.Index, Since: time.Now().UTC().Format(time.RFC3339), Exe: prog, Local: true}
	if t, err := proc.StartTime(st.PID); err == nil {
		st.StartTime = t.UTC().Format(time.RFC3339Nano)
	}
	data, _ := json.Marshal(st)
	if err := os.WriteFile(h.statePath(l.Spec.Container), data, 0o644); err != nil {
		_ = proc.KillPID(st.PID)
		return err
	}
	go func() { _ = cmd.Wait() }() // reaps it if it ends while this program lives
	return nil
}

// Left is a service that a version without onThisMachine may have left running and that StopOpen did not stop.
type Left struct {
	Name string
	PID  int
	Port int
	// Why says what kept it from being stopped.
	Why string
}

// StopOpen stops the services that a version without onThisMachine started and that still run, and returns their names. A service outlives the
// server, so updating alone would leave such a one listening on every interface. It is called when the server starts; the next use starts the
// service again, held to this machine.
//
// It only goes by the state files this program wrote, never by a port: a service the person started by hand, or another program on the same port,
// is not looked at. A process a file names that cannot be told for certain to be the one this program started is left alone and returned in left.
func (h ServiceHost) StopOpen(ctx context.Context) (stopped []string, left []Left) {
	files, err := os.ReadDir(h.StateDir)
	if err != nil {
		return nil, nil
	}
	for _, f := range files {
		name, isState := strings.CutSuffix(f.Name(), ".json")
		if !isState {
			continue
		}
		st, ok := h.readState(name)
		switch {
		case !ok || st.Local:
		case !certainlyTheService(name, st):
			left = append(left, Left{Name: name, PID: st.PID, Port: st.Port, Why: "it cannot be told for certain that this program started that process"})
		case h.stop(ctx, name) != nil:
			left = append(left, Left{Name: name, PID: st.PID, Port: st.Port, Why: "it did not stop"})
		default:
			stopped = append(stopped, name)
		}
	}
	return stopped, left
}

// certainlyTheService is the proof StopOpen asks for, stricter than isTheService, of a process that isTheService accepted: its environment carries
// the marker. Where there is no /proc to read it from (macOS, Windows), the recorded start time, which isTheService compared, is the proof.
func certainlyTheService(name string, st serviceState) bool {
	environ, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", st.PID))
	if err != nil {
		return errors.Is(err, fs.ErrNotExist) && st.StartTime != ""
	}
	return strings.Contains("\x00"+string(environ), "\x00"+serviceMarker(name)+"\x00")
}

// stop ends the service (its whole process group, which includes DiffRhythm2's song workers) and forgets it. It is
// not an error that there is none.
func (h ServiceHost) stop(ctx context.Context, name string) error {
	st, ok := h.readState(name)
	if !ok {
		_ = os.Remove(h.statePath(name))
		return nil
	}
	// a polite request to the whole group first (DiffRhythm2's song workers are in it), the kill after 20 s
	if err := proc.StopPID(st.PID, 20*time.Second); err != nil {
		return errors.New("the service did not stop")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	_ = os.Remove(h.statePath(name))
	return nil
}

// memoryMB is the resident memory of the service's process.
func memoryMB(pid int) int64 {
	n, err := proc.RSS(pid)
	if err != nil {
		return 0
	}
	return int64(n >> 20)
}
