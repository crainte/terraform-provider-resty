package resty

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceREST() *schema.Resource {
	return &schema.Resource{
		Description: "Performs an HTTP request and exposes the response.",
		ReadContext: restyRequest,
		Schema:      restySchema(false),
	}
}
