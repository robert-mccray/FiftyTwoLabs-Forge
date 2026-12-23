// Package python embeds the review-approved Python adapters. Nothing here is
// read from a registered project.
package python

import _ "embed"

//go:embed sample_http.py
var SampleHTTP string
