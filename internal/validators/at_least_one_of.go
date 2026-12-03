package validators

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// AtLeastOneOf checks that an object that is set has at least one of its attributes set. The error
// reads "At least one <noun> must be set, one of: ..." under the given summary.
func AtLeastOneOf(summary, noun string) validator.Object {
	return atLeastOneOf{summary: summary, noun: noun}
}

type atLeastOneOf struct {
	summary string
	noun    string
}

func (v atLeastOneOf) Description(context.Context) string {
	return fmt.Sprintf("At least one %s must be set.", v.noun)
}

func (v atLeastOneOf) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v atLeastOneOf) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	var all []string
	for name, value := range req.ConfigValue.Attributes() {
		if value.IsUnknown() || !value.IsNull() {
			return
		}
		all = append(all, name)
	}
	slices.Sort(all)

	resp.Diagnostics.AddAttributeError(
		req.Path,
		v.summary,
		fmt.Sprintf("At least one %s must be set, one of: %s.", v.noun, strings.Join(all, ", ")),
	)
}
