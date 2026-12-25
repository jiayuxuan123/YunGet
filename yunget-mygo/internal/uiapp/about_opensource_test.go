package uiapp

import (
	"strings"
	"testing"
)

func TestEmbeddedLicensesAndCatalogComplete(t *testing.T) {
	for _, doc := range projectLegalDocs {
		txt := loadEmbeddedLicenseText(doc.AssetPath)
		if strings.HasPrefix(txt, "未能读取") || len(strings.TrimSpace(txt)) < 100 {
			t.Fatalf("project legal doc %s (%s) missing or too short: len=%d", doc.ID, doc.AssetPath, len(txt))
		}
	}
	libs := loadThirdPartyCatalog()
	if len(libs) < 20 {
		t.Fatalf("expected at least 20 third-party catalog entries, got %d", len(libs))
	}
	for _, lib := range libs {
		if lib.ID == "" || lib.Name == "" || lib.SPDX == "" || lib.LicenseFile == "" {
			t.Fatalf("incomplete catalog entry: %+v", lib)
		}
		txt := loadEmbeddedLicenseText(lib.LicenseFile)
		if strings.HasPrefix(txt, "未能读取") || len(strings.TrimSpace(txt)) < 80 {
			t.Fatalf("license file missing for %s (%s): len=%d", lib.ID, lib.LicenseFile, len(txt))
		}
	}
}
