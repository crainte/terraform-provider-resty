package resty

import (
	"context"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func Provider() *schema.Provider {
	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			"headers": {
				Type:        schema.TypeMap,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Optional:    true,
				Sensitive:   true,
				Description: "A map of headers to be used with every request",
			},
		},
		DataSourcesMap: map[string]*schema.Resource{
			"resty": dataSourceREST(),
		},
		ResourcesMap: map[string]*schema.Resource{
			"resty": resourceREST(),
		},
		ConfigureContextFunc: configureProvider,
	}
}

type ParentClient struct {
	headers map[string]string
}

func configureProvider(_ context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
	headers := make(map[string]string)

	if raw, ok := d.Get("headers").(map[string]interface{}); ok {
		for k, v := range raw {
			headers[k] = v.(string)
		}
	}

	return &ParentClient{headers: headers}, nil
}
