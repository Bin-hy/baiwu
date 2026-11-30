package config

import "testing"

func TestLoadClientUpdateAssetsDefaults(t *testing.T) {
	assets, err := loadClientUpdateAssets("")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"macos", "windows-x64", "windows-arm64", "linux-x64", "linux-arm64"} {
		if assets[key] == "" {
			t.Fatalf("missing default asset %q", key)
		}
	}
}

func TestLoadClientUpdateAssetsOverrides(t *testing.T) {
	assets, err := loadClientUpdateAssets(`{"macos":"custom.pkg","windows-x64":" ","linux-arm64":"custom.deb"}`)
	if err != nil {
		t.Fatal(err)
	}
	if assets["macos"] != "custom.pkg" {
		t.Fatalf("macos=%q", assets["macos"])
	}
	if assets["linux-arm64"] != "custom.deb" {
		t.Fatalf("linux-arm64=%q", assets["linux-arm64"])
	}
	if assets["windows-x64"] == "" || assets["windows-x64"] == " " {
		t.Fatalf("blank override should keep default: %q", assets["windows-x64"])
	}
}

func TestLoadClientUpdateAssetsRejectsInvalidJSON(t *testing.T) {
	if _, err := loadClientUpdateAssets(`{"macos":`); err == nil {
		t.Fatal("expected error")
	}
}
