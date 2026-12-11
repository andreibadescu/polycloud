package cloud

import (
	"context"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli/clitest"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// The Azure calls of the fixture tables.
var (
	azTail      = []string{"--output", "json", "--only-show-errors"}
	azRoot      = "fixture-root/pc-az0-account-fx01/20261201-20261231/"
	azAccount   = azArgv("account", "show")
	azStorage   = azArgv("storage", "account", "list")
	azExports   = azArgv("rest", "--method", "get", "--url", "https://management.azure.com/subscriptions/0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0/providers/Microsoft.CostManagement/exports?api-version=2025-03-01")
	azBlobList  = azArgv("storage", "blob", "list", "--account-name", "pcaz0fixtureexports", "--container-name", "fixture-exports", "--prefix", "fixture-root/", "--auth-mode", "login", "--num-results", "*")
	azManifest1 = azRoot + "202612160600/0f1x7ure-run-0001/manifest.json"
	azManifest2 = azRoot + "202612170600/0f1x7ure-run-0002/manifest.json"
	azData1     = azRoot + "202612160600/0f1x7ure-run-0001/part_0_0001.csv.gz"
	azData2     = azRoot + "202612170600/0f1x7ure-run-0002/part_0_0001.csv.gz"
)

func azArgv(args ...string) []string {
	return append(append([]string{"az"}, args...), azTail...)
}

func azDownloadCall(blob string) []string {
	return []string{"az", "storage", "blob", "download", "--account-name", "pcaz0fixtureexports", "--container-name",
		"fixture-exports", "--name", blob, "--file", clitest.Tmp, "--auth-mode", "login", "--no-progress", "--output", "none",
		"--only-show-errors"}
}

func readAzure(t *testing.T, env Env) (Data, *cost.Aggregate, error) {
	t.Helper()
	agg := aggregate(t, cost.Azure, env.Now)
	d, err := ReadAzure(context.Background(), env, azureAccount(t), started, agg.Add)
	return d, agg, err
}

func TestReadAzure(t *testing.T) {
	f, env := lab(t)
	d, agg, err := readAzure(t, env)
	if err != nil {
		t.Fatal(err)
	}
	if !d.HasData || d.Source != SourceAzure || cost.FormatTime(d.DataAsOf) != "2026-12-17T06:00:00Z" {
		t.Errorf("data %+v", d)
	}
	if got := figures(agg); got != wantAzure {
		t.Errorf("figures\n%s\nwant\n%s", got, wantAzure)
	}
	// Four manifests are read; only the newest of this export's December runs has its data downloaded.
	if n := f.Count("az storage blob download"); n != 5 {
		t.Errorf("%d downloads, want 4 manifests and 1 data file", n)
	}
	if f.Count(strings.Join(azDownloadCall(azData1), " ")) != 0 || f.Count(strings.Join(azDownloadCall(azData2), " ")) != 1 {
		t.Error("the older run's data was read, or the newer's wasn't")
	}
}

func TestAzureNewestManifestWins(t *testing.T) {
	f, env := lab(t)
	edit(t, f, setter("2026-12-17T07:00:00+01:00", "2", "properties", "lastModified"), azBlobList)
	edit(t, f, setter("2026-12-16T06:00:00Z", "4", "properties", "lastModified"), azBlobList)
	a, _ := f.Answer(azDownloadCall(azData2)[0], azDownloadCall(azData2)[1:]...)
	f.On(a, azDownloadCall(azData1)[0], azDownloadCall(azData1)[1:]...)
	d, agg, err := readAzure(t, env)
	if err != nil {
		t.Fatal(err)
	}
	if cost.FormatTime(d.DataAsOf) != "2026-12-17T06:00:00Z" || f.Count(strings.Join(azDownloadCall(azData1), " ")) != 1 {
		t.Errorf("the run made newest wasn't read: %+v", d)
	}
	if got := figures(agg); got != wantAzure {
		t.Errorf("figures %s", got)
	}
}

func TestAzureIdentity(t *testing.T) {
	for name, c := range map[string]struct{ field, value, want string }{
		"another subscription": {"id", "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d", "field id: not the subscription"},
		"another tenant":       {"tenantId", "5d4c3b2a-1f0e-4d9c-8b7a-6f5e4d3c2b1a", "field tenantId: not the tenant"},
	} {
		t.Run(name, func(t *testing.T) {
			f, env := lab(t)
			edit(t, f, setter(c.value, c.field), azAccount)
			_, _, err := readAzure(t, env)
			wantErr(t, err, "az account show answer, "+c.want)
			if n := len(f.Calls()); n != 1 {
				t.Errorf("%d calls after a wrong identity, want 1", n)
			}
		})
	}
	t.Run("GUIDs compared in lowercase", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("0F1E2D3C-4B5A-6978-8796-A5B4C3D2E1F0", "id"), azAccount)
		if _, _, err := readAzure(t, env); err != nil {
			t.Error(err)
		}
	})
}

func TestAzureStorageAccountByTag(t *testing.T) {
	t.Run("none", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("az0-bootstrap", "2", "tags", "stack"), azStorage)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "az storage account list: 0 storage accounts carry the lab's account tags, want 1")
	})
	t.Run("two", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("az0-account", "0", "tags", "stack"), azStorage)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "az storage account list: 2 storage accounts carry the lab's account tags, want 1")
	})
}

func TestAzureRefusedConfigurations(t *testing.T) {
	const p = "value.1.properties."
	const pd = "properties.deliveryInfo.destination."
	cases := []struct {
		name  string
		value any
		path  string
		want  string
	}{
		{"monthly", "Monthly", p + "definition.dataSet.granularity", "field properties.definition.dataSet.granularity: not Daily"},
		{"another type", "ActualCost", p + "definition.type", "field properties.definition.type: not FocusCost"},
		{"Parquet", "Parquet", p + "format", "field properties.format: not Csv"},
		{"snappy", "snappy", p + "compressionMode", "field properties.compressionMode: not gzip or none"},
		{"another storage account", "/subscriptions/0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0/resourceGroups/pc-az0-fixture-rg/providers/Microsoft.Storage/storageAccounts/otherfixturestore",
			p + "deliveryInfo.destination.resourceId", "field " + pd + "resourceId: not the lab's storage account"},
		{"a bad container", "Fixture_Exports", p + "deliveryInfo.destination.container", "field " + pd + "container: not a valid container name"},
		{"an empty root folder", "", p + "deliveryInfo.destination.rootFolderPath",
			"field " + pd + "rootFolderPath: empty or not a valid folder path"},
		{"no root folder", nil, p + "deliveryInfo.destination.rootFolderPath", "field " + pd + "rootFolderPath: empty or not a valid folder path"},
		{"a root folder with ..", "fixture-root/..", p + "deliveryInfo.destination.rootFolderPath",
			"field " + pd + "rootFolderPath: empty or not a valid folder path"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, env := lab(t)
			edit(t, f, setter(c.value, strings.Split(c.path, ".")...), azExports)
			_, _, err := readAzure(t, env)
			wantErr(t, err, "az rest exports answer, "+c.want)
			if f.Count("az storage blob") != 0 {
				t.Error("a blob call after a refused configuration")
			}
		})
	}
	t.Run("no export named for the stack", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("pc-az0-account", "value", "1", "name"), azExports)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "az rest exports answer: 0 exports named for the az0-account stack, want 1")
	})
	t.Run("two", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("pc-az0-account-fx02", "value", "0", "name"), azExports)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "az rest exports answer: 2 exports named for the az0-account stack, want 1")
	})
	t.Run("GZIP in capitals", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("GZIP", "value", "1", "properties", "compressionMode"), azExports)
		if _, _, err := readAzure(t, env); err != nil {
			t.Error(err)
		}
	})
	t.Run("no compression reads .csv files", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("None", "value", "1", "properties", "compressionMode"), azExports)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "azure manifest, 2026-12, blobs entry 1 of 1: not a .csv file under the export's root folder")
	})
}

func TestAzureManifests(t *testing.T) {
	m2 := azDownloadCall(azManifest2)
	manifest := func(t *testing.T, f *clitest.Fake, blobs string) {
		t.Helper()
		a, _ := f.Answer(m2[0], m2[1:]...)
		a.File = writeFixture(t, "manifest.json", `{"exportConfig": {"exportName": "pc-az0-account-fx01", "type": "FocusCost"},
"runInfo": {"startDate": "2026-12-01T00:00:00"}, "blobs": [`+blobs+`]}`)
		f.On(a, m2[0], m2[1:]...)
	}
	for name, blob := range map[string]string{
		"outside the root":  "other-root/pc-az0-account-fx01/part_0_0001.csv.gz",
		"with ..":           "fixture-root/../other-root/part_0_0001.csv.gz",
		"not gzip CSV":      azRoot + "202612170600/0f1x7ure-run-0002/part_0_0001.snappy.parquet",
		"the root's prefix": "fixture-rootx/part_0_0001.csv.gz",
	} {
		t.Run("a data blob "+name, func(t *testing.T) {
			f, env := lab(t)
			manifest(t, f, `{"blobName": "`+azData2+`"}, {"blobName": "`+blob+`"}`)
			_, _, err := readAzure(t, env)
			wantErr(t, err, "azure manifest, 2026-12, blobs entry 2 of 2: not a .csv.gz file under the export's root folder")
			if f.Count(strings.Join(azDownloadCall(azData2), " ")) != 0 {
				t.Error("a data blob was downloaded before every entry was checked")
			}
		})
	}
	t.Run("a manifest outside the root", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("other-root/x/manifest.json", "0", "name"), azBlobList)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "azure manifest 1 of 4: outside the export's root folder")
	})
	t.Run("a bad startDate", func(t *testing.T) {
		f, env := lab(t)
		a, _ := f.Answer(m2[0], m2[1:]...)
		a.File = writeFixture(t, "manifest.json", `{"exportConfig": {"exportName": "pc-az0-account-fx01", "type": "FocusCost"},
"runInfo": {"startDate": "December 2026"}, "blobs": []}`)
		f.On(a, m2[0], m2[1:]...)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "azure manifest 3 of 4, field runInfo.startDate: not a date and time")
	})
	t.Run("a bad lastModified", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, setter("yesterday", "4", "properties", "lastModified"), azBlobList)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "az storage blob list answer for the azure manifest 3 of 4, field properties.lastModified: not a timestamp")
	})
	t.Run("no manifest", func(t *testing.T) {
		f, env := lab(t)
		edit(t, f, func(any) any { return []any{} }, azBlobList)
		d, _, err := readAzure(t, env)
		if err != nil || d.HasData {
			t.Errorf("%+v %v", d, err)
		}
	})
	t.Run("the blob data role missing", func(t *testing.T) {
		f, env := lab(t)
		fail(f, "ERROR: \nYou do not have the required permissions needed to perform this operation.\nErrorCode:AuthorizationPermissionMismatch\nRequestId:0f1x7ure\n", azBlobList)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "az storage blob list failed, code AuthorizationPermissionMismatch")
	})
	t.Run("a data file with a bad timestamp", func(t *testing.T) {
		f, env := lab(t)
		d := azDownloadCall(azData2)
		a, _ := f.Answer(d[0], d[1:]...)
		a.File = writeFixture(t, "focus.csv", "\ufeffBilledCost,BillingCurrency,ChargeCategory,ChargePeriodStart,ChargePeriodEnd,Tags\n"+
			"0.80,USD,Usage,pcaz0fixtureexports,2026-12-16T00:00:00Z,\n")
		f.On(a, d[0], d[1:]...)
		_, _, err := readAzure(t, env)
		wantErr(t, err, "azure data file 1 of 1, 2026-12, row 2, column ChargePeriodStart: not a timestamp")
	})
}
