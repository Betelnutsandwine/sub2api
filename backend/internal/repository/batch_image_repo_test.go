package repository

import (
	"strings"
	"testing"
)

func TestBatchImageJobSelectPrefersExtensionOwnerSidecar(t *testing.T) {
	compact := strings.Join(strings.Fields(batchImageJobSelectSQL), " ")
	for _, fragment := range []string{
		"COALESCE(",
		"SELECT owner.organization_id FROM tokenhub_batch_image_owners AS owner",
		"WHERE owner.batch_image_job_id = batch_image_jobs.id",
		"organization_id ) AS organization_id",
	} {
		if !strings.Contains(compact, fragment) {
			t.Fatalf("batch image query does not contain %q: %s", fragment, compact)
		}
	}
}

func TestBatchImageJobReturningColumnsRemainLegacyCompatible(t *testing.T) {
	if strings.Contains(batchImageJobColumns, "tokenhub_batch_image_owners") {
		t.Fatal("INSERT ... RETURNING columns must not depend on the extension sidecar")
	}
}
