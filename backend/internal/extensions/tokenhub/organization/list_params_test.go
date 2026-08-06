package organization

import "testing"

func TestNormalizeOrganizationPage(t *testing.T) {
	tests := []struct {
		name               string
		page, pageSize     int
		wantPage, wantSize int
	}{
		{name: "defaults invalid values", page: 0, pageSize: 0, wantPage: 1, wantSize: 20},
		{name: "keeps ten", page: 2, pageSize: 10, wantPage: 2, wantSize: 10},
		{name: "keeps twenty", page: 3, pageSize: 20, wantPage: 3, wantSize: 20},
		{name: "keeps fifty", page: 4, pageSize: 50, wantPage: 4, wantSize: 50},
		{name: "rejects unsupported size", page: 1, pageSize: 100, wantPage: 1, wantSize: 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, size := normalizeOrganizationPage(tt.page, tt.pageSize)
			if page != tt.wantPage || size != tt.wantSize {
				t.Fatalf("normalizeOrganizationPage(%d, %d) = (%d, %d), want (%d, %d)", tt.page, tt.pageSize, page, size, tt.wantPage, tt.wantSize)
			}
		})
	}
}

func TestOrganizationDescending(t *testing.T) {
	if organizationDescending("asc") {
		t.Fatal("asc must not be descending")
	}
	if organizationDescending(" ASC ") {
		t.Fatal("trimmed ASC must not be descending")
	}
	if !organizationDescending("") {
		t.Fatal("empty order must default to descending")
	}
	if !organizationDescending("invalid") {
		t.Fatal("unknown order must default to descending")
	}
}
