// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package exec

import (
	"github.com/tom96da/esgo/internal/es"
	"github.com/tom96da/esgo/internal/ir"
	"github.com/tom96da/esgo/internal/value"
)

//nolint:gochecknoglobals // a key interned once for the process
var keyRaw = value.KeyFromGo("raw")

// TemplateObject is the part of GetTemplateObject that makes the frozen arrays of a site.
func TemplateObject(c *es.Agent, site *ir.Template) *es.Object {
	template := es.ArrayCreate(c, float64(len(site.Raw)), nil)
	raw := es.ArrayCreate(c, float64(len(site.Raw)), nil)
	for i, text := range site.Raw {
		cooked := value.Undefined()
		if site.Cooked[i] != nil {
			s, _ := value.FromWTF8(*site.Cooked[i])
			cooked = s.Value()
		}
		rs, _ := value.FromWTF8(text)
		template.DefineOwnProperty(c, value.IndexKey(uint32(i)), es.DataDescriptor(cooked, es.AttrEnumerable))
		raw.DefineOwnProperty(c, value.IndexKey(uint32(i)), es.DataDescriptor(rs.Value(), es.AttrEnumerable))
	}
	es.SetIntegrityLevel(c, raw, es.Frozen)
	template.DefineOwnProperty(c, keyRaw, es.DataDescriptor(raw.Value(), 0))
	es.SetIntegrityLevel(c, template, es.Frozen)
	return template
}
