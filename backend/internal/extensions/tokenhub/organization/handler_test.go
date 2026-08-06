package organization

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func organizationTestContext(target string) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", target, nil)
	return c
}

func TestOrganizationPagination(t *testing.T) {
	tests := []struct {
		target     string
		page, size int
	}{
		{target: "/?page=2&page_size=10", page: 2, size: 10},
		{target: "/?page=3&page_size=50", page: 3, size: 50},
		{target: "/?page=0&page_size=100", page: 1, size: 20},
	}
	for _, tt := range tests {
		page, size := organizationPagination(organizationTestContext(tt.target))
		if page != tt.page || size != tt.size {
			t.Fatalf("%s: got (%d,%d), want (%d,%d)", tt.target, page, size, tt.page, tt.size)
		}
	}
}

func TestOptionalOrganizationInt64(t *testing.T) {
	if value := optionalOrganizationInt64(organizationTestContext("/?owner_id=42"), "owner_id"); value == nil || *value != 42 {
		t.Fatalf("expected owner_id 42, got %v", value)
	}
	for _, target := range []string{"/", "/?owner_id=0", "/?owner_id=invalid"} {
		if value := optionalOrganizationInt64(organizationTestContext(target), "owner_id"); value != nil {
			t.Fatalf("%s: expected nil, got %d", target, *value)
		}
	}
}

func TestOrganizationPages(t *testing.T) {
	if got := organizationPages(0, 20); got != 1 {
		t.Fatalf("zero total pages = %d", got)
	}
	if got := organizationPages(21, 20); got != 2 {
		t.Fatalf("21 items pages = %d", got)
	}
}
