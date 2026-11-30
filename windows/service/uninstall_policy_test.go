package main

import "testing"

func TestUninstallKeepsDataByDefault(t *testing.T) {
	if !uninstallKeepsData([]string{"--uninstall"}) {
		t.Fatal("legacy uninstall must preserve data")
	}
	if !uninstallKeepsData([]string{"--uninstall", "--keep-data"}) {
		t.Fatal("explicit keep-data must preserve data")
	}
	if uninstallKeepsData([]string{"--uninstall", "--purge-data"}) {
		t.Fatal("purge-data must remove data")
	}
	if !uninstallKeepsData(nil) {
		t.Fatal("empty args must preserve data")
	}
}

func TestShouldRemoveProgramData(t *testing.T) {
	if shouldRemoveProgramData(true) {
		t.Fatal("keep-data must preserve program data")
	}
	if !shouldRemoveProgramData(false) {
		t.Fatal("full uninstall must remove program data")
	}
}
