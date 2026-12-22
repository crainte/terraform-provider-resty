package main

import (
	"flag"

	"github.com/crainte/terraform-provider-resty/resty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/plugin"
)

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run the provider with support for debuggers like delve")
	flag.Parse()

	plugin.Serve(&plugin.ServeOpts{
		ProviderFunc: resty.Provider,
		ProviderAddr: "registry.terraform.io/crainte/resty",
		Debug:        debug,
	})
}
