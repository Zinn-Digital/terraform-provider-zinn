package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// resAPI is an in-memory stand-in for the site, domain and mailbox endpoints, shaped by the spec.
type resAPI struct {
	mu       sync.Mutex
	site     map[string]any
	siteDel  string // the confirm_domain the DELETE carried
	domain   map[string]any
	box      map[string]any
	boxPost  map[string]any
	siteBody map[string]any
}

func (a *resAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	out := func(code int, v any) { w.WriteHeader(code); _ = json.NewEncoder(w).Encode(v) }
	gone := func() { out(404, map[string]string{"error": "not found"}) }
	p := r.URL.Path
	switch {
	case p == "/v1/sites" && r.Method == http.MethodPost:
		a.siteBody = body
		a.site = map[string]any{"id": "site-1", "org_id": "o", "created_at": "t", "primary_domain": body["primary_domain"],
			"product_line": body["product_line"], "name": body["name"], "region": "helsinki", "php_version": "8.4",
			"stack_type": "php", "status": "provisioning", "disk": map[string]any{}}
		out(201, a.site)
	case p == "/v1/sites/site-1" && r.Method == http.MethodGet:
		if a.site == nil {
			gone()
			return
		}
		out(200, a.site)
	case p == "/v1/sites/site-1" && r.Method == http.MethodPatch:
		a.site["name"] = body["name"]
		out(200, a.site)
	case p == "/v1/sites/site-1" && r.Method == http.MethodDelete:
		a.siteDel, _ = body["confirm_domain"].(string)
		a.site = nil
		out(202, map[string]any{})
	case p == "/v1/domains/connect":
		a.domain = map[string]any{"id": "dom-9", "org_id": "o", "created_at": "t", "fqdn": body["fqdn"], "status": "active",
			"ownership_mode": "external", "auto_renew": false, "nameservers": []string{"ns1.zinn.example"}, "delegation_state": "pending"}
		out(201, a.domain)
	case p == "/v1/domains/dom-9" && r.Method == http.MethodGet:
		if a.domain == nil {
			gone()
			return
		}
		out(200, a.domain)
	case p == "/v1/domains/dom-9/disconnect":
		a.domain = nil
		w.WriteHeader(204)
	case p == "/v1/mail/services/ms-1/mailboxes" && r.Method == http.MethodPost:
		a.boxPost = body
		a.box = map[string]any{"id": "mb-1", "address": fmt.Sprintf("%v@a.example", body["local"]), "local": body["local"],
			"quota_mb": 1024, "used_mb": 0, "percent_used": 0, "send_enabled": true, "receive_enabled": true, "status": "active",
			"system_managed": false, "archive_available": false, "archive_state": "none", "created_at": "t"}
		out(201, map[string]any{"mailbox": a.box, "password": "generated-secret-1", "chosen": false})
	case p == "/v1/mail/services/ms-1/mailboxes" && r.Method == http.MethodGet:
		data := []any{}
		if a.box != nil {
			data = append(data, a.box)
		}
		out(200, map[string]any{"data": data, "page": map[string]any{"has_more": false}})
	case p == "/v1/mail/mailboxes/mb-1" && r.Method == http.MethodPut:
		for k, v := range map[string]string{"quota_mb": "quota_mb", "send": "send_enabled", "receive": "receive_enabled"} {
			if val, ok := body[k]; ok {
				a.box[v] = val
			}
		}
		out(200, a.box)
	case p == "/v1/mail/mailboxes/mb-1" && r.Method == http.MethodDelete:
		a.box = nil
		w.WriteHeader(204)
	default:
		out(404, map[string]string{"error": "unrouted " + r.Method + " " + p})
	}
}

func TestSiteResourceLifecycle(t *testing.T) {
	api := &resAPI{}
	srv := httptest.NewServer(api)
	defer srv.Close()
	cfg := func(name string) string {
		return providerBlock(srv.URL, "zk_test") + fmt.Sprintf(`
resource "zinn_site" "s" {
  product_line   = "mainstream"
  primary_domain = "shop.example"
  name           = %q
}`, name)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: cfg("Shop"), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("zinn_site.s", "id", "site-1"),
				resource.TestCheckResourceAttr("zinn_site.s", "status", "provisioning"),
				resource.TestCheckResourceAttr("zinn_site.s", "region", "helsinki"),
			)},
			{Config: cfg("Shop renamed"), Check: resource.TestCheckResourceAttr("zinn_site.s", "name", "Shop renamed")},
			{ResourceName: "zinn_site.s", ImportState: true, ImportStateId: "site-1", ImportStateVerify: true, ImportStateVerifyIdentifierAttribute: "id",
				ImportStateVerifyIgnore: []string{"application"}},
		},
		CheckDestroy: func(_ *terraformState) error {
			if api.siteDel != "shop.example" {
				return fmt.Errorf("delete did not carry confirm_domain, got %q", api.siteDel)
			}
			return nil
		},
	})
	if api.siteBody["product_line"] != "mainstream" || api.siteBody["primary_domain"] != "shop.example" {
		t.Fatalf("create body wrong: %v", api.siteBody)
	}
}

func TestDomainResourceConnectsAndDisconnects(t *testing.T) {
	api := &resAPI{}
	srv := httptest.NewServer(api)
	defer srv.Close()
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: providerBlock(srv.URL, "zk_test") + `resource "zinn_domain" "d" { fqdn = "mine.example" }`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("zinn_domain.d", "id", "dom-9"),
				resource.TestCheckResourceAttr("zinn_domain.d", "delegation_state", "pending"),
				resource.TestCheckResourceAttr("zinn_domain.d", "nameservers.0", "ns1.zinn.example"),
			),
		}},
		CheckDestroy: func(_ *terraformState) error {
			if api.domain != nil {
				return fmt.Errorf("domain still connected after destroy")
			}
			return nil
		},
	})
}

func TestMailboxResourceKeepsThePasswordSensitiveAndUpdatesInPlace(t *testing.T) {
	api := &resAPI{}
	srv := httptest.NewServer(api)
	defer srv.Close()
	cfg := func(quota int) string {
		return providerBlock(srv.URL, "zk_test") + fmt.Sprintf(`
resource "zinn_mailbox" "m" {
  mail_service_id = "ms-1"
  local           = "info"
  quota_mb        = %d
}`, quota)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{Config: cfg(2048), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("zinn_mailbox.m", "address", "info@a.example"),
				resource.TestCheckResourceAttr("zinn_mailbox.m", "password", "generated-secret-1"),
				resource.TestCheckResourceAttr("zinn_mailbox.m", "quota_mb", "2048"),
			)},
			// A quota change updates in place: the same mailbox, the password it was born with.
			{Config: cfg(4096), Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("zinn_mailbox.m", "id", "mb-1"),
				resource.TestCheckResourceAttr("zinn_mailbox.m", "quota_mb", "4096"),
				resource.TestCheckResourceAttr("zinn_mailbox.m", "password", "generated-secret-1"),
			)},
		},
		CheckDestroy: func(_ *terraformState) error {
			if api.box != nil {
				return fmt.Errorf("mailbox left after destroy")
			}
			return nil
		},
	})
	if _, sent := api.boxPost["password"]; sent {
		t.Fatalf("an unset password must not be sent, got %v", api.boxPost)
	}
	if !strings.Contains(fmt.Sprint(api.boxPost["local"]), "info") {
		t.Fatalf("local not sent: %v", api.boxPost)
	}
}
