package cli

import (
	"os"
	"strings"
	"testing"
)

// denylist reads the fixtures' IDs, names and personal values.
func denylist(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/denylist.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(string(data), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// TestCode: one recognised and one unrecognised form per CLI, and a stderr holding deny-list entries never gives
// any of them.
func TestCode(t *testing.T) {
	cases := []struct {
		name, cli, stderr, want string
	}{
		{"aws service error", "aws",
			"\nAn error occurred (AccessDenied) when calling the GetObject operation: User: arn:aws:sts::111122223333:assumed-role/pc-aws0-costread/fixture-session is not authorized\n",
			"AccessDenied"},
		{"aws 2.43 form", "aws", "\naws: [ERROR]: An error occurred (NoSuchKey) when calling the GetObject operation: The specified key does not exist.\n",
			"NoSuchKey"},
		{"aws code holding a name", "aws",
			"An error occurred (pc-aws0-fixture-exports) when calling the GetObject operation\n", Unrecognised},
		{"aws code with a space", "aws", "An error occurred (Access Denied) when calling\n", Unrecognised},
		{"aws no code", "aws", "Could not connect to the endpoint URL: \"https://s3.us-east-1.amazonaws.com/pc-aws0-fixture-exports\"\n",
			Unrecognised},
		{"az ARM error", "az",
			"ERROR: (AuthorizationFailed) The client 'fixture.owner@example.com' with object id '6c5b4a39-2817-4f6e-9d8c-7b6a59483726' does not have authorization\nCode: AuthorizationFailed\n",
			"AuthorizationFailed"},
		{"az blob data error", "az",
			"ERROR: \nYou do not have the required permissions needed to perform this operation.\nErrorCode:AuthorizationPermissionMismatch\nRequestId:0f1x7ure\n",
			"AuthorizationPermissionMismatch"},
		{"az JSON code", "az", "ERROR: Bad Request({\"error\":{\"code\": \"InvalidResourceType\",\"message\":\"pc-az0-account-fx01\"}})\n",
			"InvalidResourceType"},
		{"az code holding an ID", "az", "ERROR: (/subscriptions/0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0) failed\n", Unrecognised},
		{"az unrecognised", "az", "ERROR: The command failed with an unexpected error for pcaz0fixtureexports.\n", Unrecognised},
		{"gcloud", "gcloud",
			"ERROR: (gcloud.billing.projects.describe) PERMISSION_DENIED: The caller does not have permission on polycloud-persist-fx01\n",
			"PERMISSION_DENIED"},
		{"gcloud unrecognised", "gcloud",
			"ERROR: (gcloud.projects.list) Some message about fixture-other-proj01\n", Unrecognised},
		{"bq not found", "bq",
			"BigQuery error in ls operation: Not found: Dataset polycloud-persist-fx01:pc_gcp0_billing_fixture\n", "not_found"},
		{"bq access denied", "bq",
			"BigQuery error in query operation: Access Denied: Project polycloud-persist-fx01: User does not have permission\n",
			"access_denied"},
		{"bq after warnings", "bq",
			"/opt/google-cloud-sdk/platform/bq/third_party/requests/__init__.py:103: RequestsDependencyWarning: urllib3\nBigQuery error in show operation: Not found: Table polycloud-persist-fx01:x.y\n",
			"not_found"},
		{"bq other form", "bq",
			"BigQuery error in query operation: Error processing job 'polycloud-persist-fx01:bqjob_0f1x7ure': Query exceeded limit for bytes billed\n",
			Unrecognised},
		{"bq on another line's middle", "bq", "x BigQuery error in ls operation: Not found: y\n", Unrecognised},
		{"another CLI", "kubectl", "An error occurred (AccessDenied)\n", Unrecognised},
	}
	deny := denylist(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Code(c.cli, []byte(c.stderr))
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			for _, d := range deny {
				if strings.Contains(got, d) {
					t.Errorf("the code holds the deny-list entry %q", d)
				}
			}
		})
	}
}

func TestValidCode(t *testing.T) {
	for s, want := range map[string]bool{
		"AccessDenied": true, "not_found": true, "": false, "a-b": false, "a b": false, "A1": false,
		strings.Repeat("a", 64): true, strings.Repeat("a", 65): false,
	} {
		if ValidCode(s) != want {
			t.Errorf("%q: %v", s, !want)
		}
	}
}
