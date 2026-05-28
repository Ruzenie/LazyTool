package main

import "testing"

func TestChooseDeviceNamePrefersComputerName(t *testing.T) {
	got := chooseDeviceName(" ruzenie的MacBook Pro \n", "LocalHost", "Mac.lan")
	if got != "ruzenie的MacBook Pro" {
		t.Fatalf("chooseDeviceName() = %q", got)
	}
}

func TestChooseDeviceNameFallsBackToLocalHostName(t *testing.T) {
	got := chooseDeviceName("", "ruzeniedeMacBook-Pro", "Mac.lan")
	if got != "ruzeniedeMacBook-Pro" {
		t.Fatalf("chooseDeviceName() = %q", got)
	}
}

func TestChooseDeviceNameFallsBackToHostname(t *testing.T) {
	got := chooseDeviceName("", "", "Mac.lan")
	if got != "Mac.lan" {
		t.Fatalf("chooseDeviceName() = %q", got)
	}
}
