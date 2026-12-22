package resty

import (
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// restySchema returns the schema shared by the resty resource and data source.
// Data sources have no lifecycle, so ForceNew is only applied to the resource.
func restySchema(isResource bool) map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"url": {
			Type:        schema.TypeString,
			Description: "The request URL",
			Required:    true,
			ForceNew:    isResource,
		},
		"method": {
			Type:        schema.TypeString,
			Description: "The HTTP request verb",
			Default:     "GET",
			Optional:    true,
		},
		"headers": {
			Type:        schema.TypeMap,
			Elem:        &schema.Schema{Type: schema.TypeString},
			Description: "Extra headers for the request",
			Optional:    true,
			Sensitive:   true,
		},
		"data": {
			Type:        schema.TypeString,
			Description: "Data sent during the request",
			Optional:    true,
			Sensitive:   true,
		},
		"insecure": {
			Type:        schema.TypeBool,
			Description: "Skip TLS certificate verification",
			Default:     false,
			Optional:    true,
		},
		"force_new": {
			Type:        schema.TypeList,
			Elem:        &schema.Schema{Type: schema.TypeString},
			Description: "Create a new instance if any of these items changes",
			Optional:    true,
			Sensitive:   true,
			ForceNew:    isResource,
		},
		"id_field": {
			Type:        schema.TypeString,
			Description: "Path (slash separated) to the field in the response used as the ID",
			Default:     "id",
			Optional:    true,
		},
		"timeout": {
			Type:         schema.TypeInt,
			Description:  "HTTP timeout in seconds",
			Default:      10,
			Optional:     true,
			ValidateFunc: validation.IntAtLeast(1),
		},
		"retries": {
			Type:         schema.TypeInt,
			Description:  "Number of retries on connection errors",
			Default:      1,
			Optional:     true,
			ValidateFunc: validation.IntAtLeast(0),
		},
		"username": {
			Type:        schema.TypeString,
			Description: "Basic auth username",
			Optional:    true,
			Sensitive:   true,
		},
		"password": {
			Type:        schema.TypeString,
			Description: "Basic auth password",
			Optional:    true,
			Sensitive:   true,
		},
		"debug": {
			Type:        schema.TypeBool,
			Description: "Log request and response details (credentials are redacted)",
			Default:     false,
			Optional:    true,
		},
		"filter": {
			Type:        schema.TypeList,
			Description: "Select the first object in the list at `key` whose `name` field equals `value`",
			Optional:    true,
			MaxItems:    1,
			Elem: &schema.Resource{
				Schema: map[string]*schema.Schema{
					"name": {
						Type:     schema.TypeString,
						Required: true,
					},
					"value": {
						Type:     schema.TypeString,
						Required: true,
					},
				},
			},
		},
		"key": {
			Type:        schema.TypeString,
			Description: "Limit response content by key",
			Optional:    true,
		},
		"response": {
			Type:        schema.TypeString,
			Description: "Response from the request",
			Computed:    true,
		},
		"response_headers": {
			Type:        schema.TypeMap,
			Elem:        &schema.Schema{Type: schema.TypeString},
			Description: "Response headers from the request",
			Computed:    true,
		},
	}
}
