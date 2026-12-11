package cost

import "testing"

func TestReadTags(t *testing.T) {
	cases := []struct {
		name, provider        string
		tags                  []KV
		session, site, tenant Tag
	}{
		{"aws plain", AWS, kv("session", sid, "site", "aws1", "tenant", "shop"),
			Tag{sid, true, false}, Tag{"aws1", true, false}, Tag{"shop", true, false}},
		{"aws user: prefix", AWS, kv("user:session", sid, "user:site", "aws1"),
			Tag{sid, true, false}, Tag{"aws1", true, false}, Tag{}},
		{"aws user_ prefix", AWS, kv("user_session", sid),
			Tag{sid, true, false}, Tag{}, Tag{}},
		{"aws same value twice", AWS, kv("session", sid, "user:session", sid),
			Tag{sid, true, false}, Tag{}, Tag{}},
		{"aws conflict", AWS, kv("session", sid, "user_session", "s-20261214-01"),
			Tag{sid, true, true}, Tag{}, Tag{}},
		{"aws repeated key, different values", AWS, kv("site", "aws1", "site", "aws2"),
			Tag{}, Tag{"aws1", true, true}, Tag{}},
		{"aws key case matters", AWS, kv("Session", sid, "USER:site", "aws1"),
			Tag{}, Tag{}, Tag{}},
		{"aws other keys ignored", AWS, kv("Name", "x", "aws:createdBy", "y", "goog-k", "z"),
			Tag{}, Tag{}, Tag{}},
		{"azure any case", Azure, kv("Session", sid, "SITE", "az1", "tenant", "stream"),
			Tag{sid, true, false}, Tag{"az1", true, false}, Tag{"stream", true, false}},
		{"azure no prefixes", Azure, kv("user:session", sid),
			Tag{}, Tag{}, Tag{}},
		{"azure conflict across case", Azure, kv("session", sid, "Session", "persistent"),
			Tag{sid, true, true}, Tag{}, Tag{}},
		{"gcp exact", GCP, kv("session", sid, "Site", "gcp1", "user:tenant", "shop"),
			Tag{sid, true, false}, Tag{}, Tag{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, si, te := ReadTags(c.provider, c.tags)
			if s != c.session || si != c.site || te != c.tenant {
				t.Errorf("got %+v %+v %+v, want %+v %+v %+v", s, si, te, c.session, c.site, c.tenant)
			}
		})
	}
	t.Run("values that aren't strings", func(t *testing.T) {
		s, si, _ := ReadTags(AWS, []KV{{"session", 5.0}, {"site", nil}, {"user:site", "aws1"}, {"tenant", map[string]any{}}})
		if s.Set || si != (Tag{"aws1", true, false}) {
			t.Errorf("got %+v %+v", s, si)
		}
	})
}

// TestAttribution classifies and attributes every row of the fixture (plan 3.17).
func TestAttribution(t *testing.T) {
	att := NewAttributor(sid, shared(t))
	type want struct {
		class        Class
		site, tenant string
	}
	cases := map[string][]want{
		AWS: {
			{SessionRow, "aws1", "platform"}, // A1
			{SessionRow, "aws1", "shop"},     // A2, prefixed keys
			{SessionRow, "aws2", "shop"},     // A3
			{SessionRow, "aws1", "platform"}, // A4, credit
			{Candidate, "", ""},              // A5
			{Candidate, "", ""},              // A6
			{OtherRow, "", ""},               // A7, persistent
			{OtherRow, "", ""},               // A8, another session
			{Candidate, "", ""},              // A9, before the read range
			{SessionRow, Unknown, Unknown},   // A10, another provider's site and an unknown tenant
			{Candidate, "", ""},              // A11, conflict
			{SessionRow, "aws1", "platform"}, // A12
			{Candidate, "", ""},              // A13
			{Candidate, "", ""},              // A14
		},
		Azure: {
			{SessionRow, "az1", "platform"},
			{SessionRow, "az1", "stream"},
			{SessionRow, "az1", "stream"},
			{Candidate, "", ""},
			{Candidate, "", ""},
			{OtherRow, "", ""},
		},
		GCP: {
			{SessionRow, "gcp1", "platform"},
			{SessionRow, "gcp1", "social"},
			{Candidate, "", ""},
			{OtherRow, "", ""},
			{SessionRow, Unknown, "shop"},
			{Candidate, "", ""},
		},
	}
	for _, p := range Providers {
		rows := fixtureRows(p)
		for i, w := range cases[p] {
			r := rows[i]
			if got := att.Classify(r); got != w.class {
				t.Errorf("%s row %d: class %d, want %d", p, i+1, got, w.class)
				continue
			}
			if w.class == SessionRow && (att.Site(r) != w.site || att.Tenant(r) != w.tenant) {
				t.Errorf("%s row %d: %s %s, want %s %s", p, i+1, att.Site(r), att.Tenant(r), w.site, w.tenant)
			}
		}
	}
	t.Run("unknown buckets and conflicts", func(t *testing.T) {
		rows := []struct {
			r            *Row
			site, tenant string
		}{
			{awsRow(h("15", "18"), h("15", "19"), "Usage", kv("session", sid, "site", "aws3", "tenant", "bank"), "1"), Unknown, "bank"},
			{awsRow(h("15", "18"), h("15", "19"), "Usage", kv("session", sid, "site", "aws1", "user:site", "aws2"), "1"), Unknown, Unknown},
			{awsRow(h("15", "18"), h("15", "19"), "Usage", kv("session", sid, "tenant", "shop", "user_tenant", "bank"), "1"), Unknown, Unknown},
			{azureRow("2026-12-15", kv("session", sid, "site", "AZ1", "tenant", "Shop"), "1"), Unknown, Unknown},
		}
		for i, c := range rows {
			if att.Classify(c.r) != SessionRow || att.Site(c.r) != c.site || att.Tenant(c.r) != c.tenant {
				t.Errorf("case %d: %d %s %s", i, att.Classify(c.r), att.Site(c.r), att.Tenant(c.r))
			}
		}
		for _, v := range []string{"", "s-2026121-01", "S-20261215-01", "s-20261215-01,x"} {
			r := gcpRow(h("15", "18"), h("15", "19"), v, "", "", "1", "0")
			if v == "" {
				r.Session = Tag{Value: "", Set: true}
			}
			if att.Classify(r) != Candidate {
				t.Errorf("session %q: not a candidate", v)
			}
		}
	})
}
