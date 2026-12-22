package resty

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceREST() *schema.Resource {
	return &schema.Resource{
		Description:   "Performs an HTTP request on create and update and stores the response.",
		CreateContext: restyRequest,
		ReadContext:   restyRead,
		UpdateContext: restyRequest,
		DeleteContext: restyDelete,
		Schema:        restySchema(true),
	}
}

// restyRead is a no-op: the remote side is not re-queried on refresh, the
// stored response is whatever the last create/update returned.
func restyRead(_ context.Context, _ *schema.ResourceData, _ interface{}) diag.Diagnostics {
	return nil
}

func restyDelete(_ context.Context, d *schema.ResourceData, _ interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}
