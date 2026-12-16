// Copyright (c) 2026 tom96da
// SPDX-License-Identifier: MIT OR Apache-2.0

package builtins

import "github.com/tom96da/esgo/internal/es"

// CreateIntrinsics adds the library's intrinsics to the realm r.
func CreateIntrinsics(c *es.Agent, r *es.Realm) { evalBuiltin.Create(c, r) }
