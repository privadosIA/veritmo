package machine

import "testing"

func TestMeminfoBytes(t *testing.T) {
	total, avail, ok := meminfoBytes([]byte("MemTotal:       32768000 kB\nMemFree:  100 kB\nMemAvailable:   10240000 kB\n"))
	if !ok || total != 32768000*1024 || avail != 10240000*1024 {
		t.Errorf("meminfoBytes = %d, %d, %v", total, avail, ok)
	}
	if _, _, ok := meminfoBytes([]byte("MemTotal: 1 kB\n")); ok {
		t.Error("without MemAvailable there is no answer")
	}
}

func TestVMStatAvailable(t *testing.T) {
	out := `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                               1000.
Pages active:                           500000.
Pages inactive:                           2000.
Pages speculative:                         300.
Pages purgeable:                            50.
`
	got, ok := vmStatAvailable([]byte(out))
	if !ok || got != (1000+2000+300)*16384 {
		t.Errorf("vmStatAvailable = %d, %v", got, ok)
	}
	if _, ok := vmStatAvailable([]byte("Pages free: 1.\n")); ok {
		t.Error("without the page size there is no answer")
	}
	if _, ok := vmStatAvailable([]byte("Mach Virtual Memory Statistics: (page size of 4096 bytes)\nPages free: 1.\n")); ok {
		t.Error("without inactive and speculative pages the figure would be wrong")
	}
}

// the real thing on the system the test runs on
func TestMemoryAndCPUOfThisMachine(t *testing.T) {
	total, avail, err := Memory()
	if err != nil {
		t.Fatalf("Memory: %v", err)
	}
	if total < 256<<20 || avail == 0 || avail > total {
		t.Errorf("total %d, available %d", total, avail)
	}
	if _, cores := CPU(); cores < 1 {
		t.Errorf("cores = %d", cores)
	}
}

func TestNvidiaSMIReadsTheDriverAndTheOldForm(t *testing.T) {
	gpus := nvidiaSMI([]byte("NVIDIA GeForce RTX 4070 Laptop GPU, 8188, 570.133.07\nNVIDIA RTX A2000, 12GB edition, 6144, 551.61\n"))
	if len(gpus) != 2 || gpus[0].Driver != "570.133.07" || *gpus[0].VRAMMB != 8188 || gpus[0].Name != "NVIDIA GeForce RTX 4070 Laptop GPU" {
		t.Fatalf("with the driver: %+v", gpus)
	}
	if gpus[1].Name != "NVIDIA RTX A2000, 12GB edition" || *gpus[1].VRAMMB != 6144 || gpus[1].Driver != "551.61" {
		t.Errorf("a name with a comma: %+v", gpus[1])
	}
	old := nvidiaSMI([]byte("NVIDIA GeForce RTX 4070 Laptop GPU, 8188\n"))
	if len(old) != 1 || old[0].Driver != "" || *old[0].VRAMMB != 8188 {
		t.Errorf("the form without a driver: %+v", old)
	}
}

func TestFreeDiskOfAFolderThatDoesNotExistYet(t *testing.T) {
	dir := t.TempDir()
	free, total, err := FreeDisk(dir + "/veritmo/new/install")
	if err != nil || total == 0 || free == 0 || free > total {
		t.Errorf("FreeDisk of a new folder under an existing one = %d of %d, %v", free, total, err)
	}
	if _, _, err := FreeDisk(dir); err != nil {
		t.Errorf("an existing folder: %v", err)
	}
}

func TestNvidiaSMIReadsTheComputeCapabilityOfEachCard(t *testing.T) {
	gpus := nvidiaSMICap([]byte("NVIDIA GeForce RTX 4070, 12282, 576.02, 8.9\nNVIDIA GeForce RTX 5060, 8151, 576.02, 12.0\nNVIDIA RTX A2000, 12GB edition, 6144, 551.61, 8.6\n"))
	if len(gpus) != 3 {
		t.Fatalf("%+v", gpus)
	}
	for i, want := range []string{"8.9", "12.0", "8.6"} {
		if gpus[i].ComputeCap != want {
			t.Errorf("card %d capability = %q, want %q", i, gpus[i].ComputeCap, want)
		}
	}
	// the driver "576.02" looks like a capability and is not taken for one: it is the column before the last
	if gpus[0].Driver != "576.02" || *gpus[0].VRAMMB != 12282 || gpus[2].Name != "NVIDIA RTX A2000, 12GB edition" {
		t.Errorf("driver, memory or name: %+v %+v", gpus[0], gpus[2])
	}
	// a driver with no value for the field says so in brackets: the card is read, with no capability
	na := nvidiaSMICap([]byte("NVIDIA GeForce GTX 1060, 6144, 470.1, [N/A]\n"))
	if len(na) != 1 || na[0].ComputeCap != "" || na[0].Driver != "470.1" || *na[0].VRAMMB != 6144 {
		t.Errorf("[N/A]: %+v", na)
	}
}
