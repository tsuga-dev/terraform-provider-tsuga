package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestExpandAPIValue_NullListElement(t *testing.T) {
	list := types.ListValueMust(types.StringType, []attr.Value{types.StringValue("a"), types.StringNull()})

	_, _, diags := expandAPIValue(context.Background(), list, "")

	if !diags.HasError() {
		t.Fatal("expected an error for a null list element")
	}
	if got := diags.Errors()[0].Detail(); !strings.Contains(got, "List element 1 is null") {
		t.Fatalf("unexpected error detail: %q", got)
	}
}
