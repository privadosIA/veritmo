package setup

// folders.go: what the setup page says about where it runs when the folders are not the install's (spec container-web-setup): which container it is,
// why no card arrived, and where the models and the results go.

import (
	"os"
	"strings"

	"veritmo/internal/capability"
	"veritmo/internal/platform/media"
)

// FolderStatus is a folder the models or the results go to.
type FolderStatus struct {
	// Role is "models" or "results".
	Role    string `json:"role"`
	Dir     string `json:"dir"`
	Network bool   `json:"network,omitempty"`
	// Problem is why nothing can be written there now; empty when it can.
	Problem    string `json:"problem,omitempty"`
	FreeBytes  uint64 `json:"free_bytes,omitempty"`
	TotalBytes uint64 `json:"total_bytes,omitempty"`
	// Models are the models of the catalog that are whole there already: they are not downloaded.
	Models []string `json:"models,omitempty"`
}

// ContainerKind is "lxc", "docker" or another container manager's name, or "" outside one.
func ContainerKind() string {
	if b, err := os.ReadFile("/run/systemd/container"); err == nil {
		return strings.TrimSpace(string(b))
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return "docker"
	}
	return os.Getenv("container")
}

// pathExists also says yes to a device (fileExists asks for a regular file).
func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// presentIn says whether every file of a model of dest (a folder of the install: "models" or under it) is in the folder of models, with the size the catalog
// gives when it gives one (see presenceIn): being there and not empty is not enough for a file that is cut.
func presentIn(modelsDir, dest string, files []ModelFile) bool {
	return presenceIn(modelsDir, dest, files) == PresencePresent
}

func folderStatus(role, dir string, freeDisk func(string) (uint64, uint64, error), catalog []Model) FolderStatus {
	f := FolderStatus{Role: role, Dir: dir}
	if err := media.Available(dir); err != nil {
		f.Problem = err.Error()
		return f // nothing else is asked of a folder that does not answer
	}
	f.Network = media.IsNetwork(dir)
	f.FreeBytes, f.TotalBytes, _ = freeDisk(dir)
	if role == "models" {
		for _, m := range catalog {
			if presentIn(dir, modelDest(m), m.Files) {
				f.Models = append(f.Models, m.ID)
			}
		}
	}
	return f
}

// folders are the folders of the install that are not inside it: the models (the link of the install, or the one the server was given) and the results.
func (s *Server) folders(installDir string) []FolderStatus {
	var out []FolderStatus
	models := LinkedModels(installDir)
	if models == "" {
		models = s.d.ModelsFolder
	}
	if models != "" {
		out = append(out, folderStatus("models", models, s.d.FreeDisk, s.d.Catalog))
	}
	if s.d.ResultsFolder != "" {
		out = append(out, folderStatus("results", s.d.ResultsFolder, s.d.FreeDisk, s.d.Catalog))
	}
	return out
}

// noCardReason is the most likely reason why no card reached a container, and what to do on the host; "" outside a container. exists says whether a
// device file is there.
func noCardReason(container string, exists func(string) bool) capability.Text {
	switch {
	case container == "":
		return capability.Text{}
	case exists("/dev/nvidia0"):
		return capability.Text{
			ES: "La tarjeta NVIDIA ha llegado al contenedor, pero no contesta: las bibliotecas del driver del contenedor y el driver de Proxmox son de versiones distintas. En Proxmox: veritmo-lxc.sh --update-gpu con el número de este contenedor.",
			EN: "The NVIDIA card reached the container but does not answer: the driver libraries of the container and the driver of Proxmox are of different versions. On Proxmox: veritmo-lxc.sh --update-gpu with the number of this container."}
	case container == "docker":
		return capability.Text{
			ES: "El contenedor se arrancó sin la tarjeta. NVIDIA: el host necesita su driver y el NVIDIA Container Toolkit, y el contenedor el perfil NVIDIA (--gpus all). Intel o AMD: pásale /dev/dri.",
			EN: "The container was started without the card. NVIDIA: the host needs its driver and the NVIDIA Container Toolkit, and the container the NVIDIA profile (--gpus all). Intel or AMD: give it /dev/dri."}
	case exists("/dev/dri/renderD128"):
		return capability.Text{
			ES: "Hay un dispositivo de vídeo (/dev/dri) pero Vulkan no encuentra ninguna tarjeta. En Proxmox: veritmo-lxc.sh --update-gpu con el número de este contenedor; si la tarjeta está dada a una máquina virtual, hay que recuperarla y reiniciar Proxmox.",
			EN: "There is a video device (/dev/dri) but Vulkan finds no card. On Proxmox: veritmo-lxc.sh --update-gpu with the number of this container; a card given to a virtual machine has to be taken back and Proxmox restarted."}
	}
	return capability.Text{
		ES: "Ninguna tarjeta llegó al contenedor. En Proxmox, pásasela con veritmo-lxc.sh --update-gpu y el número de este contenedor. Una tarjeta dada a una máquina virtual no la puede usar un contenedor hasta que se recupera y se reinicia Proxmox.",
		EN: "No card reached the container. On Proxmox, pass one with veritmo-lxc.sh --update-gpu and the number of this container. A card given to a virtual machine cannot be used by a container until it is taken back and Proxmox is restarted."}
}
