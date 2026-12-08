package accesslog

import "testing"

func TestMatchWorkerAndAdmin(t *testing.T) {
	admin := Entry{Worker: "worker-a", Admin: true, Domain: "(admin)"}
	if !match(admin, Query{Site: "(admin)"}) {
		t.Fatal("admin entry should match the admin pseudo-site")
	}
	if match(admin, Query{Site: "(admin)", ExcludeAdmin: true}) {
		t.Fatal("excluded admin entry matched")
	}
	if !match(admin, Query{Worker: "worker-a"}) {
		t.Fatal("worker filter did not match")
	}
	if match(admin, Query{Worker: "worker-b"}) {
		t.Fatal("wrong worker matched")
	}
	if !match(admin, Query{Site: "(admin)", Worker: "worker-a"}) {
		t.Fatal("admin + worker filter did not match")
	}

	site := Entry{Worker: "worker-a", Domain: "example.test", Host: "example.test"}
	if !match(site, Query{ExcludeAdmin: true, Worker: "worker-a"}) {
		t.Fatal("non-admin entry should match")
	}
	if match(site, Query{Site: "(admin)"}) {
		t.Fatal("non-admin entry matched the admin pseudo-site")
	}
}
