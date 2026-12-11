package cloud

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// Azure (plan 3.11).

// SourceAzure is the Azure source: the FocusCost export.
const SourceAzure = "focus"

// azureAPIVersion is the Cost Management Exports API version read (plan section 4).
const azureAPIVersion = "2025-03-01"

var (
	azureExportNameRe = regexp.MustCompile(`^pc-az0-account-[a-z0-9]+$`)
	containerRe       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
	// startDateRe is a manifest's runInfo.startDate: a date and time, with or without fractions and an offset. Only
	// its month is read.
	startDateRe = regexp.MustCompile(`^([0-9]{4}-[0-9]{2})-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?(Z|[+-][0-9]{2}:[0-9]{2})?$`)
)

// azureStorageTags is the storage account's marking (plan 3.11 step 2).
var azureStorageTags = map[string]string{"project": "polycloud", "stack": "az0-account", "session": "persistent"}

// azCall runs one az call: the subcommand words, then args, then --output json --only-show-errors.
func azCall(ctx context.Context, env Env, sub []string, args ...string) ([]byte, error) {
	argv := append(append(append([]string(nil), sub...), args...), "--output", "json", "--only-show-errors")
	return cli.Call(ctx, env.Runner, "az "+strings.Join(sub, " "), "az", argv...)
}

// CheckAzureIdentity is plan 3.11 step 1: the signed-in subscription and tenant must be the pinned ones.
func CheckAzureIdentity(ctx context.Context, env Env, acct contracts.AzureAccount) error {
	out, err := azCall(ctx, env, []string{"account", "show"})
	if err != nil {
		return err
	}
	var a struct {
		ID       string `json:"id"`
		TenantID string `json:"tenantId"`
	}
	const what = "az account show answer"
	if err := decode(out, &a, what); err != nil {
		return err
	}
	if strings.ToLower(a.ID) != acct.SubscriptionID {
		return failf("%s, field id: not the subscription of %s", what, contracts.AzureAccountFile)
	}
	if strings.ToLower(a.TenantID) != acct.TenantID {
		return failf("%s, field tenantId: not the tenant of %s", what, contracts.AzureAccountFile)
	}
	return nil
}

// azureExport is what steps 2 and 3 find: the storage account and the export's destination.
type azureExport struct {
	account, name, container, root string
	gzip                           bool
}

// azureManifest is one manifest that counts: its month, last modification and data blobs.
type azureManifest struct {
	month        string
	lastModified time.Time
	blobs        []json.RawMessage
}

// ReadAzure reads the Azure FocusCost export (plan 3.11) and emits its rows in the read range, from readStart to
// the run's time.
func ReadAzure(ctx context.Context, env Env, acct contracts.AzureAccount, readStart time.Time, emit func(*cost.Row) error) (Data, error) {
	if err := CheckAzureIdentity(ctx, env, acct); err != nil {
		return Data{}, err
	}
	exp, err := findAzureExport(ctx, env, acct)
	if err != nil {
		return Data{}, err
	}
	winners, err := azureManifests(ctx, env, exp, readStart)
	if err != nil {
		return Data{}, err
	}
	d := Data{Source: SourceAzure}
	for _, m := range winners {
		if !d.HasData || m.lastModified.After(d.DataAsOf) {
			d.DataAsOf = m.lastModified
		}
		d.HasData = true
		names, err := azureDataBlobs(exp, m)
		if err != nil {
			return Data{}, err
		}
		for i, name := range names {
			what := fmt.Sprintf("azure data file %d of %d, %s", i+1, len(names), m.month)
			path := filepath.Join(env.TmpDir, fmt.Sprintf("azure-data-%s-%d.csv", m.month, i+1))
			if err := azDownload(ctx, env, exp, name, path); err != nil {
				return Data{}, err
			}
			err := readCSV(path, exp.gzip, cost.Azure, what, readStart, env.Now, emit)
			os.Remove(path)
			if err != nil {
				return Data{}, err
			}
		}
	}
	return d, nil
}

// findAzureExport is plan 3.11 steps 2 and 3: the storage account found by its marking, and the one export named
// pc-az0-account-<qualifier>, with azure-account's settings and that storage account as its destination.
func findAzureExport(ctx context.Context, env Env, acct contracts.AzureAccount) (azureExport, error) {
	out, err := azCall(ctx, env, []string{"storage", "account", "list"})
	if err != nil {
		return azureExport{}, err
	}
	var accounts []struct {
		ID   string            `json:"id"`
		Name string            `json:"name"`
		Tags map[string]string `json:"tags"`
	}
	if err := decode(out, &accounts, "az storage account list answer"); err != nil {
		return azureExport{}, err
	}
	var x azureExport
	var storageID string
	n := 0
	for _, a := range accounts {
		if tagged(a.Tags, azureStorageTags) {
			n++
			storageID, x.account = a.ID, a.Name
		}
	}
	if n != 1 {
		return azureExport{}, failf("az storage account list: %d storage accounts carry the lab's account tags, want 1", n)
	}

	url := "https://management.azure.com/subscriptions/" + acct.SubscriptionID +
		"/providers/Microsoft.CostManagement/exports?api-version=" + azureAPIVersion
	out, err = azCall(ctx, env, []string{"rest"}, "--method", "get", "--url", url)
	if err != nil {
		return azureExport{}, err
	}
	type export struct {
		Name       string `json:"name"`
		Properties struct {
			Definition struct {
				Type    string `json:"type"`
				DataSet struct {
					Granularity string `json:"granularity"`
				} `json:"dataSet"`
			} `json:"definition"`
			Format          string `json:"format"`
			CompressionMode string `json:"compressionMode"`
			DeliveryInfo    struct {
				Destination struct {
					ResourceID     string `json:"resourceId"`
					Container      string `json:"container"`
					RootFolderPath string `json:"rootFolderPath"`
				} `json:"destination"`
			} `json:"deliveryInfo"`
		} `json:"properties"`
	}
	var list struct {
		Value []export `json:"value"`
	}
	const what = "az rest exports answer"
	if err := decode(out, &list, what); err != nil {
		return azureExport{}, err
	}
	var found []export
	for _, e := range list.Value {
		if azureExportNameRe.MatchString(e.Name) {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		return azureExport{}, failf("%s: %d exports named for the az0-account stack, want 1", what, len(found))
	}
	e := found[0]
	p := e.Properties
	dest := p.DeliveryInfo.Destination
	const pd = "properties.deliveryInfo.destination."
	switch {
	case p.Definition.Type != "FocusCost":
		return azureExport{}, failf("%s, field properties.definition.type: not FocusCost", what)
	case p.Definition.DataSet.Granularity != "Daily":
		return azureExport{}, failf("%s, field properties.definition.dataSet.granularity: not Daily", what)
	case p.Format != "Csv":
		return azureExport{}, failf("%s, field properties.format: not Csv", what)
	case !strings.EqualFold(p.CompressionMode, "gzip") && !strings.EqualFold(p.CompressionMode, "none"):
		return azureExport{}, failf("%s, field properties.compressionMode: not gzip or none", what)
	case !strings.EqualFold(dest.ResourceID, storageID):
		return azureExport{}, failf("%s, field %sresourceId: not the lab's storage account", what, pd)
	case !containerRe.MatchString(dest.Container):
		return azureExport{}, failf("%s, field %scontainer: not a valid container name", what, pd)
	case !validPath(dest.RootFolderPath, false):
		return azureExport{}, failf("%s, field %srootFolderPath: empty or not a valid folder path", what, pd)
	}
	x.name, x.container, x.root = e.Name, dest.Container, dest.RootFolderPath
	x.gzip = strings.EqualFold(p.CompressionMode, "gzip")
	return x, nil
}

// inRoot reports whether a blob name lies under the export's root folder, with no .. in it.
func (x azureExport) inRoot(name string) bool {
	return strings.HasPrefix(name, x.root+"/") && !strings.Contains(name, "..")
}

// azDownload downloads one blob of the export's container to path.
func azDownload(ctx context.Context, env Env, x azureExport, name, path string) error {
	_, err := cli.Call(ctx, env.Runner, "az storage blob download", "az", "storage", "blob", "download",
		"--account-name", x.account, "--container-name", x.container, "--name", name, "--file", path,
		"--auth-mode", "login", "--no-progress", "--output", "none", "--only-show-errors")
	return err
}

// azureManifests is plan 3.11 step 4: every manifest under the root folder is read; those of this export count,
// and per month of runInfo.startDate the one with the newest lastModified wins. Months outside the read range are
// dropped. The winners come in month order.
func azureManifests(ctx context.Context, env Env, x azureExport, readStart time.Time) ([]azureManifest, error) {
	out, err := azCall(ctx, env, []string{"storage", "blob", "list"}, "--account-name", x.account,
		"--container-name", x.container, "--prefix", x.root+"/", "--auth-mode", "login", "--num-results", "*")
	if err != nil {
		return nil, err
	}
	var blobs []struct {
		Name       string `json:"name"`
		Properties struct {
			LastModified string `json:"lastModified"`
		} `json:"properties"`
	}
	if err := decode(out, &blobs, "az storage blob list answer"); err != nil {
		return nil, err
	}
	var manifests []int
	for i, b := range blobs {
		if strings.HasSuffix(b.Name, "/_manifest.json") || strings.HasSuffix(b.Name, "/manifest.json") {
			manifests = append(manifests, i)
		}
	}
	inRange := map[string]bool{}
	for _, m := range months(readStart, env.Now) {
		inRange[m] = true
	}
	winners := map[string]azureManifest{}
	for j, i := range manifests {
		b := blobs[i]
		what := fmt.Sprintf("azure manifest %d of %d", j+1, len(manifests))
		if !x.inRoot(b.Name) {
			return nil, failf("%s: outside the export's root folder", what)
		}
		lastModified, ok := cost.ParseMetadataTime(b.Properties.LastModified)
		if !ok {
			return nil, failf("az storage blob list answer for the %s, field properties.lastModified: not a timestamp", what)
		}
		path := filepath.Join(env.TmpDir, fmt.Sprintf("azure-manifest-%d.json", j+1))
		if err := azDownload(ctx, env, x, b.Name, path); err != nil {
			return nil, err
		}
		data, err := readFile(path, maxManifest, what)
		os.Remove(path)
		if err != nil {
			return nil, err
		}
		var man struct {
			ExportConfig struct {
				ExportName string `json:"exportName"`
				Type       string `json:"type"`
			} `json:"exportConfig"`
			RunInfo struct {
				StartDate string `json:"startDate"`
			} `json:"runInfo"`
			Blobs []json.RawMessage `json:"blobs"`
		}
		if err := decode(data, &man, what); err != nil {
			return nil, err
		}
		if man.ExportConfig.ExportName != x.name || man.ExportConfig.Type != "FocusCost" {
			continue
		}
		sm := startDateRe.FindStringSubmatch(man.RunInfo.StartDate)
		if sm == nil {
			return nil, failf("%s, field runInfo.startDate: not a date and time", what)
		}
		month := sm[1]
		if !inRange[month] {
			continue
		}
		if w, ok := winners[month]; ok && !lastModified.After(w.lastModified) {
			continue
		}
		winners[month] = azureManifest{month: month, lastModified: lastModified, blobs: man.Blobs}
	}
	out2 := make([]azureManifest, 0, len(winners))
	for _, w := range winners {
		out2 = append(out2, w)
	}
	sort.Slice(out2, func(a, b int) bool { return out2[a].month < out2[b].month })
	return out2, nil
}

// azureDataBlobs is plan 3.11 step 5: every data blob of a winning manifest must lie under the root folder and end
// with .csv.gz when the export compresses with gzip, .csv otherwise. All are checked before any download.
func azureDataBlobs(x azureExport, m azureManifest) ([]string, error) {
	suffix := ".csv"
	if x.gzip {
		suffix = ".csv.gz"
	}
	names := make([]string, 0, len(m.blobs))
	for i, raw := range m.blobs {
		var b struct {
			BlobName string `json:"blobName"`
		}
		if json.Unmarshal(raw, &b) != nil || !x.inRoot(b.BlobName) || !strings.HasSuffix(b.BlobName, suffix) {
			return nil, failf("azure manifest, %s, blobs entry %d of %d: not a %s file under the export's root folder",
				m.month, i+1, len(m.blobs), suffix)
		}
		names = append(names, b.BlobName)
	}
	return names, nil
}
