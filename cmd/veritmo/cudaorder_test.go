package main

import (
	"os"
	"testing"
)

func TestTheCardsAreNumberedByPCIBusUnlessThePersonChose(t *testing.T) {
	t.Setenv("CUDA_DEVICE_ORDER", "")
	pinCUDADeviceOrder()
	if got := os.Getenv("CUDA_DEVICE_ORDER"); got != "PCI_BUS_ID" {
		t.Errorf("CUDA_DEVICE_ORDER = %q, want PCI_BUS_ID (nvidia-smi's numbering)", got)
	}
	t.Setenv("CUDA_DEVICE_ORDER", "FASTEST_FIRST")
	pinCUDADeviceOrder()
	if got := os.Getenv("CUDA_DEVICE_ORDER"); got != "FASTEST_FIRST" {
		t.Errorf("a value the person set was changed to %q", got)
	}
}
